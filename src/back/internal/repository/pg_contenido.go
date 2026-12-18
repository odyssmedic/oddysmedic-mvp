// Paquete repository · lo que el alumno puede ver, en PostgreSQL.
//
// Capa: repositorio.
// Responsabilidad: las consultas de lectura para las pantallas del alumno: mundos,
// territorios, misiones, el contenido de una parada, su corrección y el historial.
//
// CONTRATO DE VISIBILIDAD. Ninguna consulta de este archivo selecciona titulo_interno,
// tema_codigo, objetivo, notas_editoriales, nota_editorial, interpretacion_dato ni
// rol_problema. Y `es_correcta` solo aparece en Resolucion, que el servicio llama después de
// que el alumno respondió. Quien agregue una consulta aquí debe mantener esa regla; las
// pruebas de contrato (internal/controller) fallan si se rompe.
package repository

import (
	"context"
	"fmt"

	"oddysmedic/internal/model"
)

// ContenidoRepository reúne las lecturas de contenido para el alumno.
type ContenidoRepository interface {
	// Mundos devuelve todos los mundos, en su orden.
	Mundos(ctx context.Context) ([]model.MundoVisible, error)
	// Territorios devuelve los territorios de un mundo. Con mundoCodigo vacío, todos.
	Territorios(ctx context.Context, mundoCodigo string) ([]model.TerritorioVisible, error)
	// MisionesDeTerritorio devuelve las misiones de un territorio con el avance del alumno.
	MisionesDeTerritorio(ctx context.Context, territorioCodigo, estudianteID string) ([]model.MisionVisible, error)
	// EsMisionVisible dice si una misión se le ofrece al alumno (política de visibilidad). Una
	// misión oculta sigue existiendo: las sesiones que ya la jugaron la siguen leyendo con Mision.
	EsMisionVisible(ctx context.Context, misionID string) (bool, error)
	// Mision devuelve una misión con el avance del alumno.
	Mision(ctx context.Context, misionID, estudianteID string) (model.MisionVisible, error)
	// Paradas devuelve los pasos de una misión con su título y su competencia.
	Paradas(ctx context.Context, misionID string) ([]model.ParadaDeMision, error)
	// Pregunta devuelve el enunciado y la variante que se va a mostrar.
	Pregunta(ctx context.Context, varianteID string) (model.PreguntaVisible, error)
	// Opciones devuelve las alternativas de una pregunta SIN decir cuál es la correcta.
	Opciones(ctx context.Context, preguntaID string) ([]model.OpcionVisible, error)
	// DatosAutorizados devuelve la lista blanca de una variante, filtrada por el corte.
	DatosAutorizados(ctx context.Context, varianteID string) ([]model.DatoAutorizado, error)
	// CasoDeVariante devuelve los campos estables del caso de una variante.
	CasoDeVariante(ctx context.Context, varianteID string) (model.CasoVisible, error)
	// OrigenDePregunta devuelve la fuente y el caso de origen de una pregunta tipo examen.
	OrigenDePregunta(ctx context.Context, preguntaID string) (model.OrigenDePregunta, error)
	// PerlasDeFinDeMision devuelve las perlas «Fin de misión» ligadas a las preguntas de la misión.
	PerlasDeFinDeMision(ctx context.Context, misionID string) ([]model.PerlaClinica, error)
	// Resolucion devuelve la corrección de una pregunta. Solo se llama tras responder.
	Resolucion(ctx context.Context, preguntaID string) (model.PreguntaResuelta, error)
	// Competencias devuelve las competencias que evalúa alguna pregunta.
	Competencias(ctx context.Context) ([]model.Competencia, error)
	// Historial devuelve las respuestas del alumno en orden cronológico. Con sesionID no
	// vacío, solo las de esa sesión.
	Historial(ctx context.Context, estudianteID, sesionID string) ([]model.IntentoDelHistorial, error)
	// Decisiones devuelve las últimas decisiones del motor para el alumno.
	Decisiones(ctx context.Context, estudianteID string, limite int) ([]model.DecisionVisible, error)
	// Avance devuelve cuántas misiones completó el alumno en cada territorio disponible.
	Avance(ctx context.Context, estudianteID string) ([]model.AvanceDeTerritorio, error)
}

// ContenidoPG implementa ContenidoRepository sobre PostgreSQL.
type ContenidoPG struct {
	bd *BaseDeDatos
	// visibilidad decide qué misiones se cuentan y se listan (ver visibilidad.go).
	visibilidad PoliticaDeVisibilidad
}

// NuevoContenidoPG construye el repositorio de contenido visible.
//
// Parámetros: bd, la conexión; visibilidad, qué misiones se ofrecen al alumno.
// Devuelve el repositorio listo.
func NuevoContenidoPG(bd *BaseDeDatos, visibilidad PoliticaDeVisibilidad) *ContenidoPG {
	return &ContenidoPG{bd: bd, visibilidad: visibilidad}
}

