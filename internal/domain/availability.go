package domain

// PracticeAvailability counts complete, reachable sequences within each published
// case. Questions from different patients cannot be pooled to satisfy a quota.
type PracticeAvailability struct {
	PublishedCases      int `json:"published_cases"`
	EligibleCases       int `json:"eligible_cases"`
	MaxQuestionsPerCase int `json:"max_questions_per_case"`
	QuestionsPerCase    int `json:"questions_per_case"`
}

func AssessAvailability(bank []Case, quota int) PracticeAvailability {
	result := PracticeAvailability{PublishedCases: len(bank), QuestionsPerCase: quota}
	for _, c := range bank {
		n := Reachable(c)
		result.MaxQuestionsPerCase = max(result.MaxQuestionsPerCase, n)
		if n >= quota {
			result.EligibleCases++
		}
	}
	return result
}

// AutomaticPracticeAvailability supports the source's 3/4/5-question cases.
// The selected patient's quota is resolved when creating a one-case session.
func AutomaticPracticeAvailability(bank []Case) PracticeAvailability {
	result := AssessAvailability(bank, 1)
	result.QuestionsPerCase = min(5, result.MaxQuestionsPerCase)
	return result
}
