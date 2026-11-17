package domain

import (
	"reflect"
	"testing"
)

func TestUpdateWindow(t *testing.T) {
	cfg := DefaultConfig()
	for _, tc := range []struct {
		name, start string
		answers     []bool
		want        string
	}{{"down", "intermediate", []bool{false, false, false, false, false}, "basic"}, {"up", "basic", []bool{true, true, true, true, false}, "intermediate"}, {"keep", "intermediate", []bool{true, true, true, false, false}, "intermediate"}, {"floor", "basic", []bool{false, false, false, false, false}, "basic"}, {"ceiling", "advanced", []bool{true, true, true, true, true}, "advanced"}} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewMastery(tc.start)
			for i, v := range tc.answers {
				m = Update(m, v, cfg)
				if i < 4 && m.Difficulty != tc.start {
					t.Fatal("nivel cambió sin evidencia suficiente")
				}
			}
			if m.Difficulty != tc.want || m.Answers != 5 || m.WindowAnswers != 0 {
				t.Fatalf("%+v", m)
			}
		})
	}
}
func testSession() Session {
	s := Session{Config: DefaultConfig(), Profiles: map[string]Mastery{}, Exposure: map[string]int{}, ActiveCaseID: "case", Bank: []Case{{ID: "case"}}}
	for i, comp := range Competencies {
		s.Profiles[comp] = NewMastery("basic")
		s.Bank[0].Questions = append(s.Bank[0].Questions, Question{ID: comp, CaseID: "case", Competency: comp, Difficulty: "basic", Type: "single_choice", Status: "published"})
		_ = i
	}
	return s
}
func TestSelectionDependenciesAndDiversity(t *testing.T) {
	s := testSession()
	s.Bank[0].Questions[3].Requires = []string{"diagnosis"}
	s.Attempts = []Attempt{{QuestionID: "old1", Competency: "initial_assessment"}, {QuestionID: "old2", Competency: "initial_assessment"}}
	d, err := Select(&s, 17)
	if err != nil {
		t.Fatal(err)
	}
	if Contains(d.CandidateIDs, "treatment_dosing") {
		t.Fatal("dependencia omitida")
	}
	if Contains(d.CandidateIDs, "initial_assessment") {
		t.Fatal("racha >2 permitida con alternativas")
	}
	again, _ := Select(&s, 17)
	if !reflect.DeepEqual(d, again) {
		t.Fatal("selección no reproducible")
	}
	sum := 0.0
	for _, w := range d.Weights {
		sum += w
	}
	if sum < .999999 || sum > 1.000001 {
		t.Fatal(sum)
	}
}
func TestGapWeightAndExploration(t *testing.T) {
	s := testSession()
	before, _ := Select(&s, 3)
	m := s.Profiles["treatment_dosing"]
	m = Update(m, false, s.Config)
	s.Profiles["treatment_dosing"] = m
	after, _ := Select(&s, 3)
	if after.Weights["treatment_dosing"] <= before.Weights["treatment_dosing"] {
		t.Fatal("fallo no aumenta refuerzo")
	}
	for _, comp := range Competencies {
		if after.Weights[comp] <= 0 {
			t.Fatal("competencia sin exploración")
		}
	}
}
func TestDifficultyFallbackAndExposure(t *testing.T) {
	s := testSession()
	s.Bank[0].Questions = s.Bank[0].Questions[:1]
	q := s.Bank[0].Questions[0]
	q.ID = "high"
	q.Difficulty = "advanced"
	s.Bank[0].Questions[0].ID = "low"
	s.Bank[0].Questions = append(s.Bank[0].Questions, q)
	m := s.Profiles["initial_assessment"]
	m.Difficulty = "intermediate"
	s.Profiles["initial_assessment"] = m
	d, _ := Select(&s, 4)
	if d.QuestionID != "low" || len(d.Limitations) == 0 {
		t.Fatalf("fallback %v", d)
	}
	q.ID = "unseen"
	q.Difficulty = "basic"
	s.Bank[0].Questions = append(s.Bank[0].Questions, q)
	s.Exposure["low"] = 10
	d, _ = Select(&s, 4)
	if d.QuestionID != "unseen" {
		t.Fatal("no prioriza menor exposición")
	}
}
func TestReachable(t *testing.T) {
	c := Case{Questions: []Question{{ID: "p1", Type: "single_choice", Status: "published"}, {ID: "p2", Type: "single_choice", Status: "published", Requires: []string{"p1"}}, {ID: "open", Type: "open", Status: "published"}, {ID: "p3", Type: "single_choice", Status: "published", Requires: []string{"open"}}}}
	if n := Reachable(c); n != 2 {
		t.Fatal(n)
	}
	c.Questions[0].Requires = []string{"p2"}
	if Reachable(c) != 0 {
		t.Fatal("ciclo elegible")
	}
}
func TestPublicationValidation(t *testing.T) {
	c := Case{TopicID: "topic", Title: "title", InitialContext: "initial", Questions: []Question{{ID: "q", SourceKey: "P1", Type: "single_choice", Prompt: "?", Difficulty: "basic", Competency: "diagnosis", Explanation: "why", Feedback: "feedback", Source: "source", Options: []Option{{"A", "a"}, {"B", "b"}}, CorrectOptionID: "A"}}}
	if err := ValidateCase(c); err != nil {
		t.Fatal(err)
	}
	c.Questions[0].Requires = []string{"q"}
	if err := ValidateCase(c); err == nil {
		t.Fatal("dependencia inválida aceptada")
	}
}
