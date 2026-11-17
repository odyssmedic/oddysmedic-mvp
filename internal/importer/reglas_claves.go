// Paquete importer · reglas de claves, referencias y formato.
//
// Capa: importación.
// Responsabilidad: las comprobaciones que valen para todas las hojas:
//
//	FORMATO      un número es un número, una fecha es una fecha, un Sí/No es Sí o No
//	OBLIGATORIO  no falta ningún dato que la base exige
//	K01          claves no vacías ni duplicadas; id lógico + versión únicos
//	K02          toda referencia existe; los valores de lista salen de la lista
//	K25          catálogos: códigos únicos; todo territorio tiene un mundo padre
//
// Casi todo aquí es «data-driven»: las reglas están escritas una vez y lo que cambia son las
// tablas de más abajo, que dicen a qué hojas y columnas se aplican.
package importer

import (
	"strings"

	"oddysmedic/internal/model"
)

// sinMinimo indica que una columna numérica no tiene un valor mínimo.
const sinMinimo = -1 << 31

// columnaEntera es una columna que debe contener un número entero.
type columnaEntera struct {
	nombre string
	minimo int // el valor más bajo permitido, o sinMinimo
}

// columnasEnteras lista, por hoja, las columnas enteras y su mínimo (los ≥ del DER).
var columnasEnteras = map[string][]columnaEntera{
	hojaCasos:         {{"version", 1}},
	hojaEventos:       {{"orden_clinico", 0}},
	hojaNodos:         {{"orden_corte", 0}},
	hojaRecursos:      {{"version", 1}},
	hojaPreguntas:     {{"version", 1}},
	hojaOpciones:      {{"orden", sinMinimo}},
	hojaVariantes:     {{"version", 1}, {"tiempo_estimado_s", 1}},
	hojaVarianteDatos: {{"orden_visual", sinMinimo}},
	hojaMisiones: {{"version", 1}, {"entrada_orden", 0}, {"salida_orden", 0}, {"nivel_progresion", 1},
		{"tiempo_lectura_inicial_s", 0}, {"tiempo_transiciones_s", 0}},
	hojaMisionPreguntas: {{"puesto", 1}},
	hojaReglasAdapta:    {{"version", 1}, {"prioridad", sinMinimo}},
}

// columnasDecimales lista las columnas que admiten decimales.
var columnasDecimales = map[string][]string{
	hojaCasos:   {"edad"},
	hojaEventos: {"minuto_relativo", "valor_numero", "ref_inferior", "ref_superior"},
}

// columnasDeFecha lista las columnas que deben ser una fecha.
var columnasDeFecha = map[string][]string{
	hojaCasos:      {"fecha_creacion", "ultima_modificacion"},
	hojaPreguntas:  {"fecha_creacion", "ultima_modificacion"},
	hojaValidacion: {"fecha"},
}

// columnasSiNo lista las columnas que solo admiten «Sí» o «No».
var columnasSiNo = map[string][]string{
	hojaCatalogos:       {"activo"},
	hojaCasos:           {"es_demo"},
	hojaRecursos:        {"es_demo"},
	hojaPreguntas:       {"es_demo"},
	hojaOpciones:        {"es_correcta"},
	hojaVariantes:       {"solicitar_seguridad", "permite_no_se", "es_demo"},
	hojaVinculos:        {"uso_automatico"},
	hojaMisiones:        {"es_demo"},
	hojaMisionPreguntas: {"por_defecto"},
	hojaValidacion:      {"es_simulada"},
	hojaReglasAdapta:    {"habilitada"},
}

