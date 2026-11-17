// Paquete importer · mapeador hoja → tabla.
//
// Capa: importación.
// Responsabilidad: convertir las filas de texto del Excel en entidades del dominio
// (internal/model), aplicando las transformaciones de la sección 8 del PDF de mapeo:
//
//   - la columna *_rev (o el id de la fila) pasa a ser clave_excel; id_* pasa a ser codigo;
//   - una referencia a otra hoja se conserva como clave (el uuid lo resuelve la base);
//   - Sí/No → boolean; fecha de Excel → date; celda vacía → NULL;
//   - las columnas calculadas no se importan.
//
// Solo se llama cuando el archivo no tiene bloqueos: aquí ya se puede confiar en que los
// números son números y en que las referencias existen.
package importer

import (
	"time"

	"oddysmedic/internal/model"
	"oddysmedic/internal/motor"
)

// mapear convierte todo el libro en un Banco listo para cargar.
//
// Parámetro: a, el análisis de un libro sin bloqueos. Devuelve el banco completo, sin
// filtrar por entorno y sin huellas (eso lo hacen entorno.go y versiones.go).
func mapear(a *analisis) model.Banco {
	var banco model.Banco
	mapearCatalogos(a, &banco)
	mapearCasos(a, &banco)
	mapearPreguntas(a, &banco)
	mapearRecursos(a, &banco)
	mapearMisiones(a, &banco)
	return banco
}

// mapearCatalogos reparte la hoja CATALOGOS en tres tablas: los grupos «mundo» y
// «territorio» tienen tabla propia (decisión D7 del PDF); el resto va a catalogo.
//
// Parámetros: a; banco, donde se agregan las entidades.
func mapearCatalogos(a *analisis, banco *model.Banco) {
	for _, fila := range a.libro.Hoja(hojaCatalogos).Filas {
		switch fila.Texto("grupo") {
		case grupoMundo:
			banco.Mundos = append(banco.Mundos, model.Mundo{
				Codigo: fila.Clave, Nombre: fila.Texto("etiqueta"), Orden: len(banco.Mundos) + 1,
			})
		case grupoTerritorio:
			territorio := model.Territorio{
				Codigo: fila.Clave, MundoCodigo: fila.Texto("padre"), Nombre: fila.Texto("etiqueta"),
				Orden: len(banco.Territorios) + 1,
			}
			if icono, tiene := iconosDeTerritorio[fila.Clave]; tiene {
				territorio.Icono = &icono
			}
			banco.Territorios = append(banco.Territorios, territorio)
		default:
			banco.Catalogos = append(banco.Catalogos, model.Catalogo{
				Codigo: fila.Clave, Grupo: fila.Texto("grupo"), Etiqueta: fila.Texto("etiqueta"),
				PadreCodigo: fila.Opcional("padre"), Definicion: fila.Opcional("definicion"), Activo: fila.EsSi("activo"),
			})
		}
	}

	for _, fila := range a.libro.Hoja(hojaReglasAdapta).Filas {
		banco.ReglasAdaptacion = append(banco.ReglasAdaptacion, model.ReglaAdaptacion{
			Codigo: fila.Texto("id_regla"), Version: entero(fila, "version"), ClaveExcel: fila.Clave,
			Prioridad: entero(fila, "prioridad"), Disparador: fila.Texto("disparador"),
			Condicion: fila.Texto("condicion"), Accion: fila.Texto("accion"), Parametros: fila.Texto("parametros"),
			Habilitada: fila.EsSi("habilitada"), VersionMotor: fila.Texto("version_motor"),
		})
	}
}

