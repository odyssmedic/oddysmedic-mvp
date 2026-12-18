// Paquete service · la sesión de una misión.
//
// Capa: servicio.
// Responsabilidad: SesionService es lo que el alumno «ve» mientras juega: iniciar la misión,
// pedir cada parada, responder, ver el resultado y calificar. Se apoya en MotorService para
// todo lo que es decidir y aprender; lo suyo es el CONTRATO DE VISIBILIDAD:
//
//   - una parada solo se entrega cuando las anteriores ya se respondieron (las paradas
//     siguientes suelen revelar la respuesta de las previas);
//   - de una parada sale solo lo que su variante autoriza, hasta el corte del nodo;
//   - qué opción era la correcta y por qué solo sale DESPUÉS de responder; y sale siempre en
//     cuanto se responde, porque la política efectiva es model.PoliticaDeFeedbackEfectiva
//     («Tras confirmar») en todas las misiones, diga lo que diga el Excel (decisión D-34).
//
// Es el flujo de una misión del documento de modelo y flujos, visto desde el servidor.
package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/model"
	"oddysmedic/internal/repository"
)

// Estados de una parada dentro de la ruta de la sesión.
const (
	paradaRespondida = "respondida"
	paradaActual     = "actual"
	paradaPendiente  = "pendiente"

	// largoMaximoDelComentario limita el comentario del feedback.
	largoMaximoDelComentario = 1000
)

// SesionService atiende el recorrido de un alumno por una misión.
type SesionService struct {
	motor       *MotorService
	contenido   repository.ContenidoRepository
	sesiones    repository.SesionRepository
	decisiones  repository.DecisionRepository
	estudiantes repository.EstudianteRepository
}

// NuevoSesionService construye el servicio de sesiones.
//
// Parámetros: motor, el tutor; contenido, sesiones y decisiones, los repositorios que lee.
// Devuelve el servicio listo.
func NuevoSesionService(motor *MotorService, contenido repository.ContenidoRepository, sesiones repository.SesionRepository, decisiones repository.DecisionRepository, estudiantes repository.EstudianteRepository) *SesionService {
	return &SesionService{motor: motor, contenido: contenido, sesiones: sesiones, decisiones: decisiones, estudiantes: estudiantes}
}

// Iniciar crea la sesión de una misión y fija su plan de variantes.
//
// Parámetros: ctx; estudianteID; misionID.
// Devuelve la sesión con su ruta de paradas.
// Errores: model.ErrNoEncontrado si la misión no existe; model.ErrConflicto si no está
// disponible.
// Existe para «iniciar sesión de misión»: delega en MotorService.IniciarMision (JUGAR-MISIÓN).
func (s *SesionService) Iniciar(ctx context.Context, estudianteID, misionID string) (dto.Sesion, error) {
	sesion, _, err := s.motor.IniciarMision(ctx, estudianteID, misionID)
	if err != nil {
		return dto.Sesion{}, err
	}
	return s.vista(ctx, sesion)
}

// Obtener devuelve el estado actual de una sesión.
//
// Parámetros: ctx; estudianteID; sesionID.
// Devuelve la sesión con qué paradas están respondidas y cuál es la actual.
// Errores: model.ErrNoEncontrado si no existe o es de otro alumno.
// Existe para retomar una misión tras recargar la página: el plan y el avance están en la
// base, no en el navegador.
func (s *SesionService) Obtener(ctx context.Context, estudianteID, sesionID string) (dto.Sesion, error) {
	sesion, err := s.motor.sesionDelAlumno(ctx, sesionID, estudianteID)
	if err != nil {
		return dto.Sesion{}, err
	}
	return s.vista(ctx, sesion)
}

