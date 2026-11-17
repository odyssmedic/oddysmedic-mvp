// Paquete importer · reglas del caso, las preguntas y los recursos.
//
// Capa: importación.
// Responsabilidad: las reglas K que revisan el contenido clínico y educativo:
//
//	K03  edad con unidad
//	K04  un valor por evento; el evento relacionado es del mismo caso
//	K05  un diagnóstico principal por caso                    (ver D-16)
//	K27  rangos de referencia coherentes                      (solo avisa)
//	K06  opciones: al menos 2, exactamente una correcta
//	K07  una competencia principal y hasta dos secundarias
//	K08  cada vínculo tiene exactamente un destino
//	K28  el momento de uso es de perlas y FAQ                 (ver D-16)
package importer

import (
	"sort"
	"strings"

	"oddysmedic/internal/model"
)

// Límites de las reglas, con nombre.
const (
	opcionesMinimas            = 2 // K06: una pregunta necesita al menos dos alternativas
	competenciasPrincipales    = 1 // K07: exactamente una competencia principal
	competenciasSecundariasMax = 2 // K07: «máximo dos es propuesta operativa modificable»
	destinosPorVinculo         = 1 // K08: exactamente un destino
	diagnosticosPrincipalesMax = 1 // K05: un diagnóstico principal por caso
)

// columnasDeDestino son las cinco columnas de VINCULOS_RECURSOS que pueden llevar el destino.
var columnasDeDestino = []string{"pregunta_rev", "nodo_id", "caso_rev", "tema", "recurso_destino"}

// validarEdad implementa K03: «Edad Definido exige número ≥ 0 y unidad; otros estados exigen
// edad y unidad vacías».
//
// Parámetro: a. Registra un bloqueo por cada caso con la edad incoherente.
func validarEdad(a *analisis) {
	for _, fila := range a.libro.Hoja(hojaCasos).Filas {
		edad, tieneEdad := fila.Decimal("edad")
		definida := fila.Texto("estado_edad") == model.EstadoDefinido
		switch {
		case definida && !tieneEdad:
			a.bloquea(fila, "edad", "K03", "La edad está marcada como «Definido» pero no tiene un número.")
		case definida && edad < 0:
			a.bloquea(fila, "edad", "K03", "La edad no puede ser negativa (%v).", edad)
		case definida && fila.Vacia("unidad_edad"):
			a.bloquea(fila, "unidad_edad", "K03", "La edad vale %v pero le falta la unidad (Años, Meses o Días).", edad)
		case !definida && (!fila.Vacia("edad") || !fila.Vacia("unidad_edad")):
			a.bloquea(fila, "estado_edad", "K03",
				"El estado de la edad es «%s»: la edad y su unidad deben quedar vacías.", fila.Texto("estado_edad"))
		}
	}
}

// validarValoresDeEvento implementa K04: «Definido exige exactamente valor_numero o
// valor_texto; número exige unidad; demás estados sin valores. Relacionado debe ser del
// mismo caso».
//
// Parámetro: a. Registra un bloqueo por cada evento que no cumpla.
// Existe por la regla 4 del contrato de autoría: un dato por celda.
func validarValoresDeEvento(a *analisis) {
	eventos := a.libro.Hoja(hojaEventos)
	for _, fila := range eventos.Filas {
		tieneNumero, tieneTexto := !fila.Vacia("valor_numero"), !fila.Vacia("valor_texto")
		definido := fila.Texto("estado_dato") == model.EstadoDefinido
		switch {
		case definido && tieneNumero && tieneTexto:
			a.bloquea(fila, "valor_texto", "K04",
				"Tiene un valor numérico (%s) y además un texto. Un dato lleva uno u otro, no los dos.", fila.Texto("valor_numero"))
		case definido && !tieneNumero && !tieneTexto:
			a.bloquea(fila, "valor_numero", "K04", "El dato «%s» está marcado como «Definido» pero no tiene valor.", fila.Texto("dato"))
		case !definido && (tieneNumero || tieneTexto):
			a.bloquea(fila, "estado_dato", "K04",
				"El estado del dato es «%s»: el valor debe quedar vacío.", fila.Texto("estado_dato"))
		}
		if tieneNumero && fila.Vacia("unidad") {
			a.bloquea(fila, "unidad", "K04", "Tiene valor %s pero le falta la unidad.", fila.Texto("valor_numero"))
		}

		if relacionado, existe := eventos.Buscar(fila.Texto("evento_relacionado")); existe &&
			relacionado.Texto("caso_rev") != fila.Texto("caso_rev") {
			a.bloquea(fila, "evento_relacionado", "K04",
				"El evento relacionado %s es del caso %s, y este evento es del caso %s. Deben ser del mismo paciente.",
				relacionado.Clave, relacionado.Texto("caso_rev"), fila.Texto("caso_rev"))
		}
	}
}

