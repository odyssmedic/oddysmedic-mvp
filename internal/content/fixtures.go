package content

import (
	"context"
	"fmt"
	"odyss/internal/domain"
	"odyss/internal/platform"
)

const DisciplineID = "10000000-0000-4000-8000-000000000001"
const SpecialtyID = "10000000-0000-4000-8000-000000000002"
const TopicID = "10000000-0000-4000-8000-000000000003"

// Los fixtures ejercitan reglas de software; no constituyen material clínico.
func (s Store) Seed(ctx context.Context) error {
	if platform.Env("DEMO_MODE", "true") != "true" {
		return nil
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO disciplines VALUES('`+DisciplineID+`','Medicina interna') ON CONFLICT DO NOTHING`); err != nil {
		return err
	}
	if platform.Env("SEED_SOFTWARE_FIXTURES", "false") != "true" {
		_, err := s.DB.ExecContext(ctx, `UPDATE cases SET status='archived' WHERE editorial_metadata->>'content_kind'='software_fixture' OR (id IN ('20000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000002','20000000-0000-4000-8000-000000000003','20000000-0000-4000-8000-000000000004','20000000-0000-4000-8000-000000000005','20000000-0000-4000-8000-000000000006') AND source_key='DEMO-' || right(id::text,3))`)
		return err
	}
	for _, q := range []string{`INSERT INTO disciplines VALUES('` + DisciplineID + `','Medicina interna') ON CONFLICT DO NOTHING`, `INSERT INTO specialties VALUES('` + SpecialtyID + `','` + DisciplineID + `','Endocrinología · pruebas de integración') ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name`, `INSERT INTO topics VALUES('` + TopicID + `','` + SpecialtyID + `','Banco sintético para verificar el algoritmo') ON CONFLICT DO NOTHING`} {
		if _, err := s.DB.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	for ci := 1; ci <= 6; ci++ {
		id := fmt.Sprintf("20000000-0000-4000-8000-%012d", ci)
		var exists bool
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cases WHERE id=$1)`, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			if err := s.upgradeFixture(ctx, id); err != nil {
				return err
			}
			continue
		}
		c := domain.Case{ID: id, TopicID: TopicID, SourceKey: fmt.Sprintf("DEMO-%03d", ci), Title: fmt.Sprintf("Fixture educativo %d", ci), InitialContext: "Caso sintético de prueba de software. Seleccione la alternativa de control indicada para ejercitar aciertos o errores.", Demo: true, EditorialMetadata: map[string]string{"content_kind": "software_fixture"}, Status: "draft", Pearls: []string{"La dificultad y el dominio son conceptos independientes.", "La ruta cambia con evidencia acumulada por competencia."}, Blocks: []domain.Block{}, Questions: []domain.Question{}}
		for compi, comp := range domain.Competencies {
			for li, difficulty := range domain.Difficulties {
				for repeat := 0; repeat < 2; repeat++ {
					n := compi*6 + li*2 + repeat + 1
					qid := fmt.Sprintf("30000000-0000-4000-8000-%012d", ci*100+n)
					correct := []string{"A", "B", "C"}[(ci+compi+li+repeat)%3]
					q := domain.Question{ID: qid, CaseID: id, SourceKey: fmt.Sprintf("P%d", n), Type: "single_choice", Prompt: fmt.Sprintf("Prueba %s / %s. Para simular un acierto seleccione %s.", comp, difficulty, correct), Difficulty: difficulty, Competency: comp, Tags: []string{"fixture"}, Options: []domain.Option{{ID: "A", Text: "Alternativa A"}, {ID: "B", Text: "Alternativa B"}, {ID: "C", Text: "Alternativa C"}, {ID: "D", Text: "Alternativa D"}}, CorrectOptionID: correct, Explanation: "Este resultado verifica exclusivamente el comportamiento del backend.", Feedback: "Observe el dominio y los pesos de la siguiente recomendación.", Source: "Fixture Odyss: no usar como contenido clínico", Requires: []string{}, Status: "draft"}
					if repeat == 1 {
						q.Requires = []string{fmt.Sprintf("30000000-0000-4000-8000-%012d", ci*100+n-1)}
					}
					c.Questions = append(c.Questions, q)
				}
			}
		}
		c.Blocks = append(c.Blocks, domain.Block{ID: "context-1", Text: "Información adicional desbloqueada tras la primera pregunta básica de evaluación inicial.", After: []string{c.Questions[0].ID}})
		if err := s.SaveDraft(ctx, c, true); err != nil {
			return err
		}
		if err := s.Publish(ctx, c.ID); err != nil {
			return err
		}
	}
	return nil
}

// Upgrade only published software fixtures in one transaction. No existing
// published snapshot or student session is edited, even across a process crash.
func (s Store) upgradeFixture(ctx context.Context, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM cases WHERE id=$1 FOR UPDATE`, id).Scan(&status); err != nil {
		return err
	}
	if status != "published" {
		return nil
	}
	c, err := loadCase(ctx, tx, id)
	if err != nil {
		return err
	}
	if !c.Demo {
		return nil
	}
	changed := false
	published := []domain.Question{}
	for _, q := range c.Questions {
		if q.Status == "archived" {
			continue
		}
		if len(q.Options) == 3 && q.Options[0].ID == "A" && q.Options[1].ID == "B" && q.Options[2].ID == "C" {
			q.Options = append(q.Options, domain.Option{ID: "D", Text: "Alternativa D"})
			if _, err = tx.ExecContext(ctx, `INSERT INTO options(question_id,id,text) VALUES($1,'D','Alternativa D')`, q.ID); err != nil {
				return err
			}
			changed = true
		}
		published = append(published, q)
	}
	if !changed {
		return nil
	}
	c.Questions = published
	c.Version++
	if err = domain.ValidateCase(c); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO case_versions(case_id,version,snapshot) VALUES($1,$2,$3)`, c.ID, c.Version, raw(c)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE cases SET version=$2 WHERE id=$1`, c.ID, c.Version); err != nil {
		return err
	}
	return tx.Commit()
}
