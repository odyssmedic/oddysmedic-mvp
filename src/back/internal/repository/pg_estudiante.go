// Paquete repository · estudiantes y niveles de competencia en PostgreSQL.
//
// Capa: repositorio.
// Responsabilidad: el SQL de las tablas estudiante y estado_competencia.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"oddysmedic/internal/model"
	"oddysmedic/internal/motor"
)

// traducirSinFilas convierte el «no hay filas» de pgx en el error del dominio.
//
// Parámetro: err, el error devuelto por una consulta de una sola fila.
// Devuelve model.ErrNoEncontrado si no había filas; si no, el mismo error.
// Existe para que los servicios no dependan de pgx: solo conocen los errores de model.
func traducirSinFilas(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrNoEncontrado
	}
	return err
}

// EstudiantePG implementa EstudianteRepository sobre PostgreSQL.
type EstudiantePG struct {
	bd *BaseDeDatos
}

// NuevoEstudiantePG construye el repositorio de estudiantes.
//
// Parámetro: bd, la conexión. Devuelve el repositorio listo.
// Existe porque las dependencias se entregan por constructor (≈ inyección por constructor
// de Spring), nunca por variables globales.
func NuevoEstudiantePG(bd *BaseDeDatos) *EstudiantePG {
	return &EstudiantePG{bd: bd}
}

// Crear inserta un estudiante anónimo.
//
// Parámetro: ctx. Devuelve el estudiante con el id y la fecha que generó la base.
// Errores: fallo de la base.
// Existe porque, sin autenticación todavía, cada navegador crea su propio estudiante.
func (r *EstudiantePG) Crear(ctx context.Context) (model.Estudiante, error) {
	const sql = `INSERT INTO estudiante DEFAULT VALUES RETURNING id, creado_en`

	var estudiante model.Estudiante
	// QueryRow ejecuta y Scan copia las columnas devueltas en las variables (por eso van con &).
	if err := r.bd.consultor(ctx).QueryRow(ctx, sql).Scan(&estudiante.ID, &estudiante.CreadoEn); err != nil {
		return model.Estudiante{}, fmt.Errorf("crear estudiante: %w", err)
	}
	return estudiante, nil
}

// Existe dice si hay un estudiante con ese id.
//
// Parámetros: ctx; id del estudiante. Devuelve true si existe.
// Errores: fallo de la base (un id con formato inválido cuenta como «no existe»).
// Existe para validar la cabecera X-Estudiante-Id antes de atender una petición.
func (r *EstudiantePG) Existe(ctx context.Context, id string) (bool, error) {
	// El id se compara como texto: así un valor que no es un uuid da «false» y no un error.
	const sql = `SELECT EXISTS (SELECT 1 FROM estudiante WHERE id::text = $1)`

	var existe bool
	if err := r.bd.consultor(ctx).QueryRow(ctx, sql, id).Scan(&existe); err != nil {
		return false, fmt.Errorf("comprobar estudiante: %w", err)
	}
	return existe, nil
}

// CompetenciaPG implementa CompetenciaRepository sobre PostgreSQL.
type CompetenciaPG struct {
	bd *BaseDeDatos
}

// NuevoCompetenciaPG construye el repositorio de niveles de competencia.
//
// Parámetro: bd, la conexión. Devuelve el repositorio listo.
func NuevoCompetenciaPG(bd *BaseDeDatos) *CompetenciaPG {
	return &CompetenciaPG{bd: bd}
}

// Nivel devuelve θ[s, c], n[s, c] y el estado de un alumno en una competencia.
//
// Parámetros: ctx; estudianteID; competenciaCodigo (COM-0003); bloquear, que reserva la fila.
// Devuelve el nivel guardado, o los valores iniciales si el alumno aún no tiene registro.
// Errores: fallo de la base.
// Existe porque el motor lee el nivel antes de cada decisión y antes de cada actualización.
func (r *CompetenciaPG) Nivel(ctx context.Context, estudianteID, competenciaCodigo string, bloquear bool) (model.EstadoCompetencia, error) {
	inicial := model.EstadoCompetencia{
		EstudianteID:      estudianteID,
		CompetenciaCodigo: competenciaCodigo,
		Theta:             motor.ThetaInicial,
		Estado:            motor.EstadoSinEvidencia,
	}

	sql := `SELECT theta, n, estado FROM estado_competencia WHERE estudiante_id = $1 AND competencia_codigo = $2`
	if bloquear {
		// FOR UPDATE solo puede bloquear una fila que existe. Por eso primero se asegura de
		// que exista (si ya estaba, ON CONFLICT no hace nada) y después se bloquea.
		const asegurar = `
			INSERT INTO estado_competencia (estudiante_id, competencia_codigo, theta, n, estado)
			VALUES ($1, $2, $3, 0, $4)
			ON CONFLICT (estudiante_id, competencia_codigo) DO NOTHING`
		if _, err := r.bd.consultor(ctx).Exec(ctx, asegurar, estudianteID, competenciaCodigo, inicial.Theta, inicial.Estado); err != nil {
			return model.EstadoCompetencia{}, fmt.Errorf("preparar nivel de %s: %w", competenciaCodigo, err)
		}
		sql += ` FOR UPDATE`
	}

	nivel := inicial
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, estudianteID, competenciaCodigo).Scan(&nivel.Theta, &nivel.N, &nivel.Estado)
	if errors.Is(err, pgx.ErrNoRows) {
		return inicial, nil // sin registro: valores iniciales del pseudocódigo
	}
	if err != nil {
		return model.EstadoCompetencia{}, fmt.Errorf("leer nivel de %s: %w", competenciaCodigo, err)
	}
	return nivel, nil
}

