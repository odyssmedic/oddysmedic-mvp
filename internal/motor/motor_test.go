// Pruebas del motor adaptativo.
//
// Capa: dominio puro.
// Qué comprueban: cada función del pseudocódigo con ejemplos CALCULADOS A MANO. La cuenta va
// escrita en el comentario de cada caso, para que se pueda repetir con una calculadora.
//
// Valores que se repiten en los ejemplos (σ es la sigmoide, σ(x) = 1/(1 + e^−x)):
//
//	σ(0)    = 0,5
//	σ(0,5)  = 0,6224593312
//	σ(1)    = 0,7310585786
//	σ(1,5)  = 0,8175744762
//	σ(−1)   = 0,2689414214
package motor

import (
	"errors"
	"math"
	"testing"
)

// tolerancia es la diferencia máxima aceptada entre el valor esperado y el calculado. Los
// decimales en coma flotante no son exactos, así que nunca se comparan con ==.
const tolerancia = 1e-9

// casi dice si dos decimales son iguales dentro de la tolerancia.
func casi(a, b float64) bool {
	return math.Abs(a-b) <= tolerancia
}

// TestProbabilidad comprueba PROBABILIDAD(θ, d, k) = 1/k + (1 − 1/k) · σ(θ − d).
func TestProbabilidad(t *testing.T) {
	casos := []struct {
		nombre     string
		theta      float64
		dificultad float64
		opciones   int
		esperada   float64
	}{
		{
			// θ − d = 0 → σ = 0,5.  P = 1/4 + 3/4 · 0,5 = 0,25 + 0,375 = 0,625
			nombre: "alumno y pregunta al mismo nivel, 4 opciones",
			theta:  0, dificultad: 0, opciones: 4, esperada: 0.625,
		},
		{
			// Mismo nivel pero k = 5: el azar baja.  P = 1/5 + 4/5 · 0,5 = 0,2 + 0,4 = 0,6
			nombre: "5 opciones: menos azar que con 4",
			theta:  0, dificultad: 0, opciones: 5, esperada: 0.6,
		},
		{
			// k = 2: el azar sube.  P = 1/2 + 1/2 · 0,5 = 0,75
			nombre: "2 opciones: más azar",
			theta:  0, dificultad: 0, opciones: 2, esperada: 0.75,
		},
		{
			// θ − d = 1 → σ = 0,7310585786.  P = 0,25 + 0,75 · 0,7310585786 = 0,7982939340
			nombre: "alumno un punto por encima",
			theta:  1, dificultad: 0, opciones: 4, esperada: 0.7982939340,
		},
		{
			// θ − d = −1 → σ = 0,2689414214.  P = 0,25 + 0,75 · 0,2689414214 = 0,4517060660
			nombre: "alumno un punto por debajo",
			theta:  -1, dificultad: 0, opciones: 4, esperada: 0.4517060660,
		},
		{
			// Variante guiada de dificultad media: d = 0 − 0,5.  θ − d = 0,5 → σ = 0,6224593312
			// P = 0,25 + 0,75 · 0,6224593312 = 0,7168444984
			nombre: "variante guiada (d = −0,5)",
			theta:  0, dificultad: -0.5, opciones: 4, esperada: 0.7168444984,
		},
		{
			// Lo que importa es la diferencia θ − d, no cada valor: 2 − 1 = 1, igual que arriba.
			nombre: "solo cuenta la diferencia θ − d",
			theta:  2, dificultad: 1, opciones: 4, esperada: 0.7982939340,
		},
		{
			// Sin opciones no hay azar: queda solo la sigmoide. Es el Pref de ESTADO.
			nombre: "sin azar (k = 0) es la sigmoide sola",
			theta:  1, dificultad: 0, opciones: 0, esperada: 0.7310585786,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			obtenida := Probabilidad(caso.theta, caso.dificultad, caso.opciones)
			if !casi(obtenida, caso.esperada) {
				t.Errorf("Probabilidad(%v, %v, %d) = %.10f; se esperaba %.10f",
					caso.theta, caso.dificultad, caso.opciones, obtenida, caso.esperada)
			}
		})
	}
}

