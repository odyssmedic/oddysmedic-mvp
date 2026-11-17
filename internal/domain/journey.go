package domain

// Preferences are independent of any particular practice route.
type Preferences struct {
	University   string   `json:"university"`
	Career       string   `json:"career"`
	TrainingGoal string   `json:"training_goal"`
	EntryMode    string   `json:"entry_mode"`
	DisciplineID string   `json:"discipline_id"`
	SpecialtyIDs []string `json:"specialty_ids"`
}
type PlannedCase struct {
	CaseID      string   `json:"case_id"`
	TopicID     string   `json:"topic_id"`
	RouteID     string   `json:"route_id"`
	QuestionIDs []string `json:"question_ids"`
}
type SessionPlan struct {
	SelectionEvidence *NeuralEvidence `json:"selection_evidence,omitempty"`
	QuestionMode      string          `json:"question_mode"`
	RequestedCases    int             `json:"requested_cases"`
	Questions         int             `json:"questions"`
	Quotas            map[string]int  `json:"quotas,omitempty"`
	Kind              string          `json:"kind"`
	Cases             []PlannedCase   `json:"cases"`
	Priorities        []string        `json:"priorities"`
	Requested         int             `json:"requested_questions"`
	Additional        int             `json:"additional_questions"`
	Coverage          map[string]int  `json:"coverage"`
	Missing           map[string]int  `json:"missing"`
}

func (s Session) TotalQuestions() int {
	if s.Plan == nil {
		return s.CaseCount * s.QuestionsPerCase
	}
	n := 0
	for _, c := range s.Plan.Cases {
		n += len(c.QuestionIDs)
	}
	return n
}
func (s Session) CaseQuota(id string) int {
	if s.Plan != nil {
		for _, c := range s.Plan.Cases {
			if c.CaseID == id {
				return len(c.QuestionIDs)
			}
		}
	}
	return s.QuestionsPerCase
}
