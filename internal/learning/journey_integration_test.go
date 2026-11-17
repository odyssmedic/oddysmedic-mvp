package learning

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"odyss/internal/content"
	"odyss/internal/domain"
	"odyss/internal/neural"
	"odyss/internal/platform"
	"os"
	"reflect"
	"testing"
	"time"
)

type recordingPredictor struct{ batches [][]neural.Event }

func (p *recordingPredictor) Predict(events []neural.Event, version string) (neural.Prediction, error) {
	p.batches = append(p.batches, events)
	return (&integrationPredictor{version: "journey-test"}).Predict(events, version)
}
func TestJourneyMultiTopicPersistenceAndRetry(t *testing.T) {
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
	if _, err = cdb.Exec(`UPDATE cases SET status='archived'`); err != nil {
		t.Fatal(err)
	}
	topic2 := domain.ID()
	if _, err = cdb.Exec(`INSERT INTO topics(id,specialty_id,name) VALUES($1,$2,'Segundo tema')`, topic2, content.SpecialtyID); err != nil {
		t.Fatal(err)
	}
	for i, topic := range []string{content.TopicID, topic2} {
		c := domain.Case{ID: domain.ID(), TopicID: topic, SourceKey: domain.ID(), Title: "Patient", InitialContext: "Context", Status: "draft"}
		comp := []string{"diagnosis", "treatment_dosing"}[i]
		for j := 0; j < 3; j++ {
			q := domain.Question{ID: domain.ID(), CaseID: c.ID, SourceKey: domain.ID(), Type: "single_choice", Status: "draft", Prompt: "Question", Difficulty: "basic", Competency: comp, Options: []domain.Option{{ID: "A", Text: "Yes"}, {ID: "B", Text: "No"}}, CorrectOptionID: "A", Explanation: "Explanation", Feedback: "Feedback", Source: "Software fixture"}
			if j > 0 {
				q.Requires = []string{c.Questions[j-1].ID}
			}
			c.Questions = append(c.Questions, q)
		}
		if err = cs.SaveDraft(ctx, c, true); err != nil {
			t.Fatal(err)
		}
		if err = cs.Publish(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	ch := httptest.NewServer(content.API{Store: cs}.Handler())
	defer ch.Close()
	predictor := &recordingPredictor{}
	cfg := domain.DefaultConfig()
	cfg.RecommendationMode = "hybrid_lstm"
	app := App{Store: ls, Content: ContentClient{BaseURL: ch.URL, Token: "local-service-token", HTTP: &http.Client{Timeout: time.Second}}, Config: cfg, Recommender: neural.HybridRecommender{Predictor: predictor}}
	server := httptest.NewServer(API{App: app}.Handler())
	defer server.Close()
	call := func(method, path, token string, body any, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != status {
			t.Fatalf("%s: %d %s", path, resp.StatusCode, raw)
		}
		out := map[string]any{}
		if len(raw) > 0 {
			if e = json.Unmarshal(raw, &out); e != nil {
				t.Fatal(e)
			}
		}
		return out
	}
	token := "local-student-token"
	call("POST", "/api/v1/me/enrollments", token, map[string]any{"discipline_id": content.DisciplineID, "specialty_ids": []string{content.SpecialtyID}}, 204)
	prefs := call("GET", "/api/v1/me/preferences", token, nil, 200)
	if len(prefs["enrollments"].([]any)) != 1 {
		t.Fatal(prefs)
	}
	proposed := call("POST", "/api/v1/session-proposals", token, map[string]any{"kind": "diagnostic", "discipline_id": content.DisciplineID, "specialty_ids": []string{content.SpecialtyID}}, 201)
	if proposed["case_count"] != float64(2) || proposed["total_questions"] != float64(4) {
		t.Fatal(proposed)
	}
	pid := proposed["id"].(string)
	call("POST", "/api/v1/session-proposals/"+pid+"/start", "local-other-token", nil, 404)
	started := call("POST", "/api/v1/session-proposals/"+pid+"/start", token, nil, 201)
	id := started["id"].(string)
	replay := call("POST", "/api/v1/session-proposals/"+pid+"/start", token, nil, 200)
	if replay["id"] != id {
		t.Fatal("Start duplicated session")
	}
	for i := 0; i < 4; i++ {
		s, e := LoadSession(ctx, ldb, id, false)
		if e != nil {
			t.Fatal(e)
		}
		if len(s.History) != 0 {
			t.Fatal("Another topic entered frozen history")
		}
		q := s.Question(s.CurrentQuestionID)
		key := domain.ID()
		in := AnswerInput{QuestionID: q.ID, OptionID: q.CorrectOptionID}
		first, e := app.Answer(ctx, id, s.StudentID, key, in)
		if e != nil {
			t.Fatal(e)
		}
		again, e := app.Answer(ctx, id, s.StudentID, key, in)
		var firstValue, againValue any
		json.Unmarshal(first, &firstValue)
		json.Unmarshal(again, &againValue)
		if e != nil || !reflect.DeepEqual(firstValue, againValue) {
			t.Fatal("Retry changed result", e)
		}
	}
	s, err := LoadSession(ctx, ldb, id, false)
	if err != nil || s.Status != "completed" || len(s.Attempts) != 4 || s.TotalQuestions() != 4 {
		t.Fatal(s, err)
	}
	var topicCount, total int
	if err = ldb.QueryRow(`SELECT count(DISTINCT topic_id),count(*) FROM attempts WHERE session_id=$1`, id).Scan(&topicCount, &total); err != nil || topicCount != 2 || total != 4 {
		t.Fatal(topicCount, total, err)
	}
	var sum int
	if err = ldb.QueryRow(`SELECT sum(answers) FROM mastery WHERE student_id=$1`, s.StudentID).Scan(&sum); err != nil || sum != 4 {
		t.Fatal(sum, err)
	}
	progress := call("GET", "/api/v1/me/progress?topic_id="+topic2, token, nil, 200)
	if progress["answers"] != float64(2) {
		t.Fatal(progress)
	}
	if len(predictor.batches) != 0 {
		t.Fatal("Two unrelated topic histories were mixed to activate LSTM")
	}
	if _, err = ldb.Exec(`UPDATE students SET data_origin='stakeholder_demo' WHERE id=$1`, platform.DemoStudentID); err != nil {
		t.Fatal(err)
	}
	exported := call("GET", "/api/v1/admin/training-data", "local-admin-token", nil, 200)
	if exported["event_count"] != float64(0) {
		t.Fatal("Demo data entered training export", exported)
	}
}
