// Paquete model · entidades de contenido.
//
// Capa: dominio.
// Responsabilidad: las tablas que se llenan desde el banco del equipo médico (DER v2,
// sección 6): el paciente, su historia, las preguntas, los recursos y las misiones.
//
// Cómo se expresan las relaciones: una referencia a otra entidad se guarda por su
// clave_excel (CasoClave = "CAS-0001-v01"), no por su uuid. Así una entidad se puede armar
// leyendo el Excel, antes de que exista en la base. El repositorio convierte cada clave en el
// uuid correspondiente al guardar (regla general del mapeo, sección 8 del PDF).
//
// Estas estructuras SÍ contienen los campos privados (titulo_interno, objetivo...): son para
// importar. Lo que se envía al alumno usa otras estructuras, en visible.go, que no los tienen.
package model

import "time"

// Catalogo es una entrada de las listas que edita el equipo médico.
type Catalogo struct {
	Codigo      string // TEM-HIPOT, VOC-008-03
	Grupo       string // tema, tipo_evento, etiqueta...
	Etiqueta    string // el texto que lee una persona
	PadreCodigo *string
	Definicion  *string
	Activo      bool
}

// Mundo es el primer nivel de navegación (Medicina Interna).
type Mundo struct {
	Codigo string
	Nombre string
	Orden  int
}

// Territorio es el segundo nivel de navegación (Endocrinología).
type Territorio struct {
	Codigo      string
	MundoCodigo string
	Nombre      string
	Icono       *string // lo pone el equipo técnico; el Excel no lo trae
	Orden       int
}

// Version reúne las columnas comunes de las cinco tablas versionadas: caso, recurso,
// pregunta, variante y mision.
//
// Propio de Go: no hay herencia. Para reutilizar campos se «incrusta» una estructura dentro
// de otra (ver Caso más abajo): sus campos quedan disponibles como si fueran propios. Es lo
// más parecido a una clase base con @MappedSuperclass en Java.
type Version struct {
	Codigo          string     // identidad lógica: CAS-0001
	Version         int        // 1, 2, 3...
	ClaveExcel      string     // clave de revisión del banco: CAS-0001-v01
	EstadoEditorial string     // Borrador, Listo para revisión, Observado, Validado, Retirado
	EsDemo          bool       // true = nunca en producción
	CreadoEn        *time.Time // vacío si el Excel no trae la fecha
	ModificadoEn    *time.Time
	// Huella es un hash del contenido de esta revisión, incluidos sus hijos. Sirve para
	// saber si cambió desde la última importación (regla K15, decisión D-11).
	Huella string
}

// Caso es el paciente completo y reutilizable.
type Caso struct {
	Version
	TituloInterno       string // privado
	AliasPaciente       *string
	Edad                *float64
	EstadoEdad          string // Definido, No aplica, Pendiente, No definido
	UnidadEdad          *string
	Sexo                string
	MotivoConsulta      string
	HistoriaActual      string
	Antecedentes        string
	Alergias            string
	ContextoAsistencial string
	ContextoGeografico  string
	Idioma              string
	TemaCodigo          string  // privado: revela el diagnóstico
	Origen              *string // privado
	Autor               *string // privado
	NotasEditoriales    *string // privado
	Fuente              *string // privado
}

// CasoEtiqueta es una etiqueta secundaria de un caso.
type CasoEtiqueta struct {
	CasoClave      string
	EtiquetaCodigo string
}

// Evento es un dato clínico que aparece en un momento de la historia.
type Evento struct {
	ClaveExcel             string // EVE-0007
	CasoClave              string
	OrdenClinico           int    // cuándo aparece
	MomentoClinico         string // código de catálogo (Pruebas, Tratamiento...)
	TipoEvento             string // código de catálogo (Laboratorio, Signo...)
	MinutoRelativo         *float64
	Dato                   string // TSH, levotiroxina
	EstadoDato             string
	ValorNumero            *float64
	ValorTexto             *string
	Unidad                 *string
	RefInferior            *float64
	RefSuperior            *float64
	ReferenciaTexto        *string
	InterpretacionDato     *string // privado: Alto, Bajo, Normal...
	Presencia              *string // Presente, Ausente
	RolProblema            *string // privado: Principal, Secundario, Diferencial
	EventoRelacionadoClave *string
	Via                    *string
	Frecuencia             *string
	Duracion               *string
	NotaEditorial          *string // privado
}

// Nodo es un punto de decisión en la historia, con su corte temporal.
type Nodo struct {
	ClaveExcel        string // NOD-0001
	CasoClave         string
	TipoDecision      string // código de catálogo (Diagnóstico, Tratamiento...)
	Objetivo          string // privado
	Corte             int    // solo se ven los eventos con orden_clinico <= corte
	GrupoEquivalencia *string
}

// Recurso es una competencia, un error probable, un prerrequisito, una perla o una FAQ.
type Recurso struct {
	Version
	Tipo      string
	Titulo    string
	Contenido string
	Gravedad  *string
	Fuente    *string
}

// Pregunta es la formulación concreta con la que se evalúa un nodo.
type Pregunta struct {
	Version
	NodoClave         string
	Enunciado         string
	Formato           string // SBA
	Explicacion       string // solo tras responder
	Retroalimentacion *string
	ModoDatos         string
	Responsable       *string
	Fuente            *string
	// OrigenCodigo es el código lógico (PRE-0034) de la pregunta de caso de la que se reformuló una
	// pregunta de examen de ejemplo; nil en las demás (D-49).
	OrigenCodigo *string
}

