// Paquete motor: el motor adaptativo (Elo) de OddysMedic.
//
// Capa: dominio puro.
// Responsabilidad: las cuentas del tutor, y nada más. Aquí NO hay base de datos, ni HTTP, ni
// reloj, ni azar: cada función recibe números y devuelve números. Por eso se puede probar con
// ejemplos calculados a mano.
//
// Fuente de verdad: docs/motor_elo_pseudocodigo.pdf. Cada función de este paquete lleva en
// su comentario el nombre de la función del pseudocódigo que implementa.
//
// Equivalente en Java: una clase utilitaria de métodos estáticos sin estado. Quien guarda y
// lee los datos es MotorService (internal/service), que llama a estas funciones.
//
// Vocabulario del pseudocódigo:
//
//	θ[s, c]  nivel del alumno s en la competencia c      (tabla estado_competencia.theta)
//	n[s, c]  respuestas del alumno s en c                (estado_competencia.n)
//	d[v]     dificultad de la variante v                 (variante.dificultad_motor)
//	n[v]     respuestas de todos los alumnos a v         (variante.n_respuestas)
//	k[v]     opciones reales de la pregunta de v         («No sé» no cuenta)
package motor

// «constantes del MVP» del pseudocódigo.
const (
	// A es el tamaño del paso al inicio (a = 1).
	A = 1.0
	// B dice qué tan rápido se achica el paso al acumular respuestas (b = 0.05).
	B = 0.05
	// Meta es la probabilidad de acierto que se busca al elegir (META = 0.75): ni tan fácil
	// que aburra ni tan difícil que frustre.
	Meta = 0.75
	// Bajo es el umbral por debajo del cual el estado es «refuerzo sugerido» (BAJO = 0.50).
	Bajo = 0.50
	// Alto es el umbral desde el cual el estado es «adecuado» (ALTO = 0.75).
	Alto = 0.75
)

// «valores iniciales» del pseudocódigo.
const (
	// ThetaInicial es el nivel de todo alumno antes de su primera respuesta (θ = 0).
	ThetaInicial = 0.0
	// DificultadBaja, DificultadMedia y DificultadAlta traducen la dificultad que pone el
	// médico a un número (baja −1, media 0, alta +1).
	DificultadBaja  = -1.0
	DificultadMedia = 0.0
	DificultadAlta  = 1.0
	// AjusteGuiada es lo que se resta a la variante guiada: empieza en d − 0.5.
	AjusteGuiada = 0.5
)

// Umbrales que el pseudocódigo escribe como números dentro de las funciones.
const (
	// RespuestasMinimasParaEstado: con menos respuestas, ESTADO devuelve «sin evidencia
	// suficiente» (if n[s, c] < 2).
	RespuestasMinimasParaEstado = 2
	// VecesParaRefuerzo: cuántas veces debe repetirse un error para disparar la regla 1 de
	// RECOMENDAR-MISIÓN (if VECES(s, e) ≥ 2).
	VecesParaRefuerzo = 2
)

// Etiquetas de estado que ve el alumno. Son los cuatro valores del CHECK de
// estado_competencia.estado en la base de datos.
const (
	EstadoSinEvidencia = "Sin evidencia suficiente"
	EstadoEnProgreso   = "En progreso"
	EstadoRefuerzo     = "Refuerzo sugerido"
	EstadoAdecuado     = "Adecuado"
)

// Dificultades editoriales, tal como las escribe el equipo médico en el banco
// (VARIANTES.dificultad_estimada) y como las guarda variante.dificultad_editorial.
const (
	DificultadEditorialBasica     = "Básica"
	DificultadEditorialIntermedia = "Intermedia"
	DificultadEditorialAvanzada   = "Avanzada"
	// NombreVarianteGuiada es el nombre que identifica a la variante con más apoyo.
	NombreVarianteGuiada = "Guiada"
)

// Motivos que devuelve RECOMENDAR-MISIÓN, con las palabras del pseudocódigo.
const (
	// MotivoErrorRepetido lleva el código del error en el %s.
	MotivoErrorRepetido  = "repitió el error %s"
	MotivoCercanaAlNivel = "la más cercana a tu nivel"
)