// Mundos devuelve todos los mundos con cuántos territorios y misiones tienen.
//
// Parámetro: ctx. Devuelve los mundos ordenados.
// Errores: fallo de la base.
// Existe para el mapa de mundos, que también muestra los que aún no tienen contenido.
func (r *ContenidoPG) Mundos(ctx context.Context) ([]model.MundoVisible, error) {
	sql := `
		SELECT mu.codigo, mu.nombre, mu.estado, mu.orden,
		       (SELECT count(*) FROM territorio t WHERE t.mundo_codigo = mu.codigo),
		       (SELECT count(DISTINCT m.codigo)
		          FROM mision m JOIN territorio t ON t.codigo = m.territorio_codigo
		         WHERE t.mundo_codigo = mu.codigo AND ` + r.visibilidad.MisionVisible() + `)
		  FROM mundo mu
		 ORDER BY (mu.estado = 'Disponible') DESC, mu.orden, mu.codigo`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("listar mundos: %w", err)
	}
	defer filas.Close()

	var mundos []model.MundoVisible
	for filas.Next() {
		var mundo model.MundoVisible
		if err := filas.Scan(&mundo.Codigo, &mundo.Nombre, &mundo.Estado, &mundo.Orden, &mundo.Territorios, &mundo.Misiones); err != nil {
			return nil, fmt.Errorf("leer mundo: %w", err)
		}
		mundos = append(mundos, mundo)
	}
	return mundos, filas.Err()
}

// Territorios devuelve los territorios de un mundo, o todos si no se indica mundo.
//
// Parámetros: ctx; mundoCodigo (vacío = todos). Devuelve los territorios ordenados, con los
// disponibles primero.
// Errores: fallo de la base.
// Existe para el mapa de territorios.
func (r *ContenidoPG) Territorios(ctx context.Context, mundoCodigo string) ([]model.TerritorioVisible, error) {
	sql := `
		SELECT t.codigo, t.nombre, t.estado, t.icono, t.orden,
		       (SELECT count(DISTINCT m.codigo) FROM mision m WHERE m.territorio_codigo = t.codigo AND ` + r.visibilidad.MisionVisible() + `),
		       mu.codigo, mu.nombre
		  FROM territorio t
		  JOIN mundo mu ON mu.codigo = t.mundo_codigo
		 WHERE $1 = '' OR t.mundo_codigo = $1
		 ORDER BY (t.estado = 'Disponible') DESC, t.orden, t.codigo`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, mundoCodigo)
	if err != nil {
		return nil, fmt.Errorf("listar territorios: %w", err)
	}
	defer filas.Close()

	var territorios []model.TerritorioVisible
	for filas.Next() {
		var t model.TerritorioVisible
		if err := filas.Scan(&t.Codigo, &t.Nombre, &t.Estado, &t.Icono, &t.Orden, &t.Misiones, &t.MundoCodigo, &t.MundoNombre); err != nil {
			return nil, fmt.Errorf("leer territorio: %w", err)
		}
		territorios = append(territorios, t)
	}
	return territorios, filas.Err()
}

// consultaDeMisiones es el SELECT común de MisionesDeTerritorio y de Mision. $1 es el alumno.
//
// Partes que merecen explicación:
//
//   - La edad y el sexo del paciente se devuelven SIEMPRE (D-35): son su identidad en las
//     tarjetas («Rafael, 52 años») y de ellos depende el retrato. El sexo solo si está
//     definido (Femenino, Masculino o Intersexual); «No definido», «Pendiente» y «No aplica»
//     llegan NULL.
//   - «visibles» reúne los campos del caso que autoriza la variante POR DEFECTO del PRIMER
//     puesto. El motivo de consulta y el contexto asistencial SOLO se devuelven si están ahí;
//     si no, llegan NULL (D-20, que D-35 deja vigente para estos dos campos).
//     LATERAL permite que la subconsulta use columnas de la fila de fuera (m.id).
//   - «ultima» es la última sesión terminada del alumno para esa misión (por código lógico).
//   - Continuación (D-43): «continua» dice si antes de esta misión hay otra del MISMO caso (se
//     compara el código lógico del caso y ve precedeA); «anterior» es la misión VISIBLE
//     inmediatamente anterior de esa historia, y «anterior_completada» si el alumno ya completó
//     alguna de las anteriores. Con eso la pantalla avisa «Continúa la historia de…».
//   - El tiempo estimado se calcula: lectura + transiciones + la variante por defecto de cada
//     puesto (el Excel lo trae como fórmula y no se importa).
func (r *ContenidoPG) consultaDeMisiones() string {
	return `
	SELECT m.id, m.codigo, m.titulo_publico, t.codigo, t.nombre, mu.codigo, mu.nombre,
	       m.nivel_progresion, m.feedback_aprendizaje,
	       (SELECT count(*) FROM posicion p WHERE p.mision_id = m.id),
	       m.tiempo_lectura_inicial_s + m.tiempo_transiciones_s + COALESCE((
	           SELECT sum(v.tiempo_estimado_s)
	             FROM posicion p
	             JOIN posicion_variante pv ON pv.posicion_id = p.id AND pv.por_defecto
	             JOIN variante v ON v.id = pv.variante_id
	            WHERE p.mision_id = m.id), 0),
	       c.alias_paciente,
	       c.edad,
	       c.unidad_edad,
	       CASE WHEN c.sexo IN ('Femenino', 'Masculino', 'Intersexual') THEN c.sexo END,
	       CASE WHEN 'motivo_consulta' = ANY (visibles.campos) THEN c.motivo_consulta END,
	       CASE WHEN 'contexto_asistencial' = ANY (visibles.campos) THEN c.contexto_asistencial END,
	       ultima.id,
	       COALESCE((SELECT array_agg(COALESCE(i.resultado, i.tipo_respuesta) ORDER BY p.orden)
	                   FROM intento i JOIN posicion p ON p.id = i.posicion_id
	                  WHERE i.sesion_id = ultima.id), '{}'),
	       EXISTS (SELECT 1 FROM mision a JOIN caso ca ON ca.id = a.caso_id
	                WHERE ca.codigo = c.codigo AND ` + misionVigenteComo("a") + ` AND ` + precedeA("a", "m") + `),
	       anterior.id::text,
	       anterior.titulo_publico,
	       EXISTS (SELECT 1 FROM sesion s2 JOIN mision j ON j.id = s2.mision_id JOIN caso cj ON cj.id = j.caso_id
	                WHERE s2.estudiante_id::text = $1 AND s2.estado = 'Finalizada'
	                  AND cj.codigo = c.codigo AND ` + precedeA("j", "m") + `)
	  FROM mision m
	  JOIN caso c ON c.id = m.caso_id
	  JOIN territorio t ON t.codigo = m.territorio_codigo
	  JOIN mundo mu ON mu.codigo = t.mundo_codigo
	  LEFT JOIN LATERAL (
	       SELECT array_agg(vd.campo_caso) AS campos
	         FROM posicion p
	         JOIN posicion_variante pv ON pv.posicion_id = p.id AND pv.por_defecto
	         JOIN variante_dato vd ON vd.variante_id = pv.variante_id AND vd.tipo_dato = 'Campo caso'
	        WHERE p.mision_id = m.id
	          AND p.orden = (SELECT min(primero.orden) FROM posicion primero WHERE primero.mision_id = m.id)
	  ) visibles ON true
	  LEFT JOIN LATERAL (
	       SELECT s.id
	         FROM sesion s JOIN mision jugada ON jugada.id = s.mision_id
	        WHERE s.estudiante_id::text = $1 AND s.estado = 'Finalizada' AND jugada.codigo = m.codigo
	        ORDER BY s.fin DESC
	        LIMIT 1
	  ) ultima ON true
	  LEFT JOIN LATERAL (
	       SELECT a.id, a.titulo_publico
	         FROM mision a JOIN caso ca ON ca.id = a.caso_id
	        WHERE ca.codigo = c.codigo AND ` + r.visibilidad.MisionVisibleComo("a") + ` AND ` + precedeA("a", "m") + `
	        ORDER BY a.orden_inicio DESC, a.nivel_progresion DESC, a.codigo
	        LIMIT 1
	  ) anterior ON true`
}

