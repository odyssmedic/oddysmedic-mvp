// Comando generar_banco_examen: escribe el Excel de EJEMPLO con preguntas tipo examen.
//
// Capa: arranque (herramienta de línea de comandos, no forma parte de la API).
// Responsabilidad: producir docs/banco_examen_ejemplo.xlsx, un archivo de muestra para probar el
// refuerzo tipo examen (D-45) mientras llega el banco real del ENAM. Cada pregunta es una
// REFORMULACIÓN de una pregunta de caso que ya está en docs/banco.xlsx: mismas ideas, mismas
// explicaciones, ninguna afirmación clínica nueva. Todas salen como es_demo = Sí y estado Borrador.
//
// Uso (desde src/back):
//
//	go run ./cmd/generar_banco_examen -salida ../../docs/banco_examen_ejemplo.xlsx
//
// Es un generador y no un archivo hecho a mano para que el ejemplo sea reproducible y revisable
// en el repositorio: el contenido está aquí, en texto plano.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/xuri/excelize/v2"
)

// opcion es una alternativa de una pregunta de examen.
type opcion struct {
	texto       string
	explicacion string
	error       string // clave del error probable (ERR-0007-v01); vacío si no aplica
}

// pregunta es una fila de PREGUNTAS_EXAMEN.
type pregunta struct {
	id          string
	competencia string // clave de la competencia en la base (COM-0009-v02)
	enunciado   string
	opciones    [4]opcion
	correcta    string // A, B, C o D
	explicacion string
	retro       string
	origen      string // pregunta del banco de casos de la que se reformuló
	dificultad  string
	tiempo      int
}

