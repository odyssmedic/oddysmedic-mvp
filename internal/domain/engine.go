package domain

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// Config se persiste con cada sesión para poder reproducir decisiones antiguas.
type Config struct {
	RecommendationMode string  `json:"recommendation_mode"`
	NeuralWeight       float64 `json:"neural_weight"`
	NeuralModelVersion string  `json:"neural_model_version,omitempty"`
	Version            string  `json:"version"`
	GapWeight          float64 `json:"gap_weight"`
	CoverageWeight     float64 `json:"coverage_weight"`
	ExplorationWeight  float64 `json:"exploration_weight"`
	Window             int     `json:"window"`
	Up                 float64 `json:"up"`
	Down               float64 `json:"down"`
	CorrectEXP         int     `json:"correct_exp"`
	CompleteEXP        int     `json:"complete_exp"`
}

func DefaultConfig() Config {
	return Config{Version: "rules-v1", GapWeight: .60, CoverageWeight: .25, ExplorationWeight: .15, Window: 5, Up: .80, Down: .40, CorrectEXP: 10, CompleteEXP: 20, RecommendationMode: "rules", NeuralWeight: .25}
}
func (c Config) Validate() error {
	if c.RecommendationMode != "" && !Contains([]string{"rules", "hybrid_lstm"}, c.RecommendationMode) {
		return fmt.Errorf("recommendation_mode debe ser rules o hybrid_lstm")
	}
	if math.IsNaN(c.NeuralWeight) || math.IsInf(c.NeuralWeight, 0) || c.NeuralWeight < 0 || c.NeuralWeight > 1 {
		return fmt.Errorf("neural_weight debe estar entre 0 y 1")
	}
	if c.Version == "" || c.Window < 1 || c.Down < 0 || c.Up > 1 || c.Down >= c.Up || c.GapWeight < 0 || c.CoverageWeight < 0 || c.ExplorationWeight < 0 || math.Abs(c.GapWeight+c.CoverageWeight+c.ExplorationWeight-1) > 1e-8 || c.CorrectEXP < 0 || c.CompleteEXP < 0 {
		return fmt.Errorf("configuración adaptativa inválida")
	}
	return nil
}
func Update(m Mastery, correct bool, cfg Config) Mastery {
	if correct {
		m.Alpha++
		m.WindowCorrect++
	} else {
		m.Beta++
	}
	m.Answers++
	m.WindowAnswers++
	if m.WindowAnswers >= cfg.Window {
		i := level(m.Difficulty)
		rate := float64(m.WindowCorrect) / float64(m.WindowAnswers)
		if rate >= cfg.Up && i < 2 {
			i++
		}
		if rate <= cfg.Down && i > 0 {
			i--
		}
		m.Difficulty = Difficulties[i]
		m.WindowAnswers = 0
		m.WindowCorrect = 0
	}
	return m
}
func level(s string) int {
	for i, x := range Difficulties {
		if x == s {
			return i
		}
	}
	return 0
}
func ready(q Question, answered map[string]bool) bool {
	if q.Type != "single_choice" || q.Status != "published" || answered[q.ID] {
		return false
	}
	for _, id := range q.Requires {
		if !answered[id] {
			return false
		}
	}
	return true
}