// leerMision copia una fila de consultaDeMisiones en la estructura del dominio.
func leerMision(f fila) (model.MisionVisible, error) {
	var m model.MisionVisible
	err := f.Scan(&m.ID, &m.Codigo, &m.TituloPublico, &m.TerritorioCodigo, &m.TerritorioNombre,
		&m.MundoCodigo, &m.MundoNombre, &m.NivelProgresion, &m.FeedbackAprendizaje, &m.Paradas,
		&m.TiempoEstimadoS, &m.Paciente.Alias, &m.Paciente.Edad, &m.Paciente.UnidadEdad, &m.Paciente.Sexo,
		&m.Paciente.MotivoConsulta, &m.Paciente.ContextoAsistencial, &m.UltimaSesionID, &m.Marcas,
		&m.Continuacion, &m.AnteriorID, &m.AnteriorTitulo, &m.AnteriorCompletada)
	return m, err
}

// MisionesDeTerritorio devuelve las misiones vigentes de un territorio.
//
// Parámetros: ctx; territorioCodigo; estudianteID, para su avance.
// Devuelve las misiones ordenadas por nivel de progresión y código.
// Errores: fallo de la base.
// Existe para la lista de misiones. Solo expone el título público: nunca el tema ni el objetivo.
func (r *ContenidoPG) MisionesDeTerritorio(ctx context.Context, territorioCodigo, estudianteID string) ([]model.MisionVisible, error) {
	sql := r.consultaDeMisiones() + `
		 WHERE m.territorio_codigo = $2 AND ` + r.visibilidad.MisionVisible() + `
		 ORDER BY m.nivel_progresion, m.codigo`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, estudianteID, territorioCodigo)
	if err != nil {
		return nil, fmt.Errorf("listar misiones del territorio: %w", err)
	}
	defer filas.Close()

	var misiones []model.MisionVisible
	for filas.Next() {
		mision, err := leerMision(filas)
		if err != nil {
			return nil, fmt.Errorf("leer misión: %w", err)
		}
		misiones = append(misiones, mision)
	}
	return misiones, filas.Err()
}

// EsMisionVisible dice si una misión se ofrece al alumno según la política de visibilidad.
//
// Parámetros: ctx; misionID. Devuelve true si es visible (false también si no existe).
// Errores: fallo de la base.
// Existe para que la ficha de una misión oculta responda «no encontrada» aunque se conozca su id.
func (r *ContenidoPG) EsMisionVisible(ctx context.Context, misionID string) (bool, error) {
	sql := `SELECT EXISTS (SELECT 1 FROM mision m WHERE m.id::text = $1 AND ` + r.visibilidad.MisionVisible() + `)`

	var visible bool
	if err := r.bd.consultor(ctx).QueryRow(ctx, sql, misionID).Scan(&visible); err != nil {
		return false, fmt.Errorf("comprobar si la misión %s es visible: %w", misionID, err)
	}
	return visible, nil
}

