// Paquete importer · qué hojas y columnas se esperan del banco.
//
// Capa: importación.
// Responsabilidad: la descripción del banco v1.1 que el importador necesita: el nombre de
// cada hoja de datos, su columna clave, las columnas que usa y las que son calculadas.
// Es la traducción a código de la tabla «Hoja → tabla» de la sección 8 del PDF de mapeo.
//
// Si el equipo médico renombra una hoja o una columna, el importador se detiene en el paso 1
// con un mensaje claro (contrato de autoría, regla 1).
package importer

import "oddysmedic/internal/model"

// Nombres de las hojas de datos del banco.
const (
	hojaCatalogos       = "CATALOGOS"
	hojaCasos           = "CASOS_MAESTROS"
	hojaEventos         = "EVENTOS_CLINICOS"
	hojaNodos           = "NODOS_DECISION"
	hojaRecursos        = "RECURSOS"
	hojaPreguntas       = "PREGUNTAS"
	hojaOpciones        = "OPCIONES"
	hojaVariantes       = "VARIANTES"
	hojaVarianteDatos   = "VARIANTE_DATOS"
	hojaReglasDatos     = "REGLAS_DATOS"
	hojaVinculos        = "VINCULOS_RECURSOS"
	hojaCasoEtiquetas   = "CASO_ETIQUETAS"
	hojaMisiones        = "MISIONES"
	hojaMisionPreguntas = "MISION_PREGUNTAS"
	hojaValidacion      = "VALIDACION"
	hojaReglasAdapta    = "REGLAS_ADAPTACION"
)

// Grupos del catálogo que el importador consulta por nombre.
const (
	grupoMundo        = "mundo"
	grupoTerritorio   = "territorio"
	grupoTema         = "tema"
	grupoEtiqueta     = "etiqueta"
	grupoEquivalencia = "equivalencia"
)

// Valores del banco que significan «este campo no se usa aquí».
const (
	valorNoAplica = "No aplica"
	formatoSBA    = "SBA"
)

// definicionDeHoja describe una hoja de datos del banco.
type definicionDeHoja struct {
	// Nombre de la hoja en Excel.
	Nombre string
	// Tabla de la base de datos a la que va (para los conteos del resumen).
	Tabla string
	// Clave es la columna que identifica cada fila.
	Clave string
	// Columnas que el importador necesita. Si falta alguna, se detiene.
	Columnas []string
	// Calculadas son columnas con fórmula: no se importan y no cuentan para decidir si una
	// fila tiene datos (decisión D12 del PDF).
	Calculadas []string
}

// esCalculada dice si una columna de la hoja se llena con una fórmula.
//
// Parámetro: columna. Devuelve true si está en la lista de calculadas.
func (d definicionDeHoja) esCalculada(columna string) bool {
	for _, calculada := range d.Calculadas {
		if calculada == columna {
			return true
		}
	}
	return false
}