// Guardar escribe el nivel de un alumno en una competencia.
//
// Parámetros: ctx; estado, con θ, n y la etiqueta ya calculados por el servicio.
// Devuelve nil si se guardó.
// Errores: fallo de la base o un estado que no está en la lista permitida (CHECK).
// Existe para persistir el resultado de ACTUALIZAR.
func (r *CompetenciaPG) Guardar(ctx context.Context, estado model.EstadoCompetencia) error {
	// «Upsert»: inserta, y si la clave primaria ya existe, actualiza. EXCLUDED es la fila que
	// se intentó insertar.
	const sql = `
		INSERT INTO estado_competencia (estudiante_id, competencia_codigo, theta, n, estado, actualizado_en)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6, now()))
		ON CONFLICT (estudiante_id, competencia_codigo) DO UPDATE
		   SET theta = EXCLUDED.theta, n = EXCLUDED.n, estado = EXCLUDED.estado, actualizado_en = EXCLUDED.actualizado_en`

	_, err := r.bd.consultor(ctx).Exec(ctx, sql,
		estado.EstudianteID, estado.CompetenciaCodigo, estado.Theta, estado.N, estado.Estado, horaOpcional(estado.ActualizadoEn))
	if err != nil {
		return fmt.Errorf("guardar nivel de %s: %w", estado.CompetenciaCodigo, err)
	}
	return nil
}

// ListarDeEstudiante devuelve todos los niveles registrados de un alumno.
//
// Parámetros: ctx; estudianteID. Devuelve los niveles ordenados por código de competencia
// (lista vacía si el alumno aún no respondió nada).
// Errores: fallo de la base.
// Existe para armar el mapa θ[s, c] que usa RECOMENDAR-MISIÓN y para la pantalla de progreso.
func (r *CompetenciaPG) ListarDeEstudiante(ctx context.Context, estudianteID string) ([]model.EstadoCompetencia, error) {
	const sql = `
		SELECT estudiante_id, competencia_codigo, theta, n, estado
		  FROM estado_competencia
		 WHERE estudiante_id = $1
		 ORDER BY competencia_codigo`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, estudianteID)
	if err != nil {
		return nil, fmt.Errorf("listar niveles: %w", err)
	}
	// defer filas.Close() devuelve la conexión al pool aunque el bucle termine con error.
	defer filas.Close()

	var niveles []model.EstadoCompetencia
	for filas.Next() {
		var nivel model.EstadoCompetencia
		if err := filas.Scan(&nivel.EstudianteID, &nivel.CompetenciaCodigo, &nivel.Theta, &nivel.N, &nivel.Estado); err != nil {
			return nil, fmt.Errorf("leer nivel: %w", err)
		}
		niveles = append(niveles, nivel)
	}
	// filas.Err() informa de un error ocurrido a mitad del recorrido.
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("recorrer niveles: %w", err)
	}
	return niveles, nil
}

// columnasDeEstudiante son las columnas que lee leerEstudiante, en ese orden.
const columnasDeEstudiante = `id, nombre, correo, tutorial_completado, bienvenida_vista, refuerzo_explicado, creado_en`

// leerEstudiante copia una fila de estudiante en la estructura del dominio.
func leerEstudiante(f fila) (model.Estudiante, error) {
	var estudiante model.Estudiante
	err := f.Scan(&estudiante.ID, &estudiante.Nombre, &estudiante.Correo, &estudiante.TutorialCompletado,
		&estudiante.BienvenidaVista, &estudiante.RefuerzoExplicado, &estudiante.CreadoEn)
	return estudiante, err
}

