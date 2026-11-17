package learning

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"odyss/internal/domain"
	"odyss/internal/platform"
)

func (a API) registerObservability(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/recommender", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"default_mode": a.App.Config.RecommendationMode, "neural_weight": a.App.Config.NeuralWeight, "rules_version": a.App.Config.Version, "model": nil, "model_available": false}
		if a.App.NeuralClient != nil {
			metadata, err := a.App.NeuralClient.Metadata()
			if err == nil {
				out["model"] = metadata
				out["model_available"] = true
			} else {
				out["message"] = "Servicio LSTM no disponible; las sesiones usan fallback a reglas"
			}
		}
		platform.JSON(w, 200, out)
	})
	m.HandleFunc("GET /api/v1/students/{id}/sessions", func(w http.ResponseWriter, r *http.Request) {
		student, err := a.student(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		status := r.URL.Query().Get("status")
		if status != "" && !domain.Contains([]string{"active", "completed", "cancelled"}, status) {
			platform.Error(w, platform.Bad("status debe ser active, completed o cancelled"))
			return
		}
		routeID := r.URL.Query().Get("route_id")
		if routeID != "" && !platform.UUID(routeID) {
			platform.Error(w, platform.Bad("route_id inválido"))
			return
		}
		l, o, err := platform.Pagination(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		rows, err := a.App.Store.DB.QueryContext(r.Context(), `SELECT s.id,s.route_id,s.topic_id,s.status,s.case_count,s.questions_per_case,s.exp,s.created_at,s.plan,(SELECT count(*) FROM attempts a WHERE a.session_id=s.id) FROM sessions s WHERE student_id=$1 AND ($2='' OR status=$2) AND ($3='' OR route_id::text=$3) ORDER BY created_at DESC,id LIMIT $4 OFFSET $5`, student.ID, status, routeID, l, o)
		if err != nil {
			platform.Error(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var s domain.Session
			var count int
			var plan []byte
			if err = rows.Scan(&s.ID, &s.RouteID, &s.TopicID, &s.Status, &s.CaseCount, &s.QuestionsPerCase, &s.EXP, &s.CreatedAt, &plan, &count); err != nil {
				platform.Error(w, err)
				return
			}
			if len(plan) > 0 {
				if err = json.Unmarshal(plan, &s.Plan); err != nil {
					platform.Error(w, err)
					return
				}
			}
			items = append(items, map[string]any{"id": s.ID, "route_id": s.RouteID, "topic_id": s.TopicID, "status": s.Status, "answered": count, "total_questions": s.TotalQuestions(), "exp": s.EXP, "created_at": s.CreatedAt})
		}
		if err = rows.Err(); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, map[string]any{"items": items, "limit": l, "offset": o})
	})
	m.HandleFunc("GET /api/v1/sessions/{id}/decisions", func(w http.ResponseWriter, r *http.Request) {
		s, err := a.session(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		l, o, err := platform.Pagination(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		items := []map[string]any{}
		for i := min(o, len(s.Decisions)); i < min(o+l, len(s.Decisions)); i++ {
			d := s.Decisions[i]
			items = append(items, map[string]any{"ordinal": i, "question_id": d.QuestionID, "algorithm": d.Algorithm, "weights": d.Weights, "reason": d.Reason, "limitations": d.Limitations, "neural": d.Neural, "case_selection": d.CaseSelection})
		}
		platform.JSON(w, 200, map[string]any{"session_id": s.ID, "recommendation_mode": s.Config.RecommendationMode, "total": len(s.Decisions), "items": items, "limit": l, "offset": o})
	})
	m.HandleFunc("GET /api/v1/admin/training-data", a.trainingData)
}

type TrainingEvent struct {
	Competency string `json:"competency"`
	Difficulty string `json:"difficulty"`
	Correct    bool   `json:"correct"`
	DurationMS int64  `json:"duration_ms"`
	Demo       bool   `json:"demo"`
}
type TrainingSequence struct {
	LearnerKey string          `json:"learner_key"`
	TopicKey   string          `json:"topic_key"`
	Events     []TrainingEvent `json:"events"`
}

func pseudonym(id string) string {
	h := sha256.Sum256([]byte("odyss-training-v1:" + id))
	return hex.EncodeToString(h[:])
}

// Una consulta SQL materializa el export con una sola instantánea. No contiene
// nombres, texto clínico, alternativas ni claves; los UUID se seudonimizan.
func (a API) trainingData(w http.ResponseWriter, r *http.Request) {
	if err := platform.RequireAdmin(r); err != nil {
		platform.Error(w, err)
		return
	}
	rows, err := a.App.Store.DB.QueryContext(r.Context(), `SELECT a.student_id,a.topic_id,a.competency,a.difficulty,a.correct,a.duration_ms,COALESCE((sc.snapshot->>'demo')::boolean,false) FROM attempts a JOIN students st ON st.id=a.student_id JOIN session_content sc ON sc.session_id=a.session_id AND sc.case_id=a.case_id WHERE st.data_origin='real' ORDER BY a.student_id,a.topic_id,a.answered_at,a.id LIMIT 100001`)
	if err != nil {
		platform.Error(w, err)
		return
	}
	defer rows.Close()
	sequences := []TrainingSequence{}
	last := ""
	total, demo := 0, 0
	for rows.Next() {
		var student, topic string
		var event TrainingEvent
		if err = rows.Scan(&student, &topic, &event.Competency, &event.Difficulty, &event.Correct, &event.DurationMS, &event.Demo); err != nil {
			platform.Error(w, err)
			return
		}
		total++
		if total > 100000 {
			platform.Error(w, &platform.APIError{Status: 422, Code: "export_too_large", Message: "El export supera 100000 eventos; requiere una exportación offline"})
			return
		}
		if event.Demo {
			demo++
		}
		key := student + ":" + topic
		if key != last {
			sequences = append(sequences, TrainingSequence{LearnerKey: pseudonym(student), TopicKey: pseudonym(topic), Events: []TrainingEvent{}})
			last = key
		}
		sequences[len(sequences)-1].Events = append(sequences[len(sequences)-1].Events, event)
	}
	if err = rows.Err(); err != nil {
		platform.Error(w, err)
		return
	}
	source := "real_attempts"
	if total == 0 {
		source = "empty"
	} else if demo == total {
		source = "fixture_attempts"
	} else if demo > 0 {
		source = "mixed_real_and_fixture"
	}
	platform.JSON(w, 200, map[string]any{"schema_version": "dkt-v1", "source": source, "event_count": total, "fixture_event_count": demo, "sequences": sequences})
}
