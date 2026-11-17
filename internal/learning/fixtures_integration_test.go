package learning

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"odyss/internal/content"
	"odyss/internal/domain"
	"odyss/internal/platform"
	"odyss/migrations"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRetireFixturesPreservesHistoryAndRealSessions(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no configurado")
	}
	t.Setenv("SEED_SOFTWARE_FIXTURES", "true")
	t.Setenv("AUTH_DEMO_TOKENS", "true")
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	ctx := context.Background()
	cdb, ldb := integrationDB(t, admin, dsn, "content"), integrationDB(t, admin, dsn, "learning")
	cs, ls := content.Store{DB: cdb}, Store{DB: ldb}
	if err = cs.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err = ls.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	// Reproduce schemas and snapshots from before the transition.
	if _, err = cdb.Exec(`UPDATE cases SET editorial_metadata='{}' WHERE source_key LIKE 'DEMO-%'; UPDATE case_versions SET snapshot=snapshot-'editorial_metadata'; DELETE FROM schema_migrations WHERE version='003_fixture_provenance.sql'`); err != nil {
		t.Fatal(err)
	}
	if _, err = ldb.Exec(`ALTER TABLE sessions DROP CONSTRAINT sessions_status_check; ALTER TABLE sessions ADD CONSTRAINT sessions_status_check CHECK(status IN ('active','completed')); DELETE FROM schema_migrations WHERE version='005_cancelled_sessions.sql'`); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("../../data/clinical/prepared-bank.json")
	if os.IsNotExist(err) {
		t.Skip("private clinical bank not present")
	}
	if err != nil {
		t.Fatal(err)
	}
	bank, err := content.ReadPrepared(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range bank.Cases {
		if _, err = cs.ApplyPrepared(ctx, c, content.DisciplineID); err != nil {
			t.Fatal(err)
		}
	}
	ch := httptest.NewServer(content.API{Store: cs}.Handler())
	defer ch.Close()
	app := App{Store: ls, Content: ContentClient{BaseURL: ch.URL, Token: "local-service-token", HTTP: &http.Client{Timeout: time.Second}}, Config: domain.DefaultConfig()}
	createRoute := func(student, topic, specialty string) domain.Route {
		t.Helper()
		r := domain.Route{ID: domain.ID(), StudentID: student, TopicID: topic, SpecialtyID: specialty, DisciplineID: content.DisciplineID, Name: "Regression route", Mode: "from_zero", InitialDifficulty: "basic"}
		if _, e := ldb.Exec(`INSERT INTO routes(id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, r.ID, r.StudentID, r.Name, r.DisciplineID, r.SpecialtyID, r.TopicID, r.Mode, r.InitialDifficulty); e != nil {
			t.Fatal(e)
		}
		return r
	}
	fixtureRoute := createRoute(platform.DemoStudentID, content.TopicID, content.SpecialtyID)
	s, err := app.CreateSession(ctx, fixtureRoute, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	q := s.Question(s.CurrentQuestionID)
	input := AnswerInput{QuestionID: q.ID, OptionID: q.CorrectOptionID}
	if _, err = app.Answer(ctx, s.ID, s.StudentID, "committed", input); err != nil {
		t.Fatal(err)
	}
	var realTopic, realSpecialty string
	if err = cdb.QueryRow(`SELECT c.topic_id,t.specialty_id FROM cases c JOIN topics t ON t.id=c.topic_id WHERE c.source_key='C-013'`).Scan(&realTopic, &realSpecialty); err != nil {
		t.Fatal(err)
	}
	realRoute := createRoute(platform.OtherStudentID, realTopic, realSpecialty)
	real, err := app.CreateSession(ctx, realRoute, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	var snapshotsBefore, snapshotsAfter string
	const snapshotsSQL = `SELECT jsonb_agg(snapshot ORDER BY session_id,case_id)::text FROM session_content`
	if err = ldb.QueryRow(snapshotsSQL).Scan(&snapshotsBefore); err != nil {
		t.Fatal(err)
	}
	var versionsBefore, versionsAfter string
	const versionsSQL = `SELECT jsonb_agg(snapshot ORDER BY case_id,version)::text FROM case_versions`
	if err = cdb.QueryRow(versionsSQL).Scan(&versionsBefore); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEED_SOFTWARE_FIXTURES", "false")
	// Published fixtures must be excluded even before archiving runs.
	filtered, err := cs.Bank(ctx, content.TopicID)
	if err != nil || len(filtered) != 0 {
		t.Fatalf("legacy bank not filtered: %d %v", len(filtered), err)
	}
	topics := []content.Taxon{{ID: content.TopicID}, {ID: realTopic}}
	if err = cs.TopicAvailability(ctx, topics); err != nil {
		t.Fatal(err)
	}
	if topics[0].Practice.PublishedCases != 0 || topics[1].Practice.EligibleCases != 1 {
		t.Fatalf("availability: %+v", topics)
	}
	specialties, err := cs.Taxonomy(ctx, "specialties", content.DisciplineID, 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, taxon := range specialties {
		if taxon.ID == content.SpecialtyID {
			t.Fatal("fixture specialty visible")
		}
	}
	for i := 0; i < 2; i++ {
		if err = migrations.Apply(ctx, cdb, "content"); err != nil {
			t.Fatal(err)
		}
		if err = migrations.Apply(ctx, ldb, "learning"); err != nil {
			t.Fatal(err)
		}
		if err = cs.Seed(ctx); err != nil {
			t.Fatal(err)
		}
		if err = ls.Seed(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err = ldb.QueryRow(snapshotsSQL).Scan(&snapshotsAfter); err != nil {
		t.Fatal(err)
	}
	if err = cdb.QueryRow(versionsSQL).Scan(&versionsAfter); err != nil {
		t.Fatal(err)
	}
	if snapshotsBefore != snapshotsAfter || versionsBefore != versionsAfter {
		t.Fatal("immutable history changed")
	}
	retired, err := LoadSession(ctx, ldb, s.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if retired.Status != "cancelled" || len(retired.Attempts) != 1 || retired.EXP != domain.DefaultConfig().CorrectEXP || retired.CurrentQuestionID != "" {
		t.Fatalf("retired session: %+v", retired)
	}
	preserved, err := LoadSession(ctx, ldb, real.ID, false)
	if err != nil || preserved.Status != "active" || preserved.CurrentQuestionID != real.CurrentQuestionID {
		t.Fatal("real session affected", err)
	}
	oldRoute, err := LoadRoute(ctx, ldb, fixtureRoute.ID)
	if err != nil || !oldRoute.Archived {
		t.Fatal("fixture route not archived", err)
	}
	currentRoute, err := LoadRoute(ctx, ldb, realRoute.ID)
	if err != nil || currentRoute.Archived {
		t.Fatal("real route archived", err)
	}
	for _, key := range []string{"committed", "new-key"} {
		if _, err = app.Answer(ctx, s.ID, s.StudentID, key, input); err == nil {
			t.Fatal("cancelled session accepted answer")
		}
	}
	if _, err = app.PresentQuestion(ctx, s.ID, s.StudentID, q.ID); err == nil {
		t.Fatal("cancelled session accepted presentation")
	}
	var attempts, movements, idempotency, archived int
	if err = ldb.QueryRow(`SELECT (SELECT count(*) FROM attempts),(SELECT count(*) FROM exp_movements),(SELECT count(*) FROM idempotency)`).Scan(&attempts, &movements, &idempotency); err != nil {
		t.Fatal(err)
	}
	if attempts != 1 || movements != 1 || idempotency != 1 {
		t.Fatal("attempt history not preserved")
	}
	if err = cdb.QueryRow(`SELECT count(*) FROM cases WHERE status='archived'`).Scan(&archived); err != nil || archived != 6 {
		t.Fatal("fixtures not archived", err)
	}
	public := PublicSession(retired)
	if public["current_question"] != nil || public["current_case"] != nil || Summary(retired)["status"] != "cancelled" {
		t.Fatal("cancelled view contains current content")
	}
	// The cancelled filter is public, with the usual ownership checks.
	lh := httptest.NewServer(API{App: app}.Handler())
	defer lh.Close()
	req, _ := http.NewRequest("GET", lh.URL+"/api/v1/students/"+s.StudentID+"/sessions?status=cancelled", nil)
	req.Header.Set("Authorization", "Bearer local-student-token")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var listed struct {
		Items []map[string]any `json:"items"`
	}
	err = json.NewDecoder(res.Body).Decode(&listed)
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || len(listed.Items) != 1 {
		t.Fatal("cancelled filter failed", err)
	}
	// An archived route cannot be revived through the ordinary API.
	req, _ = http.NewRequest("POST", lh.URL+"/api/v1/routes/"+fixtureRoute.ID+"/sessions", bytes.NewBufferString(`{"case_count":1,"questions_per_case":0}`))
	req.Header.Set("Authorization", "Bearer local-student-token")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 409 {
		t.Fatalf("archived route status: %d", res.StatusCode)
	}
	nextRoute := createRoute(s.StudentID, realTopic, realSpecialty)
	next, err := app.CreateSession(ctx, nextRoute, 1, 0)
	if err != nil || next.Status != "active" || next.QuestionsPerCase != 4 {
		t.Fatal("real practice remains blocked", err)
	}
	if domain.IsSoftwareFixture(*next.Case(next.ActiveCaseID)) {
		t.Fatal("selected fixture")
	}
	// Exercise the internal command against this disposable database, before and
	// after a committed answer and its retry. Queries must not advance a session.
	var dbName string
	if err = ldb.QueryRow(`SELECT current_database()`).Scan(&dbName); err != nil {
		t.Fatal(err)
	}
	connection, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	connection.Path = "/" + dbName
	if _, err = ldb.Exec(`INSERT INTO accounts(student_id,email,password_hash) VALUES($1,'cli-observer@example.test','CLI_SECRET_HASH')`, next.StudentID); err != nil {
		t.Fatal(err)
	}
	queryStatus := func(selector, value string) map[string]any {
		t.Helper()
		command := exec.Command("python3", "../../scripts/interaction_status.py", selector, value, "--json")
		command.Env = append(os.Environ(), "INTERACTION_DATABASE_URL="+connection.String())
		data, e := command.CombinedOutput()
		if e != nil {
			t.Fatalf("interaction command: %v %s", e, data)
		}
		for _, secret := range []string{"CLI_SECRET_HASH", "correct_option_id", "initial_context", "context_blocks", "explanation"} {
			if strings.Contains(string(data), secret) {
				t.Fatal("internal status exposed editorial or account secrets", secret)
			}
		}
		var report map[string]any
		if e = json.Unmarshal(data, &report); e != nil {
			t.Fatal(e)
		}
		return report
	}
	before := queryStatus("--session", next.ID)
	if before["session"].(map[string]any)["answered"] != float64(0) {
		t.Fatal("status query advanced session")
	}
	if !reflect.DeepEqual(before, queryStatus("--email", "CLI-OBSERVER@example.test")) || !reflect.DeepEqual(before, queryStatus("--student", next.StudentID)) {
		t.Fatal("selectors disagree")
	}
	question := next.Question(next.CurrentQuestionID)
	response := AnswerInput{QuestionID: question.ID, OptionID: question.CorrectOptionID}
	if _, err = app.Answer(ctx, next.ID, next.StudentID, "observed-answer", response); err != nil {
		t.Fatal(err)
	}
	after := queryStatus("--session", next.ID)
	report := after["session"].(map[string]any)
	if report["answered"] != float64(1) || report["correct"] != float64(1) || report["exp"] != float64(next.Config.CorrectEXP) || report["persisted_exp"] != report["exp"] || report["idempotency_records"] != float64(1) || report["current_question_id"] == before["session"].(map[string]any)["current_question_id"] {
		t.Fatal("status query did not reflect the committed interaction", report)
	}
	if _, err = app.Answer(ctx, next.ID, next.StudentID, "observed-answer", response); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, queryStatus("--session", next.ID)) {
		t.Fatal("retry or status query changed stored interaction")
	}
}

func TestDefaultSeedHasNoSoftwareFixtures(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no configurado")
	}
	t.Setenv("SEED_SOFTWARE_FIXTURES", "false")
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	db := integrationDB(t, admin, dsn, "content")
	store := content.Store{DB: db}
	for i := 0; i < 2; i++ {
		if err = store.Seed(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	var cases int
	if err = db.QueryRow(`SELECT count(*) FROM cases`).Scan(&cases); err != nil || cases != 0 {
		t.Fatal("default seed generated cases", err)
	}
	var disciplines int
	if err = db.QueryRow(`SELECT count(*) FROM disciplines`).Scan(&disciplines); err != nil || disciplines != 1 {
		t.Fatal("base taxonomy missing", err)
	}
}