// vista arma el DTO de una sesión: la misión, la ruta y la parada actual.
//
// Parámetros: ctx; sesion.
func (s *SesionService) vista(ctx context.Context, sesion model.Sesion) (dto.Sesion, error) {
	mision, err := s.contenido.Mision(ctx, sesion.MisionID, sesion.EstudianteID)
	if err != nil {
		return dto.Sesion{}, err
	}
	paradas, err := s.contenido.Paradas(ctx, sesion.MisionID)
	if err != nil {
		return dto.Sesion{}, err
	}
	intentos, err := s.sesiones.IntentosDeSesion(ctx, sesion.ID)
	if err != nil {
		return dto.Sesion{}, err
	}

	refuerzo, err := s.decisiones.RefuerzoDeSesion(ctx, sesion.ID)
	if err != nil {
		return dto.Sesion{}, err
	}
	ruta, actual := rutaDeLaSesion(paradas, intentos, refuerzo)
	vista := dto.Sesion{
		ID:     sesion.ID,
		Estado: sesion.Estado,
		Mision: misionDTO(mision, nil),
		// Se informa la política que de verdad se aplica, no la columna del Excel.
		FeedbackAprendizaje: model.PoliticaDeFeedbackEfectiva,
		Paradas:             ruta,
		ParadaActual:        actual,
		Inicio:              sesion.Inicio,
	}
	// El indicador del diagnóstico y el tutorial solo tienen sentido mientras se juega.
	if sesion.Estado == model.SesionEnCurso {
		if vista.Diagnostico, err = etapaDeDiagnostico(ctx, s.motor, sesion.EstudianteID); err != nil {
			return dto.Sesion{}, err
		}
		if vista.TutorialPendiente, err = s.tutorialPendiente(ctx, sesion); err != nil {
			return dto.Sesion{}, err
		}
	}
	return vista, nil
}

// tutorialPendiente dice si en esta sesión hay que mostrar el tutorial: solo en la PRIMERA misión
// del alumno y solo si todavía no lo vio u omitió (D-46).
//
// Parámetros: ctx; sesion. Errores: fallo de la base.
func (s *SesionService) tutorialPendiente(ctx context.Context, sesion model.Sesion) (bool, error) {
	estudiante, err := s.estudiantes.Obtener(ctx, sesion.EstudianteID)
	if err != nil || estudiante.TutorialCompletado {
		return false, err
	}
	return s.sesiones.EsLaPrimeraSesion(ctx, sesion.EstudianteID, sesion.ID)
}

// Parada devuelve una parada de la sesión: la pregunta, sus opciones y los datos del
// paciente que su variante autoriza.
//
// Parámetros: ctx; estudianteID; sesionID; orden, el número de parada (desde 1).
// Devuelve la parada. Si ya se respondió y la corrección puede mostrarse, viene incluida.
// Errores:
//   - model.ErrNoEncontrado: la sesión o la parada no existen (o la sesión es de otro alumno).
//   - model.ErrConflicto: se pide una parada antes de responder la anterior.
//
// Existe para «obtener parada (con la variante elegida por el motor)». Es la fase 2 del flujo
// de una misión: el servidor arma lo visible y registra que lo mostró.
func (s *SesionService) Parada(ctx context.Context, estudianteID, sesionID string, orden int) (dto.Parada, error) {
	sesion, err := s.motor.sesionDelAlumno(ctx, sesionID, estudianteID)
	if err != nil {
		return dto.Parada{}, err
	}
	paradas, err := s.contenido.Paradas(ctx, sesion.MisionID)
	if err != nil {
		return dto.Parada{}, err
	}
	refuerzo, err := s.decisiones.RefuerzoDeSesion(ctx, sesion.ID)
	if err != nil {
		return dto.Parada{}, err
	}
	parada, existe := paradaDeOrden(paradas, orden)
	if !existe && !esParadaDeRefuerzo(len(paradas), refuerzo, orden) {
		return dto.Parada{}, fmt.Errorf("la misión no tiene una parada %d: %w", orden, model.ErrNoEncontrado)
	}
	intentos, err := s.sesiones.IntentosDeSesion(ctx, sesion.ID)
	if err != nil {
		return dto.Parada{}, err
	}
	// Las paradas se entregan en orden: la siguiente suele dar por sabida la respuesta de la
	// anterior («Confirmado el diagnóstico, ¿qué tratamiento…?»).
	if orden > respondidasSeguidas(paradas, intentos)+1 {
		return dto.Parada{}, model.Conflicto("responde primero la parada anterior")
	}
	if !existe {
		return s.paradaDeRefuerzo(ctx, sesion, orden, paradas, refuerzo, intentos)
	}

	decision, err := s.decisionDeLaParada(ctx, sesion.ID, parada.PosicionID)
	if err != nil {
		return dto.Parada{}, err
	}
	varianteID := *decision.VarianteElegidaID

	// MOSTRAR-Y-ESPERAR: queda registrado cuándo se mostró. Solo mientras la sesión está en
	// curso; al revisar una sesión terminada no se crea nada.
	intento, mostrado := intentoDePosicion(intentos, parada.PosicionID)
	if sesion.Estado == model.SesionEnCurso {
		intento, err = s.motor.MostrarPosicion(ctx, sesion, parada.PosicionID, parada.PreguntaID, varianteID)
		if err != nil {
			return dto.Parada{}, err
		}
	} else if !mostrado {
		return dto.Parada{}, fmt.Errorf("esta parada no llegó a mostrarse: %w", model.ErrNoEncontrado)
	}

	pregunta, err := s.contenido.Pregunta(ctx, varianteID)
	if err != nil {
		return dto.Parada{}, err
	}
	opciones, err := s.contenido.Opciones(ctx, pregunta.PreguntaID)
	if err != nil {
		return dto.Parada{}, err
	}
	autorizados, err := s.contenido.DatosAutorizados(ctx, varianteID)
	if err != nil {
		return dto.Parada{}, err
	}
	caso, err := s.contenido.CasoDeVariante(ctx, varianteID)
	if err != nil {
		return dto.Parada{}, err
	}

	respuesta := dto.Parada{
		SesionID:  sesion.ID,
		Orden:     parada.Orden,
		Total:     len(paradas) + len(refuerzo),
		Tipo:      model.ParadaCaso,
		Titulo:    parada.Titulo,
		Enunciado: pregunta.Enunciado,
		Paciente:  pacienteDeLaParada(autorizados, caso),
		Opciones:  opcionesDTO(opciones),
		Datos:     datosDTO(autorizados, caso),
		Variante: dto.Variante{
			Nombre: pregunta.VarianteNombre, PideConfianza: pregunta.PideConfianza,
			PermiteNoSe: pregunta.PermiteNoSe && sesion.NoSeHabilitado, TiempoEstimadoS: pregunta.TiempoEstimadoS,
		},
		Eleccion:   eleccionDTO(decision),
		MostradaEn: intento.MostradoEn,
		Respondida: intento.EstaRespondido(),
	}

	// Una parada ya respondida (por ejemplo, tras recargar la página) vuelve con su corrección:
	// con la política efectiva, responder y poder corregir son lo mismo.
	if intento.EstaRespondido() {
		correccion, err := s.correccion(ctx, sesion, parada)
		if err != nil {
			return dto.Parada{}, err
		}
		respuesta.Correccion = &correccion
	}
	return respuesta, nil
}

