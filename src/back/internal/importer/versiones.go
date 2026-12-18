// Paquete importer · huellas y protección de versiones.
//
// Capa: importación.
// Responsabilidad: el paso 5 del importador, la regla K15: «una versión ya usada por alumnos
// o validada no se sobrescribe; el reporte pide crear -v02».
//
// Cómo se sabe si una revisión cambió: se calcula una HUELLA (un hash SHA-256) de su
// contenido, incluidos sus hijos, y se compara con la que quedó guardada en la última carga
// (docs/DECISIONES.md, D-11). Tres casos:
//
//	no existe en la base           → se crea
//	existe con la misma huella     → no se toca (por eso reimportar es idempotente)
//	existe con otra huella         → se actualiza, salvo que esté protegida: entonces BLOQUEA
package importer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"oddysmedic/internal/model"
)

// Accion es lo que el cargador hará con una revisión.
type Accion int

const (
	// Crear: la revisión no existe todavía en la base.
	Crear Accion = iota
	// Actualizar: existe, cambió y no está protegida.
	Actualizar
	// Conservar: existe y es idéntica; no se toca.
	Conservar
)

// Plan dice qué hacer con cada revisión: plan[tabla][clave_excel] = acción.
type Plan map[string]map[string]Accion

// accionDe devuelve la acción planificada para una revisión.
//
// Parámetros: tabla; clave. Devuelve Crear si no hay nada planificado (no existía).
func (p Plan) accionDe(tabla, clave string) Accion {
	return p[tabla][clave]
}

// seConserva dice si una revisión queda intacta. Sus hijos tampoco se tocan.
//
// Parámetros: tabla del padre; clave del padre.
func (p Plan) seConserva(tabla, clave string) bool {
	return p.accionDe(tabla, clave) == Conservar
}

// calcularHuellas rellena el campo Huella de cada revisión del banco.
//
// Parámetro: banco, que se modifica.
// Existe para detectar cambios. La huella de un padre incluye a sus hijos: cambiar una
// opción cambia la huella de su pregunta, y cambiar un evento cambia la de su caso.
func calcularHuellas(banco *model.Banco) {
	for i := range banco.Casos {
		clave := banco.Casos[i].ClaveExcel
		banco.Casos[i].Huella = huella(banco.Casos[i],
			filtrar(banco.Eventos, func(e model.Evento) bool { return e.CasoClave == clave }),
			filtrar(banco.Nodos, func(n model.Nodo) bool { return n.CasoClave == clave }),
			filtrar(banco.CasoEtiquetas, func(e model.CasoEtiqueta) bool { return e.CasoClave == clave }))
	}
	for i := range banco.Recursos {
		banco.Recursos[i].Huella = huella(banco.Recursos[i])
	}
	for i := range banco.Preguntas {
		clave := banco.Preguntas[i].ClaveExcel
		banco.Preguntas[i].Huella = huella(banco.Preguntas[i],
			filtrar(banco.Opciones, func(o model.Opcion) bool { return o.PreguntaClave == clave }),
			filtrar(banco.ReglasDato, func(r model.ReglaDato) bool { return r.PreguntaClave == clave }))
	}
	for i := range banco.Variantes {
		clave := banco.Variantes[i].ClaveExcel
		banco.Variantes[i].Huella = huella(banco.Variantes[i],
			filtrar(banco.VarianteDatos, func(d model.VarianteDato) bool { return d.VarianteClave == clave }))
	}
	for i := range banco.Misiones {
		clave := banco.Misiones[i].ClaveExcel
		banco.Misiones[i].Huella = huella(banco.Misiones[i],
			filtrar(banco.PosicionVariantes, func(p model.PosicionVariante) bool { return p.MisionClave == clave }))
	}
}

// huella calcula el hash de una entidad y de sus hijos.
//
// Parámetros: partes, la entidad seguida de las listas de sus hijos.
// Devuelve el hash SHA-256 en hexadecimal.
// No da errores: las entidades del dominio siempre se pueden convertir a JSON.
// Existe para resumir «todo el contenido de esta revisión» en un texto corto y comparable.
// El campo Huella de la entidad está vacío en este punto, así que no influye en el resultado.
func huella(partes ...any) string {
	// json.Marshal escribe los campos siempre en el mismo orden (el de la estructura), así
	// que el mismo contenido produce siempre el mismo texto y, por tanto, el mismo hash.
	texto, _ := json.Marshal(partes)
	suma := sha256.Sum256(texto)
	return hex.EncodeToString(suma[:])
}

// filtrar devuelve los elementos de una lista que cumplen una condición.
//
// Parámetros: elementos; cumple, la condición. Devuelve una lista nueva.
//
// Propio de Go: función genérica ([T any] ≈ <T> de Java). Hace lo que
// lista.stream().filter(...).toList() en Java.
func filtrar[T any](elementos []T, cumple func(T) bool) []T {
	var resultado []T
	for _, elemento := range elementos {
		if cumple(elemento) {
			resultado = append(resultado, elemento)
		}
	}
	return resultado
}

