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
	"reflect"
	"testing"
	"time"
)

type integrationPredictor struct {
	version     string
	unavailable bool
}

func (p *integrationPredictor) Predict(events []neural.Event, expected string) (neural.Prediction, error) {
	if p.unavailable {
		return neural.Prediction{}, context.DeadlineExceeded
	}
	probs := map[string]map[string]float64{}
	for _, c := range domain.Competencies {
		probs[c] = map[string]float64{"basic": .7, "intermediate": .5, "advanced": .3}
	}
	return neural.Prediction{ModelVersion: p.version, TrainingSource: "synthetic_demo", HistoryLength: len(events), Probabilities: probs}, nil
}

// La base desechable permite comprobar snapshot, auditoría y respaldo con SQL real.
func TestIntegrationNeuralHistory(t *testing.T) {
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
	ch := httptest.NewServer(content.API{Store: cs}.Handler())
	defer ch.Close()
	cfg := domain.DefaultConfig()
	cfg.RecommendationMode = "hybrid_lstm"
	p := &integrationPredictor{version: "lstm-test-v1"}
	app := App{Store: ls, Config: cfg, Content: ContentClient{BaseURL: ch.URL, Token: "local-service-token", HTTP: &http.Client{Timeout: time.Second}}, Recommender: neural.HybridRecommender{Predictor: p}}
	route := domain.Route{ID: domain.ID(), StudentID: platform.DemoStudentID, Name: "LSTM integration", DisciplineID: content.DisciplineID, SpecialtyID: content.SpecialtyID, TopicID: content.TopicID, Mode: "custom", InitialDifficulty: "intermediate"}
	_, err = ldb.Exec(`INSERT INTO routes(id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, route.ID, route.StudentID, route.Name, route.DisciplineID, route.SpecialtyID, route.TopicID, route.Mode, route.InitialDifficulty)
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.CreateSession(ctx, route, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if s.Config.NeuralModelVersion != "" || s.Decisions[0].Neural.Status != "cold_start" {
		t.Fatal("inicio sin historial debe usar reglas sin fijar un modelo todavía")
	}
	for i := 0; i < 5; i++ {
		q := s.Question(s.CurrentQuestionID)
		key := domain.ID()
		in := AnswerInput{q.ID, q.CorrectOptionID}
		first, e := app.Answer(ctx, s.ID, s.StudentID, key, in)
		if e != nil {
			t.Fatal(e)
		}
		again, e := app.Answer(ctx, s.ID, s.StudentID, key, in)
		var original, replay any
		json.Unmarshal(first, &original)
		json.Unmarshal(again, &replay)
		if e != nil || !reflect.DeepEqual(original, replay) {
			t.Fatal("reintento alteró resultado")
		}
		s, err = LoadSession(ctx, ldb, s.ID, false)
		if err != nil {
			t.Fatal(err)
		}
	}
	if s.Config.NeuralModelVersion != "lstm-test-v1" || s.EXP != 70 || s.Decisions[2].Neural.Status != "used" {
		t.Fatal("no conservó modelo/evidencia/EXP")
	}
	s, err = app.CreateSession(ctx, route, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.History) != 5 || s.Decisions[0].Neural.HistoryLength != 5 || s.Decisions[0].Neural.Status != "used" {
		t.Fatal("historial previo no congelado")
	}
	p.version = "lstm-test-v2"
	q := s.Question(s.CurrentQuestionID)
	if _, err = app.Answer(ctx, s.ID, s.StudentID, domain.ID(), AnswerInput{q.ID, q.CorrectOptionID}); err != nil {
		t.Fatal(err)
	}
	s, err = LoadSession(ctx, ldb, s.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if s.Config.NeuralModelVersion != "lstm-test-v1" || s.Decisions[len(s.Decisions)-1].Neural.Status != "fallback" {
		t.Fatal("cambio de versión no produjo respaldo")
	}
	p.unavailable = true
	ch.Close()
	q = s.Question(s.CurrentQuestionID)
	if _, err = app.Answer(ctx, s.ID, s.StudentID, domain.ID(), AnswerInput{q.ID, q.CorrectOptionID}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(API{App: app}.Handler())
	defer server.Close()
	get := func(path, token string, want int) map[string]any {
		t.Helper()
		req, _ := http.NewRequest("GET", server.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s %d want %d", path, res.StatusCode, want)
		}
		out := map[string]any{}
		json.NewDecoder(res.Body).Decode(&out)
		return out
	}
	audit := get("/api/v1/sessions/"+s.ID+"/decisions", "local-student-token", 200)
	if len(audit["items"].([]any)) != 3 {
		t.Fatal("auditoría no coincide")
	}
	get("/api/v1/sessions/"+s.ID+"/decisions", "local-other-token", 403)
	get("/api/v1/students/"+s.StudentID+"/sessions?status=active", "local-other-token", 403)
	active := get("/api/v1/students/"+s.StudentID+"/sessions?status=active", "local-student-token", 200)
	if len(active["items"].([]any)) != 1 {
		t.Fatal("recuperación no coincide")
	}
	get("/api/v1/admin/training-data", "local-student-token", 403)
	export := get("/api/v1/admin/training-data", "local-admin-token", 200)
	if export["source"] != "fixture_attempts" || export["event_count"] != float64(7) {
		t.Fatal("export no identifica fixture")
	}
	sequences := export["sequences"].([]any)
	if sequences[0].(map[string]any)["learner_key"] == s.StudentID {
		t.Fatal("UUID sin seudonimizar")
	}
}