// Responder registra la respuesta del alumno a una parada.
//
// Parámetros: ctx; estudianteID; sesionID; entrada, lo que envió el navegador.
// Devuelve si la sesión terminó, cuál es la siguiente parada y la corrección de la parada
// recién respondida (siempre: ver model.PoliticaDeFeedbackEfectiva).
// Errores: los de MotorService.RegistrarRespuesta (no encontrado, conflicto, validación).
// Existe para «enviar intento». Es la fase 3 del flujo: se guarda el intento y el motor
// aprende de él, todo en una transacción.
func (s *SesionService) Responder(ctx context.Context, estudianteID, sesionID string, entrada dto.EnviarIntento) (dto.Intento, error) {
	sesion, err := s.motor.sesionDelAlumno(ctx, sesionID, estudianteID)
	if err != nil {
		return dto.Intento{}, err
	}
	paradas, err := s.contenido.Paradas(ctx, sesion.MisionID)
	if err != nil {
		return dto.Intento{}, err
	}
	refuerzoAntes, err := s.decisiones.RefuerzoDeSesion(ctx, sesion.ID)
	if err != nil {
		return dto.Intento{}, err
	}
	parada, existe := paradaDeOrden(paradas, entrada.Orden)
	ordenDeRefuerzo := 0
	switch {
	case existe:
	case esParadaDeRefuerzo(len(paradas), refuerzoAntes, entrada.Orden):
		// Una parada de refuerzo (pregunta tipo examen) no tiene posición: se identifica por su orden.
		ordenDeRefuerzo = entrada.Orden - len(paradas)
		parada = model.ParadaDeMision{Orden: entrada.Orden, Titulo: tituloDelRefuerzo}
	default:
		return dto.Intento{}, model.NuevoErrorDeValidacion("orden", fmt.Sprintf("la misión no tiene una parada %d", entrada.Orden))
	}

	resultado, err := s.motor.RegistrarRespuesta(ctx, estudianteID, model.RespuestaDelAlumno{
		SesionID:        sesion.ID,
		PosicionID:      parada.PosicionID,
		OrdenRefuerzo:   ordenDeRefuerzo,
		TipoRespuesta:   entrada.TipoRespuesta,
		OpcionID:        entrada.OpcionID,
		Confianza:       entrada.Confianza,
		CambioRespuesta: entrada.CambioRespuesta,
		TiempoInactivoS: entrada.TiempoInactivoS,
	})
	if err != nil {
		return dto.Intento{}, err
	}

	// Al responder la última parada de caso puede haberse planificado un refuerzo: se vuelve a leer el plan.
	refuerzo, err := s.decisiones.RefuerzoDeSesion(ctx, sesion.ID)
	if err != nil {
		return dto.Intento{}, err
	}
	respuesta := dto.Intento{Orden: parada.Orden, SesionFinalizada: resultado.SesionFinalizada}
	if siguiente := parada.Orden + 1; siguiente <= len(paradas)+len(refuerzo) && !resultado.SesionFinalizada {
		respuesta.SiguienteOrden = puntero(siguiente)
	}

	// La corrección llega con la respuesta, en todas las misiones. Es seguro: la respuesta ya
	// está guardada y las variantes de las paradas siguientes se fijaron al iniciar la sesión,
	// así que ver la corrección no puede cambiar lo que viene.
	correccion, err := s.correccion(ctx, sesion, parada)
	if err != nil {
		return dto.Intento{}, err
	}
	respuesta.Correccion = &correccion
	return respuesta, nil
}

