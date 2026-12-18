// Paquete repository · carga del banco en PostgreSQL.
//
// Capa: repositorio.
// Responsabilidad: el SQL que guarda el contenido importado. Implementa la interfaz
// importer.Destino. Aquí no se decide QUÉ cargar ni en qué orden (eso es del importador):
// solo se sabe cómo escribir cada fila.
//
// Tres ideas que se repiten en todo el archivo:
//
//  1. UPSERT por clave_excel. `INSERT ... ON CONFLICT (clave_excel) DO UPDATE` inserta la
//     fila y, si esa clave ya existía, la actualiza. Es lo que hace idempotente la carga:
//     misma clave, misma fila (decisión D1 del PDF).
//
//  2. Referencias por clave. El Excel dice «este evento es del caso CAS-0001-v01»; la base
//     guarda el uuid del caso. La subconsulta `(SELECT id FROM caso WHERE clave_excel = $2)`
//     hace la traducción dentro del mismo INSERT.
//
//  3. ¿Se creó o se actualizó? `RETURNING (xmax = 0)`. xmax es una columna interna de
//     PostgreSQL que vale 0 en una fila recién insertada y otro valor en una actualizada.
package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
)

// CargaPG guarda el banco importado. Implementa importer.Destino.
type CargaPG struct {
	bd *BaseDeDatos
}

// NuevoCargaPG construye el repositorio de carga.
//
// Parámetro: bd, la conexión. Devuelve el repositorio listo.
func NuevoCargaPG(bd *BaseDeDatos) *CargaPG {
	return &CargaPG{bd: bd}
}

// guardar ejecuta un upsert y dice qué pasó con la fila.
//
// Parámetros: ctx; sql, que debe terminar en `RETURNING (xmax = 0)`; sus argumentos.
// Devuelve FilaCreada, FilaActualizada o FilaSinCambios (cuando el upsert lleva una
// condición WHERE y la fila ya era idéntica: entonces no devuelve ninguna fila).
// Errores: fallo de la base o de una restricción.
// Existe para que cada método Guardar* sea solo su SQL y sus argumentos.
func (r *CargaPG) guardar(ctx context.Context, sql string, argumentos ...any) (model.Guardado, error) {
	var creada bool
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, argumentos...).Scan(&creada)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.FilaSinCambios, nil
	}
	if err != nil {
		return model.FilaSinCambios, err
	}
	if creada {
		return model.FilaCreada, nil
	}
	return model.FilaActualizada, nil
}

// GuardarCatalogo guarda una entrada del catálogo.
//
// El WHERE del DO UPDATE compara la fila guardada con la nueva: si son iguales no actualiza
// nada, y así una recarga del mismo archivo reporta «sin cambios».
func (r *CargaPG) GuardarCatalogo(ctx context.Context, c model.Catalogo) (model.Guardado, error) {
	const sql = `
		INSERT INTO catalogo (codigo, grupo, etiqueta, padre_codigo, definicion, activo)
		VALUES ($1, $2, $3, (SELECT codigo FROM catalogo WHERE codigo = $4), $5, $6)
		ON CONFLICT (codigo) DO UPDATE
		   SET grupo = EXCLUDED.grupo, etiqueta = EXCLUDED.etiqueta, padre_codigo = EXCLUDED.padre_codigo,
		       definicion = EXCLUDED.definicion, activo = EXCLUDED.activo
		 WHERE (catalogo.grupo, catalogo.etiqueta, catalogo.padre_codigo, catalogo.definicion, catalogo.activo)
		       IS DISTINCT FROM
		       (EXCLUDED.grupo, EXCLUDED.etiqueta, EXCLUDED.padre_codigo, EXCLUDED.definicion, EXCLUDED.activo)
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, c.Codigo, c.Grupo, c.Etiqueta, c.PadreCodigo, c.Definicion, c.Activo)
}

// GuardarMundo guarda un mundo. El estado no se toca aquí: lo calcula
// ActualizarDisponibilidad al final de la carga.
func (r *CargaPG) GuardarMundo(ctx context.Context, m model.Mundo) (model.Guardado, error) {
	const sql = `
		INSERT INTO mundo (codigo, nombre, orden) VALUES ($1, $2, $3)
		ON CONFLICT (codigo) DO UPDATE SET nombre = EXCLUDED.nombre, orden = EXCLUDED.orden
		 WHERE (mundo.nombre, mundo.orden) IS DISTINCT FROM (EXCLUDED.nombre, EXCLUDED.orden)
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, m.Codigo, m.Nombre, m.Orden)
}

