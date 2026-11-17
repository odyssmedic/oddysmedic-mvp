// Package domain contiene reglas educativas puras: no depende de HTTP ni de SQL.
package domain

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

var Competencies = []string{"initial_assessment", "diagnosis", "tests_reasoning", "treatment_dosing", "safety_adverse_effects"}
var Difficulties = []string{"basic", "intermediate", "advanced"}

func Contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
func ID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", s[:8], s[8:12], s[12:16], s[16:20], s[20:])
}

type Option struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type Block struct {
	ID    string   `json:"id"`
	Text  string   `json:"text"`
	After []string `json:"after_question_ids"`
}
type Question struct {
	ID              string   `json:"id"`
	CaseID          string   `json:"case_id"`
	SourceKey       string   `json:"source_key"`
	Type            string   `json:"type"`
	Prompt          string   `json:"prompt"`
	Difficulty      string   `json:"difficulty"`
	Competency      string   `json:"competency"`
	Tags            []string `json:"tags"`
	Options         []Option `json:"options"`
	CorrectOptionID string   `json:"correct_option_id,omitempty"`
	ExpectedAnswer  string   `json:"expected_answer,omitempty"`
	Explanation     string   `json:"explanation,omitempty"`
	Feedback        string   `json:"feedback,omitempty"`
	Source          string   `json:"source"`
	Requires        []string `json:"requires_question_ids"`
	Status          string   `json:"status"`
}
type Case struct {
	EditorialMetadata map[string]string `json:"editorial_metadata,omitempty"`
	ID                string            `json:"id"`
	TopicID           string            `json:"topic_id"`
	SourceKey         string            `json:"source_key"`
	Title             string            `json:"title"`
	InitialContext    string            `json:"initial_context"`
	Blocks            []Block           `json:"context_blocks"`
	Pearls            []string          `json:"pearls"`
	Questions         []Question        `json:"questions"`
	Version           int               `json:"version"`
	Status            string            `json:"status"`
	Demo              bool              `json:"demo"`
}
type Mastery struct {
	Alpha         float64 `json:"alpha"`
	Beta          float64 `json:"beta"`
	Answers       int     `json:"answers"`
	Difficulty    string  `json:"difficulty"`
	WindowAnswers int     `json:"window_answers"`
	WindowCorrect int     `json:"window_correct"`
}

func NewMastery(level string) Mastery { return Mastery{Alpha: 1, Beta: 1, Difficulty: level} }
func (m Mastery) Mean() float64 {
	if m.Alpha+m.Beta == 0 {
		return .5
	}
	return m.Alpha / (m.Alpha + m.Beta)
}

type Student struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	AcademicYear *int   `json:"academic_year,omitempty"`
	Stage        string `json:"stage"`
}
type Route struct {
	ID                string `json:"id"`
	StudentID         string `json:"student_id"`
	Name              string `json:"name"`
	DisciplineID      string `json:"discipline_id"`
	SpecialtyID       string `json:"specialty_id"`
	TopicID           string `json:"topic_id"`
	Mode              string `json:"mode"`
	InitialDifficulty string `json:"initial_difficulty"`
	Archived          bool   `json:"archived"`
}
type Attempt struct {
	QuestionID  string    `json:"question_id"`
	CaseID      string    `json:"case_id"`
	OptionID    string    `json:"option_id"`
	Correct     bool      `json:"correct"`
	Competency  string    `json:"competency"`
	Difficulty  string    `json:"difficulty"`
	PresentedAt time.Time `json:"presented_at"`
	AnsweredAt  time.Time `json:"answered_at"`
	DurationMS  int64     `json:"duration_ms"`
}

// NeuralEvidence separa predicción del modelo y dominio observado; una
// probabilidad neuronal nunca se presenta como una nota validada del estudiante.
type NeuralEvidence struct {
	Status             string                        `json:"status"`
	ModelVersion       string                        `json:"model_version,omitempty"`
	TrainingSource     string                        `json:"training_source,omitempty"`
	Blend              float64                       `json:"blend"`
	HistoryLength      int                           `json:"history_length"`
	PredictedSuccess   map[string]float64            `json:"predicted_success,omitempty"`
	Probabilities      map[string]map[string]float64 `json:"probabilities,omitempty"`
	BaselineWeights    map[string]float64            `json:"baseline_weights"`
	BaselineQuestionID string                        `json:"baseline_question_id"`
	ChangedSelection   bool                          `json:"changed_selection"`
	Trace              map[string]float64            `json:"trace,omitempty"`
	Message            string                        `json:"message,omitempty"`
}
type CaseSelection struct {
	CaseID         string          `json:"case_id"`
	BaselineCaseID string          `json:"baseline_case_id"`
	CandidateCount int             `json:"candidate_count"`
	Reason         string          `json:"reason"`
	Neural         *NeuralEvidence `json:"neural,omitempty"`
}
type CaseRecommender interface {
	ChooseCase(Session, int64) (CaseSelection, error)
}

type Decision struct {
	CaseSelection *CaseSelection     `json:"case_selection,omitempty"`
	Neural        *NeuralEvidence    `json:"neural,omitempty"`
	Algorithm     string             `json:"algorithm"`
	Seed          int64              `json:"seed"`
	CandidateIDs  []string           `json:"candidate_ids"`
	Weights       map[string]float64 `json:"weights"`
	QuestionID    string             `json:"question_id"`
	Reason        string             `json:"reason"`
	Limitations   []string           `json:"limitations"`
}
type Session struct {
	Plan              *SessionPlan       `json:"plan,omitempty"`
	History           []Attempt          `json:"history"`
	ID                string             `json:"id"`
	RouteID           string             `json:"route_id"`
	StudentID         string             `json:"student_id"`
	TopicID           string             `json:"topic_id"`
	CaseCount         int                `json:"case_count"`
	QuestionsPerCase  int                `json:"questions_per_case"`
	Bank              []Case             `json:"bank"`
	UsedCaseIDs       []string           `json:"used_case_ids"`
	ActiveCaseID      string             `json:"active_case_id"`
	CurrentQuestionID string             `json:"current_question_id"`
	Attempts          []Attempt          `json:"attempts"`
	Decisions         []Decision         `json:"decisions"`
	Profiles          map[string]Mastery `json:"profiles"`
	Exposure          map[string]int     `json:"exposure"`
	Config            Config             `json:"config"`
	Status            string             `json:"status"`
	EXP               int                `json:"exp"`
	PresentedAt       time.Time          `json:"presented_at"`
	CreatedAt         time.Time          `json:"created_at"`
}

func (s *Session) Case(id string) *Case {
	for i := range s.Bank {
		if s.Bank[i].ID == id {
			return &s.Bank[i]
		}
	}
	return nil
}
func (s *Session) Question(id string) *Question {
	for i := range s.Bank {
		for j := range s.Bank[i].Questions {
			if s.Bank[i].Questions[j].ID == id {
				return &s.Bank[i].Questions[j]
			}
		}
	}
	return nil
}
func (s *Session) Answered() map[string]bool {
	out := map[string]bool{}
	for _, a := range s.Attempts {
		out[a.QuestionID] = true
	}
	return out
}

// Recommender permite sustituir las reglas por un modelo sin acoplar el dominio
// a Python o a un proveedor. La implementación debe tratar la sesión como lectura.
type Recommender interface {
	Recommend(Session, int64) (Decision, error)
}
type RulesRecommender struct{}

func (RulesRecommender) Recommend(s Session, seed int64) (Decision, error) { return Select(&s, seed) }
func Eligible(q Question, answered map[string]bool) bool                   { return ready(q, answered) }