// Resultado devuelve el cierre de una sesión terminada.
//
// Parámetros: ctx; estudianteID; sesionID.
// Devuelve las cuentas, la corrección de cada parada y cómo cambió cada competencia.
// Errores: model.ErrNoEncontrado; model.ErrConflicto si la sesión aún no terminó.
// Existe para «resultado». Es la fase 4 del flujo y el último paso de JUGAR-MISIÓN:
// «for each competencia c evaluada en m do MOSTRAR(ESTADO(s, c))».
func (s *SesionService) Resultado(ctx context.Context, estudianteID, sesionID string) (dto.Resultado, error) {
	sesion, err := s.motor.sesionDelAlumno(ctx, sesionID, estudianteID)
	if err != nil {
		return dto.Resultado{}, err
	}
	if sesion.Estado != model.SesionFinalizada {
		return dto.Resultado{}, model.Conflicto("el resultado estará disponible cuando termines todas las paradas")
	}
	mision, err := s.contenido.Mision(ctx, sesion.MisionID, estudianteID)
	if err != nil {
		return dto.Resultado{}, err
	}
	paradas, err := s.contenido.Paradas(ctx, sesion.MisionID)
	if err != nil {
		return dto.Resultado{}, err
	}
	historial, err := s.contenido.Historial(ctx, estudianteID, sesion.ID)
	if err != nil {
		return dto.Resultado{}, err
	}
	plan, err := s.decisiones.PlanDeSesion(ctx, sesion.ID)
	if err != nil {
		return dto.Resultado{}, err
	}

	resultado := dto.Resultado{SesionID: sesion.ID, Mision: misionDTO(mision, nil)}
	for _, intento := range historial {
		parada, _ := paradaDeOrden(paradas, intento.Orden)
		parada = paradaDelIntento(parada, intento)
		varianteID := varianteDelPlan(plan, intento.PosicionID)
		if intento.TipoParada == model.ParadaRefuerzo {
			varianteID = intento.VarianteID
		}
		pregunta, err := s.contenido.Pregunta(ctx, varianteID)
		if err != nil {
			return dto.Resultado{}, err
		}
		resuelta, err := s.contenido.Resolucion(ctx, parada.PreguntaID)
		if err != nil {
			return dto.Resultado{}, err
		}
		estimado := 0
		if intento.TiempoEstimadoS != nil {
			estimado = *intento.TiempoEstimadoS
		}
		resultado.Paradas = append(resultado.Paradas, dto.ParadaResuelta{
			Orden: intento.Orden, Tipo: textoO(&intento.TipoParada, model.ParadaCaso), Titulo: intento.Titulo, Enunciado: pregunta.Enunciado,
			RespuestaTexto:  textoO(intento.RespuestaTexto, intento.TipoRespuesta),
			TiempoEstimadoS: estimado,
			Correccion:      correccionDTO(intento, resuelta, parada),
		})
		// Las cuentas del resumen son las del caso: el refuerzo se lista aparte, con su propio tipo.
		if intento.TipoParada != model.ParadaRefuerzo {
			sumarAlResumen(&resultado.Resumen, intento, estimado)
		}
	}
	resultado.Competencias = cambiosPorCompetencia(historial, paradas)

	// La tarjeta «Perla clínica»: las perlas «Fin de misión» de las preguntas de la misión.
	perlas, err := s.contenido.PerlasDeFinDeMision(ctx, sesion.MisionID)
	if err != nil {
		return dto.Resultado{}, err
	}
	resultado.Perlas = make([]dto.Perla, 0, len(perlas))
	for _, perla := range perlas {
		resultado.Perlas = append(resultado.Perlas, *perlaDTO(perla))
	}

	feedback, err := s.sesiones.Feedback(ctx, sesion.ID)
	if err != nil {
		return dto.Resultado{}, err
	}
	if feedback != nil {
		resultado.Feedback = &dto.FeedbackDeSesion{Calificacion: feedback.Calificacion, Comentario: textoO(feedback.Comentario, "")}
	}
	return resultado, nil
}