// TestProbabilidad_NuncaBajaDelAzar comprueba una propiedad: por malo que sea el alumno, la
// probabilidad no cae por debajo de 1/k (siempre puede acertar adivinando).
func TestProbabilidad_NuncaBajaDelAzar(t *testing.T) {
	const opciones = 4
	const azar = 1.0 / opciones
	for _, theta := range []float64{-50, -10, -3, 0, 3, 10, 50} {
		p := Probabilidad(theta, 0, opciones)
		if p < azar || p > 1 {
			t.Errorf("Probabilidad(%v, 0, %d) = %v; debe estar entre %v y 1", theta, opciones, p, azar)
		}
	}
}

// TestPaso comprueba PASO(n) = a / (1 + b · n) con a = 1 y b = 0,05.
func TestPaso(t *testing.T) {
	casos := []struct {
		nombre     string
		respuestas int
		esperado   float64
	}{
		// 1 / (1 + 0,05 · 0) = 1
		{"sin respuestas: paso completo", 0, 1},
		// 1 / (1 + 0,05 · 1) = 1 / 1,05 = 0,9523809524
		{"una respuesta", 1, 0.9523809524},
		// 1 / (1 + 0,05 · 2) = 1 / 1,1 = 0,9090909091
		{"dos respuestas", 2, 0.9090909091},
		// 1 / (1 + 0,05 · 20) = 1 / 2 = 0,5
		{"veinte respuestas: la mitad", 20, 0.5},
		// Un n negativo no existe: se trata como cero.
		{"n negativo se trata como cero", -3, 1},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			if obtenido := Paso(caso.respuestas); !casi(obtenido, caso.esperado) {
				t.Errorf("Paso(%d) = %.10f; se esperaba %.10f", caso.respuestas, obtenido, caso.esperado)
			}
		})
	}
}

// TestElegirVariante comprueba ELEGIR-VARIANTE: gana la variante cuya P queda más cerca de 0,75.
func TestElegirVariante(t *testing.T) {
	estandar := Candidata{ID: "estandar", Nivel: NivelVariante{Dificultad: 0, Opciones: 4}}
	guiada := Candidata{ID: "guiada", Nivel: NivelVariante{Dificultad: -0.5, Opciones: 4}}

	casos := []struct {
		nombre              string
		theta               float64
		permitidas          []Candidata
		elegida             string
		probabilidadElegida float64
	}{
		{
			// θ = 0.
			//   estándar: P = 0,625          → |0,625 − 0,75|        = 0,125
			//   guiada:   P = 0,7168444984   → |0,7168444984 − 0,75| = 0,0331555016  ← menor
			nombre: "alumno nuevo: la guiada queda más cerca del 75 %",
			theta:  0, permitidas: []Candidata{estandar, guiada},
			elegida: "guiada", probabilidadElegida: 0.7168444984,
		},
		{
			// θ = 1.
			//   estándar: θ − d = 1   → P = 0,7982939340 → distancia 0,0482939340  ← menor
			//   guiada:   θ − d = 1,5 → P = 0,25 + 0,75 · 0,8175744762 = 0,8631808571 → 0,1131808571
			nombre: "alumno con buen nivel: la guiada ya es demasiado fácil",
			theta:  1, permitidas: []Candidata{estandar, guiada},
			elegida: "estandar", probabilidadElegida: 0.7982939340,
		},
		{
			// Dos variantes idénticas dan la misma distancia. La comparación es «<» estricta,
			// así que se queda con la primera que vio.
			nombre: "empate: gana la primera de la lista",
			theta:  0,
			permitidas: []Candidata{
				{ID: "primera", Nivel: NivelVariante{Dificultad: 0, Opciones: 4}},
				{ID: "segunda", Nivel: NivelVariante{Dificultad: 0, Opciones: 4}},
			},
			elegida: "primera", probabilidadElegida: 0.625,
		},
		{
			nombre: "una sola variante: no hay nada que decidir",
			theta:  -2, permitidas: []Candidata{estandar},
			// θ − d = −2 → σ(−2) = 0,1192029220.  P = 0,25 + 0,75 · 0,1192029220 = 0,3394021915
			elegida: "estandar", probabilidadElegida: 0.3394021915,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			eleccion, err := ElegirVariante(caso.theta, caso.permitidas)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if eleccion.Elegida.ID != caso.elegida {
				t.Errorf("eligió %q; se esperaba %q", eleccion.Elegida.ID, caso.elegida)
			}
			if !casi(eleccion.Elegida.Probabilidad, caso.probabilidadElegida) {
				t.Errorf("P de la elegida = %.10f; se esperaba %.10f",
					eleccion.Elegida.Probabilidad, caso.probabilidadElegida)
			}
			// «REGISTRAR-DECISIÓN(s, pos, mejor, P de cada candidata)»: deben estar todas.
			if len(eleccion.Evaluadas) != len(caso.permitidas) {
				t.Errorf("registró %d candidatas; se esperaban %d", len(eleccion.Evaluadas), len(caso.permitidas))
			}
		})
	}
}

