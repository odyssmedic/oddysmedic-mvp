// Package auth owns credentials and revocable browser sessions, never learning state.
package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"odyss/internal/domain"
	"odyss/internal/platform"
)

const sessionCookie = "odyss_session"
const csrfCookie = "odyss_csrf"
const sessionTTL = 7 * 24 * time.Hour

type Service struct {
	DB                  *sql.DB
	Origin              string
	Secure              bool
	RecoveryDisabled    bool
	dummyHash           string
	ValidatePreferences func(context.Context, domain.Preferences) error
}

func New(db *sql.DB, origin string) (*Service, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("WEB_ORIGIN debe ser un origen http/https válido")
	}
	return &Service{DB: db, Origin: strings.TrimRight(origin, "/"), Secure: u.Scheme == "https", RecoveryDisabled: platform.Env("PASSWORD_RECOVERY_ENABLED", "false") != "true", dummyHash: hashPassword("unused-random-" + randomToken())}, nil
}
func isPublic(path string) bool {
	switch path {
	case "/api/v1/public/disciplines", "/api/v1/public/specialties", "/api/v1/auth/csrf", "/api/v1/auth/register", "/api/v1/auth/login", "/api/v1/auth/forgot-password", "/api/v1/auth/reset-password":
		return true
	}
	return false
}
func (s *Service) setCookie(w http.ResponseWriter, name, value string, maxAge int, httpOnly bool) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: httpOnly, Secure: s.Secure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}
func (s *Service) csrfCheck(r *http.Request) error {
	if r.Header.Get("Origin") != s.Origin {
		return &platform.APIError{Status: 403, Code: "csrf_invalid", Message: "Origen no autorizado"}
	}
	cookie, e := r.Cookie(csrfCookie)
	if e != nil || len(cookie.Value) != 43 || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
		return &platform.APIError{Status: 403, Code: "csrf_invalid", Message: "Token CSRF inválido"}
	}
	return nil
}
func (s *Service) Authenticate(r *http.Request) (platform.Identity, error) {
	unsafe := r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS"
	if unsafe {
		if err := s.csrfCheck(r); err != nil {
			return platform.Identity{}, err
		}
	}
	if isPublic(r.URL.Path) {
		return platform.Identity{}, nil
	}
	c, e := r.Cookie(sessionCookie)
	if e != nil || len(c.Value) != 43 {
		return platform.Identity{}, unauthorized()
	}
	var id, csrf string
	err := s.DB.QueryRowContext(r.Context(), `SELECT student_id,csrf_hash FROM auth_sessions WHERE token_hash=$1 AND expires_at>now()`, digest(c.Value)).Scan(&id, &csrf)
	if errors.Is(err, sql.ErrNoRows) {
		return platform.Identity{}, unauthorized()
	}
	if err != nil {
		return platform.Identity{}, err
	}
	if unsafe && subtle.ConstantTimeCompare([]byte(csrf), []byte(digest(r.Header.Get("X-CSRF-Token")))) != 1 {
		return platform.Identity{}, &platform.APIError{Status: 403, Code: "csrf_invalid", Message: "Token CSRF no corresponde a la sesión"}
	}
	return platform.Identity{StudentID: id}, nil
}
func unauthorized() error {
	return &platform.APIError{Status: 401, Code: "unauthorized", Message: "Inicia sesión para continuar"}
}
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/auth/csrf", func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, e := r.Cookie(csrfCookie); e == nil && len(c.Value) == 43 {
			token = c.Value
		}
		if token == "" {
			token = randomToken()
			s.setCookie(w, csrfCookie, token, int(sessionTTL.Seconds()), false)
		}
		platform.JSON(w, 200, map[string]string{"csrf_token": token})
	})
	m.HandleFunc("POST /api/v1/auth/register", s.register)
	m.HandleFunc("POST /api/v1/auth/login", s.login)
	m.HandleFunc("POST /api/v1/auth/logout", s.logout)
	m.HandleFunc("GET /api/v1/auth/me", s.me)
	if s.RecoveryDisabled {
		disabled := func(w http.ResponseWriter, r *http.Request) {
			platform.Error(w, &platform.APIError{Status: 503, Code: "password_recovery_disabled", Message: "La recuperación por correo todavía no está habilitada"})
		}
		m.HandleFunc("POST /api/v1/auth/forgot-password", disabled)
		m.HandleFunc("POST /api/v1/auth/reset-password", disabled)
	} else {
		m.HandleFunc("POST /api/v1/auth/forgot-password", s.forgot)
		m.HandleFunc("POST /api/v1/auth/reset-password", s.reset)
	}
}
func (s *Service) limit(r *http.Request, kind, email string, maximum int) error {
	host, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		host = r.RemoteAddr
	}
	// RemoteAddr is deliberate: never trust client-controlled forwarded headers.
	for _, bucket := range []string{kind + ":ip:" + host, kind + ":email:" + email} {
		var n int
		err := s.DB.QueryRowContext(r.Context(), `INSERT INTO auth_rate_limits(bucket,attempts,expires_at) VALUES($1,1,now()+interval '15 minutes') ON CONFLICT(bucket) DO UPDATE SET attempts=CASE WHEN auth_rate_limits.expires_at<=now() THEN 1 ELSE auth_rate_limits.attempts+1 END,expires_at=CASE WHEN auth_rate_limits.expires_at<=now() THEN now()+interval '15 minutes' ELSE auth_rate_limits.expires_at END RETURNING attempts`, digest(bucket)).Scan(&n)
		if err != nil {
			return err
		}
		if n > maximum {
			return &platform.APIError{Status: 429, Code: "rate_limited", Message: "Demasiados intentos. Vuelve a intentar en 15 minutos"}
		}
	}
	return nil
}
func normalizeEmail(value string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(value))
	a, e := mail.ParseAddress(v)
	if e != nil || a.Address != v || len(v) > 254 || !strings.Contains(v, "@") {
		return "", platform.Bad("Correo inválido")
	}
	return v, nil
}
func validPassword(value string) error {
	if len(value) < 12 || len(value) > 128 {
		return platform.Bad("La contraseña debe tener entre 12 y 128 bytes")
	}
	return nil
}
func (s *Service) issue(tx *sql.Tx, r *http.Request, id string) (string, string, error) {
	token, csrf := randomToken(), randomToken()
	_, err := tx.ExecContext(r.Context(), `INSERT INTO auth_sessions(token_hash,student_id,csrf_hash,expires_at) VALUES($1,$2,$3,$4)`, digest(token), id, digest(csrf), time.Now().Add(sessionTTL))
	return token, csrf, err
}
func (s *Service) finish(w http.ResponseWriter, status int, id, token, csrf string) {
	s.setCookie(w, sessionCookie, token, int(sessionTTL.Seconds()), true)
	s.setCookie(w, csrfCookie, csrf, int(sessionTTL.Seconds()), false)
	platform.JSON(w, status, map[string]string{"student_id": id, "csrf_token": csrf})
}
func (s *Service) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email        string `json:"email"`
		Password     string `json:"password"`
		Name         string `json:"name"`
		Stage        string `json:"stage"`
		AcademicYear *int   `json:"academic_year,omitempty"`
		domain.Preferences
	}
	if err := platform.Decode(w, r, &in); err != nil {
		platform.Error(w, err)
		return
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		platform.Error(w, err)
		return
	}
	if err = validPassword(in.Password); err != nil {
		platform.Error(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 200 || !domain.Contains([]string{"student", "fourth_year", "extern", "intern", "general_practitioner", "resident"}, in.Stage) || (in.AcademicYear != nil && (*in.AcademicYear < 1 || *in.AcademicYear > 10)) || (in.Stage == "student" && in.AcademicYear == nil) || (in.Stage == "fourth_year" && (in.AcademicYear == nil || *in.AcademicYear != 4)) {
		platform.Error(w, platform.Bad("Nombre y perfil académico inválidos"))
		return
	}
	if len(in.University) > 200 || len(in.Career) > 200 || len(in.TrainingGoal) > 1000 {
		platform.Error(w, platform.Bad("Perfil demasiado largo"))
		return
	}
	if in.EntryMode == "" {
		in.EntryMode = "explore"
	}
	if !domain.Contains([]string{"explore", "diagnostic"}, in.EntryMode) {
		platform.Error(w, platform.Bad("entry_mode inválido"))
		return
	}
	if in.DisciplineID != "" || len(in.SpecialtyIDs) > 0 {
		if s.ValidatePreferences == nil {
			platform.Error(w, platform.Bad("Catálogo no disponible"))
			return
		}
		if err = s.ValidatePreferences(r.Context(), in.Preferences); err != nil {
			platform.Error(w, err)
			return
		}
	}
	if err = s.limit(r, "register", email, 30); err != nil {
		platform.Error(w, err)
		return
	}
	hash := hashPassword(in.Password)
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		platform.Error(w, err)
		return
	}
	defer tx.Rollback()
	id := domain.ID()
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO students(id,name,stage,academic_year) VALUES($1,$2,$3,$4)`, id, in.Name, in.Stage, in.AcademicYear); err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO accounts(student_id,email,password_hash) VALUES($1,$2,$3)`, id, email, hash)
	}
	if err != nil {
		platform.Error(w, err)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE students SET university=$2,career=$3,training_goal=$4,entry_mode=$5 WHERE id=$1`, id, in.University, in.Career, in.TrainingGoal, in.EntryMode); err != nil {
		platform.Error(w, err)
		return
	}
	if in.DisciplineID != "" {
		ids, _ := json.Marshal(in.SpecialtyIDs)
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO enrollments(student_id,discipline_id,specialty_ids) VALUES($1,$2,$3)`, id, in.DisciplineID, string(ids)); err != nil {
			platform.Error(w, err)
			return
		}
	}
	token, csrf, err := s.issue(tx, r, id)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		platform.Error(w, err)
		return
	}
	s.finish(w, 201, id, token, csrf)
}
func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := platform.Decode(w, r, &in); err != nil {
		platform.Error(w, err)
		return
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		platform.Error(w, err)
		return
	}
	if len(in.Password) > 128 {
		platform.Error(w, unauthorized())
		return
	}
	if err = s.limit(r, "login", email, 30); err != nil {
		platform.Error(w, err)
		return
	}
	var id, hash string
	err = s.DB.QueryRowContext(r.Context(), `SELECT student_id,password_hash FROM accounts WHERE email=$1`, email).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		hash = s.dummyHash
	} else if err != nil {
		platform.Error(w, err)
		return
	}
	if !verifyPassword(in.Password, hash) || id == "" {
		platform.Error(w, &platform.APIError{Status: 401, Code: "invalid_credentials", Message: "Correo o contraseña incorrectos"})
		return
	}
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		platform.Error(w, err)
		return
	}
	defer tx.Rollback()
	// Lock against concurrent password reset; do not issue a session for an old hash.
	var current string
	err = tx.QueryRowContext(r.Context(), `SELECT password_hash FROM accounts WHERE student_id=$1 FOR UPDATE`, id).Scan(&current)
	if err != nil {
		platform.Error(w, err)
		return
	}
	if current != hash {
		platform.Error(w, unauthorized())
		return
	}
	token, csrf, err := s.issue(tx, r, id)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		platform.Error(w, err)
		return
	}
	s.finish(w, 200, id, token, csrf)
}
func (s *Service) logout(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie(sessionCookie)
	if c != nil {
		if _, err := s.DB.ExecContext(r.Context(), `DELETE FROM auth_sessions WHERE token_hash=$1`, digest(c.Value)); err != nil {
			platform.Error(w, err)
			return
		}
	}
	s.setCookie(w, sessionCookie, "", -1, true)
	s.setCookie(w, csrfCookie, "", -1, false)
	platform.JSON(w, 204, nil)
}
func (s *Service) me(w http.ResponseWriter, r *http.Request) {
	var student domain.Student
	var email string
	err := s.DB.QueryRowContext(r.Context(), `SELECT s.id,s.name,s.stage,s.academic_year,a.email FROM students s JOIN accounts a ON a.student_id=s.id WHERE s.id=$1`, platform.Who(r).StudentID).Scan(&student.ID, &student.Name, &student.Stage, &student.AcademicYear, &email)
	if err != nil {
		platform.Error(w, err)
		return
	}
	platform.JSON(w, 200, map[string]any{"student": student, "email": email})
}
func (s *Service) forgot(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := platform.Decode(w, r, &in); err != nil {
		platform.Error(w, err)
		return
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		platform.Error(w, err)
		return
	}
	if err = s.limit(r, "recovery", email, 10); err != nil {
		platform.Error(w, err)
		return
	}
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		platform.Error(w, err)
		return
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(r.Context(), `SELECT student_id FROM accounts WHERE email=$1 FOR UPDATE`, email).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, err)
		return
	}
	if id != "" {
		token := randomToken()
		if _, err = tx.ExecContext(r.Context(), `UPDATE password_resets SET used_at=now() WHERE student_id=$1 AND used_at IS NULL`, id); err == nil {
			_, err = tx.ExecContext(r.Context(), `INSERT INTO password_resets(token_hash,student_id,expires_at) VALUES($1,$2,now()+interval '30 minutes')`, digest(token), id)
		}
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `INSERT INTO mail_outbox(id,recipient,body) VALUES($1,$2,$3)`, domain.ID(), email, "Restablece tu contraseña OdyssMedic (vence en 30 minutos):\r\n"+s.Origin+"/restablecer#token="+token+"\r\nSi no lo solicitaste, ignora este mensaje.")
		}
		if err != nil {
			platform.Error(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		platform.Error(w, err)
		return
	}
	platform.JSON(w, 202, map[string]string{"message": "Si existe una cuenta con ese correo, recibirás un enlace para restablecer tu contraseña"})
}
func (s *Service) reset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := platform.Decode(w, r, &in); err != nil {
		platform.Error(w, err)
		return
	}
	if err := validPassword(in.Password); err != nil {
		platform.Error(w, err)
		return
	}
	if err := s.limit(r, "reset", "", 30); err != nil {
		platform.Error(w, err)
		return
	}
	invalid := &platform.APIError{Status: 400, Code: "invalid_reset", Message: "El enlace ha vencido o ya fue utilizado"}
	if len(in.Token) != 43 {
		platform.Error(w, invalid)
		return
	}
	// First resolve the owner, then lock account before reset rows: same lock order as forgot/login.
	var id string
	err := s.DB.QueryRowContext(r.Context(), `SELECT student_id FROM password_resets WHERE token_hash=$1 AND used_at IS NULL AND expires_at>now()`, digest(in.Token)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		platform.Error(w, invalid)
		return
	}
	if err != nil {
		platform.Error(w, err)
		return
	}
	hash := hashPassword(in.Password)
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		platform.Error(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `SELECT student_id FROM accounts WHERE student_id=$1 FOR UPDATE`, id); err != nil {
		platform.Error(w, err)
		return
	}
	result, err := tx.ExecContext(r.Context(), `UPDATE password_resets SET used_at=now() WHERE token_hash=$1 AND used_at IS NULL AND expires_at>now()`, digest(in.Token))
	if err != nil {
		platform.Error(w, err)
		return
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		platform.Error(w, invalid)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE accounts SET password_hash=$1 WHERE student_id=$2`, hash, id); err == nil {
		_, err = tx.ExecContext(r.Context(), `DELETE FROM auth_sessions WHERE student_id=$1`, id)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE password_resets SET used_at=now() WHERE student_id=$1 AND used_at IS NULL`, id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		platform.Error(w, err)
		return
	}
	s.setCookie(w, sessionCookie, "", -1, true)
	s.setCookie(w, csrfCookie, "", -1, false)
	platform.JSON(w, 200, map[string]string{"message": "Contraseña actualizada. Inicia sesión nuevamente"})
}
