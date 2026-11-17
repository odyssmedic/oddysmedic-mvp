// Paquete importer · reglas de visibilidad y de misiones.
//
// Capa: importación.
// Responsabilidad: las reglas K que protegen lo que el alumno puede ver y cómo se arma una
// misión:
//
//	K09  lista blanca: cada dato es un campo permitido del caso o un evento del mismo caso
//	K24  la lista blanca no puede nombrar un campo privado
//	K10  toda variante muestra algo; lo prohibido no aparece y lo obligatorio sí
//	K11  ningún evento mostrado es posterior al corte del nodo
//	K12  las preguntas de la misión son de su caso y sus cortes caen dentro del tramo
//	K13  cada puesto tiene una sola pregunta y una sola variante por defecto
//	K16  «Validado» exige una revisión real aprobada
//	K20  lo de demostración no se mezcla con lo que no lo es
package importer

import (
	"sort"

	"oddysmedic/internal/model"
)

// QuorumDeValidacion es cuántas revisiones reales aprobadas hacen falta para aceptar el
// estado «Validado» (K16). El banco lo deja «a definir»; es la pregunta 2 del PDF de mapeo.
const QuorumDeValidacion = 1

// validarListaBlanca implementa K09 («Campo caso requiere campo permitido y evento vacío;
// Evento requiere FK del mismo caso. Una política por pregunta/dato») y la parte del
// importador de K24 (nunca un campo privado).
//
// Parámetro: a. Registra un bloqueo por cada fila de VARIANTE_DATOS o REGLAS_DATOS que no
// cumpla.
// Existe porque VARIANTE_DATOS es la autorización explícita de lo que el alumno verá: un
// evento de otro paciente o un campo editorial ahí sería una fuga.
func validarListaBlanca(a *analisis) {
	variantes := a.libro.Hoja(hojaVariantes)
	ordenes := map[string]Fila{}

	for _, fila := range a.libro.Hoja(hojaVarianteDatos).Filas {
		variante, existe := variantes.Buscar(fila.Texto("variante_rev"))
		if !existe {
			continue // ya lo reportó K02
		}
		a.validarDato(fila, variante.Texto("pregunta_rev"))

		// DER: orden_visual es único dentro de una variante.
		clave := variante.Clave + "|" + fila.Texto("orden_visual")
		if anterior, repetido := ordenes[clave]; repetido && !fila.Vacia("orden_visual") {
			a.bloquea(fila, "orden_visual", "K09",
				"El orden visual %s ya lo usa %s en la misma variante.", fila.Texto("orden_visual"), anterior.Clave)
		}
		ordenes[clave] = fila
	}

	politicas := map[string]Fila{}
	for _, fila := range a.libro.Hoja(hojaReglasDatos).Filas {
		a.validarDato(fila, fila.Texto("pregunta_rev"))

		// «Una política por pregunta/dato».
		clave := fila.Texto("pregunta_rev") + "|" + fila.Texto("campo_caso") + "|" + fila.Texto("evento_id")
		if anterior, repetida := politicas[clave]; repetida {
			a.bloquea(fila, "permiso", "K09",
				"La pregunta ya tiene una regla para este mismo dato (%s). Solo puede haber una por dato.", anterior.Clave)
		}
		politicas[clave] = fila
	}
}

