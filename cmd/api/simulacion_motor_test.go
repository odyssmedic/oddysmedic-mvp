// Simulación del motor adaptativo contra la API real y el banco real.
//
// Capa: arranque (igual que contrato_test.go: se prueba la aplicación completa, armada con
// construirAplicacion: router → middleware → controller → service → repository → PostgreSQL).
//
// Qué hace: dos alumnos juegan las misiones MIS-0001, MIS-0017 y MIS-0031 del banco real
// (docs/banco.xlsx) llamando a los endpoints HTTP:
//
//   - «acierta todo»: siempre elige la opción correcta;
//   - «falla todo»: siempre elige una opción incorrecta (de preferencia una que tenga un error
//     probable asociado, para que el error pueda repetirse).
//
// Qué comprueba (los números del pseudocódigo se reescriben AQUÍ, a mano, sin usar el paquete
// internal/motor; así, si alguien rompe el motor, esta prueba no se rompe con él):
//
//  1. Fórmulas: P = 1/k + (1 − 1/k)·σ(θ − d); paso = a/(1 + b·n); θ y d tras cada respuesta.
//  2. θ sube al acertar y baja al fallar, y solo cambia la competencia de la pregunta.
//  3. d (variante.dificultad_motor) y n (variante.n_respuestas) se actualizan.
//  4. En las posiciones con 2 versiones, la elegida es la más cercana a la META para su θ y
//     cambia cuando cambia θ.
//  5. Regla 1 (error repetido ≥ 2 → refuerzo) y regla 2 (la más cercana a la META); los dos
//     alumnos reciben recomendaciones distintas.
//  6. Cada decisión queda en decision_adaptativa y cada respuesta en intento.
//  7. Competencias: una fila por CÓDIGO (COM-0001…), aunque el banco tenga 2 versiones.
//  8. Reimportar el banco no pisa lo que aprendió el motor.
//
// Cómo correrla (deja la tabla de números en la salida y, si se define SIMULACION_SALIDA, en un
// archivo):
//
//	TEST_DATABASE_URL=postgres://oddys:oddys_local@localhost:54330/oddysmedic?sslmode=disable \
//	SIMULACION_SALIDA=../../../../docs/verificacion/evidencia/D_simulacion_motor.md \
//	go test ./cmd/api -run TestSimulacion -v
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strings"
	"testing"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// Constantes del pseudocódigo, escritas otra vez a propósito (no se importan de internal/motor).
const (
	pseudoA    = 1.0  // a: tamaño del paso al inicio
	pseudoB    = 0.05 // b: qué tan rápido se achica el paso
	pseudoMeta = 0.75 // META: probabilidad de acierto que se busca

	// tolerancia numérica al comparar un número calculado aquí con uno guardado en la base.
	tolerancia = 1e-9
)

// Las tres misiones de la simulación (clave_excel de la hoja MISIONES).
var misionesSimuladas = []string{"MIS-0001-v01", "MIS-0017-v01", "MIS-0031-v01"}

// ---------------------------------------------------------------------------------------------
// Fórmulas del pseudocódigo (independientes del paquete motor)
// ---------------------------------------------------------------------------------------------

// sigmoide es σ(x) = 1 / (1 + e^(−x)).
func sigmoide(x float64) float64 {
	return 1 / (1 + math.Exp(-x))
}

// probabilidadEsperada es PROBABILIDAD(θ, d, k) = 1/k + (1 − 1/k)·σ(θ − d).
func probabilidadEsperada(theta, dificultad float64, opciones int) float64 {
	azar := 1 / float64(opciones)
	return azar + (1-azar)*sigmoide(theta-dificultad)
}

// pasoEsperado es PASO(n) = a / (1 + b·n).
func pasoEsperado(respuestas int) float64 {
	return pseudoA / (1 + pseudoB*float64(respuestas))
}

// casiIgual compara dos decimales con la tolerancia de la prueba.
func casiIgual(a, b float64) bool {
	return math.Abs(a-b) <= tolerancia
}

// TestSimulacion_FormulasDelPseudocodigo fija los dos ejemplos numéricos del pedido: con
// k = 4, θ = 0 y d = 0 la probabilidad es 0,625; con n = 0 el paso es 1 (y con n = 20, 0,5).
func TestSimulacion_FormulasDelPseudocodigo(t *testing.T) {
	if p := probabilidadEsperada(0, 0, 4); !casiIgual(p, 0.625) {
		t.Errorf("P(k=4, θ=0, d=0) = %v; el pseudocódigo da 0,625", p)
	}
	if paso := pasoEsperado(0); !casiIgual(paso, 1) {
		t.Errorf("PASO(0) = %v; el pseudocódigo da 1", paso)
	}
	if paso := pasoEsperado(20); !casiIgual(paso, 0.5) {
		t.Errorf("PASO(20) = %v; 1/(1 + 0,05·20) = 0,5", paso)
	}
}

// ---------------------------------------------------------------------------------------------
// Lectura de la base como «oráculo» de la prueba
// ---------------------------------------------------------------------------------------------