// GuardarTerritorio guarda un territorio. Si ya tenía un icono puesto a mano, lo conserva.
func (r *CargaPG) GuardarTerritorio(ctx context.Context, t model.Territorio) (model.Guardado, error) {
	const sql = `
		INSERT INTO territorio (codigo, mundo_codigo, nombre, icono, orden) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (codigo) DO UPDATE
		   SET mundo_codigo = EXCLUDED.mundo_codigo, nombre = EXCLUDED.nombre,
		       icono = COALESCE(territorio.icono, EXCLUDED.icono), orden = EXCLUDED.orden
		 WHERE (territorio.mundo_codigo, territorio.nombre, territorio.orden, COALESCE(territorio.icono, EXCLUDED.icono))
		       IS DISTINCT FROM (EXCLUDED.mundo_codigo, EXCLUDED.nombre, EXCLUDED.orden, territorio.icono)
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, t.Codigo, t.MundoCodigo, t.Nombre, t.Icono, t.Orden)
}

// GuardarCaso guarda una revisión de un caso. Si el Excel no trae fecha, se usa la de hoy.
func (r *CargaPG) GuardarCaso(ctx context.Context, c model.Caso) (model.Guardado, error) {
	const sql = `
		INSERT INTO caso (codigo, version, clave_excel, estado_editorial, es_demo, creado_en, modificado_en, huella,
		                  titulo_interno, alias_paciente, edad, estado_edad, unidad_edad, sexo, motivo_consulta,
		                  historia_actual, antecedentes, alergias, contexto_asistencial, contexto_geografico, idioma,
		                  tema_codigo, origen, autor, notas_editoriales, fuente)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6, CURRENT_DATE), COALESCE($7, CURRENT_DATE), $8,
		        $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET codigo = EXCLUDED.codigo, version = EXCLUDED.version, estado_editorial = EXCLUDED.estado_editorial,
		       es_demo = EXCLUDED.es_demo, creado_en = EXCLUDED.creado_en, modificado_en = EXCLUDED.modificado_en,
		       huella = EXCLUDED.huella, titulo_interno = EXCLUDED.titulo_interno,
		       alias_paciente = EXCLUDED.alias_paciente, edad = EXCLUDED.edad, estado_edad = EXCLUDED.estado_edad,
		       unidad_edad = EXCLUDED.unidad_edad, sexo = EXCLUDED.sexo, motivo_consulta = EXCLUDED.motivo_consulta,
		       historia_actual = EXCLUDED.historia_actual, antecedentes = EXCLUDED.antecedentes,
		       alergias = EXCLUDED.alergias, contexto_asistencial = EXCLUDED.contexto_asistencial,
		       contexto_geografico = EXCLUDED.contexto_geografico, idioma = EXCLUDED.idioma,
		       tema_codigo = EXCLUDED.tema_codigo, origen = EXCLUDED.origen, autor = EXCLUDED.autor,
		       notas_editoriales = EXCLUDED.notas_editoriales, fuente = EXCLUDED.fuente
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, c.Codigo, c.Version.Version, c.ClaveExcel, c.EstadoEditorial, c.EsDemo,
		c.CreadoEn, c.ModificadoEn, c.Huella, c.TituloInterno, c.AliasPaciente, c.Edad, c.EstadoEdad,
		c.UnidadEdad, c.Sexo, c.MotivoConsulta, c.HistoriaActual, c.Antecedentes, c.Alergias,
		c.ContextoAsistencial, c.ContextoGeografico, c.Idioma, c.TemaCodigo, c.Origen, c.Autor,
		c.NotasEditoriales, c.Fuente)
}