// Mision devuelve una misión por su id.
//
// Parámetros: ctx; misionID; estudianteID. Devuelve la misión.
// Errores: model.ErrNoEncontrado si no existe; fallo de la base.
func (r *ContenidoPG) Mision(ctx context.Context, misionID, estudianteID string) (model.MisionVisible, error) {
	sql := r.consultaDeMisiones() + ` WHERE m.id::text = $2`

	mision, err := leerMision(r.bd.consultor(ctx).QueryRow(ctx, sql, estudianteID, misionID))
	if err != nil {
		return model.MisionVisible{}, fmt.Errorf("leer misión %s: %w", misionID, traducirSinFilas(err))
	}
	return mision, nil
}

// Paradas devuelve los pasos de una misión con su título público y su competencia.
//
// Parámetros: ctx; misionID. Devuelve las paradas en orden.
// Errores: fallo de la base.
// Existe para dibujar la ruta de la misión. El título es el tipo de decisión del nodo
// (Diagnóstico, Tratamiento...); el objetivo del nodo es privado y no se consulta.
func (r *ContenidoPG) Paradas(ctx context.Context, misionID string) ([]model.ParadaDeMision, error) {
	const sql = `
		SELECT p.id, p.orden, tipo.etiqueta, p.pregunta_id,
		       COALESCE(competencia.codigo, ''), COALESCE(competencia.titulo, '')
		  FROM posicion p
		  JOIN pregunta pr ON pr.id = p.pregunta_id
		  JOIN nodo n ON n.id = pr.nodo_id
		  JOIN catalogo tipo ON tipo.codigo = n.tipo_decision
		  LEFT JOIN vinculo_recurso vinculo ON vinculo.pregunta_id = p.pregunta_id AND vinculo.rol = 'Principal'
		  LEFT JOIN recurso competencia ON competencia.id = vinculo.recurso_id AND competencia.tipo = 'Competencia'
		 WHERE p.mision_id::text = $1
		 ORDER BY p.orden`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, misionID)
	if err != nil {
		return nil, fmt.Errorf("listar paradas: %w", err)
	}
	defer filas.Close()

	var paradas []model.ParadaDeMision
	for filas.Next() {
		var p model.ParadaDeMision
		if err := filas.Scan(&p.PosicionID, &p.Orden, &p.Titulo, &p.PreguntaID, &p.CompetenciaCodigo, &p.CompetenciaNombre); err != nil {
			return nil, fmt.Errorf("leer parada: %w", err)
		}
		paradas = append(paradas, p)
	}
	return paradas, filas.Err()
}

// Pregunta devuelve el enunciado y los datos de la variante que se va a mostrar.
//
// Parámetros: ctx; varianteID. Devuelve la pregunta visible.
// Errores: model.ErrNoEncontrado si la variante no existe; fallo de la base.
// Existe para armar una parada. No trae la explicación ni la retroalimentación: esas solo
// salen con Resolucion.
func (r *ContenidoPG) Pregunta(ctx context.Context, varianteID string) (model.PreguntaVisible, error) {
	const sql = `
		SELECT p.id, p.enunciado, p.formato, v.id, v.nombre, v.pide_confianza, v.permite_no_se, v.tiempo_estimado_s
		  FROM variante v
		  JOIN pregunta p ON p.id = v.pregunta_id
		 WHERE v.id::text = $1`

	var p model.PreguntaVisible
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, varianteID).Scan(&p.PreguntaID, &p.Enunciado, &p.Formato,
		&p.VarianteID, &p.VarianteNombre, &p.PideConfianza, &p.PermiteNoSe, &p.TiempoEstimadoS)
	if err != nil {
		return model.PreguntaVisible{}, fmt.Errorf("leer pregunta de la variante: %w", traducirSinFilas(err))
	}
	return p, nil
}

// Opciones devuelve las alternativas de una pregunta, sin decir cuál es la correcta.
//
// Parámetros: ctx; preguntaID. Devuelve las opciones en su orden visible.
// Errores: fallo de la base.
// Existe para mostrar la pregunta. Fíjate en el SELECT: es_correcta no está.
func (r *ContenidoPG) Opciones(ctx context.Context, preguntaID string) ([]model.OpcionVisible, error) {
	const sql = `SELECT id, orden, texto FROM opcion WHERE pregunta_id::text = $1 ORDER BY orden`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, preguntaID)
	if err != nil {
		return nil, fmt.Errorf("listar opciones: %w", err)
	}
	defer filas.Close()

	var opciones []model.OpcionVisible
	for filas.Next() {
		var o model.OpcionVisible
		if err := filas.Scan(&o.ID, &o.Orden, &o.Texto); err != nil {
			return nil, fmt.Errorf("leer opción: %w", err)
		}
		opciones = append(opciones, o)
	}
	return opciones, filas.Err()
}