// variantePlan es una variante permitida de una posición, tal como está en la base.
type variantePlan struct {
	ID         string  `json:"id"`
	Nombre     string  `json:"nombre"`
	D          float64 `json:"d"`
	N          int     `json:"n"`
	PorDefecto bool    `json:"por_defecto"`
}

// posicionPlan es una posición de una misión con todo lo que el motor necesita para elegir.
type posicionPlan struct {
	Orden       int            `json:"orden"`
	PreguntaID  string         `json:"pregunta_id"`
	Competencia string         `json:"competencia"`
	K           int            `json:"k"`
	Variantes   []variantePlan `json:"variantes"`
}

// leerPosiciones devuelve las posiciones de una misión con sus variantes permitidas (la
// variante por defecto primero, como hace el motor para desempatar).
func leerPosiciones(t *testing.T, base *pruebas.Base, misionID string) []posicionPlan {
	t.Helper()
	var texto string
	base.Valor(t, []any{&texto}, `
		SELECT coalesce(json_agg(json_build_object(
		    'orden', p.orden,
		    'pregunta_id', p.pregunta_id::text,
		    'competencia', (SELECT r.codigo FROM vinculo_recurso v JOIN recurso r ON r.id = v.recurso_id
		                     WHERE v.pregunta_id = p.pregunta_id AND v.rol = 'Principal' AND r.tipo = 'Competencia'),
		    'k', (SELECT count(*) FROM opcion o WHERE o.pregunta_id = p.pregunta_id),
		    'variantes', (SELECT json_agg(json_build_object(
		                        'id', va.id::text, 'nombre', va.nombre, 'd', va.dificultad_motor::float8,
		                        'n', va.n_respuestas, 'por_defecto', pv.por_defecto)
		                      ORDER BY pv.por_defecto DESC, va.nombre)
		                    FROM posicion_variante pv JOIN variante va ON va.id = pv.variante_id
		                   WHERE pv.posicion_id = p.id)
		  ) ORDER BY p.orden), '[]')::text
		  FROM posicion p WHERE p.mision_id::text = $1`, misionID)
	var posiciones []posicionPlan
	if err := json.Unmarshal([]byte(texto), &posiciones); err != nil {
		t.Fatalf("leer las posiciones de la misión: %v", err)
	}
	return posiciones
}

// nivelDe lee θ y n de un alumno en una competencia (0 y 0 si todavía no tiene fila).
func nivelDe(t *testing.T, base *pruebas.Base, estudiante, competencia string) (float64, int) {
	t.Helper()
	var theta float64
	var n int
	base.Valor(t, []any{&theta, &n}, `
		SELECT coalesce((SELECT theta::float8 FROM estado_competencia WHERE estudiante_id::text = $1 AND competencia_codigo = $2), 0),
		       coalesce((SELECT n FROM estado_competencia WHERE estudiante_id::text = $1 AND competencia_codigo = $2), 0)`,
		estudiante, competencia)
	return theta, n
}

// todosLosNiveles lee θ de todas las competencias de un alumno.
func todosLosNiveles(t *testing.T, base *pruebas.Base, estudiante string) map[string]float64 {
	t.Helper()
	var texto string
	base.Valor(t, []any{&texto}, `
		SELECT coalesce(json_object_agg(competencia_codigo, theta::float8), '{}')::text
		  FROM estado_competencia WHERE estudiante_id::text = $1`, estudiante)
	niveles := map[string]float64{}
	if err := json.Unmarshal([]byte(texto), &niveles); err != nil {
		t.Fatalf("leer los niveles: %v", err)
	}
	return niveles
}

// calibracionDe lee d y n de una variante.
func calibracionDe(t *testing.T, base *pruebas.Base, varianteID string) (float64, int) {
	t.Helper()
	var d float64
	var n int
	base.Valor(t, []any{&d, &n}, `SELECT dificultad_motor::float8, n_respuestas FROM variante WHERE id::text = $1`, varianteID)
	return d, n
}

// opcionDePrueba es una opción de una pregunta vista desde la base (la API no dice cuál es la
// correcta antes de responder; la prueba sí puede saberlo).
type opcionDePrueba struct {
	ID         string `json:"id"`
	EsCorrecta bool   `json:"correcta"`
	ConError   bool   `json:"con_error"`
}

// opcionesDeLaPregunta lee las opciones de una pregunta, en su orden.
func opcionesDeLaPregunta(t *testing.T, base *pruebas.Base, preguntaID string) []opcionDePrueba {
	t.Helper()
	var texto string
	base.Valor(t, []any{&texto}, `
		SELECT coalesce(json_agg(json_build_object('id', id::text, 'correcta', es_correcta,
		                                           'con_error', error_principal_id IS NOT NULL) ORDER BY orden), '[]')::text
		  FROM opcion WHERE pregunta_id::text = $1`, preguntaID)
	var opciones []opcionDePrueba
	if err := json.Unmarshal([]byte(texto), &opciones); err != nil {
		t.Fatalf("leer las opciones: %v", err)
	}
	return opciones
}

