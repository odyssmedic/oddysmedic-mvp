// Paquete model · vocabulario del dominio.
//
// Capa: dominio.
// Responsabilidad: los valores fijos del DER v2 como constantes con nombre. Son los mismos
// textos que aceptan los CHECK de la base de datos; tenerlos aquí evita escribir «Finalizada»
// a mano en veinte sitios y equivocarse en una tilde.
//
// Equivalente en Java: los enum del dominio.
package model

// Estados de una sesión (sesion.estado).
const (
	SesionEnCurso    = "En curso"
	SesionFinalizada = "Finalizada"
	SesionAbandonada = "Abandonada"
)

// Modos de una sesión (sesion.modo).
const (
	ModoAprendizaje = "Aprendizaje"
	ModoExamen      = "Examen"
)

// Tipos de respuesta de un intento (intento.tipo_respuesta).
const (
	RespuestaOpcion    = "Opción"
	RespuestaNoSe      = "No sé"
	RespuestaOmision   = "Omisión"
	RespuestaPendiente = "Pendiente" // mostrado pero aún sin responder
)

// Resultados de un intento calificado (intento.resultado).
const (
	ResultadoCorrecta   = "Correcta"
	ResultadoIncorrecta = "Incorrecta"
	ResultadoNoSe       = "No sé"
)

// Confianza declarada por el alumno (intento.confianza).
const (
	ConfianzaPoco       = "Poco"
	ConfianzaAlgo       = "Algo"
	ConfianzaMucho      = "Mucho"
	ConfianzaNoRecogida = "No recogida"
)

// Ayuda recibida antes de responder (intento.ayuda_recibida).
const (
	AyudaNinguna = "Ninguna"
	AyudaPista   = "Pista"
	AyudaGuiada  = "Guiada"
)

// Tipos de decisión adaptativa (decision_adaptativa.tipo).
const (
	DecisionMision   = "Misión"   // una recomendación de RECOMENDAR-MISIÓN
	DecisionVariante = "Variante" // una variante fijada por ELEGIR-VARIANTE
	DecisionRefuerzo = "Refuerzo" // una pregunta tipo examen elegida como refuerzo (D-45)
)

// Códigos de las reglas del motor, sembradas por la migración 000005.
const (
	ReglaErrorRepetido  = "MOT-0001" // RECOMENDAR-MISIÓN, regla 1
	ReglaCercanaALaMeta = "MOT-0002" // RECOMENDAR-MISIÓN, regla 2
	ReglaElegirVariante = "MOT-0003" // ELEGIR-VARIANTE
	// ReglaDiagnostico es la regla 0 (D-44): las primeras misiones de un alumno nuevo.
	ReglaDiagnostico = "MOT-0004"
	// ReglaRefuerzoExamen es la que agrega preguntas tipo examen al final de una misión (D-45).
	ReglaRefuerzoExamen = "MOT-0005"
)

// Tipos de parada de un intento (intento.tipo_parada, D-45): las de caso pertenecen a una posición
// de la misión; las de refuerzo son preguntas tipo examen que se agregan al final.
const (
	ParadaCaso     = "Caso"
	ParadaRefuerzo = "Refuerzo"
)

// FormatoExamen es el formato (pregunta.formato) de las preguntas tipo examen: no tienen caso ni nodo.
const FormatoExamen = "Examen"

// Momento del feedback de una misión (mision.feedback_aprendizaje).
//
// La columna se sigue importando tal cual viene en el Excel, pero YA NO decide qué ve el alumno
// (ver PoliticaDeFeedbackEfectiva y la decisión D-34).
const (
	FeedbackTrasConfirmar = "Tras confirmar" // la corrección se muestra tras cada respuesta
	FeedbackAlFinalizar   = "Al finalizar"   // la corrección se muestra al cerrar la misión
)

// PoliticaDeFeedbackEfectiva es la política de corrección que aplica el servidor en TODAS las
// misiones: el alumno recibe la corrección (acierto, explicaciones, «Para recordar» y error
// probable) apenas responde cada parada.
//
// Por qué una constante: el equipo decidió que el feedback sea siempre inmediato, aunque el
// Excel marque «Al finalizar» en 33 de las 34 misiones. Tener el valor en un solo sitio evita
// que la regla se reparta en varios `if` y permite cambiarla algún día en un único lugar.
const PoliticaDeFeedbackEfectiva = FeedbackTrasConfirmar

// Estados de mundos y territorios.
const (
	EstadoDisponible   = "Disponible"
	EstadoProximamente = "Próximamente"
)

// Estados editoriales de las tablas versionadas.
const (
	EditorialBorrador          = "Borrador"
	EditorialListoParaRevision = "Listo para revisión"
	EditorialObservado         = "Observado"
	EditorialValidado          = "Validado"
	EditorialRetirado          = "Retirado"
)

// Tipos de recurso (recurso.tipo) y roles de un vínculo (vinculo_recurso.rol).
const (
	RecursoCompetencia   = "Competencia"
	RecursoError         = "Error"
	RecursoPrerrequisito = "Prerrequisito"
	RecursoPerla         = "Perla"
	RecursoFAQ           = "FAQ"

	RolPrincipal     = "Principal"
	RolSecundaria    = "Secundaria"
	RolPrerrequisito = "Prerrequisito"
	RolApoyo         = "Apoyo"
)

// Tipos de dato de la lista blanca (variante_dato.tipo_dato).
const (
	DatoCampoCaso = "Campo caso"
	DatoEvento    = "Evento"
)

// Grupos del catálogo que el código consulta por nombre.
const (
	GrupoPropositoExposicion = "proposito_exposicion"
)

// Propósitos de exposición de una sesión (etiquetas del catálogo proposito_exposicion).
const (
	PropositoPrimeraExposicion = "Primera exposición"
	PropositoRepeticion        = "Repetición"
	PropositoReutilizacion     = "Reutilización"
)

// Estados de una misión para un alumno concreto. No se guardan: se calculan al listar.
const (
	MisionCompletada  = "Completada"
	MisionRecomendada = "Recomendada"
	MisionDisponible  = "Disponible"
)