// columnasObligatorias lista las columnas que no pueden quedar vacías (los «no nulo» del DER).
var columnasObligatorias = map[string][]string{
	hojaCatalogos: {"grupo", "etiqueta", "activo"},
	hojaCasos: {"id_caso", "version", "titulo_interno", "estado_edad", "sexo", "motivo_consulta",
		"historia_actual", "antecedentes", "alergias", "contexto_asistencial", "contexto_geografico",
		"idioma", "tema_principal", "estado_editorial", "es_demo"},
	hojaEventos:  {"caso_rev", "orden_clinico", "momento_clinico", "tipo_evento", "dato", "estado_dato"},
	hojaNodos:    {"caso_rev", "tipo_decision", "objetivo", "orden_corte"},
	hojaRecursos: {"id_recurso", "version", "tipo", "titulo", "contenido", "estado_editorial", "es_demo"},
	hojaPreguntas: {"id_pregunta", "version", "nodo_id", "enunciado", "formato", "explicacion",
		"estado_editorial", "es_demo", "modo_datos"},
	hojaOpciones: {"pregunta_rev", "orden", "texto", "es_correcta"},
	hojaVariantes: {"id_variante", "version", "pregunta_rev", "nombre", "dificultad_estimada",
		"solicitar_seguridad", "permite_no_se", "estado_editorial", "es_demo"},
	hojaVarianteDatos: {"variante_rev", "tipo_dato", "funcion", "orden_visual"},
	hojaReglasDatos:   {"pregunta_rev", "tipo_dato", "permiso"},
	hojaVinculos:      {"recurso_rev", "rol", "uso_automatico"},
	hojaCasoEtiquetas: {"caso_rev", "etiqueta"},
	hojaMisiones: {"id_mision", "version", "territorio", "caso_rev", "titulo_publico", "entrada_orden",
		"salida_orden", "nivel_progresion", "feedback_aprendizaje", "estado_editorial", "es_demo"},
	hojaMisionPreguntas: {"mision_rev", "puesto", "variante_rev", "por_defecto"},
	hojaValidacion: {"tipo_objeto", "objeto_rev", "revisor_id", "especialidad_revisor", "fecha", "decision",
		"alcance", "observaciones", "es_simulada"},
	hojaReglasAdapta: {"id_regla", "version", "prioridad", "disparador", "condicion", "accion", "habilitada",
		"version_motor"},
}

// referencia dice que una columna de una hoja apunta a la clave de otra hoja.
type referencia struct {
	hoja, columna, destino string
}

// referenciasEntreHojas son las claves foráneas ordinarias del banco (hoja MAPA_RELACIONES).
var referenciasEntreHojas = []referencia{
	{hojaEventos, "caso_rev", hojaCasos},
	{hojaEventos, "evento_relacionado", hojaEventos},
	{hojaNodos, "caso_rev", hojaCasos},
	{hojaPreguntas, "nodo_id", hojaNodos},
	{hojaOpciones, "pregunta_rev", hojaPreguntas},
	{hojaOpciones, "error_principal", hojaRecursos},
	{hojaOpciones, "error_secundario", hojaRecursos},
	{hojaVariantes, "pregunta_rev", hojaPreguntas},
	{hojaVarianteDatos, "variante_rev", hojaVariantes},
	{hojaVarianteDatos, "evento_id", hojaEventos},
	{hojaReglasDatos, "pregunta_rev", hojaPreguntas},
	{hojaReglasDatos, "evento_id", hojaEventos},
	{hojaVinculos, "recurso_rev", hojaRecursos},
	{hojaVinculos, "pregunta_rev", hojaPreguntas},
	{hojaVinculos, "nodo_id", hojaNodos},
	{hojaVinculos, "caso_rev", hojaCasos},
	{hojaVinculos, "recurso_destino", hojaRecursos},
	{hojaCasoEtiquetas, "caso_rev", hojaCasos},
	{hojaMisiones, "caso_rev", hojaCasos},
	{hojaMisionPreguntas, "mision_rev", hojaMisiones},
	{hojaMisionPreguntas, "variante_rev", hojaVariantes},
}