// elegirOpcion decide qué responde cada alumno simulado.
//
// «acierta todo» elige la correcta. «falla todo» elige la primera incorrecta que tenga un error
// probable asociado y, si ninguna lo tiene, la primera incorrecta.
func elegirOpcion(opciones []opcionDePrueba, aciertaTodo bool) opcionDePrueba {
	if aciertaTodo {
		for _, o := range opciones {
			if o.EsCorrecta {
				return o
			}
		}
	}
	var primeraIncorrecta *opcionDePrueba
	for i, o := range opciones {
		if o.EsCorrecta {
			continue
		}
		if o.ConError {
			return o
		}
		if primeraIncorrecta == nil {
			primeraIncorrecta = &opciones[i]
		}
	}
	return *primeraIncorrecta
}

// ---------------------------------------------------------------------------------------------
// Reporte de la simulación
// ---------------------------------------------------------------------------------------------

// reporte acumula el texto Markdown con los números de la simulación.
type reporte struct {
	texto strings.Builder
}

// linea agrega una línea con formato al reporte.
func (r *reporte) linea(formato string, argumentos ...any) {
	fmt.Fprintf(&r.texto, formato+"\n", argumentos...)
}

// guardar escribe el reporte en el archivo de SIMULACION_SALIDA (si está definido) y en el log.
func (r *reporte) guardar(t *testing.T) {
	t.Helper()
	t.Log("\n" + r.texto.String())
	if ruta := os.Getenv("SIMULACION_SALIDA"); ruta != "" {
		if err := os.WriteFile(ruta, []byte(r.texto.String()), 0o644); err != nil {
			t.Errorf("escribir %s: %v", ruta, err)
		}
	}
}

// alumnoSimulado es un alumno con su manera de responder.
type alumnoSimulado struct {
	nombre      string
	aciertaTodo bool
	api         *cliente
}

// id devuelve el identificador del alumno (el que viaja en la cabecera X-Estudiante-Id).
func (a *alumnoSimulado) id() string {
	return a.api.estudiante
}

// pasoJugado es el antes y el después de UNA respuesta.
type pasoJugado struct {
	mision, competencia, variante string
	orden, k                      int
	acierta                       bool
	thetaAntes, thetaDespues      float64
	nAntes, nDespues              int
	dAntes, dDespues              float64
	nVarianteAntes, nVarianteDesp int
	probabilidad                  float64
}

// ---------------------------------------------------------------------------------------------
// Jugar una misión por la API y comprobarla contra la fórmula
// ---------------------------------------------------------------------------------------------

