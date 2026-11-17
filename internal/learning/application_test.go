package learning

import (
	"encoding/json"
	"odyss/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func TestPublicSessionHidesSecrets(t *testing.T) {
	s := domain.Session{Status: "active", ActiveCaseID: "c", CurrentQuestionID: "q", Profiles: map[string]domain.Mastery{}, Bank: []domain.Case{{ID: "c", InitialContext: "visible", Blocks: []domain.Block{{ID: "locked", Text: "SECRET_CONTEXT", After: []string{"q"}}}, Questions: []domain.Question{{ID: "q", CorrectOptionID: "SECRET_ANSWER", Explanation: "SECRET_EXPLANATION"}, {ID: "next", Prompt: "SECRET_FUTURE"}}}}}
	data, _ := json.Marshal(PublicSession(s))
	for _, secret := range []string{"SECRET_CONTEXT", "SECRET_ANSWER", "SECRET_EXPLANATION", "SECRET_FUTURE", "correct_option_id"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("se filtró %s", secret)
		}
	}
	s.Attempts = []domain.Attempt{{QuestionID: "q"}}
	data, _ = json.Marshal(PublicSession(s))
	if !strings.Contains(string(data), "SECRET_CONTEXT") {
		t.Fatal("contexto no desbloqueado")
	}
}

func TestGuidanceDoesNotRevealOrRemoveCaseFacts(t *testing.T) {
	c := domain.Case{ID: "case", InitialContext: "NECESSARY_FACT", Blocks: []domain.Block{
		{ID: "past", Text: "NECESSARY_CURRENT_RESULT", After: []string{"previous"}},
		{ID: "future", Text: "SECRET_FUTURE_RESULT", After: []string{"current"}},
	}, Questions: []domain.Question{{ID: "current", Prompt: "Decision?", CorrectOptionID: "SECRET_KEY", Explanation: "SECRET_EXPLANATION", Feedback: "SECRET_FEEDBACK", Source: "SECRET_SOURCE"}}}
	var baseline any
	for level, want := range map[string]int{"basic": 2, "intermediate": 1, "advanced": 0} {
		t.Run(level, func(t *testing.T) {
			c.Questions[0].Difficulty = level
			s := domain.Session{Status: "active", ActiveCaseID: c.ID, CurrentQuestionID: "current", Bank: []domain.Case{c}, Attempts: []domain.Attempt{{QuestionID: "previous"}}}
			view := PublicSession(s)
			q := view["current_question"].(map[string]any)
			if len(q["guidance"].([]string)) != want {
				t.Fatal("guidance does not match question difficulty")
			}
			data, _ := json.Marshal(view)
			for _, secret := range []string{"SECRET_", "after_question_ids", "correct_option_id", "editorial_metadata"} {
				if strings.Contains(string(data), secret) {
					t.Fatal("private material leaked", secret)
				}
			}
			if !strings.Contains(string(data), "NECESSARY_FACT") || !strings.Contains(string(data), "NECESSARY_CURRENT_RESULT") {
				t.Fatal("necessary information removed")
			}
			if baseline == nil {
				baseline = view["current_case"]
			} else if !reflect.DeepEqual(baseline, view["current_case"]) {
				t.Fatal("difficulty changed clinical facts")
			}
		})
	}
	if len(QuestionGuidance("unknown")) != 0 {
		t.Fatal("unknown level should not create guidance")
	}
}
func TestRadarNoEvidence(t *testing.T) {
	p := map[string]domain.Mastery{}
	for _, c := range domain.Competencies {
		p[c] = domain.NewMastery("basic")
	}
	axes := Radar(p)
	if len(axes) != 5 {
		t.Fatal(len(axes))
	}
	for _, a := range axes {
		if a["value"] != nil || a["evidence"] != "no_evidence" {
			t.Fatal(a)
		}
	}
}

type invalidRecommender struct{}

func (invalidRecommender) Recommend(domain.Session, int64) (domain.Decision, error) {
	return domain.Decision{QuestionID: "outside-bank"}, nil
}
func TestRecommendationFallback(t *testing.T) {
	s := domain.Session{Config: domain.DefaultConfig(), Profiles: map[string]domain.Mastery{}, Exposure: map[string]int{}, ActiveCaseID: "case", Bank: []domain.Case{{ID: "case", Questions: []domain.Question{{ID: "q", CaseID: "case", Difficulty: "basic", Competency: "diagnosis", Type: "single_choice", Status: "published"}}}}}
	for _, c := range domain.Competencies {
		s.Profiles[c] = domain.NewMastery("basic")
	}
	if err := selectNext(&s, invalidRecommender{}); err != nil {
		t.Fatal(err)
	}
	if s.CurrentQuestionID != "q" || len(s.Decisions[0].Limitations) == 0 {
		t.Fatal("sin fallback válido")
	}
}
