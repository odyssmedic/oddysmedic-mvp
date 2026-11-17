package learning

import (
	"encoding/json"
	"fmt"
	"odyss/internal/domain"
	"strings"
	"testing"
)

func planBank() []domain.Case {
	bank := []domain.Case{}
	for _, id := range []string{"a", "b"} {
		c := domain.Case{ID: id, TopicID: id + "topic"}
		for i, comp := range []string{"initial_assessment", "diagnosis", "treatment_dosing"} {
			q := domain.Question{ID: id + comp, CaseID: id, Type: "single_choice", Status: "published", Competency: comp, Difficulty: "basic", CorrectOptionID: "SECRET"}
			if i > 0 {
				q.Requires = []string{c.Questions[i-1].ID}
			}
			c.Questions = append(c.Questions, q)
		}
		bank = append(bank, c)
	}
	return bank
}
func TestPlanModesAndDependencies(t *testing.T) {
	for _, tc := range []struct {
		mode string
		n    int
		want int
	}{{"all", 0, 6}, {"total", 4, 4}, {"per_case", 2, 4}} {
		t.Run(tc.mode, func(t *testing.T) {
			p, err := buildPlan(planBank(), PlanRequest{Kind: "practice", CaseCount: 2, QuestionMode: tc.mode, Questions: tc.n}, nil)
			if err != nil {
				t.Fatal(err)
			}
			s := domain.Session{Plan: p}
			if s.TotalQuestions() != tc.want {
				t.Fatal(s.TotalQuestions(), p)
			}
			for _, pc := range p.Cases {
				done := map[string]bool{}
				for _, id := range pc.QuestionIDs {
					q := planBank()[0].Questions[0]
					for _, c := range planBank() {
						for _, x := range c.Questions {
							if x.ID == id {
								q = x
							}
						}
					}
					if !domain.Eligible(q, done) {
						t.Fatal("Skipped dependency", id)
					}
					done[id] = true
				}
			}
		})
	}
	p, err := buildPlan(planBank(), PlanRequest{Kind: "practice", CaseCount: 1, QuestionMode: "quotas", Quotas: map[string]int{"treatment_dosing": 1}}, nil)
	if err != nil || p.Additional != 2 || p.Coverage["diagnosis"] != 1 {
		t.Fatal(p, err)
	}
	if _, err = buildPlan(planBank(), PlanRequest{CaseCount: 2, QuestionMode: "total", Questions: 1}, nil); err == nil {
		t.Fatal("Impossible total accepted")
	}
	if _, err = buildPlan(planBank(), PlanRequest{CaseCount: 2, QuestionMode: "per_case", Questions: 10}, nil); err == nil {
		t.Fatal("Insufficient questions accepted")
	}
}
func TestDiagnosticPartialAndNoSecrets(t *testing.T) {
	p, err := buildPlan(planBank(), PlanRequest{Kind: "diagnostic", CaseCount: 20, QuestionMode: "quotas", Quotas: map[string]int{"diagnosis": 2, "safety_adverse_effects": 2}}, nil)
	if err != nil || p.Missing["safety_adverse_effects"] != 2 {
		t.Fatal(p, err)
	}
	data, _ := json.Marshal(proposalView("id", savedProposal{Plan: p, Bank: planBank()}))
	if strings.Contains(string(data), "SECRET") || strings.Contains(string(data), "question_ids") {
		t.Fatal("Proposal leaks future questions")
	}
}
func TestSessionScoreDoesNotIncludePriorMastery(t *testing.T) {
	s := domain.Session{Profiles: map[string]domain.Mastery{"diagnosis": {Alpha: 100, Beta: 1, Answers: 99}}, Attempts: []domain.Attempt{{Competency: "diagnosis", Correct: false}}}
	axes := Summary(s)["competencies"].([]map[string]any)
	for _, a := range axes {
		if a["competency"] == "diagnosis" && a["value"] != float64(0) {
			t.Fatal(a)
		}
	}
}

func TestDiagnosticSearchesWholeCatalogBeforeReportingMissing(t *testing.T) {
	bank := []domain.Case{}
	for i := 0; i < 24; i++ {
		c := domain.Case{ID: fmt.Sprint(i), TopicID: "topic"}
		comp := "diagnosis"
		count := 3
		if i >= 22 {
			comp = "safety_adverse_effects"
			count = 1
		}
		for n := 0; n < count; n++ {
			c.Questions = append(c.Questions, domain.Question{ID: fmt.Sprintf("%d-%d", i, n), CaseID: c.ID, Competency: comp, Type: "single_choice", Status: "published"})
		}
		bank = append(bank, c)
	}
	p, err := buildPlan(bank, PlanRequest{Kind: "diagnostic", CaseCount: 20, QuestionMode: "quotas", Quotas: map[string]int{"diagnosis": 2, "safety_adverse_effects": 2}}, nil)
	if err != nil || len(p.Missing) > 0 || len(p.Cases) > 20 {
		t.Fatal(p, err)
	}
}