// validarDato comprueba una fila que nombra un dato visible: o un campo del caso o un evento.
//
// Parámetros: fila de VARIANTE_DATOS o de REGLAS_DATOS; preguntaClave, la pregunta a la que
// pertenece (para saber de qué caso deben ser los eventos).
// Existe para compartir la misma comprobación entre las dos hojas.
func (a *analisis) validarDato(fila Fila, preguntaClave string) {
	campo, eventoClave := fila.Texto("campo_caso"), fila.Texto("evento_id")

	switch fila.Texto("tipo_dato") {
	case model.DatoCampoCaso:
		switch {
		case eventoClave != "":
			a.bloquea(fila, "evento_id", "K09", "El tipo es «Campo caso»: la columna del evento debe quedar vacía.")
		case campo == "":
			a.bloquea(fila, "campo_caso", "K09", "El tipo es «Campo caso» pero no dice qué campo.")
		case camposDelCasoPrivados[campo]:
			a.bloquea(fila, "campo_caso", "K24",
				"«%s» es un dato editorial privado y nunca puede mostrarse al alumno.", campo)
		case !camposDelCasoVisibles[campo]:
			a.bloquea(fila, "campo_caso", "K09", "«%s» no es un campo del caso que se pueda mostrar.", campo)
		}

	case model.DatoEvento:
		switch {
		case campo != "":
			a.bloquea(fila, "campo_caso", "K09", "El tipo es «Evento»: la columna del campo debe quedar vacía.")
		case eventoClave == "":
			a.bloquea(fila, "evento_id", "K09", "El tipo es «Evento» pero no dice qué evento.")
		default:
			evento, existe := a.libro.Hoja(hojaEventos).Buscar(eventoClave)
			casoDeLaPregunta := a.casoDeLaPregunta(preguntaClave)
			if existe && casoDeLaPregunta != "" && evento.Texto("caso_rev") != casoDeLaPregunta {
				a.bloquea(fila, "evento_id", "K09",
					"El evento %s es del caso %s, pero la pregunta %s es del caso %s. Solo se pueden mostrar datos del mismo paciente.",
					eventoClave, evento.Texto("caso_rev"), preguntaClave, casoDeLaPregunta)
			}
		}
	}
}

// validarSuficiencia implementa K10: «lista directa no vacía; prohibidos explícitos nunca
// aparecen y obligatorios existentes siempre aparecen».
//
// Parámetro: a. Registra un bloqueo por cada variante vacía o que contradiga una regla de
// datos de su pregunta.
// Existe porque una variante sin datos sería una pregunta sin paciente, y porque
// «Prohibido» siempre gana (manual del banco, B4).
func validarSuficiencia(a *analisis) {
	// visibles[variante] = conjunto de datos que muestra (un campo o la clave de un evento).
	visibles := map[string]map[string]bool{}
	for _, fila := range a.libro.Hoja(hojaVarianteDatos).Filas {
		variante := fila.Texto("variante_rev")
		if visibles[variante] == nil {
			visibles[variante] = map[string]bool{}
		}
		visibles[variante][datoDe(fila)] = true
	}

	reglasPorPregunta := map[string][]Fila{}
	for _, fila := range a.libro.Hoja(hojaReglasDatos).Filas {
		reglasPorPregunta[fila.Texto("pregunta_rev")] = append(reglasPorPregunta[fila.Texto("pregunta_rev")], fila)
	}

	for _, variante := range a.libro.Hoja(hojaVariantes).Filas {
		datos := visibles[variante.Clave]
		if len(datos) == 0 {
			a.bloquea(variante, "", "K10", "La variante no tiene ningún dato en VARIANTE_DATOS: el alumno no vería nada del paciente.")
			continue
		}
		for _, regla := range reglasPorPregunta[variante.Texto("pregunta_rev")] {
			dato := datoDe(regla)
			switch {
			case regla.Texto("permiso") == model.PermisoProhibido && datos[dato]:
				a.bloquea(variante, "", "K10",
					"Muestra «%s», que la regla %s marca como Prohibido para esta pregunta.", dato, regla.Clave)
			case regla.Texto("permiso") == model.PermisoObligatorio && !datos[dato]:
				a.bloquea(variante, "", "K10",
					"No muestra «%s», que la regla %s marca como Obligatorio para esta pregunta.", dato, regla.Clave)
			}
		}
	}
}

// datoDe devuelve el dato que nombra una fila: el campo del caso o la clave del evento.
//
// Parámetro: fila de VARIANTE_DATOS o REGLAS_DATOS. Devuelve el identificador del dato.
func datoDe(fila Fila) string {
	if campo := fila.Texto("campo_caso"); campo != "" {
		return campo
	}
	return fila.Texto("evento_id")
}

