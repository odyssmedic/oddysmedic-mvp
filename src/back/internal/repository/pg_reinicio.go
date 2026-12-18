// Paquete repository · el reinicio del progreso de los alumnos en PostgreSQL.
//
// Capa: repositorio.
// Responsabilidad: el SQL que cuenta y borra TODO el progreso de los alumnos y que devuelve la
// calibración de cada variante a su valor inicial. No decide cuál es ese valor inicial: eso es
// una regla del motor (ver service.ReinicioService).
package repository

import (
	"context"
	"fmt"

	"oddysmedic/internal/model"
)

// ReinicioPG implementa ReinicioRepository sobre PostgreSQL.
type ReinicioPG struct {
	bd *BaseDeDatos
}

// NuevoReinicioPG construye el repositorio del reinicio.
//
// Parámetro: bd, la conexión. Devuelve el repositorio listo.
func NuevoReinicioPG(bd *BaseDeDatos) *ReinicioPG {
	return &ReinicioPG{bd: bd}
}

// ContarProgreso cuenta las filas de progreso de alumnos.
//
// Parámetro: ctx. Devuelve las cuentas por tabla.
// Errores: fallo de la base.
// Existe para decirle a quien va a reiniciar QUÉ se va a borrar antes de pedirle confirmación.
func (r *ReinicioPG) ContarProgreso(ctx context.Context) (model.ResumenDeProgreso, error) {
	const sql = `
		SELECT (SELECT count(*) FROM estudiante), (SELECT count(*) FROM sesion), (SELECT count(*) FROM intento),
		       (SELECT count(*) FROM estado_competencia), (SELECT count(*) FROM decision_adaptativa),
		       (SELECT count(*) FROM feedback_sesion)`

	var resumen model.ResumenDeProgreso
	err := r.bd.consultor(ctx).QueryRow(ctx, sql).Scan(&resumen.Estudiantes, &resumen.Sesiones,
		&resumen.Intentos, &resumen.Niveles, &resumen.Decisiones, &resumen.Calificaciones)
	if err != nil {
		return model.ResumenDeProgreso{}, fmt.Errorf("contar el progreso de los alumnos: %w", err)
	}
	return resumen, nil
}

// BorrarProgreso borra todo el progreso de los alumnos y nada más.
//
// Parámetro: ctx (conviene que lleve una transacción: todo o nada).
// Errores: fallo de la base.
// Existe para el reinicio. Se usa DELETE tabla por tabla, de las que dependen de otras a las
// que no dependen de ninguna, y NO TRUNCATE ... CASCADE: si alguna clave foránea no estuviera
// prevista, la base protesta en vez de arrastrar contenido editorial por delante.
// No toca el contenido cargado del banco (casos, preguntas, variantes, misiones...) ni el
// historial de importaciones.
func (r *ReinicioPG) BorrarProgreso(ctx context.Context) error {
	// Orden: primero lo que referencia a las sesiones y a los alumnos.
	for _, tabla := range []string{
		"feedback_sesion", "decision_adaptativa", "intento", "sesion", "estado_competencia", "estudiante",
	} {
		// El nombre de la tabla sale de esta lista fija, nunca de un dato externo.
		if _, err := r.bd.consultor(ctx).Exec(ctx, "DELETE FROM "+tabla); err != nil {
			return fmt.Errorf("borrar %s: %w", tabla, err)
		}
	}
	return nil
}

// VariantesParaReiniciar lista las variantes con lo necesario para calcular su d inicial.
//
// Parámetro: ctx. Devuelve todas las revisiones de variantes.
// Errores: fallo de la base.
func (r *ReinicioPG) VariantesParaReiniciar(ctx context.Context) ([]model.VarianteParaReiniciar, error) {
	const sql = `SELECT id::text, nombre, dificultad_editorial FROM variante ORDER BY clave_excel`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("listar variantes: %w", err)
	}
	defer filas.Close()

	var variantes []model.VarianteParaReiniciar
	for filas.Next() {
		var v model.VarianteParaReiniciar
		if err := filas.Scan(&v.ID, &v.Nombre, &v.DificultadEditorial); err != nil {
			return nil, fmt.Errorf("leer variante: %w", err)
		}
		variantes = append(variantes, v)
	}
	return variantes, filas.Err()
}

// RestaurarCalibracion devuelve una variante a su calibración inicial: d dado y n = 0.
//
// Parámetros: ctx; varianteID; dificultad, el d inicial (lo calcula el servicio).
// Errores: fallo de la base.
// Solo toca las dos columnas del motor: el contenido de la variante no cambia.
func (r *ReinicioPG) RestaurarCalibracion(ctx context.Context, varianteID string, dificultad float64) error {
	const sql = `UPDATE variante SET dificultad_motor = $2, n_respuestas = 0 WHERE id::text = $1`

	if _, err := r.bd.consultor(ctx).Exec(ctx, sql, varianteID, dificultad); err != nil {
		return fmt.Errorf("restaurar la calibración de la variante %s: %w", varianteID, err)
	}
	return nil
}

// BorrarProgresoDe borra el progreso de UN estudiante y deja su fila de estudiante.
//
// Parámetros: ctx (conviene que lleve una transacción); estudianteID.
// Errores: fallo de la base.
// Existe para «Reiniciar este perfil» de la demo. Borra, en este orden (de lo que depende de
// otras tablas a lo que no): calificaciones y respuestas de sus sesiones, sus decisiones, sus
// sesiones y sus niveles de competencia. NO toca la calibración de las variantes (d y n): es
// global y la comparten todos los alumnos, así que no se puede deshacer por alumno.
func (r *ReinicioPG) BorrarProgresoDe(ctx context.Context, estudianteID string) error {
	sentencias := []string{
		`DELETE FROM feedback_sesion WHERE sesion_id IN (SELECT id FROM sesion WHERE estudiante_id::text = $1)`,
		`DELETE FROM decision_adaptativa WHERE estudiante_id::text = $1`,
		`DELETE FROM intento WHERE sesion_id IN (SELECT id FROM sesion WHERE estudiante_id::text = $1)`,
		`DELETE FROM sesion WHERE estudiante_id::text = $1`,
		`DELETE FROM estado_competencia WHERE estudiante_id::text = $1`,
		// «Reiniciar este perfil» también vuelve a activar la bienvenida (D-48), el tutorial de la primera
		// misión (D-46) y la explicación del refuerzo (D-50).
		`UPDATE estudiante SET tutorial_completado = false, bienvenida_vista = false, refuerzo_explicado = false WHERE id::text = $1`,
	}
	for _, sql := range sentencias {
		if _, err := r.bd.consultor(ctx).Exec(ctx, sql, estudianteID); err != nil {
			return fmt.Errorf("borrar el progreso del estudiante %s: %w", estudianteID, err)
		}
	}
	return nil
}
