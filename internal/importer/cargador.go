// Paquete importer · cargador.
//
// Capa: importación.
// Responsabilidad: el paso 4 del importador: recorrer el banco en el orden de carga del PDF y
// pedir que se guarde cada fila. Aquí está el ORDEN y la decisión de qué se toca; el SQL está
// en el repositorio (internal/repository/pg_carga.go), detrás de la interfaz Destino.
//
// Orden de carga (PDF, sección 8): catálogos, mundos y territorios → casos → eventos (2
// pasadas) → nodos → recursos → preguntas → opciones → variantes → datos de variante y
// reglas de datos → vínculos y etiquetas → misiones → posiciones → validaciones.
//
// Quien llama (ImportacionService) abre la transacción: o entra todo, o no entra nada.
package importer

import (
	"context"
	"fmt"

	"oddysmedic/internal/model"
)

// Destino es dónde se guarda el banco. Lo implementa el repositorio de PostgreSQL.
//
// Propio de Go: la interfaz se declara donde se USA, no donde se implementa. El paquete
// importer dice «necesito algo que sepa hacer esto» y el repositorio lo cumple sin
// declararlo. Así este paquete no depende del repositorio.
type Destino interface {
	GuardarCatalogo(ctx context.Context, catalogo model.Catalogo) (model.Guardado, error)
	GuardarMundo(ctx context.Context, mundo model.Mundo) (model.Guardado, error)
	GuardarTerritorio(ctx context.Context, territorio model.Territorio) (model.Guardado, error)
	GuardarCaso(ctx context.Context, caso model.Caso) (model.Guardado, error)
	// GuardarEvento guarda el evento SIN su evento relacionado (primera pasada).
	GuardarEvento(ctx context.Context, evento model.Evento) (model.Guardado, error)
	// RelacionarEvento enlaza un evento con su relacionado (segunda pasada).
	RelacionarEvento(ctx context.Context, eventoClave string, relacionadoClave *string) error
	GuardarNodo(ctx context.Context, nodo model.Nodo) (model.Guardado, error)
	// ReemplazarEtiquetas deja al caso exactamente con estas etiquetas.
	ReemplazarEtiquetas(ctx context.Context, casoClave string, etiquetas []string) error
	GuardarRecurso(ctx context.Context, recurso model.Recurso) (model.Guardado, error)
	GuardarPregunta(ctx context.Context, pregunta model.Pregunta) (model.Guardado, error)
	GuardarOpcion(ctx context.Context, opcion model.Opcion) (model.Guardado, error)
	GuardarVariante(ctx context.Context, variante model.Variante) (model.Guardado, error)
	GuardarVarianteDato(ctx context.Context, dato model.VarianteDato) (model.Guardado, error)
	GuardarReglaDato(ctx context.Context, regla model.ReglaDato) (model.Guardado, error)
	GuardarVinculo(ctx context.Context, vinculo model.VinculoRecurso) (model.Guardado, error)
	GuardarMision(ctx context.Context, mision model.Mision) (model.Guardado, error)
	// VaciarPosiciones borra los puestos de una misión (y sus variantes autorizadas).
	VaciarPosiciones(ctx context.Context, misionClave string) error
	GuardarPosicion(ctx context.Context, posicion model.Posicion) (model.Guardado, error)
	GuardarPosicionVariante(ctx context.Context, autorizada model.PosicionVariante) (model.Guardado, error)
	GuardarValidacion(ctx context.Context, validacion model.Validacion) (model.Guardado, error)
	GuardarReglaAdaptacion(ctx context.Context, regla model.ReglaAdaptacion) (model.Guardado, error)
	// EliminarHijosAusentes borra, de una tabla hija, las filas de un padre que ya no están
	// en el Excel.
	EliminarHijosAusentes(ctx context.Context, tablaHija, padreClave string, clavesPresentes []string) error
	// ActualizarDisponibilidad recalcula el estado de mundos y territorios.
	ActualizarDisponibilidad(ctx context.Context, entorno string) error
}

// cargador lleva la cuenta de lo que se va guardando.
type cargador struct {
	destino Destino
	plan    Plan
	conteos map[string]*model.ConteoDeTabla
}

