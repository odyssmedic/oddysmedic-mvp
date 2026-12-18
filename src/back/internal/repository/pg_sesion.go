// Paquete repository · sesiones, intentos y feedback en PostgreSQL.
//
// Capa: repositorio.
// Responsabilidad: el SQL de las tablas sesion, intento y feedback_sesion.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"oddysmedic/internal/model"
)

// SesionPG implementa SesionRepository sobre PostgreSQL.
type SesionPG struct {
	bd *BaseDeDatos
}

// NuevoSesionPG construye el repositorio de sesiones.
//
// Parámetro: bd, la conexión. Devuelve el repositorio listo.
func NuevoSesionPG(bd *BaseDeDatos) *SesionPG {
	return &SesionPG{bd: bd}
}

const columnasDeSesion = `
	id, estudiante_id, mision_id, inicio, fin, estado, modo, proposito_exposicion, no_se_habilitado, es_demo`

const columnasDeIntento = `
	i.id, i.sesion_id, COALESCE(i.posicion_id::text, ''), i.variante_id, i.pregunta_id, i.opcion_id, i.tipo_respuesta,
	i.tipo_parada, COALESCE(i.orden_refuerzo, 0), i.resultado, i.mostrado_en, i.respondido_en, i.tiempo_inactivo_s, i.confianza, i.cambio_respuesta,
	i.ayuda_recibida, i.n_intento, i.probabilidad_estimada, i.theta_antes, i.theta_despues`

// leerSesion copia una fila de sesion en la estructura del dominio.
//
// Parámetro: f, la fila posicionada. Devuelve la sesión. Errores: los de Scan.
func leerSesion(f fila) (model.Sesion, error) {
	var sesion model.Sesion
	err := f.Scan(&sesion.ID, &sesion.EstudianteID, &sesion.MisionID, &sesion.Inicio, &sesion.Fin,
		&sesion.Estado, &sesion.Modo, &sesion.PropositoExposicion, &sesion.NoSeHabilitado, &sesion.EsDemo)
	return sesion, err
}

// leerIntento copia una fila de intento en la estructura del dominio.
//
// Parámetro: f, la fila posicionada. Devuelve el intento. Errores: los de Scan.
func leerIntento(f fila) (model.Intento, error) {
	var intento model.Intento
	err := f.Scan(&intento.ID, &intento.SesionID, &intento.PosicionID, &intento.VarianteID,
		&intento.PreguntaID, &intento.OpcionID, &intento.TipoRespuesta, &intento.TipoParada, &intento.OrdenRefuerzo,
		&intento.Resultado,
		&intento.MostradoEn, &intento.RespondidoEn, &intento.TiempoInactivoS, &intento.Confianza,
		&intento.CambioRespuesta, &intento.AyudaRecibida, &intento.NIntento,
		&intento.ProbabilidadEstimada, &intento.ThetaAntes, &intento.ThetaDespues)
	return intento, err
}

// Crear inserta una sesión «En curso».
//
// Parámetros: ctx; sesion, con estudiante, misión, modo y propósito.
// Devuelve la sesión con su id, su hora de inicio y su estado.
// Errores: el estudiante o la misión no existen (FK); fallo de la base.
// Existe porque es CREAR-SESIÓN(s, m) del pseudocódigo.
func (r *SesionPG) Crear(ctx context.Context, sesion model.Sesion) (model.Sesion, error) {
	sql := `
		INSERT INTO sesion (estudiante_id, mision_id, modo, proposito_exposicion, no_se_habilitado, es_demo, inicio)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING ` + columnasDeSesion

	// La hora de inicio la pone el servicio, igual que la de fin y las de los intentos: todas
	// las marcas de tiempo de una sesión salen de un mismo reloj y no pueden quedar desordenadas.
	creada, err := leerSesion(r.bd.consultor(ctx).QueryRow(ctx, sql,
		sesion.EstudianteID, sesion.MisionID, sesion.Modo, sesion.PropositoExposicion,
		sesion.NoSeHabilitado, sesion.EsDemo, sesion.Inicio))
	if err != nil {
		return model.Sesion{}, fmt.Errorf("crear sesión: %w", err)
	}
	return creada, nil
}

