package learning

import (
	"net/http"
	"odyss/internal/domain"
	"odyss/internal/platform"
)

// Observed is an empirical session score, never a historical posterior/prediction.
func Observed(attempts []domain.Attempt) []map[string]any {
	out := []map[string]any{}
	for _, comp := range domain.Competencies {
		n, k := 0, 0
		for _, a := range attempts {
			if a.Competency == comp {
				n++
				if a.Correct {
					k++
				}
			}
		}
		var value any
		state := "no_evidence"
		if n > 0 {
			value = 100 * float64(k) / float64(n)
			state = "initial_evidence"
		}
		out = append(out, map[string]any{"competency": comp, "answers": n, "correct": k, "value": value, "evidence": state, "difficulty": "", "recommend_reforcement": n > 0 && k < n})
	}
	return out
}
func caseResults(s domain.Session) []map[string]any {
	out := []map[string]any{}
	for _, id := range s.UsedCaseIDs {
		as := []domain.Attempt{}
		for _, a := range s.Attempts {
			if a.CaseID == id {
				as = append(as, a)
			}
		}
		c := s.Case(id)
		if c != nil {
			out = append(out, map[string]any{"case_id": id, "title": c.Title, "answers": len(as), "competencies": Observed(as)})
		}
	}
	return out
}
func (a API) progress(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	for _, key := range []string{"discipline_id", "specialty_id", "topic_id"} {
		if v := q.Get(key); v != "" && !platform.UUID(v) {
			platform.Error(w, platform.Bad("Filtro inválido"))
			return
		}
	}
	rows, err := a.App.Store.DB.QueryContext(r.Context(), `SELECT a.competency,a.correct FROM attempts a JOIN sessions s ON s.id=a.session_id JOIN routes rt ON rt.id=s.route_id JOIN session_content sc ON sc.session_id=a.session_id AND sc.case_id=a.case_id WHERE a.student_id=$1 AND ($2='' OR COALESCE(sc.snapshot->'editorial_metadata'->>'discipline_id',rt.discipline_id::text)=$2) AND ($3='' OR COALESCE(sc.snapshot->'editorial_metadata'->>'specialty_id',rt.specialty_id::text)=$3) AND ($4='' OR a.topic_id::text=$4) ORDER BY a.answered_at,a.id`, platform.Who(r).StudentID, q.Get("discipline_id"), q.Get("specialty_id"), q.Get("topic_id"))
	if err != nil {
		platform.Error(w, err)
		return
	}
	defer rows.Close()
	attempts := []domain.Attempt{}
	for rows.Next() {
		var a domain.Attempt
		if err = rows.Scan(&a.Competency, &a.Correct); err != nil {
			platform.Error(w, err)
			return
		}
		attempts = append(attempts, a)
	}
	if err = rows.Err(); err != nil {
		platform.Error(w, err)
		return
	}
	platform.JSON(w, 200, map[string]any{"axes": Observed(attempts), "answers": len(attempts), "note": "El porcentaje describe respuestas registradas; no certifica dominio. La LSTM experimental no calcula esta nota."})
}
