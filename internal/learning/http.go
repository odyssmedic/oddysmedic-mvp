package learning

import (
	"database/sql"
	"net/http"
	"odyss/internal/auth"
	"odyss/internal/domain"
	"odyss/internal/platform"
	"strings"
)

type API struct {
	App  App
	Auth *auth.Service
}

func (a API) Handler() http.Handler {
	m := http.NewServeMux()
	if a.Auth != nil {
		a.Auth.ValidatePreferences = a.App.validatePreferences
		a.Auth.Register(m)
	}
	a.registerCatalog(m)
	a.registerJourney(m)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		platform.Error(w, &platform.APIError{Status: 404, Code: "not_found", Message: "Endpoint no encontrado"})
	})
	m.HandleFunc("POST /api/v1/students", func(w http.ResponseWriter, r *http.Request) {
		if err := platform.RequireAdmin(r); err != nil {
			platform.Error(w, err)
			return
		}
		var s domain.Student
		if err := platform.Decode(w, r, &s); err != nil {
			platform.Error(w, err)
			return
		}
		s.ID = domain.ID()
		if err := validStudent(s); err != nil {
			platform.Error(w, err)
			return
		}
		if _, err := a.App.Store.DB.ExecContext(r.Context(), `INSERT INTO students(id,name,academic_year,stage) VALUES($1,$2,$3,$4)`, s.ID, s.Name, s.AcademicYear, s.Stage); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 201, s)
	})
	m.HandleFunc("GET /api/v1/students/{id}", func(w http.ResponseWriter, r *http.Request) {
		s, err := a.student(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		var exp int
		if err = a.App.Store.DB.QueryRowContext(r.Context(), `SELECT COALESCE(sum(amount),0) FROM exp_movements WHERE student_id=$1`, s.ID).Scan(&exp); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, map[string]any{"student": s, "total_exp": exp})
	})
	m.HandleFunc("PATCH /api/v1/students/{id}", func(w http.ResponseWriter, r *http.Request) {
		s, err := a.student(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		var p struct {
			Name         *string `json:"name"`
			AcademicYear *int    `json:"academic_year"`
			Stage        *string `json:"stage"`
		}
		if err = platform.Decode(w, r, &p); err != nil {
			platform.Error(w, err)
			return
		}
		if p.Name != nil {
			s.Name = *p.Name
		}
		if p.AcademicYear != nil {
			s.AcademicYear = p.AcademicYear
		}
		if p.Stage != nil {
			s.Stage = *p.Stage
		}
		if err = validStudent(s); err != nil {
			platform.Error(w, err)
			return
		}
		if _, err = a.App.Store.DB.ExecContext(r.Context(), `UPDATE students SET name=$2,academic_year=$3,stage=$4 WHERE id=$1`, s.ID, s.Name, s.AcademicYear, s.Stage); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, s)
	})
	m.HandleFunc("GET /api/v1/students/{id}/competencies", func(w http.ResponseWriter, r *http.Request) {
		s, err := a.student(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		topic := r.URL.Query().Get("topic_id")
		if !platform.UUID(topic) {
			platform.Error(w, platform.Bad("topic_id obligatorio e inválido"))
			return
		}
		profiles, err := LoadMastery(r.Context(), a.App.Store.DB, s.ID, topic, "basic")
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, map[string]any{"student_id": s.ID, "topic_id": topic, "axes": Radar(profiles)})
	})
	m.HandleFunc("POST /api/v1/routes", func(w http.ResponseWriter, r *http.Request) {
		var route domain.Route
		if err := platform.Decode(w, r, &route); err != nil {
			platform.Error(w, err)
			return
		}
		if route.StudentID == "" {
			route.StudentID = platform.Who(r).StudentID
		}
		if err := platform.Own(r, route.StudentID); err != nil {
			platform.Error(w, err)
			return
		}
		if !platform.UUID(route.StudentID) || !platform.UUID(route.DisciplineID) || !platform.UUID(route.SpecialtyID) || !platform.UUID(route.TopicID) || strings.TrimSpace(route.Name) == "" {
			platform.Error(w, platform.Bad("name, student_id y jerarquía obligatorios"))
			return
		}
		if route.Mode == "from_zero" {
			route.InitialDifficulty = "basic"
		} else if route.Mode != "custom" || !domain.Contains(domain.Difficulties, route.InitialDifficulty) {
			platform.Error(w, platform.Bad("mode debe ser from_zero/custom; custom requiere initial_difficulty"))
			return
		}
		if _, err := LoadStudent(r.Context(), a.App.Store.DB, route.StudentID); err != nil {
			platform.Error(w, err)
			return
		}
		bank, err := a.App.Content.Bank(r.Context(), route)
		if err != nil {
			platform.Error(w, err)
			return
		}
		if domain.AssessAvailability(bank, 1).EligibleCases == 0 {
			platform.Error(w, insufficientContent(bank, 1, 1))
			return
		}
		route.ID = domain.ID()
		route.Archived = false
		if _, err := a.App.Store.DB.ExecContext(r.Context(), `INSERT INTO routes(id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, route.ID, route.StudentID, route.Name, route.DisciplineID, route.SpecialtyID, route.TopicID, route.Mode, route.InitialDifficulty); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 201, route)
	})
	m.HandleFunc("GET /api/v1/routes", func(w http.ResponseWriter, r *http.Request) {
		student := r.URL.Query().Get("student_id")
		if student == "" {
			student = platform.Who(r).StudentID
		}
		if !platform.UUID(student) {
			platform.Error(w, platform.Bad("student_id obligatorio"))
			return
		}
		if err := platform.Own(r, student); err != nil {
			platform.Error(w, err)
			return
		}
		l, o, err := platform.Pagination(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		rows, err := a.App.Store.DB.QueryContext(r.Context(), `SELECT id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty,archived FROM routes WHERE student_id=$1 ORDER BY name,id LIMIT $2 OFFSET $3`, student, l, o)
		if err != nil {
			platform.Error(w, err)
			return
		}
		defer rows.Close()
		out := []domain.Route{}
		for rows.Next() {
			var v domain.Route
			if err = rows.Scan(&v.ID, &v.StudentID, &v.Name, &v.DisciplineID, &v.SpecialtyID, &v.TopicID, &v.Mode, &v.InitialDifficulty, &v.Archived); err != nil {
				platform.Error(w, err)
				return
			}
			out = append(out, v)
		}
		if err = rows.Err(); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, map[string]any{"items": out, "limit": l, "offset": o})
	})
	m.HandleFunc("GET /api/v1/routes/{id}", func(w http.ResponseWriter, r *http.Request) {
		route, err := a.route(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, route)
	})
	m.HandleFunc("PATCH /api/v1/routes/{id}", func(w http.ResponseWriter, r *http.Request) {
		route, err := a.route(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		var p struct {
			Name string `json:"name"`
		}
		if err = platform.Decode(w, r, &p); err != nil {
			platform.Error(w, err)
			return
		}
		if strings.TrimSpace(p.Name) == "" {
			platform.Error(w, platform.Bad("name obligatorio"))
			return
		}
		route.Name = p.Name
		if _, err = a.App.Store.DB.ExecContext(r.Context(), `UPDATE routes SET name=$2 WHERE id=$1`, route.ID, route.Name); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, route)
	})
	m.HandleFunc("DELETE /api/v1/routes/{id}", func(w http.ResponseWriter, r *http.Request) {
		route, err := a.route(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		tx, err := a.App.Store.DB.BeginTx(r.Context(), nil)
		if err != nil {
			platform.Error(w, err)
			return
		}
		defer tx.Rollback()
		if err = LockStudent(r.Context(), tx, route.StudentID); err != nil {
			platform.Error(w, err)
			return
		}
		if _, err = tx.ExecContext(r.Context(), `UPDATE routes SET archived=true WHERE id=$1`, route.ID); err != nil {
			platform.Error(w, err)
			return
		}
		if err = tx.Commit(); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 204, nil)
	})
	m.HandleFunc("GET /api/v1/routes/{id}/availability", func(w http.ResponseWriter, r *http.Request) {
		route, err := a.route(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		bank, err := a.App.Content.Bank(r.Context(), route)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, domain.AutomaticPracticeAvailability(bank))
	})
	m.HandleFunc("POST /api/v1/routes/{id}/sessions", func(w http.ResponseWriter, r *http.Request) {
		route, err := a.route(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		var v struct {
			CaseCount          int    `json:"case_count"`
			QuestionsPerCase   int    `json:"questions_per_case"`
			RecommendationMode string `json:"recommendation_mode,omitempty"`
		}
		if err = platform.Decode(w, r, &v); err != nil {
			platform.Error(w, err)
			return
		}
		app := a.App
		if v.RecommendationMode != "" {
			if !domain.Contains([]string{"rules", "hybrid_lstm"}, v.RecommendationMode) {
				platform.Error(w, platform.Bad("recommendation_mode inválido"))
				return
			}
			app.Config.RecommendationMode = v.RecommendationMode
		}
		s, err := app.CreateSession(r.Context(), route, v.CaseCount, v.QuestionsPerCase)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 201, PublicSession(s))
	})
	for _, suffix := range []string{"", "/summary"} {
		m.HandleFunc("GET /api/v1/sessions/{id}"+suffix, func(w http.ResponseWriter, r *http.Request) {
			s, err := a.session(r)
			if err != nil {
				platform.Error(w, err)
				return
			}
			if suffix == "" {
				platform.JSON(w, 200, PublicSession(s))
			} else {
				platform.JSON(w, 200, Summary(s))
			}
		})
	}
	m.HandleFunc("POST /api/v1/sessions/{id}/answers", func(w http.ResponseWriter, r *http.Request) {
		if !platform.UUID(r.PathValue("id")) {
			platform.Error(w, platform.Bad("Identificador inválido"))
			return
		}
		var student string
		if err := a.App.Store.DB.QueryRowContext(r.Context(), `SELECT student_id FROM sessions WHERE id=$1`, r.PathValue("id")).Scan(&student); err != nil {
			platform.Error(w, err)
			return
		}
		if err := platform.Own(r, student); err != nil {
			platform.Error(w, err)
			return
		}
		var input AnswerInput
		if err := platform.Decode(w, r, &input); err != nil {
			platform.Error(w, err)
			return
		}
		out, err := a.App.Answer(r.Context(), r.PathValue("id"), student, r.Header.Get("Idempotency-Key"), input)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, out)
	})
	a.registerPresentations(m)
	a.registerObservability(m)
	if a.Auth != nil {
		return platform.MiddlewareWithAuth(m, a.App.Store.DB, a.Auth.Authenticate)
	}
	return platform.Middleware(m, a.App.Store.DB)
}
func validStudent(s domain.Student) error {
	if strings.TrimSpace(s.Name) == "" || len(s.Name) > 200 {
		return platform.Bad("Nombre obligatorio, máximo 200 caracteres")
	}
	if !domain.Contains([]string{"student", "fourth_year", "extern", "intern", "general_practitioner", "resident"}, s.Stage) {
		return platform.Bad("stage inválida")
	}
	if s.AcademicYear != nil && (*s.AcademicYear < 1 || *s.AcademicYear > 10) {
		return platform.Bad("academic_year debe ser 1–10")
	}
	if s.Stage == "student" && s.AcademicYear == nil {
		return platform.Bad("student requiere academic_year")
	}
	if s.Stage == "fourth_year" && (s.AcademicYear == nil || *s.AcademicYear != 4) {
		return platform.Bad("fourth_year requiere academic_year=4")
	}
	return nil
}
func (a API) student(r *http.Request) (domain.Student, error) {
	id := r.PathValue("id")
	if !platform.UUID(id) {
		return domain.Student{}, platform.Bad("Identificador inválido")
	}
	if err := platform.Own(r, id); err != nil {
		return domain.Student{}, err
	}
	return LoadStudent(r.Context(), a.App.Store.DB, id)
}
func (a API) route(r *http.Request) (domain.Route, error) {
	id := r.PathValue("id")
	if !platform.UUID(id) {
		return domain.Route{}, platform.Bad("Identificador inválido")
	}
	route, err := LoadRoute(r.Context(), a.App.Store.DB, id)
	if err != nil {
		return route, err
	}
	return route, platform.Own(r, route.StudentID)
}
func (a API) session(r *http.Request) (domain.Session, error) {
	id := r.PathValue("id")
	if !platform.UUID(id) {
		return domain.Session{}, platform.Bad("Identificador inválido")
	}
	tx, err := a.App.Store.DB.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return domain.Session{}, err
	}
	defer tx.Rollback()
	s, err := LoadSession(r.Context(), tx, id, false)
	if err != nil {
		return s, err
	}
	if err = platform.Own(r, s.StudentID); err != nil {
		return s, err
	}
	return s, tx.Commit()
}