// GuardarEvento guarda un evento sin su evento relacionado (primera pasada).
func (r *CargaPG) GuardarEvento(ctx context.Context, e model.Evento) (model.Guardado, error) {
	const sql = `
		INSERT INTO evento (clave_excel, caso_id, orden_clinico, momento_clinico, tipo_evento, minuto_relativo, dato,
		                    estado_dato, valor_numero, valor_texto, unidad, ref_inferior, ref_superior,
		                    referencia_texto, interpretacion_dato, presencia, rol_problema, via, frecuencia,
		                    duracion, nota_editorial)
		VALUES ($1, (SELECT id FROM caso WHERE clave_excel = $2), $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
		        $14, $15, $16, $17, $18, $19, $20, $21)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET caso_id = EXCLUDED.caso_id, orden_clinico = EXCLUDED.orden_clinico,
		       momento_clinico = EXCLUDED.momento_clinico, tipo_evento = EXCLUDED.tipo_evento,
		       minuto_relativo = EXCLUDED.minuto_relativo, dato = EXCLUDED.dato, estado_dato = EXCLUDED.estado_dato,
		       valor_numero = EXCLUDED.valor_numero, valor_texto = EXCLUDED.valor_texto, unidad = EXCLUDED.unidad,
		       ref_inferior = EXCLUDED.ref_inferior, ref_superior = EXCLUDED.ref_superior,
		       referencia_texto = EXCLUDED.referencia_texto, interpretacion_dato = EXCLUDED.interpretacion_dato,
		       presencia = EXCLUDED.presencia, rol_problema = EXCLUDED.rol_problema, via = EXCLUDED.via,
		       frecuencia = EXCLUDED.frecuencia, duracion = EXCLUDED.duracion, nota_editorial = EXCLUDED.nota_editorial,
		       evento_relacionado_id = NULL
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, e.ClaveExcel, e.CasoClave, e.OrdenClinico, e.MomentoClinico, e.TipoEvento,
		e.MinutoRelativo, e.Dato, e.EstadoDato, e.ValorNumero, e.ValorTexto, e.Unidad, e.RefInferior,
		e.RefSuperior, e.ReferenciaTexto, e.InterpretacionDato, e.Presencia, e.RolProblema, e.Via,
		e.Frecuencia, e.Duracion, e.NotaEditorial)
}

// RelacionarEvento enlaza un evento con su relacionado (segunda pasada).
//
// Parámetros: ctx; eventoClave; relacionadoClave, que puede ser nil (sin relación).
// Devuelve nil si se actualizó.
// Errores: fallo de la base; un relacionado de otro caso lo rechaza la clave foránea compuesta.
// Existe porque un evento puede apuntar a otro que está más abajo en la hoja: hay que
// tenerlos todos guardados antes de enlazarlos.
func (r *CargaPG) RelacionarEvento(ctx context.Context, eventoClave string, relacionadoClave *string) error {
	const sql = `
		UPDATE evento
		   SET evento_relacionado_id = (SELECT id FROM evento WHERE clave_excel = $2)
		 WHERE clave_excel = $1`
	_, err := r.bd.consultor(ctx).Exec(ctx, sql, eventoClave, relacionadoClave)
	return err
}

// GuardarNodo guarda un nodo de decisión.
func (r *CargaPG) GuardarNodo(ctx context.Context, n model.Nodo) (model.Guardado, error) {
	const sql = `
		INSERT INTO nodo (clave_excel, caso_id, tipo_decision, objetivo, corte, grupo_equivalencia)
		VALUES ($1, (SELECT id FROM caso WHERE clave_excel = $2), $3, $4, $5, $6)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET caso_id = EXCLUDED.caso_id, tipo_decision = EXCLUDED.tipo_decision, objetivo = EXCLUDED.objetivo,
		       corte = EXCLUDED.corte, grupo_equivalencia = EXCLUDED.grupo_equivalencia
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, n.ClaveExcel, n.CasoClave, n.TipoDecision, n.Objetivo, n.Corte, n.GrupoEquivalencia)
}

// ReemplazarEtiquetas deja a un caso exactamente con las etiquetas indicadas.
//
// Parámetros: ctx; casoClave; etiquetas, los códigos de catálogo.
// Devuelve nil si se reemplazaron.
// Existe porque caso_etiqueta no tiene clave propia (su PK es caso + etiqueta): es más
// simple borrar las del caso y volver a insertarlas.
func (r *CargaPG) ReemplazarEtiquetas(ctx context.Context, casoClave string, etiquetas []string) error {
	const borrar = `DELETE FROM caso_etiqueta WHERE caso_id = (SELECT id FROM caso WHERE clave_excel = $1)`
	const insertar = `
		INSERT INTO caso_etiqueta (caso_id, etiqueta_codigo)
		VALUES ((SELECT id FROM caso WHERE clave_excel = $1), $2)`

	if _, err := r.bd.consultor(ctx).Exec(ctx, borrar, casoClave); err != nil {
		return err
	}
	for _, etiqueta := range etiquetas {
		if _, err := r.bd.consultor(ctx).Exec(ctx, insertar, casoClave, etiqueta); err != nil {
			return fmt.Errorf("etiqueta %s: %w", etiqueta, err)
		}
	}
	return nil
}

