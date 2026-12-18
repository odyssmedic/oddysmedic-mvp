// Paquete repository · lecturas y escrituras del motor en PostgreSQL.
//
// Capa: repositorio.
// Responsabilidad: el SQL que el motor necesita sobre el contenido: posiciones y variantes
// permitidas, misiones habilitadas, errores cometidos y la calibración (d, n) de cada variante.
package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"oddysmedic/internal/model"
)

// MotorPG implementa MotorRepository sobre PostgreSQL.
type MotorPG struct {
	bd *BaseDeDatos
	// visibilidad decide qué misiones puede recomendar el motor (ver visibilidad.go).
	visibilidad PoliticaDeVisibilidad
}

// NuevoMotorPG construye el repositorio del motor.
//
// Parámetro: bd, la conexión. Devuelve el repositorio listo.
func NuevoMotorPG(bd *BaseDeDatos, visibilidad PoliticaDeVisibilidad) *MotorPG {
	return &MotorPG{bd: bd, visibilidad: visibilidad}
}

// Fragmento compartido: una fila por (posición, variante permitida), con la competencia
// principal de la pregunta y los tres números del motor (d, n, k).
//
//   - k se cuenta de la tabla opcion: «No sé» no es una fila de opcion, así que no cuenta.
//   - La competencia es el recurso tipo Competencia vinculado a la pregunta con rol Principal.
//     Es un LEFT JOIN: una pregunta sin competencia sigue apareciendo, con el código vacío.
const columnasDePosicion = `
	p.id, p.orden, p.pregunta_id, COALESCE(competencia.codigo, ''),
	v.id, v.nombre, pv.por_defecto, COALESCE(v.dificultad_motor, 0), v.n_respuestas,
	(SELECT count(*) FROM opcion o WHERE o.pregunta_id = p.pregunta_id)`

const juntasDePosicion = `
	JOIN posicion p ON p.mision_id = m.id
	JOIN posicion_variante pv ON pv.posicion_id = p.id
	JOIN variante v ON v.id = pv.variante_id
	LEFT JOIN vinculo_recurso vinculo ON vinculo.pregunta_id = p.pregunta_id AND vinculo.rol = 'Principal'
	LEFT JOIN recurso competencia ON competencia.id = vinculo.recurso_id AND competencia.tipo = 'Competencia'`

// Orden dentro de una misión: por paso; en cada paso, la variante por defecto primero (es el
// desempate de ELEGIR-VARIANTE) y luego por clave, para que el orden sea siempre el mismo.
const ordenDePosicion = `p.orden, pv.por_defecto DESC, v.clave_excel`

// Mision devuelve los datos básicos de una misión.
//
// Parámetros: ctx; misionID. Devuelve la misión.
// Errores: model.ErrNoEncontrado si no existe; fallo de la base.
// Existe para validar que una misión se puede jugar antes de crear la sesión.
func (r *MotorPG) Mision(ctx context.Context, misionID string) (model.MisionBasica, error) {
	sql := `
		SELECT m.id, m.codigo, c.codigo, m.es_demo, m.estado_editorial, m.feedback_aprendizaje,
		       (t.estado = 'Disponible' AND mu.estado = 'Disponible') AS jugable,
		       (` + r.visibilidad.MisionVisible() + `) AS visible
		  FROM mision m
		  JOIN caso c ON c.id = m.caso_id
		  JOIN territorio t ON t.codigo = m.territorio_codigo
		  JOIN mundo mu ON mu.codigo = t.mundo_codigo
		 WHERE m.id::text = $1`

	var mision model.MisionBasica
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, misionID).Scan(
		&mision.ID, &mision.Codigo, &mision.CasoCodigo, &mision.EsDemo,
		&mision.EstadoEditorial, &mision.FeedbackAprendizaje, &mision.Jugable, &mision.Visible)
	if err != nil {
		return model.MisionBasica{}, fmt.Errorf("leer misión %s: %w", misionID, traducirSinFilas(err))
	}
	return mision, nil
}