// mapearCasos convierte CASOS_MAESTROS, EVENTOS_CLINICOS, NODOS_DECISION y CASO_ETIQUETAS.
//
// Parámetros: a; banco.
func mapearCasos(a *analisis, banco *model.Banco) {
	for _, fila := range a.libro.Hoja(hojaCasos).Filas {
		banco.Casos = append(banco.Casos, model.Caso{
			Version:             versionDe(fila, "id_caso", "fecha_creacion", "ultima_modificacion"),
			TituloInterno:       fila.Texto("titulo_interno"),
			AliasPaciente:       fila.Opcional("alias_paciente"),
			Edad:                decimalOpcional(fila, "edad"),
			EstadoEdad:          fila.Texto("estado_edad"),
			UnidadEdad:          fila.Opcional("unidad_edad"),
			Sexo:                fila.Texto("sexo"),
			MotivoConsulta:      fila.Texto("motivo_consulta"),
			HistoriaActual:      fila.Texto("historia_actual"),
			Antecedentes:        fila.Texto("antecedentes"),
			Alergias:            fila.Texto("alergias"),
			ContextoAsistencial: fila.Texto("contexto_asistencial"),
			ContextoGeografico:  fila.Texto("contexto_geografico"),
			Idioma:              fila.Texto("idioma"),
			TemaCodigo:          fila.Texto("tema_principal"), // tema_principal → tema_codigo
			Origen:              fila.Opcional("origen"),
			Autor:               fila.Opcional("autor"),
			NotasEditoriales:    fila.Opcional("notas_editoriales"),
			Fuente:              fila.Opcional("fuente_opcional"), // fuente_opcional → fuente
		})
	}

	for _, fila := range a.libro.Hoja(hojaEventos).Filas {
		banco.Eventos = append(banco.Eventos, model.Evento{
			ClaveExcel:   fila.Clave, // evento_id → clave_excel
			CasoClave:    fila.Texto("caso_rev"),
			OrdenClinico: entero(fila, "orden_clinico"),
			// El Excel escribe la etiqueta («Pruebas»); la base guarda el código del catálogo.
			MomentoClinico:         a.codigoDe("momento_clinico", fila.Texto("momento_clinico")),
			TipoEvento:             a.codigoDe("tipo_evento", fila.Texto("tipo_evento")),
			MinutoRelativo:         decimalOpcional(fila, "minuto_relativo"),
			Dato:                   fila.Texto("dato"),
			EstadoDato:             fila.Texto("estado_dato"),
			ValorNumero:            decimalOpcional(fila, "valor_numero"),
			ValorTexto:             fila.Opcional("valor_texto"),
			Unidad:                 fila.Opcional("unidad"),
			RefInferior:            decimalOpcional(fila, "ref_inferior"),
			RefSuperior:            decimalOpcional(fila, "ref_superior"),
			ReferenciaTexto:        fila.Opcional("referencia_texto"),
			InterpretacionDato:     sinNoAplica(fila, "interpretacion_dato"),
			Presencia:              sinNoAplica(fila, "presencia"),
			RolProblema:            fila.Opcional("rol_problema"),
			EventoRelacionadoClave: fila.Opcional("evento_relacionado"),
			Via:                    sinNoAplica(fila, "via"),
			Frecuencia:             fila.Opcional("frecuencia"),
			Duracion:               fila.Opcional("duracion"),
			NotaEditorial:          fila.Opcional("nota_editorial"),
		})
	}

	for _, fila := range a.libro.Hoja(hojaNodos).Filas {
		banco.Nodos = append(banco.Nodos, model.Nodo{
			ClaveExcel:        fila.Clave, // nodo_id → clave_excel
			CasoClave:         fila.Texto("caso_rev"),
			TipoDecision:      a.codigoDe("tipo_decision", fila.Texto("tipo_decision")),
			Objetivo:          fila.Texto("objetivo"),
			Corte:             entero(fila, "orden_corte"), // orden_corte → corte
			GrupoEquivalencia: fila.Opcional("grupo_equivalencia"),
		})
	}

	// caso_etiqueta_id se descarta: la clave primaria es compuesta (caso + etiqueta).
	vistas := map[string]bool{}
	for _, fila := range a.libro.Hoja(hojaCasoEtiquetas).Filas {
		etiqueta := model.CasoEtiqueta{CasoClave: fila.Texto("caso_rev"), EtiquetaCodigo: fila.Texto("etiqueta")}
		if clave := etiqueta.CasoClave + "|" + etiqueta.EtiquetaCodigo; !vistas[clave] {
			vistas[clave] = true
			banco.CasoEtiquetas = append(banco.CasoEtiquetas, etiqueta)
		}
	}
}

