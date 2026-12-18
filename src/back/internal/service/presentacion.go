// Paquete service · de modelos de lectura a DTO.
//
// Capa: servicio.
// Responsabilidad: las conversiones compartidas entre los servicios: cómo se convierte lo
// que devuelve un repositorio en el objeto que viaja al navegador. Son funciones sin estado.
//
// Aquí se decide el formato de lo que se muestra («68 años», «24 mUI/L») y en qué pestaña
// cae cada dato. Lo que NO se decide aquí es qué se puede ver: eso ya lo filtró el
// repositorio con la lista blanca y el corte.
package service

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/model"
	"oddysmedic/internal/motor"
)

// Pestañas en las que la interfaz agrupa los datos del paciente.
const (
	grupoHistoria    = "Historia"
	grupoExploracion = "Exploración"
	grupoLaboratorio = "Laboratorio"
	grupoEstudios    = "Estudios"
	grupoEvolucion   = "Evolución"
)

// grupoPorTipoDeEvento dice en qué pestaña va cada tipo de evento del catálogo. Un tipo que
// no esté aquí va a «Historia».
var grupoPorTipoDeEvento = map[string]string{
	"Síntoma": grupoHistoria, "Antecedente": grupoHistoria,
	"Signo":       grupoExploracion,
	"Laboratorio": grupoLaboratorio,
	"Imagen":      grupoEstudios, "Solicitud": grupoEstudios, "Interconsulta": grupoEstudios,
	"Diagnóstico": grupoEvolucion, "Tratamiento": grupoEvolucion, "Evolución": grupoEvolucion,
	"Seguimiento": grupoEvolucion, "Alta": grupoEvolucion,
}

// etiquetaDeCampo es el nombre que ve el alumno para cada campo estable del caso.
var etiquetaDeCampo = map[string]string{
	"alias_paciente": "Paciente", "edad": "Edad", "sexo": "Sexo", "motivo_consulta": "Motivo de consulta",
	"historia_actual": "Historia actual", "antecedentes": "Antecedentes", "alergias": "Alergias",
	"contexto_asistencial": "Contexto", "contexto_geografico": "Lugar",
}

const (
	separadorDeDetalle = " · "
	guionDeRango       = "–"
)

// competenciaDTO arma el nivel de un alumno en una competencia tal como lo ve la interfaz.
//
// Parámetros: codigo y nombre de la competencia; theta y respuestas, θ y n del alumno.
// Devuelve el DTO con el porcentaje (σ(θ)), la etiqueta de ESTADO y si hay evidencia.
// Existe para que el nivel y el estado se calculen siempre igual, con las funciones del motor.
func competenciaDTO(codigo, nombre string, theta float64, respuestas int) dto.Competencia {
	return dto.Competencia{
		Codigo:         codigo,
		Nombre:         nombre,
		Theta:          theta,
		Respuestas:     respuestas,
		Nivel:          enPorcentaje(motor.NivelDeReferencia(theta)),
		Estado:         motor.Estado(motor.NivelAlumno{Theta: theta, Respuestas: respuestas}),
		TieneEvidencia: respuestas >= motor.RespuestasMinimasParaEstado,
	}
}

// enPorcentaje convierte una proporción (0 a 1) en un porcentaje entero (0 a 100).
func enPorcentaje(proporcion float64) int {
	return int(math.Round(proporcion * porcentaje))
}

// pacienteDTO convierte los datos visibles del paciente.
//
// Parámetro: paciente, con nil en lo que no se puede mostrar. Devuelve el DTO.
func pacienteDTO(paciente model.PacienteVisible) dto.Paciente {
	return dto.Paciente{
		Alias:               textoO(paciente.Alias, "Paciente"),
		Edad:                paciente.Edad,
		UnidadEdad:          paciente.UnidadEdad,
		Sexo:                paciente.Sexo,
		MotivoConsulta:      paciente.MotivoConsulta,
		ContextoAsistencial: paciente.ContextoAsistencial,
	}
}