// Calificar guarda la opinión del alumno sobre una sesión terminada.
//
// Parámetros: ctx; estudianteID; sesionID; entrada, con la calificación (1 a 5) y un
// comentario opcional.
// Devuelve el feedback guardado.
// Errores: *model.ErrorDeValidacion si la calificación o el comentario no son válidos;
// model.ErrConflicto si la sesión no ha terminado; model.ErrNoEncontrado.
// Existe para «feedback de sesión»: la calificación al cerrar el caso que se pidió en la
// reunión para validar el producto.
func (s *SesionService) Calificar(ctx context.Context, estudianteID, sesionID string, entrada dto.FeedbackDeSesion) (dto.FeedbackDeSesion, error) {
	if entrada.Calificacion < model.CalificacionMinima || entrada.Calificacion > model.CalificacionMaxima {
		return dto.FeedbackDeSesion{}, model.NuevoErrorDeValidacion("calificacion",
			fmt.Sprintf("debe ser un número entre %d y %d", model.CalificacionMinima, model.CalificacionMaxima))
	}
	comentario := strings.TrimSpace(entrada.Comentario)
	// utf8.RuneCountInString cuenta caracteres; len() contaría bytes, y una «ñ» ocupa dos.
	if utf8.RuneCountInString(comentario) > largoMaximoDelComentario {
		return dto.FeedbackDeSesion{}, model.NuevoErrorDeValidacion("comentario",
			fmt.Sprintf("no puede pasar de %d caracteres", largoMaximoDelComentario))
	}
	sesion, err := s.motor.sesionDelAlumno(ctx, sesionID, estudianteID)
	if err != nil {
		return dto.FeedbackDeSesion{}, err
	}
	if sesion.Estado != model.SesionFinalizada {
		return dto.FeedbackDeSesion{}, model.Conflicto("podrás calificar la misión cuando la termines")
	}

	// La hora sale del reloj del motor (el mismo que usa toda la sesión): inyectable en las simulaciones.
	feedback := model.FeedbackSesion{SesionID: sesion.ID, Calificacion: entrada.Calificacion, CreadoEn: s.motor.reloj()}
	if comentario != "" {
		feedback.Comentario = &comentario
	}
	guardado, err := s.sesiones.GuardarFeedback(ctx, feedback)
	if err != nil {
		return dto.FeedbackDeSesion{}, err
	}
	return dto.FeedbackDeSesion{Calificacion: guardado.Calificacion, Comentario: textoO(guardado.Comentario, "")}, nil
}

// correccion arma la retroalimentación de una parada ya respondida.
//
// Parámetros: ctx; sesion; parada.
// Devuelve la corrección. Quien llama ya comprobó que puede mostrarse.
func (s *SesionService) correccion(ctx context.Context, sesion model.Sesion, parada model.ParadaDeMision) (dto.Correccion, error) {
	historial, err := s.contenido.Historial(ctx, sesion.EstudianteID, sesion.ID)
	if err != nil {
		return dto.Correccion{}, err
	}
	for _, intento := range historial {
		if intento.Orden != parada.Orden {
			continue
		}
		// En una parada de refuerzo la pregunta sale del propio intento, no de una posición.
		parada = paradaDelIntento(parada, intento)
		resuelta, err := s.contenido.Resolucion(ctx, parada.PreguntaID)
		if err != nil {
			return dto.Correccion{}, err
		}
		return correccionDTO(intento, resuelta, parada), nil
	}
	return dto.Correccion{}, fmt.Errorf("la parada %d no tiene respuesta: %w", parada.Orden, model.ErrNoEncontrado)
}

