// El transporte transforma HTTP en operaciones de catálogo. La publicación es
// el límite editorial: los borradores no pueden entrar en una sesión.
package content

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"odyss/internal/domain"
	"odyss/internal/importer"
	"odyss/internal/platform"
	"strings"
)

type API struct{ Store Store }

func (a API) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		platform.Error(w, &platform.APIError{Status: 404, Code: "not_found", Message: "Endpoint no encontrado"})
	})
	for _, kind := range []string{"disciplines", "specialties", "topics"} {
		handler := func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/internal/") && !platform.Who(r).Service {
				platform.Error(w, &platform.APIError{Status: 403, Code: "forbidden", Message: "Requiere identidad de servicio"})
				return
			}
			parent := ""
			if kind == "specialties" {
				parent = r.URL.Query().Get("discipline_id")
			}
			if kind == "topics" {
				parent = r.URL.Query().Get("specialty_id")
			}
			if kind != "disciplines" && !platform.UUID(parent) {
				platform.Error(w, platform.Bad("Identificador padre obligatorio e inválido"))
				return
			}
			l, o, err := platform.Pagination(r)
			if err != nil {
				platform.Error(w, err)
				return
			}
			out, err := a.Store.Taxonomy(r.Context(), kind, parent, l, o)
			if err == nil && kind == "topics" {
				err = a.Store.TopicAvailability(r.Context(), out)
			}
			if err != nil {
				platform.Error(w, err)
				return
			}
			platform.JSON(w, 200, map[string]any{"items": out, "limit": l, "offset": o})
		}
		m.HandleFunc("GET /api/v1/"+kind, handler)
		m.HandleFunc("GET /internal/catalog/"+kind, handler)
	}
	m.HandleFunc("POST /internal/bank", func(w http.ResponseWriter, r *http.Request) {
		if !platform.Who(r).Service {
			platform.Error(w, &platform.APIError{Status: 403, Code: "forbidden", Message: "Requiere token de servicio"})
			return
		}
		var v struct {
			DisciplineID string `json:"discipline_id"`
			SpecialtyID  string `json:"specialty_id"`
			TopicID      string `json:"topic_id"`
		}
		if err := platform.Decode(w, r, &v); err != nil {
			platform.Error(w, err)
			return
		}
		if !platform.UUID(v.DisciplineID) || !platform.UUID(v.SpecialtyID) || !platform.UUID(v.TopicID) {
			platform.Error(w, platform.Bad("Identificadores inválidos"))
			return
		}
		if err := a.Store.Hierarchy(r.Context(), v.DisciplineID, v.SpecialtyID, v.TopicID); err != nil {
			platform.Error(w, err)
			return
		}
		bank, err := a.Store.Bank(r.Context(), v.TopicID)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, map[string]any{"cases": bank})
	})
	m.HandleFunc("POST /api/v1/admin/imports", a.importXLSX)
	m.HandleFunc("GET /api/v1/admin/imports/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := adminID(r); err != nil {
			platform.Error(w, err)
			return
		}
		var data []byte
		if err := a.Store.DB.QueryRowContext(r.Context(), `SELECT report FROM imports WHERE id=$1`, r.PathValue("id")).Scan(&data); err != nil {
			platform.Error(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	m.HandleFunc("GET /api/v1/admin/cases", func(w http.ResponseWriter, r *http.Request) {
		if err := platform.RequireAdmin(r); err != nil {
			platform.Error(w, err)
			return
		}
		l, o, err := platform.Pagination(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		topic := r.URL.Query().Get("topic_id")
		if topic != "" && !platform.UUID(topic) {
			platform.Error(w, platform.Bad("topic_id inválido"))
			return
		}
		ids, err := a.Store.IDs(r.Context(), topic, l, o)
		if err != nil {
			platform.Error(w, err)
			return
		}
		out := []domain.Case{}
		for _, id := range ids {
			c, e := a.Store.Load(r.Context(), id)
			if e != nil {
				platform.Error(w, e)
				return
			}
			out = append(out, c)
		}
		platform.JSON(w, 200, map[string]any{"items": out, "limit": l, "offset": o})
	})
	m.HandleFunc("POST /api/v1/admin/cases", func(w http.ResponseWriter, r *http.Request) {
		if err := platform.RequireAdmin(r); err != nil {
			platform.Error(w, err)
			return
		}
		var c domain.Case
		if err := platform.Decode(w, r, &c); err != nil {
			platform.Error(w, err)
			return
		}
		c.ID = domain.ID()
		c.Version = 0
		c.Status = "draft"
		if !platform.UUID(c.TopicID) || strings.TrimSpace(c.Title) == "" || strings.TrimSpace(c.SourceKey) == "" {
			platform.Error(w, platform.Bad("topic_id, title y source_key obligatorios"))
			return
		}
		prepare(&c)
		if err := a.validateDraft(r, c); err != nil {
			platform.Error(w, err)
			return
		}
		if err := a.Store.SaveDraft(r.Context(), c, true); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 201, c)
	})
	m.HandleFunc("GET /api/v1/admin/cases/{id}", func(w http.ResponseWriter, r *http.Request) {
		c, err := a.adminCase(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, c)
	})
	m.HandleFunc("PATCH /api/v1/admin/cases/{id}", func(w http.ResponseWriter, r *http.Request) {
		c, err := a.adminCase(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		var patch struct {
			Title          *string         `json:"title"`
			InitialContext *string         `json:"initial_context"`
			Blocks         *[]domain.Block `json:"context_blocks"`
			Pearls         *[]string       `json:"pearls"`
		}
		if err = platform.Decode(w, r, &patch); err != nil {
			platform.Error(w, err)
			return
		}
		if patch.Title != nil {
			c.Title = *patch.Title
		}
		if patch.InitialContext != nil {
			c.InitialContext = *patch.InitialContext
		}
		if patch.Blocks != nil {
			c.Blocks = *patch.Blocks
		}
		if patch.Pearls != nil {
			c.Pearls = *patch.Pearls
		}
		if err = a.Store.SaveDraft(r.Context(), c, false); err != nil {
			platform.Error(w, err)
			return
		}
		c, err = a.Store.Load(r.Context(), c.ID)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, c)
	})
	for _, action := range []string{"publish", "revision"} {
		m.HandleFunc("POST /api/v1/admin/cases/{id}/"+action, func(w http.ResponseWriter, r *http.Request) {
			if err := adminID(r); err != nil {
				platform.Error(w, err)
				return
			}
			var err error
			if action == "publish" {
				err = a.Store.Publish(r.Context(), r.PathValue("id"))
			} else {
				err = a.Store.Status(r.Context(), r.PathValue("id"), "draft")
			}
			if err != nil {
				platform.Error(w, err)
				return
			}
			c, err := a.Store.Load(r.Context(), r.PathValue("id"))
			if err != nil {
				platform.Error(w, err)
				return
			}
			platform.JSON(w, 200, c)
		})
	}
	m.HandleFunc("DELETE /api/v1/admin/cases/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := adminID(r); err != nil {
			platform.Error(w, err)
			return
		}
		if err := a.Store.Status(r.Context(), r.PathValue("id"), "archived"); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 204, nil)
	})
	m.HandleFunc("GET /api/v1/admin/questions", func(w http.ResponseWriter, r *http.Request) {
		if err := platform.RequireAdmin(r); err != nil {
			platform.Error(w, err)
			return
		}
		id := r.URL.Query().Get("case_id")
		if !platform.UUID(id) {
			platform.Error(w, platform.Bad("case_id obligatorio"))
			return
		}
		c, err := a.Store.Load(r.Context(), id)
		if err != nil {
			platform.Error(w, err)
			return
		}
		l, o, err := platform.Pagination(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		qs := c.Questions
		start := min(o, len(qs))
		end := min(start+l, len(qs))
		platform.JSON(w, 200, map[string]any{"items": qs[start:end], "limit": l, "offset": o})
	})
	m.HandleFunc("POST /api/v1/admin/questions", func(w http.ResponseWriter, r *http.Request) {
		if err := platform.RequireAdmin(r); err != nil {
			platform.Error(w, err)
			return
		}
		var q domain.Question
		if err := platform.Decode(w, r, &q); err != nil {
			platform.Error(w, err)
			return
		}
		if !platform.UUID(q.CaseID) {
			platform.Error(w, platform.Bad("case_id inválido"))
			return
		}
		c, err := a.Store.Load(r.Context(), q.CaseID)
		if err != nil {
			platform.Error(w, err)
			return
		}
		q.ID = domain.ID()
		q.Status = "draft"
		c.Questions = append(c.Questions, q)
		if err = a.validateDraft(r, c); err != nil {
			platform.Error(w, err)
			return
		}
		if err = a.Store.SaveDraft(r.Context(), c, false); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 201, q)
	})
	m.HandleFunc("GET /api/v1/admin/questions/{id}", func(w http.ResponseWriter, r *http.Request) {
		_, q, err := a.adminQuestion(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, q)
	})
	m.HandleFunc("PATCH /api/v1/admin/questions/{id}", func(w http.ResponseWriter, r *http.Request) {
		c, q, err := a.adminQuestion(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		var patch map[string]json.RawMessage
		if err = platform.Decode(w, r, &patch); err != nil {
			platform.Error(w, err)
			return
		}
		allowed := map[string]bool{}
		for _, f := range []string{"source_key", "type", "prompt", "difficulty", "competency", "tags", "options", "correct_option_id", "expected_answer", "explanation", "feedback", "source", "requires_question_ids"} {
			allowed[f] = true
		}
		data, _ := json.Marshal(q)
		var merged map[string]json.RawMessage
		json.Unmarshal(data, &merged)
		for k, v := range patch {
			if !allowed[k] {
				platform.Error(w, platform.Bad("Campo no editable: "+k))
				return
			}
			merged[k] = v
		}
		data, _ = json.Marshal(merged)
		if err = json.Unmarshal(data, &q); err != nil {
			platform.Error(w, platform.Bad("Tipo de campo inválido"))
			return
		}
		q.Status = "draft"
		for i := range c.Questions {
			if c.Questions[i].ID == q.ID {
				c.Questions[i] = q
			}
		}
		if err = a.validateDraft(r, c); err != nil {
			platform.Error(w, err)
			return
		}
		if err = a.Store.SaveDraft(r.Context(), c, false); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, q)
	})
	m.HandleFunc("DELETE /api/v1/admin/questions/{id}", func(w http.ResponseWriter, r *http.Request) {
		c, q, err := a.adminQuestion(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		for _, other := range c.Questions {
			if domain.Contains(other.Requires, q.ID) {
				platform.Error(w, platform.Conflict("Eliminar primero las dependencias hacia esta pregunta"))
				return
			}
		}
		for _, b := range c.Blocks {
			if domain.Contains(b.After, q.ID) {
				platform.Error(w, platform.Conflict("Eliminar primero las dependencias de contexto"))
				return
			}
		}
		qs := []domain.Question{}
		for _, other := range c.Questions {
			if other.ID != q.ID {
				qs = append(qs, other)
			}
		}
		c.Questions = qs
		if err = a.Store.SaveDraft(r.Context(), c, false); err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 204, nil)
	})
	return platform.Middleware(m, a.Store.DB)
}
func adminID(r *http.Request) error {
	if err := platform.RequireAdmin(r); err != nil {
		return err
	}
	if !platform.UUID(r.PathValue("id")) {
		return platform.Bad("Identificador inválido")
	}
	return nil
}
func (a API) adminCase(r *http.Request) (domain.Case, error) {
	if err := adminID(r); err != nil {
		return domain.Case{}, err
	}
	return a.Store.Load(r.Context(), r.PathValue("id"))
}
func (a API) adminQuestion(r *http.Request) (domain.Case, domain.Question, error) {
	if err := adminID(r); err != nil {
		return domain.Case{}, domain.Question{}, err
	}
	var cid string
	if err := a.Store.DB.QueryRowContext(r.Context(), `SELECT case_id FROM questions WHERE id=$1`, r.PathValue("id")).Scan(&cid); err != nil {
		return domain.Case{}, domain.Question{}, err
	}
	c, err := a.Store.Load(r.Context(), cid)
	if err != nil {
		return c, domain.Question{}, err
	}
	for _, q := range c.Questions {
		if q.ID == r.PathValue("id") {
			return c, q, nil
		}
	}
	return c, domain.Question{}, fmt.Errorf("pregunta no encontrada")
}
func prepare(c *domain.Case) {
	for i := range c.Questions {
		q := &c.Questions[i]
		if q.ID == "" {
			q.ID = domain.ID()
		}
		q.CaseID = c.ID
		q.Status = "draft"
	}
}
func (a API) validateDraft(r *http.Request, c domain.Case) error {
	ids, keys := map[string]bool{}, map[string]bool{}
	for _, q := range c.Questions {
		if !platform.UUID(q.ID) || ids[q.ID] || q.SourceKey == "" || keys[q.SourceKey] {
			return platform.Bad("Identificador o source_key duplicados/vacíos")
		}
		ids[q.ID] = true
		keys[q.SourceKey] = true
		var other string
		err := a.Store.DB.QueryRowContext(r.Context(), `SELECT case_id FROM questions WHERE id=$1`, q.ID).Scan(&other)
		if err == nil && other != c.ID {
			return platform.Bad("La pregunta pertenece a otro caso")
		}
	}
	for _, q := range c.Questions {
		for _, dep := range q.Requires {
			if !ids[dep] {
				return platform.Bad("Dependencia fuera del caso")
			}
		}
	}
	return nil
}
func (a API) importXLSX(w http.ResponseWriter, r *http.Request) {
	if err := platform.RequireAdmin(r); err != nil {
		platform.Error(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		platform.Error(w, platform.Bad("Multipart inválido; máximo 12 MB"))
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	discipline := r.FormValue("discipline_id")
	if !platform.UUID(discipline) {
		platform.Error(w, platform.Bad("discipline_id obligatorio"))
		return
	}
	var exists bool
	if err := a.Store.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM disciplines WHERE id=$1)`, discipline).Scan(&exists); err != nil {
		platform.Error(w, err)
		return
	}
	if !exists {
		platform.Error(w, platform.Bad("Disciplina no encontrada"))
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		platform.Error(w, platform.Bad("Campo file obligatorio"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		platform.Error(w, err)
		return
	}
	cases, report, err := importer.Parse(data)
	if err != nil {
		platform.Error(w, platform.Bad(err.Error()))
		return
	}
	for _, c := range cases {
		specialty := c.Blocks[0].Text
		c.Blocks = []domain.Block{}
		if specialty == "" || c.Title == "" {
			continue
		}
		var sid, tid string
		err = a.Store.DB.QueryRowContext(r.Context(), `INSERT INTO specialties(id,discipline_id,name) VALUES($1,$2,$3) ON CONFLICT(discipline_id,name) DO UPDATE SET name=EXCLUDED.name RETURNING id`, domain.ID(), discipline, specialty).Scan(&sid)
		if err != nil {
			platform.Error(w, err)
			return
		}
		err = a.Store.DB.QueryRowContext(r.Context(), `INSERT INTO topics(id,specialty_id,name) VALUES($1,$2,$3) ON CONFLICT(specialty_id,name) DO UPDATE SET name=EXCLUDED.name RETURNING id`, domain.ID(), sid, c.Title).Scan(&tid)
		if err != nil {
			platform.Error(w, err)
			return
		}
		c.TopicID = tid
		var duplicate bool
		if err = a.Store.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM cases WHERE source_key=$1)`, c.SourceKey).Scan(&duplicate); err != nil {
			platform.Error(w, err)
			return
		}
		if duplicate {
			report.Issues = append(report.Issues, importer.Issue{Sheet: "Datos", Column: "A", Message: "Caso ya importado: " + c.SourceKey})
			continue
		}
		if err = a.Store.SaveDraft(r.Context(), c, true); err != nil {
			platform.Error(w, err)
			return
		}
		report.Imported++
	}
	if _, err = a.Store.DB.ExecContext(r.Context(), `INSERT INTO imports(id,report) VALUES($1,$2)`, report.ID, raw(report)); err != nil {
		platform.Error(w, err)
		return
	}
	platform.JSON(w, 201, report)
}