// misionDTO convierte una misión visible.
//
// Parámetros: mision; recomendada, la decisión vigente del motor (puede ser nil).
// Devuelve el DTO con el estado para este alumno: Recomendada, Completada o Disponible.
// Existe para que una misión se describa igual en la lista, en la sesión y como siguiente caso.
func misionDTO(mision model.MisionVisible, recomendada *model.DecisionAdaptativa) dto.Mision {
	resultado := dto.Mision{
		ID:              mision.ID,
		Codigo:          mision.Codigo,
		TituloPublico:   mision.TituloPublico,
		Paciente:        pacienteDTO(mision.Paciente),
		Paradas:         mision.Paradas,
		TiempoEstimadoS: mision.TiempoEstimadoS,
		NivelProgresion: mision.NivelProgresion,
		Estado:          model.MisionDisponible,
		UltimaSesionID:  mision.UltimaSesionID,
		Marcas:          mision.Marcas,
		Territorio:      dto.Referencia{Codigo: mision.TerritorioCodigo, Nombre: mision.TerritorioNombre},
		Mundo:           dto.Referencia{Codigo: mision.MundoCodigo, Nombre: mision.MundoNombre},
	}
	if resultado.Marcas == nil {
		resultado.Marcas = []string{} // en JSON, una lista vacía es [] y no null
	}
	if mision.Continuacion {
		resultado.Continuacion = &dto.Continuacion{
			AnteriorID: mision.AnteriorID, AnteriorTitulo: mision.AnteriorTitulo, AnteriorCompletada: mision.AnteriorCompletada,
		}
	}
	if mision.UltimaSesionID != nil {
		resultado.Estado = model.MisionCompletada
	}
	if recomendada != nil && recomendada.MisionElegidaID == mision.ID {
		resultado.Estado = model.MisionRecomendada
		resultado.Motivo = recomendada.Motivo
	}
	return resultado
}

// datosDTO convierte la lista blanca de una variante en los datos que se muestran.
//
// Parámetros: autorizados, ya filtrados por el repositorio; caso, de donde salen los valores
// de las filas «Campo caso».
// Devuelve los datos en su orden visual.
func datosDTO(autorizados []model.DatoAutorizado, caso model.CasoVisible) []dto.Dato {
	datos := make([]dto.Dato, 0, len(autorizados))
	for _, autorizado := range autorizados {
		dato := dto.Dato{Tipo: autorizado.TipoDato, Funcion: autorizado.Funcion, Orden: autorizado.OrdenVisual}
		if autorizado.TipoDato == model.DatoCampoCaso {
			campo := textoO(autorizado.CampoCaso, "")
			dato.Grupo = grupoHistoria
			dato.Etiqueta = etiquetaDeCampo[campo]
			dato.Valor = valorDelCampo(campo, caso)
		} else {
			dato.Grupo = grupoDelEvento(autorizado)
			dato.Etiqueta = textoO(autorizado.Dato, "")
			dato.Valor = valorDelEvento(autorizado)
			dato.Referencia = referenciaDelEvento(autorizado)
			dato.Detalle = unir(separadorDeDetalle, autorizado.Via, autorizado.Frecuencia, autorizado.Duracion)
		}
		datos = append(datos, dato)
	}
	return datos
}

// valorDelCampo devuelve el texto de un campo estable del caso.
//
// Parámetros: campo, uno de los nueve autorizables; caso.
// Devuelve el valor listo para mostrar. La edad sale con su unidad («68 años»); si no está
// definida, sale su estado («Pendiente»).
// El `switch` enumera los campos uno por uno a propósito: no hay forma de pedir, por nombre,
// un campo que no esté en esta lista.
func valorDelCampo(campo string, caso model.CasoVisible) string {
	switch campo {
	case "alias_paciente":
		return textoO(caso.AliasPaciente, "")
	case "edad":
		if caso.Edad == nil {
			return caso.EstadoEdad
		}
		return numero(*caso.Edad) + " " + strings.ToLower(textoO(caso.UnidadEdad, ""))
	case "sexo":
		return caso.Sexo
	case "motivo_consulta":
		return caso.MotivoConsulta
	case "historia_actual":
		return caso.HistoriaActual
	case "antecedentes":
		return caso.Antecedentes
	case "alergias":
		return caso.Alergias
	case "contexto_asistencial":
		return caso.ContextoAsistencial
	case "contexto_geografico":
		return caso.ContextoGeografico
	}
	return ""
}