// hojasDelBanco es la lista de hojas de datos, en el orden de carga del PDF.
//
// SESIONES, INTENTOS, EVIDENCIA y DECISIONES_ADAPTATIVAS no están: las genera la plataforma
// (docs/DECISIONES.md, D-18). CAMBIOS_CONTENIDO y REVALIDACION son de la fase 2.
var hojasDelBanco = []definicionDeHoja{
	{
		Nombre: hojaCatalogos, Tabla: "catalogo", Clave: "codigo",
		Columnas:   []string{"codigo", "grupo", "etiqueta", "padre", "definicion", "activo"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaCasos, Tabla: model.TablaCaso, Clave: "caso_rev",
		Columnas: []string{"caso_rev", "id_caso", "version", "titulo_interno", "alias_paciente", "edad",
			"estado_edad", "unidad_edad", "sexo", "motivo_consulta", "historia_actual", "antecedentes",
			"alergias", "contexto_asistencial", "contexto_geografico", "idioma", "tema_principal", "origen",
			"autor", "notas_editoriales", "fuente_opcional", "estado_editorial", "es_demo",
			"fecha_creacion", "ultima_modificacion"},
		Calculadas: []string{"requiere_revalidacion", "control_excel"},
	},
	{
		Nombre: hojaEventos, Tabla: "evento", Clave: "evento_id",
		Columnas: []string{"evento_id", "caso_rev", "orden_clinico", "momento_clinico", "minuto_relativo",
			"tipo_evento", "dato", "estado_dato", "valor_numero", "valor_texto", "unidad", "referencia_texto",
			"rol_problema", "evento_relacionado", "via", "frecuencia", "duracion", "nota_editorial",
			"ref_inferior", "ref_superior", "interpretacion_dato", "presencia"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaNodos, Tabla: "nodo", Clave: "nodo_id",
		Columnas:   []string{"nodo_id", "caso_rev", "tipo_decision", "objetivo", "orden_corte", "grupo_equivalencia"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaRecursos, Tabla: model.TablaRecurso, Clave: "recurso_rev",
		Columnas: []string{"recurso_rev", "id_recurso", "version", "tipo", "titulo", "contenido", "gravedad",
			"fuente_opcional", "estado_editorial", "es_demo"},
		Calculadas: []string{"requiere_revalidacion", "control_excel"},
	},
	{
		Nombre: hojaPreguntas, Tabla: model.TablaPregunta, Clave: "pregunta_rev",
		Columnas: []string{"pregunta_rev", "id_pregunta", "version", "nodo_id", "enunciado", "formato",
			"explicacion", "retroalimentacion", "fuente_opcional", "estado_editorial", "es_demo", "modo_datos",
			"fecha_creacion", "ultima_modificacion", "responsable_pregunta"},
		Calculadas: []string{"responsable_efectivo", "requiere_revalidacion", "control_excel"},
	},
	{
		Nombre: hojaOpciones, Tabla: "opcion", Clave: "opcion_id",
		Columnas: []string{"opcion_id", "pregunta_rev", "orden", "texto", "es_correcta", "explicacion",
			"error_principal", "error_secundario"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaVariantes, Tabla: model.TablaVariante, Clave: "variante_rev",
		Columnas: []string{"variante_rev", "id_variante", "version", "pregunta_rev", "nombre",
			"dificultad_estimada", "tiempo_estimado_s", "solicitar_seguridad", "permite_no_se",
			"estado_editorial", "es_demo"},
		Calculadas: []string{"requiere_revalidacion", "control_excel"},
	},
	{
		Nombre: hojaVarianteDatos, Tabla: "variante_dato", Clave: "variante_dato_id",
		Columnas: []string{"variante_dato_id", "variante_rev", "tipo_dato", "campo_caso", "evento_id",
			"funcion", "orden_visual"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaReglasDatos, Tabla: "regla_dato", Clave: "regla_dato_id",
		Columnas: []string{"regla_dato_id", "pregunta_rev", "tipo_dato", "campo_caso", "evento_id",
			"permiso", "motivo"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaVinculos, Tabla: "vinculo_recurso", Clave: "vinculo_id",
		Columnas: []string{"vinculo_id", "recurso_rev", "rol", "pregunta_rev", "nodo_id", "caso_rev", "tema",
			"recurso_destino", "momento_uso", "uso_automatico"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaCasoEtiquetas, Tabla: "caso_etiqueta", Clave: "caso_etiqueta_id",
		Columnas:   []string{"caso_etiqueta_id", "caso_rev", "etiqueta"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaMisiones, Tabla: model.TablaMision, Clave: "mision_rev",
		Columnas: []string{"mision_rev", "id_mision", "version", "territorio", "caso_rev", "titulo_publico",
			"objetivo", "entrada_orden", "salida_orden", "nivel_progresion", "feedback_aprendizaje",
			"estado_editorial", "es_demo", "tiempo_lectura_inicial_s", "tiempo_transiciones_s"},
		// tiempo_estimado_s de la misión es calculado: no se importa (PDF, sección 8).
		Calculadas: []string{"tiempo_estimado_s", "requiere_revalidacion", "control_excel"},
	},
	{
		Nombre: hojaMisionPreguntas, Tabla: "posicion_variante", Clave: "mision_item_id",
		// pregunta_rev es calculada, pero se pide porque el importador la compara con la que
		// deriva él mismo, para detectar fórmulas rotas (decisión D12).
		Columnas:   []string{"mision_item_id", "mision_rev", "puesto", "variante_rev", "por_defecto", "pregunta_rev"},
		Calculadas: []string{"slot_clave", "pregunta_rev", "tiempo_variante_s", "aporte_tiempo_s", "control_excel"},
	},
	{
		Nombre: hojaValidacion, Tabla: "validacion", Clave: "validacion_id",
		Columnas: []string{"validacion_id", "tipo_objeto", "objeto_rev", "revisor_id", "especialidad_revisor",
			"fecha", "decision", "alcance", "observaciones", "es_simulada"},
		Calculadas: []string{"control_excel"},
	},
	{
		Nombre: hojaReglasAdapta, Tabla: "regla_adaptacion", Clave: "regla_rev",
		Columnas: []string{"regla_rev", "id_regla", "version", "prioridad", "disparador", "condicion",
			"accion", "parametros", "habilitada", "version_motor"},
		Calculadas: []string{"control_excel"},
	},
}

// hojaVersionada describe una hoja cuyas filas son revisiones (clave + id lógico + versión).
type hojaVersionada struct {
	Hoja     string // nombre de la hoja
	Objeto   string // cómo se llama una fila en un mensaje: «el caso», «la pregunta»
	IDLogico string // columna con la identidad lógica (id_caso)
	Tipo     string // valor de VALIDACION.tipo_objeto para esta hoja
}

// hojasVersionadas son las cinco hojas de las tablas versionadas del DER.
var hojasVersionadas = []hojaVersionada{
	{Hoja: hojaCasos, Objeto: "el caso", IDLogico: "id_caso", Tipo: model.ObjetoCaso},
	{Hoja: hojaRecursos, Objeto: "el recurso", IDLogico: "id_recurso", Tipo: model.ObjetoRecurso},
	{Hoja: hojaPreguntas, Objeto: "la pregunta", IDLogico: "id_pregunta", Tipo: model.ObjetoPregunta},
	{Hoja: hojaVariantes, Objeto: "la variante", IDLogico: "id_variante", Tipo: model.ObjetoVariante},
	{Hoja: hojaMisiones, Objeto: "la misión", IDLogico: "id_mision", Tipo: model.ObjetoMision},
}

// camposDelCasoVisibles son los campos estables del caso que una variante puede mostrar.
// Es la misma lista del CHECK variante_dato_campo_permitido de la base.
var camposDelCasoVisibles = map[string]bool{
	"alias_paciente": true, "edad": true, "sexo": true, "motivo_consulta": true, "historia_actual": true,
	"antecedentes": true, "alergias": true, "contexto_asistencial": true, "contexto_geografico": true,
}

// camposDelCasoPrivados son columnas del caso que nunca pueden mostrarse al alumno (D13).
var camposDelCasoPrivados = map[string]bool{
	"titulo_interno": true, "tema_principal": true, "tema_codigo": true, "notas_editoriales": true,
	"origen": true, "autor": true, "fuente_opcional": true, "fuente": true,
}

// iconosDeTerritorio asigna el icono de cada territorio conocido. El Excel no lo trae:
// «icono lo pone el equipo técnico» (PDF, sección 8). Un territorio que no esté aquí queda
// sin icono y el front le pone uno genérico.
var iconosDeTerritorio = map[string]string{
	"TER-ENDO":  "tiroides",
	"TER-CARD":  "corazon",
	"TER-INFE":  "microbio",
	"TER-NEFR":  "rinon",
	"TER-ESTAB": "sirena",
}
