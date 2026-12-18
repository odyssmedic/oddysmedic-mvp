// Paquete model · el reinicio del progreso de los alumnos.
//
// Capa: dominio.
// Responsabilidad: las estructuras de la operación «dejar la base como recién cargada»: cuánto
// progreso hay y qué variantes hay que devolver a su calibración inicial.
package model

// ResumenDeProgreso cuenta el progreso de alumnos que hay en la base (lo que un reinicio borra).
type ResumenDeProgreso struct {
	Estudiantes int
	Sesiones    int
	Intentos    int
	// Niveles son las filas de estado_competencia (θ y n por alumno y competencia).
	Niveles    int
	Decisiones int
	// Calificaciones son las filas de feedback_sesion.
	Calificaciones int
}

// Total suma todas las filas de progreso. Cero significa que no hay nada que borrar.
func (r ResumenDeProgreso) Total() int {
	return r.Estudiantes + r.Sesiones + r.Intentos + r.Niveles + r.Decisiones + r.Calificaciones
}

// VarianteParaReiniciar es lo que hace falta saber de una variante para devolverla a su d inicial.
type VarianteParaReiniciar struct {
	ID                  string
	Nombre              string // «Estándar», «Guiada»...
	DificultadEditorial string // «Básica», «Intermedia» o «Avanzada»
}

// ResultadoDelReinicio dice qué hizo un reinicio.
type ResultadoDelReinicio struct {
	Borrado              ResumenDeProgreso
	VariantesRestauradas int
}