// lista dice que una columna solo admite ciertos valores.
type lista struct {
	hoja, columna string
	// grupo del catálogo de donde salen los valores, cuando la lista la edita el equipo médico.
	grupo string
	// fijos son los valores permitidos cuando la lista es técnica y está fija en la base
	// (un CHECK). Si no es nil, manda sobre el grupo.
	fijos []string
}

var (
	estadosEditoriales = []string{model.EditorialBorrador, model.EditorialListoParaRevision,
		model.EditorialObservado, model.EditorialValidado, model.EditorialRetirado}
	estadosDeDato = []string{"Definido", "No aplica", "Pendiente", "No definido"}
	tiposDeDato   = []string{model.DatoCampoCaso, model.DatoEvento}
)

// listasDeValores son las columnas con desplegable. Las que llevan `fijos` coinciden con un
// CHECK de la base: se validan aquí para dar un mensaje claro en vez de un error de PostgreSQL.
var listasDeValores = []lista{
	{hoja: hojaCasos, columna: "estado_edad", fijos: estadosDeDato},
	{hoja: hojaCasos, columna: "unidad_edad", fijos: []string{"Años", "Meses", "Días"}},
	{hoja: hojaCasos, columna: "sexo", fijos: []string{"Femenino", "Masculino", "Intersexual", "No definido", "Pendiente", "No aplica"}},
	{hoja: hojaCasos, columna: "idioma", fijos: []string{"es", "en", "pt"}},
	{hoja: hojaCasos, columna: "estado_editorial", fijos: estadosEditoriales},
	{hoja: hojaEventos, columna: "momento_clinico", grupo: "momento_clinico"},
	{hoja: hojaEventos, columna: "tipo_evento", grupo: "tipo_evento"},
	{hoja: hojaEventos, columna: "estado_dato", fijos: estadosDeDato},
	{hoja: hojaEventos, columna: "rol_problema", fijos: []string{"Principal", "Secundario", "Diferencial"}},
	{hoja: hojaEventos, columna: "via", grupo: "via"},
	{hoja: hojaEventos, columna: "interpretacion_dato", grupo: "interpretacion_dato"},
	{hoja: hojaEventos, columna: "presencia", fijos: []string{"Presente", "Ausente", valorNoAplica}},
	{hoja: hojaNodos, columna: "tipo_decision", grupo: "tipo_decision"},
	{hoja: hojaRecursos, columna: "tipo", fijos: []string{model.RecursoCompetencia, model.RecursoError,
		model.RecursoPrerrequisito, model.RecursoPerla, model.RecursoFAQ}},
	{hoja: hojaRecursos, columna: "gravedad", fijos: []string{valorNoAplica, "Habitual", "Crítico potencial"}},
	{hoja: hojaRecursos, columna: "estado_editorial", fijos: estadosEditoriales},
	{hoja: hojaPreguntas, columna: "formato", fijos: []string{formatoSBA}},
	{hoja: hojaPreguntas, columna: "estado_editorial", fijos: estadosEditoriales},
	{hoja: hojaPreguntas, columna: "modo_datos", fijos: []string{"Manual cerrada", "Reglas avanzadas"}},
	{hoja: hojaVariantes, columna: "dificultad_estimada", fijos: []string{"Básica", "Intermedia", "Avanzada"}},
	{hoja: hojaVariantes, columna: "estado_editorial", fijos: estadosEditoriales},
	{hoja: hojaVarianteDatos, columna: "tipo_dato", fijos: tiposDeDato},
	{hoja: hojaVarianteDatos, columna: "funcion", fijos: []string{"Esencial", "Complementario"}},
	{hoja: hojaReglasDatos, columna: "tipo_dato", fijos: tiposDeDato},
	{hoja: hojaReglasDatos, columna: "permiso", fijos: []string{model.PermisoObligatorio, model.PermisoPermitido, model.PermisoProhibido}},
	{hoja: hojaVinculos, columna: "rol", fijos: []string{model.RolPrincipal, model.RolSecundaria, model.RolPrerrequisito, model.RolApoyo}},
	{hoja: hojaVinculos, columna: "momento_uso", fijos: []string{"Tras acierto", "Tras error", "Fin de misión",
		"Refuerzo", "Disponible para IA", "Bajo solicitud", valorNoAplica}},
	{hoja: hojaMisiones, columna: "feedback_aprendizaje", fijos: []string{model.FeedbackTrasConfirmar, model.FeedbackAlFinalizar}},
	{hoja: hojaMisiones, columna: "estado_editorial", fijos: estadosEditoriales},
	{hoja: hojaValidacion, columna: "tipo_objeto", fijos: []string{model.ObjetoCaso, model.ObjetoPregunta,
		model.ObjetoVariante, model.ObjetoMision, model.ObjetoRecurso}},
	{hoja: hojaValidacion, columna: "decision", fijos: []string{"Aprobado", "Requiere cambios", "Rechazado", "Pendiente"}},
}