// Obtener devuelve una sesión por su id.
//
// Parámetros: ctx; id. Devuelve la sesión.
// Errores: model.ErrNoEncontrado si no existe; fallo de la base.
// Existe porque casi todas las operaciones del alumno empiezan por «¿de quién es esta sesión
// y en qué estado está?».
func (r *SesionPG) Obtener(ctx context.Context, id string) (model.Sesion, error) {
	sql := `SELECT ` + columnasDeSesion + ` FROM sesion WHERE id::text = $1`

	sesion, err := leerSesion(r.bd.consultor(ctx).QueryRow(ctx, sql, id))
	if err != nil {
		return model.Sesion{}, fmt.Errorf("leer sesión %s: %w", id, traducirSinFilas(err))
	}
	return sesion, nil
}

// Finalizar marca una sesión como terminada.
//
// Parámetros: ctx; id; fin, la hora de cierre.
// Devuelve nil si se cerró (o si ya estaba cerrada: no la vuelve a tocar).
// Errores: fallo de la base.
// Existe porque es CERRAR-SESIÓN(s, m) del pseudocódigo.
func (r *SesionPG) Finalizar(ctx context.Context, id string, fin time.Time) error {
	const sql = `UPDATE sesion SET estado = 'Finalizada', fin = $2 WHERE id::text = $1 AND estado = 'En curso'`

	if _, err := r.bd.consultor(ctx).Exec(ctx, sql, id, fin); err != nil {
		return fmt.Errorf("finalizar sesión %s: %w", id, err)
	}
	return nil
}

