// Paquete repository · decisiones del motor en PostgreSQL.
//
// Capa: repositorio.
// Responsabilidad: el SQL de la tabla decision_adaptativa. Es REGISTRAR-DECISIÓN del
// pseudocódigo: cada recomendación de misión y cada variante elegida queda escrita aquí.
package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"oddysmedic/internal/model"
)

// DecisionPG implementa DecisionRepository sobre PostgreSQL.
type DecisionPG struct {
	bd *BaseDeDatos
}

// NuevoDecisionPG construye el repositorio de decisiones.
//
// Parámetro: bd, la conexión. Devuelve el repositorio listo.
func NuevoDecisionPG(bd *BaseDeDatos) *DecisionPG {
	return &DecisionPG{bd: bd}
}

// Columnas de una decisión, en el orden en que las lee leerDecision. La regla se devuelve por
// su código (MOT-0001), que es lo que entiende el resto de la aplicación.
const columnasDeDecision = `
	d.id, d.estudiante_id, d.sesion_origen_id, regla.codigo, d.mision_elegida_id, d.sesion_destino_id,
	d.probabilidad_estimada, d.motivo, d.fecha, d.es_demo, d.tipo, d.posicion_id, d.variante_elegida_id, d.detalle`

// fila es lo que tienen en común pgx.Row (una fila) y pgx.Rows (varias): se pueden leer con Scan.
type fila interface {
	Scan(destinos ...any) error
}

// leerDecision copia una fila de decision_adaptativa en la estructura del dominio.
//
// Parámetro: f, la fila posicionada. Devuelve la decisión.
// Errores: los de Scan (incluido «no hay filas»).
// Existe para no repetir la lista de catorce columnas en cada consulta.
func leerDecision(f fila) (model.DecisionAdaptativa, error) {
	var decision model.DecisionAdaptativa
	err := f.Scan(
		&decision.ID, &decision.EstudianteID, &decision.SesionOrigenID, &decision.ReglaCodigo,
		&decision.MisionElegidaID, &decision.SesionDestinoID, &decision.ProbabilidadEstimada,
		&decision.Motivo, &decision.Fecha, &decision.EsDemo, &decision.Tipo,
		&decision.PosicionID, &decision.VarianteElegidaID, &decision.Detalle)
	return decision, err
}

// Registrar inserta una decisión del motor.
//
// Parámetros: ctx; decision, con el código de la regla que la produjo.
// Devuelve la decisión con el id y la fecha que generó la base.
// Errores: la regla no existe; fallo de la base o de una restricción.
// Existe porque el tutor debe poder explicar siempre por qué el alumno vio lo que vio.
func (r *DecisionPG) Registrar(ctx context.Context, decision model.DecisionAdaptativa) (model.DecisionAdaptativa, error) {
	// La regla llega por código y se guarda por id: la subconsulta la resuelve. Se toma la
	// versión más alta de ese código.
	const sql = `
		INSERT INTO decision_adaptativa
		    (estudiante_id, sesion_origen_id, regla_id, mision_elegida_id, sesion_destino_id,
		     probabilidad_estimada, motivo, es_demo, tipo, posicion_id, variante_elegida_id, detalle, fecha)
		VALUES ($1, $2,
		        (SELECT id FROM regla_adaptacion WHERE codigo = $3 ORDER BY version DESC LIMIT 1),
		        $4, $5, $6, $7, $8, $9, $10, $11, $12, COALESCE($13, now()))
		RETURNING id, fecha`

	detalle := decision.Detalle
	if detalle == nil {
		detalle = map[string]any{} // la columna no admite NULL: un JSON vacío es «sin detalle»
	}

	err := r.bd.consultor(ctx).QueryRow(ctx, sql,
		decision.EstudianteID, decision.SesionOrigenID, decision.ReglaCodigo, decision.MisionElegidaID,
		decision.SesionDestinoID, decision.ProbabilidadEstimada, decision.Motivo, decision.EsDemo,
		decision.Tipo, decision.PosicionID, decision.VarianteElegidaID, detalle, horaOpcional(decision.Fecha),
	).Scan(&decision.ID, &decision.Fecha)
	if err != nil {
		return model.DecisionAdaptativa{}, fmt.Errorf("registrar decisión (%s, regla %s): %w", decision.Tipo, decision.ReglaCodigo, err)
	}
	decision.Detalle = detalle
	return decision, nil
}

// PlanDeSesion devuelve la variante fijada para cada posición de una sesión.
//
// Parámetros: ctx; sesionID. Devuelve una decisión de tipo «Variante» por posición, en orden.
// Errores: fallo de la base.
// Existe porque el plan se decide al iniciar la misión y debe poder recuperarse en cada
// petición posterior (y tras recargar la página): «misión estable».
func (r *DecisionPG) PlanDeSesion(ctx context.Context, sesionID string) ([]model.DecisionAdaptativa, error) {
	sql := `
		SELECT ` + columnasDeDecision + `
		  FROM decision_adaptativa d
		  JOIN regla_adaptacion regla ON regla.id = d.regla_id
		  JOIN posicion p ON p.id = d.posicion_id
		 WHERE d.sesion_destino_id::text = $1 AND d.tipo = 'Variante'
		 ORDER BY p.orden`
	return r.listar(ctx, "leer el plan de la sesión", sql, sesionID)
}

