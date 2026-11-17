package neural

import (
	"errors"
	"math"
	"odyss/internal/domain"
	"reflect"
	"testing"
)

type stubPredictor struct {
	err     error
	invalid bool
	history int
	version string
}

func (p stubPredictor) Predict(events []Event, _ string) (Prediction, error) {
	if p.err != nil {
		return Prediction{}, p.err
	}
	out := Prediction{ModelVersion: "test-model", TrainingSource: "synthetic_demo", HistoryLength: len(events), Probabilities: map[string]map[string]float64{}}
	if p.version != "" {
		out.ModelVersion = p.version
	}
	for _, c := range domain.Competencies {
		out.Probabilities[c] = map[string]float64{}
		for _, d := range domain.Difficulties {
			out.Probabilities[c][d] = .9
		}
	}
	out.Probabilities["treatment_dosing"]["basic"] = .05
	if p.invalid {
		out.Probabilities["diagnosis"]["basic"] = math.NaN()
	}
	return out, nil
}
func session() domain.Session {
	s := domain.Session{Config: domain.DefaultConfig(), Profiles: map[string]domain.Mastery{}, Exposure: map[string]int{}, ActiveCaseID: "c", Bank: []domain.Case{{ID: "c"}}, History: []domain.Attempt{{Correct: true, Competency: "diagnosis", Difficulty: "basic"}, {Correct: false, Competency: "treatment_dosing", Difficulty: "basic"}}}
	s.Config.RecommendationMode = "hybrid_lstm"
	for _, c := range domain.Competencies {
		s.Profiles[c] = domain.NewMastery("basic")
		s.Bank[0].Questions = append(s.Bank[0].Questions, domain.Question{ID: c, CaseID: "c", Competency: c, Difficulty: "basic", Type: "single_choice", Status: "published"})
	}
	return s
}
func TestHybridBlendsWithoutChangingMastery(t *testing.T) {
	s := session()
	profiles := map[string]domain.Mastery{}
	for k, v := range s.Profiles {
		profiles[k] = v
	}
	baseline, _ := domain.Select(&s, 41)
	d, err := (HybridRecommender{stubPredictor{}}).Recommend(s, 41)
	if err != nil {
		t.Fatal(err)
	}
	if d.Neural.Status != "used" || d.Weights["treatment_dosing"] <= baseline.Weights["treatment_dosing"] {
		t.Fatalf("%+v", d)
	}
	if !reflect.DeepEqual(s.Profiles, profiles) {
		t.Fatal("LSTM modificó las notas")
	}
	sum := 0.0
	for _, w := range d.Weights {
		sum += w
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Fatal(sum)
	}
}
func TestHybridFallbackAndPinning(t *testing.T) {
	for _, p := range []stubPredictor{{err: errors.New("offline")}, {invalid: true}, {version: "changed"}} {
		s := session()
		s.Config.NeuralModelVersion = "test-model"
		d, err := (HybridRecommender{p}).Recommend(s, 12)
		if err != nil || d.Neural.Status != "fallback" {
			t.Fatalf("%+v %v", d, err)
		}
		b, _ := domain.Select(&s, 12)
		if d.QuestionID != b.QuestionID || !reflect.DeepEqual(d.Weights, b.Weights) {
			t.Fatal("fallback no conserva reglas")
		}
	}
}
func TestColdStartAndRulesMode(t *testing.T) {
	s := session()
	s.History = nil
	d, _ := (HybridRecommender{stubPredictor{}}).Recommend(s, 14)
	if d.Neural.Status != "cold_start" {
		t.Fatal(d)
	}
	s.Config.RecommendationMode = "rules"
	d, _ = (HybridRecommender{stubPredictor{err: errors.New("no debe llamarse")}}).Recommend(s, 14)
	if d.Neural != nil {
		t.Fatal("modo rules usó modelo")
	}
}
func TestHybridPreservesDependenciesAndStreak(t *testing.T) {
	s := session()
	s.Bank[0].Questions[3].Requires = []string{"unanswered"}
	s.Attempts = []domain.Attempt{{QuestionID: "old1", Competency: "diagnosis"}, {QuestionID: "old2", Competency: "diagnosis"}}
	d, _ := (HybridRecommender{stubPredictor{}}).Recommend(s, 19)
	if domain.Contains(d.CandidateIDs, "treatment_dosing") || domain.Contains(d.CandidateIDs, "diagnosis") {
		t.Fatal("modelo saltó restricciones")
	}
}

func TestHybridSelectsCaseWithoutBreakingPatientSequence(t *testing.T) {
	s := session()
	s.Bank = nil
	s.ActiveCaseID = ""
	s.QuestionsPerCase = 1
	for _, comp := range []string{"diagnosis", "treatment_dosing"} {
		s.Bank = append(s.Bank, domain.Case{ID: comp, Questions: []domain.Question{{ID: comp + "-q1", CaseID: comp, Type: "single_choice", Status: "published", Competency: comp, Difficulty: "basic"}}})
	}
	choice, err := (HybridRecommender{stubPredictor{}}).ChooseCase(s, 41)
	if err != nil || choice.CaseID != "treatment_dosing" || choice.CandidateCount != 2 || choice.Neural.Status != "used" {
		t.Fatalf("%+v %v", choice, err)
	}
	s.UsedCaseIDs = []string{"treatment_dosing"}
	choice, err = (HybridRecommender{stubPredictor{}}).ChooseCase(s, 41)
	if err != nil || choice.CaseID != "diagnosis" || choice.CandidateCount != 1 {
		t.Fatalf("repeated/unavailable case: %+v", choice)
	}
}