// PosicionesDeMision devuelve los pasos de una misión con sus variantes permitidas.
//
// Parámetros: ctx; misionID. Devuelve las posiciones en orden (vacío si la misión no tiene).
// Errores: fallo de la base.
// Existe porque es POSICIONES(m) y PERMITIDAS(pos) del pseudocódigo.
func (r *MotorPG) PosicionesDeMision(ctx context.Context, misionID string) ([]model.PosicionDeMision, error) {
	sql := `SELECT ` + columnasDePosicion + `
		  FROM mision m ` + juntasDePosicion + `
		 WHERE m.id::text = $1
		 ORDER BY ` + ordenDePosicion

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, misionID)
	if err != nil {
		return nil, fmt.Errorf("listar posiciones de la misión: %w", err)
	}
	defer filas.Close()

	var posiciones []model.PosicionDeMision
	for filas.Next() {
		var (
			posicion model.PosicionDeMision
			variante model.VariantePermitida
		)
		if err := filas.Scan(
			&posicion.ID, &posicion.Orden, &posicion.PreguntaID, &posicion.CompetenciaCodigo,
			&variante.VarianteID, &variante.Nombre, &variante.PorDefecto,
			&variante.Dificultad, &variante.Respuestas, &variante.Opciones,
		); err != nil {
			return nil, fmt.Errorf("leer posición: %w", err)
		}
		posiciones = agregarVariante(posiciones, posicion, variante)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("recorrer posiciones: %w", err)
	}
	return posiciones, nil
}

// agregarVariante suma una variante a su posición, creando la posición si es la primera vez
// que aparece.
//
// Parámetros: la lista acumulada; la posición de la fila leída; su variante.
// Devuelve la lista actualizada.
// Existe porque la consulta devuelve una fila por variante y hay que reagruparlas por
// posición. Funciona porque las filas llegan ordenadas por posición.
func agregarVariante(posiciones []model.PosicionDeMision, posicion model.PosicionDeMision, variante model.VariantePermitida) []model.PosicionDeMision {
	ultima := len(posiciones) - 1
	if ultima < 0 || posiciones[ultima].ID != posicion.ID {
		posiciones = append(posiciones, posicion)
		ultima++
	}
	posiciones[ultima].Variantes = append(posiciones[ultima].Variantes, variante)
	return posiciones
}

// MisionesHabilitadas devuelve las misiones que se pueden recomendar a un alumno.
//
// Parámetros: ctx; estudianteID, para marcar cuáles ya completó.
// Devuelve las misiones con sus posiciones, ordenadas por nivel de progresión y código.
// Errores: fallo de la base.
// Existe porque es HABILITADAS() del pseudocódigo. «Habilitada» significa: su territorio y su
// mundo están disponibles y la misión es visible (no retirada, última versión y, si la política
// lo pide, adaptable: ver PoliticaDeVisibilidad). Así el motor NUNCA recomienda una misión que
// la pantalla no ofrece.
func (r *MotorPG) MisionesHabilitadas(ctx context.Context, estudianteID string) ([]model.MisionHabilitada, error) {
	sql := `
		SELECT m.id, m.codigo, m.nivel_progresion, m.es_demo,
		       EXISTS (SELECT 1
		                 FROM sesion s
		                 JOIN mision jugada ON jugada.id = s.mision_id
		                WHERE s.estudiante_id::text = $1
		                  AND s.estado = 'Finalizada'
		                  AND jugada.codigo = m.codigo) AS completada,
		       EXISTS (SELECT 1 FROM mision a JOIN caso ca ON ca.id = a.caso_id
		                WHERE ca.codigo = c.codigo AND ` + misionVigenteComo("a") + ` AND ` + precedeA("a", "m") + `) AS continua,
		       EXISTS (SELECT 1 FROM sesion s2 JOIN mision j ON j.id = s2.mision_id JOIN caso cj ON cj.id = j.caso_id
		                WHERE s2.estudiante_id::text = $1 AND s2.estado = 'Finalizada'
		                  AND cj.codigo = c.codigo AND ` + precedeA("j", "m") + `) AS anterior_completada,
		       ` + columnasDePosicion + `
		  FROM mision m
		  JOIN caso c ON c.id = m.caso_id
		  JOIN territorio t ON t.codigo = m.territorio_codigo AND t.estado = 'Disponible'
		  JOIN mundo mu ON mu.codigo = t.mundo_codigo AND mu.estado = 'Disponible'
		  ` + juntasDePosicion + `
		 WHERE ` + r.visibilidad.MisionVisible() + `
		 ORDER BY m.nivel_progresion, m.codigo, ` + ordenDePosicion

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, estudianteID)
	if err != nil {
		return nil, fmt.Errorf("listar misiones habilitadas: %w", err)
	}
	defer filas.Close()

	var misiones []model.MisionHabilitada
	for filas.Next() {
		var (
			mision   model.MisionHabilitada
			posicion model.PosicionDeMision
			variante model.VariantePermitida
		)
		if err := filas.Scan(
			&mision.ID, &mision.Codigo, &mision.NivelProgresion, &mision.EsDemo, &mision.Completada,
			&mision.Continuacion, &mision.AnteriorCompletada,
			&posicion.ID, &posicion.Orden, &posicion.PreguntaID, &posicion.CompetenciaCodigo,
			&variante.VarianteID, &variante.Nombre, &variante.PorDefecto,
			&variante.Dificultad, &variante.Respuestas, &variante.Opciones,
		); err != nil {
			return nil, fmt.Errorf("leer misión habilitada: %w", err)
		}
		// Misma idea que agregarVariante, un nivel más arriba: las filas llegan ordenadas
		// por misión, así que una misión nueva es la que no coincide con la última vista.
		ultima := len(misiones) - 1
		if ultima < 0 || misiones[ultima].ID != mision.ID {
			misiones = append(misiones, mision)
			ultima++
		}
		misiones[ultima].Posiciones = agregarVariante(misiones[ultima].Posiciones, posicion, variante)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("recorrer misiones habilitadas: %w", err)
	}
	return misiones, nil
}