// DatosAutorizados devuelve lo que una variante puede mostrar del paciente.
//
// Parámetros: ctx; varianteID. Devuelve los datos en su orden visual.
// Errores: fallo de la base.
// Existe porque aquí se cumple, en el servidor, la regla clave del flujo de una misión
// (fase 2): «el servidor filtra los datos antes de enviarlos». El WHERE aplica tres filtros:
//
//  1. la lista blanca: solo las filas de variante_dato de ESTA variante;
//  2. el corte: un evento solo pasa si es del mismo caso y su orden_clinico <= corte del nodo
//     (aunque el importador ya lo validó, se vuelve a filtrar: defensa en profundidad);
//  3. «Prohibido prevalece»: se quita lo que una regla_dato de la pregunta prohíbe.
func (r *ContenidoPG) DatosAutorizados(ctx context.Context, varianteID string) ([]model.DatoAutorizado, error) {
	const sql = `
		SELECT vd.tipo_dato, vd.campo_caso, vd.funcion, vd.orden_visual,
		       tipo.etiqueta, momento.etiqueta, e.orden_clinico, e.dato, e.valor_numero, e.valor_texto, e.unidad,
		       e.ref_inferior, e.ref_superior, e.referencia_texto, e.presencia, e.via, e.frecuencia, e.duracion
		  FROM variante_dato vd
		  JOIN variante v ON v.id = vd.variante_id
		  JOIN pregunta p ON p.id = v.pregunta_id
		  JOIN nodo n ON n.id = p.nodo_id
		  LEFT JOIN evento e ON e.id = vd.evento_id
		  LEFT JOIN catalogo tipo ON tipo.codigo = e.tipo_evento
		  LEFT JOIN catalogo momento ON momento.codigo = e.momento_clinico
		 WHERE vd.variante_id::text = $1
		   AND (vd.tipo_dato = 'Campo caso' OR (e.caso_id = n.caso_id AND e.orden_clinico <= n.corte))
		   AND NOT EXISTS (
		       SELECT 1 FROM regla_dato prohibido
		        WHERE prohibido.pregunta_id = p.id AND prohibido.permiso = 'Prohibido'
		          AND (prohibido.evento_id = vd.evento_id OR prohibido.campo_caso = vd.campo_caso))
		 ORDER BY vd.orden_visual`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, varianteID)
	if err != nil {
		return nil, fmt.Errorf("leer los datos autorizados de la variante: %w", err)
	}
	defer filas.Close()

	var datos []model.DatoAutorizado
	for filas.Next() {
		var d model.DatoAutorizado
		if err := filas.Scan(&d.TipoDato, &d.CampoCaso, &d.Funcion, &d.OrdenVisual, &d.TipoEvento, &d.MomentoClinico,
			&d.OrdenClinico, &d.Dato, &d.ValorNumero, &d.ValorTexto, &d.Unidad, &d.RefInferior, &d.RefSuperior,
			&d.ReferenciaTexto, &d.Presencia, &d.Via, &d.Frecuencia, &d.Duracion); err != nil {
			return nil, fmt.Errorf("leer dato autorizado: %w", err)
		}
		datos = append(datos, d)
	}
	return datos, filas.Err()
}

// CasoDeVariante devuelve los campos estables del caso al que pertenece una variante.
//
// Parámetros: ctx; varianteID. Devuelve los nueve campos que una variante puede autorizar.
// Errores: model.ErrNoEncontrado; fallo de la base.
// Existe para dar valor a las filas «Campo caso» de la lista blanca. Trae solo los campos
// autorizables: titulo_interno, tema y notas no se consultan.
func (r *ContenidoPG) CasoDeVariante(ctx context.Context, varianteID string) (model.CasoVisible, error) {
	const sql = `
		SELECT c.alias_paciente, c.edad, c.estado_edad, c.unidad_edad, c.sexo, c.motivo_consulta, c.historia_actual,
		       c.antecedentes, c.alergias, c.contexto_asistencial, c.contexto_geografico
		  FROM variante v
		  JOIN pregunta p ON p.id = v.pregunta_id
		  JOIN nodo n ON n.id = p.nodo_id
		  JOIN caso c ON c.id = n.caso_id
		 WHERE v.id::text = $1`

	var c model.CasoVisible
	err := r.bd.consultor(ctx).QueryRow(ctx, sql, varianteID).Scan(&c.AliasPaciente, &c.Edad, &c.EstadoEdad,
		&c.UnidadEdad, &c.Sexo, &c.MotivoConsulta, &c.HistoriaActual, &c.Antecedentes, &c.Alergias,
		&c.ContextoAsistencial, &c.ContextoGeografico)
	if err != nil {
		return model.CasoVisible{}, fmt.Errorf("leer el caso de la variante: %w", traducirSinFilas(err))
	}
	return c, nil
}

