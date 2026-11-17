// Paquete repository · historial de importaciones y estado de las versiones.
//
// Capa: repositorio.
// Responsabilidad: el SQL de la tabla importacion (una fila por cada vez que se validó o
// cargó un banco) y la consulta que dice qué revisiones existen ya y cuáles están protegidas
// (regla K15).
package repository

import (
	"context"
	"fmt"

	"oddysmedic/internal/model"
)

// ImportacionRepository guarda el historial de importaciones y consulta las versiones.
type ImportacionRepository interface {
	// Registrar inserta una ejecución del importador y la devuelve con su id y su fecha.
	Registrar(ctx context.Context, importacion model.Importacion) (model.Importacion, error)
	// Listar devuelve las últimas ejecuciones, de la más reciente a la más antigua.
	Listar(ctx context.Context, limite int) ([]model.Importacion, error)
	// VersionesExistentes devuelve, por tabla versionada, las revisiones que ya están en la
	// base con su huella y si están protegidas.
	VersionesExistentes(ctx context.Context) (map[string]map[string]model.VersionExistente, error)
}

// ImportacionPG implementa ImportacionRepository sobre PostgreSQL.
type ImportacionPG struct {
	bd *BaseDeDatos
}

// NuevoImportacionPG construye el repositorio de importaciones.
//
// Parámetro: bd, la conexión. Devuelve el repositorio listo.
func NuevoImportacionPG(bd *BaseDeDatos) *ImportacionPG {
	return &ImportacionPG{bd: bd}
}

// Registrar inserta una ejecución del importador.
//
// Parámetros: ctx; importacion, con archivo, entorno, estado y resumen.
// Devuelve la importación con el id y la fecha que generó la base.
// Errores: entorno o estado fuera de la lista (CHECK); fallo de la base.
// Existe porque cada ejecución, también un «validar» que no escribe contenido, debe quedar
// registrada. El resumen se guarda como JSON: pgx convierte la estructura sola.
func (r *ImportacionPG) Registrar(ctx context.Context, importacion model.Importacion) (model.Importacion, error) {
	const sql = `
		INSERT INTO importacion (archivo, entorno, estado, resumen)
		VALUES ($1, $2, $3, $4)
		RETURNING id, creado_en`

	err := r.bd.consultor(ctx).QueryRow(ctx, sql,
		importacion.Archivo, importacion.Entorno, importacion.Estado, importacion.Resumen,
	).Scan(&importacion.ID, &importacion.CreadoEn)
	if err != nil {
		return model.Importacion{}, fmt.Errorf("registrar la importación: %w", err)
	}
	return importacion, nil
}

// Listar devuelve las últimas ejecuciones del importador.
//
// Parámetros: ctx; limite, cuántas como máximo.
// Devuelve las importaciones de la más reciente a la más antigua.
// Errores: fallo de la base.
// Existe para el historial de cargas de la pantalla de administración.
func (r *ImportacionPG) Listar(ctx context.Context, limite int) ([]model.Importacion, error) {
	const sql = `
		SELECT id, archivo, entorno, estado, resumen, creado_en
		  FROM importacion
		 ORDER BY creado_en DESC
		 LIMIT $1`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, limite)
	if err != nil {
		return nil, fmt.Errorf("listar importaciones: %w", err)
	}
	defer filas.Close()

	var importaciones []model.Importacion
	for filas.Next() {
		var importacion model.Importacion
		if err := filas.Scan(&importacion.ID, &importacion.Archivo, &importacion.Entorno,
			&importacion.Estado, &importacion.Resumen, &importacion.CreadoEn); err != nil {
			return nil, fmt.Errorf("leer importación: %w", err)
		}
		importaciones = append(importaciones, importacion)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("recorrer importaciones: %w", err)
	}
	return importaciones, nil
}

// consultasDeVersiones tiene, por tabla versionada, la consulta que devuelve cada revisión
// con su huella, si está validada y si ya fue «usada» por algún alumno.
//
// Qué significa «usada» en cada tabla:
//
//	caso      hay sesiones de alguna misión de ese caso
//	mision    hay sesiones de esa misión
//	pregunta  hay intentos sobre esa pregunta
//	variante  hay intentos con esa variante
//	recurso   es el error de una opción que algún alumno eligió, o una competencia de una
//	          pregunta que algún alumno respondió
var consultasDeVersiones = map[string]string{
	model.TablaCaso: `
		SELECT c.clave_excel, c.huella, c.estado_editorial = 'Validado',
		       EXISTS (SELECT 1 FROM sesion s JOIN mision m ON m.id = s.mision_id WHERE m.caso_id = c.id)
		  FROM caso c`,
	model.TablaMision: `
		SELECT m.clave_excel, m.huella, m.estado_editorial = 'Validado',
		       EXISTS (SELECT 1 FROM sesion s WHERE s.mision_id = m.id)
		  FROM mision m`,
	model.TablaPregunta: `
		SELECT p.clave_excel, p.huella, p.estado_editorial = 'Validado',
		       EXISTS (SELECT 1 FROM intento i WHERE i.pregunta_id = p.id)
		  FROM pregunta p`,
	model.TablaVariante: `
		SELECT v.clave_excel, v.huella, v.estado_editorial = 'Validado',
		       EXISTS (SELECT 1 FROM intento i WHERE i.variante_id = v.id)
		  FROM variante v`,
	model.TablaRecurso: `
		SELECT r.clave_excel, r.huella, r.estado_editorial = 'Validado',
		       EXISTS (SELECT 1 FROM intento i JOIN opcion o ON o.id = i.opcion_id
		                WHERE o.error_principal_id = r.id OR o.error_secundario_id = r.id)
		       OR EXISTS (SELECT 1 FROM vinculo_recurso vr JOIN intento i ON i.pregunta_id = vr.pregunta_id
		                   WHERE vr.recurso_id = r.id)
		  FROM recurso r`,
}

// VersionesExistentes devuelve las revisiones que ya están en la base.
//
// Parámetro: ctx.
// Devuelve un mapa tabla → clave_excel → (huella, validada, usada).
// Errores: fallo de la base.
// Existe para la regla K15: antes de cargar hay que saber qué revisiones no se pueden
// sobrescribir y cuáles no cambiaron.
func (r *ImportacionPG) VersionesExistentes(ctx context.Context) (map[string]map[string]model.VersionExistente, error) {
	existentes := map[string]map[string]model.VersionExistente{}
	for tabla, sql := range consultasDeVersiones {
		filas, err := r.bd.consultor(ctx).Query(ctx, sql)
		if err != nil {
			return nil, fmt.Errorf("leer las versiones de %s: %w", tabla, err)
		}
		existentes[tabla] = map[string]model.VersionExistente{}
		for filas.Next() {
			var (
				clave   string
				version model.VersionExistente
			)
			if err := filas.Scan(&clave, &version.Huella, &version.Validada, &version.Usada); err != nil {
				filas.Close()
				return nil, fmt.Errorf("leer una versión de %s: %w", tabla, err)
			}
			existentes[tabla][clave] = version
		}
		filas.Close()
		if err := filas.Err(); err != nil {
			return nil, fmt.Errorf("recorrer las versiones de %s: %w", tabla, err)
		}
	}
	return existentes, nil
}