// codigosDeCatalogo son las columnas que guardan un CÓDIGO del catálogo (no una etiqueta).
var codigosDeCatalogo = []lista{
	{hoja: hojaCasos, columna: "tema_principal", grupo: grupoTema},
	{hoja: hojaNodos, columna: "grupo_equivalencia", grupo: grupoEquivalencia},
	{hoja: hojaCasoEtiquetas, columna: "etiqueta", grupo: grupoEtiqueta},
	{hoja: hojaVinculos, columna: "tema", grupo: grupoTema},
	{hoja: hojaMisiones, columna: "territorio", grupo: grupoTerritorio},
}

// hojaPorTipoDeObjeto traduce VALIDACION.tipo_objeto a la hoja donde vive ese objeto.
var hojaPorTipoDeObjeto = map[string]string{
	model.ObjetoCaso:     hojaCasos,
	model.ObjetoPregunta: hojaPreguntas,
	model.ObjetoVariante: hojaVariantes,
	model.ObjetoMision:   hojaMisiones,
	model.ObjetoRecurso:  hojaRecursos,
}

// validarFormatos comprueba que cada celda tenga el tipo de dato de su columna.
//
// Parámetro: a. Registra un bloqueo FORMATO por cada celda que no cumpla.
// Existe porque un «veinte» donde va un 20 haría fallar la carga con un error de base de
// datos que un médico no puede interpretar.
func validarFormatos(a *analisis) {
	for hoja, columnas := range columnasEnteras {
		for _, fila := range a.libro.Hoja(hoja).Filas {
			for _, columna := range columnas {
				if fila.Vacia(columna.nombre) {
					continue
				}
				valor, esEntero := fila.Entero(columna.nombre)
				switch {
				case !esEntero:
					a.bloquea(fila, columna.nombre, model.ReglaFormato,
						"«%s» debe ser un número entero y dice «%s».", columna.nombre, fila.Texto(columna.nombre))
				case columna.minimo != sinMinimo && valor < columna.minimo:
					a.bloquea(fila, columna.nombre, model.ReglaFormato,
						"«%s» no puede ser menor que %d y vale %d.", columna.nombre, columna.minimo, valor)
				}
			}
		}
	}
	for hoja, columnas := range columnasDecimales {
		for _, fila := range a.libro.Hoja(hoja).Filas {
			for _, columna := range columnas {
				if _, esNumero := fila.Decimal(columna); !fila.Vacia(columna) && !esNumero {
					a.bloquea(fila, columna, model.ReglaFormato,
						"«%s» debe ser un número y dice «%s». Las palabras como «Pendiente» van en la columna de estado.",
						columna, fila.Texto(columna))
				}
			}
		}
	}
	for hoja, columnas := range columnasDeFecha {
		for _, fila := range a.libro.Hoja(hoja).Filas {
			for _, columna := range columnas {
				if _, esFecha := fila.Fecha(columna); !esFecha {
					a.bloquea(fila, columna, model.ReglaFormato,
						"«%s» debe ser una fecha y dice «%s».", columna, fila.Texto(columna))
				}
			}
		}
	}
	for hoja, columnas := range columnasSiNo {
		for _, fila := range a.libro.Hoja(hoja).Filas {
			for _, columna := range columnas {
				if valor := fila.Texto(columna); valor != "" && valor != textoSi && valor != textoNo {
					a.bloquea(fila, columna, model.ReglaFormato,
						"«%s» solo admite «Sí» o «No» y dice «%s».", columna, valor)
				}
			}
		}
	}
}