// Resolucion devuelve la corrección de una pregunta: qué opción era la correcta y por qué.
//
// Parámetros: ctx; preguntaID. Devuelve la explicación y las opciones resueltas.
// Errores: model.ErrNoEncontrado; fallo de la base.
// Existe para la retroalimentación. ES LA ÚNICA consulta que lee es_correcta y las
// explicaciones: el servicio solo la llama cuando el alumno ya respondió y la política de
// feedback de la misión lo permite.
func (r *ContenidoPG) Resolucion(ctx context.Context, preguntaID string) (model.PreguntaResuelta, error) {
	const pregunta = `SELECT explicacion, retroalimentacion FROM pregunta WHERE id::text = $1`
	const opciones = `
		SELECT o.id, o.orden, o.texto, o.es_correcta, o.explicacion, error.codigo, error.titulo
		  FROM opcion o
		  LEFT JOIN recurso error ON error.id = o.error_principal_id
		 WHERE o.pregunta_id::text = $1
		 ORDER BY o.orden`

	var resuelta model.PreguntaResuelta
	if err := r.bd.consultor(ctx).QueryRow(ctx, pregunta, preguntaID).Scan(&resuelta.Explicacion, &resuelta.Retroalimentacion); err != nil {
		return model.PreguntaResuelta{}, fmt.Errorf("leer la explicación de la pregunta: %w", traducirSinFilas(err))
	}

	filas, err := r.bd.consultor(ctx).Query(ctx, opciones, preguntaID)
	if err != nil {
		return model.PreguntaResuelta{}, fmt.Errorf("leer las opciones resueltas: %w", err)
	}
	defer filas.Close()
	for filas.Next() {
		var o model.OpcionResuelta
		if err := filas.Scan(&o.ID, &o.Orden, &o.Texto, &o.EsCorrecta, &o.Explicacion, &o.ErrorCodigo, &o.ErrorTitulo); err != nil {
			return model.PreguntaResuelta{}, fmt.Errorf("leer opción resuelta: %w", err)
		}
		resuelta.Opciones = append(resuelta.Opciones, o)
	}
	if err := filas.Err(); err != nil {
		return model.PreguntaResuelta{}, err
	}

	// Perlas «Tras error» de uso automático: ligadas (como destino) al error probable de la opción.
	// Se compara por código lógico del error porque el vínculo y la opción pueden apuntar a
	// revisiones distintas del mismo error. DISTINCT ON deja una perla por opción.
	const perlas = `
		SELECT DISTINCT ON (o.id) o.id, perla.codigo, perla.titulo, perla.contenido, perla.estado_editorial
		  FROM opcion o
		  JOIN recurso error ON error.id IN (o.error_principal_id, o.error_secundario_id)
		  JOIN vinculo_recurso v ON v.momento_uso = 'Tras error' AND v.uso_automatico
		  JOIN recurso destino ON destino.id = v.recurso_destino_id AND destino.codigo = error.codigo
		  JOIN recurso perla ON perla.id = v.recurso_id AND perla.tipo = 'Perla' AND perla.estado_editorial <> 'Retirado'
		 WHERE o.pregunta_id::text = $1
		 ORDER BY o.id, perla.codigo, perla.version DESC`
	filasPerlas, err := r.bd.consultor(ctx).Query(ctx, perlas, preguntaID)
	if err != nil {
		return model.PreguntaResuelta{}, fmt.Errorf("leer las perlas «tras error»: %w", err)
	}
	defer filasPerlas.Close()
	for filasPerlas.Next() {
		var opcionID string
		var perla model.PerlaClinica
		if err := filasPerlas.Scan(&opcionID, &perla.Codigo, &perla.Titulo, &perla.Contenido, &perla.EstadoEditorial); err != nil {
			return model.PreguntaResuelta{}, fmt.Errorf("leer perla «tras error»: %w", err)
		}
		for i := range resuelta.Opciones {
			if resuelta.Opciones[i].ID == opcionID {
				copia := perla
				resuelta.Opciones[i].PerlaTrasError = &copia
			}
		}
	}
	return resuelta, filasPerlas.Err()
}

// OrigenDePregunta devuelve de dónde viene una pregunta tipo examen.
//
// Parámetros: ctx; preguntaID.
// Devuelve la fuente (pregunta.fuente) y el alias del paciente del caso de la pregunta de origen
// (pregunta.origen_codigo, en su última versión). Cualquiera de los dos puede venir vacío.
// Errores: model.ErrNoEncontrado si la pregunta no existe; fallo de la base.
// Existe para decirle al alumno, en la parada de refuerzo, de dónde sale la pregunta (D-49).
func (r *ContenidoPG) OrigenDePregunta(ctx context.Context, preguntaID string) (model.OrigenDePregunta, error) {
	const sql = `
		SELECT NULLIF(btrim(p.fuente), ''),
		       (SELECT c.alias_paciente
		          FROM pregunta origen
		          JOIN nodo n ON n.id = origen.nodo_id
		          JOIN caso c ON c.id = n.caso_id
		         WHERE origen.codigo = p.origen_codigo
		         ORDER BY origen.version DESC LIMIT 1)
		  FROM pregunta p
		 WHERE p.id::text = $1`

	var origen model.OrigenDePregunta
	if err := r.bd.consultor(ctx).QueryRow(ctx, sql, preguntaID).Scan(&origen.Fuente, &origen.PacienteAlias); err != nil {
		return model.OrigenDePregunta{}, fmt.Errorf("leer el origen de la pregunta %s: %w", preguntaID, traducirSinFilas(err))
	}
	return origen, nil
}

// PerlasDeFinDeMision devuelve las perlas que se muestran al terminar una misión.
//
// Parámetros: ctx; misionID.
// Devuelve las perlas vinculadas con momento_uso = «Fin de misión» a CUALQUIER pregunta de la
// misión, sin duplicados (una perla ligada a dos preguntas sale una vez) y ordenadas por código.
// Errores: fallo de la base.
// Existe para la tarjeta «Perla clínica» del resultado. Solo se llama cuando la sesión terminó:
// la API nunca expone perlas antes de responder (D-47).
func (r *ContenidoPG) PerlasDeFinDeMision(ctx context.Context, misionID string) ([]model.PerlaClinica, error) {
	const sql = `
		SELECT DISTINCT ON (perla.codigo) perla.codigo, perla.titulo, perla.contenido, perla.estado_editorial
		  FROM posicion p
		  JOIN vinculo_recurso v ON v.pregunta_id = p.pregunta_id AND v.momento_uso = 'Fin de misión'
		  JOIN recurso perla ON perla.id = v.recurso_id AND perla.tipo = 'Perla' AND perla.estado_editorial <> 'Retirado'
		 WHERE p.mision_id::text = $1
		 ORDER BY perla.codigo, perla.version DESC`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, misionID)
	if err != nil {
		return nil, fmt.Errorf("leer las perlas de fin de misión: %w", err)
	}
	defer filas.Close()
	var perlas []model.PerlaClinica
	for filas.Next() {
		var perla model.PerlaClinica
		if err := filas.Scan(&perla.Codigo, &perla.Titulo, &perla.Contenido, &perla.EstadoEditorial); err != nil {
			return nil, fmt.Errorf("leer perla: %w", err)
		}
		perlas = append(perlas, perla)
	}
	return perlas, filas.Err()
}

