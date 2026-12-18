// Paquete repository · las interfaces.
//
// Capa: repositorio.
// Responsabilidad: declarar QUÉ operaciones de datos existen, sin decir cómo se hacen. Los
// servicios dependen de estas interfaces; las implementaciones para PostgreSQL están en los
// archivos pg_*.go.
//
// Equivalente en Java: las interfaces `XxxRepository extends JpaRepository`. La diferencia es
// que aquí cada método se escribe a mano, con su SQL visible, en vez de que Spring lo genere
// a partir del nombre del método.
//
// Regla de la capa: un repositorio no decide nada. No valida reglas de negocio ni calcula:
// recibe datos, ejecuta SQL y devuelve datos. Cuando una consulta no trae filas, devuelve
// model.ErrNoEncontrado.
package repository

import (
	"context"
	"time"

	"oddysmedic/internal/model"
)

// Transaccionador permite ejecutar varias operaciones como una sola unidad atómica.
// Lo implementa *BaseDeDatos (ver conexion.go).
type Transaccionador interface {
	// EnTransaccion ejecuta la operación; si devuelve un error, se deshace todo.
	EnTransaccion(ctx context.Context, operacion func(ctx context.Context) error) error
}

// EstudianteRepository guarda y consulta estudiantes.
type EstudianteRepository interface {
	// Crear inserta un estudiante anónimo y lo devuelve con su id.
	Crear(ctx context.Context) (model.Estudiante, error)
	// MarcarTutorial guarda si el alumno ya vio u omitió el tutorial de la primera misión.
	MarcarTutorial(ctx context.Context, id string, completado bool) error
	// MarcarBienvenida guarda si el alumno ya vio u omitió las pantallas de bienvenida.
	MarcarBienvenida(ctx context.Context, id string, vista bool) error
	// MarcarRefuerzoExplicado guarda si ya se le explicó qué es una parada de refuerzo.
	MarcarRefuerzoExplicado(ctx context.Context, id string, explicado bool) error
	// Existe dice si hay un estudiante con ese id.
	Existe(ctx context.Context, id string) (bool, error)
	// CrearConPerfil inserta un estudiante con nombre y correo. Con creadoEn vacío, la base pone
	// la hora actual. Falla si el correo ya existe.
	CrearConPerfil(ctx context.Context, nombre, correo string, creadoEn time.Time) (model.Estudiante, error)
	// BuscarPorCorreo devuelve el estudiante con ese correo (sin distinguir mayúsculas), o
	// model.ErrNoEncontrado.
	BuscarPorCorreo(ctx context.Context, correo string) (model.Estudiante, error)
	// Obtener devuelve un estudiante por su id, o model.ErrNoEncontrado.
	Obtener(ctx context.Context, id string) (model.Estudiante, error)
}

// CompetenciaRepository guarda la memoria del tutor: θ y n por alumno y competencia.
type CompetenciaRepository interface {
	// Nivel devuelve θ, n y estado de un alumno en una competencia. Si aún no hay registro,
	// devuelve los valores iniciales (θ = 0, n = 0). Con bloquear = true reserva la fila
	// hasta el final de la transacción, para que dos respuestas simultáneas no se pisen.
	Nivel(ctx context.Context, estudianteID, competenciaCodigo string, bloquear bool) (model.EstadoCompetencia, error)
	// Guardar escribe el nivel (lo crea o lo actualiza).
	Guardar(ctx context.Context, estado model.EstadoCompetencia) error
	// ListarDeEstudiante devuelve todos los niveles registrados de un alumno.
	ListarDeEstudiante(ctx context.Context, estudianteID string) ([]model.EstadoCompetencia, error)
}

