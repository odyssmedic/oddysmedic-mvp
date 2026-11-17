package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"odyss/internal/domain"
	"odyss/internal/platform"
	"time"
)

type catalogItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c ContentClient) catalog(ctx context.Context, kind, parent string) ([]catalogItem, error) {
	items := []catalogItem{}
	for offset := 0; ; offset += 200 {
		query := url.Values{"limit": {"200"}, "offset": {fmt.Sprint(offset)}}
		if kind == "specialties" {
			query.Set("discipline_id", parent)
		}
		if kind == "topics" {
			query.Set("specialty_id", parent)
		}
		req, err := http.NewRequestWithContext(ctx, "GET", c.BaseURL+"/internal/catalog/"+kind+"?"+query.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, &platform.APIError{Status: 503, Code: "content_unavailable", Message: "Catálogo no disponible"}
		}
		var page struct {
			Items []catalogItem `json:"items"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&page)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, platform.Bad("Jerarquía de catálogo inválida")
		}
		if err != nil {
			return nil, err
		}
		items = append(items, page.Items...)
		if len(page.Items) < 200 {
			return items, nil
		}
	}
}
func (a App) validatePreferences(ctx context.Context, p domain.Preferences) error {
	if !platform.UUID(p.DisciplineID) || len(p.SpecialtyIDs) > 100 {
		return platform.Bad("Mundo o especialidades inválidos")
	}
	worlds, err := a.Content.catalog(ctx, "disciplines", "")
	if err != nil {
		return err
	}
	found := false
	for _, w := range worlds {
		if w.ID == p.DisciplineID {
			found = true
		}
	}
	if !found {
		return platform.Bad("Mundo inexistente")
	}
	specs, err := a.Content.catalog(ctx, "specialties", p.DisciplineID)
	if err != nil {
		return err
	}
	valid := map[string]bool{}
	for _, s := range specs {
		valid[s.ID] = true
	}
	seen := map[string]bool{}
	for _, id := range p.SpecialtyIDs {
		if !valid[id] || seen[id] {
			return platform.Bad("Especialidad ajena al mundo o repetida")
		}
		seen[id] = true
	}
	return nil
}

type savedProposal struct {
	Plan   *domain.SessionPlan     `json:"plan"`
	Bank   []domain.Case           `json:"bank"`
	Routes map[string]domain.Route `json:"routes"`
}

func proposalView(id string, p savedProposal) map[string]any {
	return map[string]any{"id": id, "kind": p.Plan.Kind, "case_count": len(p.Plan.Cases), "requested_questions": p.Plan.Requested, "additional_questions": p.Plan.Additional, "total_questions": domain.Session{Plan: p.Plan}.TotalQuestions(), "coverage": p.Plan.Coverage, "missing": p.Plan.Missing}
}
func (a API) registerJourney(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/me/preferences", func(w http.ResponseWriter, r *http.Request) {
		id := platform.Who(r).StudentID
		var p domain.Preferences
		var origin string
		err := a.App.Store.DB.QueryRowContext(r.Context(), `SELECT university,career,training_goal,entry_mode,data_origin FROM students WHERE id=$1`, id).Scan(&p.University, &p.Career, &p.TrainingGoal, &p.EntryMode, &origin)
		if err != nil {
			platform.Error(w, err)
			return
		}
		rows, err := a.App.Store.DB.QueryContext(r.Context(), `SELECT discipline_id,specialty_ids FROM enrollments WHERE student_id=$1 ORDER BY created_at,discipline_id`, id)
		if err != nil {
			platform.Error(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var d string
			var raw []byte
			var specs []string
			if err = rows.Scan(&d, &raw); err != nil {
				platform.Error(w, err)
				return
			}
			if err = json.Unmarshal(raw, &specs); err != nil {
				platform.Error(w, err)
				return
			}
			items = append(items, map[string]any{"discipline_id": d, "specialty_ids": specs})
		}
		if err = rows.Err(); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, map[string]any{"profile": p, "enrollments": items, "data_origin": origin})
	})
	m.HandleFunc("POST /api/v1/me/enrollments", func(w http.ResponseWriter, r *http.Request) {
		var p domain.Preferences
		if err := platform.Decode(w, r, &p); err != nil {
			platform.Error(w, err)
			return
		}
		if err := a.App.validatePreferences(r.Context(), p); err != nil {
			platform.Error(w, err)
			return
		}
		if _, err := a.App.Store.DB.ExecContext(r.Context(), `INSERT INTO enrollments(student_id,discipline_id,specialty_ids) VALUES($1,$2,$3) ON CONFLICT(student_id,discipline_id) DO UPDATE SET specialty_ids=EXCLUDED.specialty_ids`, platform.Who(r).StudentID, p.DisciplineID, jsonText(p.SpecialtyIDs)); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 204, nil)
	})
	m.HandleFunc("POST /api/v1/session-proposals", a.proposeSession)
	m.HandleFunc("POST /api/v1/session-proposals/{id}/start", a.startProposal)
	m.HandleFunc("GET /api/v1/me/progress", a.progress)
}
func (a API) proposeSession(w http.ResponseWriter, r *http.Request) {
	var input PlanRequest
	if err := platform.Decode(w, r, &input); err != nil {
		platform.Error(w, err)
		return
	}
	student := platform.Who(r).StudentID
	if input.Kind == "" {
		input.Kind = "practice"
	}
	if !domain.Contains([]string{"practice", "diagnostic"}, input.Kind) {
		platform.Error(w, platform.Bad("Tipo de sesión inválido"))
		return
	}
	routes := map[string]domain.Route{}
	bank := []domain.Case{}
	seen := map[string]bool{}
	appendBank := func(route domain.Route) error {
		cases, err := a.App.Content.Bank(r.Context(), route)
		if err != nil {
			return err
		}
		routes[route.TopicID] = route
		for _, c := range cases {
			if seen[c.ID] {
				continue
			}
			seen[c.ID] = true
			c.TopicID = route.TopicID
			if c.EditorialMetadata == nil {
				c.EditorialMetadata = map[string]string{}
			}
			c.EditorialMetadata["discipline_id"] = route.DisciplineID
			c.EditorialMetadata["specialty_id"] = route.SpecialtyID
			bank = append(bank, c)
		}
		return nil
	}
	if input.Kind == "diagnostic" {
		if len(input.SpecialtyIDs) == 0 {
			platform.Error(w, platform.Bad("Selecciona al menos una especialidad para el diagnóstico"))
			return
		}
		if err := a.App.validatePreferences(r.Context(), domain.Preferences{DisciplineID: input.DisciplineID, SpecialtyIDs: input.SpecialtyIDs}); err != nil {
			platform.Error(w, err)
			return
		}
		for _, sid := range input.SpecialtyIDs {
			topics, err := a.App.Content.catalog(r.Context(), "topics", sid)
			if err != nil {
				platform.Error(w, err)
				return
			}
			for _, topic := range topics {
				route := domain.Route{StudentID: student, Name: "Diagnóstico · " + topic.Name, DisciplineID: input.DisciplineID, SpecialtyID: sid, TopicID: topic.ID, Mode: "from_zero", InitialDifficulty: "basic"}
				if err = appendBank(route); err != nil {
					platform.Error(w, err)
					return
				}
			}
		}
		input.QuestionMode = "quotas"
		input.CaseCount = 20
		input.Quotas = map[string]int{}
		for _, c := range domain.Competencies {
			input.Quotas[c] = 2
		}
	} else {
		if !platform.UUID(input.RouteID) {
			platform.Error(w, platform.Bad("route_id obligatorio"))
			return
		}
		route, err := LoadRoute(r.Context(), a.App.Store.DB, input.RouteID)
		if err != nil {
			platform.Error(w, err)
			return
		}
		if err = platform.Own(r, route.StudentID); err != nil {
			platform.Error(w, err)
			return
		}
		if route.Archived {
			platform.Error(w, platform.Conflict("Ruta archivada"))
			return
		}
		if err = appendBank(route); err != nil {
			platform.Error(w, err)
			return
		}
	}
	scores := map[string]float64{}
	var selectionEvidence *domain.NeuralEvidence
	for topic := range routes {
		profiles, err := LoadMastery(r.Context(), a.App.Store.DB, student, topic, "basic")
		if err != nil {
			platform.Error(w, err)
			return
		}
		for comp, p := range profiles {
			scores[topic+"/"+comp] = 1 - p.Mean()
		}
		if input.Kind == "practice" && a.App.Recommender != nil {
			history, e := History(r.Context(), a.App.Store.DB, student, topic)
			if e != nil {
				platform.Error(w, e)
				return
			}
			if len(history) >= 2 {
				candidates := []domain.Case{}
				for _, c := range bank {
					if c.TopicID == topic && domain.Reachable(c) > 0 {
						candidates = append(candidates, c)
					}
				}
				if len(candidates) > 0 {
					probe := domain.Session{TopicID: topic, Bank: candidates, ActiveCaseID: candidates[0].ID, Profiles: profiles, History: history, Exposure: map[string]int{}, Config: a.App.Config}
					decision, e := a.App.Recommender.Recommend(probe, time.Now().UnixNano())
					if e == nil {
						selectionEvidence = decision.Neural
						if selectionEvidence != nil && selectionEvidence.Status == "used" {
							for comp, probability := range selectionEvidence.PredictedSuccess {
								scores[topic+"/"+comp] = (1-a.App.Config.NeuralWeight)*scores[topic+"/"+comp] + a.App.Config.NeuralWeight*(1-probability)
							}
						}
					}
				}
			}
		}

	}
	rows, err := a.App.Store.DB.QueryContext(r.Context(), `SELECT case_id,count(*) FROM attempts WHERE student_id=$1 GROUP BY case_id`, student)
	if err != nil {
		platform.Error(w, err)
		return
	}
	for rows.Next() {
		var id string
		var n int
		if err = rows.Scan(&id, &n); err != nil {
			rows.Close()
			platform.Error(w, err)
			return
		}
		scores["exposure/"+id] = float64(n)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		platform.Error(w, err)
		return
	}
	plan, err := buildPlan(bank, input, scores)
	if err != nil {
		platform.Error(w, &platform.APIError{Status: 422, Code: "infeasible_plan", Message: err.Error()})
		return
	}
	plan.SelectionEvidence = selectionEvidence
	// Store only selected patients, with their full immutable context and questions.
	chosen := []domain.Case{}
	for _, pc := range plan.Cases {
		for _, c := range bank {
			if pc.CaseID == c.ID {
				chosen = append(chosen, c)
			}
		}
	}
	payload := savedProposal{Plan: plan, Bank: chosen, Routes: routes}
	id := domain.ID()
	if _, err = a.App.Store.DB.ExecContext(r.Context(), `INSERT INTO session_proposals(id,student_id,payload) VALUES($1,$2,$3)`, id, student, jsonText(payload)); err != nil {
		platform.Error(w, err)
		return
	}
	platform.JSON(w, 201, proposalView(id, payload))
}
func (a API) startProposal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !platform.UUID(id) {
		platform.Error(w, platform.Bad("Propuesta inválida"))
		return
	}
	student := platform.Who(r).StudentID
	tx, err := a.App.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		platform.Error(w, err)
		return
	}
	defer tx.Rollback()
	if err = LockStudent(r.Context(), tx, student); err != nil {
		platform.Error(w, err)
		return
	}
	var raw []byte
	var existing sql.NullString
	var expires time.Time
	err = tx.QueryRowContext(r.Context(), `SELECT payload,session_id,expires_at FROM session_proposals WHERE id=$1 AND student_id=$2 FOR UPDATE`, id, student).Scan(&raw, &existing, &expires)
	if err != nil {
		platform.Error(w, err)
		return
	}
	if existing.Valid {
		s, e := LoadSession(r.Context(), tx, existing.String, false)
		if e != nil {
			platform.Error(w, e)
			return
		}
		platform.JSON(w, 200, PublicSession(s))
		return
	}
	if time.Now().After(expires) {
		platform.Error(w, platform.Conflict("La propuesta venció; vuelve a calcularla"))
		return
	}
	var active bool
	if err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM sessions WHERE student_id=$1 AND status='active')`, student).Scan(&active); err != nil {
		platform.Error(w, err)
		return
	}
	if active {
		platform.Error(w, platform.Conflict("Completa la sesión activa antes de iniciar otra"))
		return
	}
	var p savedProposal
	if err = json.Unmarshal(raw, &p); err != nil {
		platform.Error(w, err)
		return
	}
	for i, pc := range p.Plan.Cases {
		route := p.Routes[pc.TopicID]
		if route.ID != "" {
			route, err = LoadRoute(r.Context(), tx, route.ID)
			if err != nil || route.Archived {
				platform.Error(w, platform.Conflict("La ruta ya no está disponible"))
				return
			}
		} else {
			err = tx.QueryRowContext(r.Context(), `SELECT id FROM routes WHERE student_id=$1 AND topic_id=$2 AND NOT archived ORDER BY id LIMIT 1`, student, route.TopicID).Scan(&route.ID)
			if err == sql.ErrNoRows {
				route.ID = domain.ID()
				_, err = tx.ExecContext(r.Context(), `INSERT INTO routes(id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty) VALUES($1,$2,$3,$4,$5,$6,'from_zero','basic')`, route.ID, student, route.Name, route.DisciplineID, route.SpecialtyID, route.TopicID)
			}
			if err != nil {
				platform.Error(w, err)
				return
			}
		}
		p.Plan.Cases[i].RouteID = route.ID
	}
	first := p.Plan.Cases[0]
	profiles, err := LoadMastery(r.Context(), tx, student, first.TopicID, "basic")
	if err != nil {
		platform.Error(w, err)
		return
	}
	history, err := History(r.Context(), tx, student, first.TopicID)
	if err != nil {
		platform.Error(w, err)
		return
	}
	s := domain.Session{ID: domain.ID(), StudentID: student, RouteID: first.RouteID, TopicID: first.TopicID, CaseCount: len(p.Plan.Cases), QuestionsPerCase: 1, Plan: p.Plan, Bank: p.Bank, Profiles: profiles, History: history, Exposure: map[string]int{}, Config: a.App.Config, Status: "active", CreatedAt: time.Now().UTC(), UsedCaseIDs: []string{}, Attempts: []domain.Attempt{}}
	if err = selectNext(&s, a.App.Recommender); err == nil {
		err = InsertSession(r.Context(), tx, s)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE session_proposals SET session_id=$2 WHERE id=$1`, id, s.ID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		platform.Error(w, err)
		return
	}
	platform.JSON(w, 201, PublicSession(s))
}