// Competencias devuelve las competencias que alguna pregunta evalúa como principal.
//
// Parámetro: ctx. Devuelve una entrada por código lógico, con el título de su última versión.
// Errores: fallo de la base.
// Existe para listar todas las competencias en el progreso, también las que el alumno aún no
// ha practicado. DISTINCT ON (codigo) se queda con una fila por código: la primera según el
// ORDER BY, que pone delante la versión más alta.
func (r *ContenidoPG) Competencias(ctx context.Context) ([]model.Competencia, error) {
	const sql = `
		SELECT DISTINCT ON (competencia.codigo) competencia.codigo, competencia.titulo
		  FROM recurso competencia
		 WHERE competencia.tipo = 'Competencia'
		   AND EXISTS (SELECT 1 FROM vinculo_recurso v
		                 JOIN recurso mismo ON mismo.id = v.recurso_id
		                WHERE mismo.codigo = competencia.codigo AND v.rol = 'Principal' AND v.pregunta_id IS NOT NULL)
		 ORDER BY competencia.codigo, competencia.version DESC`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("listar competencias: %w", err)
	}
	defer filas.Close()

	var competencias []model.Competencia
	for filas.Next() {
		var c model.Competencia
		if err := filas.Scan(&c.Codigo, &c.Nombre); err != nil {
			return nil, fmt.Errorf("leer competencia: %w", err)
		}
		competencias = append(competencias, c)
	}
	return competencias, filas.Err()
}

// Historial devuelve las respuestas del alumno, de la más antigua a la más reciente.
//
// Parámetros: ctx; estudianteID; sesionID (vacío = todas las sesiones).
// Devuelve una fila por intento respondido.
// Errores: fallo de la base.
// Existe para el progreso y para el resultado de una sesión. La consulta interna numera las
// respuestas calificadas de cada competencia (row_number) sobre TODO el historial; el filtro
// por sesión va fuera para no alterar esa numeración.
func (r *ContenidoPG) Historial(ctx context.Context, estudianteID, sesionID string) ([]model.IntentoDelHistorial, error) {
	const sql = `
		SELECT * FROM (
		    SELECT s.id::text AS sesion_id, m.id, m.titulo_publico, c.alias_paciente, c.edad, c.unidad_edad,
		           CASE WHEN c.sexo IN ('Femenino', 'Masculino', 'Intersexual') THEN c.sexo END,
		           s.estado = 'Finalizada', COALESCE(p.id::text, ''),
		           COALESCE(p.orden, (SELECT count(*) FROM posicion todas WHERE todas.mision_id = m.id)::int + i.orden_refuerzo),
		           COALESCE(tipo.etiqueta, 'Refuerzo'),
		           competencia.codigo, i.tipo_respuesta, i.resultado, i.opcion_id, o.texto, i.confianza,
		           GREATEST(0, round(extract(epoch FROM (i.respondido_en - i.mostrado_en))))::int,
		           v.tiempo_estimado_s, i.respondido_en, i.probabilidad_estimada, i.theta_antes, i.theta_despues,
		           CASE WHEN i.theta_despues IS NULL THEN 0
		                ELSE row_number() OVER (
		                         PARTITION BY competencia.codigo, (i.theta_despues IS NOT NULL)
		                         ORDER BY i.respondido_en, i.id)
		           END::int,
		           error.codigo, error.titulo, pr.retroalimentacion,
		           i.pregunta_id::text, i.variante_id::text, i.tipo_parada, competencia.titulo
		      FROM intento i
		      JOIN sesion s ON s.id = i.sesion_id
		      JOIN mision m ON m.id = s.mision_id
		      JOIN caso c ON c.id = m.caso_id
		      LEFT JOIN posicion p ON p.id = i.posicion_id
		      JOIN pregunta pr ON pr.id = i.pregunta_id
		      LEFT JOIN nodo n ON n.id = pr.nodo_id
		      LEFT JOIN catalogo tipo ON tipo.codigo = n.tipo_decision
		      JOIN variante v ON v.id = i.variante_id
		      LEFT JOIN vinculo_recurso vinculo ON vinculo.pregunta_id = i.pregunta_id AND vinculo.rol = 'Principal'
		      LEFT JOIN recurso competencia ON competencia.id = vinculo.recurso_id AND competencia.tipo = 'Competencia'
		      LEFT JOIN opcion o ON o.id = i.opcion_id
		      LEFT JOIN recurso error ON error.id = o.error_principal_id
		     WHERE s.estudiante_id::text = $1 AND i.tipo_respuesta <> 'Pendiente'
		     ORDER BY i.respondido_en, p.orden NULLS LAST, i.orden_refuerzo
		) historial
		WHERE $2 = '' OR historial.sesion_id = $2`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, estudianteID, sesionID)
	if err != nil {
		return nil, fmt.Errorf("leer el historial: %w", err)
	}
	defer filas.Close()

	var historial []model.IntentoDelHistorial
	for filas.Next() {
		var h model.IntentoDelHistorial
		if err := filas.Scan(&h.SesionID, &h.MisionID, &h.MisionTitulo, &h.PacienteAlias, &h.PacienteEdad,
			&h.PacienteUnidadEdad, &h.PacienteSexo, &h.SesionFinalizada, &h.PosicionID, &h.Orden,
			&h.Titulo, &h.CompetenciaCodigo, &h.TipoRespuesta, &h.Resultado, &h.OpcionID, &h.RespuestaTexto,
			&h.Confianza, &h.Segundos, &h.TiempoEstimadoS, &h.RespondidoEn, &h.Probabilidad, &h.ThetaAntes,
			&h.ThetaDespues, &h.NDespues, &h.ErrorCodigo, &h.ErrorTitulo, &h.Retroalimentacion,
			&h.PreguntaID, &h.VarianteID, &h.TipoParada, &h.CompetenciaNombre); err != nil {
			return nil, fmt.Errorf("leer intento del historial: %w", err)
		}
		historial = append(historial, h)
	}
	return historial, filas.Err()
}