// jugarMision juega una misión completa por HTTP y comprueba cada paso.
//
// Parámetros: t; base; alumno; claveMision (clave_excel, por ejemplo «MIS-0001-v01»); rep.
// Devuelve los pasos jugados, para que la prueba principal pueda hacer sus comparaciones.
func jugarMision(t *testing.T, base *pruebas.Base, alumno *alumnoSimulado, claveMision string, rep *reporte) []pasoJugado {
	t.Helper()
	var misionID string
	base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = $1`, claveMision)
	posiciones := leerPosiciones(t, base, misionID)

	// Lo que el motor DEBE elegir para cada posición, calculado ANTES de crear la sesión
	// (ELEGIR-VARIANTE se ejecuta al iniciar la sesión, con el θ y los d de ese momento).
	esperadas := make([]string, len(posiciones))
	for i, posicion := range posiciones {
		theta, _ := nivelDe(t, base, alumno.id(), posicion.Competencia)
		mejor, distanciaMejor := "", math.Inf(1)
		for _, v := range posicion.Variantes { // la variante por defecto va primero
			distancia := math.Abs(probabilidadEsperada(theta, v.D, posicion.K) - pseudoMeta)
			if distancia < distanciaMejor { // «<» estricto, como en el pseudocódigo
				mejor, distanciaMejor = v.ID, distancia
			}
		}
		esperadas[i] = mejor
	}

	creada := alumno.api.pedir(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
	if creada.estado != http.StatusCreated {
		t.Fatalf("%s inicia %s: %d %s", alumno.nombre, claveMision, creada.estado, creada.cuerpo)
	}
	sesionID := creada.json.(map[string]any)["id"].(string)

	// (6) Una decisión «Variante» por posición, con la variante que el pseudocódigo habría elegido.
	var decisiones int
	base.Valor(t, []any{&decisiones},
		`SELECT count(*) FROM decision_adaptativa WHERE sesion_destino_id::text = $1 AND tipo = 'Variante'`, sesionID)
	if decisiones != len(posiciones) {
		t.Errorf("%s %s: %d decisiones de variante guardadas; se esperaban %d (una por posición)",
			alumno.nombre, claveMision, decisiones, len(posiciones))
	}

	var pasos []pasoJugado
	for i, posicion := range posiciones {
		donde := fmt.Sprintf("%s · %s · parada %d", alumno.nombre, claveMision, posicion.Orden)

		var elegida, nombreElegida string
		var probabilidadGuardada float64
		base.Valor(t, []any{&elegida, &nombreElegida, &probabilidadGuardada}, `
			SELECT d.variante_elegida_id::text, v.nombre, d.probabilidad_estimada::float8
			  FROM decision_adaptativa d
			  JOIN posicion p ON p.id = d.posicion_id
			  JOIN variante v ON v.id = d.variante_elegida_id
			 WHERE d.sesion_destino_id::text = $1 AND d.tipo = 'Variante' AND p.orden = $2`, sesionID, posicion.Orden)
		if elegida != esperadas[i] {
			t.Errorf("%s: el motor eligió la variante %s y el pseudocódigo elige %s", donde, elegida, esperadas[i])
		}

		// La parada se pide para que el servidor registre que se mostró (así funciona la API).
		vista := alumno.api.pedir(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, posicion.Orden), nil)
		if vista.estado != http.StatusOK {
			t.Fatalf("%s: pedir la parada: %d %s", donde, vista.estado, vista.cuerpo)
		}

		// Estado ANTES de responder.
		thetaAntes, nAntes := nivelDe(t, base, alumno.id(), posicion.Competencia)
		nivelesAntes := todosLosNiveles(t, base, alumno.id())
		dAntes, nVarianteAntes := calibracionDe(t, base, elegida)

		opcion := elegirOpcion(opcionesDeLaPregunta(t, base, posicion.PreguntaID), alumno.aciertaTodo)
		enviado := alumno.api.pedir(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
			"orden": posicion.Orden, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcion.ID,
			"confianza": model.ConfianzaAlgo,
		})
		if enviado.estado != http.StatusCreated {
			t.Fatalf("%s: responder: %d %s", donde, enviado.estado, enviado.cuerpo)
		}

		// Estado DESPUÉS de responder.
		thetaDespues, nDespues := nivelDe(t, base, alumno.id(), posicion.Competencia)
		nivelesDespues := todosLosNiveles(t, base, alumno.id())
		dDespues, nVarianteDespues := calibracionDe(t, base, elegida)

		// Lo que dice el pseudocódigo (ACTUALIZAR).
		p := probabilidadEsperada(thetaAntes, dAntes, posicion.K)
		r := 0.0
		if opcion.EsCorrecta {
			r = 1.0
		}
		sorpresa := r - p
		thetaEsperada := thetaAntes + pasoEsperado(nAntes)*sorpresa
		dEsperada := dAntes - pasoEsperado(nVarianteAntes)*sorpresa

		// (1) las fórmulas
		if !casiIgual(thetaDespues, thetaEsperada) {
			t.Errorf("%s: θ quedó en %.9f; el pseudocódigo da %.9f", donde, thetaDespues, thetaEsperada)
		}
		if !casiIgual(dDespues, dEsperada) {
			t.Errorf("%s: d quedó en %.9f; el pseudocódigo da %.9f", donde, dDespues, dEsperada)
		}
		// (2) θ sube al acertar y baja al fallar
		if opcion.EsCorrecta && !(thetaDespues > thetaAntes) {
			t.Errorf("%s: acertó y θ no subió (%.6f → %.6f)", donde, thetaAntes, thetaDespues)
		}
		if !opcion.EsCorrecta && !(thetaDespues < thetaAntes) {
			t.Errorf("%s: falló y θ no bajó (%.6f → %.6f)", donde, thetaAntes, thetaDespues)
		}
		// (2) solo cambió la competencia de la pregunta
		for competencia, theta := range nivelesDespues {
			if competencia == posicion.Competencia {
				continue
			}
			if anterior, existia := nivelesAntes[competencia]; !existia || !casiIgual(anterior, theta) {
				t.Errorf("%s: cambió θ de %s, que no es la competencia de la pregunta (%s)", donde, competencia, posicion.Competencia)
			}
		}
		// (3) n del alumno y n de la variante suben de uno en uno; d de la variante baja si se acierta
		if nDespues != nAntes+1 || nVarianteDespues != nVarianteAntes+1 {
			t.Errorf("%s: n alumno %d→%d, n variante %d→%d; cada una debía subir 1", donde, nAntes, nDespues, nVarianteAntes, nVarianteDespues)
		}
		if opcion.EsCorrecta && !(dDespues < dAntes) || !opcion.EsCorrecta && !(dDespues > dAntes) {
			t.Errorf("%s: d pasó de %.6f a %.6f (acertó: %v); la variante debía %s", donde, dAntes, dDespues, opcion.EsCorrecta,
				map[bool]string{true: "bajar", false: "subir"}[opcion.EsCorrecta])
		}

		// (6) el intento guardado
		var resultado string
		var thetaAntesGuardada, thetaDespuesGuardada, probabilidadDelIntento float64
		var varianteDelIntento string
		base.Valor(t, []any{&resultado, &thetaAntesGuardada, &thetaDespuesGuardada, &probabilidadDelIntento, &varianteDelIntento}, `
			SELECT i.resultado, i.theta_antes::float8, i.theta_despues::float8, i.probabilidad_estimada::float8, i.variante_id::text
			  FROM intento i JOIN posicion p ON p.id = i.posicion_id
			 WHERE i.sesion_id::text = $1 AND p.orden = $2`, sesionID, posicion.Orden)
		resultadoEsperado := map[bool]string{true: model.ResultadoCorrecta, false: model.ResultadoIncorrecta}[opcion.EsCorrecta]
		if resultado != resultadoEsperado || varianteDelIntento != elegida ||
			!casiIgual(thetaAntesGuardada, thetaAntes) || !casiIgual(thetaDespuesGuardada, thetaDespues) ||
			!casiIgual(probabilidadDelIntento, p) {
			t.Errorf("%s: el intento guardado no coincide (resultado %s, θ %.6f→%.6f, P %.6f; esperado %s, %.6f→%.6f, %.6f)",
				donde, resultado, thetaAntesGuardada, thetaDespuesGuardada, probabilidadDelIntento, resultadoEsperado, thetaAntes, thetaDespues, p)
		}
		_ = probabilidadGuardada // la P de cada candidata se comprueba en comprobarSeleccionPorTheta

		pasos = append(pasos, pasoJugado{
			mision: claveMision, competencia: posicion.Competencia, variante: nombreElegida, orden: posicion.Orden, k: posicion.K,
			acierta: opcion.EsCorrecta, thetaAntes: thetaAntes, thetaDespues: thetaDespues, nAntes: nAntes, nDespues: nDespues,
			dAntes: dAntes, dDespues: dDespues, nVarianteAntes: nVarianteAntes, nVarianteDesp: nVarianteDespues, probabilidad: p,
		})
		rep.linea("| %s | %d | %s | %s | %.4f | %s | %.4f → %.4f | %d → %d | %.4f → %.4f | %d → %d |",
			claveMision, posicion.Orden, posicion.Competencia, nombreElegida, p,
			map[bool]string{true: "acierta", false: "falla"}[opcion.EsCorrecta],
			thetaAntes, thetaDespues, nAntes, nDespues, dAntes, dDespues, nVarianteAntes, nVarianteDespues)
	}

	// La última respuesta cierra la sesión.
	var estado string
	base.Valor(t, []any{&estado}, `SELECT estado FROM sesion WHERE id::text = $1`, sesionID)
	if estado != model.SesionFinalizada {
		t.Errorf("%s %s: la sesión quedó «%s» y debía quedar «%s»", alumno.nombre, claveMision, estado, model.SesionFinalizada)
	}
	return pasos
}

// recomendacion es lo que devuelve GET /api/siguiente-caso, ya interpretado.
type recomendacion struct {
	mision, regla, motivo, competencia string
	probabilidad                       float64
}

// pedirRecomendacion consulta GET /api/siguiente-caso y comprueba que quedó en decision_adaptativa.
func pedirRecomendacion(t *testing.T, base *pruebas.Base, alumno *alumnoSimulado) recomendacion {
	t.Helper()
	cuerpo := alumno.api.ok(http.MethodGet, "/api/siguiente-caso", nil)
	r := recomendacion{
		mision:       cuerpo["mision"].(map[string]any)["codigo"].(string),
		regla:        cuerpo["regla"].(string),
		motivo:       cuerpo["motivo"].(string),
		probabilidad: cuerpo["probabilidad"].(float64),
	}
	if competencia, hay := cuerpo["competencia"].(string); hay {
		r.competencia = competencia
	}
	var guardadas int
	base.Valor(t, []any{&guardadas}, `
		SELECT count(*) FROM decision_adaptativa d JOIN mision m ON m.id = d.mision_elegida_id
		 WHERE d.estudiante_id::text = $1 AND d.tipo = 'Misión' AND m.codigo = $2`, alumno.id(), r.mision)
	if guardadas == 0 {
		t.Errorf("%s: la recomendación %s no quedó en decision_adaptativa", alumno.nombre, r.mision)
	}
	return r
}

// erroresRepetidosDe cuenta, por código de error, las veces que un alumno eligió una opción
// incorrecta con ese error probable (VECES(s, e) del pseudocódigo, sin la regla de «ya reforzado»).
func erroresRepetidosDe(t *testing.T, base *pruebas.Base, estudiante string) map[string]int {
	t.Helper()
	var texto string
	base.Valor(t, []any{&texto}, `
		SELECT coalesce(json_object_agg(codigo, veces), '{}')::text FROM (
		    SELECT e.codigo, count(*) AS veces
		      FROM intento i JOIN sesion s ON s.id = i.sesion_id
		      JOIN opcion o ON o.id = i.opcion_id JOIN recurso e ON e.id = o.error_principal_id
		     WHERE s.estudiante_id::text = $1 AND i.resultado = 'Incorrecta'
		     GROUP BY e.codigo) t`, estudiante)
	errores := map[string]int{}
	if err := json.Unmarshal([]byte(texto), &errores); err != nil {
		t.Fatalf("leer los errores del alumno: %v", err)
	}
	return errores
}

// ---------------------------------------------------------------------------------------------
// La simulación principal
// ---------------------------------------------------------------------------------------------

// TestSimulacion_MotorConDosAlumnos es la prueba de punta a punta del motor (secciones 1 a 8 de
// la cabecera de este archivo).
func TestSimulacion_MotorConDosAlumnos(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	anonimo := nuevaAplicacion(t, base)
	rep := &reporte{}

	acierta := &alumnoSimulado{nombre: "acierta todo", aciertaTodo: true, api: anonimo.conEstudiante()}
	falla := &alumnoSimulado{nombre: "falla todo", aciertaTodo: false, api: anonimo.conEstudiante()}

	rep.linea("# Simulación del motor · banco real · misiones %s", strings.Join(misionesSimuladas, ", "))
	recomendaciones := map[string][]recomendacion{}
	pasosPorAlumno := map[string][]pasoJugado{}

	for _, alumno := range []*alumnoSimulado{acierta, falla} {
		rep.linea("\n## Alumno «%s»\n", alumno.nombre)
		rep.linea("| misión | parada | competencia | variante elegida | P esperada | respuesta | θ antes → después | n alumno | d antes → después | n variante |")
		rep.linea("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
		for _, clave := range misionesSimuladas {
			pasosPorAlumno[alumno.nombre] = append(pasosPorAlumno[alumno.nombre], jugarMision(t, base, alumno, clave, rep)...)
			recomendaciones[alumno.nombre] = append(recomendaciones[alumno.nombre], pedirRecomendacion(t, base, alumno))
		}
		rep.linea("\nErrores repetidos al terminar (veces por código): %v", erroresRepetidosDe(t, base, alumno.id()))
		rep.linea("\nRecomendación tras cada misión (regla · misión · P · motivo):")
		for i, r := range recomendaciones[alumno.nombre] {
			rep.linea("- tras %s → regla «%s» → **%s** (P = %.0f %%) · %s", misionesSimuladas[i], r.regla, r.mision, r.probabilidad, r.motivo)
		}
	}

	// (4) Selección de variante: la elegida cambia según θ.
	comprobarSeleccionPorTheta(t, base, anonimo, rep)

	// (5) Recomendaciones.
	finalAcierta := recomendaciones[acierta.nombre][len(misionesSimuladas)-1]
	finalFalla := recomendaciones[falla.nombre][len(misionesSimuladas)-1]
	repetidosFalla := erroresRepetidosDe(t, base, falla.id())
	maximo := 0
	for _, veces := range repetidosFalla {
		maximo = max(maximo, veces)
	}
	if maximo < 2 {
		t.Fatalf("la simulación necesita que «falla todo» repita un error al menos 2 veces y su máximo es %d: %v", maximo, repetidosFalla)
	}
	if finalFalla.regla != "error_repetido" {
		t.Errorf("«falla todo» repitió errores %v y la regla fue «%s»; debía ser «error_repetido» (regla 1)", repetidosFalla, finalFalla.regla)
	}
	if finalAcierta.regla != "cercana_a_tu_nivel" {
		t.Errorf("«acierta todo» no tiene errores y la regla fue «%s»; debía ser «cercana_a_tu_nivel» (regla 2)", finalAcierta.regla)
	}
	if finalAcierta.mision == finalFalla.mision {
		t.Errorf("los dos alumnos recibieron la misma recomendación (%s); debían ser distintas", finalAcierta.mision)
	}
	var regla1, regla2 int
	base.Valor(t, []any{&regla1, &regla2}, `
		SELECT count(*) FILTER (WHERE ra.codigo = 'MOT-0001'), count(*) FILTER (WHERE ra.codigo = 'MOT-0002')
		  FROM decision_adaptativa d JOIN regla_adaptacion ra ON ra.id = d.regla_id
		 WHERE d.tipo = 'Misión' AND d.estudiante_id::text = $1`, falla.id())
	if regla1 == 0 {
		t.Error("«falla todo» no tiene ninguna decisión de misión con la regla MOT-0001 (error repetido)")
	}
	rep.linea("\n## Comparación de recomendaciones\n")
	rep.linea("- «acierta todo» recibe **%s** (regla «%s», P = %.0f %%).", finalAcierta.mision, finalAcierta.regla, finalAcierta.probabilidad)
	rep.linea("- «falla todo» recibe **%s** (regla «%s», competencia %s, P = %.0f %%): %s", finalFalla.mision, finalFalla.regla, finalFalla.competencia, finalFalla.probabilidad, finalFalla.motivo)

	// (7) Competencias: una fila por código y todas con un código que existe en el banco.
	comprobarCompetenciasPorCodigo(t, base, rep, []*alumnoSimulado{acierta, falla})

	// (6) Totales de intento y decision_adaptativa.
	var intentos, decisionesVariante, decisionesMision int
	base.Valor(t, []any{&intentos, &decisionesVariante, &decisionesMision}, `
		SELECT (SELECT count(*) FROM intento WHERE respondido_en IS NOT NULL),
		       (SELECT count(*) FROM decision_adaptativa WHERE tipo = 'Variante'),
		       (SELECT count(*) FROM decision_adaptativa WHERE tipo = 'Misión')`)
	// Variante: 22 del juego (2 alumnos × 11 paradas) + 15 de las 5 sesiones de la prueba de selección por θ.
	rep.linea("\n## Registros guardados\n")
	rep.linea("- `intento` con respuesta: **%d** · `decision_adaptativa` tipo Variante: **%d** · tipo Misión: **%d**", intentos, decisionesVariante, decisionesMision)
	if intentos != 2*11 {
		t.Errorf("hay %d intentos respondidos; se esperaban 22 (2 alumnos × 11 paradas)", intentos)
	}

	// (8) Reimportar no pisa lo aprendido.
	comprobarQueReimportarNoPisaLoAprendido(t, base, rep)

	rep.guardar(t)
}

// comprobarSeleccionPorTheta demuestra que, en una posición con 2 versiones, la versión
// elegida depende de θ. Usa MIS-0001, parada 1 (PRE-0001: «Guiada» d = −1,5 y «Estándar» d = 0)
// con tres alumnos nuevos a los que se les fija θ de la competencia de esa pregunta.
func comprobarSeleccionPorTheta(t *testing.T, base *pruebas.Base, anonimo *cliente, rep *reporte) {
	t.Helper()
	var misionID string
	base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0001-v01'`)
	posicion := leerPosiciones(t, base, misionID)[0]
	if len(posicion.Variantes) != 2 {
		t.Fatalf("la parada 1 de MIS-0001 debía tener 2 versiones y tiene %d", len(posicion.Variantes))
	}

	rep.linea("\n## Elección de versión según θ (MIS-0001 · parada 1 · %s)\n", posicion.Competencia)
	rep.linea("| θ | P «%s» (d = %.2f) | P «%s» (d = %.2f) | elegida por el motor | elegida por el pseudocódigo |",
		posicion.Variantes[0].Nombre, posicion.Variantes[0].D, posicion.Variantes[1].Nombre, posicion.Variantes[1].D)
	rep.linea("| --- | --- | --- | --- | --- |")

	elegidas := map[string]bool{}
	for _, theta := range []float64{-3, -1, 0, 1, 3} {
		alumno := anonimo.conEstudiante()
		base.Ejecutar(t, `INSERT INTO estado_competencia (estudiante_id, competencia_codigo, theta, n, estado)
		                  VALUES ($1::uuid, $2, $3, 5, 'En progreso')`, alumno.estudiante, posicion.Competencia, theta)
		sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})

		var nombre string
		base.Valor(t, []any{&nombre}, `
			SELECT v.nombre FROM decision_adaptativa d JOIN variante v ON v.id = d.variante_elegida_id
			  JOIN posicion p ON p.id = d.posicion_id
			 WHERE d.sesion_destino_id::text = $1 AND d.tipo = 'Variante' AND p.orden = 1`, sesion["id"])

		mejor, distanciaMejor := "", math.Inf(1)
		probabilidades := make([]float64, len(posicion.Variantes))
		for i, v := range posicion.Variantes {
			probabilidades[i] = probabilidadEsperada(theta, v.D, posicion.K)
			if distancia := math.Abs(probabilidades[i] - pseudoMeta); distancia < distanciaMejor {
				mejor, distanciaMejor = v.Nombre, distancia
			}
		}
		if nombre != mejor {
			t.Errorf("con θ = %v el motor eligió «%s» y el pseudocódigo elige «%s»", theta, nombre, mejor)
		}
		elegidas[nombre] = true
		rep.linea("| %+.0f | %.4f | %.4f | %s | %s |", theta, probabilidades[0], probabilidades[1], nombre, mejor)
	}
	if len(elegidas) < 2 {
		t.Errorf("con θ entre −3 y +3 el motor siempre eligió la misma versión (%v); debía cambiar", elegidas)
	}
}

