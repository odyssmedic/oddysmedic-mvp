// Paquete model · lo que el motor necesita leer y lo que devuelve.
//
// Capa: dominio.
// Responsabilidad: las estructuras con las que MotorService habla con los repositorios. Son
// «modelos de lectura»: no son una tabla, sino el resultado de una consulta pensada para un
// uso concreto (≈ una proyección o un DTO interno en Java).
package model

// VariantePermitida es una variante autorizada en una posición (una fila de
// posicion_variante) con los datos que usa el motor.
type VariantePermitida struct {
	VarianteID string
	Nombre     string  // Estándar, Guiada
	PorDefecto bool    // la que sale si el tutor no decide otra
	Dificultad float64 // d[v]
	Respuestas int     // n[v]
	Opciones   int     // k[v]: opciones reales de la pregunta
}

// PosicionDeMision es un paso de una misión con sus variantes permitidas.
type PosicionDeMision struct {
	ID         string
	Orden      int // 1, 2, 3...
	PreguntaID string
	// CompetenciaCodigo es la competencia principal de la pregunta (COM-0003). Queda vacía si
	// la pregunta no tiene ninguna; entonces sus respuestas no mueven ningún nivel.
	CompetenciaCodigo string
	// Variantes vienen ordenadas con la variante por defecto primero: es el orden de
	// desempate de ELEGIR-VARIANTE.
	Variantes []VariantePermitida
}

// MisionHabilitada es una misión que el motor puede recomendar.
type MisionHabilitada struct {
	ID              string
	Codigo          string
	NivelProgresion int
	EsDemo          bool
	// Completada dice si este alumno ya terminó alguna sesión de esta misión.
	Completada bool
	// Continuacion es true si la misión continúa la historia de un caso (hay antes otra misión del
	// mismo caso); AnteriorCompletada, si el alumno ya completó alguna de esas anteriores. El motor
	// solo recomienda una continuación si AnteriorCompletada (D-43): si no, sería un spoiler.
	Continuacion       bool
	AnteriorCompletada bool
	Posiciones         []PosicionDeMision
}

// ErrorDelAlumno es un error probable que el alumno eligió, pendiente de refuerzo.
type ErrorDelAlumno struct {
	Codigo string // ERR-0003
	Titulo string // «Confunde sustitución y bloqueo hormonal»
	Veces  int    // VECES(s, e)
	// CompetenciaCodigo es COMPETENCIA(e): la competencia de la pregunta donde lo cometió
	// por última vez.
	CompetenciaCodigo string
}

// VarianteDelMotor son los datos de una variante que hacen falta para calificar un intento.
type VarianteDelMotor struct {
	ID            string
	PreguntaID    string
	Dificultad    float64 // d[v]
	Respuestas    int     // n[v]
	Opciones      int     // k[v]
	PideConfianza bool
	PermiteNoSe   bool
}

// MisionBasica son los datos de una misión que se necesitan para iniciar una sesión.
type MisionBasica struct {
	ID                  string
	Codigo              string
	CasoCodigo          string
	EsDemo              bool
	EstadoEditorial     string
	FeedbackAprendizaje string // Tras confirmar, Al finalizar
	// Jugable es true si su territorio y su mundo están «Disponible».
	Jugable bool
	// Visible es true si la política de visibilidad la ofrece al alumno (por ejemplo, con
	// «solo misiones adaptables», las que no tienen ninguna casilla con 2+ variantes no lo son).
	Visible bool
}

// RespuestaDelAlumno es lo que el alumno envía al responder una parada.
type RespuestaDelAlumno struct {
	SesionID        string
	PosicionID      string
	TipoRespuesta   string  // Opción, No sé u Omisión
	OpcionID        *string // obligatoria solo si el tipo es Opción
	Confianza       string  // Poco, Algo, Mucho; vacía = no se recogió
	CambioRespuesta bool
	TiempoInactivoS *int
	// OrdenRefuerzo es mayor que cero si la respuesta es a una parada de REFUERZO (1, 2…); entonces
	// PosicionID va vacío.
	OrdenRefuerzo int
}

// PreguntaDeExamen es una pregunta tipo examen disponible como refuerzo, con su única variante.
type PreguntaDeExamen struct {
	PreguntaID string
	VarianteID string
	Codigo     string // PEX-0001
}

// CambioDeNivel es el antes y el después de una competencia tras una respuesta.
type CambioDeNivel struct {
	Antes   EstadoCompetencia
	Despues EstadoCompetencia
	// Probabilidad es la P que el motor esperaba antes de ver la respuesta.
	Probabilidad float64
}

// ResultadoDeIntento es lo que devuelve el motor tras registrar una respuesta.
type ResultadoDeIntento struct {
	Intento Intento
	// Cambio queda vacío (nil) cuando la respuesta no aportó evidencia: una omisión, o una
	// pregunta sin competencia principal.
	Cambio *CambioDeNivel
	// SesionFinalizada es true si con esta respuesta se cerró la misión.
	SesionFinalizada bool
}