// GuardarRecurso guarda una revisión de un recurso.
func (r *CargaPG) GuardarRecurso(ctx context.Context, rec model.Recurso) (model.Guardado, error) {
	const sql = `
		INSERT INTO recurso (codigo, version, clave_excel, estado_editorial, es_demo, huella, tipo, titulo,
		                     contenido, gravedad, fuente)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET codigo = EXCLUDED.codigo, version = EXCLUDED.version, estado_editorial = EXCLUDED.estado_editorial,
		       es_demo = EXCLUDED.es_demo, huella = EXCLUDED.huella, tipo = EXCLUDED.tipo, titulo = EXCLUDED.titulo,
		       contenido = EXCLUDED.contenido, gravedad = EXCLUDED.gravedad, fuente = EXCLUDED.fuente,
		       modificado_en = CURRENT_DATE
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, rec.Codigo, rec.Version.Version, rec.ClaveExcel, rec.EstadoEditorial, rec.EsDemo,
		rec.Huella, rec.Tipo, rec.Titulo, rec.Contenido, rec.Gravedad, rec.Fuente)
}

// GuardarPregunta guarda una revisión de una pregunta.
func (r *CargaPG) GuardarPregunta(ctx context.Context, p model.Pregunta) (model.Guardado, error) {
	const sql = `
		INSERT INTO pregunta (codigo, version, clave_excel, estado_editorial, es_demo, creado_en, modificado_en,
		                      huella, nodo_id, enunciado, formato, explicacion, retroalimentacion, modo_datos,
		                      responsable, fuente, origen_codigo)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6, CURRENT_DATE), COALESCE($7, CURRENT_DATE), $8,
		        (SELECT id FROM nodo WHERE clave_excel = $9), $10, $11, $12, $13, $14, $15, $16, $17)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET codigo = EXCLUDED.codigo, version = EXCLUDED.version, estado_editorial = EXCLUDED.estado_editorial,
		       es_demo = EXCLUDED.es_demo, creado_en = EXCLUDED.creado_en, modificado_en = EXCLUDED.modificado_en,
		       huella = EXCLUDED.huella, nodo_id = EXCLUDED.nodo_id, enunciado = EXCLUDED.enunciado,
		       formato = EXCLUDED.formato, explicacion = EXCLUDED.explicacion,
		       retroalimentacion = EXCLUDED.retroalimentacion, modo_datos = EXCLUDED.modo_datos,
		       responsable = EXCLUDED.responsable, fuente = EXCLUDED.fuente, origen_codigo = EXCLUDED.origen_codigo
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, p.Codigo, p.Version.Version, p.ClaveExcel, p.EstadoEditorial, p.EsDemo, p.CreadoEn,
		p.ModificadoEn, p.Huella, p.NodoClave, p.Enunciado, p.Formato, p.Explicacion, p.Retroalimentacion,
		p.ModoDatos, p.Responsable, p.Fuente, p.OrigenCodigo)
}

// GuardarOpcion guarda una opción. Los errores probables se resuelven por la clave del recurso.
func (r *CargaPG) GuardarOpcion(ctx context.Context, o model.Opcion) (model.Guardado, error) {
	const sql = `
		INSERT INTO opcion (clave_excel, pregunta_id, orden, texto, es_correcta, explicacion,
		                    error_principal_id, error_secundario_id)
		VALUES ($1, (SELECT id FROM pregunta WHERE clave_excel = $2), $3, $4, $5, $6,
		        (SELECT id FROM recurso WHERE clave_excel = $7), (SELECT id FROM recurso WHERE clave_excel = $8))
		ON CONFLICT (clave_excel) DO UPDATE
		   SET pregunta_id = EXCLUDED.pregunta_id, orden = EXCLUDED.orden, texto = EXCLUDED.texto,
		       es_correcta = EXCLUDED.es_correcta, explicacion = EXCLUDED.explicacion,
		       error_principal_id = EXCLUDED.error_principal_id, error_secundario_id = EXCLUDED.error_secundario_id
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, o.ClaveExcel, o.PreguntaClave, o.Orden, o.Texto, o.EsCorrecta, o.Explicacion,
		o.ErrorPrincipalClave, o.ErrorSecundarioClave)
}

// GuardarVariante guarda una revisión de una variante.
//
// dificultad_motor se escribe con el valor inicial tanto al crear como al actualizar. No
// pisa lo que aprendió el motor: una variante con respuestas está «usada», la regla K15 la
// protege y este método no llega a ejecutarse para ella. n_respuestas no se toca nunca aquí.
func (r *CargaPG) GuardarVariante(ctx context.Context, v model.Variante) (model.Guardado, error) {
	const sql = `
		INSERT INTO variante (codigo, version, clave_excel, estado_editorial, es_demo, huella, pregunta_id, nombre,
		                      dificultad_editorial, dificultad_motor, tiempo_estimado_s, pide_confianza, permite_no_se)
		VALUES ($1, $2, $3, $4, $5, $6, (SELECT id FROM pregunta WHERE clave_excel = $7), $8, $9, $10, $11, $12, $13)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET codigo = EXCLUDED.codigo, version = EXCLUDED.version, estado_editorial = EXCLUDED.estado_editorial,
		       es_demo = EXCLUDED.es_demo, huella = EXCLUDED.huella, pregunta_id = EXCLUDED.pregunta_id,
		       nombre = EXCLUDED.nombre, dificultad_editorial = EXCLUDED.dificultad_editorial,
		       dificultad_motor = EXCLUDED.dificultad_motor, tiempo_estimado_s = EXCLUDED.tiempo_estimado_s,
		       pide_confianza = EXCLUDED.pide_confianza, permite_no_se = EXCLUDED.permite_no_se,
		       modificado_en = CURRENT_DATE
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, v.Codigo, v.Version.Version, v.ClaveExcel, v.EstadoEditorial, v.EsDemo, v.Huella,
		v.PreguntaClave, v.Nombre, v.DificultadEditorial, v.DificultadMotor, v.TiempoEstimadoS, v.PideConfianza,
		v.PermiteNoSe)
}