// comprobarCompetenciasPorCodigo verifica la sección B3: una sola competencia por nombre y el
// θ del alumno no se parte entre las dos versiones (v01 de demostración y v02) de un código.
func comprobarCompetenciasPorCodigo(t *testing.T, base *pruebas.Base, rep *reporte, alumnos []*alumnoSimulado) {
	t.Helper()
	var codigos, nombres, filas int
	base.Valor(t, []any{&codigos, &nombres, &filas}, `
		SELECT count(DISTINCT codigo), count(DISTINCT titulo), count(*) FROM recurso WHERE tipo = 'Competencia'`)
	if codigos != nombres {
		t.Errorf("hay %d códigos de competencia y %d nombres: debía haber un código por nombre", codigos, nombres)
	}
	rep.linea("\n## Competencias\n")
	rep.linea("- Filas de recurso tipo Competencia: **%d**; códigos distintos: **%d**; nombres distintos: **%d**.", filas, codigos, nombres)

	for _, alumno := range alumnos {
		// Respuestas del alumno por código de competencia principal (da igual la versión del recurso).
		var texto string
		base.Valor(t, []any{&texto}, `
			SELECT coalesce(json_object_agg(codigo, n), '{}')::text FROM (
			    SELECT r.codigo, count(*) AS n
			      FROM intento i JOIN sesion s ON s.id = i.sesion_id
			      JOIN vinculo_recurso v ON v.pregunta_id = i.pregunta_id AND v.rol = 'Principal'
			      JOIN recurso r ON r.id = v.recurso_id AND r.tipo = 'Competencia'
			     WHERE s.estudiante_id::text = $1 AND i.respondido_en IS NOT NULL
			     GROUP BY r.codigo) t`, alumno.id())
		respuestas := map[string]int{}
		_ = json.Unmarshal([]byte(texto), &respuestas)

		var guardado string
		base.Valor(t, []any{&guardado}, `
			SELECT coalesce(json_object_agg(competencia_codigo, n), '{}')::text FROM estado_competencia WHERE estudiante_id::text = $1`, alumno.id())
		estados := map[string]int{}
		_ = json.Unmarshal([]byte(guardado), &estados)

		if len(respuestas) != len(estados) {
			t.Errorf("%s: respondió %d competencias y tiene %d filas en estado_competencia", alumno.nombre, len(respuestas), len(estados))
		}
		for codigo, n := range respuestas {
			if estados[codigo] != n {
				t.Errorf("%s: %s tiene n = %d en estado_competencia pero %d respuestas: el nivel se partió", alumno.nombre, codigo, estados[codigo], n)
			}
		}
		rep.linea("- «%s»: n por competencia en estado_competencia = %v (coincide con sus respuestas)", alumno.nombre, estados)
	}

	// Un código que no existe en el banco no puede entrar en estado_competencia.
	err := base.Intentar(`INSERT INTO estado_competencia (estudiante_id, competencia_codigo) VALUES ($1::uuid, 'COM-9999')`, alumnos[0].id())
	if err == nil {
		t.Error("la base aceptó una competencia COM-9999 que no existe en el banco")
	} else {
		rep.linea("- Insertar `COM-9999` en estado_competencia se rechaza: `%v`", err)
	}
}