// TestElegirVariante_SinCandidatas comprueba el único error posible.
func TestElegirVariante_SinCandidatas(t *testing.T) {
	_, err := ElegirVariante(0, nil)
	if !errors.Is(err, ErrSinCandidatas) {
		t.Fatalf("se esperaba ErrSinCandidatas y llegó: %v", err)
	}
}

// TestActualizar comprueba ACTUALIZAR: el alumno sube si acierta y la variante baja.
func TestActualizar(t *testing.T) {
	casos := []struct {
		nombre          string
		alumno          NivelAlumno
		variante        NivelVariante
		respuesta       Respuesta
		thetaNueva      float64
		dificultadNueva float64
		nAlumno         int
		nVariante       int
		probabilidad    float64
		aporta          bool
	}{
		{
			// P = 0,625 (ver TestProbabilidad).  r = 1.  ∆ = 1 − 0,625 = 0,375
			// θ = 0 + PASO(0) · 0,375 = 0 + 1 · 0,375 = 0,375
			// d = 0 − PASO(0) · 0,375 = −0,375
			nombre:     "primera respuesta, correcta",
			alumno:     NivelAlumno{Theta: 0, Respuestas: 0},
			variante:   NivelVariante{Dificultad: 0, Respuestas: 0, Opciones: 4},
			respuesta:  RespuestaCorrecta,
			thetaNueva: 0.375, dificultadNueva: -0.375, nAlumno: 1, nVariante: 1,
			probabilidad: 0.625, aporta: true,
		},
		{
			// r = 0.  ∆ = 0 − 0,625 = −0,625
			// θ = 0 + 1 · (−0,625) = −0,625        (el alumno baja)
			// d = 0 − 1 · (−0,625) = +0,625        (la variante resulta más difícil)
			nombre:     "primera respuesta, incorrecta",
			alumno:     NivelAlumno{Theta: 0, Respuestas: 0},
			variante:   NivelVariante{Dificultad: 0, Respuestas: 0, Opciones: 4},
			respuesta:  RespuestaIncorrecta,
			thetaNueva: -0.625, dificultadNueva: 0.625, nAlumno: 1, nVariante: 1,
			probabilidad: 0.625, aporta: true,
		},
		{
			// «No sé ⇒ r = 0»: las mismas cuentas que una incorrecta.
			nombre:     "«No sé» cuenta como r = 0",
			alumno:     NivelAlumno{Theta: 0, Respuestas: 0},
			variante:   NivelVariante{Dificultad: 0, Respuestas: 0, Opciones: 4},
			respuesta:  RespuestaNoSe,
			thetaNueva: -0.625, dificultadNueva: 0.625, nAlumno: 1, nVariante: 1,
			probabilidad: 0.625, aporta: true,
		},
		{
			// «if respuesta = omisión then return»: no cambia ni θ, ni d, ni los contadores.
			nombre:     "la omisión no aporta evidencia",
			alumno:     NivelAlumno{Theta: 0.4, Respuestas: 3},
			variante:   NivelVariante{Dificultad: -0.2, Respuestas: 7, Opciones: 4},
			respuesta:  RespuestaOmision,
			thetaNueva: 0.4, dificultadNueva: -0.2, nAlumno: 3, nVariante: 7,
			probabilidad: 0, aporta: false,
		},
		{
			// Cada uno usa SU paso. Alumno con 2 respuestas; variante con 20.
			// θ − d = 0,5 → P = 0,25 + 0,75 · 0,6224593312 = 0,7168444984
			// ∆ = 1 − 0,7168444984 = 0,2831555016
			// θ = 0,5 + PASO(2)  · ∆ = 0,5 + 0,9090909091 · 0,2831555016 = 0,7574140924
			// d = 0   − PASO(20) · ∆ = 0   − 0,5          · 0,2831555016 = −0,1415777508
			nombre:     "alumno nuevo ante una variante muy contestada",
			alumno:     NivelAlumno{Theta: 0.5, Respuestas: 2},
			variante:   NivelVariante{Dificultad: 0, Respuestas: 20, Opciones: 4},
			respuesta:  RespuestaCorrecta,
			thetaNueva: 0.7574140924, dificultadNueva: -0.1415777508, nAlumno: 3, nVariante: 21,
			probabilidad: 0.7168444984, aporta: true,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			resultado := Actualizar(caso.alumno, caso.variante, caso.respuesta)

			if !casi(resultado.Alumno.Theta, caso.thetaNueva) {
				t.Errorf("θ = %.10f; se esperaba %.10f", resultado.Alumno.Theta, caso.thetaNueva)
			}
			if !casi(resultado.Variante.Dificultad, caso.dificultadNueva) {
				t.Errorf("d = %.10f; se esperaba %.10f", resultado.Variante.Dificultad, caso.dificultadNueva)
			}
			if resultado.Alumno.Respuestas != caso.nAlumno {
				t.Errorf("n del alumno = %d; se esperaba %d", resultado.Alumno.Respuestas, caso.nAlumno)
			}
			if resultado.Variante.Respuestas != caso.nVariante {
				t.Errorf("n de la variante = %d; se esperaba %d", resultado.Variante.Respuestas, caso.nVariante)
			}
			if !casi(resultado.Probabilidad, caso.probabilidad) {
				t.Errorf("P = %.10f; se esperaba %.10f", resultado.Probabilidad, caso.probabilidad)
			}
			if resultado.AportaEvidencia != caso.aporta {
				t.Errorf("AportaEvidencia = %v; se esperaba %v", resultado.AportaEvidencia, caso.aporta)
			}
			if resultado.Variante.Opciones != caso.variante.Opciones {
				t.Errorf("k cambió de %d a %d: el número de opciones no depende de las respuestas",
					caso.variante.Opciones, resultado.Variante.Opciones)
			}
		})
	}
}