// pacienteDeLaParada arma los datos del paciente que se pueden mostrar en una parada: el
// alias y solo los campos que la variante de esa parada autoriza.
//
// Parámetros: autorizados de la variante; caso.
func pacienteDeLaParada(autorizados []model.DatoAutorizado, caso model.CasoVisible) dto.Paciente {
	visible := map[string]bool{}
	for _, autorizado := range autorizados {
		if autorizado.CampoCaso != nil {
			visible[*autorizado.CampoCaso] = true
		}
	}
	paciente := dto.Paciente{Alias: textoO(caso.AliasPaciente, "Paciente")}
	if visible["edad"] {
		paciente.Edad, paciente.UnidadEdad = caso.Edad, caso.UnidadEdad
	}
	if visible["sexo"] {
		paciente.Sexo = &caso.Sexo
	}
	if visible["motivo_consulta"] {
		paciente.MotivoConsulta = &caso.MotivoConsulta
	}
	if visible["contexto_asistencial"] {
		paciente.ContextoAsistencial = &caso.ContextoAsistencial
	}
	return paciente
}

// grupoDelEvento dice en qué pestaña se muestra un evento.
func grupoDelEvento(evento model.DatoAutorizado) string {
	if grupo, conocido := grupoPorTipoDeEvento[textoO(evento.TipoEvento, "")]; conocido {
		return grupo
	}
	return grupoHistoria
}

// valorDelEvento formatea el valor de un evento con su unidad: «24 mUI/L».
//
// Solo el dato crudo: nunca se agrega «alto» ni «bajo» (regla K11 y acuerdo del equipo: el
// laboratorio muestra el dato sin interpretar).
func valorDelEvento(evento model.DatoAutorizado) string {
	if evento.ValorNumero != nil {
		return strings.TrimSpace(numero(*evento.ValorNumero) + " " + textoO(evento.Unidad, ""))
	}
	return strings.TrimSpace(textoO(evento.ValorTexto, "") + " " + textoO(evento.Unidad, ""))
}

// referenciaDelEvento formatea el rango de referencia: «0.4–4 mUI/L».
//
// Con un solo límite escribe «hasta 1.8» o «desde 0.4». Si además hay un texto de
// referencia, lo agrega.
func referenciaDelEvento(evento model.DatoAutorizado) string {
	unidad := textoO(evento.Unidad, "")
	var rango string
	switch {
	case evento.RefInferior != nil && evento.RefSuperior != nil:
		rango = numero(*evento.RefInferior) + guionDeRango + numero(*evento.RefSuperior) + " " + unidad
	case evento.RefSuperior != nil:
		rango = "hasta " + numero(*evento.RefSuperior) + " " + unidad
	case evento.RefInferior != nil:
		rango = "desde " + numero(*evento.RefInferior) + " " + unidad
	}
	rango = strings.TrimSpace(rango)
	return unir(separadorDeDetalle, &rango, evento.ReferenciaTexto)
}

// numero escribe un decimal sin ceros de sobra: 24 → «24», 0.5 → «0.5».
func numero(valor float64) string {
	return strconv.FormatFloat(valor, 'f', -1, 64)
}

// textoO devuelve el texto de un puntero, o el valor por defecto si es nil o está vacío.
func textoO(texto *string, porDefecto string) string {
	if texto == nil || strings.TrimSpace(*texto) == "" {
		return porDefecto
	}
	return *texto
}

// unir junta con un separador los textos que no estén vacíos.
func unir(separador string, textos ...*string) string {
	var partes []string
	for _, texto := range textos {
		if valor := textoO(texto, ""); valor != "" {
			partes = append(partes, valor)
		}
	}
	return strings.Join(partes, separador)
}