// MotorRepository reúne las lecturas y escrituras de contenido que hace el motor.
type MotorRepository interface {
	// Mision devuelve los datos básicos de una misión.
	Mision(ctx context.Context, misionID string) (model.MisionBasica, error)
	// PosicionesDeMision devuelve los pasos de una misión, en orden, con sus variantes
	// permitidas (la variante por defecto primero).
	PosicionesDeMision(ctx context.Context, misionID string) ([]model.PosicionDeMision, error)
	// MisionesHabilitadas devuelve las misiones que se pueden recomendar a un alumno, con
	// sus posiciones, ordenadas por nivel de progresión y código.
	MisionesHabilitadas(ctx context.Context, estudianteID string) ([]model.MisionHabilitada, error)
	// ErroresDelAlumno devuelve los errores probables pendientes de refuerzo, del más
	// repetido al menos repetido.
	ErroresDelAlumno(ctx context.Context, estudianteID string) ([]model.ErrorDelAlumno, error)
	// Variante devuelve d, n, k y las opciones de respuesta de una variante. Con
	// bloquear = true reserva la fila hasta el final de la transacción.
	Variante(ctx context.Context, varianteID string, bloquear bool) (model.VarianteDelMotor, error)
	// PreguntasDeExamen devuelve hasta `limite` preguntas tipo examen cuya competencia Principal es
	// la dada, primero las que el alumno menos ha visto.
	PreguntasDeExamen(ctx context.Context, competenciaCodigo, estudianteID string, limite int) ([]model.PreguntaDeExamen, error)
	// MisionesCompletadas cuenta las misiones distintas (por código) que el alumno ya terminó.
	MisionesCompletadas(ctx context.Context, estudianteID string) (int, error)
	// GuardarCalibracion escribe los nuevos d y n de una variante.
	GuardarCalibracion(ctx context.Context, varianteID string, dificultad float64, respuestas int) error
	// CompetenciaPrincipal devuelve el código de la competencia principal de una pregunta,
	// o una cadena vacía si no tiene.
	CompetenciaPrincipal(ctx context.Context, preguntaID string) (string, error)
	// OpcionEsCorrecta dice si una opción es la correcta. Devuelve model.ErrNoEncontrado si
	// la opción no pertenece a esa pregunta.
	OpcionEsCorrecta(ctx context.Context, opcionID, preguntaID string) (bool, error)
	// CodigoDeCatalogo busca el código de una entrada del catálogo por grupo y etiqueta.
	// Devuelve nil si no existe.
	CodigoDeCatalogo(ctx context.Context, grupo, etiqueta string) (*string, error)
}

// ReinicioRepository borra el progreso de los alumnos y restaura la calibración de las variantes.
type ReinicioRepository interface {
	// ContarProgreso cuenta lo que un reinicio borraría.
	ContarProgreso(ctx context.Context) (model.ResumenDeProgreso, error)
	// BorrarProgreso borra estudiantes, sesiones, intentos, niveles, decisiones y calificaciones.
	BorrarProgreso(ctx context.Context) error
	// VariantesParaReiniciar lista las variantes con su dificultad editorial y su nombre.
	VariantesParaReiniciar(ctx context.Context) ([]model.VarianteParaReiniciar, error)
	// RestaurarCalibracion fija d de una variante y deja n_respuestas en 0.
	RestaurarCalibracion(ctx context.Context, varianteID string, dificultad float64) error
	// BorrarProgresoDe borra el progreso de UN estudiante (sesiones, respuestas, niveles,
	// decisiones y calificaciones) y deja su fila de estudiante. No toca la calibración de las
	// variantes: es global y la comparten todos los alumnos.
	BorrarProgresoDe(ctx context.Context, estudianteID string) error
}

