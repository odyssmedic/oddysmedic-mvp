package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"odyss/internal/domain"
	"odyss/internal/platform"
	"time"
)

type Store struct{ DB *sql.DB }
type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }
func (s Store) Seed(ctx context.Context) error {
	if platform.Env("SEED_SOFTWARE_FIXTURES", "false") != "true" {
		return s.RetireSoftwareFixtures(ctx)
	}
	for _, item := range []struct{ id, name string }{{platform.DemoStudentID, "Estudiante demo"}, {platform.OtherStudentID, "Segundo estudiante demo"}} {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO students(id,name,academic_year,stage) VALUES($1,$2,4,'fourth_year') ON CONFLICT DO NOTHING`, item.id, item.name); err != nil {
			return err
		}
	}
	return nil
}
func LoadStudent(ctx context.Context, db DBTX, id string) (domain.Student, error) {
	var v domain.Student
	err := db.QueryRowContext(ctx, `SELECT id,name,academic_year,stage FROM students WHERE id=$1`, id).Scan(&v.ID, &v.Name, &v.AcademicYear, &v.Stage)
	return v, err
}
func LoadRoute(ctx context.Context, db DBTX, id string) (domain.Route, error) {
	var v domain.Route
	err := db.QueryRowContext(ctx, `SELECT id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty,archived FROM routes WHERE id=$1`, id).Scan(&v.ID, &v.StudentID, &v.Name, &v.DisciplineID, &v.SpecialtyID, &v.TopicID, &v.Mode, &v.InitialDifficulty, &v.Archived)
	return v, err
}
func LoadMastery(ctx context.Context, db DBTX, student, topic, initial string) (map[string]domain.Mastery, error) {
	out := map[string]domain.Mastery{}
	for _, comp := range domain.Competencies {
		out[comp] = domain.NewMastery(initial)
	}
	rows, err := db.QueryContext(ctx, `SELECT competency,alpha,beta,answers,difficulty,window_answers,window_correct FROM mastery WHERE student_id=$1 AND topic_id=$2`, student, topic)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var comp string
		var m domain.Mastery
		if err = rows.Scan(&comp, &m.Alpha, &m.Beta, &m.Answers, &m.Difficulty, &m.WindowAnswers, &m.WindowCorrect); err != nil {
			return nil, err
		}
		out[comp] = m
	}
	return out, rows.Err()
}
func SaveMastery(ctx context.Context, db DBTX, student, topic string, profiles map[string]domain.Mastery) error {
	for _, comp := range domain.Competencies {
		m := profiles[comp]
		if _, err := db.ExecContext(ctx, `INSERT INTO mastery(student_id,topic_id,competency,alpha,beta,answers,difficulty,window_answers,window_correct) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(student_id,topic_id,competency) DO UPDATE SET alpha=EXCLUDED.alpha,beta=EXCLUDED.beta,answers=EXCLUDED.answers,difficulty=EXCLUDED.difficulty,window_answers=EXCLUDED.window_answers,window_correct=EXCLUDED.window_correct`, student, topic, comp, m.Alpha, m.Beta, m.Answers, m.Difficulty, m.WindowAnswers, m.WindowCorrect); err != nil {
			return err
		}
	}
	return nil
}
func InsertSession(ctx context.Context, db DBTX, s domain.Session) error {
	_, err := db.ExecContext(ctx, `INSERT INTO sessions(id,route_id,student_id,topic_id,case_count,questions_per_case,status,active_case_id,current_question_id,exp,config,profiles,exposure,used_case_ids,presented_at,created_at,history,plan) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`, s.ID, s.RouteID, s.StudentID, s.TopicID, s.CaseCount, s.QuestionsPerCase, s.Status, nullable(s.ActiveCaseID), nullable(s.CurrentQuestionID), s.EXP, jsonText(s.Config), jsonText(s.Profiles), jsonText(s.Exposure), jsonText(s.UsedCaseIDs), s.PresentedAt, s.CreatedAt, jsonText(s.History), jsonText(s.Plan))
	if err != nil {
		return err
	}
	for _, c := range s.Bank {
		if _, err = db.ExecContext(ctx, `INSERT INTO session_content(session_id,case_id,version,snapshot) VALUES($1,$2,$3,$4)`, s.ID, c.ID, c.Version, jsonText(c)); err != nil {
			return err
		}
	}
	for i, d := range s.Decisions {
		if _, err = db.ExecContext(ctx, `INSERT INTO decisions(id,session_id,ordinal,data) VALUES($1,$2,$3,$4)`, domain.ID(), s.ID, i, jsonText(d)); err != nil {
			return err
		}
	}
	return nil
}
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func LoadSession(ctx context.Context, db DBTX, id string, lock bool) (domain.Session, error) {
	var s domain.Session
	var active, current sql.NullString
	var cfg, profiles, exposure, used, history, plan []byte
	q := `SELECT id,route_id,student_id,topic_id,case_count,questions_per_case,status,active_case_id,current_question_id,exp,config,profiles,exposure,used_case_ids,presented_at,created_at,history,plan FROM sessions WHERE id=$1`
	if lock {
		q += ` FOR UPDATE`
	}
	err := db.QueryRowContext(ctx, q, id).Scan(&s.ID, &s.RouteID, &s.StudentID, &s.TopicID, &s.CaseCount, &s.QuestionsPerCase, &s.Status, &active, &current, &s.EXP, &cfg, &profiles, &exposure, &used, &s.PresentedAt, &s.CreatedAt, &history, &plan)
	if err != nil {
		return s, err
	}
	s.ActiveCaseID = active.String
	s.CurrentQuestionID = current.String
	for _, pair := range []struct {
		data  []byte
		value any
	}{{cfg, &s.Config}, {profiles, &s.Profiles}, {exposure, &s.Exposure}, {used, &s.UsedCaseIDs}, {history, &s.History}, {plan, &s.Plan}} {
		if len(pair.data) == 0 {
			continue
		}
		if err = json.Unmarshal(pair.data, pair.value); err != nil {
			return s, err
		}
	}
	s.Bank = []domain.Case{}
	rows, err := db.QueryContext(ctx, `SELECT snapshot FROM session_content WHERE session_id=$1 ORDER BY case_id`, id)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var data []byte
		var c domain.Case
		if err = rows.Scan(&data); err != nil {
			rows.Close()
			return s, err
		}
		if err = json.Unmarshal(data, &c); err != nil {
			rows.Close()
			return s, err
		}
		s.Bank = append(s.Bank, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	s.Attempts = []domain.Attempt{}
	rows, err = db.QueryContext(ctx, `SELECT question_id,case_id,option_id,correct,competency,difficulty,presented_at,answered_at,duration_ms FROM attempts WHERE session_id=$1 ORDER BY answered_at,id`, id)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var a domain.Attempt
		if err = rows.Scan(&a.QuestionID, &a.CaseID, &a.OptionID, &a.Correct, &a.Competency, &a.Difficulty, &a.PresentedAt, &a.AnsweredAt, &a.DurationMS); err != nil {
			rows.Close()
			return s, err
		}
		s.Attempts = append(s.Attempts, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return s, err
	}
	s.Decisions = []domain.Decision{}
	rows, err = db.QueryContext(ctx, `SELECT data FROM decisions WHERE session_id=$1 ORDER BY ordinal`, id)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var data []byte
		var d domain.Decision
		if err = rows.Scan(&data); err != nil {
			rows.Close()
			return s, err
		}
		if err = json.Unmarshal(data, &d); err != nil {
			rows.Close()
			return s, err
		}
		s.Decisions = append(s.Decisions, d)
	}
	err = rows.Err()
	rows.Close()
	return s, err
}
func SaveSession(ctx context.Context, db DBTX, s domain.Session) error {
	_, err := db.ExecContext(ctx, `UPDATE sessions SET status=$2,active_case_id=$3,current_question_id=$4,exp=$5,profiles=$6,exposure=$7,used_case_ids=$8,presented_at=$9,config=$10,plan=$11,topic_id=$12,history=$13 WHERE id=$1`, s.ID, s.Status, nullable(s.ActiveCaseID), nullable(s.CurrentQuestionID), s.EXP, jsonText(s.Profiles), jsonText(s.Exposure), jsonText(s.UsedCaseIDs), s.PresentedAt, jsonText(s.Config), jsonText(s.Plan), s.TopicID, jsonText(s.History))
	return err
}
func Exposure(ctx context.Context, db DBTX, student, topic string) (map[string]int, error) {
	out := map[string]int{}
	rows, err := db.QueryContext(ctx, `SELECT question_id,count(*) FROM attempts WHERE student_id=$1 AND topic_id=$2 GROUP BY question_id`, student, topic)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err = rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}
func InsertAttempt(ctx context.Context, db DBTX, s domain.Session, a domain.Attempt) error {
	_, err := db.ExecContext(ctx, `INSERT INTO attempts(id,session_id,student_id,topic_id,case_id,question_id,option_id,correct,competency,difficulty,presented_at,answered_at,duration_ms) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, domain.ID(), s.ID, s.StudentID, s.TopicID, a.CaseID, a.QuestionID, a.OptionID, a.Correct, a.Competency, a.Difficulty, a.PresentedAt, a.AnsweredAt, a.DurationMS)
	return err
}
func AddEXP(ctx context.Context, db DBTX, s domain.Session, key string, amount int) error {
	_, err := db.ExecContext(ctx, `INSERT INTO exp_movements(id,student_id,session_id,source_key,amount) VALUES($1,$2,$3,$4,$5)`, domain.ID(), s.StudentID, s.ID, key, amount)
	return err
}
func LockStudent(ctx context.Context, db DBTX, id string) error {
	var got string
	return db.QueryRowContext(ctx, `SELECT id FROM students WHERE id=$1 FOR UPDATE`, id).Scan(&got)
}
func Availability(bank []domain.Case, quota int) map[string]any {
	items := []map[string]any{}
	maxCases := 0
	for _, c := range bank {
		n := domain.Reachable(c)
		items = append(items, map[string]any{"case_id": c.ID, "available_questions": n})
		if n >= quota {
			maxCases++
		}
	}
	return map[string]any{"eligible_case_count": maxCases, "cases": items, "requested_questions_per_case": quota, "practice": domain.AssessAvailability(bank, quota)}
}
func selectNext(s *domain.Session, recommender domain.Recommender) error {
	seed := time.Now().UnixNano()
	if s.Plan != nil {
		return selectPlanned(s, recommender, seed)
	}
	var caseSelection *domain.CaseSelection
	if s.ActiveCaseID == "" {
		s.ActiveCaseID = domain.ChooseCase(s)
		if chooser, ok := recommender.(domain.CaseRecommender); ok {
			choice, err := chooser.ChooseCase(*s, seed)
			chosen := s.Case(choice.CaseID)
			if err == nil && chosen != nil && !domain.Contains(s.UsedCaseIDs, chosen.ID) && domain.Reachable(*chosen) >= s.QuestionsPerCase {
				s.ActiveCaseID = choice.CaseID
				caseSelection = &choice
				if choice.Neural != nil && choice.Neural.ModelVersion != "" && s.Config.NeuralModelVersion == "" {
					s.Config.NeuralModelVersion = choice.Neural.ModelVersion
				}
			}
		}
		if s.ActiveCaseID == "" {
			return fmt.Errorf("no hay caso viable")
		}
		s.UsedCaseIDs = append(s.UsedCaseIDs, s.ActiveCaseID)
	}

	if recommender == nil {
		recommender = domain.RulesRecommender{}
	}
	d, err := recommender.Recommend(*s, seed)
	q := s.Question(d.QuestionID)
	if err != nil || q == nil || q.CaseID != s.ActiveCaseID || !domain.Eligible(*q, s.Answered()) {
		d, err = domain.Select(s, seed)
		d.Limitations = append(d.Limitations, "Recomendador alternativo no disponible o decisión no elegible; se usan reglas")
	}
	if err != nil {
		return err
	}
	if d.Neural != nil && d.Neural.ModelVersion != "" && s.Config.NeuralModelVersion == "" {
		s.Config.NeuralModelVersion = d.Neural.ModelVersion
	}
	d.CaseSelection = caseSelection
	s.Decisions = append(s.Decisions, d)
	s.CurrentQuestionID = d.QuestionID
	s.PresentedAt = time.Now().UTC()
	return nil
}

