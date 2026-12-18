// Paquete repository · la regla de «misión visible».
//
// Capa: repositorio (la regla se define aquí, en SQL, y la decide la configuración).
// Responsabilidad: ser el ÚNICO lugar donde se define qué misiones se le ofrecen al alumno.
// La usan TODAS las consultas que cuentan o listan misiones: explorar (mundos, territorios y
// misiones), el inicio, el progreso («N de M»), el mapa del recorrido y el motor (HABILITADAS()).
// Si dos pantallas o el motor discreparan sobre qué misión existe, esta regla es el único
// sitio que hay que revisar.
package repository

// PoliticaDeVisibilidad dice qué misiones se ofrecen al alumno.
//
// Se construye una sola vez al arrancar (cmd/api/aplicacion.go), a partir de la configuración
// (SOLO_MISIONES_ADAPTABLES), y se le pasa a los repositorios que listan misiones.
type PoliticaDeVisibilidad struct {
	// SoloAdaptables: si es true, solo son visibles las misiones adaptables, es decir, las que
	// tienen al menos una casilla (posición) con 2 o más variantes permitidas. Sin esa
	// elección entre variantes, el motor no tendría nada que adaptar dentro de la misión.
	SoloAdaptables bool
}

// condicionVigente: la misión no está retirada y es la última versión de su código.
// «m» es el alias de la tabla mision en la consulta que la use.
const condicionVigente = `m.estado_editorial <> 'Retirado'
	AND m.version = (SELECT max(otra.version) FROM mision otra WHERE otra.codigo = m.codigo)`

// condicionAdaptable: alguna casilla de la misión tiene 2 o más variantes permitidas en
// posicion_variante. GROUP BY por casilla y HAVING count(*) >= 2 deja solo las casillas con
// elección; EXISTS pregunta si queda al menos una.
const condicionAdaptable = `EXISTS (
		SELECT 1
		  FROM posicion_variante pv
		  JOIN posicion pos ON pos.id = pv.posicion_id
		 WHERE pos.mision_id = m.id
		 GROUP BY pv.posicion_id
		HAVING count(*) >= 2)`

// MisionVisible devuelve la condición SQL (una expresión booleana sobre la tabla `mision`
// con alias `m`) que define una «misión visible»:
//
//	vigente (no retirada, última versión)  Y  (adaptable, solo si la política lo pide)
//
// Existe para que NINGUNA consulta repita esta definición: todas concatenan lo que devuelve
// esta función. Las misiones ocultas siguen cargadas en la base; solo no se ofrecen.
func (p PoliticaDeVisibilidad) MisionVisible() string {
	if p.SoloAdaptables {
		return condicionVigente + " AND " + condicionAdaptable
	}
	return condicionVigente
}