// GuardarVarianteDato guarda una fila de la lista blanca.
func (r *CargaPG) GuardarVarianteDato(ctx context.Context, d model.VarianteDato) (model.Guardado, error) {
	const sql = `
		INSERT INTO variante_dato (clave_excel, variante_id, tipo_dato, campo_caso, evento_id, funcion, orden_visual)
		VALUES ($1, (SELECT id FROM variante WHERE clave_excel = $2), $3, $4,
		        (SELECT id FROM evento WHERE clave_excel = $5), $6, $7)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET variante_id = EXCLUDED.variante_id, tipo_dato = EXCLUDED.tipo_dato, campo_caso = EXCLUDED.campo_caso,
		       evento_id = EXCLUDED.evento_id, funcion = EXCLUDED.funcion, orden_visual = EXCLUDED.orden_visual
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, d.ClaveExcel, d.VarianteClave, d.TipoDato, d.CampoCaso, d.EventoClave, d.Funcion, d.OrdenVisual)
}

// GuardarReglaDato guarda una política de datos de una pregunta.
func (r *CargaPG) GuardarReglaDato(ctx context.Context, d model.ReglaDato) (model.Guardado, error) {
	const sql = `
		INSERT INTO regla_dato (clave_excel, pregunta_id, tipo_dato, campo_caso, evento_id, permiso, motivo)
		VALUES ($1, (SELECT id FROM pregunta WHERE clave_excel = $2), $3, $4,
		        (SELECT id FROM evento WHERE clave_excel = $5), $6, $7)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET pregunta_id = EXCLUDED.pregunta_id, tipo_dato = EXCLUDED.tipo_dato, campo_caso = EXCLUDED.campo_caso,
		       evento_id = EXCLUDED.evento_id, permiso = EXCLUDED.permiso, motivo = EXCLUDED.motivo
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, d.ClaveExcel, d.PreguntaClave, d.TipoDato, d.CampoCaso, d.EventoClave, d.Permiso, d.Motivo)
}

