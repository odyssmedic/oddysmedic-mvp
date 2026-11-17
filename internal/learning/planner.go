package learning

import (
	"fmt"
	"odyss/internal/domain"
	"sort"
	"time"
)

type PlanRequest struct {
	RouteID      string         `json:"route_id"`
	Kind         string         `json:"kind"`
	DisciplineID string         `json:"discipline_id"`
	SpecialtyIDs []string       `json:"specialty_ids"`
	CaseCount    int            `json:"case_count"`
	QuestionMode string         `json:"question_mode"`
	Questions    int            `json:"questions"`
	Priorities   []string       `json:"priorities"`
	Quotas       map[string]int `json:"quotas"`
}

// closure returns a topological prerequisite chain within one patient's case.
func closure(c domain.Case, id string, selected map[string]bool) ([]string, bool) {
	byID := map[string]domain.Question{}
	for _, q := range c.Questions {
		byID[q.ID] = q
	}
	done := map[string]bool{}
	visiting := map[string]bool{}
	out := []string{}
	var visit func(string) bool
	visit = func(id string) bool {
		if done[id] || selected[id] {
			return true
		}
		if visiting[id] {
			return false
		}
		q, ok := byID[id]
		if !ok || q.Type != "single_choice" || q.Status != "published" {
			return false
		}
		visiting[id] = true
		for _, dep := range q.Requires {
			if !visit(dep) {
				return false
			}
		}
		visiting[id] = false
		done[id] = true
		out = append(out, id)
		return true
	}
	ok := visit(id)
	return out, ok
}
func buildPlan(bank []domain.Case, req PlanRequest, scores map[string]float64) (*domain.SessionPlan, error) {
	diagnostic := req.Kind == "diagnostic"
	if req.CaseCount < 1 || req.CaseCount > 20 {
		return nil, fmt.Errorf("Elige entre 1 y 20 casos")
	}
	if !domain.Contains([]string{"total", "per_case", "quotas", "all"}, req.QuestionMode) {
		return nil, fmt.Errorf("Modalidad de preguntas inválida")
	}
	for _, comp := range req.Priorities {
		if !domain.Contains(domain.Competencies, comp) {
			return nil, fmt.Errorf("Competencia inválida")
		}
	}
	quotaTotal := 0
	for comp, n := range req.Quotas {
		if !domain.Contains(domain.Competencies, comp) || n < 0 || n > 100 {
			return nil, fmt.Errorf("Cuota inválida")
		}
		quotaTotal += n
	}
	if req.QuestionMode == "quotas" && (quotaTotal < 1 || quotaTotal > 200) {
		return nil, fmt.Errorf("Las cuotas deben sumar entre 1 y 200")
	}
	if (req.QuestionMode == "per_case" || req.QuestionMode == "total") && (req.Questions < 1 || req.Questions > 100) {
		return nil, fmt.Errorf("Elige entre 1 y 100 preguntas")
	}
	if req.QuestionMode == "total" && req.Questions < req.CaseCount {
		return nil, fmt.Errorf("El total debe permitir al menos una pregunta por caso")
	}
	gap := func(c domain.Case, comp string) float64 {
		if v, ok := scores[c.TopicID+"/"+comp]; ok {
			return v
		}
		return scores[comp]
	}
	// Rank candidates by observed gaps, explicit priorities, and coverage. IDs break ties.
	rank := func(c domain.Case) float64 {
		v := 0.0
		for _, q := range c.Questions {
			if _, ok := closure(c, q.ID, map[string]bool{}); ok {
				v += 1 + gap(c, q.Competency)
				if domain.Contains(req.Priorities, q.Competency) || (req.QuestionMode == "quotas" && req.Quotas[q.Competency] > 0) {
					v += 5
				}
			}
		}
		return v / (1 + scores["exposure/"+c.ID])
	}
	bank = append([]domain.Case{}, bank...)
	sort.SliceStable(bank, func(i, j int) bool {
		a, b := rank(bank[i]), rank(bank[j])
		if a == b {
			return bank[i].ID < bank[j].ID
		}
		return a > b
	})
	eligible := []domain.Case{}
	for _, c := range bank {
		if domain.Reachable(c) > 0 {
			eligible = append(eligible, c)
		}
	}
	if !diagnostic && len(eligible) < req.CaseCount {
		return nil, fmt.Errorf("Solo hay %d casos con preguntas disponibles", len(eligible))
	}
	// Per-case quotas require enough reachable questions in every chosen case.
	if req.QuestionMode == "per_case" {
		filtered := []domain.Case{}
		for _, c := range eligible {
			if domain.Reachable(c) >= req.Questions {
				filtered = append(filtered, c)
			}
		}
		eligible = filtered
		if len(eligible) < req.CaseCount {
			return nil, fmt.Errorf("Solo hay %d casos con al menos %d preguntas", len(eligible), req.Questions)
		}
	}
	if !diagnostic {
		eligible = eligible[:req.CaseCount]
	}
	p := &domain.SessionPlan{QuestionMode: req.QuestionMode, RequestedCases: req.CaseCount, Questions: req.Questions, Quotas: req.Quotas, Kind: req.Kind, Priorities: req.Priorities, Coverage: map[string]int{}, Missing: map[string]int{}, Cases: []domain.PlannedCase{}}
	selected := map[string]bool{}

	// Add one target with prerequisites; prerequisites are explicitly counted separately.
	add := func(c domain.Case, q domain.Question) bool {
		if selected[q.ID] {
			return false
		}
		chain, ok := closure(c, q.ID, selected)
		if !ok {
			return false
		}
		idx := -1
		for i, x := range p.Cases {
			if x.CaseID == c.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			p.Cases = append(p.Cases, domain.PlannedCase{CaseID: c.ID, TopicID: c.TopicID, QuestionIDs: []string{}})
			idx = len(p.Cases) - 1
		}
		for _, id := range chain {
			selected[id] = true
			p.Cases[idx].QuestionIDs = append(p.Cases[idx].QuestionIDs, id)
			for _, x := range c.Questions {
				if x.ID == id {
					p.Coverage[x.Competency]++
				}
			}
		}
		return true
	}
	ordered := func(c domain.Case) []domain.Question {
		qs := append([]domain.Question{}, c.Questions...)
		sort.SliceStable(qs, func(i, j int) bool {
			score := func(q domain.Question) float64 {
				v := gap(c, q.Competency)
				if domain.Contains(req.Priorities, q.Competency) || (req.QuestionMode == "quotas" && req.Quotas[q.Competency] > 0) {
					v += 5
				}
				return v
			}
			a, b := score(qs[i]), score(qs[j])
			if a == b {
				left, _ := closure(c, qs[i].ID, map[string]bool{})
				right, _ := closure(c, qs[j].ID, map[string]bool{})
				if len(left) == len(right) {
					return qs[i].ID < qs[j].ID
				}
				return len(left) < len(right)
			}
			return a > b
		})
		return qs
	}
	if req.QuestionMode == "quotas" {
		for _, comp := range domain.Competencies {
			for p.Coverage[comp] < req.Quotas[comp] {
				found := false
				for _, c := range eligible {
					for _, q := range ordered(c) {
						if q.Competency == comp && add(c, q) {
							found = true
							break
						}
					}
					if found {
						break
					}
				}
				if !found {
					break
				}
			}
		}
		for comp, n := range req.Quotas {
			if p.Coverage[comp] < n {
				p.Missing[comp] = n - p.Coverage[comp]
			}
		}
		if !diagnostic && len(p.Missing) > 0 {
			return nil, fmt.Errorf("No hay preguntas suficientes para las cuotas solicitadas en esos casos")
		}
		if !diagnostic && len(p.Cases) != req.CaseCount {
			return nil, fmt.Errorf("Las cuotas no utilizan todos los casos solicitados; reduce casos o aumenta cuotas")
		}
		p.Requested = quotaTotal
	} else {
		// Every requested case contributes at least one question.
		for _, c := range eligible {
			qs := ordered(c)
			for _, q := range qs {
				if add(c, q) {
					break
				}
			}
		}
		desired := req.Questions
		if req.QuestionMode == "per_case" {
			desired *= req.CaseCount
		}
		if req.QuestionMode == "all" {
			desired = 0
			for _, c := range eligible {
				desired += domain.Reachable(c)
			}
		}
		for _, c := range eligible {
			for _, q := range ordered(c) {
				if req.QuestionMode == "per_case" {
					n := 0
					for _, pc := range p.Cases {
						if pc.CaseID == c.ID {
							n = len(pc.QuestionIDs)
						}
					}
					if n >= req.Questions {
						break
					}
				} else if len(selected) >= desired {
					break
				}
				add(c, q)
			}
		}
		if len(selected) < desired {
			return nil, fmt.Errorf("Hay %d preguntas disponibles; solicitaste %d", len(selected), desired)
		}
		p.Requested = desired
	}
	achieved := p.Requested
	if req.QuestionMode == "quotas" {
		achieved = 0
		for comp, n := range req.Quotas {
			achieved += min(n, p.Coverage[comp])
		}
	}
	p.Additional = max(0, len(selected)-achieved)
	if len(p.Cases) == 0 {
		return nil, fmt.Errorf("No hay casos publicados con preguntas alcanzables")
	}
	return p, nil
}