// DecisionRepository guarda y consulta las decisiones del motor.
type DecisionRepository interface {
	// Registrar inserta una decisión y la devuelve con su id y su fecha.
	Registrar(ctx context.Context, decision model.DecisionAdaptativa) (model.DecisionAdaptativa, error)
	// PlanDeSesion devuelve las decisiones de variante de una sesión, una por posición.
	PlanDeSesion(ctx context.Context, sesionID string) ([]model.DecisionAdaptativa, error)
	// RefuerzoDeSesion devuelve el plan de refuerzo de una sesión (las preguntas tipo examen que el
	// motor eligió al terminar la misión), en orden. Vacío si no hubo refuerzo.
	RefuerzoDeSesion(ctx context.Context, sesionID string) ([]model.DecisionAdaptativa, error)
	// RecomendacionVigente devuelve la última recomendación de misión que el alumno aún no
	// ha usado, o nil si no hay ninguna.
	RecomendacionVigente(ctx context.Context, estudianteID string) (*model.DecisionAdaptativa, error)
	// VincularDestino anota en qué sesión se aplicó una recomendación.
	VincularDestino(ctx context.Context, decisionID, sesionID string) error
	// ListarDeEstudiante devuelve las últimas decisiones de un alumno, de la más reciente a
	// la más antigua.
	ListarDeEstudiante(ctx context.Context, estudianteID string, limite int) ([]model.DecisionAdaptativa, error)
}

// SesionRepository guarda sesiones, intentos y el feedback de cierre.
type SesionRepository interface {
	// Crear inserta una sesión «En curso» y la devuelve con su id y su hora de inicio.
	Crear(ctx context.Context, sesion model.Sesion) (model.Sesion, error)
	// Obtener devuelve una sesión por su id.
	Obtener(ctx context.Context, id string) (model.Sesion, error)
	// Finalizar marca la sesión como «Finalizada» con su hora de fin.
	Finalizar(ctx context.Context, id string, fin time.Time) error
	// UltimaFinalizada devuelve la sesión terminada más reciente del alumno, o nil.
	UltimaFinalizada(ctx context.Context, estudianteID string) (*model.Sesion, error)
	// SesionesPreviasDelCaso cuenta las sesiones anteriores del alumno sobre un caso
	// (por código lógico) y cuántas de ellas fueron de la misma misión.
	SesionesPreviasDelCaso(ctx context.Context, estudianteID, casoCodigo, misionCodigo string) (delCaso, deLaMision int, err error)

	// MostrarIntento registra que una posición se mostró: crea el intento «Pendiente» si no
	// existía y, en cualquier caso, devuelve el intento de esa posición.
	MostrarIntento(ctx context.Context, intento model.Intento) (model.Intento, error)
	// IntentoDeRefuerzo devuelve el intento de una parada de refuerzo (preguntas tipo examen,
	// D-45), identificada por su orden (1, 2…).
	IntentoDeRefuerzo(ctx context.Context, sesionID string, orden int, bloquear bool) (model.Intento, error)
	// IntentoDePosicion devuelve el intento de una posición de la sesión. Con bloquear = true
	// reserva la fila hasta el final de la transacción.
	IntentoDePosicion(ctx context.Context, sesionID, posicionID string, bloquear bool) (model.Intento, error)
	// CompletarIntento escribe la respuesta definitiva de un intento «Pendiente».
	CompletarIntento(ctx context.Context, intento model.Intento) error
	// IntentosDeSesion devuelve los intentos de una sesión en el orden de sus posiciones.
	IntentosDeSesion(ctx context.Context, sesionID string) ([]model.Intento, error)
	// EsLaPrimeraSesion dice si ninguna otra sesión del alumno empezó antes que esta.
	EsLaPrimeraSesion(ctx context.Context, estudianteID, sesionID string) (bool, error)
	// ExposicionesPrevias cuenta cuántas veces se le mostró antes al alumno la misma
	// pregunta lógica (cualquier versión).
	ExposicionesPrevias(ctx context.Context, estudianteID, preguntaID string) (int, error)

	// GuardarFeedback escribe la opinión del alumno sobre una sesión (la crea o la reemplaza).
	GuardarFeedback(ctx context.Context, feedback model.FeedbackSesion) (model.FeedbackSesion, error)
	// Feedback devuelve la opinión guardada de una sesión, o nil si no hay.
	Feedback(ctx context.Context, sesionID string) (*model.FeedbackSesion, error)
}