// versionesDelBanco devuelve, por tabla, las revisiones del banco con su huella.
//
// Parámetro: banco, con las huellas ya calculadas. Devuelve tabla → lista de revisiones.
// Existe para recorrer las cinco tablas versionadas con un solo bucle.
func versionesDelBanco(banco model.Banco) map[string][]model.Version {
	versiones := map[string][]model.Version{}
	for _, caso := range banco.Casos {
		versiones[model.TablaCaso] = append(versiones[model.TablaCaso], caso.Version)
	}
	for _, recurso := range banco.Recursos {
		versiones[model.TablaRecurso] = append(versiones[model.TablaRecurso], recurso.Version)
	}
	for _, pregunta := range banco.Preguntas {
		versiones[model.TablaPregunta] = append(versiones[model.TablaPregunta], pregunta.Version)
	}
	for _, variante := range banco.Variantes {
		versiones[model.TablaVariante] = append(versiones[model.TablaVariante], variante.Version)
	}
	for _, mision := range banco.Misiones {
		versiones[model.TablaMision] = append(versiones[model.TablaMision], mision.Version)
	}
	return versiones
}

// hojaDeTabla traduce el nombre de una tabla versionada a su hoja del Excel y a cómo se
// nombra en un mensaje.
var hojaDeTabla = map[string]hojaVersionada{
	model.TablaCaso:     hojasVersionadas[0],
	model.TablaRecurso:  hojasVersionadas[1],
	model.TablaPregunta: hojasVersionadas[2],
	model.TablaVariante: hojasVersionadas[3],
	model.TablaMision:   hojasVersionadas[4],
}

// ProtegerVersiones implementa K15 y decide qué hará el cargador con cada revisión.
//
// Parámetro: existentes, lo que ya hay en la base: existentes[tabla][clave_excel].
// Devuelve el plan de carga. Además agrega al resultado un BLOQUEA por cada revisión
// protegida (usada por alumnos o validada) cuyo contenido cambió.
// Existe porque el historial del alumno apunta a la revisión exacta que vio: si se
// reescribiera, ya no se podría reconstruir qué respondió ni frente a qué.
func (r *Resultado) ProtegerVersiones(existentes map[string]map[string]model.VersionExistente) Plan {
	plan := Plan{}
	for tabla, versiones := range versionesDelBanco(r.Banco) {
		plan[tabla] = map[string]Accion{}
		for _, version := range versiones {
			existente, yaExiste := existentes[tabla][version.ClaveExcel]
			switch {
			case !yaExiste:
				plan[tabla][version.ClaveExcel] = Crear
			case existente.Huella == version.Huella:
				plan[tabla][version.ClaveExcel] = Conservar
			case existente.Protegida():
				plan[tabla][version.ClaveExcel] = Conservar
				r.bloquearVersionProtegida(tabla, version, existente)
			default:
				plan[tabla][version.ClaveExcel] = Actualizar
			}
		}
	}
	r.Hallazgos = ordenar(r.Hallazgos)
	return plan
}

// bloquearVersionProtegida agrega al reporte el bloqueo K15 de una revisión.
//
// Parámetros: tabla; version del banco; existente, la que está en la base.
func (r *Resultado) bloquearVersionProtegida(tabla string, version model.Version, existente model.VersionExistente) {
	descripcion := hojaDeTabla[tabla]
	if esBancoDeExamen(r.libro) {
		descripcion.Hoja = hojaExamen // en el banco de examen todo sale de una sola hoja
	}
	fila, _ := r.libro.Hoja(descripcion.Hoja).Buscar(version.ClaveExcel)
	motivo := "ya está validada"
	if existente.Usada {
		motivo = "ya la usaron alumnos"
	}
	r.Hallazgos = append(r.Hallazgos, model.Hallazgo{
		Severidad: model.SeveridadBloquea, Hoja: descripcion.Hoja, Fila: fila.Numero, Regla: "K15",
		Clave: version.ClaveExcel,
		Mensaje: "El contenido de " + version.ClaveExcel + " cambió, pero " + motivo +
			" y no se puede sobrescribir. Deja esta versión como estaba y crea una nueva (" +
			siguienteVersion(version) + ") con los cambios.",
	})
}

// siguienteVersion sugiere la clave de la próxima revisión: CAS-0001-v01 → CAS-0001-v02.
//
// Parámetro: version actual. Devuelve la clave sugerida.
func siguienteVersion(version model.Version) string {
	const digitos = "0123456789"
	siguiente := version.Version + 1
	return version.Codigo + "-v" + string(digitos[(siguiente/10)%10]) + string(digitos[siguiente%10])
}
