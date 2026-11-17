// Paquete model · importaciones del banco.
//
// Capa: dominio.
// Responsabilidad: el resultado de validar o cargar un banco de Excel: el reporte de
// hallazgos (bloqueos y avisos), los conteos por tabla y el registro en la tabla importacion.
//
// Estas estructuras llevan etiquetas `json:"..."` porque se guardan tal cual en la columna
// importacion.resumen (jsonb) y la API las devuelve con los mismos nombres.
package model

import "time"

// Gravedad de un hallazgo.
const (
	// SeveridadBloquea impide la carga: hay que corregir el Excel.
	SeveridadBloquea = "BLOQUEA"
	// SeveridadAviso solo informa: la carga sigue adelante.
	SeveridadAviso = "AVISO"
)

// Modos de ejecución del importador.
const (
	// ModoValidar revisa el archivo y no escribe contenido (ensayo, «dry-run»).
	ModoValidar = "validar"
	// ModoCargar revisa y, si no hay bloqueos, carga todo en una sola transacción.
	ModoCargar = "cargar"
)

// Estados de una importación (importacion.estado).
const (
	ImportacionSinBloqueos = "Sin bloqueos" // se validó y se puede cargar
	ImportacionConBloqueos = "Con bloqueos" // se validó y hay algo que corregir
	ImportacionCargada     = "Cargada"      // el contenido entró a la base
	ImportacionFallida     = "Fallida"      // no se pudo leer el archivo o la carga falló
)

// Códigos de regla que no vienen del banco (las del banco son K01 a K31).
const (
	ReglaEstructura  = "ESTRUCTURA"  // falta una hoja o una columna
	ReglaFormato     = "FORMATO"     // una celda no tiene el tipo de dato esperado
	ReglaObligatorio = "OBLIGATORIO" // falta un dato que no puede quedar vacío
	ReglaEntorno     = "ENTORNO"     // contenido que no entra en el entorno elegido
)

// Hallazgo es una línea del reporte: algo que el importador encontró en una celda.
type Hallazgo struct {
	Severidad string `json:"severidad"` // BLOQUEA o AVISO
	Hoja      string `json:"hoja"`      // PREGUNTAS
	Fila      int    `json:"fila"`      // número de fila en Excel (la 1 es el encabezado)
	Columna   string `json:"columna"`   // nombre de la columna; vacío si aplica a toda la fila
	Regla     string `json:"regla"`     // K06, ESTRUCTURA...
	Clave     string `json:"clave"`     // identificador de la fila: PRE-0014-v01
	Mensaje   string `json:"mensaje"`   // en lenguaje claro, para el equipo médico
}

// ConteoDeTabla dice qué pasó con las filas de una tabla durante la importación.
type ConteoDeTabla struct {
	Tabla        string `json:"tabla"`
	Leidas       int    `json:"leidas"`       // filas del Excel destinadas a esta tabla
	Creadas      int    `json:"creadas"`      // filas nuevas en la base
	Actualizadas int    `json:"actualizadas"` // filas que ya existían y cambiaron
	SinCambios   int    `json:"sin_cambios"`  // filas idénticas a lo que ya había
	Omitidas     int    `json:"omitidas"`     // filas que el entorno dejó fuera
}

// ResumenDeImportacion es lo que se guarda en importacion.resumen.
type ResumenDeImportacion struct {
	Modo      string          `json:"modo"`     // validar o cargar
	Bloqueos  int             `json:"bloqueos"` // hallazgos que impiden la carga
	Avisos    int             `json:"avisos"`   // hallazgos informativos
	Mensaje   string          `json:"mensaje"`  // una frase que resume el resultado
	Tablas    []ConteoDeTabla `json:"tablas"`
	Hallazgos []Hallazgo      `json:"hallazgos"`
}

// Importacion es una ejecución del importador: una fila de la tabla importacion.
type Importacion struct {
	ID       string
	Archivo  string // nombre del .xlsx
	Entorno  string // demo o prod
	Estado   string
	Resumen  ResumenDeImportacion
	CreadoEn time.Time
}

// VersionExistente describe una revisión que ya está en la base, para aplicar la regla K15.
type VersionExistente struct {
	// Huella del contenido que se cargó la última vez.
	Huella string
	// Validada es true si su estado editorial en la base es «Validado».
	Validada bool
	// Usada es true si algún alumno ya la vio (hay sesiones o intentos que apuntan a ella).
	Usada bool
}

// Protegida dice si la revisión no puede sobrescribirse (regla K15).
//
// No recibe parámetros. Devuelve true si está validada o ya fue usada por alumnos.
// Existe para que la regla «lo usado o validado no se edita» se pregunte de una sola forma.
func (v VersionExistente) Protegida() bool {
	return v.Validada || v.Usada
}

// Nombres de las tablas versionadas, tal como los usa el importador para consultar K15 y
// para los conteos.
const (
	TablaCaso     = "caso"
	TablaRecurso  = "recurso"
	TablaPregunta = "pregunta"
	TablaVariante = "variante"
	TablaMision   = "mision"
)

// Guardado dice qué pasó al guardar una fila durante la carga.
type Guardado int

const (
	// FilaCreada: la fila no existía y se insertó.
	FilaCreada Guardado = iota
	// FilaActualizada: la fila existía y se modificó.
	FilaActualizada
	// FilaSinCambios: la fila existía y ya tenía exactamente ese contenido.
	FilaSinCambios
)