// ErroresDelAlumno devuelve los errores probables del alumno que aún esperan refuerzo.
//
// Parámetros: ctx; estudianteID.
// Devuelve los errores con sus veces, del más repetido al menos repetido y, a igualdad, el
// más reciente primero.
// Errores: fallo de la base.
// Existe porque es ERRORES-COMETIDOS(s), VECES(s, e) y COMPETENCIA(e) del pseudocódigo.
//
// Decisión D-13: un error deja de contar cuando el alumno ya jugó una misión de refuerzo que
// el motor le recomendó por ese error; desde entonces solo cuentan las veces posteriores.
// Sin esto, VECES ≥ 2 sería cierto para siempre y el alumno quedaría atrapado en refuerzos.
func (r *MotorPG) ErroresDelAlumno(ctx context.Context, estudianteID string) ([]model.ErrorDelAlumno, error) {
	const sql = `
		WITH cometidos AS (
		    -- Cada intento incorrecto cuyo distractor tiene un error probable.
		    SELECT error.codigo AS error_codigo, error.titulo AS error_titulo, i.respondido_en,
		           COALESCE(competencia.codigo, '') AS competencia_codigo
		      FROM intento i
		      JOIN sesion s ON s.id = i.sesion_id
		      JOIN opcion o ON o.id = i.opcion_id
		      JOIN recurso error ON error.id = o.error_principal_id
		      LEFT JOIN vinculo_recurso vinculo ON vinculo.pregunta_id = i.pregunta_id AND vinculo.rol = 'Principal'
		      LEFT JOIN recurso competencia ON competencia.id = vinculo.recurso_id AND competencia.tipo = 'Competencia'
		     WHERE s.estudiante_id::text = $1
		       AND i.resultado = 'Incorrecta'
		), atendidos AS (
		    -- Para cada error, cuándo empezó el último refuerzo que el alumno sí jugó.
		    SELECT d.detalle ->> 'error_codigo' AS error_codigo, max(destino.inicio) AS desde
		      FROM decision_adaptativa d
		      JOIN sesion destino ON destino.id = d.sesion_destino_id
		     WHERE d.estudiante_id::text = $1
		       AND d.tipo = 'Misión'
		       AND d.detalle ? 'error_codigo'
		     GROUP BY 1
		)
		SELECT c.error_codigo,
		       max(c.error_titulo) AS titulo,
		       count(*) AS veces,
		       -- La competencia de la vez más reciente: array_agg ordenado y se toma el primero.
		       (array_agg(c.competencia_codigo ORDER BY c.respondido_en DESC))[1] AS competencia_codigo
		  FROM cometidos c
		  LEFT JOIN atendidos a ON a.error_codigo = c.error_codigo
		 WHERE a.desde IS NULL OR c.respondido_en > a.desde
		 GROUP BY c.error_codigo
		 ORDER BY veces DESC, max(c.respondido_en) DESC, c.error_codigo`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, estudianteID)
	if err != nil {
		return nil, fmt.Errorf("listar errores del alumno: %w", err)
	}
	defer filas.Close()

	var errores []model.ErrorDelAlumno
	for filas.Next() {
		var cometido model.ErrorDelAlumno
		if err := filas.Scan(&cometido.Codigo, &cometido.Titulo, &cometido.Veces, &cometido.CompetenciaCodigo); err != nil {
			return nil, fmt.Errorf("leer error del alumno: %w", err)
		}
		errores = append(errores, cometido)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("recorrer errores del alumno: %w", err)
	}
	return errores, nil
}