// TestActualizar_ConservaLaSuma comprueba una propiedad del Elo simétrico: cuando alumno y
// variante usan el mismo paso, lo que sube uno lo baja la otra, así que θ + d no cambia.
func TestActualizar_ConservaLaSuma(t *testing.T) {
	alumno := NivelAlumno{Theta: 0.3, Respuestas: 5}
	variante := NivelVariante{Dificultad: -0.4, Respuestas: 5, Opciones: 4} // mismo n → mismo paso

	for _, respuesta := range []Respuesta{RespuestaCorrecta, RespuestaIncorrecta, RespuestaNoSe} {
		resultado := Actualizar(alumno, variante, respuesta)
		antes := alumno.Theta + variante.Dificultad
		despues := resultado.Alumno.Theta + resultado.Variante.Dificultad
		if !casi(antes, despues) {
			t.Errorf("respuesta %d: θ + d pasó de %.10f a %.10f", respuesta, antes, despues)
		}
	}
}

// TestEstado comprueba ESTADO: la etiqueta que ve el alumno.
func TestEstado(t *testing.T) {
	casos := []struct {
		nombre   string
		alumno   NivelAlumno
		esperado string
	}{
		// «if n[s, c] < 2»: con una sola respuesta no se concluye nada, por alto que sea θ.
		{"sin respuestas", NivelAlumno{Theta: 0, Respuestas: 0}, EstadoSinEvidencia},
		{"una respuesta, aunque θ sea muy alta", NivelAlumno{Theta: 3, Respuestas: 1}, EstadoSinEvidencia},
		// Pref = σ(0) = 0,5.  No es < 0,50 ni ≥ 0,75 → en progreso.
		{"θ = 0 con evidencia: justo en el umbral bajo", NivelAlumno{Theta: 0, Respuestas: 2}, EstadoEnProgreso},
		// Pref = σ(−0,01) = 0,4975 < 0,50 → refuerzo.
		{"apenas por debajo de 0,50", NivelAlumno{Theta: -0.01, Respuestas: 2}, EstadoRefuerzo},
		// Pref = σ(1,09) = 0,7484 < 0,75 → en progreso.
		{"apenas por debajo de 0,75", NivelAlumno{Theta: 1.09, Respuestas: 4}, EstadoEnProgreso},
		// Pref = σ(1,1) = 0,7503 ≥ 0,75 → adecuado.
		{"apenas por encima de 0,75", NivelAlumno{Theta: 1.1, Respuestas: 4}, EstadoAdecuado},
		// Pref = σ(−2) = 0,1192 → refuerzo.
		{"nivel muy bajo", NivelAlumno{Theta: -2, Respuestas: 10}, EstadoRefuerzo},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			if obtenido := Estado(caso.alumno); obtenido != caso.esperado {
				t.Errorf("Estado(%+v) = %q; se esperaba %q", caso.alumno, obtenido, caso.esperado)
			}
		})
	}
}