// decisionDeLaParada busca en el plan la variante fijada para una posición.
//
// Parámetros: ctx; sesionID; posicionID. Devuelve la decisión de variante.
// Errores: model.ErrNoEncontrado si el plan no tiene esa posición.
func (s *SesionService) decisionDeLaParada(ctx context.Context, sesionID, posicionID string) (model.DecisionAdaptativa, error) {
	plan, err := s.decisiones.PlanDeSesion(ctx, sesionID)
	if err != nil {
		return model.DecisionAdaptativa{}, err
	}
	for _, decision := range plan {
		if decision.PosicionID != nil && *decision.PosicionID == posicionID && decision.VarianteElegidaID != nil {
			return decision, nil
		}
	}
	return model.DecisionAdaptativa{}, fmt.Errorf("el plan de la sesión no tiene esa parada: %w", model.ErrNoEncontrado)
}

// --- Funciones auxiliares sin estado ---

// rutaDeLaSesion arma la lista de paradas con su estado y dice cuál es la actual.
//
// Parámetros: paradas de la misión; intentos de la sesión; refuerzo, el plan de preguntas tipo
// examen (vacío si no hubo).
// Devuelve la ruta (cada parada respondida con su resultado; después, las de refuerzo si las hay) y
// el orden de la parada actual (0 si no queda ninguna).
func rutaDeLaSesion(paradas []model.ParadaDeMision, intentos []model.Intento, refuerzo []model.DecisionAdaptativa) ([]dto.ParadaDeRuta, int) {
	ruta := make([]dto.ParadaDeRuta, 0, len(paradas)+len(refuerzo))
	actual := 0
	for _, parada := range paradas {
		paso := dto.ParadaDeRuta{Orden: parada.Orden, Titulo: parada.Titulo, Tipo: model.ParadaCaso, Estado: paradaPendiente}
		intento, mostrado := intentoDePosicion(intentos, parada.PosicionID)
		switch {
		case mostrado && intento.EstaRespondido():
			paso.Estado = paradaRespondida
			// Una omisión no tiene resultado: se informa con su tipo de respuesta.
			paso.Resultado = puntero(textoO(intento.Resultado, intento.TipoRespuesta))
		case actual == 0:
			paso.Estado = paradaActual
			actual = parada.Orden
		}
		ruta = append(ruta, paso)
	}
	for i := range refuerzo {
		orden := len(paradas) + i + 1
		paso := dto.ParadaDeRuta{Orden: orden, Titulo: tituloDelRefuerzo, Tipo: model.ParadaRefuerzo, Estado: paradaPendiente}
		intento, mostrado := intentoDeRefuerzo(intentos, i+1)
		switch {
		case mostrado && intento.EstaRespondido():
			paso.Estado = paradaRespondida
			paso.Resultado = puntero(textoO(intento.Resultado, intento.TipoRespuesta))
		case actual == 0:
			paso.Estado = paradaActual
			actual = orden
		}
		ruta = append(ruta, paso)
	}
	return ruta, actual
}

// tituloDelRefuerzo es el título de las paradas de refuerzo en la ruta.
const tituloDelRefuerzo = "Refuerzo"

// esParadaDeRefuerzo dice si un número de parada corresponde a una pregunta del plan de refuerzo:
// las de refuerzo siguen a las de caso (la primera es la número len(paradas)+1).
func esParadaDeRefuerzo(totalDeCaso int, refuerzo []model.DecisionAdaptativa, orden int) bool {
	return orden > totalDeCaso && orden <= totalDeCaso+len(refuerzo)
}

// intentoDeRefuerzo busca el intento de una parada de refuerzo por su orden (1, 2…).
func intentoDeRefuerzo(intentos []model.Intento, ordenDeRefuerzo int) (model.Intento, bool) {
	for _, intento := range intentos {
		if intento.TipoParada == model.ParadaRefuerzo && intento.OrdenRefuerzo == ordenDeRefuerzo {
			return intento, true
		}
	}
	return model.Intento{}, false
}