// validarObligatorios comprueba que no falte ningún dato que la base exige.
//
// Parámetro: a. Registra un bloqueo OBLIGATORIO por cada celda vacía que no puede estarlo.
func validarObligatorios(a *analisis) {
	for hoja, columnas := range columnasObligatorias {
		for _, fila := range a.libro.Hoja(hoja).Filas {
			for _, columna := range columnas {
				if fila.Vacia(columna) {
					a.bloquea(fila, columna, model.ReglaObligatorio, "Falta completar «%s».", columna)
				}
			}
		}
	}
}

// validarClaves implementa K01: «PK no vacías ni duplicadas; parejas id lógico + versión
// únicas».
//
// Parámetro: a. Registra un bloqueo por cada clave vacía o repetida.
// Existe porque la clave es lo que hace idempotente la reimportación: misma clave, misma fila.
func validarClaves(a *analisis) {
	for _, definicion := range hojasDelBanco {
		vistas := map[string]int{} // clave → fila donde apareció primero
		for _, fila := range a.libro.Hoja(definicion.Nombre).Filas {
			if fila.Clave == "" {
				a.bloquea(fila, definicion.Clave, "K01",
					"La fila tiene datos pero le falta su identificador («%s»).", definicion.Clave)
				continue
			}
			if primera, repetida := vistas[fila.Clave]; repetida {
				a.bloquea(fila, definicion.Clave, "K01",
					"El identificador %s está repetido: ya se usó en la fila %d. Los identificadores no se reciclan.",
					fila.Clave, primera)
				continue
			}
			vistas[fila.Clave] = fila.Numero
		}
	}

	for _, versionada := range hojasVersionadas {
		vistas := map[string]Fila{} // "id|versión" → primera fila
		for _, fila := range a.libro.Hoja(versionada.Hoja).Filas {
			id, version := fila.Texto(versionada.IDLogico), fila.Texto("version")
			if id == "" || version == "" {
				continue // ya lo reportó OBLIGATORIO
			}
			pareja := id + "|" + version
			if primera, repetida := vistas[pareja]; repetida {
				a.bloquea(fila, "version", "K01",
					"%s y versión %s ya existen en la fila %d (%s). Cada versión de un mismo contenido lleva un número distinto.",
					id, version, primera.Numero, primera.Clave)
				continue
			}
			vistas[pareja] = fila
		}
	}
}

