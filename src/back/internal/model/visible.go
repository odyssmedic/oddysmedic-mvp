// Paquete model · lo que el alumno puede ver.
//
// Capa: dominio.
// Responsabilidad: los «modelos de lectura» con los que se arma cada respuesta al alumno.
//
// CONTRATO DE VISIBILIDAD (decisión D13 del PDF). Estas estructuras son la primera barrera:
// NO TIENEN campos para titulo_interno, tema_codigo, objetivo, notas, interpretacion_dato ni
// rol_problema. Como el repositorio llena estas estructuras y no las de contenido.go, un dato
// privado no puede llegar al navegador ni por descuido: no hay dónde ponerlo.
//
// Lo que solo puede verse DESPUÉS de responder (es_correcta, explicaciones) vive en tipos
// aparte (PreguntaResuelta, OpcionResuelta), que el servicio solo pide cuando corresponde.
package model

import "time"

// MundoVisible es un mundo tal como lo ve el alumno en el mapa.
type MundoVisible struct {
	Codigo      string
	Nombre      string
	Estado      string // Disponible o Próximamente
	Orden       int
	Territorios int // cuántos territorios tiene
	Misiones    int // cuántas misiones jugables tiene
}

// TerritorioVisible es un territorio tal como lo ve el alumno.
type TerritorioVisible struct {
	Codigo      string
	Nombre      string
	Estado      string
	Icono       *string
	Orden       int
	Misiones    int
	MundoCodigo string
	MundoNombre string
}

// PacienteVisible son los datos del paciente que se pueden mostrar ANTES de empezar una
// misión. El alias, la edad y el sexo siempre que estén definidos (D-35); el motivo de consulta
// y el contexto asistencial solo si están en la lista blanca de la variante por defecto del
// primer puesto (D-20). Lo que no se puede mostrar llega nil.
type PacienteVisible struct {
	Alias               *string
	Edad                *float64
	UnidadEdad          *string
	Sexo                *string
	MotivoConsulta      *string
	ContextoAsistencial *string
}

// MisionVisible es una misión tal como aparece en la lista de un territorio.
type MisionVisible struct {
	ID                  string
	Codigo              string
	TituloPublico       string // sin diagnóstico ni pistas
	TerritorioCodigo    string
	TerritorioNombre    string
	MundoCodigo         string
	MundoNombre         string
	NivelProgresion     int
	FeedbackAprendizaje string
	Paradas             int // número de posiciones
	// TiempoEstimadoS se calcula: lectura inicial + transiciones + la variante por defecto de
	// cada puesto (el Excel lo trae calculado y por eso no se importa, D12).
	TiempoEstimadoS int
	Paciente        PacienteVisible

	// Datos del alumno que consulta.
	// UltimaSesionID es su última sesión terminada de esta misión (nil si no la jugó).
	UltimaSesionID *string
	// Marcas son los resultados de esa sesión, una por parada: Correcta, Incorrecta, No sé u
	// Omisión.
	Marcas []string

	// Continuacion es true si la misión CONTINÚA la historia de un caso: antes hay otra misión del
	// mismo caso (ver repository.precedeA). Mostraría datos posteriores al diagnóstico.
	Continuacion bool
	// AnteriorID y AnteriorTitulo son la misión visible inmediatamente anterior de la historia
	// (nil si no hay ninguna visible, aunque Continuacion sea true).
	AnteriorID     *string
	AnteriorTitulo *string
	// AnteriorCompletada dice si el alumno ya completó alguna misión anterior de esta historia.
	AnteriorCompletada bool
}

// ParadaDeMision es un paso de una misión con su título público.
type ParadaDeMision struct {
	PosicionID string
	Orden      int
	// Titulo es el tipo de decisión (Diagnóstico, Tratamiento...). El objetivo del nodo es
	// privado y no está aquí.
	Titulo            string
	PreguntaID        string
	CompetenciaCodigo string
	CompetenciaNombre string
}

// PreguntaVisible es lo que se muestra de una pregunta y de la variante elegida.
type PreguntaVisible struct {
	PreguntaID      string
	Enunciado       string
	Formato         string
	VarianteID      string
	VarianteNombre  string // Estándar, Guiada
	PideConfianza   bool
	PermiteNoSe     bool
	TiempoEstimadoS *int
}

// OpcionVisible es una alternativa ANTES de responder: no dice si es la correcta.
type OpcionVisible struct {
	ID    string
	Orden int
	Texto string
}

// CasoVisible son los campos estables del caso que una variante PUEDE autorizar. El
// servicio solo usa los que la lista blanca de la variante nombra.
type CasoVisible struct {
	AliasPaciente       *string
	Edad                *float64
	EstadoEdad          string
	UnidadEdad          *string
	Sexo                string
	MotivoConsulta      string
	HistoriaActual      string
	Antecedentes        string
	Alergias            string
	ContextoAsistencial string
	ContextoGeografico  string
}