// mapearPreguntas convierte PREGUNTAS, OPCIONES, VARIANTES, VARIANTE_DATOS y REGLAS_DATOS.
//
// Parámetros: a; banco.
func mapearPreguntas(a *analisis, banco *model.Banco) {
	for _, fila := range a.libro.Hoja(hojaPreguntas).Filas {
		banco.Preguntas = append(banco.Preguntas, model.Pregunta{
			Version:           versionDe(fila, "id_pregunta", "fecha_creacion", "ultima_modificacion"),
			NodoClave:         fila.Texto("nodo_id"),
			Enunciado:         fila.Texto("enunciado"),
			Formato:           fila.Texto("formato"),
			Explicacion:       fila.Texto("explicacion"),
			Retroalimentacion: fila.Opcional("retroalimentacion"),
			ModoDatos:         fila.Texto("modo_datos"),
			// responsable_pregunta → responsable. responsable_efectivo es calculada: no se importa.
			Responsable: fila.Opcional("responsable_pregunta"),
			Fuente:      fila.Opcional("fuente_opcional"),
		})
	}

	for _, fila := range a.libro.Hoja(hojaOpciones).Filas {
		banco.Opciones = append(banco.Opciones, model.Opcion{
			ClaveExcel:           fila.Clave, // opcion_id → clave_excel
			PreguntaClave:        fila.Texto("pregunta_rev"),
			Orden:                entero(fila, "orden"),
			Texto:                fila.Texto("texto"),
			EsCorrecta:           fila.EsSi("es_correcta"),
			Explicacion:          fila.Opcional("explicacion"),
			ErrorPrincipalClave:  fila.Opcional("error_principal"),
			ErrorSecundarioClave: fila.Opcional("error_secundario"),
		})
	}

	for _, fila := range a.libro.Hoja(hojaVariantes).Filas {
		editorial, nombre := fila.Texto("dificultad_estimada"), fila.Texto("nombre")
		// dificultad_estimada → dificultad_editorial y, con la tabla de D3, → dificultad_motor.
		// El error se ignora porque la lista de dificultades ya la validó K02.
		inicial, _ := motor.DificultadInicial(editorial, motor.EsVarianteGuiada(nombre))
		banco.Variantes = append(banco.Variantes, model.Variante{
			Version:             versionDe(fila, "id_variante", "", ""),
			PreguntaClave:       fila.Texto("pregunta_rev"),
			Nombre:              nombre,
			DificultadEditorial: editorial,
			DificultadMotor:     inicial,
			TiempoEstimadoS:     enteroOpcional(fila, "tiempo_estimado_s"),
			PideConfianza:       fila.EsSi("solicitar_seguridad"), // solicitar_seguridad → pide_confianza
			PermiteNoSe:         fila.EsSi("permite_no_se"),
		})
	}

	for _, fila := range a.libro.Hoja(hojaVarianteDatos).Filas {
		banco.VarianteDatos = append(banco.VarianteDatos, model.VarianteDato{
			ClaveExcel: fila.Clave, VarianteClave: fila.Texto("variante_rev"), TipoDato: fila.Texto("tipo_dato"),
			CampoCaso: fila.Opcional("campo_caso"), EventoClave: fila.Opcional("evento_id"),
			Funcion: fila.Texto("funcion"), OrdenVisual: entero(fila, "orden_visual"),
		})
	}

	for _, fila := range a.libro.Hoja(hojaReglasDatos).Filas {
		banco.ReglasDato = append(banco.ReglasDato, model.ReglaDato{
			ClaveExcel: fila.Clave, PreguntaClave: fila.Texto("pregunta_rev"), TipoDato: fila.Texto("tipo_dato"),
			CampoCaso: fila.Opcional("campo_caso"), EventoClave: fila.Opcional("evento_id"),
			Permiso: fila.Texto("permiso"), Motivo: fila.Opcional("motivo"),
		})
	}
}

// mapearRecursos convierte RECURSOS, VINCULOS_RECURSOS y VALIDACION.
//
// Parámetros: a; banco.
func mapearRecursos(a *analisis, banco *model.Banco) {
	for _, fila := range a.libro.Hoja(hojaRecursos).Filas {
		banco.Recursos = append(banco.Recursos, model.Recurso{
			Version:   versionDe(fila, "id_recurso", "", ""),
			Tipo:      fila.Texto("tipo"),
			Titulo:    fila.Texto("titulo"),
			Contenido: fila.Texto("contenido"),
			Gravedad:  fila.Opcional("gravedad"),
			Fuente:    fila.Opcional("fuente_opcional"),
		})
	}

	for _, fila := range a.libro.Hoja(hojaVinculos).Filas {
		banco.Vinculos = append(banco.Vinculos, model.VinculoRecurso{
			ClaveExcel:          fila.Clave, // vinculo_id → clave_excel
			RecursoClave:        fila.Texto("recurso_rev"),
			Rol:                 fila.Texto("rol"),
			PreguntaClave:       fila.Opcional("pregunta_rev"),
			NodoClave:           fila.Opcional("nodo_id"),
			CasoClave:           fila.Opcional("caso_rev"),
			TemaCodigo:          fila.Opcional("tema"), // tema → tema_codigo
			RecursoDestinoClave: fila.Opcional("recurso_destino"),
			MomentoUso:          sinNoAplica(fila, "momento_uso"),
			UsoAutomatico:       fila.EsSi("uso_automatico"),
		})
	}

	for _, fila := range a.libro.Hoja(hojaValidacion).Filas {
		fecha, _ := fila.Fecha("fecha")
		validacion := model.Validacion{
			ClaveExcel: fila.Clave, TipoObjeto: fila.Texto("tipo_objeto"), ObjetoClave: fila.Texto("objeto_rev"),
			RevisorID: fila.Texto("revisor_id"), EspecialidadRevisor: fila.Texto("especialidad_revisor"),
			Decision: fila.Texto("decision"), Alcance: fila.Texto("alcance"),
			Observaciones: fila.Texto("observaciones"), EsSimulada: fila.EsSi("es_simulada"),
		}
		if fecha != nil {
			validacion.Fecha = *fecha
		}
		banco.Validaciones = append(banco.Validaciones, validacion)
	}
}