// paradaDelIntento completa una parada con los datos de su intento. En una parada de refuerzo no
// hay posición de la misión: la pregunta y la competencia salen del propio intento (D-45).
func paradaDelIntento(parada model.ParadaDeMision, intento model.IntentoDelHistorial) model.ParadaDeMision {
	if intento.TipoParada != model.ParadaRefuerzo {
		return parada
	}
	return model.ParadaDeMision{
		Orden: intento.Orden, Titulo: tituloDelRefuerzo, PreguntaID: intento.PreguntaID,
		CompetenciaCodigo: textoO(intento.CompetenciaCodigo, ""), CompetenciaNombre: textoO(intento.CompetenciaNombre, ""),
	}
}

// respondidasSeguidas cuenta cuántas paradas, desde la primera y sin saltos, ya tienen respuesta.
// Las de refuerzo siguen a las de caso: solo se cuentan si todas las de caso se respondieron.
func respondidasSeguidas(paradas []model.ParadaDeMision, intentos []model.Intento) int {
	seguidas := 0
	for _, parada := range paradas {
		intento, mostrado := intentoDePosicion(intentos, parada.PosicionID)
		if !mostrado || !intento.EstaRespondido() {
			return seguidas
		}
		seguidas++
	}
	for orden := 1; ; orden++ {
		intento, mostrado := intentoDeRefuerzo(intentos, orden)
		if !mostrado || !intento.EstaRespondido() {
			return seguidas
		}
		seguidas++
	}
}

// paradaDeOrden busca una parada por su número.
func paradaDeOrden(paradas []model.ParadaDeMision, orden int) (model.ParadaDeMision, bool) {
	for _, parada := range paradas {
		if parada.Orden == orden {
			return parada, true
		}
	}
	return model.ParadaDeMision{}, false
}

// intentoDePosicion busca el intento de una posición entre los de la sesión.
func intentoDePosicion(intentos []model.Intento, posicionID string) (model.Intento, bool) {
	for _, intento := range intentos {
		if intento.PosicionID == posicionID {
			return intento, true
		}
	}
	return model.Intento{}, false
}

// varianteDelPlan devuelve la variante fijada para una posición ("" si no está).
func varianteDelPlan(plan []model.DecisionAdaptativa, posicionID string) string {
	for _, decision := range plan {
		if decision.PosicionID != nil && *decision.PosicionID == posicionID && decision.VarianteElegidaID != nil {
			return *decision.VarianteElegidaID
		}
	}
	return ""
}

// opcionesDTO convierte las opciones visibles. No hay forma de que incluyan es_correcta:
// model.OpcionVisible no tiene ese campo.
func opcionesDTO(opciones []model.OpcionVisible) []dto.Opcion {
	resultado := make([]dto.Opcion, 0, len(opciones))
	for _, opcion := range opciones {
		resultado = append(resultado, dto.Opcion{ID: opcion.ID, Orden: opcion.Orden, Texto: opcion.Texto})
	}
	return resultado
}

// eleccionDTO cuenta por qué el motor eligió la variante de una parada.
//
// Parámetro: decision, la fila de decision_adaptativa de esa posición.
func eleccionDTO(decision model.DecisionAdaptativa) dto.Eleccion {
	eleccion := dto.Eleccion{Motivo: decision.Motivo}
	if decision.ProbabilidadEstimada != nil {
		eleccion.Probabilidad = enPorcentaje(*decision.ProbabilidadEstimada)
	}
	// «candidatas» se guardó como JSON; al leerlo vuelve como una lista genérica ([]any).
	if candidatas, esLista := decision.Detalle["candidatas"].([]any); esLista {
		eleccion.HuboAlternativas = len(candidatas) > 1
	}
	return eleccion
}

// sumarAlResumen agrega un intento a las cuentas de la sesión.
func sumarAlResumen(resumen *dto.ResumenDeSesion, intento model.IntentoDelHistorial, estimado int) {
	resumen.Total++
	resumen.TiempoTotalS += intento.Segundos
	resumen.TiempoEstimadoS += estimado
	switch textoO(intento.Resultado, "") {
	case model.ResultadoCorrecta:
		resumen.Correctas++
	case model.ResultadoIncorrecta:
		resumen.Incorrectas++
	case model.ResultadoNoSe:
		resumen.NoSe++
	default:
		resumen.Omitidas++
	}
}