// validarDiagnosticoPrincipal implementa K05: «un diagnóstico Principal final por caso; rol
// solo en Diagnóstico».
//
// Parámetro: a.
// Registra: BLOQUEA si un caso tiene más de un diagnóstico principal; AVISO si un evento
// que no es diagnóstico lleva rol, o si un caso no tiene diagnóstico principal.
// La gravedad se partió en dos porque el banco real usa el rol en laboratorios y signos
// (docs/DECISIONES.md, D-16): con todo como bloqueo, ese banco no cargaría.
func validarDiagnosticoPrincipal(a *analisis) {
	principales := map[string][]Fila{} // caso → sus diagnósticos principales
	for _, fila := range a.libro.Hoja(hojaEventos).Filas {
		rol := fila.Texto("rol_problema")
		if rol == "" {
			continue
		}
		if fila.Texto("tipo_evento") != model.EventoDiagnostico {
			a.avisa(fila, "rol_problema", "K05",
				"El evento es de tipo «%s» y tiene rol «%s». El rol del problema está pensado solo para los diagnósticos.",
				fila.Texto("tipo_evento"), rol)
			continue
		}
		if rol == model.RolProblemaPrincipal {
			principales[fila.Texto("caso_rev")] = append(principales[fila.Texto("caso_rev")], fila)
		}
	}

	for _, caso := range a.libro.Hoja(hojaCasos).Filas {
		delCaso := principales[caso.Clave]
		switch {
		case len(delCaso) == 0:
			a.avisa(caso, "", "K05", "El caso no tiene ningún evento de tipo Diagnóstico con rol «Principal».")
		case len(delCaso) > diagnosticosPrincipalesMax:
			for _, repetido := range delCaso[diagnosticosPrincipalesMax:] {
				a.bloquea(repetido, "rol_problema", "K05",
					"El caso %s ya tiene un diagnóstico principal (%s). Solo puede haber uno; los demás son «Secundario» o «Diferencial».",
					caso.Clave, delCaso[0].Clave)
			}
		}
	}
}

// validarRangos implementa K27: «inferior ≤ superior».
//
// Parámetro: a. Registra un AVISO (el banco marca esta regla como «Revisar», no «Bloquear»).
// Existe para señalar un rango de referencia escrito al revés sin detener la carga.
func validarRangos(a *analisis) {
	for _, fila := range a.libro.Hoja(hojaEventos).Filas {
		inferior, hayInferior := fila.Decimal("ref_inferior")
		superior, haySuperior := fila.Decimal("ref_superior")
		if hayInferior && haySuperior && inferior > superior {
			a.avisa(fila, "ref_inferior", "K27",
				"El límite inferior (%v) es mayor que el superior (%v).", inferior, superior)
		}
	}
}