// UltimaFinalizada devuelve la sesión terminada más reciente de un alumno.
//
// Parámetros: ctx; estudianteID. Devuelve la sesión, o nil si aún no terminó ninguna.
// Errores: fallo de la base.
// Existe para saber qué sesión dio la evidencia de una recomendación (sesion_origen).
func (r *SesionPG) UltimaFinalizada(ctx context.Context, estudianteID string) (*model.Sesion, error) {
	sql := `
		SELECT ` + columnasDeSesion + `
		  FROM sesion
		 WHERE estudiante_id::text = $1 AND estado = 'Finalizada'
		 ORDER BY fin DESC
		 LIMIT 1`

	sesion, err := leerSesion(r.bd.consultor(ctx).QueryRow(ctx, sql, estudianteID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("leer la última sesión finalizada: %w", err)
	}
	return &sesion, nil
}

// SesionesPreviasDelCaso cuenta las sesiones anteriores del alumno sobre un mismo caso.
//
// Parámetros: ctx; estudianteID; casoCodigo y misionCodigo, los códigos lógicos.
// Devuelve cuántas sesiones tuvo sobre ese caso y cuántas de ellas con esa misma misión.
// Errores: fallo de la base.
// Existe para clasificar la nueva sesión: primera exposición, repetición (misma misión) o
// reutilización (mismo paciente, otra misión). Se cuenta por código lógico, así una nueva
// versión del caso sigue contando como el mismo paciente.
func (r *SesionPG) SesionesPreviasDelCaso(ctx context.Context, estudianteID, casoCodigo, misionCodigo string) (delCaso, deLaMision int, err error) {
	const sql = `
		SELECT count(*), count(*) FILTER (WHERE m.codigo = $3)
		  FROM sesion s
		  JOIN mision m ON m.id = s.mision_id
		  JOIN caso c ON c.id = m.caso_id
		 WHERE s.estudiante_id::text = $1 AND c.codigo = $2`

	if err := r.bd.consultor(ctx).QueryRow(ctx, sql, estudianteID, casoCodigo, misionCodigo).Scan(&delCaso, &deLaMision); err != nil {
		return 0, 0, fmt.Errorf("contar sesiones previas del caso: %w", err)
	}
	return delCaso, deLaMision, nil
}

// MostrarIntento registra que una posición se le mostró al alumno.
//
// Parámetros: ctx; intento, con sesión, posición, variante, pregunta y número de intento.
// Devuelve el intento de esa posición: el recién creado, o el que ya existía.
// Errores: la variante no está autorizada en esa posición (FK); fallo de la base.
// Existe porque es la primera mitad de MOSTRAR-Y-ESPERAR: deja constancia de CUÁNDO se
// mostró. Es idempotente: recargar la página no crea un segundo intento ni mueve la hora.
func (r *SesionPG) MostrarIntento(ctx context.Context, intento model.Intento) (model.Intento, error) {
	if intento.TipoParada == model.ParadaRefuerzo {
		return r.mostrarRefuerzo(ctx, intento)
	}
	// ON CONFLICT DO NOTHING: si ya hay un intento para (sesión, posición), no se inserta nada.
	const insertar = `
		INSERT INTO intento (sesion_id, posicion_id, variante_id, pregunta_id, n_intento, mostrado_en)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (sesion_id, posicion_id) DO NOTHING`

	// La hora de «mostrado» la pone el servicio (no el now() de la base) para que salga del
	// mismo reloj que la de «respondido»: así la segunda nunca queda antes que la primera.
	if _, err := r.bd.consultor(ctx).Exec(ctx, insertar,
		intento.SesionID, intento.PosicionID, intento.VarianteID, intento.PreguntaID, intento.NIntento,
		intento.MostradoEn); err != nil {
		return model.Intento{}, fmt.Errorf("registrar posición mostrada: %w", err)
	}
	return r.IntentoDePosicion(ctx, intento.SesionID, intento.PosicionID, false)
}

// IntentoDePosicion devuelve el intento de una posición dentro de una sesión.
//
// Parámetros: ctx; sesionID; posicionID; bloquear, que reserva la fila.
// Devuelve el intento.
// Errores: model.ErrNoEncontrado si esa posición aún no se mostró; fallo de la base.
// Existe para leer el intento antes de completarlo. El bloqueo evita que un doble clic
// registre dos respuestas para la misma parada.
func (r *SesionPG) IntentoDePosicion(ctx context.Context, sesionID, posicionID string, bloquear bool) (model.Intento, error) {
	sql := `SELECT ` + columnasDeIntento + ` FROM intento i WHERE i.sesion_id::text = $1 AND i.posicion_id::text = $2`
	if bloquear {
		sql += ` FOR UPDATE`
	}

	intento, err := leerIntento(r.bd.consultor(ctx).QueryRow(ctx, sql, sesionID, posicionID))
	if err != nil {
		return model.Intento{}, fmt.Errorf("leer intento de la posición: %w", traducirSinFilas(err))
	}
	return intento, nil
}

// CompletarIntento escribe la respuesta definitiva de un intento.
//
// Parámetros: ctx; intento, con la respuesta, el resultado y las fotos del motor.
// Devuelve nil si se guardó.
// Errores: model.ErrConflicto si el intento ya estaba respondido; fallo de una restricción
// (por ejemplo, una opción de otra pregunta).
// Existe porque es GUARDAR-INTENTO del pseudocódigo. La condición `tipo_respuesta =
// 'Pendiente'` del WHERE es la que garantiza que una respuesta registrada nunca se reescribe.
func (r *SesionPG) CompletarIntento(ctx context.Context, intento model.Intento) error {
	const sql = `
		UPDATE intento
		   SET opcion_id = $2, tipo_respuesta = $3, resultado = $4, respondido_en = $5,
		       tiempo_inactivo_s = $6, confianza = $7, cambio_respuesta = $8, ayuda_recibida = $9,
		       probabilidad_estimada = $10, theta_antes = $11, theta_despues = $12
		 WHERE id = $1 AND tipo_respuesta = 'Pendiente'`

	etiqueta, err := r.bd.consultor(ctx).Exec(ctx, sql,
		intento.ID, intento.OpcionID, intento.TipoRespuesta, intento.Resultado, intento.RespondidoEn,
		intento.TiempoInactivoS, intento.Confianza, intento.CambioRespuesta, intento.AyudaRecibida,
		intento.ProbabilidadEstimada, intento.ThetaAntes, intento.ThetaDespues)
	if err != nil {
		return fmt.Errorf("guardar la respuesta del intento: %w", err)
	}
	// RowsAffected dice cuántas filas cambió el UPDATE. Cero significa que el WHERE no
	// encontró un intento pendiente: ya estaba respondido.
	if etiqueta.RowsAffected() == 0 {
		return model.Conflicto("esta parada ya tiene una respuesta registrada")
	}
	return nil
}

// IntentosDeSesion devuelve los intentos de una sesión en el orden de sus posiciones.
//
// Parámetros: ctx; sesionID. Devuelve los intentos (vacío si aún no se mostró nada).
// Errores: fallo de la base.
// Existe para saber por dónde va el alumno y para armar el resultado del caso.
func (r *SesionPG) IntentosDeSesion(ctx context.Context, sesionID string) ([]model.Intento, error) {
	sql := `
		SELECT ` + columnasDeIntento + `
		  FROM intento i
		  LEFT JOIN posicion p ON p.id = i.posicion_id
		 WHERE i.sesion_id::text = $1
		 ORDER BY (i.tipo_parada = 'Refuerzo'), p.orden, i.orden_refuerzo`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, sesionID)
	if err != nil {
		return nil, fmt.Errorf("listar intentos de la sesión: %w", err)
	}
	defer filas.Close()

	var intentos []model.Intento
	for filas.Next() {
		intento, err := leerIntento(filas)
		if err != nil {
			return nil, fmt.Errorf("leer intento: %w", err)
		}
		intentos = append(intentos, intento)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("recorrer intentos: %w", err)
	}
	return intentos, nil
}