// Decisiones devuelve las últimas decisiones del motor, listas para contarle al alumno.
//
// Parámetros: ctx; estudianteID; limite. Devuelve de la más reciente a la más antigua.
// Errores: fallo de la base.
// Existe para la sección «Decisiones del sistema». De las decisiones de variante solo se
// muestran las que fueron una elección de verdad (había más de una candidata).
func (r *ContenidoPG) Decisiones(ctx context.Context, estudianteID string, limite int) ([]model.DecisionVisible, error) {
	const sql = `
		SELECT d.tipo, m.titulo_publico, p.orden, v.nombre, d.motivo, d.probabilidad_estimada, d.fecha
		  FROM decision_adaptativa d
		  JOIN mision m ON m.id = d.mision_elegida_id
		  LEFT JOIN posicion p ON p.id = d.posicion_id
		  LEFT JOIN variante v ON v.id = d.variante_elegida_id
		 WHERE d.estudiante_id::text = $1
		   AND (d.tipo = 'Misión' OR jsonb_array_length(d.detalle -> 'candidatas') > 1)
		 ORDER BY d.fecha DESC, p.orden
		 LIMIT $2`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, estudianteID, limite)
	if err != nil {
		return nil, fmt.Errorf("listar decisiones visibles: %w", err)
	}
	defer filas.Close()

	var decisiones []model.DecisionVisible
	for filas.Next() {
		var d model.DecisionVisible
		if err := filas.Scan(&d.Tipo, &d.MisionTitulo, &d.PosicionOrden, &d.VarianteNombre, &d.Motivo, &d.Probabilidad, &d.Fecha); err != nil {
			return nil, fmt.Errorf("leer decisión visible: %w", err)
		}
		decisiones = append(decisiones, d)
	}
	return decisiones, filas.Err()
}

// Avance devuelve cuántas misiones completó el alumno en cada territorio disponible.
//
// Parámetros: ctx; estudianteID. Devuelve una fila por territorio disponible.
// Errores: fallo de la base.
// Existe para «N de M misiones» del progreso: se cuenta de los datos, nunca a mano. Tanto M
// como N cuentan MISIONES (no casos) y solo las que el alumno ve en la lista del territorio
// (PoliticaDeVisibilidad.MisionVisible): una misión retirada no suma ni al total ni a las completadas.
func (r *ContenidoPG) Avance(ctx context.Context, estudianteID string) ([]model.AvanceDeTerritorio, error) {
	sql := `
		SELECT t.codigo, t.nombre, mu.nombre,
		       (SELECT count(DISTINCT jugada.codigo)
		          FROM sesion s JOIN mision jugada ON jugada.id = s.mision_id
		         WHERE s.estudiante_id::text = $1 AND s.estado = 'Finalizada' AND jugada.territorio_codigo = t.codigo
		           AND EXISTS (SELECT 1 FROM mision m WHERE m.codigo = jugada.codigo AND ` + r.visibilidad.MisionVisible() + `)),
		       (SELECT count(DISTINCT m.codigo) FROM mision m WHERE m.territorio_codigo = t.codigo AND ` + r.visibilidad.MisionVisible() + `)
		  FROM territorio t
		  JOIN mundo mu ON mu.codigo = t.mundo_codigo
		 WHERE t.estado = 'Disponible'
		 ORDER BY mu.orden, t.orden`

	filas, err := r.bd.consultor(ctx).Query(ctx, sql, estudianteID)
	if err != nil {
		return nil, fmt.Errorf("leer el avance por territorio: %w", err)
	}
	defer filas.Close()

	var avance []model.AvanceDeTerritorio
	for filas.Next() {
		var a model.AvanceDeTerritorio
		if err := filas.Scan(&a.TerritorioCodigo, &a.TerritorioNombre, &a.MundoNombre, &a.Completadas, &a.Total); err != nil {
			return nil, fmt.Errorf("leer avance: %w", err)
		}
		avance = append(avance, a)
	}
	return avance, filas.Err()
}