// TestDificultadInicial comprueba los «valores iniciales» de d.
func TestDificultadInicial(t *testing.T) {
	casos := []struct {
		nombre     string
		editorial  string
		esGuiada   bool
		esperada   float64
		debeFallar bool
	}{
		{"básica estándar", DificultadEditorialBasica, false, -1, false},
		{"intermedia estándar", DificultadEditorialIntermedia, false, 0, false},
		{"avanzada estándar", DificultadEditorialAvanzada, false, 1, false},
		// «la variante guiada empieza en d − 0.5»
		{"básica guiada: −1 − 0,5", DificultadEditorialBasica, true, -1.5, false},
		{"intermedia guiada: 0 − 0,5", DificultadEditorialIntermedia, true, -0.5, false},
		{"avanzada guiada: 1 − 0,5", DificultadEditorialAvanzada, true, 0.5, false},
		{"un texto que no es una dificultad", "Muy difícil", false, 0, true},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			obtenida, err := DificultadInicial(caso.editorial, caso.esGuiada)
			if caso.debeFallar {
				if err == nil {
					t.Fatalf("debía fallar y devolvió %v", obtenida)
				}
				return
			}
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if !casi(obtenida, caso.esperada) {
				t.Errorf("d inicial = %v; se esperaba %v", obtenida, caso.esperada)
			}
		})
	}
}

// TestEsVarianteGuiada comprueba que el nombre se reconoce sin depender de mayúsculas.
func TestEsVarianteGuiada(t *testing.T) {
	casos := map[string]bool{"Guiada": true, " guiada ": true, "GUIADA": true, "Estándar": false, "": false}
	for nombre, esperado := range casos {
		if obtenido := EsVarianteGuiada(nombre); obtenido != esperado {
			t.Errorf("EsVarianteGuiada(%q) = %v; se esperaba %v", nombre, obtenido, esperado)
		}
	}
}

