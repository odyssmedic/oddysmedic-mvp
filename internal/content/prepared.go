package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"odyss/internal/domain"
)

// PreparedBank is a reviewed technical transformation, not clinical approval.
type PreparedBank struct {
	Version    string        `json:"version"`
	SourceHash string        `json:"source_csv_sha256"`
	Cases      []domain.Case `json:"cases"`
}

func ReadPrepared(reader io.Reader) (PreparedBank, error) {
	var bank PreparedBank
	decoder := json.NewDecoder(io.LimitReader(reader, 12<<20))
	if err := decoder.Decode(&bank); err != nil {
		return bank, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return bank, fmt.Errorf("un único objeto JSON requerido")
	}
	if bank.Version == "" || bank.SourceHash == "" || len(bank.Cases) == 0 {
		return bank, fmt.Errorf("banco preparado incompleto")
	}
	seen := map[string]bool{}
	for _, c := range bank.Cases {
		if seen[c.SourceKey] || c.SourceKey == "" || c.EditorialMetadata["tema"] == "" || c.EditorialMetadata["especialidad"] == "" || c.EditorialMetadata["source_csv_sha256"] != bank.SourceHash || c.EditorialMetadata["prepared_fingerprint"] == "" || c.EditorialMetadata["technical_review_status"] != "passed" || c.EditorialMetadata["clinical_review_status"] != "pending" || c.EditorialMetadata["content_kind"] != "clinical_demo" || !c.Demo {
			return bank, fmt.Errorf("caso preparado inválido: %s", c.SourceKey)
		}
		seen[c.SourceKey] = true
		c.TopicID = "pending-taxonomy-resolution"
		if err := domain.ValidateCase(c); err != nil {
			return bank, fmt.Errorf("%s: %w", c.SourceKey, err)
		}
	}
	return bank, nil
}

// ApplyPrepared updates draft content or publishes a NEW version atomically per
// case. Existing case/question identities are preserved and snapshots immutable.
func (s Store) ApplyPrepared(ctx context.Context, c domain.Case, discipline string) (bool, error) {
	// Remapping database identities must not mutate the caller's prepared artifact.
	c.Questions = append([]domain.Question(nil), c.Questions...)
	for i := range c.Questions {
		c.Questions[i].Requires = append([]string(nil), c.Questions[i].Requires...)
	}
	c.Blocks = append([]domain.Block(nil), c.Blocks...)
	for i := range c.Blocks {
		c.Blocks[i].After = append([]string(nil), c.Blocks[i].After...)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, c.SourceKey); err != nil {
		return false, err
	}
	var specialty, topic string
	err = tx.QueryRowContext(ctx, `INSERT INTO specialties(id,discipline_id,name) VALUES($1,$2,$3) ON CONFLICT(discipline_id,name) DO UPDATE SET name=EXCLUDED.name RETURNING id`, domain.ID(), discipline, c.EditorialMetadata["especialidad"]).Scan(&specialty)
	if err != nil {
		return false, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO topics(id,specialty_id,name) VALUES($1,$2,$3) ON CONFLICT(specialty_id,name) DO UPDATE SET name=EXCLUDED.name RETURNING id`, domain.ID(), specialty, c.EditorialMetadata["tema"]).Scan(&topic)
	if err != nil {
		return false, err
	}
	c.TopicID = topic
	var existingID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM cases WHERE source_key=$1 FOR UPDATE`, c.SourceKey).Scan(&existingID)
	create := err == sql.ErrNoRows
	if err != nil && !create {
		return false, err
	}
	if !create {
		existing, e := loadCase(ctx, tx, existingID)
		if e != nil {
			return false, e
		}
		if existing.EditorialMetadata["clinical_review_status"] == "validated" {
			return false, fmt.Errorf("%s ya tiene revisión clínica; requiere revisión editorial explícita", c.SourceKey)
		}
		if existing.Status == "published" && existing.EditorialMetadata["prepared_fingerprint"] == c.EditorialMetadata["prepared_fingerprint"] {
			return false, nil
		}
		if existing.Status == "archived" {
			return false, fmt.Errorf("no reactivar automáticamente un caso archivado: %s", c.SourceKey)
		}
		oldIDs := map[string]string{}
		for _, q := range existing.Questions {
			oldIDs[q.SourceKey] = q.ID
		}
		remap := map[string]string{}
		c.ID = existingID
		for i := range c.Questions {
			q := &c.Questions[i]
			newID := oldIDs[q.SourceKey]
			if newID == "" {
				newID = q.ID
			}
			remap[q.ID] = newID
			q.ID = newID
			q.CaseID = c.ID
		}
		for i := range c.Questions {
			for j, id := range c.Questions[i].Requires {
				c.Questions[i].Requires[j] = remap[id]
			}
		}
		for i := range c.Blocks {
			for j, id := range c.Blocks[i].After {
				c.Blocks[i].After[j] = remap[id]
			}
		}
		if _, err = tx.ExecContext(ctx, `UPDATE cases SET status='draft' WHERE id=$1`, c.ID); err != nil {
			return false, err
		}
	}
	if err = saveDraft(ctx, tx, c, create); err != nil {
		return false, err
	}
	if err = publish(ctx, tx, c.ID); err != nil {
		return false, err
	}
	if c.EditorialMetadata["especialidad"] == "Endocrinología" {
		var curriculum string
		err = tx.QueryRowContext(ctx, `INSERT INTO topics(id,specialty_id,name) VALUES($1,$2,'Recorrido integral de Endocrinología') ON CONFLICT(specialty_id,name) DO UPDATE SET name=EXCLUDED.name RETURNING id`, domain.ID(), specialty).Scan(&curriculum)
		if err != nil {
			return false, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO topic_cases(topic_id,case_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, curriculum, c.ID); err != nil {
			return false, err
		}
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
