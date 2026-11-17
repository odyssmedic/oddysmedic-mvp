// Paquete importer · el análisis y su reporte.
//
// Capa: importación.
// Responsabilidad: el objeto que acompaña a todas las reglas: da acceso al libro y a los
// catálogos, y va acumulando los hallazgos. También define qué reglas existen y en qué orden
// se ejecutan (pasos 1 a 3 del importador).
package importer

import (
	"fmt"
	"sort"

	"oddysmedic/internal/model"
)

// analisis es el estado compartido de una validación.
type analisis struct {
	libro     *Libro
	hallazgos []model.Hallazgo
	// codigoPorEtiqueta[grupo][etiqueta] = código. Sale de la hoja CATALOGOS y sirve para
	// comprobar que un valor de lista existe y para traducirlo a su código.
	codigoPorEtiqueta map[string]map[string]string
	// grupoPorCodigo[código] = grupo, para las columnas que guardan un código (tema, etiqueta).
	grupoPorCodigo map[string]string
}

// nuevoAnalisis prepara el análisis de un libro ya leído.
//
// Parámetro: libro. Devuelve el análisis con los catálogos indexados.
func nuevoAnalisis(libro *Libro) *analisis {
	a := &analisis{
		libro:             libro,
		codigoPorEtiqueta: map[string]map[string]string{},
		grupoPorCodigo:    map[string]string{},
	}
	for _, fila := range libro.Hoja(hojaCatalogos).Filas {
		grupo, etiqueta := fila.Texto("grupo"), fila.Texto("etiqueta")
		if a.codigoPorEtiqueta[grupo] == nil {
			a.codigoPorEtiqueta[grupo] = map[string]string{}
		}
		// Si una etiqueta se repite dentro de un grupo, vale la primera.
		if _, repetida := a.codigoPorEtiqueta[grupo][etiqueta]; !repetida {
			a.codigoPorEtiqueta[grupo][etiqueta] = fila.Clave
		}
		if _, repetido := a.grupoPorCodigo[fila.Clave]; !repetido {
			a.grupoPorCodigo[fila.Clave] = grupo
		}
	}
	return a
}

// bloquea registra un hallazgo que impide la carga.
//
// Parámetros: fila donde está el problema; columna (puede ir vacía); regla (K06...);
// formato y argumentos del mensaje, como en fmt.Sprintf.
// Existe para que cada regla reporte en una línea. El mensaje debe poder leerlo un médico:
// qué fila, qué pasa y, si se puede, qué hacer.
func (a *analisis) bloquea(fila Fila, columna, regla, formato string, argumentos ...any) {
	a.registrar(model.SeveridadBloquea, fila, columna, regla, formato, argumentos...)
}

// avisa registra un hallazgo informativo: la carga sigue adelante.
//
// Parámetros: los mismos que bloquea.
func (a *analisis) avisa(fila Fila, columna, regla, formato string, argumentos ...any) {
	a.registrar(model.SeveridadAviso, fila, columna, regla, formato, argumentos...)
}

// registrar agrega un hallazgo a la lista.
func (a *analisis) registrar(severidad string, fila Fila, columna, regla, formato string, argumentos ...any) {
	a.hallazgos = append(a.hallazgos, model.Hallazgo{
		Severidad: severidad,
		Hoja:      fila.Hoja,
		Fila:      fila.Numero,
		Columna:   columna,
		Regla:     regla,
		Clave:     fila.Clave,
		Mensaje:   fmt.Sprintf(formato, argumentos...),
	})
}

// bloqueaHoja registra un bloqueo que afecta a una hoja entera (por ejemplo, que falte).
//
// Parámetros: hoja; columna (vacía si falta la hoja); mensaje.
func (a *analisis) bloqueaHoja(hoja, columna, formato string, argumentos ...any) {
	a.hallazgos = append(a.hallazgos, model.Hallazgo{
		Severidad: model.SeveridadBloquea, Hoja: hoja, Columna: columna,
		Regla: model.ReglaEstructura, Mensaje: fmt.Sprintf(formato, argumentos...),
	})
}

// hayBloqueos dice si ya se registró algún hallazgo que impide la carga.
func (a *analisis) hayBloqueos() bool {
	return contar(a.hallazgos, model.SeveridadBloquea) > 0
}

// contar cuenta los hallazgos de una gravedad.
//
// Parámetros: hallazgos; severidad (BLOQUEA o AVISO). Devuelve cuántos hay.
func contar(hallazgos []model.Hallazgo, severidad string) int {
	total := 0
	for _, hallazgo := range hallazgos {
		if hallazgo.Severidad == severidad {
			total++
		}
	}
	return total
}

// existeEnCatalogo dice si una etiqueta pertenece a un grupo del catálogo.
//
// Parámetros: grupo (tipo_evento); etiqueta (Laboratorio). Devuelve true si está.
func (a *analisis) existeEnCatalogo(grupo, etiqueta string) bool {
	_, existe := a.codigoPorEtiqueta[grupo][etiqueta]
	return existe
}