// History carga un contexto máximo de 200 eventos del mismo tema. Se congela
// al crear la sesión para evitar que otras sesiones cambien su entrada neuronal.
func History(ctx context.Context, db DBTX, student, topic string) ([]domain.Attempt, error) {
	return historyExcept(ctx, db, student, topic, "")
}
func historyExcept(ctx context.Context, db DBTX, student, topic, exclude string) ([]domain.Attempt, error) {
	rows, err := db.QueryContext(ctx, `SELECT question_id,case_id,option_id,correct,competency,difficulty,presented_at,answered_at,duration_ms FROM attempts WHERE student_id=$1 AND topic_id=$2 AND session_id::text<>$3 ORDER BY answered_at DESC,id DESC LIMIT 200`, student, topic, exclude)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Attempt{}
	for rows.Next() {
		var a domain.Attempt
		if err = rows.Scan(&a.QuestionID, &a.CaseID, &a.OptionID, &a.Correct, &a.Competency, &a.Difficulty, &a.PresentedAt, &a.AnsweredAt, &a.DurationMS); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

func insufficientContent(bank []domain.Case, cases, quota int) error {
	availability := domain.AssessAvailability(bank, quota)
	message := "Este tema aún no tiene casos publicados para practicar."
	if availability.PublishedCases > 0 && availability.MaxQuestionsPerCase == 0 {
		message = "Los casos publicados de este tema aún no tienen una secuencia de preguntas disponible."
	} else if availability.MaxQuestionsPerCase > 0 {
		message = fmt.Sprintf("La práctica requiere %d caso(s) con %d preguntas disponibles; este tema ofrece %d. El caso más completo tiene %d preguntas.", cases, quota, availability.EligibleCases, availability.MaxQuestionsPerCase)
	}
	return &platform.APIError{Status: 422, Code: "insufficient_content", Message: message, Details: Availability(bank, quota)}
}