// validarReferencias implementa K02: «cada FK existe» y, de paso, que los valores de lista
// salgan de su lista.
//
// Parámetro: a. Registra un bloqueo por cada referencia o valor que no exista.
// Existe porque el Excel no impide pegar un identificador que no existe; la base sí, pero su
// mensaje de error no dice en qué fila está el problema.
func validarReferencias(a *analisis) {
	// Referencias entre hojas. Una celda vacía no es una referencia rota: si era obligatoria,
	// ya lo reportó OBLIGATORIO.
	for _, ref := range referenciasEntreHojas {
		destino := a.libro.Hoja(ref.destino)
		for _, fila := range a.libro.Hoja(ref.hoja).Filas {
			valor := fila.Texto(ref.columna)
			if valor == "" {
				continue
			}
			if _, existe := destino.Buscar(valor); !existe {
				a.bloquea(fila, ref.columna, "K02",
					"«%s» apunta a %s, que no existe en la hoja %s.", ref.columna, valor, ref.destino)
			}
		}
	}

	// VALIDACION.objeto_rev es una referencia «tipada»: la hoja de destino depende del tipo.
	for _, fila := range a.libro.Hoja(hojaValidacion).Filas {
		tipo, objeto := fila.Texto("tipo_objeto"), fila.Texto("objeto_rev")
		destino, tipoConocido := hojaPorTipoDeObjeto[tipo]
		if !tipoConocido || objeto == "" {
			continue
		}
		if _, existe := a.libro.Hoja(destino).Buscar(objeto); !existe {
			a.bloquea(fila, "objeto_rev", "K02",
				"La revisión dice ser de tipo «%s», pero %s no existe en la hoja %s.", tipo, objeto, destino)
		}
	}

	// Valores de lista.
	for _, l := range listasDeValores {
		for _, fila := range a.libro.Hoja(l.hoja).Filas {
			valor := fila.Texto(l.columna)
			if valor == "" {
				continue
			}
			if l.fijos != nil {
				if !contiene(l.fijos, valor) {
					a.bloquea(fila, l.columna, "K02", "«%s» no es un valor válido para «%s». Elige uno de la lista: %s.",
						valor, l.columna, strings.Join(l.fijos, ", "))
				}
				continue
			}
			if !a.existeEnCatalogo(l.grupo, valor) {
				a.bloquea(fila, l.columna, "K02",
					"«%s» no está en la lista «%s» de la hoja CATALOGOS. Elige el valor del desplegable.", valor, l.grupo)
			}
		}
	}

	// Códigos de catálogo: el código debe existir y ser del grupo esperado.
	for _, l := range codigosDeCatalogo {
		for _, fila := range a.libro.Hoja(l.hoja).Filas {
			valor := fila.Texto(l.columna)
			if valor == "" {
				continue
			}
			grupo, existe := a.grupoPorCodigo[valor]
			switch {
			case !existe:
				a.bloquea(fila, l.columna, "K02", "El código %s no existe en la hoja CATALOGOS.", valor)
			case grupo != l.grupo:
				a.bloquea(fila, l.columna, "K02",
					"El código %s es del grupo «%s» y aquí se espera uno del grupo «%s».", valor, grupo, l.grupo)
			}
		}
	}
}

// validarCatalogos implementa K25: «códigos únicos; padre de territorio existe y es mundo».
//
// Parámetro: a. Registra un bloqueo por cada territorio sin mundo o con un padre inválido.
// Existe porque la navegación del alumno es Mundo → Territorio → Misión: un territorio
// suelto no se podría mostrar. (La unicidad de los códigos la comprueba K01.)
func validarCatalogos(a *analisis) {
	catalogos := a.libro.Hoja(hojaCatalogos)
	for _, fila := range catalogos.Filas {
		grupo, padre := fila.Texto("grupo"), fila.Texto("padre")
		if grupo == grupoTerritorio && padre == "" {
			a.bloquea(fila, "padre", "K25", "El territorio %s no tiene un mundo padre.", fila.Clave)
			continue
		}
		if padre == "" {
			continue
		}
		filaPadre, existe := catalogos.Buscar(padre)
		switch {
		case !existe:
			a.bloquea(fila, "padre", "K25", "El padre %s no existe en CATALOGOS.", padre)
		case grupo == grupoTerritorio && filaPadre.Texto("grupo") != grupoMundo:
			a.bloquea(fila, "padre", "K25",
				"El padre del territorio %s debe ser un mundo, y %s es del grupo «%s».",
				fila.Clave, padre, filaPadre.Texto("grupo"))
		}
	}
}

// contiene dice si un texto está en una lista.
//
// Parámetros: lista; buscado. Devuelve true si está.
func contiene(lista []string, buscado string) bool {
	for _, elemento := range lista {
		if elemento == buscado {
			return true
		}
	}
	return false
}