// ExposicionesPrevias cuenta cuántas veces se le mostró antes al alumno una pregunta.
//
// Parámetros: ctx; estudianteID; preguntaID, la revisión que se va a mostrar ahora.
// Devuelve el número de exposiciones anteriores a esa pregunta lógica (cualquier versión).
// Errores: fallo de la base.
// Existe para calcular intento.n_intento (regla K21: la exposición se cuenta por «mostrado»).
func (r *SesionPG) ExposicionesPrevias(ctx context.Context, estudianteID, preguntaID string) (int, error) {
	const sql = `
		SELECT count(*)
		  FROM intento i
		  JOIN sesion s ON s.id = i.sesion_id
		  JOIN pregunta vista ON vista.id = i.pregunta_id
		 WHERE s.estudiante_id::text = $1
		   AND vista.codigo = (SELECT codigo FROM pregunta WHERE id::text = $2)`

	var previas int
	if err := r.bd.consultor(ctx).QueryRow(ctx, sql, estudianteID, preguntaID).Scan(&previas); err != nil {
		return 0, fmt.Errorf("contar exposiciones previas: %w", err)
	}
	return previas, nil
}

// GuardarFeedback escribe la opinión del alumno sobre una sesión.
//
// Parámetros: ctx; feedback, con la calificación (1 a 5) y un comentario opcional.
// Devuelve el feedback guardado con su fecha.
// Errores: calificación fuera de rango (CHECK); la sesión no existe (FK); fallo de la base.
// Existe para la calificación al cerrar el caso. Si el alumno la envía otra vez, se
// reemplaza la anterior: hay un solo feedback por sesión.
func (r *SesionPG) GuardarFeedback(ctx context.Context, feedback model.FeedbackSesion) (model.FeedbackSesion, error) {
	const sql = `
		INSERT INTO feedback_sesion (sesion_id, calificacion, comentario, creado_en)
		VALUES ($1, $2, $3, COALESCE($4, now()))
		ON CONFLICT (sesion_id) DO UPDATE
		   SET calificacion = EXCLUDED.calificacion, comentario = EXCLUDED.comentario, creado_en = EXCLUDED.creado_en
		RETURNING sesion_id, calificacion, comentario, creado_en`

	var guardado model.FeedbackSesion
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, feedback.SesionID, feedback.Calificacion, feedback.Comentario, horaOpcional(feedback.CreadoEn)).
		Scan(&guardado.SesionID, &guardado.Calificacion, &guardado.Comentario, &guardado.CreadoEn)
	if err != nil {
		return model.FeedbackSesion{}, fmt.Errorf("guardar feedback de la sesión: %w", err)
	}
	return guardado, nil
}

// Feedback devuelve la opinión guardada de una sesión.
//
// Parámetros: ctx; sesionID. Devuelve el feedback, o nil si el alumno no opinó.
// Errores: fallo de la base.
// Existe para mostrar en el resultado la calificación que el alumno ya dio.
func (r *SesionPG) Feedback(ctx context.Context, sesionID string) (*model.FeedbackSesion, error) {
	const sql = `SELECT sesion_id, calificacion, comentario, creado_en FROM feedback_sesion WHERE sesion_id::text = $1`

	var feedback model.FeedbackSesion
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, sesionID).
		Scan(&feedback.SesionID, &feedback.Calificacion, &feedback.Comentario, &feedback.CreadoEn)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("leer feedback de la sesión: %w", err)
	}
	return &feedback, nil
}