// misionesDeEjemplo arma dos misiones para las pruebas de RECOMENDAR-MISIÓN.
//
//	Misión A: posición 1 de la competencia C1 (una variante, d = 0)
//	          posición 2 de la competencia C2 (una variante, d = 0)
//	Misión B: posición 1 de la competencia C1 (dos variantes: d = 0 y d = −0,5)
func misionesDeEjemplo() []MisionCandidata {
	media := NivelVariante{Dificultad: 0, Opciones: 4}
	guiada := NivelVariante{Dificultad: -0.5, Opciones: 4}
	return []MisionCandidata{
		{ID: "A", Posiciones: []PosicionCandidata{
			{CompetenciaCodigo: "C1", Variantes: []NivelVariante{media}},
			{CompetenciaCodigo: "C2", Variantes: []NivelVariante{media}},
		}},
		{ID: "B", Posiciones: []PosicionCandidata{
			{CompetenciaCodigo: "C1", Variantes: []NivelVariante{media, guiada}},
		}},
	}
}

// TestRecomendarMision comprueba las dos reglas de RECOMENDAR-MISIÓN.
//
// En todos los casos el alumno tiene θ[C1] = 0 y θ[C2] = 1. Las distancias de la regla 2 son:
//
//	Misión A: posición 1 (C1, θ = 0): P = 0,625        → 0,125
//	          posición 2 (C2, θ = 1): P = 0,7982939340 → 0,0482939340
//	          D = (0,125 + 0,0482939340) / 2 = 0,0866469670
//	Misión B: posición 1 (C1, θ = 0): mínimo entre 0,125 (d = 0) y 0,0331555016 (d = −0,5)
//	          D = 0,0331555016                          ← la menor
func TestRecomendarMision(t *testing.T) {
	niveles := map[string]float64{"C1": 0, "C2": 1}

	casos := []struct {
		nombre    string
		errores   []ErrorCometido
		mision    string
		regla     ReglaAplicada
		motivo    string
		distancia float64
	}{
		{
			nombre:  "sin errores: regla 2, gana la de menor distancia promedio",
			errores: nil,
			mision:  "B", regla: ReglaCercanaALaMeta, motivo: "la más cercana a tu nivel",
			distancia: 0.0331555016,
		},
		{
			// VECES = 1 < 2: la regla 1 no se dispara.
			nombre:  "un error visto una sola vez no dispara la regla 1",
			errores: []ErrorCometido{{Codigo: "ERR-0003", Veces: 1, CompetenciaCodigo: "C2"}},
			mision:  "B", regla: ReglaCercanaALaMeta, motivo: "la más cercana a tu nivel",
			distancia: 0.0331555016,
		},
		{
			// VECES = 2 ≥ 2 → refuerzo de C2. Solo la misión A tiene una posición de C2, y su
			// distancia mirando SOLO esa posición es 0,0482939340.
			nombre:  "error repetido: regla 1, misión de refuerzo de su competencia",
			errores: []ErrorCometido{{Codigo: "ERR-0003", Veces: 2, CompetenciaCodigo: "C2"}},
			mision:  "A", regla: ReglaErrorRepetido, motivo: "repitió el error ERR-0003",
			distancia: 0.0482939340,
		},
		{
			// Refuerzo de C1: la tienen A (posición 1, distancia 0,125) y B (0,0331555016).
			// Gana B aunque A venga primero, porque su distancia es menor.
			nombre:  "refuerzo con dos misiones posibles: la más cercana en esa competencia",
			errores: []ErrorCometido{{Codigo: "ERR-0001", Veces: 3, CompetenciaCodigo: "C1"}},
			mision:  "B", regla: ReglaErrorRepetido, motivo: "repitió el error ERR-0001",
			distancia: 0.0331555016,
		},
		{
			// Ninguna misión practica C9: no hay refuerzo posible y se cae en la regla 2.
			nombre:  "error repetido sin misión de refuerzo: se pasa a la regla 2",
			errores: []ErrorCometido{{Codigo: "ERR-0009", Veces: 5, CompetenciaCodigo: "C9"}},
			mision:  "B", regla: ReglaCercanaALaMeta, motivo: "la más cercana a tu nivel",
			distancia: 0.0331555016,
		},
		{
			// Los errores se revisan en el orden recibido: el primero que cumple, gana.
			nombre: "dos errores repetidos: manda el primero de la lista",
			errores: []ErrorCometido{
				{Codigo: "ERR-0003", Veces: 2, CompetenciaCodigo: "C2"},
				{Codigo: "ERR-0001", Veces: 4, CompetenciaCodigo: "C1"},
			},
			mision: "A", regla: ReglaErrorRepetido, motivo: "repitió el error ERR-0003",
			distancia: 0.0482939340,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			recomendacion, err := RecomendarMision(niveles, caso.errores, misionesDeEjemplo())
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if recomendacion.MisionID != caso.mision {
				t.Errorf("recomendó %q; se esperaba %q", recomendacion.MisionID, caso.mision)
			}
			if recomendacion.Regla != caso.regla {
				t.Errorf("regla %d; se esperaba %d", recomendacion.Regla, caso.regla)
			}
			if recomendacion.Motivo != caso.motivo {
				t.Errorf("motivo %q; se esperaba %q", recomendacion.Motivo, caso.motivo)
			}
			if !casi(recomendacion.Distancia, caso.distancia) {
				t.Errorf("distancia = %.10f; se esperaba %.10f", recomendacion.Distancia, caso.distancia)
			}
		})
	}
}