// DatoAutorizado es una fila de la lista blanca de una variante, ya filtrada por el corte
// del nodo y por las reglas «Prohibido». Si es un evento, trae sus datos visibles.
type DatoAutorizado struct {
	TipoDato    string // Campo caso o Evento
	CampoCaso   *string
	Funcion     string // Esencial o Complementario
	OrdenVisual int

	// Solo para eventos. interpretacion_dato, rol_problema y nota_editorial NO están aquí.
	TipoEvento      *string // etiqueta del catálogo: Laboratorio, Signo...
	MomentoClinico  *string
	OrdenClinico    *int
	Dato            *string
	ValorNumero     *float64
	ValorTexto      *string
	Unidad          *string
	RefInferior     *float64
	RefSuperior     *float64
	ReferenciaTexto *string
	Presencia       *string
	Via             *string
	Frecuencia      *string
	Duracion        *string
}

// OpcionResuelta es una alternativa DESPUÉS de responder: ya dice si es correcta y por qué.
// OrigenDePregunta dice de dónde viene una pregunta tipo examen (D-49): su fuente real si la trae
// (por ejemplo «ENAM 2023») o, si es de ejemplo, el paciente del caso del que se reformuló.
type OrigenDePregunta struct {
	Fuente        *string // fuente_opcional del Excel; nil si está vacía
	PacienteAlias *string // paciente del caso de la pregunta de origen; nil si no hay origen conocido
}

// PerlaClinica es un mensaje breve y memorable de un recurso tipo «Perla». Solo sale tras responder
// (dentro de la corrección) o en el resultado de la misión: nunca antes.
type PerlaClinica struct {
	Codigo    string // PER-0003
	Titulo    string
	Contenido string
	// EstadoEditorial dice si el contenido está validado; con cualquier otro estado la pantalla
	// avisa «Contenido sin validación médica».
	EstadoEditorial string
}

type OpcionResuelta struct {
	ID          string
	Orden       int
	Texto       string
	EsCorrecta  bool
	Explicacion *string
	ErrorCodigo *string // error probable del distractor (ERR-0003)
	ErrorTitulo *string
	// PerlaTrasError es la perla de uso automático «Tras error» ligada al error probable de esta
	// opción (nil si no hay). Solo se muestra si el alumno ELIGIÓ esta opción y falló.
	PerlaTrasError *PerlaClinica
}

// PreguntaResuelta es la corrección de una pregunta: solo se pide tras responder.
type PreguntaResuelta struct {
	Explicacion       string
	Retroalimentacion *string
	Opciones          []OpcionResuelta
}

// Competencia es una competencia del banco, por su código lógico.
type Competencia struct {
	Codigo string // COM-0003
	Nombre string // Formulación diagnóstica
}

// IntentoDelHistorial es una respuesta calificada del alumno con lo necesario para la
// pantalla de progreso y para el resultado de una sesión.
type IntentoDelHistorial struct {
	SesionID      string
	MisionID      string
	MisionTitulo  string
	PacienteAlias *string
	// Edad, unidad y sexo del paciente (nil si no están definidos): sirven para escribir
	// «Nombre, 68 años» y para elegir su retrato en el progreso y en los casos recientes.
	PacienteEdad       *float64
	PacienteUnidadEdad *string
	PacienteSexo       *string
	// SesionFinalizada dice si la sesión de este intento ya terminó. «Misiones recientes» solo
	// muestra las terminadas (un resultado solo existe cuando la sesión cierra).
	SesionFinalizada  bool
	PosicionID        string
	Orden             int
	Titulo            string // tipo de decisión
	CompetenciaCodigo *string
	TipoRespuesta     string
	Resultado         *string
	OpcionID          *string
	RespuestaTexto    *string // texto de la opción elegida
	Confianza         string
	Segundos          int
	TiempoEstimadoS   *int
	RespondidoEn      time.Time
	Probabilidad      *float64
	ThetaAntes        *float64
	ThetaDespues      *float64
	// NDespues es cuántas respuestas calificadas llevaba el alumno en esa competencia tras
	// esta (1 = fue la primera).
	NDespues    int
	ErrorCodigo *string
	ErrorTitulo *string
	// Retroalimentacion es el mensaje educativo general de la pregunta.
	Retroalimentacion *string
	// PreguntaID y VarianteID dicen qué pregunta y qué variante vio el alumno; TipoParada, si fue una
	// parada de caso o de refuerzo (preguntas tipo examen, D-45); CompetenciaNombre, el título de la
	// competencia Principal de la pregunta.
	PreguntaID        string
	VarianteID        string
	TipoParada        string
	CompetenciaNombre *string
}

// DecisionVisible es una decisión del motor contada para el alumno.
type DecisionVisible struct {
	Tipo           string // Misión o Variante
	MisionTitulo   string
	PosicionOrden  *int
	VarianteNombre *string
	Motivo         string
	Probabilidad   *float64
	Fecha          time.Time
}

// AvanceDeTerritorio dice cuántas misiones de un territorio completó el alumno.
type AvanceDeTerritorio struct {
	TerritorioCodigo string
	TerritorioNombre string
	MundoNombre      string
	Completadas      int
	Total            int
}
