// Paquete model · entidades de operación.
//
// Capa: dominio.
// Responsabilidad: las tablas que la plataforma llena mientras el alumno juega (DER v2,
// sección 7): estudiante, sesion, intento, estado_competencia, decision_adaptativa y
// feedback_sesion.
//
// Convención de punteros: un campo `*string` o `*time.Time` es un dato que PUEDE faltar
// (columna que admite NULL). En Go un string nunca es null, así que «puede faltar» se
// expresa con un puntero: nil significa «sin valor». En Java sería un campo que admite null
// o un Optional.
package model

import "time"

// Estudiante es quien juega. Hoy se crea anónimo: la identidad real llegará con la
// autenticación.
type Estudiante struct {
	ID                string
	UniversidadCodigo *string // código del catálogo «universidad»
	EtapaAcademica    *string // 1.º a 7.º año, Internado, Residente, Otro
	// Nombre y Correo los llenan, por ahora, solo los perfiles de la demo; la Tarea 4 los usará
	// para los alumnos reales. Son nil en un alumno anónimo.
	Nombre *string
	Correo *string
	// TutorialCompletado: el alumno ya vio u omitió el tutorial de la primera misión (D-46).
	TutorialCompletado bool
	// BienvenidaVista: el alumno ya vio u omitió las pantallas de bienvenida (D-48).
	BienvenidaVista bool
	// RefuerzoExplicado: ya se le explicó qué es la parada de refuerzo (D-50).
	RefuerzoExplicado bool
	CreadoEn          time.Time
}

// Sesion es una exposición de un estudiante a una misión (a una revisión exacta de ella).
type Sesion struct {
	ID                  string
	EstudianteID        string
	MisionID            string
	Inicio              time.Time
	Fin                 *time.Time // vacío mientras está en curso
	Estado              string     // En curso, Finalizada, Abandonada
	Modo                string     // Aprendizaje, Examen
	PropositoExposicion *string    // código del catálogo: por qué se le dio esta misión
	NoSeHabilitado      bool       // si la sesión permite responder «No sé»
	EsDemo              bool
}

// Intento es un paso mostrado y su respuesta. Es la tabla más importante para el tutor:
// desde un intento se llega a la variante, la pregunta, el nodo y el caso exactos que vio
// el alumno.
type Intento struct {
	ID              string
	SesionID        string
	PosicionID      string     // en qué paso de la misión estaba; vacío en una parada de refuerzo
	TipoParada      string     // ParadaCaso o ParadaRefuerzo (D-45)
	OrdenRefuerzo   int        // 1, 2… en una parada de refuerzo; 0 en una de caso
	VarianteID      string     // qué versión de la pregunta vio
	PreguntaID      string     // la pregunta de esa variante
	OpcionID        *string    // qué eligió; vacío si «No sé», omisión o pendiente
	TipoRespuesta   string     // Opción, No sé, Omisión, Pendiente
	Resultado       *string    // Correcta, Incorrecta, No sé; vacío si no se califica
	MostradoEn      time.Time  // cuándo el servidor envió la parada
	RespondidoEn    *time.Time // cuándo llegó la respuesta
	TiempoInactivoS *int       // segundos con la pestaña oculta
	Confianza       string     // Poco, Algo, Mucho, No recogida
	CambioRespuesta bool       // si cambió de opción antes de confirmar
	AyudaRecibida   string     // Ninguna, Pista, Guiada
	NIntento        int        // veces que ha visto esta pregunta, contando esta

	// Fotos del motor al calificar (docs/DECISIONES.md, D-10). Vacías si no hubo evidencia.
	ProbabilidadEstimada *float64 // P que el motor esperaba
	ThetaAntes           *float64 // θ del alumno antes
	ThetaDespues         *float64 // θ del alumno después
}

// EstaRespondido dice si el intento ya tiene una respuesta definitiva.
//
// No recibe parámetros. Devuelve false mientras el intento esté «Pendiente».
// Existe para que la regla «una respuesta registrada no se cambia» se pregunte igual en
// todas partes.
func (i Intento) EstaRespondido() bool {
	return i.TipoRespuesta != RespuestaPendiente
}

// SegundosDeRespuesta devuelve cuánto tardó el alumno en responder.
//
// No recibe parámetros. Devuelve los segundos entre «mostrado» y «respondido», o 0 si aún
// no respondió.
// Existe porque el tiempo no se guarda: se calcula de las dos marcas (regla D12 del PDF).
func (i Intento) SegundosDeRespuesta() int {
	if i.RespondidoEn == nil {
		return 0
	}
	return int(i.RespondidoEn.Sub(i.MostradoEn).Round(time.Second).Seconds())
}

// EstadoCompetencia es la memoria del tutor sobre un alumno y una competencia: θ[s, c] y
// n[s, c] del pseudocódigo, más la etiqueta que ve el alumno.
type EstadoCompetencia struct {
	EstudianteID      string
	CompetenciaCodigo string  // código lógico: COM-0003
	Theta             float64 // θ[s, c]
	N                 int     // n[s, c]
	Estado            string  // Sin evidencia suficiente, En progreso, Refuerzo sugerido, Adecuado
	// ActualizadoEn es cuándo se guardó este nivel. Si va vacío, la base pone la hora actual.
	// Lo pone el servicio con su reloj (inyectable) para que una simulación tenga fechas coherentes.
	ActualizadoEn time.Time
}

// DecisionAdaptativa explica por qué el alumno vio lo que vio. Es REGISTRAR-DECISIÓN del
// pseudocódigo. Hay dos tipos (ver D-09):
//
//	Misión   → una recomendación de RECOMENDAR-MISIÓN
//	Variante → la variante que ELEGIR-VARIANTE fijó para una posición. Las decisiones
//	           «Variante» de una sesión forman su plan.
type DecisionAdaptativa struct {
	ID                   string
	EstudianteID         string
	SesionOrigenID       *string // sesión que dio la evidencia para decidir
	ReglaCodigo          string  // MOT-0001 … MOT-0005
	MisionElegidaID      string
	SesionDestinoID      *string  // sesión en la que se aplicó la decisión
	ProbabilidadEstimada *float64 // P de acierto que el motor estimó para lo elegido
	Motivo               string   // el porqué, en una frase
	// Fecha es cuándo se tomó la decisión. Si va vacía al registrar, la base pone la hora actual;
	// el servicio la llena con su reloj (inyectable) para que una simulación tenga fechas coherentes.
	Fecha             time.Time
	EsDemo            bool
	Tipo              string  // Misión o Variante
	PosicionID        *string // solo en decisiones de variante
	VarianteElegidaID *string // solo en decisiones de variante
	// Detalle guarda los números de la decisión: la P de cada candidata, el error que
	// disparó la regla, la distancia a la meta. Se guarda como JSON.
	//
	// Propio de Go: map[string]any es un diccionario de texto a «cualquier cosa»
	// (≈ Map<String, Object> de Java).
	Detalle map[string]any
}

// FeedbackSesion es la opinión del alumno al cerrar el caso.
type FeedbackSesion struct {
	SesionID     string
	Calificacion int     // de 1 a 5
	Comentario   *string // opcional
	CreadoEn     time.Time
}

// Límites de la calificación del feedback (los mismos del CHECK de la base).
const (
	CalificacionMinima = 1
	CalificacionMaxima = 5
)