// RefuerzoDeSesion devuelve el plan de refuerzo de una sesión.
//
// Parámetros: ctx; sesionID. Devuelve una decisión de tipo «Refuerzo» por pregunta, en orden.
// Errores: fallo de la base.
// Existe porque las preguntas tipo examen del final de la misión se eligen UNA vez, al terminar la
// última parada de caso, y deben poder recuperarse en cada petición (y tras recargar la página).
func (r *DecisionPG) RefuerzoDeSesion(ctx context.Context, sesionID string) ([]model.DecisionAdaptativa, error) {
	sql := `
		SELECT ` + columnasDeDecision + `
		  FROM decision_adaptativa d
		  JOIN regla_adaptacion regla ON regla.id = d.regla_id
		 WHERE d.sesion_destino_id::text = $1 AND d.tipo = 'Refuerzo'
		 ORDER BY (d.detalle ->> 'orden')::int`
	return r.listar(ctx, "leer el plan de refuerzo de la sesión", sql, sesionID)
}

// RecomendacionVigente devuelve la última recomendación de misión aún sin usar.
//
// Parámetros: ctx; estudianteID. Devuelve la decisión, o nil si no hay ninguna pendiente.
// Errores: fallo de la base.
// Existe para no registrar una recomendación nueva cada vez que el alumno abre la pantalla
// de inicio: mientras no cambie la evidencia, se reutiliza la misma.
func (r *DecisionPG) RecomendacionVigente(ctx context.Context, estudianteID string) (*model.DecisionAdaptativa, error) {
	sql := `
		SELECT ` + columnasDeDecision + `
		  FROM decision_adaptativa d
		  JOIN regla_adaptacion regla ON regla.id = d.regla_id
		 WHERE d.estudiante_id::text = $1 AND d.tipo = 'Misión' AND d.sesion_destino_id IS NULL
		 ORDER BY d.fecha DESC
		 LIMIT 1`

	decision, err := leerDecision(r.bd.consultor(ctx).QueryRow(ctx, sql, estudianteID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("leer la recomendación vigente: %w", err)
	}
	return &decision, nil
}

// VincularDestino anota en qué sesión se aplicó una recomendación.
//
// Parámetros: ctx; decisionID; sesionID, la sesión que el alumno abrió siguiéndola.
// Devuelve nil si se anotó.
// Errores: fallo de la base.
// Existe para cerrar el ciclo recomendación → sesión: así se sabe si el alumno siguió la
// sugerencia, y la regla 1 sabe que ese refuerzo ya se jugó.
func (r *DecisionPG) VincularDestino(ctx context.Context, decisionID, sesionID string) error {
	const sql = `UPDATE decision_adaptativa SET sesion_destino_id = $2 WHERE id::text = $1`

	if _, err := r.bd.consultor(ctx).Exec(ctx, sql, decisionID, sesionID); err != nil {
		return fmt.Errorf("vincular la recomendación con su sesión: %w", err)
	}
	return nil
}

// ListarDeEstudiante devuelve las últimas decisiones de un alumno.
//
// Parámetros: ctx; estudianteID; limite, cuántas como máximo.
// Devuelve las decisiones de la más reciente a la más antigua.
// Errores: fallo de la base.
// Existe para la sección «Decisiones del sistema» de la pantalla de progreso.
func (r *DecisionPG) ListarDeEstudiante(ctx context.Context, estudianteID string, limite int) ([]model.DecisionAdaptativa, error) {
	sql := `
		SELECT ` + columnasDeDecision + `
		  FROM decision_adaptativa d
		  JOIN regla_adaptacion regla ON regla.id = d.regla_id
		 WHERE d.estudiante_id::text = $1
		 ORDER BY d.fecha DESC, d.id
		 LIMIT $2`
	return r.listar(ctx, "listar decisiones", sql, estudianteID, limite)
}

// listar ejecuta una consulta que devuelve varias decisiones.
//
// Parámetros: ctx; accion, el texto para el mensaje de error; sql y sus argumentos.
// Devuelve las decisiones leídas.
// Existe para compartir el bucle de lectura entre PlanDeSesion y ListarDeEstudiante.
func (r *DecisionPG) listar(ctx context.Context, accion, sql string, argumentos ...any) ([]model.DecisionAdaptativa, error) {
	filas, err := r.bd.consultor(ctx).Query(ctx, sql, argumentos...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", accion, err)
	}
	defer filas.Close()

	var decisiones []model.DecisionAdaptativa
	for filas.Next() {
		decision, err := leerDecision(filas)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", accion, err)
		}
		decisiones = append(decisiones, decision)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", accion, err)
	}
	return decisiones, nil
}
