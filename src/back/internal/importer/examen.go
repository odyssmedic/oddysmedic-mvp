// Paquete importer · banco de preguntas tipo examen.
//
// Capa: importación.
// Responsabilidad: leer, validar y convertir el Excel aparte con la hoja PREGUNTAS_EXAMEN (D-45).
// Es un archivo distinto del banco de casos: no trae casos, nodos ni misiones, solo preguntas
// sueltas de opción múltiple que el motor usa como REFUERZO al final de una misión.
//
// Una fila de PREGUNTAS_EXAMEN trae la pregunta completa (enunciado, cuatro opciones, la correcta
// y las explicaciones). El importador la convierte en las mismas entidades que el banco de casos
// (pregunta de formato «Examen» sin nodo, cuatro opciones, UNA variante y un vínculo «Principal» a
// su competencia), así que la carga, la protección de versiones (K15) y los filtros por entorno
// son los de siempre.
//
// Las competencias y los errores probables NO viajan en este archivo: se citan por su clave
// (COM-0009-v02, ERR-0001-v01) y deben existir ya en la base. Esa comprobación la hace
// ImportacionService con ValidarReferencias, porque aquí no hay acceso a la base.
package importer

import (
	"fmt"
	"regexp"
	"strings"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
	"oddysmedic/internal/motor"
)

// hojaExamen es la hoja de preguntas tipo examen.
const hojaExamen = "PREGUNTAS_EXAMEN"

// Nombres de las reglas propias del banco de examen (como K01…K31 en el banco de casos).
const (
	reglaExamenClave       = "X01"
	reglaExamenObligatorio = "X02"
	reglaExamenCorrecta    = "X03"
	reglaExamenOpciones    = "X04"
	reglaExamenEstado      = "X05"
	reglaExamenReferencia  = "X06"
	reglaExamenValidado    = "X07"
	reglaExamenDificultad  = "X08"
	reglaExamenOrigen      = "X09"
)

// Valores fijos de una pregunta de examen.
const (
	formatoExamen        = "Examen"
	nombreVarianteExamen = "Estándar"
	modoDatosExamen      = "Manual cerrada"
	rolCompetencia       = "Principal"
	// tiempoDeExamenPorDefecto son los segundos estimados si la fila no trae tiempo_estimado_s.
	tiempoDeExamenPorDefecto = 90
)

// letrasDeOpcion son las cuatro opciones de una pregunta de examen, en orden.
var letrasDeOpcion = []string{"a", "b", "c", "d"}

// patronDeIdExamen es la forma del id lógico de una pregunta de examen. Su prefijo propio evita
// chocar con las preguntas de los casos (PRE-0001).
var patronDeIdExamen = regexp.MustCompile(`^EXA-\d{4}$`)

// patronDeOrigen es la forma del código de la pregunta de caso de origen.
var patronDeOrigen = regexp.MustCompile(`^PRE-\d{4}$`)

// definicionExamen describe la hoja PREGUNTAS_EXAMEN: la clave y las columnas obligatorias.
// Las demás (error_a…, nota, tiempo_estimado_s…) son opcionales y se leen si están.
var definicionExamen = definicionDeHoja{
	Nombre: hojaExamen, Tabla: model.TablaPregunta, Clave: "pregunta_rev",
	Columnas: []string{"pregunta_rev", "id_pregunta", "version", "competencia_rev", "enunciado",
		"opcion_a", "opcion_b", "opcion_c", "opcion_d", "correcta", "explicacion", "estado_editorial", "es_demo"},
	Calculadas: []string{"control_excel"},
}

// referenciaExterna es una clave de recurso que el Excel cita y que debe existir en la base.
type referenciaExterna struct {
	hoja, columna, clave, regla string
	fila                        int
	// quien es la pregunta que la cita, para el mensaje.
	quien string
}

// esBancoDeExamen dice si el libro es un banco de examen: trae PREGUNTAS_EXAMEN y no trae los
// casos. Un libro con las dos cosas se trata como banco de casos (la hoja extra se ignora).
func esBancoDeExamen(libro *Libro) bool {
	return libro.Hoja(hojaExamen).Existe && !libro.Hoja(hojaCasos).Existe
}