// correccionDTO arma la retroalimentación de una parada ya respondida.
//
// Parámetros: intento del historial; resuelta, la corrección de su pregunta; parada, para el
// nombre de la competencia.
// Devuelve el DTO. El error probable solo se pone en la opción que el alumno eligió: es una
// hipótesis sobre ESA respuesta, no una etiqueta para todos los distractores.
func correccionDTO(intento model.IntentoDelHistorial, resuelta model.PreguntaResuelta, parada model.ParadaDeMision) dto.Correccion {
	correccion := dto.Correccion{
		TipoRespuesta: intento.TipoRespuesta,
		Resultado:     textoO(intento.Resultado, ""),
		Explicacion:   resuelta.Explicacion,
		ParaRecordar:  textoO(resuelta.Retroalimentacion, ""),
		Confianza:     intento.Confianza,
		TiempoS:       intento.Segundos,
		Opciones:      make([]dto.OpcionResuelta, 0, len(resuelta.Opciones)),
	}
	for _, opcion := range resuelta.Opciones {
		elegida := intento.OpcionID != nil && *intento.OpcionID == opcion.ID
		resueltaDTO := dto.OpcionResuelta{
			ID: opcion.ID, Orden: opcion.Orden, Texto: opcion.Texto, EsCorrecta: opcion.EsCorrecta,
			Explicacion: textoO(opcion.Explicacion, ""), Elegida: elegida,
		}
		if elegida {
			resueltaDTO.ErrorProbable = textoO(opcion.ErrorTitulo, "")
			// La perla «tras error» solo acompaña a quien ELIGIÓ esta opción y falló.
			if opcion.PerlaTrasError != nil && textoO(intento.Resultado, "") == model.ResultadoIncorrecta {
				correccion.Perla = perlaDTO(*opcion.PerlaTrasError)
			}
		}
		correccion.Opciones = append(correccion.Opciones, resueltaDTO)
	}
	if cambio := cambioDTO(intento, parada); cambio != nil {
		correccion.Competencia = cambio
	}
	return correccion
}

// cambioDTO arma el antes y el después de la competencia de un intento.
//
// Devuelve nil si el intento no aportó evidencia (una omisión).
func cambioDTO(intento model.IntentoDelHistorial, parada model.ParadaDeMision) *dto.CambioDeCompetencia {
	if intento.ThetaAntes == nil || intento.ThetaDespues == nil {
		return nil
	}
	return &dto.CambioDeCompetencia{
		Antes:   competenciaDTO(parada.CompetenciaCodigo, parada.CompetenciaNombre, *intento.ThetaAntes, intento.NDespues-1),
		Despues: competenciaDTO(parada.CompetenciaCodigo, parada.CompetenciaNombre, *intento.ThetaDespues, intento.NDespues),
	}
}

// etapaDeDiagnostico arma el indicador del diagnóstico de inicio para un alumno.
//
// Parámetros: ctx; motor, que sabe cuántas misiones lleva; estudianteID.
// Devuelve nil si el alumno ya terminó el diagnóstico (o está desactivado).
func etapaDeDiagnostico(ctx context.Context, motor *MotorService, estudianteID string) (*dto.EtapaDeDiagnostico, error) {
	actual, total, enEtapa, err := motor.EtapaDeDiagnostico(ctx, estudianteID)
	if err != nil || !enEtapa {
		return nil, err
	}
	return &dto.EtapaDeDiagnostico{MisionActual: actual, Total: total}, nil
}

// sufijoDeAlias quita del alias de un paciente la marca «(sintético)» o «(ficticia)».
var sufijoDeAlias = regexp.MustCompile(`(?i)\s*\((ficticia|ficticio|sintética|sintético)\)\s*$`)

// textoDeOrigen arma la línea «de dónde viene esta pregunta» de una parada de refuerzo (D-49).
//
// Parámetro: origen, lo que se sabe de la pregunta.
// Devuelve la fuente real si la trae («ENAM 2023»); si no, «Práctica basada en el caso de <paciente>»
// cuando se conoce el caso de origen; si no hay ninguno de los dos, el texto vacío (no se muestra nada).
func textoDeOrigen(origen model.OrigenDePregunta) string {
	if origen.Fuente != nil && *origen.Fuente != "" {
		return *origen.Fuente
	}
	if origen.PacienteAlias != nil {
		if nombre := strings.TrimSpace(sufijoDeAlias.ReplaceAllString(*origen.PacienteAlias, "")); nombre != "" {
			return "Práctica basada en el caso de " + nombre
		}
	}
	return ""
}

// perlaDTO convierte una perla para el alumno.
//
// Parámetro: perla. Devuelve su DTO, marcando si el contenido está sin validar (cualquier estado
// editorial distinto de «Validado»).
func perlaDTO(perla model.PerlaClinica) *dto.Perla {
	return &dto.Perla{
		Codigo: perla.Codigo, Titulo: perla.Titulo, Contenido: perla.Contenido,
		SinValidar: perla.EstadoEditorial != model.EditorialValidado,
	}
}
