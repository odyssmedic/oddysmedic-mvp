package learning

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"odyss/internal/content"
	"odyss/internal/domain"
	"odyss/internal/platform"
	"odyss/migrations"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Bases desechables: nunca truncamos bases del usuario para ejecutar pruebas.
func integrationDB(t *testing.T, admin *sql.DB, dsn, kind string) *sql.DB {
	t.Helper()
	name := fmt.Sprintf("odyss_test_%s_%d", kind, time.Now().UnixNano())
	if _, err := admin.Exec(`CREATE DATABASE ` + name); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		if _, err := admin.Exec(`DROP DATABASE ` + name + ` WITH (FORCE)`); err != nil {
			t.Error(err)
		}
	})
	if err = migrations.Apply(context.Background(), db, kind); err != nil {
		t.Fatal(err)
	}
	return db
}
func TestIntegrationWorkflow(t *testing.T) {
	t.Setenv("SEED_SOFTWARE_FIXTURES", "true")
	t.Setenv("AUTH_DEMO_TOKENS", "true")
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no configurado")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	ctx := context.Background()
	cdb := integrationDB(t, admin, dsn, "content")
	ldb := integrationDB(t, admin, dsn, "learning")
	cs := content.Store{DB: cdb}
	ls := Store{DB: ldb}
	if err = cs.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err = ls.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	contentHTTP := httptest.NewServer(content.API{Store: cs}.Handler())
	defer contentHTTP.Close()
	app := App{Store: ls, Content: ContentClient{BaseURL: contentHTTP.URL, Token: "local-service-token", HTTP: &http.Client{Timeout: 2 * time.Second}}, Config: domain.DefaultConfig()}
	learningHTTP := httptest.NewServer(API{App: app}.Handler())
	defer learningHTTP.Close()
	call := func(method, path, token string, body any, status int) map[string]any {
		t.Helper()
		var data []byte
		if body != nil {
			data, _ = json.Marshal(body)
		}
		req, _ := http.NewRequest(method, learningHTTP.URL+path, bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != status {
			t.Fatalf("%s %s status=%d want=%d %s", method, path, resp.StatusCode, status, b)
		}
		out := map[string]any{}
		if len(b) > 0 {
			if e = json.Unmarshal(b, &out); e != nil {
				t.Fatal(e)
			}
		}
		return out
	}
	studentToken := "local-student-token"
	routeBody := map[string]any{"name": "Ruta integration", "mode": "custom", "initial_difficulty": "intermediate", "discipline_id": content.DisciplineID, "specialty_id": content.SpecialtyID, "topic_id": content.TopicID}
	routeResult := call("POST", "/api/v1/routes", studentToken, routeBody, 201)
	rid := routeResult["id"].(string)
	call("GET", "/api/v1/routes/"+rid, "local-other-token", nil, 403)
	call("POST", "/api/v1/routes/"+rid+"/sessions", studentToken, map[string]int{"case_count": 1, "questions_per_case": 31}, 422)
	result := call("POST", "/api/v1/routes/"+rid+"/sessions", studentToken, map[string]int{"case_count": 2, "questions_per_case": 30}, 201)
	sid := result["id"].(string)
	call("POST", "/api/v1/routes/"+rid+"/sessions", studentToken, map[string]int{"case_count": 1, "questions_per_case": 5}, 409)
	snapshot1 := call("GET", "/api/v1/sessions/"+sid, studentToken, nil, 200)
	snapshot2 := call("GET", "/api/v1/sessions/"+sid, studentToken, nil, 200)
	b1, _ := json.Marshal(snapshot1)
	b2, _ := json.Marshal(snapshot2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("GET modifica sesión")
	}
	if bytes.Contains(b1, []byte("correct_option_id")) {
		t.Fatal("clave expuesta")
	}
	persisted, e := LoadSession(ctx, ldb, sid, false)
	if e != nil {
		t.Fatal(e)
	}
	qid := persisted.CurrentQuestionID
	wrong := "A"
	if persisted.Question(qid).CorrectOptionID == wrong {
		wrong = "B"
	}
	input := AnswerInput{qid, wrong}
	key := "concurrent-first"
	var wg sync.WaitGroup
	results := make(chan json.RawMessage, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := app.Answer(ctx, sid, platform.DemoStudentID, key, input)
			if e != nil {
				errs <- e
			} else {
				results <- r
			}
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	var canonical map[string]any
	for r := range results {
		var v map[string]any
		json.Unmarshal(r, &v)
		if canonical == nil {
			canonical = v
		}
		b, _ := json.Marshal(v)
		expected, _ := json.Marshal(canonical)
		if !bytes.Equal(b, expected) {
			t.Fatal("idempotencia no reproduce resultado")
		}
	}
	if _, e = app.Answer(ctx, sid, platform.DemoStudentID, key, AnswerInput{qid, "C"}); e == nil {
		t.Fatal("clave reutilizada aceptada")
	}
	persisted, e = LoadSession(ctx, ldb, sid, false)
	if e != nil || len(persisted.Attempts) != 1 {
		t.Fatalf("intentos duplicados %v %d", e, len(persisted.Attempts))
	}
	// Una nueva lectura reconstruye el servicio desde SQL. Contenido puede caer
	// después de iniciar: todas las preguntas y claves viven en el snapshot.
	contentHTTP.Close()
	restarted := App{Store: Store{DB: ldb}, Config: domain.DefaultConfig(), Content: app.Content}
	down := false
	for len(persisted.Attempts) < 60 {
		q := persisted.Question(persisted.CurrentQuestionID)
		option := "A"
		if q.CorrectOptionID == option {
			option = "B"
		}
		before := persisted.Profiles[q.Competency].Difficulty
		r, e := restarted.Answer(ctx, sid, platform.DemoStudentID, domain.ID(), AnswerInput{q.ID, option})
		if e != nil {
			t.Fatal(e)
		}
		var out map[string]any
		if e = json.Unmarshal(r, &out); e != nil {
			t.Fatal(e)
		}
		if before == "intermediate" && out["difficulty_after"] == "basic" {
			down = true
		}
		persisted, e = LoadSession(ctx, ldb, sid, false)
		if e != nil {
			t.Fatal(e)
		}
	}
	if !down || persisted.Status != "completed" || persisted.EXP != 20 {
		t.Fatalf("down=%v status=%s exp=%d", down, persisted.Status, persisted.EXP)
	}
	if len(persisted.UsedCaseIDs) != 2 {
		t.Fatal("casos duplicados")
	}
	var count, total int
	if e = ldb.QueryRow(`SELECT count(*),sum(amount) FROM exp_movements WHERE session_id=$1`, sid).Scan(&count, &total); e != nil || count != 1 || total != 20 {
		t.Fatalf("EXP %v %d %d", e, count, total)
	}
	radar := call("GET", "/api/v1/students/"+platform.DemoStudentID+"/competencies?topic_id="+content.TopicID, studentToken, nil, 200)
	if len(radar["axes"].([]any)) != 5 {
		t.Fatal("pentágono incorrecto")
	}
	// Volver a levantar Contenido y probar from_zero, aciertos y publicación.
	contentHTTP = httptest.NewServer(content.API{Store: cs}.Handler())
	defer contentHTTP.Close()
	app.Content.BaseURL = contentHTTP.URL
	zero := domain.Route{ID: domain.ID(), StudentID: platform.DemoStudentID, Name: "Desde cero", DisciplineID: content.DisciplineID, SpecialtyID: content.SpecialtyID, TopicID: content.TopicID, Mode: "from_zero", InitialDifficulty: "basic"}
	_, e = ldb.Exec(`INSERT INTO routes(id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, zero.ID, zero.StudentID, zero.Name, zero.DisciplineID, zero.SpecialtyID, zero.TopicID, zero.Mode, zero.InitialDifficulty)
	if e != nil {
		t.Fatal(e)
	}
	s, e := app.CreateSession(ctx, zero, 1, 5)
	if e != nil {
		t.Fatal(e)
	}
	if s.Question(s.CurrentQuestionID).Difficulty != "basic" {
		t.Fatal("inicio cero no básico")
	}
	for i := 0; i < 5; i++ {
		q := s.Question(s.CurrentQuestionID)
		if _, e = app.Answer(ctx, s.ID, s.StudentID, domain.ID(), AnswerInput{q.ID, q.CorrectOptionID}); e != nil {
			t.Fatal(e)
		}
		s, e = LoadSession(ctx, ldb, s.ID, false)
		if e != nil {
			t.Fatal(e)
		}
	}
	if s.EXP != 70 {
		t.Fatal(s.EXP)
	}
	c, e := cs.Load(ctx, "20000000-0000-4000-8000-000000000001")
	if e != nil {
		t.Fatal(e)
	}
	if e = cs.SaveDraft(ctx, c, false); e == nil {
		t.Fatal("publicación editable")
	}
	if e = cs.Status(ctx, c.ID, "draft"); e != nil {
		t.Fatal(e)
	}
	c.Title = "Revisión nueva"
	if e = cs.SaveDraft(ctx, c, false); e != nil {
		t.Fatal(e)
	}
	if e = cs.Publish(ctx, c.ID); e != nil {
		t.Fatal(e)
	}
	bank, e := cs.Bank(ctx, content.TopicID)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range bank {
		if v.ID == c.ID && v.Version != 2 {
			t.Fatal("versión no incrementada")
		}
	}
	var old []byte
	if e = cdb.QueryRow(`SELECT snapshot FROM case_versions WHERE case_id=$1 AND version=1`, c.ID).Scan(&old); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(old), "Revisión nueva") {
		t.Fatal("versión anterior modificada")
	}
}
