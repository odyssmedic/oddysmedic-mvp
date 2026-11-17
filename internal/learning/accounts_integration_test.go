package learning

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"odyss/internal/auth"
	"odyss/internal/content"
	"odyss/internal/domain"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAccountsBrowserWorkflow(t *testing.T) {
	t.Setenv("SEED_SOFTWARE_FIXTURES", "true")
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no configurado")
	}
	t.Setenv("AUTH_DEMO_TOKENS", "false")
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	cdb := integrationDB(t, admin, dsn, "content")
	ldb := integrationDB(t, admin, dsn, "learning")
	cs := content.Store{DB: cdb}
	if err = cs.Seed(context.Background()); err != nil {
		t.Fatal(err)
	}
	contentHTTP := httptest.NewServer(content.API{Store: cs}.Handler())
	defer contentHTTP.Close()
	t.Setenv("PASSWORD_RECOVERY_ENABLED", "true")
	identity, err := auth.New(ldb, "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	app := App{Store: Store{DB: ldb}, Content: ContentClient{BaseURL: contentHTTP.URL, Token: "local-service-token", HTTP: &http.Client{Timeout: 2 * time.Second}}, Config: domain.DefaultConfig()}
	server := httptest.NewServer(API{App: app, Auth: identity}.Handler())
	defer server.Close()
	newClient := func() *http.Client { jar, _ := cookiejar.New(nil); return &http.Client{Jar: jar} }
	alice, bob := newClient(), newClient()
	call := func(client *http.Client, method, path string, body any, key, csrf string, status int) map[string]any {
		t.Helper()
		data, _ := json.Marshal(body)
		if body == nil {
			data = nil
		}
		req, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("X-CSRF-Token", csrf)
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		resp, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != status {
			t.Fatalf("%s %s = %d want %d: %s", method, path, resp.StatusCode, status, raw)
		}
		out := map[string]any{}
		if len(raw) > 0 {
			if e = json.Unmarshal(raw, &out); e != nil {
				t.Fatal(e)
			}
		}
		return out
	}
	getCSRF := func(client *http.Client) string {
		return call(client, "GET", "/api/v1/auth/csrf", nil, "", "", 200)["csrf_token"].(string)
	}
	body := func(email string) map[string]any {
		return map[string]any{"name": "Estudiante real", "email": email, "password": "test-password-12345", "stage": "fourth_year", "academic_year": 4, "university": "University", "career": "Medicina", "training_goal": "Diagnóstico", "entry_mode": "diagnostic", "discipline_id": content.DisciplineID, "specialty_ids": []string{content.SpecialtyID}}
	}
	call(alice, "GET", "/api/v1/public/disciplines", nil, "", "", 200)
	ac := getCSRF(alice)
	call(alice, "POST", "/api/v1/auth/register", body("alice@example.test"), "", "", 403)
	registered := call(alice, "POST", "/api/v1/auth/register", body("ALICE@example.test"), "", ac, 201)
	aid := registered["student_id"].(string)
	prefs := call(alice, "GET", "/api/v1/me/preferences", nil, "", "", 200)
	if prefs["profile"].(map[string]any)["university"] != "University" || len(prefs["enrollments"].([]any)) != 1 {
		t.Fatal(prefs)
	}

	ac = registered["csrf_token"].(string)
	bc := getCSRF(bob)
	registered = call(bob, "POST", "/api/v1/auth/register", body("bob@example.test"), "", bc, 201)
	bid := registered["student_id"].(string)
	bc = registered["csrf_token"].(string)
	if aid == bid {
		t.Fatal("same student for distinct accounts")
	}
	call(bob, "GET", "/api/v1/students/"+aid, nil, "", "", 403)
	call(alice, "GET", "/api/v1/auth/me", nil, "", "", 200)
	call(alice, "POST", "/api/v1/auth/register", body("alice@example.test"), "", ac, 409)
	var studentCount int
	if err = ldb.QueryRow(`SELECT count(*) FROM students`).Scan(&studentCount); err != nil || studentCount != 2 {
		t.Fatalf("registration did not roll back: %d %v", studentCount, err)
	}
	call(alice, "GET", "/api/v1/disciplines", nil, "", "", 200)
	call(alice, "GET", "/api/v1/specialties?discipline_id="+content.DisciplineID, nil, "", "", 200)
	call(alice, "GET", "/api/v1/topics?specialty_id="+content.SpecialtyID, nil, "", "", 200)
	route := call(alice, "POST", "/api/v1/routes", map[string]any{"name": "Ruta real", "mode": "from_zero", "discipline_id": content.DisciplineID, "specialty_id": content.SpecialtyID, "topic_id": content.TopicID}, "", ac, 201)
	rid := route["id"].(string)
	availability := call(alice, "GET", "/api/v1/routes/"+rid+"/availability", nil, "", "", 200)
	if availability["eligible_cases"] != float64(6) || availability["max_questions_per_case"] != float64(30) {
		t.Fatal(availability)
	}
	call(bob, "GET", "/api/v1/routes/"+rid+"/availability", nil, "", "", 403)
	// Reproduce a clinical topic containing only drafts and a route created by the old UI.
	pendingTopic, pendingCase, legacyRoute := domain.ID(), domain.ID(), domain.ID()
	if _, err = cdb.Exec(`INSERT INTO topics(id,specialty_id,name) VALUES($1,$2,'Pendiente de revisión')`, pendingTopic, content.SpecialtyID); err != nil {
		t.Fatal(err)
	}
	if _, err = cdb.Exec(`INSERT INTO cases(id,topic_id,source_key,title,initial_context,status) VALUES($1,$2,'pending-case','Caso pendiente','Contexto pendiente','draft')`, pendingCase, pendingTopic); err != nil {
		t.Fatal(err)
	}
	topics := call(alice, "GET", "/api/v1/topics?specialty_id="+content.SpecialtyID, nil, "", "", 200)
	for _, item := range topics["items"].([]any) {
		topic := item.(map[string]any)
		if topic["id"] == pendingTopic {
			p := topic["practice"].(map[string]any)
			if p["published_cases"] != float64(0) || p["eligible_cases"] != float64(0) {
				t.Fatal(p)
			}
		}
	}
	blocked := call(alice, "POST", "/api/v1/routes", map[string]any{"name": "Ruta pendiente", "mode": "from_zero", "discipline_id": content.DisciplineID, "specialty_id": content.SpecialtyID, "topic_id": pendingTopic}, "", ac, 422)
	if blocked["error"].(map[string]any)["message"] != "Este tema aún no tiene casos publicados para practicar." {
		t.Fatal(blocked)
	}
	if _, err = ldb.Exec(`INSERT INTO routes(id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty) VALUES($1,$2,'Ruta antigua sin contenido',$3,$4,$5,'from_zero','basic')`, legacyRoute, aid, content.DisciplineID, content.SpecialtyID, pendingTopic); err != nil {
		t.Fatal(err)
	}
	pendingAvailability := call(alice, "GET", "/api/v1/routes/"+legacyRoute+"/availability", nil, "", "", 200)
	if pendingAvailability["published_cases"] != float64(0) {
		t.Fatal(pendingAvailability)
	}
	call(alice, "POST", "/api/v1/routes/"+legacyRoute+"/sessions", map[string]int{"case_count": 1, "questions_per_case": 5}, "", ac, 422)
	path := "/api/v1/routes/" + rid + "/sessions"
	call(alice, "POST", path, map[string]int{"case_count": 1, "questions_per_case": 31}, "", ac, 422)
	session := call(alice, "POST", path, map[string]int{"case_count": 1, "questions_per_case": 5}, "", ac, 201)
	sid := session["id"].(string)
	call(bob, "GET", "/api/v1/sessions/"+sid, nil, "", "", 403)
	call(alice, "POST", path, map[string]int{"case_count": 1, "questions_per_case": 5}, "", ac, 409)
	listed := call(alice, "GET", "/api/v1/students/"+aid+"/sessions?status=active&route_id="+rid, nil, "", "", 200)
	if len(listed["items"].([]any)) != 1 {
		t.Fatal("active session missing")
	}
	for i := 0; i < 5; i++ {
		raw, _ := json.Marshal(session)
		if bytes.Contains(raw, []byte("correct_option_id")) || bytes.Contains(raw, []byte("explanation")) {
			t.Fatal("answer leaked")
		}
		q := session["current_question"].(map[string]any)
		options := q["options"].([]any)
		if len(options) != 4 {
			t.Fatalf("alternatives = %d", len(options))
		}
		input := map[string]any{"question_id": q["id"], "option_id": "A"}
		key := fmt.Sprintf("browser-%d", i)
		response := call(alice, "POST", "/api/v1/sessions/"+sid+"/answers", input, key, ac, 200)
		repeated := call(alice, "POST", "/api/v1/sessions/"+sid+"/answers", input, key, ac, 200)
		a, _ := json.Marshal(response)
		b, _ := json.Marshal(repeated)
		if !bytes.Equal(a, b) {
			t.Fatal("idempotency did not replay")
		}
		call(alice, "POST", "/api/v1/sessions/"+sid+"/answers", map[string]any{"question_id": q["id"], "option_id": "B"}, key, ac, 409)
		session = call(alice, "GET", "/api/v1/sessions/"+sid, nil, "", "", 200)
	}
	summary := call(alice, "GET", "/api/v1/sessions/"+sid+"/summary", nil, "", "", 200)
	if summary["answers"] != float64(5) || summary["status"] != "completed" {
		t.Fatal(summary)
	}
	bp := call(bob, "GET", "/api/v1/students/"+bid, nil, "", "", 200)
	if bp["total_exp"] != float64(0) {
		t.Fatal("shared EXP")
	}
	call(alice, "POST", "/api/v1/auth/forgot-password", map[string]string{"email": "alice@example.test"}, "", ac, 202)
	var mailBody string
	if err = ldb.QueryRow(`SELECT body FROM mail_outbox WHERE recipient='alice@example.test'`).Scan(&mailBody); err != nil {
		t.Fatal(err)
	}
	token := strings.Split(strings.Split(mailBody, "#token=")[1], "\r\n")[0]
	if _, err = ldb.Exec(`UPDATE password_resets SET expires_at=now()-interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	call(alice, "POST", "/api/v1/auth/reset-password", map[string]string{"token": token, "password": "replacement-password-123"}, "", ac, 400)
	if _, err = ldb.Exec(`UPDATE password_resets SET expires_at=now()+interval '30 minutes'`); err != nil {
		t.Fatal(err)
	}
	// Reset links only permit one use; old credentials and sessions must be revoked.
	call(alice, "POST", "/api/v1/auth/reset-password", map[string]string{"token": token, "password": "replacement-password-123"}, "", ac, 200)
	call(alice, "GET", "/api/v1/auth/me", nil, "", "", 401)
	ac = getCSRF(alice)
	call(alice, "POST", "/api/v1/auth/reset-password", map[string]string{"token": token, "password": "replacement-password-123"}, "", ac, 400)
	call(alice, "POST", "/api/v1/auth/login", map[string]string{"email": "alice@example.test", "password": "test-password-12345"}, "", ac, 401)
	logged := call(alice, "POST", "/api/v1/auth/login", map[string]string{"email": "alice@example.test", "password": "replacement-password-123"}, "", ac, 200)
	ac = logged["csrf_token"].(string)
	call(alice, "GET", "/api/v1/sessions/"+sid, nil, "", "", 200)
	call(alice, "POST", "/api/v1/auth/logout", nil, "", ac, 204)
	call(alice, "GET", "/api/v1/auth/me", nil, "", "", 401)
	// Demonstration student tokens must be disabled by default for the connected UI.
	req, _ := http.NewRequest("GET", server.URL+"/api/v1/routes", nil)
	req.Header.Set("Authorization", "Bearer local-student-token")
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatal("demo token accepted")
	}
	// Verify the rate limiter is persisted and rejects password guessing.
	ac = getCSRF(alice)
	_, err = ldb.Exec(`INSERT INTO auth_rate_limits(bucket,attempts,expires_at) SELECT encode(sha256(convert_to('login:email:limited@example.test','UTF8')),'hex'),30,now()+interval '15 minutes'`)
	if err != nil {
		t.Fatal(err)
	}
	call(alice, "POST", "/api/v1/auth/login", map[string]string{"email": "limited@example.test", "password": "incorrect-password"}, "", ac, 429)
}

func TestFixtureUpgradePreservesPublishedVersions(t *testing.T) {
	t.Setenv("SEED_SOFTWARE_FIXTURES", "true")
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no configurado")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	db := integrationDB(t, admin, dsn, "content")
	store := content.Store{DB: db}
	ctx := context.Background()
	if err = store.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	bank, err := store.Bank(ctx, content.TopicID)
	if err != nil {
		t.Fatal(err)
	}
	legacy := bank[0]
	for i := range legacy.Questions {
		legacy.Questions[i].Options = legacy.Questions[i].Options[:3]
	}
	if err = store.Status(ctx, legacy.ID, "draft"); err != nil {
		t.Fatal(err)
	}
	if err = store.SaveDraft(ctx, legacy, false); err != nil {
		t.Fatal(err)
	}
	if err = store.Publish(ctx, legacy.ID); err != nil {
		t.Fatal(err)
	}
	var before, after []byte
	if err = db.QueryRow(`SELECT snapshot FROM case_versions WHERE case_id=$1 AND version=2`, legacy.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err = store.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err = store.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT snapshot FROM case_versions WHERE case_id=$1 AND version=2`, legacy.ID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("historical published version was edited")
	}
	current, err := store.Load(ctx, legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Version != 3 {
		t.Fatalf("upgrade was not idempotent: %d", current.Version)
	}
	for _, q := range current.Questions {
		if len(q.Options) != 4 {
			t.Fatal("four alternatives missing")
		}
	}
}