// validarCorte implementa K11: «Evento mostrado: orden_clinico ≤ orden_corte del nodo».
//
// Parámetro: a. Registra un bloqueo por cada evento del futuro que una variante quiera mostrar.
// Existe porque es LA regla de la temporalidad: una decisión temprana no puede usar datos
// que se obtienen después. El servidor vuelve a filtrar por el corte al mostrar; aquí se
// impide que el error llegue siquiera a la base.
func validarCorte(a *analisis) {
	eventos, variantes := a.libro.Hoja(hojaEventos), a.libro.Hoja(hojaVariantes)
	for _, fila := range a.libro.Hoja(hojaVarianteDatos).Filas {
		evento, hayEvento := eventos.Buscar(fila.Texto("evento_id"))
		variante, hayVariante := variantes.Buscar(fila.Texto("variante_rev"))
		if !hayEvento || !hayVariante {
			continue
		}
		nodo, hayNodo := a.nodoDeLaPregunta(variante.Texto("pregunta_rev"))
		orden, ordenValido := evento.Entero("orden_clinico")
		corte, corteValido := nodo.Entero("orden_corte")
		if !hayNodo || !ordenValido || !corteValido {
			continue
		}
		if orden > corte {
			a.bloquea(fila, "evento_id", "K11",
				"El evento %s («%s») ocurre en el orden %d, después del corte %d de la decisión %s. El alumno vería información del futuro.",
				evento.Clave, evento.Texto("dato"), orden, corte, nodo.Clave)
		}
	}
}

// puesto agrupa las filas de MISION_PREGUNTAS de un mismo paso de una misión.
type puesto struct {
	mision   string
	numero   int
	filas    []Fila
	pregunta string // la pregunta de su primera variante
}

// puestosDelBanco agrupa MISION_PREGUNTAS por misión y puesto.
//
// Parámetro: a. Devuelve los puestos ordenados por misión y número.
// Existe porque el Excel aplana «posición × variante» en una fila por pareja, y tanto las
// reglas como el mapeador necesitan verlo agrupado (decisión D6 del PDF).
func puestosDelBanco(a *analisis) []puesto {
	variantes := a.libro.Hoja(hojaVariantes)
	indice := map[string]int{}
	var puestos []puesto

	for _, fila := range a.libro.Hoja(hojaMisionPreguntas).Filas {
		numero, valido := fila.Entero("puesto")
		if !valido || fila.Vacia("mision_rev") {
			continue
		}
		clave := fila.Texto("mision_rev") + "|" + fila.Texto("puesto")
		posicion, existe := indice[clave]
		if !existe {
			variante, _ := variantes.Buscar(fila.Texto("variante_rev"))
			puestos = append(puestos, puesto{mision: fila.Texto("mision_rev"), numero: numero, pregunta: variante.Texto("pregunta_rev")})
			posicion = len(puestos) - 1
			indice[clave] = posicion
		}
		puestos[posicion].filas = append(puestos[posicion].filas, fila)
	}
	sort.SliceStable(puestos, func(i, j int) bool {
		if puestos[i].mision != puestos[j].mision {
			return puestos[i].mision < puestos[j].mision
		}
		return puestos[i].numero < puestos[j].numero
	})
	return puestos
}