// TestRecomendarMision_DistanciaPromedio comprueba que D es el PROMEDIO por posición y no la
// suma: una misión larga no debe salir perjudicada solo por tener más pasos.
func TestRecomendarMision_DistanciaPromedio(t *testing.T) {
	recomendacion, err := RecomendarMision(map[string]float64{"C1": 0, "C2": 1}, nil, misionesDeEjemplo())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	// La misión A es la primera evaluada: D = (0,125 + 0,0482939340) / 2 = 0,0866469670
	// y el promedio de sus P es (0,625 + 0,7982939340) / 2 = 0,7116469670.
	misionA := recomendacion.Evaluadas[0]
	if misionA.ID != "A" {
		t.Fatalf("la primera evaluada debía ser A y es %q", misionA.ID)
	}
	if !casi(misionA.Distancia, 0.0866469670) {
		t.Errorf("D de la misión A = %.10f; se esperaba 0.0866469670", misionA.Distancia)
	}
	if !casi(misionA.Probabilidad, 0.7116469670) {
		t.Errorf("P promedio de la misión A = %.10f; se esperaba 0.7116469670", misionA.Probabilidad)
	}
}

// TestRecomendarMision_CompetenciaSinRegistro comprueba que una competencia que el alumno
// nunca respondió vale θ = 0 (el valor inicial del pseudocódigo).
func TestRecomendarMision_CompetenciaSinRegistro(t *testing.T) {
	// Mapa vacío: θ[C1] = θ[C2] = 0. Misión A: (0,125 + 0,125) / 2 = 0,125. Misión B: 0,0331555016.
	recomendacion, err := RecomendarMision(map[string]float64{}, nil, misionesDeEjemplo())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if !casi(recomendacion.Evaluadas[0].Distancia, 0.125) {
		t.Errorf("D de la misión A = %.10f; se esperaba 0.125", recomendacion.Evaluadas[0].Distancia)
	}
}

// TestRecomendarMision_SinContenido comprueba la regla K23: sin misiones evaluables se
// devuelve un error, no una recomendación inventada.
func TestRecomendarMision_SinContenido(t *testing.T) {
	casos := []struct {
		nombre   string
		misiones []MisionCandidata
	}{
		{"ninguna misión", nil},
		{"misión sin posiciones", []MisionCandidata{{ID: "vacia"}}},
		{"posición sin variantes", []MisionCandidata{{ID: "rota", Posiciones: []PosicionCandidata{{CompetenciaCodigo: "C1"}}}}},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			_, err := RecomendarMision(nil, nil, caso.misiones)
			if !errors.Is(err, ErrSinMisiones) {
				t.Fatalf("se esperaba ErrSinMisiones y llegó: %v", err)
			}
		})
	}
}