// Cargar guarda el banco en el destino, en el orden del PDF.
//
// Parámetros: ctx (debe llevar la transacción abierta); destino; banco, ya validado y
// filtrado; plan, qué hacer con cada revisión (sale de ProtegerVersiones); entorno.
// Devuelve cuántas filas se crearon, actualizaron o quedaron igual, por tabla.
// Errores: el primero que dé el destino. Como todo va en una transacción, un error deshace
// la carga entera.
// Existe para que la carga sea idempotente: lo que no cambió no se toca, lo nuevo se crea y
// lo que cambió se actualiza usando clave_excel.
func Cargar(ctx context.Context, destino Destino, banco model.Banco, plan Plan, entorno string) (map[string]*model.ConteoDeTabla, error) {
	c := &cargador{destino: destino, plan: plan, conteos: map[string]*model.ConteoDeTabla{}}
	for _, tabla := range ordenDeTablas {
		c.conteos[tabla] = &model.ConteoDeTabla{Tabla: tabla}
	}

	pasos := []func(context.Context, model.Banco) error{
		c.cargarNavegacion, c.cargarCasos, c.cargarRecursos, c.cargarPreguntas, c.cargarVariantes,
		c.cargarVinculosYEtiquetas, c.cargarMisiones, c.cargarValidaciones, c.limpiarHijosAusentes,
	}
	for _, paso := range pasos {
		if err := paso(ctx, banco); err != nil {
			return nil, err
		}
	}
	if err := destino.ActualizarDisponibilidad(ctx, entorno); err != nil {
		return nil, err
	}
	return c.conteos, nil
}

// anotar suma un resultado al conteo de una tabla.
func (c *cargador) anotar(tabla string, guardado model.Guardado) {
	switch guardado {
	case model.FilaCreada:
		c.conteos[tabla].Creadas++
	case model.FilaActualizada:
		c.conteos[tabla].Actualizadas++
	default:
		c.conteos[tabla].SinCambios++
	}
}

// guardarTodos guarda una lista de filas de una misma tabla.
//
// Parámetros: ctx; c; tabla; filas; clave, que dice la clave de cada fila (para el mensaje
// de error); seConserva, que dice si la fila pertenece a una revisión que no cambió (y por
// tanto no se toca); guardar, la operación del destino.
// Devuelve el primer error, con la tabla y la clave de la fila que falló.
//
// Propio de Go: es una función genérica y no un método, porque los métodos no admiten
// parámetros de tipo.
func guardarTodos[T any](ctx context.Context, c *cargador, tabla string, filas []T, clave func(T) string,
	seConserva func(T) bool, guardar func(context.Context, T) (model.Guardado, error)) error {
	for _, fila := range filas {
		if seConserva != nil && seConserva(fila) {
			c.anotar(tabla, model.FilaSinCambios)
			continue
		}
		guardado, err := guardar(ctx, fila)
		if err != nil {
			return fmt.Errorf("guardar %s %s: %w", tabla, clave(fila), err)
		}
		c.anotar(tabla, guardado)
	}
	return nil
}

// cargarNavegacion guarda catálogos, mundos, territorios y las reglas de adaptación semilla.
func (c *cargador) cargarNavegacion(ctx context.Context, banco model.Banco) error {
	if err := guardarTodos(ctx, c, "catalogo", banco.Catalogos,
		func(f model.Catalogo) string { return f.Codigo }, nil, c.destino.GuardarCatalogo); err != nil {
		return err
	}
	if err := guardarTodos(ctx, c, "mundo", banco.Mundos,
		func(f model.Mundo) string { return f.Codigo }, nil, c.destino.GuardarMundo); err != nil {
		return err
	}
	if err := guardarTodos(ctx, c, "territorio", banco.Territorios,
		func(f model.Territorio) string { return f.Codigo }, nil, c.destino.GuardarTerritorio); err != nil {
		return err
	}
	return guardarTodos(ctx, c, "regla_adaptacion", banco.ReglasAdaptacion,
		func(f model.ReglaAdaptacion) string { return f.ClaveExcel }, nil, c.destino.GuardarReglaAdaptacion)
}

// cargarCasos guarda casos, eventos (en dos pasadas) y nodos.
func (c *cargador) cargarCasos(ctx context.Context, banco model.Banco) error {
	casoIntacto := func(clave string) bool { return c.plan.seConserva(model.TablaCaso, clave) }

	if err := guardarTodos(ctx, c, model.TablaCaso, banco.Casos,
		func(f model.Caso) string { return f.ClaveExcel },
		func(f model.Caso) bool { return casoIntacto(f.ClaveExcel) }, c.destino.GuardarCaso); err != nil {
		return err
	}
	// Primera pasada: todos los eventos, sin enlazar entre sí.
	if err := guardarTodos(ctx, c, "evento", banco.Eventos,
		func(f model.Evento) string { return f.ClaveExcel },
		func(f model.Evento) bool { return casoIntacto(f.CasoClave) }, c.destino.GuardarEvento); err != nil {
		return err
	}
	// Segunda pasada: «evento_relacionado, cuando ya existen todos los eventos». Un evento
	// puede apuntar a otro que está más abajo en la hoja.
	for _, evento := range banco.Eventos {
		if casoIntacto(evento.CasoClave) {
			continue
		}
		if err := c.destino.RelacionarEvento(ctx, evento.ClaveExcel, evento.EventoRelacionadoClave); err != nil {
			return fmt.Errorf("relacionar evento %s: %w", evento.ClaveExcel, err)
		}
	}
	return guardarTodos(ctx, c, "nodo", banco.Nodos,
		func(f model.Nodo) string { return f.ClaveExcel },
		func(f model.Nodo) bool { return casoIntacto(f.CasoClave) }, c.destino.GuardarNodo)
}