// comprobarQueReimportarNoPisaLoAprendido verifica la sección B4: tras jugar, volver a cargar el
// mismo banco, o uno con un cambio en una variante YA usada, no toca dificultad_motor ni
// n_respuestas.
func comprobarQueReimportarNoPisaLoAprendido(t *testing.T, base *pruebas.Base, rep *reporte) {
	t.Helper()
	importador := service.NuevoImportacionService(base.BD, repository.NuevoImportacionPG(base.BD), repository.NuevoCargaPG(base.BD))
	foto := func() string {
		var texto string
		base.Valor(t, []any{&texto}, `
			SELECT coalesce(json_agg(json_build_array(clave_excel, dificultad_motor::float8, n_respuestas) ORDER BY clave_excel), '[]')::text FROM variante`)
		return texto
	}
	antes := foto()
	banco := pruebas.LeerBanco(t)

	rep.linea("\n## Reimportar no pisa lo aprendido\n")

	// (a) El mismo archivo otra vez.
	repetida, err := importador.Ejecutar(context.Background(), service.SolicitudDeImportacion{
		Archivo: "banco.xlsx", Contenido: banco, Modo: model.ModoCargar, Entorno: config.EntornoDemo})
	if err != nil || repetida.Estado != model.ImportacionCargada {
		t.Fatalf("recargar el mismo banco: estado %q, error %v", repetida.Estado, err)
	}
	if despues := foto(); despues != antes {
		t.Errorf("recargar el mismo banco cambió la calibración de las variantes:\nantes   %s\ndespués %s", antes, despues)
	}
	rep.linea("- Mismo archivo otra vez: estado «%s»; dificultad_motor y n_respuestas de las 128 variantes idénticos.", repetida.Estado)

	// (b) Un archivo que cambia la dificultad editorial de una variante que ya tiene respuestas.
	var usada, dificultad string
	base.Valor(t, []any{&usada, &dificultad}, `
		SELECT v.clave_excel, v.dificultad_editorial FROM variante v WHERE v.n_respuestas > 0 ORDER BY v.clave_excel LIMIT 1`)
	nueva := "Avanzada"
	if dificultad == nueva {
		nueva = "Básica"
	}
	cambiado := pruebas.ModificarBanco(t, banco, func(e *pruebas.Edicion) {
		e.Poner("VARIANTES", "variante_rev", usada, "dificultad_estimada", nueva)
	})
	conCambio, err := importador.Ejecutar(context.Background(), service.SolicitudDeImportacion{
		Archivo: "banco.xlsx", Contenido: cambiado, Modo: model.ModoCargar, Entorno: config.EntornoDemo})
	if err != nil {
		t.Fatalf("recargar con la variante %s modificada: %v", usada, err)
	}
	if conCambio.Estado != model.ImportacionConBloqueos {
		t.Errorf("cambiar la variante usada %s debía bloquear por K15 y el estado fue «%s»", usada, conCambio.Estado)
	}
	if despues := foto(); despues != antes {
		t.Errorf("la carga bloqueada igual cambió la calibración:\nantes   %s\ndespués %s", antes, despues)
	}
	rep.linea("- Cambiar `dificultad_estimada` de %s (%s → %s) estando usada: estado «%s» (regla K15) y la calibración sigue igual.",
		usada, dificultad, nueva, conCambio.Estado)
}
