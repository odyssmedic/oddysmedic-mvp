// Paquete importer · filtro por entorno.
//
// Capa: importación.
// Responsabilidad: el paso 6 del importador: «en demo carga todo; en producción solo
// es_demo = No y estado_editorial = Validado».
//
// El filtro se aplica a las cinco tablas versionadas, y sus hijos las siguen: si un caso no
// entra, tampoco entran sus eventos ni sus nodos; una misión solo entra si entran su caso y
// todas las variantes de sus puestos (docs/DECISIONES.md, D-15).
package importer

import (
	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
)

// filtrarPorEntorno deja en el banco solo lo que puede cargarse en un entorno.
//
// Parámetros: banco completo; entorno, «demo» o «prod».
// Devuelve el banco filtrado. En «demo» lo devuelve tal cual.
// Existe para que lo de prueba nunca llegue a producción (contrato de autoría, reglas 5 y 6).
func filtrarPorEntorno(banco model.Banco, entorno string) model.Banco {
	if entorno != config.EntornoProd {
		return banco
	}

	publicable := func(v model.Version) bool {
		return !v.EsDemo && v.EstadoEditorial == model.EditorialValidado
	}

	// 1) Casos y recursos: solo dependen de sí mismos.
	casos := map[string]bool{}
	filtrado := model.Banco{
		Catalogos: banco.Catalogos, Mundos: banco.Mundos, Territorios: banco.Territorios,
		ReglasAdaptacion: banco.ReglasAdaptacion,
	}
	for _, caso := range banco.Casos {
		if publicable(caso.Version) {
			casos[caso.ClaveExcel] = true
			filtrado.Casos = append(filtrado.Casos, caso)
		}
	}
	recursos := map[string]bool{}
	for _, recurso := range banco.Recursos {
		if publicable(recurso.Version) {
			recursos[recurso.ClaveExcel] = true
			filtrado.Recursos = append(filtrado.Recursos, recurso)
		}
	}

	// 2) Hijos del caso.
	nodos, eventos := map[string]bool{}, map[string]bool{}
	for _, evento := range banco.Eventos {
		if casos[evento.CasoClave] {
			eventos[evento.ClaveExcel] = true
			filtrado.Eventos = append(filtrado.Eventos, evento)
		}
	}
	for _, nodo := range banco.Nodos {
		if casos[nodo.CasoClave] {
			nodos[nodo.ClaveExcel] = true
			filtrado.Nodos = append(filtrado.Nodos, nodo)
		}
	}
	for _, etiqueta := range banco.CasoEtiquetas {
		if casos[etiqueta.CasoClave] {
			filtrado.CasoEtiquetas = append(filtrado.CasoEtiquetas, etiqueta)
		}
	}

	// 3) Preguntas: publicables y con su nodo dentro. Sus opciones y reglas las siguen.
	preguntas := map[string]bool{}
	for _, pregunta := range banco.Preguntas {
		if publicable(pregunta.Version) && nodos[pregunta.NodoClave] {
			preguntas[pregunta.ClaveExcel] = true
			filtrado.Preguntas = append(filtrado.Preguntas, pregunta)
		}
	}
	for _, opcion := range banco.Opciones {
		if !preguntas[opcion.PreguntaClave] {
			continue
		}
		// Un error probable que no entra a producción no puede quedar referenciado.
		opcion.ErrorPrincipalClave = soloSiEntra(opcion.ErrorPrincipalClave, recursos)
		opcion.ErrorSecundarioClave = soloSiEntra(opcion.ErrorSecundarioClave, recursos)
		filtrado.Opciones = append(filtrado.Opciones, opcion)
	}
	for _, regla := range banco.ReglasDato {
		if preguntas[regla.PreguntaClave] {
			filtrado.ReglasDato = append(filtrado.ReglasDato, regla)
		}
	}

	// 4) Variantes: publicables y con su pregunta dentro. Sus datos las siguen.
	variantes := map[string]bool{}
	for _, variante := range banco.Variantes {
		if publicable(variante.Version) && preguntas[variante.PreguntaClave] {
			variantes[variante.ClaveExcel] = true
			filtrado.Variantes = append(filtrado.Variantes, variante)
		}
	}
	for _, dato := range banco.VarianteDatos {
		if variantes[dato.VarianteClave] {
			filtrado.VarianteDatos = append(filtrado.VarianteDatos, dato)
		}
	}

	// 5) Misiones: publicables, con su caso dentro y con TODAS sus variantes dentro. Una
	//    misión a la que le faltara un puesto no se podría jugar.
	completas := map[string]bool{}
	for _, mision := range banco.Misiones {
		completas[mision.ClaveExcel] = publicable(mision.Version) && casos[mision.CasoClave]
	}
	for _, autorizada := range banco.PosicionVariantes {
		if !variantes[autorizada.VarianteClave] {
			completas[autorizada.MisionClave] = false
		}
	}
	for _, mision := range banco.Misiones {
		if completas[mision.ClaveExcel] {
			filtrado.Misiones = append(filtrado.Misiones, mision)
		}
	}
	for _, posicion := range banco.Posiciones {
		if completas[posicion.MisionClave] {
			filtrado.Posiciones = append(filtrado.Posiciones, posicion)
		}
	}
	for _, autorizada := range banco.PosicionVariantes {
		if completas[autorizada.MisionClave] {
			filtrado.PosicionVariantes = append(filtrado.PosicionVariantes, autorizada)
		}
	}

	// 6) Vínculos: entran si entra su recurso y su destino.
	for _, vinculo := range banco.Vinculos {
		destinoDentro := entra(vinculo.PreguntaClave, preguntas) && entra(vinculo.NodoClave, nodos) &&
			entra(vinculo.CasoClave, casos) && entra(vinculo.RecursoDestinoClave, recursos)
		if recursos[vinculo.RecursoClave] && destinoDentro {
			filtrado.Vinculos = append(filtrado.Vinculos, vinculo)
		}
	}

	// 7) Validaciones: entran si entra el objeto revisado.
	dentroPorTipo := map[string]map[string]bool{
		model.ObjetoCaso: casos, model.ObjetoPregunta: preguntas, model.ObjetoVariante: variantes,
		model.ObjetoMision: completas, model.ObjetoRecurso: recursos,
	}
	for _, validacion := range banco.Validaciones {
		if dentroPorTipo[validacion.TipoObjeto][validacion.ObjetoClave] {
			filtrado.Validaciones = append(filtrado.Validaciones, validacion)
		}
	}
	return filtrado
}

