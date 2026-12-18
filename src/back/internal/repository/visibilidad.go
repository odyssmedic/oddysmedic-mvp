// Paquete repository · la regla de «misión visible».
//
// Capa: repositorio (la regla se define aquí, en SQL, y la decide la configuración).
// Responsabilidad: ser el ÚNICO lugar donde se define qué misiones se le ofrecen al alumno.
// La usan TODAS las consultas que cuentan o listan misiones: explorar (mundos, territorios y
// misiones), el inicio, el progreso («N de M»), el mapa del recorrido y el motor (HABILITADAS()).
// Si dos pantallas o el motor discreparan sobre qué misión existe, esta regla es el único
// sitio que hay que revisar.
package repository

import "strings"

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

// Las condiciones se escriben con «{m}» donde va el alias de la tabla `mision`, para poder usar la
// MISMA definición con otro alias (por ejemplo, al buscar la misión anterior de una historia).
const marcadorDeAlias = "{m}"

// condicionVigente: la misión no está retirada y es la última versión de su código.
const condicionVigente = `{m}.estado_editorial <> 'Retirado'
	AND {m}.version = (SELECT max(otra.version) FROM mision otra WHERE otra.codigo = {m}.codigo)`

// condicionAdaptable: alguna casilla de la misión tiene 2 o más variantes permitidas en
// posicion_variante. GROUP BY por casilla y HAVING count(*) >= 2 deja solo las casillas con
// elección; EXISTS pregunta si queda al menos una.
const condicionAdaptable = `EXISTS (
		SELECT 1
		  FROM posicion_variante pv
		  JOIN posicion pos ON pos.id = pv.posicion_id
		 WHERE pos.mision_id = {m}.id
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
	return p.MisionVisibleComo("m")
}

// MisionVisibleComo es MisionVisible para una tabla `mision` con otro alias.
//
// Parámetro: alias, el nombre con que la consulta llama a la tabla mision. Devuelve la condición.
// Existe para la regla de continuación: «la misión anterior de esta historia» también debe ser
// una misión visible, y se busca con otro alias dentro de una subconsulta.
func (p PoliticaDeVisibilidad) MisionVisibleComo(alias string) string {
	condicion := condicionVigente
	if p.SoloAdaptables {
		condicion += " AND " + condicionAdaptable
	}
	return strings.ReplaceAll(condicion, marcadorDeAlias, alias)
}

// misionVigenteComo devuelve la condición «vigente» (sin la regla de adaptables) para un alias.
func misionVigenteComo(alias string) string {
	return strings.ReplaceAll(condicionVigente, marcadorDeAlias, alias)
}

// precedeA devuelve la condición «la misión `anterior` va antes que la misión `actual` en la
// historia de un mismo caso».
//
// Parámetros: anterior y actual, los alias de las dos tablas mision.
// Una misión va antes que otra si su tramo EMPIEZA antes (orden_inicio menor, que es el orden
// clínico de los eventos del caso) o, si empiezan en el mismo punto, si su nivel de progresión es
// menor. «Mismo caso» lo decide quien llama (se compara el código lógico del caso).
func precedeA(anterior, actual string) string {
	return "(" + anterior + ".orden_inicio < " + actual + ".orden_inicio OR (" +
		anterior + ".orden_inicio = " + actual + ".orden_inicio AND " +
		anterior + ".nivel_progresion < " + actual + ".nivel_progresion))"
}