// cargarRecursos guarda competencias, errores, prerrequisitos, perlas y FAQ.
func (c *cargador) cargarRecursos(ctx context.Context, banco model.Banco) error {
	return guardarTodos(ctx, c, model.TablaRecurso, banco.Recursos,
		func(f model.Recurso) string { return f.ClaveExcel },
		func(f model.Recurso) bool { return c.plan.seConserva(model.TablaRecurso, f.ClaveExcel) }, c.destino.GuardarRecurso)
}

// cargarPreguntas guarda preguntas y opciones.
func (c *cargador) cargarPreguntas(ctx context.Context, banco model.Banco) error {
	intacta := func(clave string) bool { return c.plan.seConserva(model.TablaPregunta, clave) }
	if err := guardarTodos(ctx, c, model.TablaPregunta, banco.Preguntas,
		func(f model.Pregunta) string { return f.ClaveExcel },
		func(f model.Pregunta) bool { return intacta(f.ClaveExcel) }, c.destino.GuardarPregunta); err != nil {
		return err
	}
	return guardarTodos(ctx, c, "opcion", banco.Opciones,
		func(f model.Opcion) string { return f.ClaveExcel },
		func(f model.Opcion) bool { return intacta(f.PreguntaClave) }, c.destino.GuardarOpcion)
}

// cargarVariantes guarda variantes, sus datos visibles y las reglas de datos.
func (c *cargador) cargarVariantes(ctx context.Context, banco model.Banco) error {
	intacta := func(clave string) bool { return c.plan.seConserva(model.TablaVariante, clave) }
	if err := guardarTodos(ctx, c, model.TablaVariante, banco.Variantes,
		func(f model.Variante) string { return f.ClaveExcel },
		func(f model.Variante) bool { return intacta(f.ClaveExcel) }, c.destino.GuardarVariante); err != nil {
		return err
	}
	if err := guardarTodos(ctx, c, "variante_dato", banco.VarianteDatos,
		func(f model.VarianteDato) string { return f.ClaveExcel },
		func(f model.VarianteDato) bool { return intacta(f.VarianteClave) }, c.destino.GuardarVarianteDato); err != nil {
		return err
	}
	return guardarTodos(ctx, c, "regla_dato", banco.ReglasDato,
		func(f model.ReglaDato) string { return f.ClaveExcel },
		func(f model.ReglaDato) bool { return c.plan.seConserva(model.TablaPregunta, f.PreguntaClave) },
		c.destino.GuardarReglaDato)
}

// cargarVinculosYEtiquetas guarda los vínculos de recursos y las etiquetas de cada caso.
func (c *cargador) cargarVinculosYEtiquetas(ctx context.Context, banco model.Banco) error {
	if err := guardarTodos(ctx, c, "vinculo_recurso", banco.Vinculos,
		func(f model.VinculoRecurso) string { return f.ClaveExcel }, nil, c.destino.GuardarVinculo); err != nil {
		return err
	}

	// Las etiquetas no tienen clave propia: se reemplaza el conjunto completo de cada caso
	// que se crea o cambia.
	porCaso := map[string][]string{}
	for _, etiqueta := range banco.CasoEtiquetas {
		porCaso[etiqueta.CasoClave] = append(porCaso[etiqueta.CasoClave], etiqueta.EtiquetaCodigo)
	}
	for _, caso := range banco.Casos {
		etiquetas := porCaso[caso.ClaveExcel]
		accion := c.plan.accionDe(model.TablaCaso, caso.ClaveExcel)
		if accion == Conservar {
			c.conteos["caso_etiqueta"].SinCambios += len(etiquetas)
			continue
		}
		if err := c.destino.ReemplazarEtiquetas(ctx, caso.ClaveExcel, etiquetas); err != nil {
			return fmt.Errorf("guardar etiquetas del caso %s: %w", caso.ClaveExcel, err)
		}
		if accion == Crear {
			c.conteos["caso_etiqueta"].Creadas += len(etiquetas)
		} else {
			c.conteos["caso_etiqueta"].Actualizadas += len(etiquetas)
		}
	}
	return nil
}