// cambiosPorCompetencia resume, para cada competencia evaluada en la sesión, su nivel antes
// del primer intento y después del último.
//
// Parámetros: historial de la sesión, en orden; paradas de la misión.
// Devuelve un cambio por competencia, en el orden en que aparecieron.
func cambiosPorCompetencia(historial []model.IntentoDelHistorial, paradas []model.ParadaDeMision) []dto.CambioDeCompetencia {
	indice := map[string]int{}
	cambios := []dto.CambioDeCompetencia{}
	for _, intento := range historial {
		parada, _ := paradaDeOrden(paradas, intento.Orden)
		parada = paradaDelIntento(parada, intento)
		cambio := cambioDTO(intento, parada)
		if cambio == nil {
			continue
		}
		if posicion, yaEsta := indice[parada.CompetenciaCodigo]; yaEsta {
			cambios[posicion].Despues = cambio.Despues // se conserva el «antes» del primero
			continue
		}
		indice[parada.CompetenciaCodigo] = len(cambios)
		cambios = append(cambios, *cambio)
	}
	return cambios
}

// paradaDeRefuerzo arma una parada de refuerzo: una pregunta tipo examen, sin paciente ni datos (D-45).
//
// Parámetros: ctx; sesion; orden, el número de parada (mayor que las de caso); paradas de caso;
// refuerzo, el plan; intentos de la sesión.
// Devuelve la parada, con su corrección si ya se respondió.
// Errores: model.ErrNoEncontrado si no llegó a mostrarse en una sesión terminada.
func (s *SesionService) paradaDeRefuerzo(ctx context.Context, sesion model.Sesion, orden int, paradas []model.ParadaDeMision, refuerzo []model.DecisionAdaptativa, intentos []model.Intento) (dto.Parada, error) {
	ordenDeRefuerzo := orden - len(paradas)
	planificada := refuerzo[ordenDeRefuerzo-1]
	preguntaID, _ := planificada.Detalle["pregunta_id"].(string)
	varianteID := *planificada.VarianteElegidaID

	intento, mostrado := intentoDeRefuerzo(intentos, ordenDeRefuerzo)
	if sesion.Estado == model.SesionEnCurso {
		var err error
		if intento, err = s.motor.MostrarRefuerzo(ctx, sesion, ordenDeRefuerzo, preguntaID, varianteID); err != nil {
			return dto.Parada{}, err
		}
	} else if !mostrado {
		return dto.Parada{}, fmt.Errorf("esta parada no llegó a mostrarse: %w", model.ErrNoEncontrado)
	}

	pregunta, err := s.contenido.Pregunta(ctx, varianteID)
	if err != nil {
		return dto.Parada{}, err
	}
	opciones, err := s.contenido.Opciones(ctx, pregunta.PreguntaID)
	if err != nil {
		return dto.Parada{}, err
	}
	origen, err := s.contenido.OrigenDePregunta(ctx, preguntaID)
	if err != nil {
		return dto.Parada{}, err
	}
	estudiante, err := s.estudiantes.Obtener(ctx, sesion.EstudianteID)
	if err != nil {
		return dto.Parada{}, err
	}
	respuesta := dto.Parada{
		SesionID:         sesion.ID,
		Orden:            orden,
		Total:            len(paradas) + len(refuerzo),
		Tipo:             model.ParadaRefuerzo,
		Origen:           textoDeOrigen(origen),
		ExplicarRefuerzo: !estudiante.RefuerzoExplicado,
		Titulo:           tituloDelRefuerzo,
		Enunciado:        pregunta.Enunciado,
		Paciente:         dto.Paciente{},
		Opciones:         opcionesDTO(opciones),
		Datos:            []dto.Dato{},
		Variante: dto.Variante{
			Nombre: pregunta.VarianteNombre, PideConfianza: pregunta.PideConfianza,
			PermiteNoSe: pregunta.PermiteNoSe && sesion.NoSeHabilitado, TiempoEstimadoS: pregunta.TiempoEstimadoS,
		},
		Eleccion:   dto.Eleccion{Motivo: planificada.Motivo},
		MostradaEn: intento.MostradoEn,
		Respondida: intento.EstaRespondido(),
	}
	if intento.EstaRespondido() {
		correccion, err := s.correccion(ctx, sesion, model.ParadaDeMision{Orden: orden, Titulo: tituloDelRefuerzo})
		if err != nil {
			return dto.Parada{}, err
		}
		respuesta.Correccion = &correccion
	}
	return respuesta, nil
}