// horaOpcional convierte una hora en el valor que espera un parámetro SQL «opcional»: nil si
// la hora está vacía (y entonces la consulta usa COALESCE($n, now()), la hora de la base) o la
// hora tal cual. Existe para que un servicio con reloj inyectable pueda fijar las fechas
// (decisiones, niveles, calificaciones) sin que el resto del código tenga que hacerlo.
func horaOpcional(hora time.Time) *time.Time {
	if hora.IsZero() {
		return nil
	}
	return &hora
}

// EsLaPrimeraSesion dice si ninguna otra sesión del alumno empezó antes que la dada.
//
// Parámetros: ctx; estudianteID; sesionID. Devuelve true si es la primera.
// Errores: fallo de la base.
// Existe para el tutorial: solo se muestra en la primera misión del alumno (D-46). Ante un empate
// de hora, se desempata por id para que solo una sesión sea «la primera».
func (r *SesionPG) EsLaPrimeraSesion(ctx context.Context, estudianteID, sesionID string) (bool, error) {
	const sql = `
		SELECT NOT EXISTS (
		    SELECT 1 FROM sesion otra, sesion esta
		     WHERE esta.id::text = $2 AND otra.estudiante_id::text = $1 AND otra.id <> esta.id
		       AND (otra.inicio < esta.inicio OR (otra.inicio = esta.inicio AND otra.id < esta.id)))`

	var primera bool
	if err := r.bd.consultor(ctx).QueryRow(ctx, sql, estudianteID, sesionID).Scan(&primera); err != nil {
		return false, fmt.Errorf("comprobar si es la primera sesión: %w", err)
	}
	return primera, nil
}

// mostrarRefuerzo registra que una parada de REFUERZO se le mostró al alumno (D-45).
//
// Parámetros: ctx; intento, con sesión, orden de refuerzo, variante, pregunta y número de intento.
// Devuelve el intento de esa parada: el recién creado, o el que ya existía.
// Es la versión de MostrarIntento para preguntas tipo examen: no hay posición, la parada se
// identifica por (sesión, orden de refuerzo). También es idempotente: recargar no mueve la hora.
func (r *SesionPG) mostrarRefuerzo(ctx context.Context, intento model.Intento) (model.Intento, error) {
	const insertar = `
		INSERT INTO intento (sesion_id, tipo_parada, orden_refuerzo, variante_id, pregunta_id, n_intento, mostrado_en)
		VALUES ($1, 'Refuerzo', $2, $3, $4, $5, $6)
		ON CONFLICT (sesion_id, orden_refuerzo) WHERE tipo_parada = 'Refuerzo' DO NOTHING`

	if _, err := r.bd.consultor(ctx).Exec(ctx, insertar,
		intento.SesionID, intento.OrdenRefuerzo, intento.VarianteID, intento.PreguntaID, intento.NIntento,
		intento.MostradoEn); err != nil {
		return model.Intento{}, fmt.Errorf("registrar parada de refuerzo mostrada: %w", err)
	}
	return r.IntentoDeRefuerzo(ctx, intento.SesionID, intento.OrdenRefuerzo, false)
}

// IntentoDeRefuerzo devuelve el intento de una parada de refuerzo de una sesión.
//
// Parámetros: ctx; sesionID; orden (1, 2…); bloquear, que reserva la fila.
// Errores: model.ErrNoEncontrado si esa parada aún no se mostró; fallo de la base.
func (r *SesionPG) IntentoDeRefuerzo(ctx context.Context, sesionID string, orden int, bloquear bool) (model.Intento, error) {
	sql := `SELECT ` + columnasDeIntento + ` FROM intento i
		 WHERE i.sesion_id::text = $1 AND i.tipo_parada = 'Refuerzo' AND i.orden_refuerzo = $2`
	if bloquear {
		sql += ` FOR UPDATE`
	}

	intento, err := leerIntento(r.bd.consultor(ctx).QueryRow(ctx, sql, sesionID, orden))
	if err != nil {
		return model.Intento{}, fmt.Errorf("leer intento de refuerzo: %w", traducirSinFilas(err))
	}
	return intento, nil
}