// Reachable comprueba que existe una secuencia completa; no basta contar filas.
func Reachable(c Case) int {
	done := map[string]bool{}
	for {
		changed := false
		for _, q := range c.Questions {
			if ready(q, done) {
				done[q.ID] = true
				changed = true
			}
		}
		if !changed {
			return len(done)
		}
	}
}
func ValidateCase(c Case) error {
	if c.TopicID == "" || c.Title == "" || c.InitialContext == "" || len(c.Questions) == 0 {
		return fmt.Errorf("tema, título y contexto inicial son obligatorios")
	}
	ids := map[string]bool{}
	keys := map[string]bool{}
	for _, q := range c.Questions {
		if q.ID == "" || ids[q.ID] || q.SourceKey == "" || keys[q.SourceKey] {
			return fmt.Errorf("identificador o clave de pregunta duplicados/vacíos")
		}
		ids[q.ID] = true
		keys[q.SourceKey] = true
	}
	for _, q := range c.Questions {
		if q.Prompt == "" || !Contains(Difficulties, q.Difficulty) || !Contains(Competencies, q.Competency) || q.Explanation == "" || q.Feedback == "" || q.Source == "" {
			return fmt.Errorf("pregunta %s incompleta", q.SourceKey)
		}
		if q.Type != "single_choice" && q.Type != "open" {
			return fmt.Errorf("tipo de pregunta inválido")
		}
		if q.Type == "open" && q.ExpectedAnswer == "" {
			return fmt.Errorf("respuesta esperada obligatoria para pregunta abierta")
		}
		if q.Type == "single_choice" {
			opts := map[string]bool{}
			for _, o := range q.Options {
				if o.ID == "" || o.Text == "" || opts[o.ID] {
					return fmt.Errorf("alternativas inválidas")
				}
				opts[o.ID] = true
			}
			if len(opts) < 2 || !opts[q.CorrectOptionID] {
				return fmt.Errorf("clave correcta inválida")
			}
		}
		for _, id := range q.Requires {
			if !ids[id] || id == q.ID {
				return fmt.Errorf("dependencia inválida")
			}
		}
	}
	// Detectar ciclos incluyendo preguntas abiertas, que nunca serán elegibles en v1.
	visiting, visited := map[string]bool{}, map[string]bool{}
	var visit func(string) bool
	visit = func(id string) bool {
		if visiting[id] {
			return false
		}
		if visited[id] {
			return true
		}
		visiting[id] = true
		for _, q := range c.Questions {
			if q.ID == id {
				for _, dep := range q.Requires {
					if !visit(dep) {
						return false
					}
				}
			}
		}
		visiting[id] = false
		visited[id] = true
		return true
	}
	for id := range ids {
		if !visit(id) {
			return fmt.Errorf("ciclo de dependencias")
		}
	}
	blocks := map[string]bool{}
	for _, b := range c.Blocks {
		if b.ID == "" || blocks[b.ID] || b.Text == "" || len(b.After) == 0 {
			return fmt.Errorf("bloque de contexto inválido")
		}
		blocks[b.ID] = true
		for _, id := range b.After {
			if !ids[id] {
				return fmt.Errorf("bloque con dependencia inexistente")
			}
		}
	}
	return nil
}

// Select solo usa los candidatos del caso activo y registra toda la aleatoriedad.
func Select(s *Session, seed int64) (Decision, error) { return SelectWithGaps(s, seed, nil) }