// preguntas son los ejemplos. El texto de explicaciones y «para recordar» es el de la pregunta
// de origen; solo cambia el enunciado (para que se entienda sin el caso) y el orden de las opciones.
var preguntas = []pregunta{
	{
		id: "EXA-0001", competencia: "COM-0009-v02", origen: "PRE-0034", dificultad: "Intermedia", tiempo: 75, correcta: "B",
		enunciado: "Una persona con diabetes tiene hipertensión y albuminuria A3. ¿Qué estrategia de tratamiento es más adecuada?",
		opciones: [4]opcion{
			{"Combinar IECA y ARA-II desde el inicio", "Aumenta daño renal e hiperpotasemia sin beneficio suficiente.", "ERR-0007-v01"},
			{"Iniciar un IECA o ARA-II y monitorizar creatinina y potasio", "Aborda presión y protección renal con vigilancia de seguridad.", ""},
			{"Usar solo amlodipino e ignorar la albuminuria si baja la presión", "No aborda la indicación específica de bloqueo del sistema.", "ERR-0011-v01"},
			{"Posponer el tratamiento porque la HbA1c está en objetivo", "Confunde control glucémico con protección orgánica.", "ERR-0011-v01"},
		},
		explicacion: "En diabetes, hipertensión y albuminuria marcada se indica un IECA o ARA-II, con titulación tolerada y vigilancia; no se combinan ambos.",
		retro:       "Vincula la elección al órgano diana y revisa las variables que pueden hacer inseguro el fármaco antes y después de iniciarlo.",
	},
	{
		id: "EXA-0002", competencia: "COM-0009-v02", origen: "PRE-0036", dificultad: "Intermedia", tiempo: 75, correcta: "C",
		enunciado: "Una persona con diabetes y albuminuria residual tolera el bloqueo del sistema renina-angiotensina (recibe losartán). ¿Qué adición ofrece protección renal específica?",
		opciones: [4]opcion{
			{"Un IECA añadido a losartán", "La doble inhibición no es la estrategia indicada.", "ERR-0007-v01"},
			{"Ninguna intervención mientras no aparezcan síntomas", "El riesgo orgánico existe sin síntomas.", "ERR-0011-v01"},
			{"Un SGLT2 con beneficio renal demostrado", "Existe indicación por ERC, aunque la HbA1c sea satisfactoria.", ""},
			{"Una sulfonilurea para llevar la HbA1c por debajo de 6%", "No aporta el beneficio renal buscado y aumenta hipoglucemia.", "ERR-0007-v01"},
		},
		explicacion: "La TFGe y la albuminuria permiten plantear SGLT2 por protección renal. La elección exige revisar riesgos y explicar cuándo pausar temporalmente el fármaco.",
		retro:       "Distingue el objetivo glucémico del renal. Prioriza intervenciones que reduzcan progresión y verifica condiciones de uso seguro.",
	},
	{
		id: "EXA-0003", competencia: "COM-0008-v02", origen: "PRE-0070", dificultad: "Avanzada", tiempo: 90, correcta: "A",
		enunciado: "Una persona mayor asintomática tiene TSH persistentemente menor de 10 mIU/L, T4 libre normal y anti-TPO positivos. ¿Qué conducta es más razonable?",
		opciones: [4]opcion{
			{"Vigilar sin tratamiento rutinario y controlar TSH/T4 libre periódicamente", "Integra edad, ausencia de síntomas, magnitud de TSH y riesgo de sobretratamiento.", ""},
			{"Iniciar levotiroxina solo porque los anti-TPO son positivos", "La positividad apoya enfermedad tiroidea, pero no obliga a tratar TSH <10 en una persona mayor asintomática.", "ERR-0007-v01"},
			{"Indicar triyodotironina como primera elección", "No es tratamiento de primera línea para este escenario.", "ERR-0007-v01"},
			{"Dar de alta sin nuevos controles porque la T4 libre es normal", "La persistencia y los anti-TPO justifican seguimiento.", "ERR-0011-v01"},
		},
		explicacion: "En una persona mayor asintomática con TSH persistentemente menor de 10 mIU/L, el beneficio de iniciar levotiroxina es incierto y el sobretratamiento puede causar daño. La vigilancia periódica es una opción razonable; la positividad de anti-TPO orienta la frecuencia del seguimiento, no obliga por sí sola a tratar.",
		retro:       "Equilibra la magnitud de la TSH, la edad, los síntomas y el riesgo de sobretratamiento. Un anticuerpo positivo aumenta la probabilidad de enfermedad tiroidea, pero no sustituye esa valoración clínica.",
	},
	{
		id: "EXA-0004", competencia: "COM-0006-v02", origen: "PRE-0096", dificultad: "Intermedia", tiempo: 75, correcta: "D",
		enunciado: "Un paciente tiene sodio bajo con glucosa normal, osmolalidad sérica reducida y osmolalidad urinaria mayor de 100 mOsm/kg. ¿Cómo se clasifica mejor esta hiponatremia?",
		opciones: [4]opcion{
			{"Pseudohiponatremia isotónica", "La osmolalidad sérica está reducida, por lo que no es pseudohiponatremia.", ""},
			{"Hiponatremia por exceso de glucosa", "La glucosa es normal y no explica el sodio.", ""},
			{"Polidipsia primaria con orina máximamente diluida", "La orina está concentrada, no diluida.", ""},
			{"Hiponatremia hipotónica con orina inapropiadamente concentrada", "La osmolalidad sérica baja confirma hipotonicidad y la orina >100 mOsm/kg indica actividad de vasopresina.", ""},
		},
		explicacion: "El sodio bajo con osmolalidad sérica reducida confirma hiponatremia hipotónica. Una orina con osmolalidad >100 mOsm/kg indica que la excreción de agua no está máximamente diluida y que existe actividad de vasopresina.",
		retro:       "Primero confirma que el problema sea realmente hipotónico; después pregunta si el riñón está suprimiendo la concentración urinaria como debería.",
	},
	{
		id: "EXA-0005", competencia: "COM-0005-v02", origen: "PRE-0076", dificultad: "Intermedia", tiempo: 75, correcta: "A",
		enunciado: "Una persona con hipotiroidismo central, por una lesión hipofisaria, va a iniciar levotiroxina. ¿Qué evaluación es prioritaria antes de empezarla?",
		opciones: [4]opcion{
			{"Cortisol sérico a las 8–9 AM", "Es la evaluación inicial recomendada de reserva adrenal central antes de iniciar levotiroxina.", ""},
			{"Repetir la TSH en seis meses", "La TSH no resuelve la seguridad del eje adrenal ni excluye hipotiroidismo central.", "ERR-0014-v01"},
			{"Ecografía tiroidea", "No evalúa el eje corticotropo y no es necesaria para explicar este patrón central.", ""},
			{"Calcio urinario de 24 horas", "No responde a la prioridad endocrina de esta situación.", ""},
		},
		explicacion: "En hipotiroidismo central se debe valorar insuficiencia adrenal antes de iniciar levotiroxina; un cortisol de 8–9 AM es una prueba inicial apropiada. Si no puede evaluarse a tiempo y existe sospecha, se requiere cobertura glucocorticoide.",
		retro:       "No trates un eje sin revisar el otro cuando la lesión es hipofisaria. Antes de aportar hormona tiroidea, confirma que el paciente pueda responder al aumento de demanda metabólica.",
	},
	{
		id: "EXA-0006", competencia: "COM-0007-v02", origen: "PRE-0009", dificultad: "Intermedia", tiempo: 60, correcta: "C",
		enunciado: "En una cetoacidosis diabética, se inicia cristaloide isotónico y el potasio sérico es inferior a 3,5 mmol/L. ¿Qué debe priorizarse antes de la infusión de insulina?",
		opciones: [4]opcion{
			{"Esperar cetonas urinarias antes de decidir", "Ya hay pruebas suficientes y la demora perjudica.", "ERR-0006-v01"},
			{"Iniciar insulina inmediatamente y reponer potasio después", "Ignora el riesgo inmediato de K bajo.", "ERR-0007-v01"},
			{"Reponer potasio con monitorización y diferir insulina hasta corregirlo", "La insulina puede agravar hipopotasemia y provocar arritmia.", ""},
			{"Administrar bicarbonato antes de potasio", "No corresponde como prioridad con este pH.", "ERR-0007-v01"},
		},
		explicacion: "El consenso 2024 aconseja diferir insulina con K inferior a 3.5 mmol/L hasta superar ese umbral mediante reposición monitorizada.",
		retro:       "Antes de iniciar insulina, identifica qué electrolito puede descender con rapidez y aumentar el riesgo arrítmico.",
	},
	{
		id: "EXA-0007", competencia: "COM-0010-v02", origen: "PRE-0007", dificultad: "Básica", tiempo: 60, correcta: "D",
		enunciado: "En una persona con diabetes tipo 2 ya se estimó la TFGe. ¿Qué medición debe añadirse para completar el cribado renal preventivo?",
		opciones: [4]opcion{
			{"Urocultivo como único cribado", "Busca infección y no daño renal temprano.", "ERR-0009-v01"},
			{"Ecografía como sustituto de la albuminuria", "La anatomía no sustituye el cribado bioquímico.", "ERR-0009-v01"},
			{"Ninguna mientras no exista edema", "Puede haber daño renal asintomático.", "ERR-0011-v01"},
			{"Cociente albúmina/creatinina en muestra de orina", "Complementa la valoración funcional renal.", ""},
		},
		explicacion: "DM2 requiere evaluación de TFGe y albuminuria desde el diagnóstico. El seguimiento no debe posponer un cribado omitido; resultados anormales requieren valorar persistencia.",
		retro:       "El daño renal diabético puede ser silencioso. Revisa qué dimensión evalúa la TFGe y cuál falta para detectar albuminuria.",
	},
	{
		id: "EXA-0008", competencia: "COM-0004-v02", origen: "PRE-0097", dificultad: "Avanzada", tiempo: 90, correcta: "B",
		enunciado: "Un paciente con hiponatremia hipotónica tiene euvolemia clínica, orina concentrada y sodio urinario elevado. ¿Qué debe comprobarse antes de etiquetar SIAD?",
		opciones: [4]opcion{
			{"Medir ADH plasmática y diagnosticar SIAD si está elevada", "La medición de vasopresina no es necesaria ni recomendada para confirmar SIAD.", "ERR-0020-v01"},
			{"Excluir insuficiencia adrenal, disfunción tiroidea relevante, insuficiencia renal y diuréticos", "SIAD requiere excluir otras causas de hiponatremia hipotónica con patrón similar.", ""},
			{"Diagnosticar SIAD únicamente por sodio urinario >30 mmol/L", "El sodio urinario debe integrarse con hipotonicidad, osmolalidad urinaria, volemia y exclusiones.", "ERR-0020-v01"},
			{"Excluir solo insuficiencia renal", "Quedarían imitadores relevantes como insuficiencia adrenal y enfermedad tiroidea grave.", ""},
		},
		explicacion: "SIAD es un diagnóstico de exclusión. Deben excluirse insuficiencia adrenal, disfunción tiroidea clínicamente relevante, insuficiencia renal, diuréticos y otras causas de hiponatremia hipotónica antes de atribuirla a secreción/acción inapropiada de vasopresina.",
		retro:       "Un patrón compatible no equivale todavía a diagnóstico definitivo. Busca los imitadores capaces de producir la misma retención de agua.",
	},
}