// validarPuestos implementa K13: «Slot = misión-versión + puesto, misma pregunta_rev exacta;
// una variante por defecto».
//
// Parámetro: a.
// Registra: BLOQUEA si las variantes de un puesto son de preguntas distintas, si no hay
// exactamente una por defecto o si una variante se repite. AVISO si la columna calculada
// pregunta_rev no coincide con la pregunta real (fórmula rota, decisión D12).
// Existe porque el motor elige entre las variantes de un puesto: tienen que ser versiones de
// la MISMA pregunta, y debe haber una de reserva por si no decide.
func validarPuestos(a *analisis) {
	variantes := a.libro.Hoja(hojaVariantes)
	for _, p := range puestosDelBanco(a) {
		porDefecto, vistas := 0, map[string]bool{}
		for _, fila := range p.filas {
			variante, existe := variantes.Buscar(fila.Texto("variante_rev"))
			if !existe {
				continue
			}
			if fila.EsSi("por_defecto") {
				porDefecto++
			}
			if vistas[variante.Clave] {
				a.bloquea(fila, "variante_rev", "K13", "La variante %s está dos veces en el puesto %d de la misión %s.",
					variante.Clave, p.numero, p.mision)
			}
			vistas[variante.Clave] = true

			if pregunta := variante.Texto("pregunta_rev"); pregunta != p.pregunta {
				a.bloquea(fila, "variante_rev", "K13",
					"La variante %s es de la pregunta %s, pero el puesto %d de la misión %s es de la pregunta %s. Todas las variantes de un puesto deben ser de la misma pregunta.",
					variante.Clave, pregunta, p.numero, p.mision, p.pregunta)
			}
			if calculada := fila.Texto("pregunta_rev"); calculada != "" && calculada != variante.Texto("pregunta_rev") {
				a.avisa(fila, "pregunta_rev", "K13",
					"La columna calculada dice %s, pero la variante %s es de la pregunta %s. Revisa la fórmula.",
					calculada, variante.Clave, variante.Texto("pregunta_rev"))
			}
		}
		if porDefecto != 1 {
			a.bloquea(p.filas[0], "por_defecto", "K13",
				"El puesto %d de la misión %s tiene %d variantes marcadas por defecto y debe tener exactamente una.",
				p.numero, p.mision, porDefecto)
		}
	}
}

// validarMisiones implementa K12: «Territorio tiene padre Mundo. Todas las preguntas
// pertenecen al caso de misión; cortes en [entrada, salida] y secuencia no decreciente».
//
// Parámetro: a. Registra un bloqueo por cada misión o puesto que no cumpla.
// Existe porque una misión usa UN tramo de UN caso: una pregunta de otro paciente, o de un
// momento fuera del tramo, rompería la historia que el alumno está siguiendo.
func validarMisiones(a *analisis) {
	misiones := a.libro.Hoja(hojaMisiones)
	conPuestos := map[string]bool{}
	corteAnterior := map[string]int{}

	for _, p := range puestosDelBanco(a) {
		mision, existe := misiones.Buscar(p.mision)
		if !existe {
			continue // ya lo reportó K02
		}
		conPuestos[mision.Clave] = true
		nodo, hayNodo := a.nodoDeLaPregunta(p.pregunta)
		if !hayNodo {
			continue
		}
		primera := p.filas[0]

		if caso := nodo.Texto("caso_rev"); caso != mision.Texto("caso_rev") {
			a.bloquea(primera, "variante_rev", "K12",
				"La pregunta %s es del caso %s, pero la misión %s es del caso %s.",
				p.pregunta, caso, mision.Clave, mision.Texto("caso_rev"))
			continue
		}

		corte, corteValido := nodo.Entero("orden_corte")
		entrada, entradaValida := mision.Entero("entrada_orden")
		salida, salidaValida := mision.Entero("salida_orden")
		if !corteValido || !entradaValida || !salidaValida {
			continue
		}
		if corte < entrada || corte > salida {
			a.bloquea(primera, "puesto", "K12",
				"La decisión %s tiene corte %d, fuera del tramo de la misión %s (de %d a %d).",
				nodo.Clave, corte, mision.Clave, entrada, salida)
		}
		if anterior, hay := corteAnterior[mision.Clave]; hay && corte < anterior {
			a.bloquea(primera, "puesto", "K12",
				"El puesto %d tiene corte %d, anterior al del puesto previo (%d). La misión no puede retroceder en la historia.",
				p.numero, corte, anterior)
		}
		corteAnterior[mision.Clave] = corte
	}

	for _, mision := range misiones.Filas {
		entrada, entradaValida := mision.Entero("entrada_orden")
		salida, salidaValida := mision.Entero("salida_orden")
		if entradaValida && salidaValida && entrada > salida {
			a.bloquea(mision, "entrada_orden", "K12", "El tramo empieza en %d y termina en %d: está al revés.", entrada, salida)
		}
		if !conPuestos[mision.Clave] {
			a.bloquea(mision, "", "K12", "La misión no tiene ningún puesto en MISION_PREGUNTAS: no habría nada que jugar.")
		}
	}
}

