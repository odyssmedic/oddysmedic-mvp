package learning

import (
	"context"
	"database/sql"
	"net/http"
	"odyss/internal/platform"
	"time"
)

// PresentQuestion is idempotent and does not consume/reselect a question.
// Only the first display counts; refreshing cannot reset a learner's timer.
func (a App) PresentQuestion(ctx context.Context, id, student, question string) (time.Time, error) {
	tx, err := a.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return time.Time{}, err
	}
	defer tx.Rollback()
	session, err := LoadSession(ctx, tx, id, true)
	if err != nil {
		return time.Time{}, err
	}
	if session.StudentID != student {
		return time.Time{}, &platform.APIError{Status: 403, Code: "forbidden", Message: "Recurso de otro estudiante"}
	}
	if session.Status != "active" || session.CurrentQuestionID != question {
		return time.Time{}, platform.Conflict("La pregunta ya no es la actual")
	}
	var presented time.Time
	err = tx.QueryRowContext(ctx, `INSERT INTO question_presentations(session_id,question_id) VALUES($1,$2) ON CONFLICT DO NOTHING RETURNING presented_at`, id, question).Scan(&presented)
	if err == sql.ErrNoRows {
		err = tx.QueryRowContext(ctx, `SELECT presented_at FROM question_presentations WHERE session_id=$1 AND question_id=$2`, id, question).Scan(&presented)
	}
	if err != nil {
		return time.Time{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE sessions SET presented_at=$2 WHERE id=$1`, id, presented); err != nil {
		return time.Time{}, err
	}
	if err = tx.Commit(); err != nil {
		return time.Time{}, err
	}
	return presented, nil
}
func (a API) registerPresentations(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/sessions/{id}/presentations", func(w http.ResponseWriter, r *http.Request) {
		if !platform.UUID(r.PathValue("id")) {
			platform.Error(w, platform.Bad("Identificador inválido"))
			return
		}
		var input struct {
			QuestionID string `json:"question_id"`
		}
		if err := platform.Decode(w, r, &input); err != nil {
			platform.Error(w, err)
			return
		}
		if !platform.UUID(input.QuestionID) {
			platform.Error(w, platform.Bad("question_id inválido"))
			return
		}
		// Cookie students act only as themselves; demo administrators retain existing ownership checks.
		session, err := a.session(r)
		if err != nil {
			platform.Error(w, err)
			return
		}
		presented, err := a.App.PresentQuestion(r.Context(), session.ID, session.StudentID, input.QuestionID)
		if err != nil {
			platform.Error(w, err)
			return
		}
		platform.JSON(w, 200, map[string]any{"question_id": input.QuestionID, "presented_at": presented})
	})
}
