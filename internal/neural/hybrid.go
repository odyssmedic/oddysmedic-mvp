package neural

import (
	"fmt"
	"math"
	"odyss/internal/domain"
)

// HybridRecommender mezcla brechas, no notas. Las reglas mantienen cobertura,
// exploración, rachas, dificultad, exposición histórica y dependencias clínicas.
type HybridRecommender struct{ Predictor Predictor }

func (h HybridRecommender) Recommend(s domain.Session, seed int64) (domain.Decision, error) {
	baseline, err := domain.Select(&s, seed)
	if err != nil {
		return baseline, err
	}
	if s.Config.RecommendationMode != "hybrid_lstm" {
		return baseline, nil
	}
	evidence := &domain.NeuralEvidence{Status: "fallback", Blend: s.Config.NeuralWeight, BaselineWeights: baseline.Weights, BaselineQuestionID: baseline.QuestionID}
	baseline.Neural = evidence
	fallback := func(message string) (domain.Decision, error) {
		evidence.Message = message
		baseline.Limitations = append(baseline.Limitations, message)
		return baseline, nil
	}
	if h.Predictor == nil {
		return fallback("No hay servicio LSTM configurado; se usan reglas")
	}
	attempts := append(append([]domain.Attempt{}, s.History...), s.Attempts...)
	if len(attempts) > 200 {
		attempts = attempts[len(attempts)-200:]
	}
	events := make([]Event, 0, len(attempts))
	for _, a := range attempts {
		events = append(events, Event{a.Competency, a.Difficulty, a.Correct, a.DurationMS})
	}
	if len(events) < 2 {
		evidence.Status = "cold_start"
		evidence.HistoryLength = len(events)
		evidence.Message = "Evidencia inicial: se usan reglas y cobertura. Dos intentos son un umbral técnico, no una garantía de fiabilidad."
		return baseline, nil
	}
	prediction, err := h.Predictor.Predict(events, s.Config.NeuralModelVersion)
	if err != nil {
		return fallback("LSTM no disponible o versión incompatible; se usan reglas")
	}
	if prediction.ModelVersion == "" || prediction.TrainingSource == "" || prediction.HistoryLength != len(events) || (s.Config.NeuralModelVersion != "" && s.Config.NeuralModelVersion != prediction.ModelVersion) {
		return fallback("Metadatos LSTM inválidos; se usan reglas")
	}
	gaps := map[string]float64{}
	success := map[string]float64{}
	for _, comp := range domain.Competencies {
		for _, difficulty := range domain.Difficulties {
			p, ok := prediction.Probabilities[comp][difficulty]
			if !ok || math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 1 {
				return fallback("Probabilidades LSTM inválidas; se usan reglas")
			}
		}
		p := prediction.Probabilities[comp][s.Profiles[comp].Difficulty]
		success[comp] = p
		gaps[comp] = math.Max(1e-9, (1-s.Config.NeuralWeight)*(1-s.Profiles[comp].Mean())+s.Config.NeuralWeight*(1-p))
	}
	evidence.ModelVersion = prediction.ModelVersion
	evidence.TrainingSource = prediction.TrainingSource
	evidence.HistoryLength = prediction.HistoryLength
	evidence.PredictedSuccess = success
	evidence.Probabilities = prediction.Probabilities
	evidence.Trace = prediction.Trace
	decision, err := domain.SelectWithGaps(&s, seed, gaps)
	if err != nil {
		return fallback("No se pudo combinar la predicción; se usan reglas")
	}
	evidence.Status = "used"
	evidence.ChangedSelection = decision.QuestionID != baseline.QuestionID
	decision.Neural = evidence
	decision.Algorithm = s.Config.Version + "+lstm:" + prediction.ModelVersion
	decision.Reason = fmt.Sprintf("%s. LSTM aporta %.0f%% a la brecha de refuerzo; entrenamiento: %s", decision.Reason, s.Config.NeuralWeight*100, prediction.TrainingSource)
	return decision, nil
}

// ChooseCase applies the same validated neural evidence to the next patient's
// competency gaps. The case plan itself remains an authorized clinical sequence.
func (h HybridRecommender) ChooseCase(s domain.Session, seed int64) (domain.CaseSelection, error) {
	baseline := domain.ChooseCase(&s)
	selection := domain.CaseSelection{CaseID: baseline, BaselineCaseID: baseline, Reason: "Brecha observada y exposición previa"}
	for _, c := range s.Bank {
		if !domain.Contains(s.UsedCaseIDs, c.ID) && domain.Reachable(c) >= s.QuestionsPerCase {
			selection.CandidateCount++
		}
	}
	if selection.CandidateCount < 2 || s.Config.RecommendationMode != "hybrid_lstm" {
		if selection.CandidateCount == 1 {
			selection.Reason = "Solo hay un caso elegible; se respeta su secuencia"
		}
		return selection, nil
	}
	probe := s
	probe.ActiveCaseID = baseline
	decision, err := h.Recommend(probe, seed)
	if err != nil {
		return selection, err
	}
	selection.Neural = decision.Neural
	if decision.Neural == nil || decision.Neural.Status != "used" {
		selection.Reason = "Reglas: modelo sin contexto suficiente o no disponible"
		return selection, nil
	}
	gaps := map[string]float64{}
	for _, comp := range domain.Competencies {
		p := decision.Neural.PredictedSuccess[comp]
		gaps[comp] = (1-s.Config.NeuralWeight)*(1-s.Profiles[comp].Mean()) + s.Config.NeuralWeight*(1-p)
	}
	selection.CaseID = domain.ChooseCaseWithGaps(&s, gaps)
	selection.Neural.ChangedSelection = selection.CaseID != baseline
	selection.Reason = "Brecha observada combinada con predicción LSTM y exposición previa"
	return selection, nil
}
