package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"odyss/internal/domain"
	"odyss/internal/platform"
)

type Store struct{ DB *sql.DB }
type Taxon struct {
	ID       string                       `json:"id"`
	Name     string                       `json:"name"`
	ParentID string                       `json:"parent_id,omitempty"`
	Practice *domain.PracticeAvailability `json:"practice,omitempty"`
}

func (s Store) Taxonomy(ctx context.Context, kind, parent string, limit, offset int) ([]Taxon, error) {
	table, col := "disciplines", ""
	switch kind {
	case "specialties":
		table, col = "specialties", "discipline_id"
	case "topics":
		table, col = "topics", "specialty_id"
	}
	query := "SELECT id,name"
	args := []any{}
	if col != "" {
		query += "," + col
	}
	query += " FROM " + table
	if col != "" {
		query += " WHERE " + col + "=$1"
		args = append(args, parent)
	}
	if platform.Env("SEED_SOFTWARE_FIXTURES", "false") != "true" {
		if kind == "specialties" {
			query += " AND id<>'" + SpecialtyID + "'"
		} else if kind == "topics" {
			query += " AND id<>'" + TopicID + "'"
		}
	}
	query += fmt.Sprintf(" ORDER BY name,id LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Taxon{}
	for rows.Next() {
		var t Taxon
		if col == "" {
			err = rows.Scan(&t.ID, &t.Name)
		} else {
			err = rows.Scan(&t.ID, &t.Name, &t.ParentID)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s Store) Hierarchy(ctx context.Context, d, sp, t string) error {
	var exists bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM topics t JOIN specialties s ON s.id=t.specialty_id WHERE t.id=$1 AND s.id=$2 AND s.discipline_id=$3)`, t, sp, d).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return platform.Bad("La jerarquía disciplina/especialidad/tema no corresponde")
	}
	return nil
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s Store) Load(ctx context.Context, id string) (domain.Case, error) {
	return loadCase(ctx, s.DB, id)
}
func loadCase(ctx context.Context, db queryer, id string) (domain.Case, error) {
	var c domain.Case
	var blocks, pearls, metadata []byte
	err := db.QueryRowContext(ctx, `SELECT id,topic_id,source_key,title,initial_context,context_blocks,pearls,editorial_metadata,status,version,demo FROM cases WHERE id=$1`, id).Scan(&c.ID, &c.TopicID, &c.SourceKey, &c.Title, &c.InitialContext, &blocks, &pearls, &metadata, &c.Status, &c.Version, &c.Demo)
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(blocks, &c.Blocks); err != nil {
		return c, err
	}
	if err = json.Unmarshal(pearls, &c.Pearls); err != nil {
		return c, err
	}
	if err = json.Unmarshal(metadata, &c.EditorialMetadata); err != nil {
		return c, err
	}
	c.Questions = []domain.Question{}
	rows, err := db.QueryContext(ctx, `SELECT id,case_id,source_key,type,prompt,difficulty,competency,tags,correct_option_id,expected_answer,explanation,feedback,source,status FROM questions WHERE case_id=$1 ORDER BY source_key,id`, id)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var q domain.Question
		var tags []byte
		if err = rows.Scan(&q.ID, &q.CaseID, &q.SourceKey, &q.Type, &q.Prompt, &q.Difficulty, &q.Competency, &tags, &q.CorrectOptionID, &q.ExpectedAnswer, &q.Explanation, &q.Feedback, &q.Source, &q.Status); err != nil {
			rows.Close()
			return c, err
		}
		if err = json.Unmarshal(tags, &q.Tags); err != nil {
			rows.Close()
			return c, err
		}
		q.Options = []domain.Option{}
		q.Requires = []string{}
		c.Questions = append(c.Questions, q)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return c, err
	}
	for i := range c.Questions {
		q := &c.Questions[i]
		rs, e := db.QueryContext(ctx, `SELECT id,text FROM options WHERE question_id=$1 ORDER BY id`, q.ID)
		if e != nil {
			return c, e
		}
		for rs.Next() {
			var o domain.Option
			if e = rs.Scan(&o.ID, &o.Text); e != nil {
				rs.Close()
				return c, e
			}
			q.Options = append(q.Options, o)
		}
		e = rs.Err()
		rs.Close()
		if e != nil {
			return c, e
		}
		rs, e = db.QueryContext(ctx, `SELECT requires_id FROM question_dependencies WHERE question_id=$1 ORDER BY requires_id`, q.ID)
		if e != nil {
			return c, e
		}
		for rs.Next() {
			var id string
			if e = rs.Scan(&id); e != nil {
				rs.Close()
				return c, e
			}
			q.Requires = append(q.Requires, id)
		}
		e = rs.Err()
		rs.Close()
		if e != nil {
			return c, e
		}
	}
	return c, nil
}
func (s Store) IDs(ctx context.Context, topic string, limit, offset int) ([]string, error) {
	q := `SELECT id FROM cases`
	args := []any{}
	if topic != "" {
		q += ` WHERE topic_id=$1`
		args = append(args, topic)
	}
	q += fmt.Sprintf(` ORDER BY source_key,id LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
func (s Store) Bank(ctx context.Context, topic string) ([]domain.Case, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT v.snapshot FROM cases c JOIN case_versions v ON v.case_id=c.id AND v.version=c.version WHERE (c.topic_id=$1 OR EXISTS(SELECT 1 FROM topic_cases tc WHERE tc.topic_id=$1 AND tc.case_id=c.id)) AND c.status='published' ORDER BY c.id`, topic)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Case{}
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return nil, err
		}
		var c domain.Case
		if err = json.Unmarshal(b, &c); err != nil {
			return nil, err
		}
		if platform.Env("SEED_SOFTWARE_FIXTURES", "false") != "true" && domain.IsSoftwareFixture(c) {
			continue
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func objectJSON(v any) string {
	b, _ := json.Marshal(v)
	if string(b) == "null" {
		return "{}"
	}
	return string(b)
}
func raw(v any) string {
	b, _ := json.Marshal(v)
	if string(b) == "null" {
		return "[]"
	}
	return string(b)
}

// SaveDraft sustituye el borrador completo en una transacción. Las versiones ya
// publicadas permanecen intactas en case_versions; solo se edita un borrador.
func (s Store) SaveDraft(ctx context.Context, c domain.Case, create bool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = saveDraft(ctx, tx, c, create); err != nil {
		return err
	}
	return tx.Commit()
}
func saveDraft(ctx context.Context, tx *sql.Tx, c domain.Case, create bool) error {
	var err error
	if !create {
		var status string
		if err = tx.QueryRowContext(ctx, `SELECT status FROM cases WHERE id=$1 FOR UPDATE`, c.ID).Scan(&status); err != nil {
			return err
		}
		if status != "draft" {
			return platform.Conflict("Crear una nueva revisión antes de editar contenido publicado o archivado")
		}
	}
	if create {
		_, err = tx.ExecContext(ctx, `INSERT INTO cases(id,topic_id,source_key,title,initial_context,context_blocks,pearls,editorial_metadata,status,demo) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'draft',$9)`, c.ID, c.TopicID, c.SourceKey, c.Title, c.InitialContext, raw(c.Blocks), raw(c.Pearls), objectJSON(c.EditorialMetadata), c.Demo)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE cases SET title=$2,initial_context=$3,context_blocks=$4,pearls=$5,editorial_metadata=$6,demo=$7 WHERE id=$1`, c.ID, c.Title, c.InitialContext, raw(c.Blocks), raw(c.Pearls), objectJSON(c.EditorialMetadata), c.Demo)
	}
	if err != nil {
		return err
	}
	// No borrar filas con intentos: el catálogo no comparte tablas con Aprendizaje.
	if _, err = tx.ExecContext(ctx, `DELETE FROM question_dependencies WHERE question_id IN (SELECT id FROM questions WHERE case_id=$1)`, c.ID); err != nil {
		return err
	}
	ids := []string{}
	for _, q := range c.Questions {
		if q.Status == "archived" {
			continue
		}
		ids = append(ids, q.ID)
		_, err = tx.ExecContext(ctx, `INSERT INTO questions(id,case_id,source_key,type,prompt,difficulty,competency,tags,correct_option_id,expected_answer,explanation,feedback,source,status) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'draft') ON CONFLICT(id) DO UPDATE SET source_key=EXCLUDED.source_key,type=EXCLUDED.type,prompt=EXCLUDED.prompt,difficulty=EXCLUDED.difficulty,competency=EXCLUDED.competency,tags=EXCLUDED.tags,correct_option_id=EXCLUDED.correct_option_id,expected_answer=EXCLUDED.expected_answer,explanation=EXCLUDED.explanation,feedback=EXCLUDED.feedback,source=EXCLUDED.source,status='draft' WHERE questions.case_id=EXCLUDED.case_id`, q.ID, c.ID, q.SourceKey, q.Type, q.Prompt, q.Difficulty, q.Competency, raw(q.Tags), q.CorrectOptionID, q.ExpectedAnswer, q.Explanation, q.Feedback, q.Source)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM options WHERE question_id=$1`, q.ID); err != nil {
			return err
		}
		for _, o := range q.Options {
			if _, err = tx.ExecContext(ctx, `INSERT INTO options(question_id,id,text) VALUES($1,$2,$3)`, q.ID, o.ID, o.Text); err != nil {
				return err
			}
		}
	}
	// Preguntas retiradas se archivan; sus claves siguen reservadas.
	if _, err = tx.ExecContext(ctx, `UPDATE questions SET status='archived' WHERE case_id=$1 AND NOT(id=ANY($2::uuid[]))`, c.ID, uuidArray(ids)); err != nil {
		return err
	}
	for _, q := range c.Questions {
		if q.Status == "archived" {
			continue
		}
		for _, dep := range q.Requires {
			if _, err = tx.ExecContext(ctx, `INSERT INTO question_dependencies(question_id,requires_id) VALUES($1,$2)`, q.ID, dep); err != nil {
				return err
			}
		}
	}
	return nil
}

func uuidArray(ids []string) string { return "{" + join(ids) + "}" }
func join(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}
func (s Store) Publish(ctx context.Context, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = publish(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}
func publish(ctx context.Context, tx *sql.Tx, id string) error {
	var err error
	var status string
	var version int
	if err = tx.QueryRowContext(ctx, `SELECT status,version FROM cases WHERE id=$1 FOR UPDATE`, id).Scan(&status, &version); err != nil {
		return err
	}
	if status != "draft" {
		return platform.Conflict("Solo se publica un borrador")
	}
	c, err := loadCase(ctx, tx, id)
	if err != nil {
		return err
	}
	qs := []domain.Question{}
	for _, q := range c.Questions {
		if q.Status != "archived" {
			q.Status = "published"
			qs = append(qs, q)
		}
	}
	c.Questions = qs
	if err = domain.ValidateCase(c); err != nil {
		return &platform.APIError{Status: 422, Code: "invalid_content", Message: err.Error()}
	}
	c.Status = "published"
	c.Version = version + 1
	if _, err = tx.ExecContext(ctx, `INSERT INTO case_versions(case_id,version,snapshot) VALUES($1,$2,$3)`, c.ID, c.Version, raw(c)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE cases SET status='published',version=$2 WHERE id=$1`, id, c.Version); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE questions SET status='published' WHERE case_id=$1 AND status='draft'`, id); err != nil {
		return err
	}
	return nil
}

func (s Store) Status(ctx context.Context, id, status string) error {
	result, err := s.DB.ExecContext(ctx, `UPDATE cases SET status=$2 WHERE id=$1 AND ($2='archived' OR status<>'draft')`, id, status)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return platform.Conflict("Caso inexistente o ya está en borrador")
	}
	return nil
}

// Batch availability avoids a bank request for every topic in the catalog page.
// Only the current published snapshot participates; draft questions never leak.
func (s Store) TopicAvailability(ctx context.Context, topics []Taxon) error {
	if len(topics) == 0 {
		return nil
	}
	ids := make([]string, len(topics))
	banks := map[string][]domain.Case{}
	for i, t := range topics {
		ids[i] = t.ID
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.topic_id,v.snapshot FROM cases c JOIN case_versions v ON v.case_id=c.id AND v.version=c.version WHERE c.status='published' AND c.topic_id=ANY($1::uuid[]) UNION ALL SELECT tc.topic_id,v.snapshot FROM topic_cases tc JOIN cases c ON c.id=tc.case_id JOIN case_versions v ON v.case_id=c.id AND v.version=c.version WHERE c.status='published' AND tc.topic_id=ANY($1::uuid[]) AND tc.topic_id<>c.topic_id`, uuidArray(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var topic string
		var data []byte
		if err = rows.Scan(&topic, &data); err != nil {
			return err
		}
		var c domain.Case
		if err = json.Unmarshal(data, &c); err != nil {
			return err
		}
		if platform.Env("SEED_SOFTWARE_FIXTURES", "false") != "true" && domain.IsSoftwareFixture(c) {
			continue
		}
		banks[topic] = append(banks[topic], c)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for i := range topics {
		availability := domain.AutomaticPracticeAvailability(banks[topics[i].ID])
		topics[i].Practice = &availability
	}
	return nil
}