// analizarExamen valida un banco de examen y lo convierte en entidades.
//
// Parámetros: libro; entorno («demo» o «prod»).
// Devuelve el resultado con el reporte y, si no hay bloqueos, el banco filtrado y con huellas.
// Existe porque este archivo no sigue el flujo del banco de casos (no tiene CASOS_MAESTROS): reúne
// los mismos pasos (estructura, reglas, mapeo, entorno, huellas) en su versión corta.
func analizarExamen(libro *Libro, entorno string) *Resultado {
	a := nuevoAnalisis(libro)
	resultado := &Resultado{libro: libro, Leidas: map[string]int{}, Omitidas: map[string]int{}}

	for _, columna := range definicionExamen.Columnas {
		if !libro.Hoja(hojaExamen).TieneColumna(columna) {
			a.bloqueaHoja(hojaExamen, columna,
				"En la hoja %s falta la columna «%s». Los encabezados no se pueden renombrar ni borrar.", hojaExamen, columna)
		}
	}
	if a.hayBloqueos() {
		resultado.Hallazgos = ordenar(a.hallazgos)
		return resultado
	}

	vistas := map[string]bool{}
	for _, fila := range libro.Hoja(hojaExamen).Filas {
		validarFilaDeExamen(a, fila, vistas, &resultado.referencias)
	}
	if a.hayBloqueos() {
		resultado.Hallazgos = ordenar(a.hallazgos)
		return resultado
	}

	completo := mapearExamen(libro)
	resultado.Leidas = filasPorTabla(completo)
	resultado.Banco = filtrarExamenPorEntorno(completo, entorno)
	despues := filasPorTabla(resultado.Banco)
	for tabla, leidas := range resultado.Leidas {
		resultado.Omitidas[tabla] = leidas - despues[tabla]
	}
	if omitidas := resultado.Omitidas[model.TablaPregunta]; entorno == config.EntornoProd && omitidas > 0 {
		a.hallazgos = append(a.hallazgos, model.Hallazgo{
			Severidad: model.SeveridadAviso, Hoja: hojaExamen, Regla: model.ReglaEntorno,
			Mensaje: fmt.Sprintf("En producción solo entra lo que tiene es_demo = No y estado «Validado»: "+
				"%d de %d preguntas quedan fuera de esta carga.", omitidas, resultado.Leidas[model.TablaPregunta]),
		})
	}
	calcularHuellas(&resultado.Banco)
	resultado.Hallazgos = ordenar(a.hallazgos)
	return resultado
}

// validarFilaDeExamen aplica las reglas X01–X08 a una fila.
//
// Parámetros: a; fila; vistas, las claves ya vistas (para detectar repetidas); referencias, donde
// se anotan las claves de competencia y de error que habrá que comprobar contra la base.
func validarFilaDeExamen(a *analisis, fila Fila, vistas map[string]bool, referencias *[]referenciaExterna) {
	// X01: claves. pregunta_rev = id_pregunta + «-v» + versión de dos dígitos.
	id, version := fila.Texto("id_pregunta"), fila.Texto("version")
	numero, esEntero := fila.Entero("version")
	switch {
	case !patronDeIdExamen.MatchString(id):
		a.bloquea(fila, "id_pregunta", reglaExamenClave,
			"El id «%s» no tiene la forma EXA-0001 (las preguntas de examen usan el prefijo EXA).", id)
	case !esEntero || numero < 1:
		a.bloquea(fila, "version", reglaExamenClave, "«version» debe ser un entero desde 1 y dice «%s».", version)
	case fila.Clave != fmt.Sprintf("%s-v%02d", id, numero):
		a.bloquea(fila, "pregunta_rev", reglaExamenClave,
			"La clave «%s» no coincide con id_pregunta y version: debería ser %s-v%02d.", fila.Clave, id, numero)
	case vistas[fila.Clave]:
		a.bloquea(fila, "pregunta_rev", reglaExamenClave, "La clave %s está repetida.", fila.Clave)
	}
	vistas[fila.Clave] = true

	// X02: lo que no puede faltar.
	for _, columna := range []string{"enunciado", "explicacion", "competencia_rev"} {
		if fila.Vacia(columna) {
			a.bloquea(fila, columna, reglaExamenObligatorio, "«%s» no puede estar vacío.", columna)
		}
	}
	textos := map[string]string{}
	for _, letra := range letrasDeOpcion {
		columna := "opcion_" + letra
		if fila.Vacia(columna) {
			a.bloquea(fila, columna, reglaExamenObligatorio, "Una pregunta de examen tiene exactamente cuatro opciones: falta «%s».", columna)
			continue
		}
		clave := strings.ToLower(fila.Texto(columna))
		if otra, repetida := textos[clave]; repetida {
			a.bloquea(fila, columna, reglaExamenOpciones, "La opción %s repite el texto de la opción %s.", strings.ToUpper(letra), otra)
		}
		textos[clave] = strings.ToUpper(letra)
	}

	// X03: la correcta es una letra A–D.
	if !strings.Contains("ABCD", fila.Texto("correcta")) || len(fila.Texto("correcta")) != 1 {
		a.bloquea(fila, "correcta", reglaExamenCorrecta, "«correcta» debe ser una de A, B, C o D y dice «%s».", fila.Texto("correcta"))
	}

	// X05: estado y marca de demostración.
	if !estadoEditorialValido(fila.Texto("estado_editorial")) {
		a.bloquea(fila, "estado_editorial", reglaExamenEstado,
			"El estado «%s» no existe. Usa Borrador, Listo para revisión, Observado, Validado o Retirado.", fila.Texto("estado_editorial"))
	}
	if valor := fila.Texto("es_demo"); valor != textoSi && valor != textoNo {
		a.bloquea(fila, "es_demo", reglaExamenEstado, "«es_demo» solo admite «Sí» o «No» y dice «%s».", valor)
	}

	// X07: Validado exige revisión real y este archivo no tiene hoja VALIDACION (misma lógica que K16).
	if fila.Texto("estado_editorial") == model.EditorialValidado {
		a.bloquea(fila, "estado_editorial", reglaExamenValidado,
			"Una pregunta «Validado» necesita la revisión real de un especialista, y este archivo no tiene hoja VALIDACION. "+
				"Cárgala como Borrador o Listo para revisión.")
	}

	// X08: dificultad y tiempo, opcionales pero con formato.
	if dificultad := fila.Texto("dificultad_estimada"); dificultad != "" {
		if _, err := motor.DificultadInicial(dificultad, false); err != nil {
			a.bloquea(fila, "dificultad_estimada", reglaExamenDificultad, "La dificultad «%s» no existe. Usa Básica, Intermedia o Avanzada.", dificultad)
		}
	}
	if !fila.Vacia("tiempo_estimado_s") {
		if segundos, esEntero := fila.Entero("tiempo_estimado_s"); !esEntero || segundos < 1 {
			a.bloquea(fila, "tiempo_estimado_s", reglaExamenDificultad, "«tiempo_estimado_s» debe ser un entero positivo y dice «%s».", fila.Texto("tiempo_estimado_s"))
		}
	}

	// X09: pregunta_origen, opcional, con la forma de un código de pregunta de caso (PRE-0034).
	if origen := fila.Texto("pregunta_origen"); origen != "" && !patronDeOrigen.MatchString(origen) {
		a.bloquea(fila, "pregunta_origen", reglaExamenOrigen,
			"El origen «%s» no tiene la forma PRE-0034 (el código de la pregunta de caso de la que se reformuló).", origen)
	}

	// X06: las referencias a competencia y a errores se comprueban contra la base más tarde.
	if !fila.Vacia("competencia_rev") {
		*referencias = append(*referencias, referenciaExterna{
			hoja: hojaExamen, columna: "competencia_rev", clave: fila.Texto("competencia_rev"),
			regla: reglaExamenReferencia, fila: fila.Numero, quien: fila.Clave,
		})
	}
	for _, letra := range letrasDeOpcion {
		if claveDeError := fila.Texto("error_" + letra); claveDeError != "" {
			*referencias = append(*referencias, referenciaExterna{
				hoja: hojaExamen, columna: "error_" + letra, clave: claveDeError,
				regla: reglaExamenReferencia, fila: fila.Numero, quien: fila.Clave,
			})
		}
	}
}

