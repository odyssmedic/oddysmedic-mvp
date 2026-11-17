// Package platform agrupa infraestructura compartida, sin reglas educativas.
package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"odyss/internal/domain"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const DemoStudentID = "00000000-0000-4000-8000-000000000001"
const OtherStudentID = "00000000-0000-4000-8000-000000000002"

func Env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
func OpenDB(ctx context.Context) (*sql.DB, error) {
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(15)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

type APIError struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *APIError) Error() string { return e.Message }
func Error(w http.ResponseWriter, err error) {
	var e *APIError
	if errors.As(err, &e) {
		JSON(w, e.Status, map[string]any{"error": map[string]any{"code": e.Code, "message": e.Message, "details": e.Details}, "request_id": w.Header().Get("X-Request-ID")})
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		Error(w, &APIError{404, "not_found", "Recurso no encontrado", nil})
		return
	}
	var pg *pq.Error
	if errors.As(err, &pg) {
		switch string(pg.Code) {
		case "23505":
			Error(w, Conflict("Identificador o clave ya existentes"))
			return
		case "23503", "23514", "22P02":
			Error(w, Bad("Referencia o valor no válido"))
			return
		}
	}
	slog.Error("request failed", "error", err)
	Error(w, &APIError{500, "internal_error", "Error interno", nil})
}
func Bad(message string) error      { return &APIError{400, "invalid_request", message, nil} }
func Conflict(message string) error { return &APIError{409, "conflict", message, nil} }
func Decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return Bad("JSON inválido: " + err.Error())
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return Bad("El cuerpo debe contener un único objeto JSON")
	}
	return nil
}
func UUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}
func Pagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	var err error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, Bad("limit inválido")
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, Bad("offset inválido")
		}
	}
	if limit < 1 || limit > 200 || offset < 0 {
		return 0, 0, Bad("limit debe ser 1–200; offset >= 0")
	}
	return limit, offset, nil
}

type Identity struct {
	StudentID string
	Admin     bool
	Service   bool
}
type identityKey struct{}

func Who(r *http.Request) Identity { id, _ := r.Context().Value(identityKey{}).(Identity); return id }
func RequireAdmin(r *http.Request) error {
	if !Who(r).Admin {
		return &APIError{403, "forbidden", "Se requiere administrador", nil}
	}
	return nil
}
func Own(r *http.Request, student string) error {
	who := Who(r)
	if !who.Admin && who.StudentID != student {
		return &APIError{403, "forbidden", "Recurso de otro estudiante", nil}
	}
	return nil
}

type Authenticator func(*http.Request) (Identity, error)

func Middleware(next http.Handler, db *sql.DB) http.Handler {
	return MiddlewareWithAuth(next, db, nil)
}
func MiddlewareWithAuth(next http.Handler, db *sql.DB, authenticate Authenticator) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := domain.ID()
		w.Header().Set("X-Request-ID", id)
		start := time.Now()
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic", "request_id", id, "panic", rec)
				Error(w, fmt.Errorf("panic"))
			}
			slog.Info("http", "request_id", id, "method", r.Method, "path", r.URL.Path, "duration_ms", time.Since(start).Milliseconds())
		}()
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		if r.URL.Path == "/health/live" {
			JSON(w, 200, map[string]string{"status": "ok"})
			return
		}
		if r.URL.Path == "/health/ready" {
			if err := db.PingContext(ctx); err != nil {
				Error(w, &APIError{503, "not_ready", "Base de datos no disponible", nil})
				return
			}
			JSON(w, 200, map[string]string{"status": "ok"})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		who := Identity{}
		demo := Env("AUTH_DEMO_TOKENS", "false") == "true"
		switch {
		case token != "" && token == Env("SERVICE_TOKEN", "local-service-token"):
			who.Service = true
		case demo && token == Env("ADMIN_TOKEN", "local-admin-token"):
			who.Admin = true
		case demo && token == Env("STUDENT_TOKEN", "local-student-token"):
			who.StudentID = DemoStudentID
		case demo && token == Env("OTHER_STUDENT_TOKEN", "local-other-token"):
			who.StudentID = OtherStudentID
		case authenticate != nil && r.Header.Get("Authorization") == "":
			var err error
			who, err = authenticate(r)
			if err != nil {
				Error(w, err)
				return
			}
		default:
			Error(w, &APIError{401, "unauthorized", "Token inválido o ausente", nil})
			return
		}
		if who.Service && !strings.HasPrefix(r.URL.Path, "/internal/") {
			Error(w, &APIError{403, "forbidden", "Token exclusivo para comunicación interna", nil})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, identityKey{}, who)))
	})
}

// Listen espera a que terminen las solicitudes antes de cerrar la base de datos.
func Listen(addr string, h http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failures := make(chan error, 1)
	go func() { failures <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", addr)
	select {
	case err := <-failures:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			_ = srv.Close()
			return err
		}
		return nil
	}
}
func CheckLocal() error {
	if Env("APP_ENV", "local") != "local" || Env("DEMO_MODE", "true") != "true" {
		return fmt.Errorf("esta entrega requiere APP_ENV=local y DEMO_MODE=true; implementar identidad real antes de desplegar")
	}
	return nil
}

// CheckEnvironment validates network deployment without enabling demo identity.
func CheckEnvironment() error {
	if Env("APP_ENV", "local") == "local" {
		return CheckLocal()
	}
	if Env("APP_ENV", "") != "production" {
		return fmt.Errorf("APP_ENV no reconocido")
	}
	if Env("AUTH_DEMO_TOKENS", "false") != "false" || Env("DEMO_MODE", "true") != "false" || Env("SEED_SOFTWARE_FIXTURES", "false") != "false" {
		return fmt.Errorf("producción requiere identidad real y fixtures desactivados")
	}
	u, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" || u.Path == "" || u.User == nil {
		return fmt.Errorf("DATABASE_URL PostgreSQL requerida")
	}
	if u.Query().Get("sslmode") != "verify-full" {
		return fmt.Errorf("DATABASE_URL requiere sslmode=verify-full")
	}
	for _, key := range []string{"SERVICE_TOKEN", "LSTM_SERVICE_TOKEN"} {
		value := os.Getenv(key)
		if len(value) < 32 || strings.HasPrefix(value, "local-") || strings.Contains(strings.ToLower(value), "replace") {
			return fmt.Errorf("%s debe ser un secreto aleatorio de al menos 32 caracteres", key)
		}
	}
	origin, err := url.Parse(os.Getenv("WEB_ORIGIN"))
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || (origin.Path != "" && origin.Path != "/") {
		return fmt.Errorf("WEB_ORIGIN debe ser un origen HTTPS")
	}
	neuralURL, err := url.Parse(os.Getenv("LSTM_URL"))
	if err != nil || neuralURL.Scheme != "https" || neuralURL.Hostname() == "" || neuralURL.User != nil {
		return fmt.Errorf("LSTM_URL debe usar HTTPS")
	}
	if Env("PASSWORD_RECOVERY_ENABLED", "false") != "false" {
		return fmt.Errorf("recuperación por correo no habilitada en este despliegue")
	}
	return nil
}
