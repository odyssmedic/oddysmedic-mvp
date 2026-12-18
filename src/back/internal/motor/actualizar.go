// Paquete motor · aprendizaje tras una respuesta.
//
// Capa: dominio puro.
// Responsabilidad: ACTUALIZAR y ESTADO del pseudocódigo: cómo cambia lo que el tutor cree
// del alumno y de la variante después de cada respuesta, y qué etiqueta ve el alumno.
package motor

// Respuesta es lo que hizo el alumno ante una pregunta, visto desde el motor.
//
// Propio de Go: no hay `enum`. Se define un tipo entero y una lista de constantes con `iota`,
// que las numera sola (0, 1, 2...). Equivale a un enum de Java.
type Respuesta int

const (
	// RespuestaCorrecta: eligió la opción correcta (r = 1).
	RespuestaCorrecta Respuesta = iota
	// RespuestaIncorrecta: eligió un distractor (r = 0).
	RespuestaIncorrecta
	// RespuestaNoSe: respondió «No sé». Para el motor cuenta como r = 0.
	RespuestaNoSe
	// RespuestaOmision: no respondió. No aporta evidencia y no cambia nada.
	RespuestaOmision
)

// NivelAlumno es lo que el tutor recuerda de un alumno en una competencia: θ[s, c] y n[s, c].
type NivelAlumno struct {
	// Theta es θ[s, c], la habilidad estimada.
	Theta float64
	// Respuestas es n[s, c], cuántas respuestas la sustentan.
	Respuestas int
}

// Actualizacion es el resultado de ACTUALIZAR: los dos niveles nuevos y los números
// intermedios, que se guardan para poder explicar después qué pasó.
type Actualizacion struct {
	// Alumno es el nivel del alumno después de la respuesta.
	Alumno NivelAlumno
	// Variante es el nivel de la variante después de la respuesta.
	Variante NivelVariante
	// Probabilidad es P: lo que el motor esperaba antes de ver la respuesta.
	Probabilidad float64
	// Sorpresa es ∆ = r − P: positiva si acertó más de lo esperado, negativa si menos.
	Sorpresa float64
	// AportaEvidencia es false solo en la omisión: nada cambió.
	AportaEvidencia bool
}

// Actualizar implementa ACTUALIZAR(s, v, respuesta) del pseudocódigo.
//
//	if respuesta = omisión then return                    «no aporta evidencia»
//	r ← 1 if respuesta es la correcta, else 0             «No sé ⇒ r = 0»
//	P ← PROBABILIDAD(θ[s, c], d[v], k[v])
//	∆ ← r − P
//	θ[s, c] ← θ[s, c] + PASO(n[s, c]) · ∆                 «el alumno sube si acierta»
//	d[v]    ← d[v]    − PASO(n[v])    · ∆                 «la variante baja si acierta»
//	n[s, c] ← n[s, c] + 1
//	n[v]    ← n[v]    + 1
//
// Parámetros:
//   - alumno: θ y n del alumno en la competencia de la pregunta, ANTES de responder.
//   - variante: d, n y k de la variante que vio, ANTES de responder.
//   - respuesta: correcta, incorrecta, «No sé» u omisión.
//
// Devuelve los niveles nuevos junto con P y ∆. No modifica los parámetros: devuelve copias.
// No da errores.
// Existe porque es el corazón del tutor: cada respuesta ajusta a la vez lo que se cree del
// alumno y lo que se cree de la pregunta. Cada uno usa su propio paso, porque un alumno
// nuevo puede enfrentarse a una variante muy contestada, o al revés.
func Actualizar(alumno NivelAlumno, variante NivelVariante, respuesta Respuesta) Actualizacion {
	if respuesta == RespuestaOmision {
		return Actualizacion{Alumno: alumno, Variante: variante, AportaEvidencia: false}
	}

	resultado := 0.0 // r
	if respuesta == RespuestaCorrecta {
		resultado = 1.0
	}

	probabilidad := Probabilidad(alumno.Theta, variante.Dificultad, variante.Opciones)
	sorpresa := resultado - probabilidad

	// Los dos pasos se calculan con los n de ANTES de sumar esta respuesta, como en el
	// pseudocódigo: primero se mueven θ y d, después se incrementan los contadores.
	alumnoNuevo := NivelAlumno{
		Theta:      alumno.Theta + Paso(alumno.Respuestas)*sorpresa,
		Respuestas: alumno.Respuestas + 1,
	}
	varianteNueva := NivelVariante{
		Dificultad: variante.Dificultad - Paso(variante.Respuestas)*sorpresa,
		Respuestas: variante.Respuestas + 1,
		Opciones:   variante.Opciones,
	}

	return Actualizacion{
		Alumno:          alumnoNuevo,
		Variante:        varianteNueva,
		Probabilidad:    probabilidad,
		Sorpresa:        sorpresa,
		AportaEvidencia: true,
	}
}

// Estado implementa ESTADO(s, c) del pseudocódigo: la etiqueta que ve el alumno.
//
//	if n[s, c] < 2 then return «sin evidencia suficiente»
//	Pref ← 1 / (1 + e^(−θ[s, c]))        «frente a una pregunta media (d = 0), sin azar»
//	if Pref ≥ ALTO then return «adecuado»
//	if Pref < BAJO then return «refuerzo sugerido»
//	return «en progreso»
//
// Parámetro: alumno, θ y n del alumno en una competencia.
// Devuelve una de las cuatro etiquetas (constantes Estado* de este paquete).
// No da errores.
// Existe para no sacar conclusiones con poca evidencia: con menos de dos respuestas el
// tutor prefiere decir que todavía no sabe.
func Estado(alumno NivelAlumno) string {
	if alumno.Respuestas < RespuestasMinimasParaEstado {
		return EstadoSinEvidencia
	}
	referencia := NivelDeReferencia(alumno.Theta) // Pref
	if referencia >= Alto {
		return EstadoAdecuado
	}
	if referencia < Bajo {
		return EstadoRefuerzo
	}
	return EstadoEnProgreso
}

// NivelDeReferencia calcula Pref, el número de ESTADO: la probabilidad de acertar una
// pregunta de dificultad media (d = 0) y sin contar el azar.
//
//	Pref = 1 / (1 + e^(−θ))
//
// Parámetro: theta, el nivel del alumno.
// Devuelve un valor entre 0 y 1. Es el porcentaje que la interfaz muestra como «nivel».
// Existe para que la etiqueta (Estado) y el porcentaje que se muestra salgan de la misma cuenta.
func NivelDeReferencia(theta float64) float64 {
	return Sigmoide(theta)
}