// cargarMisiones guarda misiones, posiciones y variantes autorizadas por posición.
func (c *cargador) cargarMisiones(ctx context.Context, banco model.Banco) error {
	intacta := func(clave string) bool { return c.plan.seConserva(model.TablaMision, clave) }
	if err := guardarTodos(ctx, c, model.TablaMision, banco.Misiones,
		func(f model.Mision) string { return f.ClaveExcel },
		func(f model.Mision) bool { return intacta(f.ClaveExcel) }, c.destino.GuardarMision); err != nil {
		return err
	}
	// Una misión que cambió rehace sus puestos desde cero. Es seguro: si algún alumno la
	// hubiera jugado estaría protegida (K15) y no se habría llegado hasta aquí.
	for _, mision := range banco.Misiones {
		if c.plan.accionDe(model.TablaMision, mision.ClaveExcel) == Actualizar {
			if err := c.destino.VaciarPosiciones(ctx, mision.ClaveExcel); err != nil {
				return fmt.Errorf("rehacer los puestos de la misión %s: %w", mision.ClaveExcel, err)
			}
		}
	}
	if err := guardarTodos(ctx, c, "posicion", banco.Posiciones,
		func(f model.Posicion) string { return fmt.Sprintf("%s puesto %d", f.MisionClave, f.Orden) },
		func(f model.Posicion) bool { return intacta(f.MisionClave) }, c.destino.GuardarPosicion); err != nil {
		return err
	}
	return guardarTodos(ctx, c, "posicion_variante", banco.PosicionVariantes,
		func(f model.PosicionVariante) string { return f.ClaveExcel },
		func(f model.PosicionVariante) bool { return intacta(f.MisionClave) }, c.destino.GuardarPosicionVariante)
}

// cargarValidaciones guarda los dictámenes de los revisores.
func (c *cargador) cargarValidaciones(ctx context.Context, banco model.Banco) error {
	return guardarTodos(ctx, c, "validacion", banco.Validaciones,
		func(f model.Validacion) string { return f.ClaveExcel }, nil, c.destino.GuardarValidacion)
}

// limpiarHijosAusentes borra las filas hijas que el equipo médico quitó del Excel.
//
// Solo actúa sobre los padres que se están actualizando: un borrador al que se le quitó una
// opción o un evento. Va al final y de los hijos más lejanos a los más cercanos, porque una
// fila no se puede borrar mientras otra la siga referenciando.
func (c *cargador) limpiarHijosAusentes(ctx context.Context, banco model.Banco) error {
	type limpieza struct {
		tablaHija, tablaPadre string
		presentes             map[string][]string // padre → claves de hijos que siguen en el Excel
	}
	agrupar := func(agregar func(mapa map[string][]string)) map[string][]string {
		mapa := map[string][]string{}
		agregar(mapa)
		return mapa
	}
	limpiezas := []limpieza{
		{"variante_dato", model.TablaVariante, agrupar(func(m map[string][]string) {
			for _, f := range banco.VarianteDatos {
				m[f.VarianteClave] = append(m[f.VarianteClave], f.ClaveExcel)
			}
		})},
		{"regla_dato", model.TablaPregunta, agrupar(func(m map[string][]string) {
			for _, f := range banco.ReglasDato {
				m[f.PreguntaClave] = append(m[f.PreguntaClave], f.ClaveExcel)
			}
		})},
		{"opcion", model.TablaPregunta, agrupar(func(m map[string][]string) {
			for _, f := range banco.Opciones {
				m[f.PreguntaClave] = append(m[f.PreguntaClave], f.ClaveExcel)
			}
		})},
		{"nodo", model.TablaCaso, agrupar(func(m map[string][]string) {
			for _, f := range banco.Nodos {
				m[f.CasoClave] = append(m[f.CasoClave], f.ClaveExcel)
			}
		})},
		{"evento", model.TablaCaso, agrupar(func(m map[string][]string) {
			for _, f := range banco.Eventos {
				m[f.CasoClave] = append(m[f.CasoClave], f.ClaveExcel)
			}
		})},
	}

	for _, l := range limpiezas {
		for padre, accion := range c.plan[l.tablaPadre] {
			if accion != Actualizar {
				continue
			}
			if err := c.destino.EliminarHijosAusentes(ctx, l.tablaHija, padre, l.presentes[padre]); err != nil {
				return fmt.Errorf("quitar de %s lo que ya no está en el Excel (%s): %w", l.tablaHija, padre, err)
			}
		}
	}
	return nil
}