// CrearConPerfil inserta un estudiante con nombre y correo.
//
// Parámetros: ctx; nombre; correo; creadoEn, la fecha de alta (vacía = la hora actual de la base).
// Devuelve el estudiante creado.
// Errores: el correo ya existe (índice único) o fallo de la base.
// Existe para los perfiles de la demo, que se identifican por su correo. La Tarea 4 lo usará
// para los alumnos reales.
func (r *EstudiantePG) CrearConPerfil(ctx context.Context, nombre, correo string, creadoEn time.Time) (model.Estudiante, error) {
	sql := `INSERT INTO estudiante (nombre, correo, creado_en) VALUES ($1, $2, COALESCE($3, now())) RETURNING ` + columnasDeEstudiante

	estudiante, err := leerEstudiante(r.bd.consultor(ctx).QueryRow(ctx, sql, nombre, correo, horaOpcional(creadoEn)))
	if err != nil {
		return model.Estudiante{}, fmt.Errorf("crear el estudiante %s: %w", correo, err)
	}
	return estudiante, nil
}

// BuscarPorCorreo devuelve el estudiante con ese correo.
//
// Parámetros: ctx; correo (se compara sin distinguir mayúsculas). Devuelve el estudiante.
// Errores: model.ErrNoEncontrado si no hay ninguno; fallo de la base.
func (r *EstudiantePG) BuscarPorCorreo(ctx context.Context, correo string) (model.Estudiante, error) {
	sql := `SELECT ` + columnasDeEstudiante + ` FROM estudiante WHERE lower(correo) = lower($1)`

	estudiante, err := leerEstudiante(r.bd.consultor(ctx).QueryRow(ctx, sql, correo))
	if err != nil {
		return model.Estudiante{}, fmt.Errorf("buscar al estudiante %s: %w", correo, traducirSinFilas(err))
	}
	return estudiante, nil
}

// Obtener devuelve un estudiante por su id.
//
// Parámetros: ctx; id. Devuelve el estudiante.
// Errores: model.ErrNoEncontrado si no existe (un id mal formado también cuenta como «no existe»).
func (r *EstudiantePG) Obtener(ctx context.Context, id string) (model.Estudiante, error) {
	sql := `SELECT ` + columnasDeEstudiante + ` FROM estudiante WHERE id::text = $1`

	estudiante, err := leerEstudiante(r.bd.consultor(ctx).QueryRow(ctx, sql, id))
	if err != nil {
		return model.Estudiante{}, fmt.Errorf("obtener al estudiante %s: %w", id, traducirSinFilas(err))
	}
	return estudiante, nil
}

// MarcarTutorial guarda si el alumno ya vio u omitió el tutorial de la primera misión.
//
// Parámetros: ctx; id; completado. Errores: model.ErrNoEncontrado si el estudiante no existe.
func (r *EstudiantePG) MarcarTutorial(ctx context.Context, id string, completado bool) error {
	return r.marcar(ctx, id, "tutorial_completado", completado)
}

// MarcarBienvenida guarda si el alumno ya vio u omitió las pantallas de bienvenida (D-48).
//
// Parámetros: ctx; id; vista. Errores: model.ErrNoEncontrado si el estudiante no existe.
func (r *EstudiantePG) MarcarBienvenida(ctx context.Context, id string, vista bool) error {
	return r.marcar(ctx, id, "bienvenida_vista", vista)
}

// MarcarRefuerzoExplicado guarda si ya se le explicó al alumno qué es una parada de refuerzo (D-50).
//
// Parámetros: ctx; id; explicado. Errores: model.ErrNoEncontrado si el estudiante no existe.
func (r *EstudiantePG) MarcarRefuerzoExplicado(ctx context.Context, id string, explicado bool) error {
	return r.marcar(ctx, id, "refuerzo_explicado", explicado)
}

// marcar cambia una de las marcas «ya lo vio» del estudiante.
//
// Parámetros: ctx; id; columna, una de las tres marcas (siempre una constante de este archivo, nunca
// texto del usuario: se pega en el SQL); valor.
// Errores: model.ErrNoEncontrado si el estudiante no existe; fallo de la base.
func (r *EstudiantePG) marcar(ctx context.Context, id, columna string, valor bool) error {
	sql := `UPDATE estudiante SET ` + columna + ` = $2 WHERE id::text = $1`

	etiqueta, err := r.bd.consultor(ctx).Exec(ctx, sql, id, valor)
	if err != nil {
		return fmt.Errorf("guardar %s del estudiante %s: %w", columna, id, err)
	}
	if etiqueta.RowsAffected() == 0 {
		return fmt.Errorf("estudiante %s: %w", id, model.ErrNoEncontrado)
	}
	return nil
}