func selectPlanned(s *domain.Session, recommender domain.Recommender, seed int64) error {
	if s.ActiveCaseID == "" {
		for _, pc := range s.Plan.Cases {
			if !domain.Contains(s.UsedCaseIDs, pc.CaseID) {
				s.ActiveCaseID = pc.CaseID
				s.UsedCaseIDs = append(s.UsedCaseIDs, pc.CaseID)
				break
			}
		}
	}
	if s.ActiveCaseID == "" {
		return fmt.Errorf("Plan sin caso pendiente")
	}
	allowed := map[string]bool{}
	for _, pc := range s.Plan.Cases {
		if pc.CaseID == s.ActiveCaseID {
			for _, id := range pc.QuestionIDs {
				allowed[id] = true
			}
		}
	}
	probe := *s
	probe.Bank = []domain.Case{}
	probe.Attempts = []domain.Attempt{}
	for _, c := range s.Bank {
		copyCase := c
		copyCase.Questions = []domain.Question{}
		for _, q := range c.Questions {
			if allowed[q.ID] {
				copyCase.Questions = append(copyCase.Questions, q)
			}
		}
		probe.Bank = append(probe.Bank, copyCase)
	}
	for _, a := range s.Attempts {
		c := s.Case(a.CaseID)
		if c != nil && c.TopicID == s.TopicID {
			probe.Attempts = append(probe.Attempts, a)
		}
	}
	if recommender == nil {
		recommender = domain.RulesRecommender{}
	}
	d, err := recommender.Recommend(probe, seed)
	q := probe.Question(d.QuestionID)
	if err != nil || q == nil || !allowed[q.ID] || !domain.Eligible(*q, probe.Answered()) {
		d, err = domain.Select(&probe, seed)
	}
	if err != nil {
		return err
	}
	if d.Neural != nil && d.Neural.ModelVersion != "" && s.Config.NeuralModelVersion == "" {
		s.Config.NeuralModelVersion = d.Neural.ModelVersion
	}
	d.Limitations = append(d.Limitations, "Plan confirmado: se conservan pacientes, cuotas y prerrequisitos")
	s.Decisions = append(s.Decisions, d)
	s.CurrentQuestionID = d.QuestionID
	s.PresentedAt = time.Now().UTC()
	return nil
}