// validarOpciones implementa K06: «≥ 2 opciones; exactamente una correcta; orden único por
// pregunta. Errores solo en distractores y recursos tipo Error; principal ≠ secundario».
//
// Parámetro: a. Registra un bloqueo por cada pregunta u opción que no cumpla.
// Existe porque el formato del MVP es «una sola mejor respuesta» (SBA).
func validarOpciones(a *analisis) {
	recursos := a.libro.Hoja(hojaRecursos)
	porPregunta := map[string][]Fila{}
	for _, fila := range a.libro.Hoja(hojaOpciones).Filas {
		porPregunta[fila.Texto("pregunta_rev")] = append(porPregunta[fila.Texto("pregunta_rev")], fila)

		principal, secundario := fila.Texto("error_principal"), fila.Texto("error_secundario")
		if fila.EsSi("es_correcta") && (principal != "" || secundario != "") {
			a.bloquea(fila, "error_principal", "K06",
				"Es la opción correcta y tiene un error probable asociado. Los errores solo van en las opciones incorrectas.")
		}
		if principal != "" && principal == secundario {
			a.bloquea(fila, "error_secundario", "K06", "El error secundario es el mismo que el principal (%s).", principal)
		}
		for _, columna := range []string{"error_principal", "error_secundario"} {
			if recurso, existe := recursos.Buscar(fila.Texto(columna)); existe && recurso.Texto("tipo") != model.RecursoError {
				a.bloquea(fila, columna, "K06",
					"%s es un recurso de tipo «%s». Aquí solo puede ir un recurso de tipo Error.", recurso.Clave, recurso.Texto("tipo"))
			}
		}
	}

	for _, pregunta := range a.libro.Hoja(hojaPreguntas).Filas {
		opciones := porPregunta[pregunta.Clave]
		correctas, ordenes := 0, map[string]Fila{}
		for _, opcion := range opciones {
			if opcion.EsSi("es_correcta") {
				correctas++
			}
			orden := opcion.Texto("orden")
			if anterior, repetido := ordenes[orden]; repetido && orden != "" {
				a.bloquea(opcion, "orden", "K06",
					"El orden %s ya lo usa la opción %s de la misma pregunta.", orden, anterior.Clave)
			}
			ordenes[orden] = opcion
		}
		switch {
		case len(opciones) < opcionesMinimas:
			a.bloquea(pregunta, "", "K06", "Tiene %d opciones y necesita al menos %d.", len(opciones), opcionesMinimas)
		case correctas == 0:
			a.bloquea(pregunta, "", "K06", "No tiene ninguna opción marcada como correcta.")
		case correctas > 1:
			a.bloquea(pregunta, "", "K06", "Tiene %d opciones marcadas como correctas y solo puede haber una.", correctas)
		}
	}
}

// validarCompetencias implementa K07: «una competencia principal y máximo dos secundarias
// distintas por pregunta. Rol Prerrequisito exige recurso de ese tipo».
//
// Parámetro: a. Registra un bloqueo por cada pregunta o vínculo que no cumpla.
// Existe porque el motor mueve el nivel del alumno en la competencia PRINCIPAL de cada
// pregunta: sin ella, las respuestas a esa pregunta no enseñarían nada al tutor.
func validarCompetencias(a *analisis) {
	recursos := a.libro.Hoja(hojaRecursos)
	principales, secundarias := map[string]int{}, map[string][]string{}

	for _, fila := range a.libro.Hoja(hojaVinculos).Filas {
		recurso, existe := recursos.Buscar(fila.Texto("recurso_rev"))
		if !existe {
			continue // ya lo reportó K02
		}
		rol, tipo, pregunta := fila.Texto("rol"), recurso.Texto("tipo"), fila.Texto("pregunta_rev")
		switch rol {
		case model.RolPrincipal, model.RolSecundaria:
			if tipo != model.RecursoCompetencia {
				a.bloquea(fila, "rol", "K07",
					"El rol «%s» es para competencias, y %s es de tipo «%s».", rol, recurso.Clave, tipo)
				continue
			}
			if pregunta == "" {
				continue
			}
			if rol == model.RolPrincipal {
				principales[pregunta]++
			} else {
				secundarias[pregunta] = append(secundarias[pregunta], recurso.Clave)
			}
		case model.RolPrerrequisito:
			if tipo != model.RecursoPrerrequisito {
				a.bloquea(fila, "rol", "K07",
					"El rol «Prerrequisito» exige un recurso de ese tipo, y %s es de tipo «%s».", recurso.Clave, tipo)
			}
		}
	}

	for _, pregunta := range a.libro.Hoja(hojaPreguntas).Filas {
		if cantidad := principales[pregunta.Clave]; cantidad != competenciasPrincipales {
			a.bloquea(pregunta, "", "K07",
				"Tiene %d competencias con rol «Principal» en VINCULOS_RECURSOS y debe tener exactamente %d.",
				cantidad, competenciasPrincipales)
		}
		delaPregunta := secundarias[pregunta.Clave]
		if len(delaPregunta) > competenciasSecundariasMax {
			a.bloquea(pregunta, "", "K07", "Tiene %d competencias secundarias y el máximo es %d.",
				len(delaPregunta), competenciasSecundariasMax)
		}
		if hayRepetidos(delaPregunta) {
			a.bloquea(pregunta, "", "K07", "Tiene la misma competencia secundaria vinculada más de una vez.")
		}
	}
}

