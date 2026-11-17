package learning

import (
	"context"
	"odyss/internal/content"
	"odyss/internal/domain"
)

// RetireSoftwareFixtures preserves attempts and immutable session content.
// Per-student locks serialize the transition with answer and session creation.
func (s Store) RetireSoftwareFixtures(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT student_id FROM routes WHERE topic_id=$1 UNION SELECT DISTINCT student_id FROM sessions WHERE status='active' ORDER BY student_id`, content.TopicID)
	if err != nil {
		return err
	}
	students := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		students = append(students, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, student := range students {
		if err = LockStudent(ctx, tx, student); err != nil {
			return err
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT id FROM sessions WHERE status='active' ORDER BY id`)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		session, e := LoadSession(ctx, tx, id, true)
		if e != nil {
			return e
		}
		fixture := session.TopicID == content.TopicID
		if c := session.Case(session.ActiveCaseID); c != nil {
			fixture = fixture || domain.IsSoftwareFixture(*c)
		}
		if !fixture {
			continue
		}
		if _, err = tx.ExecContext(ctx, `UPDATE sessions SET status='cancelled',active_case_id=NULL,current_question_id=NULL WHERE id=$1`, id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE routes SET archived=true WHERE id=$1`, session.RouteID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE routes SET archived=true WHERE topic_id=$1`, content.TopicID); err != nil {
		return err
	}
	return tx.Commit()
}