// Variante devuelve los datos de una variante que hacen falta para calificar un intento.
//
// Parámetros: ctx; varianteID; bloquear, que reserva la fila hasta el fin de la transacción.
// Devuelve d[v], n[v], k[v] y las opciones de respuesta que admite.
// Errores: model.ErrNoEncontrado si no existe; fallo de la base.
// Existe porque ACTUALIZAR lee y luego escribe d y n: el bloqueo evita que dos alumnos que
// responden a la vez la misma variante pierdan una de las dos actualizaciones.
func (r *MotorPG) Variante(ctx context.Context, varianteID string, bloquear bool) (model.VarianteDelMotor, error) {
	sql := `
		SELECT v.id, v.pregunta_id, COALESCE(v.dificultad_motor, 0), v.n_respuestas,
		       (SELECT count(*) FROM opcion o WHERE o.pregunta_id = v.pregunta_id),
		       v.pide_confianza, v.permite_no_se
		  FROM variante v
		 WHERE v.id::text = $1`
	if bloquear {
		sql += ` FOR UPDATE OF v`
	}

	var variante model.VarianteDelMotor
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, varianteID).Scan(
		&variante.ID, &variante.PreguntaID, &variante.Dificultad, &variante.Respuestas,
		&variante.Opciones, &variante.PideConfianza, &variante.PermiteNoSe)
	if err != nil {
		return model.VarianteDelMotor{}, fmt.Errorf("leer variante %s: %w", varianteID, traducirSinFilas(err))
	}
	return variante, nil
}

// GuardarCalibracion escribe los nuevos d[v] y n[v] de una variante.
//
// Parámetros: ctx; varianteID; dificultad, el nuevo d; respuestas, el nuevo n.
// Devuelve nil si se guardó.
// Errores: fallo de la base.
// Existe para persistir la mitad «variante» de ACTUALIZAR. Solo toca las dos columnas del
// motor: el contenido editorial de la variante no se modifica.
func (r *MotorPG) GuardarCalibracion(ctx context.Context, varianteID string, dificultad float64, respuestas int) error {
	const sql = `UPDATE variante SET dificultad_motor = $2, n_respuestas = $3 WHERE id::text = $1`

	if _, err := r.bd.consultor(ctx).Exec(ctx, sql, varianteID, dificultad, respuestas); err != nil {
		return fmt.Errorf("guardar calibración de la variante %s: %w", varianteID, err)
	}
	return nil
}

// CompetenciaPrincipal devuelve la competencia principal de una pregunta.
//
// Parámetros: ctx; preguntaID. Devuelve el código (COM-0003), o "" si la pregunta no tiene.
// Errores: fallo de la base.
// Existe porque es COMPETENCIA(PREGUNTA(v)) del pseudocódigo (decisión D2 del PDF: la
// competencia vive en vinculo_recurso y el motor usa la principal).
func (r *MotorPG) CompetenciaPrincipal(ctx context.Context, preguntaID string) (string, error) {
	const sql = `
		SELECT competencia.codigo
		  FROM vinculo_recurso vinculo
		  JOIN recurso competencia ON competencia.id = vinculo.recurso_id AND competencia.tipo = 'Competencia'
		 WHERE vinculo.pregunta_id::text = $1 AND vinculo.rol = 'Principal'
		 ORDER BY vinculo.clave_excel
		 LIMIT 1`

	var codigo string
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, preguntaID).Scan(&codigo)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("leer competencia principal: %w", err)
	}
	return codigo, nil
}

// OpcionEsCorrecta dice si una opción es la correcta de una pregunta.
//
// Parámetros: ctx; opcionID; preguntaID, la pregunta que el alumno vio.
// Devuelve true si es la correcta.
// Errores: model.ErrNoEncontrado si la opción no pertenece a esa pregunta; fallo de la base.
// Existe para calificar en el servidor: el navegador nunca sabe cuál es la correcta.
func (r *MotorPG) OpcionEsCorrecta(ctx context.Context, opcionID, preguntaID string) (bool, error) {
	const sql = `SELECT es_correcta FROM opcion WHERE id::text = $1 AND pregunta_id::text = $2`

	var esCorrecta bool
	if err := r.bd.consultor(ctx).QueryRow(ctx, sql, opcionID, preguntaID).Scan(&esCorrecta); err != nil {
		return false, fmt.Errorf("leer opción: %w", traducirSinFilas(err))
	}
	return esCorrecta, nil
}