// GuardarVinculo guarda un vínculo de recurso. Solo uno de los cinco destinos viene lleno.
func (r *CargaPG) GuardarVinculo(ctx context.Context, v model.VinculoRecurso) (model.Guardado, error) {
	const sql = `
		INSERT INTO vinculo_recurso (clave_excel, recurso_id, rol, pregunta_id, nodo_id, caso_id, tema_codigo,
		                             recurso_destino_id, momento_uso, uso_automatico)
		VALUES ($1, (SELECT id FROM recurso WHERE clave_excel = $2), $3,
		        (SELECT id FROM pregunta WHERE clave_excel = $4), (SELECT id FROM nodo WHERE clave_excel = $5),
		        (SELECT id FROM caso WHERE clave_excel = $6), $7,
		        (SELECT id FROM recurso WHERE clave_excel = $8), $9, $10)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET recurso_id = EXCLUDED.recurso_id, rol = EXCLUDED.rol, pregunta_id = EXCLUDED.pregunta_id,
		       nodo_id = EXCLUDED.nodo_id, caso_id = EXCLUDED.caso_id, tema_codigo = EXCLUDED.tema_codigo,
		       recurso_destino_id = EXCLUDED.recurso_destino_id, momento_uso = EXCLUDED.momento_uso,
		       uso_automatico = EXCLUDED.uso_automatico
		 WHERE (vinculo_recurso.recurso_id, vinculo_recurso.rol, vinculo_recurso.pregunta_id, vinculo_recurso.nodo_id,
		        vinculo_recurso.caso_id, vinculo_recurso.tema_codigo, vinculo_recurso.recurso_destino_id,
		        vinculo_recurso.momento_uso, vinculo_recurso.uso_automatico)
		       IS DISTINCT FROM
		       (EXCLUDED.recurso_id, EXCLUDED.rol, EXCLUDED.pregunta_id, EXCLUDED.nodo_id, EXCLUDED.caso_id,
		        EXCLUDED.tema_codigo, EXCLUDED.recurso_destino_id, EXCLUDED.momento_uso, EXCLUDED.uso_automatico)
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, v.ClaveExcel, v.RecursoClave, v.Rol, v.PreguntaClave, v.NodoClave, v.CasoClave,
		v.TemaCodigo, v.RecursoDestinoClave, v.MomentoUso, v.UsoAutomatico)
}

// GuardarMision guarda una revisión de una misión.
func (r *CargaPG) GuardarMision(ctx context.Context, m model.Mision) (model.Guardado, error) {
	const sql = `
		INSERT INTO mision (codigo, version, clave_excel, estado_editorial, es_demo, huella, territorio_codigo,
		                    caso_id, titulo_publico, objetivo, orden_inicio, orden_fin, nivel_progresion,
		                    feedback_aprendizaje, tiempo_lectura_inicial_s, tiempo_transiciones_s)
		VALUES ($1, $2, $3, $4, $5, $6, $7, (SELECT id FROM caso WHERE clave_excel = $8), $9, $10, $11, $12, $13,
		        $14, $15, $16)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET codigo = EXCLUDED.codigo, version = EXCLUDED.version, estado_editorial = EXCLUDED.estado_editorial,
		       es_demo = EXCLUDED.es_demo, huella = EXCLUDED.huella, territorio_codigo = EXCLUDED.territorio_codigo,
		       caso_id = EXCLUDED.caso_id, titulo_publico = EXCLUDED.titulo_publico, objetivo = EXCLUDED.objetivo,
		       orden_inicio = EXCLUDED.orden_inicio, orden_fin = EXCLUDED.orden_fin,
		       nivel_progresion = EXCLUDED.nivel_progresion, feedback_aprendizaje = EXCLUDED.feedback_aprendizaje,
		       tiempo_lectura_inicial_s = EXCLUDED.tiempo_lectura_inicial_s,
		       tiempo_transiciones_s = EXCLUDED.tiempo_transiciones_s, modificado_en = CURRENT_DATE
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, m.Codigo, m.Version.Version, m.ClaveExcel, m.EstadoEditorial, m.EsDemo, m.Huella,
		m.TerritorioCodigo, m.CasoClave, m.TituloPublico, m.Objetivo, m.OrdenInicio, m.OrdenFin,
		m.NivelProgresion, m.FeedbackAprendizaje, m.TiempoLecturaInicialS, m.TiempoTransicionesS)
}

// VaciarPosiciones borra los puestos de una misión. Sus variantes autorizadas se borran con
// ellos (ON DELETE CASCADE).
//
// Parámetros: ctx; misionClave. Devuelve nil si se borraron.
// Errores: si algún intento apunta a esos puestos, la clave foránea lo impide.
func (r *CargaPG) VaciarPosiciones(ctx context.Context, misionClave string) error {
	const sql = `DELETE FROM posicion WHERE mision_id = (SELECT id FROM mision WHERE clave_excel = $1)`
	_, err := r.bd.consultor(ctx).Exec(ctx, sql, misionClave)
	return err
}

