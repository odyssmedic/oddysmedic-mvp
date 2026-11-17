package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"odyss/internal/content"
	"odyss/internal/domain"
	"odyss/internal/neural"
	"odyss/internal/platform"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPreparedClinicalBankAndAutomaticSessions(t *testing.T) {
	t.Setenv("SEED_SOFTWARE_FIXTURES", "false")
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no configurado")
	}
	t.Setenv("AUTH_DEMO_TOKENS", "false")
	path := os.Getenv("TEST_CLINICAL_BANK_PATH")
	if path == "" {
		path = "../../data/clinical/prepared-bank.json"
	}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		t.Skip("private clinical bank not present")
	}
	if err != nil {
		t.Fatal(err)
	}
	bank, err := content.ReadPrepared(file)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	cdb := integrationDB(t, admin, dsn, "content")
	ldb := integrationDB(t, admin, dsn, "learning")
	ctx := context.Background()
	cs := content.Store{DB: cdb}
	ls := Store{DB: ldb}
	if err = cs.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if err = ls.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = ldb.Exec(`INSERT INTO students(id,name,stage) VALUES($1,'Clinical test','intern')`, platform.DemoStudentID); err != nil {
		t.Fatal(err)
	}
	// Simulate a previously imported draft with different database identities.
	legacyJSON, _ := json.Marshal(bank.Cases[0])
	var legacy domain.Case
	json.Unmarshal(legacyJSON, &legacy)
	legacy.ID = domain.ID()
	legacy.Demo = false
	legacyTopic, legacySpecialty := domain.ID(), domain.ID()
	legacy.TopicID = legacyTopic
	if _, err = cdb.Exec(`INSERT INTO specialties(id,discipline_id,name) VALUES($1,$2,'Endocrinología')`, legacySpecialty, content.DisciplineID); err != nil {
		t.Fatal(err)
	}
	if _, err = cdb.Exec(`INSERT INTO topics(id,specialty_id,name) VALUES($1,$2,'Diabetes tipo 2')`, legacyTopic, legacySpecialty); err != nil {
		t.Fatal(err)
	}
	remap := map[string]string{}
	for i := range legacy.Questions {
		q := &legacy.Questions[i]
		newID := domain.ID()
		remap[q.ID] = newID
		q.ID = newID
		q.CaseID = legacy.ID
	}
	for i := range legacy.Questions {
		for j, id := range legacy.Questions[i].Requires {
			legacy.Questions[i].Requires[j] = remap[id]
		}
	}
	for i := range legacy.Blocks {
		for j, id := range legacy.Blocks[i].After {
			legacy.Blocks[i].After[j] = remap[id]
		}
	}
	if err = cs.SaveDraft(ctx, legacy, true); err != nil {
		t.Fatal(err)
	}
	for _, c := range bank.Cases {
		changed, e := cs.ApplyPrepared(ctx, c, content.DisciplineID)
		if e != nil || !changed {
			t.Fatalf("%s %v %v", c.SourceKey, changed, e)
		}
		changed, e = cs.ApplyPrepared(ctx, c, content.DisciplineID)
		if e != nil || changed {
			t.Fatalf("reimport %s %v %v", c.SourceKey, changed, e)
		}
	}
	preservedIdentity, e := cs.Load(ctx, legacy.ID)
	if e != nil {
		t.Fatal(e)
	}
	if preservedIdentity.Questions[0].ID != legacy.Questions[0].ID || !preservedIdentity.Demo {
		t.Fatal("draft identity or review flags not preserved")
	}
	ch := httptest.NewServer(content.API{Store: cs}.Handler())
	defer ch.Close()
	predictor := neural.Predictor(&integrationPredictor{version: "clinical-integration-model"})
	if url := os.Getenv("TEST_LSTM_URL"); url != "" {
		predictor = &neural.Client{BaseURL: url, Token: platform.Env("LSTM_SERVICE_TOKEN", "local-lstm-token"), HTTP: &http.Client{Timeout: 1500 * time.Millisecond}}
	}
	cfg := domain.DefaultConfig()
	cfg.RecommendationMode = "hybrid_lstm"
	app := App{Store: ls, Content: ContentClient{BaseURL: ch.URL, Token: "local-service-token", HTTP: &http.Client{Timeout: 3 * time.Second}}, Config: cfg, Recommender: neural.HybridRecommender{Predictor: predictor}}
	makeRoute := func(topic, specialty string) domain.Route {
		r := domain.Route{ID: domain.ID(), StudentID: platform.DemoStudentID, Name: "Banco clínico", DisciplineID: content.DisciplineID, SpecialtyID: specialty, TopicID: topic, Mode: "from_zero", InitialDifficulty: "basic"}
		_, e := ldb.Exec(`INSERT INTO routes(id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty) VALUES($1,$2,$3,$4,$5,$6,'from_zero','basic')`, r.ID, r.StudentID, r.Name, r.DisciplineID, r.SpecialtyID, r.TopicID)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	complete := func(s domain.Session, sourceKey string) domain.Session {
		expected := s.QuestionsPerCase
		for i := 0; i < expected; i++ {
			q := s.Question(s.CurrentQuestionID)
			if q.SourceKey != []string{"P1", "P2", "P3", "P4", "P5"}[i] {
				t.Fatalf("clinical sequence changed: %s %s", sourceKey, q.SourceKey)
			}
			view, _ := json.Marshal(PublicSession(s))
			if strings.Contains(string(view), "correct_option_id") {
				t.Fatal("answer key leaked")
			}
			if sourceKey == "C-013" && i < 2 && strings.Contains(string(view), "Aldosterona por inmunoensayo: 14") {
				t.Fatal("screening result shown before it was ordered")
			}
			if sourceKey == "C-003" && i < 3 && strings.Contains(string(view), "pH venoso: 7.34") {
				t.Fatal("future resolution revealed")
			}
			if sourceKey == "C-010" && i == 0 && strings.Contains(string(view), "junto al desayuno") {
				t.Fatal("interview disclosed before question")
			}
			if i >= 2 && s.Decisions[len(s.Decisions)-1].Neural.Status != "used" {
				t.Fatalf("LSTM not used: %s %+v", sourceKey, s.Decisions[len(s.Decisions)-1].Neural)
			}
			// Reading previous feedback must not contribute to this question's time.
			if _, e := ldb.Exec(`UPDATE sessions SET presented_at=now()-interval '1 hour' WHERE id=$1`, s.ID); e != nil {
				t.Fatal(e)
			}
			presented, e := app.PresentQuestion(ctx, s.ID, s.StudentID, q.ID)
			if e != nil {
				t.Fatal(e)
			}
			againPresented, e := app.PresentQuestion(ctx, s.ID, s.StudentID, q.ID)
			if e != nil || !againPresented.Equal(presented) {
				t.Fatal("refresh reset presentation time")
			}
			if _, e = app.PresentQuestion(ctx, s.ID, platform.OtherStudentID, q.ID); e == nil {
				t.Fatal("presentation from another student accepted")
			}
			key := domain.ID()
			input := AnswerInput{q.ID, q.CorrectOptionID}
			first, e := app.Answer(ctx, s.ID, s.StudentID, key, input)
			if e != nil {
				t.Fatal(e)
			}
			again, e := app.Answer(ctx, s.ID, s.StudentID, key, input)
			if e != nil {
				t.Fatal(e)
			}
			var a, b any
			json.Unmarshal(first, &a)
			json.Unmarshal(again, &b)
			ja, _ := json.Marshal(a)
			jb, _ := json.Marshal(b)
			if string(ja) != string(jb) {
				t.Fatal("clinical retry changed result")
			}
			s, e = LoadSession(ctx, ldb, s.ID, false)
			if e != nil {
				t.Fatal(e)
			}
		}
		for _, a := range s.Attempts {
			if a.DurationMS >= 60*60*1000 {
				t.Fatal("previous feedback time included")
			}
		}
		if s.Status != "completed" || len(s.Attempts) != expected {
			t.Fatal("incomplete clinical session")
		}
		return s
	}
	total := 0
	for _, c := range bank.Cases {
		var topic, specialty string
		if err = cdb.QueryRow(`SELECT c.topic_id,t.specialty_id FROM cases c JOIN topics t ON t.id=c.topic_id WHERE c.source_key=$1`, c.SourceKey).Scan(&topic, &specialty); err != nil {
			t.Fatal(err)
		}
		route := makeRoute(topic, specialty)
		s, e := app.CreateSession(ctx, route, 1, 0)
		if e != nil {
			t.Fatal(e)
		}
		if s.QuestionsPerCase != len(c.Questions) {
			t.Fatalf("quota %s %d != %d", c.SourceKey, s.QuestionsPerCase, len(c.Questions))
		}
		complete(s, c.SourceKey)
		total += len(c.Questions)
	}
	if total != 95 {
		t.Fatalf("clinical questions: %d", total)
	}
	var integral, specialty string
	if err = cdb.QueryRow(`SELECT id,specialty_id FROM topics WHERE name='Recorrido integral de Endocrinología'`).Scan(&integral, &specialty); err != nil {
		t.Fatal(err)
	}
	shared, e := cs.Bank(ctx, integral)
	if e != nil || len(shared) != 25 {
		t.Fatalf("shared bank %d %v", len(shared), e)
	}
	route := makeRoute(integral, specialty)
	first, e := app.CreateSession(ctx, route, 1, 0)
	if e != nil {
		t.Fatal(e)
	}
	complete(first, first.Case(first.ActiveCaseID).SourceKey)
	second, e := app.CreateSession(ctx, route, 1, 0)
	if e != nil {
		t.Fatal(e)
	}
	if len(second.History) != first.QuestionsPerCase || second.Decisions[0].CaseSelection == nil || second.Decisions[0].CaseSelection.CandidateCount != 25 || second.Decisions[0].CaseSelection.Neural.Status != "used" {
		t.Fatalf("curriculum adaptation: %+v", second.Decisions[0])
	}
	complete(second, second.Case(second.ActiveCaseID).SourceKey)
	// Changing a prepared version must preserve historical snapshots and question IDs.
	c := bank.Cases[0]
	var id string
	var oldSnapshot []byte
	if err = cdb.QueryRow(`SELECT id FROM cases WHERE source_key=$1`, c.SourceKey).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err = cdb.QueryRow(`SELECT snapshot FROM case_versions WHERE case_id=$1 AND version=1`, id).Scan(&oldSnapshot); err != nil {
		t.Fatal(err)
	}
	oldCase, e := cs.Load(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	c.EditorialMetadata["prepared_fingerprint"] += "-revision"
	c.Questions[0].Feedback += " Revisión técnica."
	if changed, e := cs.ApplyPrepared(ctx, c, content.DisciplineID); e != nil || !changed {
		t.Fatalf("revision %v %v", changed, e)
	}
	updated, e := cs.Load(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	if updated.Version != 2 || updated.Questions[0].ID != oldCase.Questions[0].ID {
		t.Fatal("content identity/version changed incorrectly")
	}
	var preserved []byte
	if err = cdb.QueryRow(`SELECT snapshot FROM case_versions WHERE case_id=$1 AND version=1`, id).Scan(&preserved); err != nil || string(preserved) != string(oldSnapshot) {
		t.Fatal("historical clinical snapshot edited")
	}
}
