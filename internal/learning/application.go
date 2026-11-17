// La aplicación coordina dominio y repositorios. Cada respuesta constituye una
// unidad atómica: un fallo revierte intento, dominio, siguiente pregunta y EXP.
package learning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"odyss/internal/domain"
	"odyss/internal/neural"
	"odyss/internal/platform"
	"time"
)

type ContentClient struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func (c ContentClient) Bank(ctx context.Context, r domain.Route) ([]domain.Case, error) {
	data, _ := json.Marshal(map[string]string{"discipline_id": r.DisciplineID, "specialty_id": r.SpecialtyID, "topic_id": r.TopicID})
	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/internal/bank", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, &platform.APIError{Status: 503, Code: "content_unavailable", Message: "Contenido no disponible; reintente crear la sesión"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		if resp.StatusCode == 400 {
			return nil, platform.Bad("Jerarquía de contenido inválida")
		}
		return nil, &platform.APIError{Status: 503, Code: "content_unavailable", Message: "No se pudo obtener contenido"}
	}
	var out struct {
		Cases []domain.Case `json:"cases"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 20<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if platform.Env("SEED_SOFTWARE_FIXTURES", "false") != "true" {
		filtered := make([]domain.Case, 0, len(out.Cases))
		for _, clinicalCase := range out.Cases {
			if !domain.IsSoftwareFixture(clinicalCase) {
				filtered = append(filtered, clinicalCase)
			}
		}
		return filtered, nil
	}
	return out.Cases, nil
}

type App struct {
	NeuralClient *neural.Client
	Recommender  domain.Recommender
	Store        Store
	Content      ContentClient
	Config       domain.Config
}

func (a App) CreateSession(ctx context.Context, route domain.Route, cases, quota int) (domain.Session, error) {
	if cases < 1 || cases > 20 || quota < 0 || quota > 100 || (quota == 0 && cases != 1) {
		return domain.Session{}, platform.Bad("case_count debe ser 1–20; questions_per_case 1–100 o 0 automático con un solo caso")
	}
	automatic := quota == 0
	if automatic {
		quota = 1
	}
	if route.Archived {
		return domain.Session{}, platform.Conflict("Ruta archivada")
	}
	bank, err := a.Content.Bank(ctx, route)
	if err != nil {
		return domain.Session{}, err
	}
	available := 0
	for _, c := range bank {
		if domain.Reachable(c) >= quota {
			available++
		}
	}
	if available < cases {
		return domain.Session{}, insufficientContent(bank, cases, quota)
	}
	tx, err := a.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return domain.Session{}, err
	}
	defer tx.Rollback()
	if err = LockStudent(ctx, tx, route.StudentID); err != nil {
		return domain.Session{}, err
	}
	route, err = LoadRoute(ctx, tx, route.ID)
	if err != nil {
		return domain.Session{}, err
	}
	if route.Archived {
		return domain.Session{}, platform.Conflict("Ruta archivada")
	}
	var active bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE student_id=$1 AND status='active')`, route.StudentID).Scan(&active); err != nil {
		return domain.Session{}, err
	}
	if active {
		return domain.Session{}, platform.Conflict("Termine la sesión activa antes de iniciar otra")
	}
	profiles, err := LoadMastery(ctx, tx, route.StudentID, route.TopicID, route.InitialDifficulty)
	if err != nil {
		return domain.Session{}, err
	}
	var prior int
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM sessions WHERE route_id=$1`, route.ID).Scan(&prior); err != nil {
		return domain.Session{}, err
	}
	if prior == 0 {
		for comp, m := range profiles {
			m.Difficulty = route.InitialDifficulty
			profiles[comp] = m
		}
	}
	exposure, err := Exposure(ctx, tx, route.StudentID, route.TopicID)
	if err != nil {
		return domain.Session{}, err
	}
	history, err := History(ctx, tx, route.StudentID, route.TopicID)
	if err != nil {
		return domain.Session{}, err
	}
	s := domain.Session{History: history, ID: domain.ID(), RouteID: route.ID, StudentID: route.StudentID, TopicID: route.TopicID, CaseCount: cases, QuestionsPerCase: quota, Bank: bank, UsedCaseIDs: []string{}, Attempts: []domain.Attempt{}, Decisions: []domain.Decision{}, Profiles: profiles, Exposure: exposure, Config: a.Config, Status: "active", CreatedAt: time.Now().UTC()}
	if err = selectNext(&s, a.Recommender); err != nil {
		return s, err
	}
	if automatic {
		s.QuestionsPerCase = min(5, domain.Reachable(*s.Case(s.ActiveCaseID)))
	}
	if err = InsertSession(ctx, tx, s); err != nil {
		return s, err
	}
	if err = tx.Commit(); err != nil {
		return s, err
	}
	return s, nil
}

type AnswerInput struct {
	QuestionID string `json:"question_id"`
	OptionID   string `json:"option_id"`
}

func (a App) Answer(ctx context.Context, id, student, key string, input AnswerInput) (json.RawMessage, error) {
	if key == "" || len(key) > 128 {
		return nil, platform.Bad("Idempotency-Key obligatorio, máximo 128 caracteres")
	}
	if !platform.UUID(input.QuestionID) {
		return nil, platform.Bad("question_id inválido")
	}
	data, _ := json.Marshal(input)
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	tx, err := a.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = LockStudent(ctx, tx, student); err != nil {
		return nil, err
	}
	s, err := LoadSession(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if s.StudentID != student {
		return nil, &platform.APIError{Status: 403, Code: "forbidden", Message: "Sesión de otro estudiante"}
	}
	if s.Status == "cancelled" {
		return nil, platform.Conflict("La sesión está cancelada; elige una práctica disponible")
	}
	var previousHash string
	var previous []byte
	err = tx.QueryRowContext(ctx, `SELECT request_hash,response FROM idempotency WHERE session_id=$1 AND key=$2`, id, key).Scan(&previousHash, &previous)
	if err == nil {
		if previousHash != hash {
			return nil, platform.Conflict("La clave de idempotencia ya se usó con otro contenido")
		}
		return json.RawMessage(previous), nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	if s.Status != "active" {
		return nil, platform.Conflict("La sesión está terminada")
	}
	if input.QuestionID != s.CurrentQuestionID {
		return nil, platform.Conflict("Debe responder la pregunta actualmente presentada")
	}
	q := s.Question(input.QuestionID)
	if q == nil {
		return nil, fmt.Errorf("pregunta actual inexistente")
	}
	found := false
	for _, o := range q.Options {
		if o.ID == input.OptionID {
			found = true
		}
	}
	if !found {
		return nil, platform.Bad("Alternativa no válida para esta pregunta")
	}
	before := s.Profiles[q.Competency]
	correct := q.CorrectOptionID == input.OptionID
	after := domain.Update(before, correct, s.Config)
	s.Profiles[q.Competency] = after
	now := time.Now().UTC()
	attempt := domain.Attempt{QuestionID: q.ID, CaseID: q.CaseID, OptionID: input.OptionID, Correct: correct, Competency: q.Competency, Difficulty: q.Difficulty, PresentedAt: s.PresentedAt, AnsweredAt: now, DurationMS: max(0, now.Sub(s.PresentedAt).Milliseconds())}
	s.Attempts = append(s.Attempts, attempt)
	s.Exposure[q.ID]++
	if err = InsertAttempt(ctx, tx, s, attempt); err != nil {
		return nil, err
	}
	gained := 0
	if correct {
		gained = s.Config.CorrectEXP
		s.EXP += gained
		if err = AddEXP(ctx, tx, s, "answer:"+id+":"+q.ID, gained); err != nil {
			return nil, err
		}
	}
	inCase := 0
	for _, v := range s.Attempts {
		if v.CaseID == s.ActiveCaseID {
			inCase++
		}
	}
	pearls := []string{}
	caseCompleted := inCase == s.CaseQuota(s.ActiveCaseID)
	if caseCompleted {
		pearls = s.Case(s.ActiveCaseID).Pearls
		s.ActiveCaseID = ""
	}
	s.CurrentQuestionID = ""
	oldDecisions := len(s.Decisions)
	if err = SaveMastery(ctx, tx, s.StudentID, s.TopicID, s.Profiles); err != nil {
		return nil, err
	}
	if len(s.Attempts) == s.TotalQuestions() {
		s.Status = "completed"
		s.EXP += s.Config.CompleteEXP
		gained += s.Config.CompleteEXP
		if err = AddEXP(ctx, tx, s, "complete:"+s.ID, s.Config.CompleteEXP); err != nil {
			return nil, err
		}
	} else {
		if s.Plan != nil && s.ActiveCaseID == "" {
			for _, pc := range s.Plan.Cases {
				if !domain.Contains(s.UsedCaseIDs, pc.CaseID) {
					s.TopicID = pc.TopicID
					s.Profiles, err = LoadMastery(ctx, tx, student, s.TopicID, "basic")
					if err != nil {
						return nil, err
					}
					s.History, err = historyExcept(ctx, tx, student, s.TopicID, s.ID)
					if err != nil {
						return nil, err
					}
					break
				}
			}
		}
		if err = selectNext(&s, a.Recommender); err != nil {
			return nil, err
		}
	}
	if err = SaveSession(ctx, tx, s); err != nil {
		return nil, err
	}
	for i := oldDecisions; i < len(s.Decisions); i++ {
		if _, err = tx.ExecContext(ctx, `INSERT INTO decisions(id,session_id,ordinal,data) VALUES($1,$2,$3,$4)`, domain.ID(), s.ID, i, jsonText(s.Decisions[i])); err != nil {
			return nil, err
		}
	}
	out := map[string]any{"correct": correct, "correct_option_id": q.CorrectOptionID, "explanation": q.Explanation, "feedback": q.Feedback, "source": q.Source, "competency": q.Competency, "mastery_before": before.Mean() * 100, "mastery_after": after.Mean() * 100, "difficulty_before": before.Difficulty, "difficulty_after": after.Difficulty, "case_completed": caseCompleted, "pearls": pearls, "exp_gained": gained, "session": PublicSession(s)}
	response, _ := json.Marshal(out)
	if _, err = tx.ExecContext(ctx, `INSERT INTO idempotency(session_id,key,request_hash,response) VALUES($1,$2,$3,$4)`, id, key, hash, string(response)); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return response, nil
}

// PublicSession construye una vista explícita. Serializar Session directamente
// revelaría claves correctas, preguntas futuras y contexto todavía bloqueado.
func PublicSession(s domain.Session) map[string]any {
	out := map[string]any{"session_metrics": Observed(s.Attempts), "id": s.ID, "route_id": s.RouteID, "student_id": s.StudentID, "topic_id": s.TopicID, "status": s.Status, "case_count": s.CaseCount, "questions_per_case": s.QuestionsPerCase, "answered": len(s.Attempts), "total_questions": s.TotalQuestions(), "exp": s.EXP, "current_question": nil, "current_case": nil, "recommendation": nil, "competencies": Radar(s.Profiles), "created_at": s.CreatedAt, "recommendation_mode": s.Config.RecommendationMode}
	if s.Status == "active" {
		q := s.Question(s.CurrentQuestionID)
		if q != nil {
			out["current_question"] = map[string]any{"id": q.ID, "case_id": q.CaseID, "source_key": q.SourceKey, "prompt": q.Prompt, "type": q.Type, "difficulty": q.Difficulty, "competency": q.Competency, "tags": q.Tags, "options": q.Options, "guidance": QuestionGuidance(q.Difficulty)}
		}
		c := s.Case(s.ActiveCaseID)
		if c != nil {
			blocks := []publicContextBlock{}
			answered := s.Answered()
			for _, b := range c.Blocks {
				visible := true
				for _, dep := range b.After {
					if !answered[dep] {
						visible = false
					}
				}
				if visible {
					blocks = append(blocks, publicContextBlock{ID: b.ID, Text: b.Text})
				}
			}
			out["current_case"] = map[string]any{"id": c.ID, "title": c.Title, "version": c.Version, "initial_context": c.InitialContext, "context_blocks": blocks, "demo": c.Demo, "content_kind": c.EditorialMetadata["content_kind"], "clinical_review_status": c.EditorialMetadata["clinical_review_status"]}
		}
	}
	if len(s.Decisions) > 0 {
		d := s.Decisions[len(s.Decisions)-1]
		out["recommendation"] = map[string]any{"algorithm": d.Algorithm, "weights": d.Weights, "reason": d.Reason, "limitations": d.Limitations, "neural": d.Neural, "case_selection": d.CaseSelection, "candidate_count": len(d.CandidateIDs)}
	}
	if s.Config.RecommendationMode == "" {
		out["recommendation_mode"] = "rules"
	}
	return out
}
func Radar(profiles map[string]domain.Mastery) []map[string]any {
	out := []map[string]any{}
	for _, comp := range domain.Competencies {
		m := profiles[comp]
		var value any
		state := "no_evidence"
		if m.Answers > 0 {
			value = m.Mean() * 100
			state = "insufficient_evidence"
		}
		if m.Answers >= 5 {
			state = "observed"
		}
		out = append(out, map[string]any{"competency": comp, "value": value, "answers": m.Answers, "evidence": state, "difficulty": m.Difficulty})
	}
	return out
}
func Summary(s domain.Session) map[string]any {
	correct := 0
	counts := map[string]int{}
	for _, a := range s.Attempts {
		if a.Correct {
			correct++
		}
		counts[a.Competency]++
	}
	pearls := []map[string]any{}
	for _, id := range s.UsedCaseIDs {
		n := 0
		for _, a := range s.Attempts {
			if a.CaseID == id {
				n++
			}
		}
		if n == s.CaseQuota(id) {
			c := s.Case(id)
			pearls = append(pearls, map[string]any{"case_id": id, "pearls": c.Pearls})
		}
	}
	contentKind := ""
	reviewStatus := ""
	for _, c := range s.Bank {
		if domain.Contains(s.UsedCaseIDs, c.ID) && c.EditorialMetadata["content_kind"] == "clinical_demo" {
			contentKind = "clinical_demo"
			reviewStatus = c.EditorialMetadata["clinical_review_status"]
		}
	}
	return map[string]any{"content_kind": contentKind, "clinical_review_status": reviewStatus, "session_id": s.ID, "status": s.Status, "answers": len(s.Attempts), "correct": correct, "incorrect": len(s.Attempts) - correct, "exp_gained": s.EXP, "competencies_worked": counts, "competencies": Observed(s.Attempts), "historical_competencies": Radar(s.Profiles), "case_results": caseResults(s), "completed_cases": pearls}
}