// GuardarPosicion guarda un puesto de una misión. Su clave natural es misión + orden.
func (r *CargaPG) GuardarPosicion(ctx context.Context, p model.Posicion) (model.Guardado, error) {
	const sql = `
		INSERT INTO posicion (mision_id, orden, pregunta_id)
		VALUES ((SELECT id FROM mision WHERE clave_excel = $1), $2, (SELECT id FROM pregunta WHERE clave_excel = $3))
		ON CONFLICT (mision_id, orden) DO UPDATE SET pregunta_id = EXCLUDED.pregunta_id
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, p.MisionClave, p.Orden, p.PreguntaClave)
}

// GuardarPosicionVariante autoriza una variante en un puesto.
func (r *CargaPG) GuardarPosicionVariante(ctx context.Context, a model.PosicionVariante) (model.Guardado, error) {
	const sql = `
		INSERT INTO posicion_variante (clave_excel, posicion_id, variante_id, pregunta_id, por_defecto)
		VALUES ($1,
		        (SELECT p.id FROM posicion p JOIN mision m ON m.id = p.mision_id WHERE m.clave_excel = $2 AND p.orden = $3),
		        (SELECT id FROM variante WHERE clave_excel = $4),
		        (SELECT id FROM pregunta WHERE clave_excel = $5), $6)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET posicion_id = EXCLUDED.posicion_id, variante_id = EXCLUDED.variante_id,
		       pregunta_id = EXCLUDED.pregunta_id, por_defecto = EXCLUDED.por_defecto
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, a.ClaveExcel, a.MisionClave, a.Orden, a.VarianteClave, a.PreguntaClave, a.PorDefecto)
}