// mapearMisiones convierte MISIONES y reparte MISION_PREGUNTAS en posicion y
// posicion_variante.
//
// Parámetros: a; banco.
// «Se agrupan las filas por (mision_rev, puesto): cada grupo crea una posicion (orden =
// puesto, pregunta = la de sus variantes); cada fila crea una posicion_variante»
// (PDF, sección 8).
func mapearMisiones(a *analisis, banco *model.Banco) {
	for _, fila := range a.libro.Hoja(hojaMisiones).Filas {
		banco.Misiones = append(banco.Misiones, model.Mision{
			Version:               versionDe(fila, "id_mision", "", ""),
			TerritorioCodigo:      fila.Texto("territorio"),
			CasoClave:             fila.Texto("caso_rev"),
			TituloPublico:         fila.Texto("titulo_publico"),
			Objetivo:              fila.Opcional("objetivo"),
			OrdenInicio:           entero(fila, "entrada_orden"), // entrada_orden → orden_inicio
			OrdenFin:              entero(fila, "salida_orden"),  // salida_orden → orden_fin
			NivelProgresion:       entero(fila, "nivel_progresion"),
			FeedbackAprendizaje:   fila.Texto("feedback_aprendizaje"),
			TiempoLecturaInicialS: entero(fila, "tiempo_lectura_inicial_s"),
			TiempoTransicionesS:   entero(fila, "tiempo_transiciones_s"),
		})
	}

	for _, p := range puestosDelBanco(a) {
		banco.Posiciones = append(banco.Posiciones, model.Posicion{
			MisionClave: p.mision, Orden: p.numero, PreguntaClave: p.pregunta,
		})
		for _, fila := range p.filas {
			banco.PosicionVariantes = append(banco.PosicionVariantes, model.PosicionVariante{
				ClaveExcel:    fila.Clave, // mision_item_id → clave_excel
				MisionClave:   p.mision,
				Orden:         p.numero,
				VarianteClave: fila.Texto("variante_rev"),
				PreguntaClave: p.pregunta,
				PorDefecto:    fila.EsSi("por_defecto"),
			})
		}
	}
}

// versionDe arma las columnas comunes de una tabla versionada a partir de una fila.
//
// Parámetros: fila; columnaID, la del id lógico (id_caso); columnaCreado y
// columnaModificado, las de las fechas (vacías si la hoja no las trae).
// Devuelve la Version, todavía sin huella.
// Existe porque las cinco hojas versionadas comparten estas columnas.
func versionDe(fila Fila, columnaID, columnaCreado, columnaModificado string) model.Version {
	version := model.Version{
		Codigo:          fila.Texto(columnaID),
		Version:         entero(fila, "version"),
		ClaveExcel:      fila.Clave,
		EstadoEditorial: fila.Texto("estado_editorial"),
		EsDemo:          fila.EsSi("es_demo"),
	}
	version.CreadoEn = fechaOpcional(fila, columnaCreado)
	version.ModificadoEn = fechaOpcional(fila, columnaModificado)
	return version
}

// entero lee una celda entera ya validada; si estuviera vacía devuelve 0.
func entero(fila Fila, columna string) int {
	valor, _ := fila.Entero(columna)
	return valor
}

// enteroOpcional lee una celda entera que puede estar vacía (nil = NULL).
func enteroOpcional(fila Fila, columna string) *int {
	valor, tiene := fila.Entero(columna)
	if !tiene {
		return nil
	}
	return &valor
}

// decimalOpcional lee una celda numérica que puede estar vacía (nil = NULL).
func decimalOpcional(fila Fila, columna string) *float64 {
	valor, tiene := fila.Decimal(columna)
	if !tiene {
		return nil
	}
	return &valor
}

// fechaOpcional lee una celda de fecha que puede estar vacía o no existir (nil = NULL).
func fechaOpcional(fila Fila, columna string) *time.Time {
	if columna == "" {
		return nil
	}
	fecha, _ := fila.Fecha(columna)
	return fecha
}

// sinNoAplica lee una celda de texto tratando «No aplica» como vacío.
//
// Parámetros: fila; columna. Devuelve nil si la celda está vacía o dice «No aplica».
// Existe porque en el banco «No aplica» significa «este campo no se usa aquí», y en la base
// eso se expresa con NULL.
func sinNoAplica(fila Fila, columna string) *string {
	if fila.Texto(columna) == valorNoAplica {
		return nil
	}
	return fila.Opcional(columna)
}