// codigoDe traduce una etiqueta del catálogo a su código.
//
// Parámetros: grupo; etiqueta. Devuelve el código (VOC-008-03), o "" si no existe.
// Existe porque el Excel escribe «Laboratorio» y la base guarda el código (clave foránea).
func (a *analisis) codigoDe(grupo, etiqueta string) string {
	return a.codigoPorEtiqueta[grupo][etiqueta]
}

// casoDeLaPregunta devuelve la clave del caso al que pertenece una pregunta.
//
// Parámetro: preguntaClave. Devuelve la clave del caso, o "" si la cadena
// pregunta → nodo → caso está rota (lo reporta K02).
// Existe porque varias reglas necesitan recorrer esa cadena (K09, K11, K12, K20).
func (a *analisis) casoDeLaPregunta(preguntaClave string) string {
	nodo, existe := a.nodoDeLaPregunta(preguntaClave)
	if !existe {
		return ""
	}
	return nodo.Texto("caso_rev")
}

// nodoDeLaPregunta devuelve la fila del nodo que evalúa una pregunta.
//
// Parámetro: preguntaClave. Devuelve el nodo y true, o false si no se encuentra.
func (a *analisis) nodoDeLaPregunta(preguntaClave string) (Fila, bool) {
	pregunta, existe := a.libro.Hoja(hojaPreguntas).Buscar(preguntaClave)
	if !existe {
		return Fila{}, false
	}
	return a.libro.Hoja(hojaNodos).Buscar(pregunta.Texto("nodo_id"))
}

// regla es una comprobación del importador, con el nombre que se muestra al depurar.
type regla struct {
	nombre  string
	ejecuta func(a *analisis)
}

// reglasDelBanco son todas las comprobaciones, en el orden en que se ejecutan.
// Primero las que garantizan que las claves y referencias son sanas; las demás se apoyan en eso.
var reglasDelBanco = []regla{
	{"FORMATO: números, fechas y Sí/No", validarFormatos},
	{"OBLIGATORIO: datos que no pueden faltar", validarObligatorios},
	{"K01: claves", validarClaves},
	{"K02: referencias y listas", validarReferencias},
	{"K25: catálogos, mundos y territorios", validarCatalogos},
	{"K03: edad del caso", validarEdad},
	{"K04: valor de cada evento", validarValoresDeEvento},
	{"K05: diagnóstico principal", validarDiagnosticoPrincipal},
	{"K27: rangos de referencia", validarRangos},
	{"K06: opciones de la pregunta", validarOpciones},
	{"K07: competencias de la pregunta", validarCompetencias},
	{"K08 y K28: vínculos de recursos", validarVinculos},
	{"K09 y K24: lista blanca", validarListaBlanca},
	{"K10: suficiencia de la variante", validarSuficiencia},
	{"K11: corte temporal", validarCorte},
	{"K12: misión y su caso", validarMisiones},
	{"K13: puestos y variante por defecto", validarPuestos},
	{"K16: validado exige revisión real", validarEstadoValidado},
	{"K20: contenido de demostración", validarDemo},
}

// validarEstructura es el paso 1 del importador: comprueba que estén todas las hojas y
// columnas esperadas.
//
// Parámetro: a. No devuelve nada: registra un bloqueo por cada hoja o columna que falte.
// Existe porque, si alguien renombró una hoja, seguir validando daría cientos de errores
// falsos: es mejor detenerse aquí con un mensaje claro.
func validarEstructura(a *analisis) {
	for _, definicion := range hojasDelBanco {
		hoja := a.libro.Hoja(definicion.Nombre)
		if !hoja.Existe {
			a.bloqueaHoja(definicion.Nombre, "",
				"Falta la hoja %s. Las hojas del banco no se pueden renombrar ni borrar.", definicion.Nombre)
			continue
		}
		for _, columna := range definicion.Columnas {
			if !hoja.TieneColumna(columna) {
				a.bloqueaHoja(definicion.Nombre, columna,
					"En la hoja %s falta la columna «%s». Los encabezados no se pueden renombrar ni borrar.",
					definicion.Nombre, columna)
			}
		}
	}
}

// ordenar deja los hallazgos en un orden estable: primero los bloqueos, luego por hoja (en
// el orden del banco), por fila y por regla.
//
// Parámetro: hallazgos. Devuelve la misma lista, ordenada.
// Existe para que el reporte se lea de arriba abajo igual que el Excel, y para que dos
// ejecuciones sobre el mismo archivo den exactamente el mismo reporte.
func ordenar(hallazgos []model.Hallazgo) []model.Hallazgo {
	posicionDeHoja := map[string]int{}
	for posicion, definicion := range hojasDelBanco {
		posicionDeHoja[definicion.Nombre] = posicion
	}
	sort.SliceStable(hallazgos, func(i, j int) bool {
		x, y := hallazgos[i], hallazgos[j]
		if x.Severidad != y.Severidad {
			return x.Severidad == model.SeveridadBloquea
		}
		if posicionDeHoja[x.Hoja] != posicionDeHoja[y.Hoja] {
			return posicionDeHoja[x.Hoja] < posicionDeHoja[y.Hoja]
		}
		if x.Fila != y.Fila {
			return x.Fila < y.Fila
		}
		return x.Regla < y.Regla
	})
	return hallazgos
}