// estadoEditorialValido dice si un estado editorial está en la lista del banco.
func estadoEditorialValido(estado string) bool {
	switch estado {
	case model.EditorialBorrador, model.EditorialListoParaRevision, model.EditorialObservado,
		model.EditorialValidado, model.EditorialRetirado:
		return true
	}
	return false
}

// mapearExamen convierte las filas de PREGUNTAS_EXAMEN en entidades del banco.
//
// Parámetro: libro, ya validado. Devuelve un banco con preguntas, opciones, variantes y vínculos.
// Por cada fila crea: una pregunta (formato «Examen», sin nodo), cuatro opciones (OPE-0001-A…),
// una variante «Estándar» (VAE-0001-v01) y un vínculo «Principal» a la competencia (VIE-0001-v01).
func mapearExamen(libro *Libro) model.Banco {
	var banco model.Banco
	for _, fila := range libro.Hoja(hojaExamen).Filas {
		version := versionDe(fila, "id_pregunta", "", "")
		banco.Preguntas = append(banco.Preguntas, model.Pregunta{
			Version:           version,
			Enunciado:         fila.Texto("enunciado"),
			Formato:           formatoExamen,
			Explicacion:       fila.Texto("explicacion"),
			Retroalimentacion: fila.Opcional("retroalimentacion"),
			ModoDatos:         modoDatosExamen,
			Fuente:            fila.Opcional("fuente_opcional"),
			OrigenCodigo:      fila.Opcional("pregunta_origen"),
		})

		correcta := fila.Texto("correcta")
		for orden, letra := range letrasDeOpcion {
			mayuscula := strings.ToUpper(letra)
			banco.Opciones = append(banco.Opciones, model.Opcion{
				ClaveExcel:           fmt.Sprintf("OPE-%s-v%02d-%s", numeroDeExamen(version.Codigo), version.Version, mayuscula),
				PreguntaClave:        version.ClaveExcel,
				Orden:                orden + 1,
				Texto:                fila.Texto("opcion_" + letra),
				EsCorrecta:           mayuscula == correcta,
				Explicacion:          fila.Opcional("explicacion_" + letra),
				ErrorPrincipalClave:  fila.Opcional("error_" + letra),
				ErrorSecundarioClave: nil,
			})
		}

		dificultad := fila.Texto("dificultad_estimada")
		if dificultad == "" {
			dificultad = motor.DificultadEditorialIntermedia
		}
		inicial, _ := motor.DificultadInicial(dificultad, false) // ya validada en X08
		tiempo := enteroOpcional(fila, "tiempo_estimado_s")
		if tiempo == nil {
			segundos := tiempoDeExamenPorDefecto
			tiempo = &segundos
		}
		claveVariante := fmt.Sprintf("VAE-%s-v%02d", numeroDeExamen(version.Codigo), version.Version)
		banco.Variantes = append(banco.Variantes, model.Variante{
			Version: model.Version{
				Codigo: "VAE-" + numeroDeExamen(version.Codigo), Version: version.Version, ClaveExcel: claveVariante,
				EstadoEditorial: version.EstadoEditorial, EsDemo: version.EsDemo,
			},
			PreguntaClave:       version.ClaveExcel,
			Nombre:              nombreVarianteExamen,
			DificultadEditorial: dificultad,
			DificultadMotor:     inicial,
			TiempoEstimadoS:     tiempo,
			PideConfianza:       true,
			PermiteNoSe:         true,
		})

		preguntaClave := version.ClaveExcel
		banco.Vinculos = append(banco.Vinculos, model.VinculoRecurso{
			ClaveExcel:    fmt.Sprintf("VIE-%s-v%02d", numeroDeExamen(version.Codigo), version.Version),
			RecursoClave:  fila.Texto("competencia_rev"),
			Rol:           rolCompetencia,
			PreguntaClave: &preguntaClave,
		})
	}
	return banco
}