// GuardarValidacion guarda un dictamen. tipo_objeto + objeto_rev se convierten en la columna
// de clave foránea que corresponde: cada CASE solo se llena para su tipo.
func (r *CargaPG) GuardarValidacion(ctx context.Context, v model.Validacion) (model.Guardado, error) {
	const sql = `
		INSERT INTO validacion (clave_excel, caso_id, pregunta_id, variante_id, mision_id, recurso_id, revisor_id,
		                        especialidad_revisor, fecha, decision, alcance, observaciones, es_simulada)
		VALUES ($1,
		        CASE WHEN $2 = 'Caso'     THEN (SELECT id FROM caso     WHERE clave_excel = $3) END,
		        CASE WHEN $2 = 'Pregunta' THEN (SELECT id FROM pregunta WHERE clave_excel = $3) END,
		        CASE WHEN $2 = 'Variante' THEN (SELECT id FROM variante WHERE clave_excel = $3) END,
		        CASE WHEN $2 = 'Misión'   THEN (SELECT id FROM mision   WHERE clave_excel = $3) END,
		        CASE WHEN $2 = 'Recurso'  THEN (SELECT id FROM recurso  WHERE clave_excel = $3) END,
		        $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (clave_excel) DO UPDATE
		   SET caso_id = EXCLUDED.caso_id, pregunta_id = EXCLUDED.pregunta_id, variante_id = EXCLUDED.variante_id,
		       mision_id = EXCLUDED.mision_id, recurso_id = EXCLUDED.recurso_id, revisor_id = EXCLUDED.revisor_id,
		       especialidad_revisor = EXCLUDED.especialidad_revisor, fecha = EXCLUDED.fecha,
		       decision = EXCLUDED.decision, alcance = EXCLUDED.alcance, observaciones = EXCLUDED.observaciones,
		       es_simulada = EXCLUDED.es_simulada
		 WHERE (validacion.caso_id, validacion.pregunta_id, validacion.variante_id, validacion.mision_id,
		        validacion.recurso_id, validacion.revisor_id, validacion.especialidad_revisor, validacion.fecha,
		        validacion.decision, validacion.alcance, validacion.observaciones, validacion.es_simulada)
		       IS DISTINCT FROM
		       (EXCLUDED.caso_id, EXCLUDED.pregunta_id, EXCLUDED.variante_id, EXCLUDED.mision_id, EXCLUDED.recurso_id,
		        EXCLUDED.revisor_id, EXCLUDED.especialidad_revisor, EXCLUDED.fecha, EXCLUDED.decision,
		        EXCLUDED.alcance, EXCLUDED.observaciones, EXCLUDED.es_simulada)
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, v.ClaveExcel, v.TipoObjeto, v.ObjetoClave, v.RevisorID, v.EspecialidadRevisor,
		v.Fecha, v.Decision, v.Alcance, v.Observaciones, v.EsSimulada)
}

// GuardarReglaAdaptacion guarda una regla del banco como semilla.
//
// «Se carga una vez como semilla; después la mantiene el equipo técnico» (PDF, sección 8):
// por eso, si la regla ya existe, no se toca (DO NOTHING). El texto libre de «parametros» se
// guarda dentro de un JSON, porque la columna es jsonb.
func (r *CargaPG) GuardarReglaAdaptacion(ctx context.Context, regla model.ReglaAdaptacion) (model.Guardado, error) {
	const sql = `
		INSERT INTO regla_adaptacion (codigo, version, clave_excel, prioridad, disparador, condicion, accion,
		                              parametros, habilitada, version_motor)
		VALUES ($1, $2, $3, $4, $5, $6, $7, jsonb_build_object('texto', $8::text), $9, $10)
		ON CONFLICT (clave_excel) DO NOTHING
		RETURNING (xmax = 0)`
	return r.guardar(ctx, sql, regla.Codigo, regla.Version, regla.ClaveExcel, regla.Prioridad, regla.Disparador,
		regla.Condicion, regla.Accion, regla.Parametros, regla.Habilitada, regla.VersionMotor)
}

// borradoDeHijos tiene el DELETE de cada tabla hija que admite limpieza. El nombre de la
// tabla nunca se arma con texto recibido de fuera: se busca en este mapa.
var borradoDeHijos = map[string]string{
	"variante_dato": `DELETE FROM variante_dato WHERE variante_id = (SELECT id FROM variante WHERE clave_excel = $1) AND clave_excel <> ALL($2)`,
	"regla_dato":    `DELETE FROM regla_dato WHERE pregunta_id = (SELECT id FROM pregunta WHERE clave_excel = $1) AND clave_excel <> ALL($2)`,
	"opcion":        `DELETE FROM opcion WHERE pregunta_id = (SELECT id FROM pregunta WHERE clave_excel = $1) AND clave_excel <> ALL($2)`,
	"nodo":          `DELETE FROM nodo WHERE caso_id = (SELECT id FROM caso WHERE clave_excel = $1) AND clave_excel <> ALL($2)`,
	"evento":        `DELETE FROM evento WHERE caso_id = (SELECT id FROM caso WHERE clave_excel = $1) AND clave_excel <> ALL($2)`,
}

// EliminarHijosAusentes borra las filas hijas de un padre que ya no están en el Excel.
//
// Parámetros: ctx; tablaHija; padreClave; clavesPresentes, las que SÍ siguen en el Excel.
// Devuelve nil si se borraron (o si no había nada que borrar).
// Errores: tabla no admitida; o una fila que no se puede borrar porque otra la referencia.
// Existe para que quitar una opción o un evento de un borrador en el Excel lo quite también
// de la base.
func (r *CargaPG) EliminarHijosAusentes(ctx context.Context, tablaHija, padreClave string, clavesPresentes []string) error {
	sql, admitida := borradoDeHijos[tablaHija]
	if !admitida {
		return fmt.Errorf("la tabla %q no admite limpieza de hijos", tablaHija)
	}
	if clavesPresentes == nil {
		// Una lista nil se enviaría como NULL, y «<> ALL(NULL)» no borra nada.
		clavesPresentes = []string{}
	}
	_, err := r.bd.consultor(ctx).Exec(ctx, sql, padreClave, clavesPresentes)
	return err
}

// ActualizarDisponibilidad recalcula el estado de territorios y mundos.
//
// Parámetros: ctx; entorno, «demo» o «prod».
// Devuelve nil si se actualizó.
// Existe por la regla del PDF: «Disponible si tiene misiones validadas, si no Próximamente».
// En demo basta con que el territorio tenga misiones cargadas (docs/DECISIONES.md, D-15);
// en prod deben estar validadas y no ser de demostración.
func (r *CargaPG) ActualizarDisponibilidad(ctx context.Context, entorno string) error {
	const territorios = `
		UPDATE territorio t
		   SET estado = CASE WHEN EXISTS (
		           SELECT 1 FROM mision m
		            WHERE m.territorio_codigo = t.codigo
		              AND m.estado_editorial <> 'Retirado'
		              AND ($1 = $2 OR (m.estado_editorial = 'Validado' AND NOT m.es_demo))
		       ) THEN 'Disponible' ELSE 'Próximamente' END`
	const mundos = `
		UPDATE mundo mu
		   SET estado = CASE WHEN EXISTS (
		           SELECT 1 FROM territorio t WHERE t.mundo_codigo = mu.codigo AND t.estado = 'Disponible'
		       ) THEN 'Disponible' ELSE 'Próximamente' END`

	if _, err := r.bd.consultor(ctx).Exec(ctx, territorios, entorno, config.EntornoDemo); err != nil {
		return fmt.Errorf("actualizar el estado de los territorios: %w", err)
	}
	if _, err := r.bd.consultor(ctx).Exec(ctx, mundos); err != nil {
		return fmt.Errorf("actualizar el estado de los mundos: %w", err)
	}
	return nil
}