// validarVinculos implementa K08 («exactamente un destino no vacío; prohibir duplicados de
// recurso, rol y destino») y K28 («momento solo aplica a Perla/FAQ; automático requiere
// recurso validado»).
//
// Parámetro: a.
// Registra: BLOQUEA por un vínculo sin destino, con varios, o duplicado. AVISO por un
// momento de uso en un recurso que no es perla ni FAQ, y por un uso automático de un recurso
// sin validar (ver D-16: el banco real usa «Tras error» en recursos de tipo Error).
func validarVinculos(a *analisis) {
	recursos := a.libro.Hoja(hojaRecursos)
	vistos := map[string]Fila{}

	for _, fila := range a.libro.Hoja(hojaVinculos).Filas {
		var llenos []string
		for _, columna := range columnasDeDestino {
			if !fila.Vacia(columna) {
				llenos = append(llenos, columna)
			}
		}
		if len(llenos) != destinosPorVinculo {
			a.bloquea(fila, "", "K08",
				"Un vínculo debe tener exactamente un destino (pregunta, nodo, caso, tema o recurso) y este tiene %d%s. Para dos destinos, crea dos vínculos.",
				len(llenos), entreParentesis(llenos))
			continue
		}

		destino := llenos[0] + "=" + fila.Texto(llenos[0])
		huella := fila.Texto("recurso_rev") + "|" + fila.Texto("rol") + "|" + destino
		if anterior, repetido := vistos[huella]; repetido {
			a.bloquea(fila, "", "K08", "Es un duplicado del vínculo %s: mismo recurso, mismo rol y mismo destino.", anterior.Clave)
		}
		vistos[huella] = fila

		if fila.Texto("recurso_destino") == fila.Texto("recurso_rev") {
			a.bloquea(fila, "recurso_destino", "K08", "Un recurso no puede vincularse consigo mismo.")
		}

		recurso, existe := recursos.Buscar(fila.Texto("recurso_rev"))
		if !existe {
			continue
		}
		tipo, momento := recurso.Texto("tipo"), fila.Texto("momento_uso")
		esPerlaOFAQ := tipo == model.RecursoPerla || tipo == model.RecursoFAQ
		if momento != "" && momento != valorNoAplica && !esPerlaOFAQ {
			a.avisa(fila, "momento_uso", "K28",
				"El momento de uso «%s» está pensado para perlas y FAQ, y %s es de tipo «%s».", momento, recurso.Clave, tipo)
		}
		if fila.EsSi("uso_automatico") && recurso.Texto("estado_editorial") != model.EditorialValidado {
			a.avisa(fila, "uso_automatico", "K28",
				"El uso automático está activado, pero %s está en «%s». No se mostrará solo hasta que esté validado.",
				recurso.Clave, recurso.Texto("estado_editorial"))
		}
	}
}

// hayRepetidos dice si una lista de textos tiene algún elemento más de una vez.
//
// Parámetro: elementos. Devuelve true si hay al menos un repetido.
func hayRepetidos(elementos []string) bool {
	ordenados := append([]string(nil), elementos...) // copia: no se altera la lista original
	sort.Strings(ordenados)
	for i := 1; i < len(ordenados); i++ {
		if ordenados[i] == ordenados[i-1] {
			return true
		}
	}
	return false
}

// entreParentesis formatea una lista como « (a, b)», o cadena vacía si no hay elementos.
//
// Parámetro: elementos. Devuelve el texto listo para pegar al final de una frase.
func entreParentesis(elementos []string) string {
	if len(elementos) == 0 {
		return ""
	}
	return " (" + strings.Join(elementos, ", ") + ")"
}
