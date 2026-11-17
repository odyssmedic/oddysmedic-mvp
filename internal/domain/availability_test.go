package domain

import "testing"

func TestAssessAvailability(t *testing.T) {
	cases := []Case{
		{Questions: []Question{{ID: "a", Status: "published", Type: "single_choice"}, {ID: "b", Status: "published", Type: "single_choice", Requires: []string{"a"}}, {ID: "c", Status: "published", Type: "single_choice", Requires: []string{"missing"}}, {ID: "open", Type: "open"}}},
		{Questions: []Question{{ID: "d", Status: "published", Type: "single_choice"}}},
	}
	for _, tt := range []struct{ quota, eligible, maximum, published int }{{1, 2, 2, 2}, {2, 1, 2, 2}, {3, 0, 2, 2}} {
		got := AssessAvailability(cases, tt.quota)
		if got.EligibleCases != tt.eligible || got.MaxQuestionsPerCase != tt.maximum || got.PublishedCases != tt.published || got.QuestionsPerCase != tt.quota {
			t.Fatalf("quota %d: %+v", tt.quota, got)
		}
	}
	if got := AssessAvailability(nil, 5); got.PublishedCases != 0 || got.EligibleCases != 0 || got.MaxQuestionsPerCase != 0 {
		t.Fatal(got)
	}
}

func TestAutomaticAvailabilityPreservesShortCases(t *testing.T) {
	bank := []Case{{Questions: []Question{{ID: "a", Type: "single_choice", Status: "published"}, {ID: "b", Type: "single_choice", Status: "published", Requires: []string{"a"}}, {ID: "c", Type: "single_choice", Status: "published", Requires: []string{"b"}}}}}
	got := AutomaticPracticeAvailability(bank)
	if got.EligibleCases != 1 || got.QuestionsPerCase != 3 {
		t.Fatal(got)
	}
}