// Opcion es una alternativa de una pregunta.
type Opcion struct {
	ClaveExcel           string // OPC-0001
	PreguntaClave        string
	Orden                int
	Texto                string
	EsCorrecta           bool // nunca se envía antes de responder
	Explicacion          *string
	ErrorPrincipalClave  *string
	ErrorSecundarioClave *string
}

// Variante es una configuración de qué información se muestra para una pregunta.
type Variante struct {
	Version
	PreguntaClave       string
	Nombre              string // Estándar, Guiada
	DificultadEditorial string // Básica, Intermedia, Avanzada
	// DificultadMotor es el d inicial que entra al motor. Lo calcula el importador a partir
	// de la dificultad editorial y de si la variante es guiada.
	DificultadMotor float64
	TiempoEstimadoS *int
	PideConfianza   bool
	PermiteNoSe     bool
}

// VarianteDato es una fila de la lista blanca: un dato que la variante puede mostrar.
type VarianteDato struct {
	ClaveExcel    string // VDA-0001
	VarianteClave string
	TipoDato      string // Campo caso o Evento
	CampoCaso     *string
	EventoClave   *string
	Funcion       string // Esencial, Complementario
	OrdenVisual   int
}

// ReglaDato es una política avanzada por pregunta: Obligatorio, Permitido o Prohibido.
type ReglaDato struct {
	ClaveExcel    string // RDA-0001
	PreguntaClave string
	TipoDato      string
	CampoCaso     *string
	EventoClave   *string
	Permiso       string
	Motivo        *string
}

// VinculoRecurso une un recurso con exactamente un destino.
type VinculoRecurso struct {
	ClaveExcel          string // VIN-0001
	RecursoClave        string
	Rol                 string // Principal, Secundaria, Prerrequisito, Apoyo
	PreguntaClave       *string
	NodoClave           *string
	CasoClave           *string
	TemaCodigo          *string
	RecursoDestinoClave *string
	MomentoUso          *string
	UsoAutomatico       bool
}

// Mision es una experiencia que usa un tramo de un caso.
type Mision struct {
	Version
	TerritorioCodigo      string
	CasoClave             string
	TituloPublico         string  // sin diagnóstico ni pistas
	Objetivo              *string // privado
	OrdenInicio           int
	OrdenFin              int
	NivelProgresion       int
	FeedbackAprendizaje   string // Tras confirmar, Al finalizar
	TiempoLecturaInicialS int
	TiempoTransicionesS   int
}

// Posicion es un paso de una misión. No existe como hoja en el Excel: se obtiene agrupando
// MISION_PREGUNTAS por misión y puesto (decisión D6 del PDF).
type Posicion struct {
	MisionClave   string
	Orden         int // el «puesto» del Excel
	PreguntaClave string
}

// PosicionVariante autoriza una variante en un paso de una misión.
type PosicionVariante struct {
	ClaveExcel    string // MIT-0001 (mision_item_id del Excel)
	MisionClave   string
	Orden         int
	VarianteClave string
	PreguntaClave string
	PorDefecto    bool
}

// Validacion es el dictamen de un especialista sobre una revisión de un objeto.
type Validacion struct {
	ClaveExcel          string // VAL-0001
	TipoObjeto          string // Caso, Pregunta, Variante, Misión, Recurso
	ObjetoClave         string
	RevisorID           string
	EspecialidadRevisor string
	Fecha               time.Time
	Decision            string // Aprobado, Requiere cambios, Rechazado, Pendiente
	Alcance             string
	Observaciones       string
	EsSimulada          bool
}

// ReglaAdaptacion es una regla «si pasa esto, haz esto» del banco. Se carga como semilla.
type ReglaAdaptacion struct {
	Codigo       string
	Version      int
	ClaveExcel   string
	Prioridad    int
	Disparador   string
	Condicion    string
	Accion       string
	Parametros   string // texto libre en el Excel; se guarda dentro de un JSON
	Habilitada   bool
	VersionMotor string
}

// Banco es todo el contenido leído de un archivo de Excel, ya convertido a entidades y en el
// orden en que debe cargarse.
type Banco struct {
	Catalogos         []Catalogo
	Mundos            []Mundo
	Territorios       []Territorio
	Casos             []Caso
	Eventos           []Evento
	Nodos             []Nodo
	CasoEtiquetas     []CasoEtiqueta
	Recursos          []Recurso
	Preguntas         []Pregunta
	Opciones          []Opcion
	Variantes         []Variante
	VarianteDatos     []VarianteDato
	ReglasDato        []ReglaDato
	Vinculos          []VinculoRecurso
	Misiones          []Mision
	Posiciones        []Posicion
	PosicionVariantes []PosicionVariante
	Validaciones      []Validacion
	ReglasAdaptacion  []ReglaAdaptacion
}

// Tipos de objeto que se pueden validar (VALIDACION.tipo_objeto).
const (
	ObjetoCaso     = "Caso"
	ObjetoPregunta = "Pregunta"
	ObjetoVariante = "Variante"
	ObjetoMision   = "Misión"
	ObjetoRecurso  = "Recurso"
)

// Decisiones de una validación.
const (
	ValidacionAprobado = "Aprobado"
)

// Estados de un dato o de la edad.
const (
	EstadoDefinido = "Definido"
)

// Permisos de una regla de datos.
const (
	PermisoObligatorio = "Obligatorio"
	PermisoPermitido   = "Permitido"
	PermisoProhibido   = "Prohibido"
)

// Tipos de evento y roles de problema que el importador consulta por nombre.
const (
	EventoDiagnostico    = "Diagnóstico"
	RolProblemaPrincipal = "Principal"
)