// encabezados son las columnas de PREGUNTAS_EXAMEN, en orden (ver docs/DICCIONARIO_PREGUNTAS_EXAMEN.md).
var encabezados = []string{
	"pregunta_rev", "id_pregunta", "version", "competencia_rev", "enunciado",
	"opcion_a", "opcion_b", "opcion_c", "opcion_d", "correcta",
	"explicacion_a", "explicacion_b", "explicacion_c", "explicacion_d",
	"error_a", "error_b", "error_c", "error_d",
	"explicacion", "retroalimentacion", "fuente_opcional", "pregunta_origen", "estado_editorial", "es_demo", "nota",
	"dificultad_estimada", "tiempo_estimado_s",
}

func main() {
	salida := flag.String("salida", "banco_examen_ejemplo.xlsx", "ruta del .xlsx que se escribe")
	flag.Parse()
	if err := escribir(*salida); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Printf("escrito %s con %d preguntas\n", *salida, len(preguntas))
}

// escribir arma el libro (una hoja LEEME y la hoja PREGUNTAS_EXAMEN) y lo guarda.
//
// Parámetro: ruta del archivo. Errores: no se pudo escribir.
func escribir(ruta string) error {
	libro := excelize.NewFile()
	defer libro.Close()

	leeme := "LEEME"
	libro.SetSheetName("Sheet1", leeme)
	lineas := []string{
		"Banco de preguntas tipo examen — EJEMPLO TÉCNICO",
		"Estas preguntas son reformulaciones de preguntas de caso del banco actual, sin afirmaciones clínicas nuevas.",
		"Todas están como es_demo = Sí y estado Borrador: pendientes de reemplazo por el banco ENAM y de validación médica.",
		"La hoja PREGUNTAS_EXAMEN se carga igual que el banco de casos (/admin/carga o cmd/importer).",
		"Las columnas se describen en docs/DICCIONARIO_PREGUNTAS_EXAMEN.md. Las claves de competencia y de error deben existir ya en la base.",
	}
	for i, linea := range lineas {
		celda, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := libro.SetCellValue(leeme, celda, linea); err != nil {
			return err
		}
	}

	hoja := "PREGUNTAS_EXAMEN"
	if _, err := libro.NewSheet(hoja); err != nil {
		return err
	}
	for columna, encabezado := range encabezados {
		celda, _ := excelize.CoordinatesToCellName(columna+1, 1)
		if err := libro.SetCellValue(hoja, celda, encabezado); err != nil {
			return err
		}
	}
	for fila, p := range preguntas {
		valores := map[string]any{
			"pregunta_rev": p.id + "-v01", "id_pregunta": p.id, "version": 1, "competencia_rev": p.competencia,
			"enunciado": p.enunciado, "correcta": p.correcta, "explicacion": p.explicacion, "retroalimentacion": p.retro,
			// Sin fuente real (ENAM, etc.): la interfaz dirá «Práctica basada en el caso de <paciente>»
			// a partir de pregunta_origen (D-49).
			"fuente_opcional": "", "pregunta_origen": p.origen,
			"estado_editorial": "Borrador", "es_demo": "Sí",
			"nota":                "Ejemplo técnico, pendiente de reemplazo por ENAM. Origen: " + p.origen + ".",
			"dificultad_estimada": p.dificultad, "tiempo_estimado_s": p.tiempo,
		}
		for i, letra := range []string{"a", "b", "c", "d"} {
			valores["opcion_"+letra] = p.opciones[i].texto
			valores["explicacion_"+letra] = p.opciones[i].explicacion
			valores["error_"+letra] = p.opciones[i].error
		}
		for columna, encabezado := range encabezados {
			celda, _ := excelize.CoordinatesToCellName(columna+1, fila+2)
			if err := libro.SetCellValue(hoja, celda, valores[encabezado]); err != nil {
				return err
			}
		}
	}
	return libro.SaveAs(ruta)
}