// validarEstadoValidado implementa K16: «Validado requiere revisiones reales Aprobado para
// esa versión».
//
// Parámetro: a. Registra un bloqueo por cada objeto en «Validado» sin el quórum de
// revisiones reales aprobadas.
// Existe porque «Validado» abre la puerta a producción. Una revisión simulada nunca habilita
// (regla K20: «es_simulada nunca autoriza contenido»).
func validarEstadoValidado(a *analisis) {
	aprobaciones := map[string]int{} // "Tipo|clave" → revisiones reales aprobadas
	for _, fila := range a.libro.Hoja(hojaValidacion).Filas {
		if fila.Texto("decision") == model.ValidacionAprobado && !fila.EsSi("es_simulada") {
			aprobaciones[fila.Texto("tipo_objeto")+"|"+fila.Texto("objeto_rev")]++
		}
	}
	for _, versionada := range hojasVersionadas {
		for _, fila := range a.libro.Hoja(versionada.Hoja).Filas {
			if fila.Texto("estado_editorial") != model.EditorialValidado {
				continue
			}
			if aprobaciones[versionada.Tipo+"|"+fila.Clave] < QuorumDeValidacion {
				a.bloquea(fila, "estado_editorial", "K16",
					"Está marcado como «Validado», pero la hoja VALIDACION no tiene una revisión real con decisión «Aprobado» para %s.",
					fila.Clave)
			}
		}
	}
}

// validarDemo implementa K20: «No mezclar es_demo Sí con producción. Hijos heredan es_demo
// del padre».
//
// Parámetro: a. Registra un bloqueo por cada contenido que no hereda la marca de su padre.
// Existe por la regla 5 del contrato de autoría: lo de prueba nunca llega a producción. Si
// una pregunta «real» colgara de un caso de demostración, en producción quedaría huérfana.
func validarDemo(a *analisis) {
	casos, preguntas := a.libro.Hoja(hojaCasos), a.libro.Hoja(hojaPreguntas)
	variantes, misiones := a.libro.Hoja(hojaVariantes), a.libro.Hoja(hojaMisiones)

	distinta := func(hija, madre Fila) bool { return hija.Texto("es_demo") != madre.Texto("es_demo") }

	for _, pregunta := range preguntas.Filas {
		if caso, existe := casos.Buscar(a.casoDeLaPregunta(pregunta.Clave)); existe && distinta(pregunta, caso) {
			a.bloquea(pregunta, "es_demo", "K20",
				"es_demo vale «%s», pero su caso %s tiene «%s». Una pregunta hereda la marca de su caso.",
				pregunta.Texto("es_demo"), caso.Clave, caso.Texto("es_demo"))
		}
	}
	for _, variante := range variantes.Filas {
		if pregunta, existe := preguntas.Buscar(variante.Texto("pregunta_rev")); existe && distinta(variante, pregunta) {
			a.bloquea(variante, "es_demo", "K20",
				"es_demo vale «%s», pero su pregunta %s tiene «%s». Una variante hereda la marca de su pregunta.",
				variante.Texto("es_demo"), pregunta.Clave, pregunta.Texto("es_demo"))
		}
	}
	for _, mision := range misiones.Filas {
		if caso, existe := casos.Buscar(mision.Texto("caso_rev")); existe && distinta(mision, caso) {
			a.bloquea(mision, "es_demo", "K20",
				"es_demo vale «%s», pero su caso %s tiene «%s». Una misión hereda la marca de su caso.",
				mision.Texto("es_demo"), caso.Clave, caso.Texto("es_demo"))
		}
	}
	for _, fila := range a.libro.Hoja(hojaMisionPreguntas).Filas {
		mision, hayMision := misiones.Buscar(fila.Texto("mision_rev"))
		variante, hayVariante := variantes.Buscar(fila.Texto("variante_rev"))
		if hayMision && hayVariante && !mision.EsSi("es_demo") && variante.EsSi("es_demo") {
			a.bloquea(fila, "variante_rev", "K20",
				"La misión %s no es de demostración, pero usa la variante %s, que sí lo es.", mision.Clave, variante.Clave)
		}
	}
}