// SelectWithGaps conserva todas las restricciones y sustituye únicamente las
// brechas usadas para ponderar competencias. La LSTM no decide prerrequisitos.
func SelectWithGaps(s *Session, seed int64, gaps map[string]float64) (Decision, error) {
	gap := func(comp string) float64 {
		if value, ok := gaps[comp]; ok {
			return value
		}
		return 1 - s.Profiles[comp].Mean()
	}
	for comp, value := range gaps {
		if !Contains(Competencies, comp) || math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 || value > 1 {
			return Decision{}, fmt.Errorf("brecha neuronal inválida")
		}
	}
	d := Decision{Algorithm: s.Config.Version, Seed: seed, Weights: map[string]float64{}, CandidateIDs: []string{}, Limitations: []string{}}
	c := s.Case(s.ActiveCaseID)
	if c == nil {
		return d, fmt.Errorf("caso activo inexistente")
	}
	answered := s.Answered()
	groups := map[string][]Question{}
	for _, q := range c.Questions {
		if ready(q, answered) {
			groups[q.Competency] = append(groups[q.Competency], q)
		}
	}
	if len(groups) == 0 {
		return d, fmt.Errorf("sin preguntas elegibles")
	}
	// El límite de racha cede ante prerrequisitos o ausencia de otra competencia.
	n := len(s.Attempts)
	if n >= 2 && s.Attempts[n-1].Competency == s.Attempts[n-2].Competency && len(groups) > 1 {
		delete(groups, s.Attempts[n-1].Competency)
	}
	gapSum, covSum := 0.0, 0.0
	for _, comp := range Competencies {
		if len(groups[comp]) > 0 {
			gapSum += gap(comp)
			count := 0
			for _, a := range s.Attempts {
				if a.Competency == comp {
					count++
				}
			}
			covSum += 1 / float64(1+count)
		}
	}
	r := rand.New(rand.NewSource(seed))
	draw := r.Float64()
	chosen := ""
	for _, comp := range Competencies {
		qs := groups[comp]
		if len(qs) == 0 {
			continue
		}
		count := 0
		for _, a := range s.Attempts {
			if a.Competency == comp {
				count++
			}
		}
		w := s.Config.GapWeight*gap(comp)/gapSum + s.Config.CoverageWeight*(1/float64(1+count))/covSum + s.Config.ExplorationWeight/float64(len(groups))
		d.Weights[comp] = w
		draw -= w
		if chosen == "" && draw <= 0 {
			chosen = comp
		}
		for _, q := range qs {
			d.CandidateIDs = append(d.CandidateIDs, q.ID)
		}
	}
	if chosen == "" {
		for _, comp := range Competencies {
			if len(groups[comp]) > 0 {
				chosen = comp
			}
		}
	}
	sort.Strings(d.CandidateIDs)
	qs := groups[chosen]
	target := level(s.Profiles[chosen].Difficulty)
	sort.Slice(qs, func(i, j int) bool {
		di, dj := abs(level(qs[i].Difficulty)-target), abs(level(qs[j].Difficulty)-target)
		if di != dj {
			return di < dj
		}
		if level(qs[i].Difficulty) != level(qs[j].Difficulty) {
			return level(qs[i].Difficulty) < level(qs[j].Difficulty)
		}
		if s.Exposure[qs[i].ID] != s.Exposure[qs[j].ID] {
			return s.Exposure[qs[i].ID] < s.Exposure[qs[j].ID]
		}
		return qs[i].ID < qs[j].ID
	})
	best := qs[0]
	ties := []Question{best}
	for _, q := range qs[1:] {
		if q.Difficulty == best.Difficulty && s.Exposure[q.ID] == s.Exposure[best.ID] {
			ties = append(ties, q)
		}
	}
	best = ties[r.Intn(len(ties))]
	d.QuestionID = best.ID
	d.Reason = fmt.Sprintf("Refuerzo de %s; dominio estimado %.1f%%; dificultad %s", chosen, s.Profiles[chosen].Mean()*100, best.Difficulty)
	if level(best.Difficulty) != target {
		d.Limitations = append(d.Limitations, "No hay pregunta elegible en la dificultad objetivo; se usa el nivel disponible más cercano")
	}
	for _, comp := range Competencies {
		if comp != chosen && len(groups[comp]) == 0 {
			d.Limitations = append(d.Limitations, "Sin candidato disponible para "+comp)
		}
	}
	return d, nil
}
func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// ChooseCase prioriza la brecha que el banco puede reforzar y la menor exposición.
func ChooseCase(s *Session) string { return ChooseCaseWithGaps(s, nil) }
func ChooseCaseWithGaps(s *Session, gaps map[string]float64) string {
	best := ""
	score := math.Inf(-1)
	for _, c := range s.Bank {
		if Contains(s.UsedCaseIDs, c.ID) || Reachable(c) < s.QuestionsPerCase {
			continue
		}
		sum := 0.0
		seen := map[string]bool{}
		exp := 0
		for _, q := range c.Questions {
			if q.Type == "single_choice" {
				seen[q.Competency] = true
				exp += s.Exposure[q.ID]
			}
		}
		for comp := range seen {
			if gaps == nil {
				sum += 1 - s.Profiles[comp].Mean()
			} else {
				sum += gaps[comp]
			}
		}
		v := sum/float64(max(1, len(seen))) - .05*float64(exp)
		if v > score || (v == score && (best == "" || c.ID < best)) {
			score = v
			best = c.ID
		}
	}
	return best
}