// numeroDeExamen devuelve la parte numérica de un id de examen (EXA-0001 → 0001).
func numeroDeExamen(codigo string) string {
	return strings.TrimPrefix(codigo, "EXA-")
}

// filtrarExamenPorEntorno deja en el banco de examen solo lo que puede cargarse en un entorno.
//
// Parámetros: banco completo; entorno. Devuelve el banco filtrado: en «demo» tal cual; en «prod»
// solo las preguntas con es_demo = No y estado «Validado», con sus opciones, variante y vínculo.
func filtrarExamenPorEntorno(banco model.Banco, entorno string) model.Banco {
	if entorno != config.EntornoProd {
		return banco
	}
	var filtrado model.Banco
	dentro := map[string]bool{}
	for _, pregunta := range banco.Preguntas {
		if !pregunta.EsDemo && pregunta.EstadoEditorial == model.EditorialValidado {
			dentro[pregunta.ClaveExcel] = true
			filtrado.Preguntas = append(filtrado.Preguntas, pregunta)
		}
	}
	for _, opcion := range banco.Opciones {
		if dentro[opcion.PreguntaClave] {
			filtrado.Opciones = append(filtrado.Opciones, opcion)
		}
	}
	for _, variante := range banco.Variantes {
		if dentro[variante.PreguntaClave] {
			filtrado.Variantes = append(filtrado.Variantes, variante)
		}
	}
	for _, vinculo := range banco.Vinculos {
		if vinculo.PreguntaClave != nil && dentro[*vinculo.PreguntaClave] {
			filtrado.Vinculos = append(filtrado.Vinculos, vinculo)
		}
	}
	return filtrado
}

// ValidarReferencias comprueba que las competencias y los errores citados por el banco de examen
// existan en la base.
//
// Parámetro: recursos, las claves de recurso (COM-0009-v02, ERR-0001-v01) que ya están en la base.
// Registra un bloqueo por cada referencia que no existe. No hace nada si el banco no es de examen.
// Existe porque el archivo de examen no trae competencias ni errores: los cita, y una cita rota
// haría fallar la carga a medias (vínculo sin recurso). Mejor decirlo antes, con fila y columna.
func (r *Resultado) ValidarReferencias(recursos map[string]bool) {
	for _, referencia := range r.referencias {
		if recursos[referencia.clave] {
			continue
		}
		r.Hallazgos = append(r.Hallazgos, model.Hallazgo{
			Severidad: model.SeveridadBloquea, Hoja: referencia.hoja, Fila: referencia.fila,
			Columna: referencia.columna, Regla: referencia.regla, Clave: referencia.quien,
			Mensaje: fmt.Sprintf("«%s» no existe en la base. Carga primero el banco de casos o corrige la clave.", referencia.clave),
		})
	}
	r.Hallazgos = ordenar(r.Hallazgos)
}