// entra dice si una referencia opcional apunta a algo que está dentro del filtro.
//
// Parámetros: clave, que puede ser nil (sin referencia); dentro, el conjunto de claves que
// entran. Devuelve true si no hay referencia o si su destino entra.
func entra(clave *string, dentro map[string]bool) bool {
	return clave == nil || dentro[*clave]
}

// soloSiEntra devuelve la referencia si su destino entra, o nil si no.
//
// Parámetros: clave opcional; dentro. Devuelve la misma clave o nil.
func soloSiEntra(clave *string, dentro map[string]bool) *string {
	if clave != nil && dentro[*clave] {
		return clave
	}
	return nil
}

// filasPorTabla cuenta cuántas filas de cada tabla tiene un banco.
//
// Parámetro: banco. Devuelve tabla → número de filas.
// Existe para calcular «leídas» y «omitidas» del resumen comparando el banco antes y
// después del filtro.
func filasPorTabla(banco model.Banco) map[string]int {
	return map[string]int{
		"catalogo": len(banco.Catalogos), "mundo": len(banco.Mundos), "territorio": len(banco.Territorios),
		model.TablaCaso: len(banco.Casos), "evento": len(banco.Eventos), "nodo": len(banco.Nodos),
		"caso_etiqueta": len(banco.CasoEtiquetas), model.TablaRecurso: len(banco.Recursos),
		model.TablaPregunta: len(banco.Preguntas), "opcion": len(banco.Opciones),
		model.TablaVariante: len(banco.Variantes), "variante_dato": len(banco.VarianteDatos),
		"regla_dato": len(banco.ReglasDato), "vinculo_recurso": len(banco.Vinculos),
		model.TablaMision: len(banco.Misiones), "posicion": len(banco.Posiciones),
		"posicion_variante": len(banco.PosicionVariantes), "validacion": len(banco.Validaciones),
		"regla_adaptacion": len(banco.ReglasAdaptacion),
	}
}

// ordenDeTablas es el orden de carga del PDF («cada tabla después de aquellas a las que
// apunta») y también el orden en que se muestran los conteos del resumen.
var ordenDeTablas = []string{
	"catalogo", "mundo", "territorio", model.TablaCaso, "evento", "nodo", model.TablaRecurso,
	model.TablaPregunta, "opcion", model.TablaVariante, "variante_dato", "regla_dato", "vinculo_recurso",
	"caso_etiqueta", model.TablaMision, "posicion", "posicion_variante", "validacion", "regla_adaptacion",
}

// TablasEnOrden devuelve los nombres de las tablas en el orden de carga.
//
// No recibe parámetros. Devuelve una copia de la lista, para que nadie altere la original.
// Existe para que el servicio muestre los conteos en el mismo orden en que se carga.
func TablasEnOrden() []string {
	return append([]string(nil), ordenDeTablas...)
}