// CodigoDeCatalogo busca el código de una entrada del catálogo por grupo y etiqueta.
//
// Parámetros: ctx; grupo (por ejemplo «proposito_exposicion»); etiqueta («Repetición»).
// Devuelve el código, o nil si esa entrada no existe.
// Errores: fallo de la base.
// Existe porque el código no conoce los códigos del banco (VOC-024-02): los busca por su
// nombre, así un banco con otros códigos sigue funcionando.
func (r *MotorPG) CodigoDeCatalogo(ctx context.Context, grupo, etiqueta string) (*string, error) {
	const sql = `SELECT codigo FROM catalogo WHERE grupo = $1 AND etiqueta = $2 ORDER BY codigo LIMIT 1`

	var codigo string
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, grupo, etiqueta).Scan(&codigo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("buscar en el catálogo: %w", err)
	}
	return &codigo, nil
}

// MisionesCompletadas cuenta las misiones distintas que el alumno ya terminó.
//
// Parámetros: ctx; estudianteID. Devuelve cuántos códigos de misión tienen una sesión finalizada.
// Errores: fallo de la base.
// Existe para la regla 0 (diagnóstico) y su indicador «misión 2 de 5»: cuenta misiones, no
// sesiones, así que repetir una misión no adelanta el diagnóstico.
func (r *MotorPG) MisionesCompletadas(ctx context.Context, estudianteID string) (int, error) {
	const sql = `
		SELECT count(DISTINCT jugada.codigo)
		  FROM sesion s JOIN mision jugada ON jugada.id = s.mision_id
		 WHERE s.estudiante_id::text = $1 AND s.estado = 'Finalizada'`

	var completadas int
	if err := r.bd.consultor(ctx).QueryRow(ctx, sql, estudianteID).Scan(&completadas); err != nil {
		return 0, fmt.Errorf("contar las misiones completadas: %w", err)
	}
	return completadas, nil
}

// PreguntasDeExamen devuelve preguntas tipo examen de una competencia, para el refuerzo.
//
// Parámetros: ctx; competenciaCodigo (COM-0009); estudianteID; limite.
// Devuelve hasta `limite` preguntas vigentes (última versión, no retiradas) cuya competencia
// Principal tiene ese código, ordenadas por cuántas veces las vio el alumno (las nuevas primero)
// y luego por código, para que el orden sea estable.
// Errores: fallo de la base.
// Existe para el refuerzo tipo examen (D-45): si no hay preguntas de la competencia, devuelve una
// lista vacía y el refuerzo se omite.
func (r *MotorPG) PreguntasDeExamen(ctx context.Context, competenciaCodigo, estudianteID string, limite int) ([]model.PreguntaDeExamen, error) {
	const sql = `
		SELECT p.id::text, v.id::text, p.codigo
		  FROM pregunta p
		  JOIN vinculo_recurso vinculo ON vinculo.pregunta_id = p.id AND vinculo.rol = 'Principal'
		  JOIN recurso competencia ON competencia.id = vinculo.recurso_id AND competencia.tipo = 'Competencia'
		                          AND competencia.codigo = $1
		  JOIN variante v ON v.pregunta_id = p.id AND v.estado_editorial <> 'Retirado'
		 WHERE p.formato = 'Examen' AND p.estado_editorial <> 'Retirado'
		   AND p.version = (SELECT max(otra.version) FROM pregunta otra WHERE otra.codigo = p.codigo)
		 ORDER BY (SELECT count(*) FROM intento i
		             JOIN sesion s ON s.id = i.sesion_id
		             JOIN pregunta vista ON vista.id = i.pregunta_id
		            WHERE s.estudiante_id::text = $2 AND vista.codigo = p.codigo),
		          p.codigo, v.version DESC
		 LIMIT $3`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, competenciaCodigo, estudianteID, limite)
	if err != nil {
		return nil, fmt.Errorf("listar preguntas de examen de %s: %w", competenciaCodigo, err)
	}
	defer filas.Close()

	var preguntas []model.PreguntaDeExamen
	for filas.Next() {
		var pregunta model.PreguntaDeExamen
		if err := filas.Scan(&pregunta.PreguntaID, &pregunta.VarianteID, &pregunta.Codigo); err != nil {
			return nil, fmt.Errorf("leer pregunta de examen: %w", err)
		}
		preguntas = append(preguntas, pregunta)
	}
	return preguntas, filas.Err()
}
