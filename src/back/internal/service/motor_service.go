// Paquete service: la lógica de negocio.
//
// Capa: servicio (≈ las clases @Service de Spring).
// Responsabilidad: decidir. Un servicio aplica las reglas del dominio, coordina varios
// repositorios y abre las transacciones. No sabe nada de HTTP (eso es del controller) ni
// escribe SQL (eso es del repository).
//
// Este archivo en concreto: MotorService, el tutor. Une las funciones puras de
// internal/motor con la base de datos. Cada método dice qué función del pseudocódigo
// (docs/motor_elo_pseudocodigo.pdf) implementa.
//
// Reparto del pseudocódigo:
//
//	internal/motor   PROBABILIDAD, PASO, ELEGIR-VARIANTE, ACTUALIZAR, ESTADO,
//	                 RECOMENDAR-MISIÓN            (las cuentas, sin base de datos)
//	MotorService     JUGAR-MISIÓN, REGISTRAR-DECISIÓN y la persistencia de las anteriores
//	front + API      TUTOR (el bucle «recomendar → menú → jugar») lo recorre el alumno
package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"oddysmedic/internal/model"
	"oddysmedic/internal/motor"
	"oddysmedic/internal/repository"
)

// Textos que acompañan a cada decisión. Van en segunda persona porque los lee el alumno.
const (
	motivoUnicaVariante    = "es la única versión autorizada de esta parada"
	motivoVarianteCercana  = "entre las %d versiones autorizadas, «%s» deja tu probabilidad de acierto más cerca del %d %%"
	motivoMisionCercana    = "es la más cercana a tu nivel"
	motivoMisionDeRefuerzo = "repetiste el error «%s» y esta misión refuerza esa competencia"
	// motivoDeDiagnostico es el porqué de la regla 0. No dice «examen» ni «evaluación»: el alumno
	// no debe sentir que lo están calificando (D-44).
	motivoDeDiagnostico      = "esta misión practica competencias en las que todavía no tenemos datos tuyos"
	motivoDeDiagnosticoCerca = "esta misión nos ayuda a conocer mejor tu nivel"
	// motivoDeRefuerzoExamen es el porqué de las preguntas tipo examen del final de una misión.
	motivoDeRefuerzoExamen = "fallaste preguntas de esta competencia en la misión y conviene repasarla"
	porcentaje             = 100
)

// MotorService es el tutor adaptativo con memoria.
type MotorService struct {
	transacciones repository.Transaccionador
	contenido     repository.MotorRepository
	competencias  repository.CompetenciaRepository
	decisiones    repository.DecisionRepository
	sesiones      repository.SesionRepository
	// reloj devuelve la hora actual. Es un campo (y no una llamada directa a time.Now) para
	// que las pruebas puedan fijar la hora.
	reloj func() time.Time
	// misionesDeDiagnostico: mientras el alumno lleve menos misiones completadas que esto, se
	// aplica la regla 0 (diagnóstico). 0 = desactivada (el valor por defecto de un servicio nuevo).
	misionesDeDiagnostico int
}

// ConDiagnostico activa la regla 0 durante las primeras misiones de un alumno.
//
// Parámetro: misiones, cuántas misiones completadas dura el diagnóstico (0 lo desactiva).
// Devuelve el mismo servicio, para encadenarlo al construirlo.
// Existe para que el valor venga de la configuración (DIAGNOSTICO_MISIONES) sin cambiar la firma
// del constructor: un servicio construido sin esta llamada no tiene diagnóstico.
func (s *MotorService) ConDiagnostico(misiones int) *MotorService {
	s.misionesDeDiagnostico = misiones
	return s
}

// NuevoMotorService construye el servicio del motor.
//
// Parámetros: los repositorios que usa y el reloj.
// Devuelve el servicio listo.
// Existe porque las dependencias se entregan por constructor: quien lo crea (cmd/api) decide
// qué implementación recibe, y una prueba puede pasar otra.
func NuevoMotorService(
	transacciones repository.Transaccionador,
	contenido repository.MotorRepository,
	competencias repository.CompetenciaRepository,
	decisiones repository.DecisionRepository,
	sesiones repository.SesionRepository,
	reloj func() time.Time,
) *MotorService {
	return &MotorService{
		transacciones: transacciones,
		contenido:     contenido,
		competencias:  competencias,
		decisiones:    decisiones,
		sesiones:      sesiones,
		reloj:         reloj,
	}
}

// IniciarMision implementa la primera mitad de JUGAR-MISIÓN(s, m):
//
//	CREAR-SESIÓN(s, m)
//	for each posición pos in POSICIONES(m) do            «se decide todo al inicio: misión estable»
//	    plan[pos] ← ELEGIR-VARIANTE(s, pos)
//
// Parámetros: ctx; estudianteID; misionID, la misión que el alumno eligió.
// Devuelve la sesión creada y su plan: una decisión de variante por posición, en orden.
// Errores: model.ErrNoEncontrado si la misión no existe; model.ErrConflicto si no está
// disponible o no tiene paradas.
// Existe para que la misión no cambie a mitad de camino: todas las variantes se fijan antes
// de mostrar la primera pregunta. Todo ocurre en una transacción: o hay sesión con plan
// completo, o no hay nada.
func (s *MotorService) IniciarMision(ctx context.Context, estudianteID, misionID string) (model.Sesion, []model.DecisionAdaptativa, error) {
	mision, err := s.contenido.Mision(ctx, misionID)
	if err != nil {
		return model.Sesion{}, nil, err
	}
	if !mision.Jugable || mision.EstadoEditorial == model.EditorialRetirado {
		return model.Sesion{}, nil, model.Conflicto("esta misión todavía no está disponible")
	}
	// Una misión oculta por la política de visibilidad no se puede empezar: no se ofrece.
	if !mision.Visible {
		return model.Sesion{}, nil, fmt.Errorf("la misión %s no se ofrece: %w", misionID, model.ErrNoEncontrado)
	}
	posiciones, err := s.contenido.PosicionesDeMision(ctx, misionID)
	if err != nil {
		return model.Sesion{}, nil, err
	}
	if len(posiciones) == 0 {
		return model.Sesion{}, nil, model.Conflicto("esta misión no tiene paradas")
	}
	proposito, err := s.propositoDeExposicion(ctx, estudianteID, mision)
	if err != nil {
		return model.Sesion{}, nil, err
	}

	var (
		sesion model.Sesion
		plan   []model.DecisionAdaptativa
	)
	err = s.transacciones.EnTransaccion(ctx, func(ctx context.Context) error {
		// CREAR-SESIÓN(s, m)
		creada, err := s.sesiones.Crear(ctx, model.Sesion{
			EstudianteID:        estudianteID,
			MisionID:            mision.ID,
			Modo:                model.ModoAprendizaje,
			PropositoExposicion: proposito,
			NoSeHabilitado:      true, // en modo Aprendizaje «No sé» siempre es una respuesta válida
			EsDemo:              mision.EsDemo,
			Inicio:              s.reloj(),
		})
		if err != nil {
			return err
		}
		sesion = creada

		// plan[pos] ← ELEGIR-VARIANTE(s, pos), para cada posición.
		plan = make([]model.DecisionAdaptativa, 0, len(posiciones))
		for _, posicion := range posiciones {
			decision, err := s.elegirVariante(ctx, sesion, posicion)
			if err != nil {
				return err
			}
			plan = append(plan, decision)
		}
		return s.vincularRecomendacion(ctx, estudianteID, sesion)
	})
	if err != nil {
		return model.Sesion{}, nil, fmt.Errorf("iniciar la misión: %w", err)
	}
	return sesion, plan, nil
}

// elegirVariante implementa ELEGIR-VARIANTE(s, pos) con su REGISTRAR-DECISIÓN:
//
//	c ← COMPETENCIA(PREGUNTA(pos))
//	for each variante v in PERMITIDAS(pos) do ...        (la cuenta está en motor.ElegirVariante)
//	REGISTRAR-DECISIÓN(s, pos, mejor, P de cada candidata)
//
// Parámetros: ctx; sesion, ya creada; posicion, con sus variantes permitidas.
// Devuelve la decisión registrada (tipo «Variante»).
// Errores: la posición no tiene variantes; fallo al leer el nivel o al registrar.
// Existe para dejar constancia, en decision_adaptativa, de qué variante se fijó y por qué.
func (s *MotorService) elegirVariante(ctx context.Context, sesion model.Sesion, posicion model.PosicionDeMision) (model.DecisionAdaptativa, error) {
	theta, err := s.thetaDe(ctx, sesion.EstudianteID, posicion.CompetenciaCodigo)
	if err != nil {
		return model.DecisionAdaptativa{}, err
	}

	candidatas := make([]motor.Candidata, 0, len(posicion.Variantes))
	for _, variante := range posicion.Variantes {
		candidatas = append(candidatas, motor.Candidata{
			ID:    variante.VarianteID,
			Nivel: motor.NivelVariante{Dificultad: variante.Dificultad, Respuestas: variante.Respuestas, Opciones: variante.Opciones},
		})
	}
	eleccion, err := motor.ElegirVariante(theta, candidatas)
	if err != nil {
		return model.DecisionAdaptativa{}, fmt.Errorf("posición %d: %w", posicion.Orden, err)
	}

	probabilidad := eleccion.Elegida.Probabilidad
	// REGISTRAR-DECISIÓN(s, pos, mejor, P de cada candidata)
	return s.decisiones.Registrar(ctx, model.DecisionAdaptativa{
		Fecha:                s.reloj(),
		EstudianteID:         sesion.EstudianteID,
		ReglaCodigo:          model.ReglaElegirVariante,
		MisionElegidaID:      sesion.MisionID,
		SesionDestinoID:      &sesion.ID,
		ProbabilidadEstimada: &probabilidad,
		Motivo:               motivoDeVariante(posicion, eleccion),
		EsDemo:               sesion.EsDemo,
		Tipo:                 model.DecisionVariante,
		PosicionID:           &posicion.ID,
		VarianteElegidaID:    &eleccion.Elegida.ID,
		Detalle: map[string]any{
			"posicion_orden":     posicion.Orden,
			"competencia_codigo": posicion.CompetenciaCodigo,
			"theta":              theta,
			"meta":               motor.Meta,
			"candidatas":         detalleDeCandidatas(posicion, eleccion),
		},
	})
}

// MostrarPosicion implementa la primera mitad de MOSTRAR-Y-ESPERAR(s, v): deja constancia de
// que una posición se le mostró al alumno.
//
// Parámetros: ctx; sesion; posicionID, preguntaID y varianteID, tomados del plan.
// Devuelve el intento de esa posición: «Pendiente» si es la primera vez, o el que ya existía.
// Errores: fallo de la base.
// Existe para registrar el momento exacto en que empezó a contar el tiempo de respuesta. El
// número de intento (n_intento) sale de cuántas veces había visto antes esa pregunta.
func (s *MotorService) MostrarPosicion(ctx context.Context, sesion model.Sesion, posicionID, preguntaID, varianteID string) (model.Intento, error) {
	previas, err := s.sesiones.ExposicionesPrevias(ctx, sesion.EstudianteID, preguntaID)
	if err != nil {
		return model.Intento{}, err
	}
	return s.sesiones.MostrarIntento(ctx, model.Intento{
		SesionID:   sesion.ID,
		PosicionID: posicionID,
		PreguntaID: preguntaID,
		VarianteID: varianteID,
		NIntento:   previas + 1,
		MostradoEn: s.reloj(),
	})
}

// MostrarRefuerzo es MostrarPosicion para una parada de REFUERZO (pregunta tipo examen, D-45).
//
// Parámetros: ctx; sesion; orden (1, 2…) dentro del refuerzo; preguntaID y varianteID, tomados del
// plan de refuerzo.
// Devuelve el intento de esa parada: «Pendiente» si es la primera vez, o el que ya existía.
func (s *MotorService) MostrarRefuerzo(ctx context.Context, sesion model.Sesion, orden int, preguntaID, varianteID string) (model.Intento, error) {
	previas, err := s.sesiones.ExposicionesPrevias(ctx, sesion.EstudianteID, preguntaID)
	if err != nil {
		return model.Intento{}, err
	}
	return s.sesiones.MostrarIntento(ctx, model.Intento{
		SesionID:      sesion.ID,
		TipoParada:    model.ParadaRefuerzo,
		OrdenRefuerzo: orden,
		PreguntaID:    preguntaID,
		VarianteID:    varianteID,
		NIntento:      previas + 1,
		MostradoEn:    s.reloj(),
	})
}

// RegistrarRespuesta implementa el cuerpo del segundo bucle de JUGAR-MISIÓN(s, m):
//
//	GUARDAR-INTENTO(s, pos, v, respuesta)                «INTENTO: solo se agrega»
//	ACTUALIZAR(s, v, respuesta)
//	...y, tras la última posición, CERRAR-SESIÓN(s, m)
//
// Parámetros: ctx; estudianteID, quien responde; respuesta, lo que envió.
// Devuelve el intento guardado, el cambio de nivel (si hubo evidencia) y si la sesión se cerró.
// Errores:
//   - model.ErrNoEncontrado: la sesión no existe o es de otro alumno.
//   - model.ErrConflicto: la sesión ya terminó, la parada no se mostró o ya se respondió.
//   - *model.ErrorDeValidacion: opción ajena a la pregunta, «No sé» no permitido, etc.
//
// Existe para que guardar la respuesta y aprender de ella sean un solo acto: van en la misma
// transacción, así nunca queda un intento sin su actualización, ni al revés.
func (s *MotorService) RegistrarRespuesta(ctx context.Context, estudianteID string, respuesta model.RespuestaDelAlumno) (model.ResultadoDeIntento, error) {
	var resultado model.ResultadoDeIntento

	err := s.transacciones.EnTransaccion(ctx, func(ctx context.Context) error {
		sesion, err := s.sesionDelAlumno(ctx, respuesta.SesionID, estudianteID)
		if err != nil {
			return err
		}
		if sesion.Estado != model.SesionEnCurso {
			return model.Conflicto("esta sesión ya terminó")
		}

		// Una parada de refuerzo (pregunta tipo examen) se busca por su orden; una de caso, por su posición.
		var intento model.Intento
		if respuesta.OrdenRefuerzo > 0 {
			intento, err = s.sesiones.IntentoDeRefuerzo(ctx, sesion.ID, respuesta.OrdenRefuerzo, true)
		} else {
			intento, err = s.sesiones.IntentoDePosicion(ctx, sesion.ID, respuesta.PosicionID, true)
		}
		if errors.Is(err, model.ErrNoEncontrado) {
			return model.Conflicto("esta parada todavía no se ha mostrado")
		}
		if err != nil {
			return err
		}
		if intento.EstaRespondido() {
			return model.Conflicto("esta parada ya tiene una respuesta registrada")
		}

		variante, err := s.contenido.Variante(ctx, intento.VarianteID, true)
		if err != nil {
			return err
		}
		respuestaDelMotor, err := s.calificar(ctx, sesion, variante, respuesta, &intento)
		if err != nil {
			return err
		}

		ahora := s.reloj()
		intento.RespondidoEn = &ahora
		intento.CambioRespuesta = respuesta.CambioRespuesta
		intento.AyudaRecibida = model.AyudaNinguna
		intento.TiempoInactivoS = acotarInactividad(respuesta.TiempoInactivoS, intento.MostradoEn, ahora)

		// ACTUALIZAR(s, v, respuesta)
		cambio, err := s.actualizar(ctx, estudianteID, variante, respuestaDelMotor)
		if err != nil {
			return err
		}
		if cambio != nil {
			intento.ProbabilidadEstimada = &cambio.Probabilidad
			intento.ThetaAntes = &cambio.Antes.Theta
			intento.ThetaDespues = &cambio.Despues.Theta
		}

		// GUARDAR-INTENTO(s, pos, v, respuesta)
		if err := s.sesiones.CompletarIntento(ctx, intento); err != nil {
			return err
		}

		finalizada, err := s.cerrarSiTermino(ctx, sesion, ahora)
		if err != nil {
			return err
		}
		resultado = model.ResultadoDeIntento{Intento: intento, Cambio: cambio, SesionFinalizada: finalizada}
		return nil
	})
	if err != nil {
		return model.ResultadoDeIntento{}, fmt.Errorf("registrar la respuesta: %w", err)
	}
	return resultado, nil
}

// calificar valida la respuesta del alumno, la traduce al lenguaje del motor y deja en el
// intento el tipo, la opción, el resultado y la confianza.
//
// Parámetros: ctx; sesion; variante que vio; respuesta enviada; intento, que se rellena.
// Devuelve la respuesta en términos del motor (correcta, incorrecta, «No sé» u omisión).
// Errores: *model.ErrorDeValidacion si la respuesta no es admisible.
// Existe para que el servidor sea quien califica: el navegador solo dice qué opción eligió y
// nunca recibe cuál era la correcta antes de responder (regla K18).
func (s *MotorService) calificar(ctx context.Context, sesion model.Sesion, variante model.VarianteDelMotor, respuesta model.RespuestaDelAlumno, intento *model.Intento) (motor.Respuesta, error) {
	confianza, err := normalizarConfianza(respuesta, variante)
	if err != nil {
		return 0, err
	}
	intento.TipoRespuesta = respuesta.TipoRespuesta
	intento.Confianza = confianza

	// Propio de Go: un `switch` no necesita `break`; cada `case` termina solo.
	switch respuesta.TipoRespuesta {
	case model.RespuestaOpcion:
		if respuesta.OpcionID == nil || *respuesta.OpcionID == "" {
			return 0, model.NuevoErrorDeValidacion("opcion_id", "elige una de las opciones de la pregunta")
		}
		esCorrecta, err := s.contenido.OpcionEsCorrecta(ctx, *respuesta.OpcionID, variante.PreguntaID)
		if errors.Is(err, model.ErrNoEncontrado) {
			return 0, model.NuevoErrorDeValidacion("opcion_id", "esa opción no pertenece a la pregunta de esta parada")
		}
		if err != nil {
			return 0, err
		}
		intento.OpcionID = respuesta.OpcionID
		if esCorrecta {
			intento.Resultado = puntero(model.ResultadoCorrecta)
			return motor.RespuestaCorrecta, nil
		}
		intento.Resultado = puntero(model.ResultadoIncorrecta)
		return motor.RespuestaIncorrecta, nil

	case model.RespuestaNoSe:
		// «No sé» exige permiso de la sesión Y de la variante (K18).
		if !sesion.NoSeHabilitado || !variante.PermiteNoSe {
			return 0, model.NuevoErrorDeValidacion("tipo_respuesta", "esta parada no admite responder «No sé»")
		}
		intento.Resultado = puntero(model.ResultadoNoSe)
		return motor.RespuestaNoSe, nil

	case model.RespuestaOmision:
		return motor.RespuestaOmision, nil // sin resultado: una omisión no se califica

	default:
		return 0, model.NuevoErrorDeValidacion("tipo_respuesta",
			fmt.Sprintf("debe ser «%s», «%s» u «%s»", model.RespuestaOpcion, model.RespuestaNoSe, model.RespuestaOmision))
	}
}

// actualizar implementa ACTUALIZAR(s, v, respuesta) contra la base de datos.
//
//	if respuesta = omisión then return
//	c ← COMPETENCIA(PREGUNTA(v))
//	...                                         (la cuenta está en motor.Actualizar)
//
// Parámetros: ctx; estudianteID; variante que vio (ya bloqueada); respuesta.
// Devuelve el antes y el después del nivel, o nil si no hubo evidencia.
// Errores: fallo al leer o guardar.
// Existe para guardar los dos lados del aprendizaje: θ[s, c] en estado_competencia y d[v],
// n[v] en variante. Las dos filas se leen bloqueadas (FOR UPDATE) porque se leen y luego se
// escriben: sin el bloqueo, dos respuestas simultáneas podrían pisarse.
func (s *MotorService) actualizar(ctx context.Context, estudianteID string, variante model.VarianteDelMotor, respuesta motor.Respuesta) (*model.CambioDeNivel, error) {
	if respuesta == motor.RespuestaOmision {
		return nil, nil // «no aporta evidencia»
	}
	competencia, err := s.contenido.CompetenciaPrincipal(ctx, variante.PreguntaID)
	if err != nil {
		return nil, err
	}
	if competencia == "" {
		// Sin competencia principal no hay θ[s, c] que mover. El importador avisa de estas
		// preguntas (regla K07); aquí simplemente no se aprende de ellas.
		return nil, nil
	}

	antes, err := s.competencias.Nivel(ctx, estudianteID, competencia, true)
	if err != nil {
		return nil, err
	}
	actualizacion := motor.Actualizar(
		motor.NivelAlumno{Theta: antes.Theta, Respuestas: antes.N},
		motor.NivelVariante{Dificultad: variante.Dificultad, Respuestas: variante.Respuestas, Opciones: variante.Opciones},
		respuesta,
	)

	despues := model.EstadoCompetencia{
		EstudianteID:      estudianteID,
		CompetenciaCodigo: competencia,
		Theta:             actualizacion.Alumno.Theta,
		N:                 actualizacion.Alumno.Respuestas,
		Estado:            motor.Estado(actualizacion.Alumno), // ESTADO(s, c)
		ActualizadoEn:     s.reloj(),
	}
	if err := s.competencias.Guardar(ctx, despues); err != nil {
		return nil, err
	}
	if err := s.contenido.GuardarCalibracion(ctx, variante.ID, actualizacion.Variante.Dificultad, actualizacion.Variante.Respuestas); err != nil {
		return nil, err
	}
	return &model.CambioDeNivel{Antes: antes, Despues: despues, Probabilidad: actualizacion.Probabilidad}, nil
}

// cerrarSiTermino implementa CERRAR-SESIÓN(s, m): cierra la sesión cuando todas sus paradas
// tienen respuesta, y decide si antes hay que agregar un REFUERZO tipo examen (D-45).
//
//  1. Mientras queden posiciones de caso sin responder, la sesión sigue.
//  2. Al responder la última posición de caso, si el alumno falló alguna pregunta, se planifica el
//     refuerzo (planificarRefuerzo): 1 o 2 preguntas tipo examen de la competencia que más falló. Si
//     se planificó, la sesión sigue; si no (acertó todo, o no hay preguntas de esa competencia),
//     se cierra.
//  3. Con un refuerzo planificado, la sesión se cierra al responder la última pregunta del refuerzo.
//
// Parámetros: ctx; sesion; ahora, la hora de cierre.
// Devuelve true si la sesión quedó finalizada.
// Errores: fallo de la base.
// Existe porque la regla K26 pide que «Finalizada» signifique que todos los puestos se
// presentaron y se resolvieron u omitieron; el refuerzo es un agregado al final.
func (s *MotorService) cerrarSiTermino(ctx context.Context, sesion model.Sesion, ahora time.Time) (bool, error) {
	posiciones, err := s.contenido.PosicionesDeMision(ctx, sesion.MisionID)
	if err != nil {
		return false, err
	}
	intentos, err := s.sesiones.IntentosDeSesion(ctx, sesion.ID)
	if err != nil {
		return false, err
	}
	casosRespondidos, refuerzoRespondidos := 0, 0
	for _, intento := range intentos {
		if !intento.EstaRespondido() {
			continue
		}
		if intento.TipoParada == model.ParadaRefuerzo {
			refuerzoRespondidos++
		} else {
			casosRespondidos++
		}
	}
	if casosRespondidos < len(posiciones) {
		return false, nil
	}

	plan, err := s.decisiones.RefuerzoDeSesion(ctx, sesion.ID)
	if err != nil {
		return false, err
	}
	if len(plan) == 0 {
		// Acaba de responderse la última parada de caso: ¿hace falta un refuerzo?
		if plan, err = s.planificarRefuerzo(ctx, sesion, intentos); err != nil {
			return false, err
		}
	}
	if len(plan) > 0 && refuerzoRespondidos < len(plan) {
		return false, nil // el refuerzo está planificado y aún no se responde entero
	}
	if err := s.sesiones.Finalizar(ctx, sesion.ID, ahora); err != nil {
		return false, err
	}
	return true, nil
}

// maximoDePreguntasDeRefuerzo es cuántas preguntas tipo examen se agregan como máximo.
const maximoDePreguntasDeRefuerzo = 2

// planificarRefuerzo decide si la misión que acaba de terminar necesita un refuerzo tipo examen y,
// si sí, deja registradas las preguntas elegidas (D-45).
//
//	si el alumno acertó todo           → no hay refuerzo
//	c ← la competencia en la que MÁS falló en esta misión       (desempate: código menor)
//	n ← min(2, cuántas veces falló en c)
//	preguntas ← hasta n preguntas tipo examen de la competencia c (primero las que menos vio)
//	si no hay ninguna                  → se omite el refuerzo
//
// Parámetros: ctx; sesion (con todas las paradas de caso ya respondidas); intentos de la sesión.
// Devuelve el plan (una decisión de tipo «Refuerzo» por pregunta) o una lista vacía si no hay refuerzo.
// Errores: fallo de la base.
// Falla = resultado «Incorrecta». Un «No sé» o una omisión no cuentan como fallo. Cada elección
// queda en decision_adaptativa con la regla MOT-0005, el orden y la competencia, para poder
// explicarle al alumno por qué vio esa pregunta.
func (s *MotorService) planificarRefuerzo(ctx context.Context, sesion model.Sesion, intentos []model.Intento) ([]model.DecisionAdaptativa, error) {
	fallos := map[string]int{}
	for _, intento := range intentos {
		if intento.TipoParada == model.ParadaRefuerzo || intento.Resultado == nil || *intento.Resultado != model.ResultadoIncorrecta {
			continue
		}
		competencia, err := s.contenido.CompetenciaPrincipal(ctx, intento.PreguntaID)
		if err != nil {
			return nil, err
		}
		if competencia != "" {
			fallos[competencia]++
		}
	}
	competencia, veces := "", 0
	for codigo, cuenta := range fallos {
		if cuenta > veces || (cuenta == veces && codigo < competencia) {
			competencia, veces = codigo, cuenta
		}
	}
	if competencia == "" {
		return nil, nil // acertó todo (o sus fallos no tienen competencia): sin refuerzo
	}

	preguntas, err := s.contenido.PreguntasDeExamen(ctx, competencia, sesion.EstudianteID, min(maximoDePreguntasDeRefuerzo, veces))
	if err != nil {
		return nil, err
	}
	plan := make([]model.DecisionAdaptativa, 0, len(preguntas))
	for i, pregunta := range preguntas {
		decision, err := s.decisiones.Registrar(ctx, model.DecisionAdaptativa{
			Fecha:             s.reloj(),
			EstudianteID:      sesion.EstudianteID,
			ReglaCodigo:       model.ReglaRefuerzoExamen,
			MisionElegidaID:   sesion.MisionID,
			SesionDestinoID:   &sesion.ID,
			Motivo:            motivoDeRefuerzoExamen,
			EsDemo:            sesion.EsDemo,
			Tipo:              model.DecisionRefuerzo,
			VarianteElegidaID: puntero(pregunta.VarianteID),
			Detalle: map[string]any{
				"orden":              i + 1,
				"pregunta_id":        pregunta.PreguntaID,
				"pregunta_codigo":    pregunta.Codigo,
				"competencia_codigo": competencia,
				"fallos":             veces,
			},
		})
		if err != nil {
			return nil, fmt.Errorf("registrar el refuerzo tipo examen: %w", err)
		}
		plan = append(plan, decision)
	}
	return plan, nil
}

// RecomendarMision implementa RECOMENDAR-MISIÓN(s) con su REGISTRAR-DECISIÓN.
//
//	regla 1: error repetido ≥ 2 veces  → MISIÓN-DE-REFUERZO(COMPETENCIA(e))
//	regla 2: la misión de menor distancia promedio a la meta
//	REGISTRAR-DECISIÓN(s, mejor, dist)
//
// Parámetros: ctx; estudianteID.
// Devuelve la decisión (tipo «Misión») con la misión sugerida, el motivo y la probabilidad.
// Errores: model.ErrNoEncontrado si no hay ninguna misión habilitada (regla K23: se informa
// de la falta de contenido, no se inventa nada).
// Existe para la adaptación entre misiones. No registra una decisión nueva en cada llamada:
// mientras el alumno no termine otra sesión, la evidencia es la misma y se devuelve la
// recomendación que ya estaba registrada.
func (s *MotorService) RecomendarMision(ctx context.Context, estudianteID string) (model.DecisionAdaptativa, error) {
	origen, err := s.sesiones.UltimaFinalizada(ctx, estudianteID)
	if err != nil {
		return model.DecisionAdaptativa{}, err
	}
	vigente, err := s.decisiones.RecomendacionVigente(ctx, estudianteID)
	if err != nil {
		return model.DecisionAdaptativa{}, err
	}
	if vigente != nil && mismaSesion(vigente.SesionOrigenID, origen) {
		return *vigente, nil
	}

	niveles, err := s.nivelesPorCompetencia(ctx, estudianteID)
	if err != nil {
		return model.DecisionAdaptativa{}, err
	}
	errores, err := s.contenido.ErroresDelAlumno(ctx, estudianteID)
	if err != nil {
		return model.DecisionAdaptativa{}, err
	}
	misiones, err := s.contenido.MisionesHabilitadas(ctx, estudianteID)
	if err != nil {
		return model.DecisionAdaptativa{}, err
	}
	// D-43: una misión que continúa una historia solo se recomienda si el alumno ya completó una
	// anterior del mismo caso; si no, mostraría datos posteriores al diagnóstico (un spoiler).
	habilitadas, esRepeticion := sinCompletar(sinContinuacionesPrematuras(misiones))

	var decision model.DecisionAdaptativa
	if completadas := contarCompletadas(misiones); s.enDiagnostico(completadas) {
		// Regla 0 (D-44): las primeras misiones sirven para conocer el nivel del alumno.
		evidencia, err := s.evidenciaPorCompetencia(ctx, estudianteID)
		if err != nil {
			return model.DecisionAdaptativa{}, err
		}
		diagnostico, err := motor.RecomendarDiagnostico(niveles, evidencia, misionesParaElMotor(habilitadas))
		if errors.Is(err, motor.ErrSinMisiones) {
			return model.DecisionAdaptativa{}, fmt.Errorf("no hay misiones disponibles para recomendar: %w", model.ErrNoEncontrado)
		}
		if err != nil {
			return model.DecisionAdaptativa{}, err
		}
		decision = decisionDeDiagnostico(estudianteID, origen, diagnostico, completadas, s.misionesDeDiagnostico, esRepeticion)
	} else {
		recomendacion, err := motor.RecomendarMision(niveles, erroresParaElMotor(errores), misionesParaElMotor(habilitadas))
		if errors.Is(err, motor.ErrSinMisiones) {
			return model.DecisionAdaptativa{}, fmt.Errorf("no hay misiones disponibles para recomendar: %w", model.ErrNoEncontrado)
		}
		if err != nil {
			return model.DecisionAdaptativa{}, err
		}
		decision = decisionDeRecomendacion(estudianteID, origen, recomendacion, errores, esRepeticion)
	}
	decision.EsDemo = esDemo(misiones, decision.MisionElegidaID)
	decision.Fecha = s.reloj()
	// REGISTRAR-DECISIÓN(s, mejor, dist)
	registrada, err := s.decisiones.Registrar(ctx, decision)
	if err != nil {
		return model.DecisionAdaptativa{}, fmt.Errorf("recomendar misión: %w", err)
	}
	return registrada, nil
}

// enDiagnostico dice si un alumno con ese número de misiones completadas sigue en el diagnóstico.
func (s *MotorService) enDiagnostico(completadas int) bool {
	return s.misionesDeDiagnostico > 0 && completadas < s.misionesDeDiagnostico
}

// EtapaDeDiagnostico dice en qué misión del diagnóstico va un alumno.
//
// Parámetros: ctx; estudianteID.
// Devuelve la misión en curso (completadas + 1), el total de misiones del diagnóstico y true si el
// alumno todavía está en esa etapa; (0, 0, false) si ya la terminó o el diagnóstico está desactivado.
// Errores: fallo de la base.
// Existe para el indicador discreto «Conociendo tu nivel · misión 2 de 5» del inicio y de la misión.
func (s *MotorService) EtapaDeDiagnostico(ctx context.Context, estudianteID string) (actual, total int, enEtapa bool, err error) {
	if s.misionesDeDiagnostico <= 0 {
		return 0, 0, false, nil
	}
	completadas, err := s.contenido.MisionesCompletadas(ctx, estudianteID)
	if err != nil {
		return 0, 0, false, err
	}
	if !s.enDiagnostico(completadas) {
		return 0, 0, false, nil
	}
	return completadas + 1, s.misionesDeDiagnostico, true, nil
}

// evidenciaPorCompetencia devuelve n[s, c] de cada competencia en la que el alumno ya respondió.
func (s *MotorService) evidenciaPorCompetencia(ctx context.Context, estudianteID string) (map[string]int, error) {
	estados, err := s.competencias.ListarDeEstudiante(ctx, estudianteID)
	if err != nil {
		return nil, err
	}
	evidencia := make(map[string]int, len(estados))
	for _, estado := range estados {
		evidencia[estado.CompetenciaCodigo] = estado.N
	}
	return evidencia, nil
}

// contarCompletadas cuenta las misiones que el alumno ya completó (de las habilitadas).
func contarCompletadas(misiones []model.MisionHabilitada) int {
	completadas := 0
	for _, mision := range misiones {
		if mision.Completada {
			completadas++
		}
	}
	return completadas
}

// EstadosDelAlumno devuelve θ, n y ESTADO(s, c) de cada competencia en la que el alumno tiene
// registro.
//
// Parámetros: ctx; estudianteID. Devuelve los niveles guardados.
// Errores: fallo de la base.
// Existe para el último paso de JUGAR-MISIÓN («for each competencia c evaluada en m do
// MOSTRAR(ESTADO(s, c))») y para la pantalla de progreso.
func (s *MotorService) EstadosDelAlumno(ctx context.Context, estudianteID string) ([]model.EstadoCompetencia, error) {
	return s.competencias.ListarDeEstudiante(ctx, estudianteID)
}

// sesionDelAlumno carga una sesión y comprueba que pertenece al alumno que la pide.
//
// Parámetros: ctx; sesionID; estudianteID.
// Devuelve la sesión.
// Errores: model.ErrNoEncontrado si no existe O si es de otro alumno. Se responde lo mismo en
// los dos casos a propósito: así nadie puede averiguar si un id de sesión ajeno existe.
// Existe porque toda operación sobre una sesión empieza por esta comprobación.
func (s *MotorService) sesionDelAlumno(ctx context.Context, sesionID, estudianteID string) (model.Sesion, error) {
	sesion, err := s.sesiones.Obtener(ctx, sesionID)
	if err != nil {
		return model.Sesion{}, err
	}
	if sesion.EstudianteID != estudianteID {
		return model.Sesion{}, model.ErrNoEncontrado
	}
	return sesion, nil
}

// thetaDe devuelve θ[s, c] de un alumno, o el valor inicial si la competencia está vacía.
//
// Parámetros: ctx; estudianteID; competencia, el código (puede venir vacío).
// Devuelve θ. Errores: fallo de la base.
// Existe porque una pregunta sin competencia principal se trata como «alumno nuevo».
func (s *MotorService) thetaDe(ctx context.Context, estudianteID, competencia string) (float64, error) {
	if competencia == "" {
		return motor.ThetaInicial, nil
	}
	nivel, err := s.competencias.Nivel(ctx, estudianteID, competencia, false)
	if err != nil {
		return 0, err
	}
	return nivel.Theta, nil
}

// nivelesPorCompetencia arma el mapa θ[s, c] de un alumno.
//
// Parámetros: ctx; estudianteID. Devuelve código de competencia → θ.
// Errores: fallo de la base.
// Existe porque RECOMENDAR-MISIÓN consulta θ de muchas competencias a la vez.
func (s *MotorService) nivelesPorCompetencia(ctx context.Context, estudianteID string) (map[string]float64, error) {
	estados, err := s.competencias.ListarDeEstudiante(ctx, estudianteID)
	if err != nil {
		return nil, err
	}
	niveles := make(map[string]float64, len(estados))
	for _, estado := range estados {
		niveles[estado.CompetenciaCodigo] = estado.Theta
	}
	return niveles, nil
}

// propositoDeExposicion clasifica la sesión que está por empezar.
//
// Parámetros: ctx; estudianteID; mision.
// Devuelve el código de catálogo del propósito, o nil si el catálogo no lo tiene.
// Errores: fallo de la base.
// Existe para la memoria de exposición (Acuerdos §28): distinguir la primera vez de una
// repetición (misma misión) y de una reutilización (mismo paciente, otra misión). Nunca
// marca «Transferencia»: eso exige otro caso y revisión humana (regla K22).
func (s *MotorService) propositoDeExposicion(ctx context.Context, estudianteID string, mision model.MisionBasica) (*string, error) {
	delCaso, deLaMision, err := s.sesiones.SesionesPreviasDelCaso(ctx, estudianteID, mision.CasoCodigo, mision.Codigo)
	if err != nil {
		return nil, err
	}
	etiqueta := model.PropositoPrimeraExposicion
	switch {
	case deLaMision > 0:
		etiqueta = model.PropositoRepeticion
	case delCaso > 0:
		etiqueta = model.PropositoReutilizacion
	}
	return s.contenido.CodigoDeCatalogo(ctx, model.GrupoPropositoExposicion, etiqueta)
}

// vincularRecomendacion anota, si corresponde, que la sesión nueva sigue una recomendación.
//
// Parámetros: ctx; estudianteID; sesion, la recién creada.
// Devuelve nil (también si no había recomendación o el alumno eligió otra misión).
// Errores: fallo de la base.
// Existe para completar decision_adaptativa.sesion_destino_id: es lo que permite saber si el
// alumno aceptó la sugerencia («el alumno puede aceptarla o elegir otra»).
func (s *MotorService) vincularRecomendacion(ctx context.Context, estudianteID string, sesion model.Sesion) error {
	vigente, err := s.decisiones.RecomendacionVigente(ctx, estudianteID)
	if err != nil {
		return err
	}
	if vigente == nil || vigente.MisionElegidaID != sesion.MisionID {
		return nil
	}
	return s.decisiones.VincularDestino(ctx, vigente.ID, sesion.ID)
}

// --- Funciones auxiliares sin estado (no usan el servicio) ---

// normalizarConfianza decide qué confianza se guarda en el intento.
//
// Parámetros: respuesta enviada; variante que vio.
// Devuelve «No recogida» cuando no corresponde pedirla (la variante no la pide, o la
// respuesta no fue una opción), o el valor enviado si es válido.
// Errores: *model.ErrorDeValidacion si el valor no es Poco, Algo ni Mucho.
// Existe por la regla K19: la seguridad es «No recogida» si no se pidió.
func normalizarConfianza(respuesta model.RespuestaDelAlumno, variante model.VarianteDelMotor) (string, error) {
	seRecoge := variante.PideConfianza && respuesta.TipoRespuesta == model.RespuestaOpcion
	if !seRecoge || respuesta.Confianza == "" || respuesta.Confianza == model.ConfianzaNoRecogida {
		return model.ConfianzaNoRecogida, nil
	}
	switch respuesta.Confianza {
	case model.ConfianzaPoco, model.ConfianzaAlgo, model.ConfianzaMucho:
		return respuesta.Confianza, nil
	}
	return "", model.NuevoErrorDeValidacion("confianza",
		fmt.Sprintf("debe ser «%s», «%s» o «%s»", model.ConfianzaPoco, model.ConfianzaAlgo, model.ConfianzaMucho))
}

// acotarInactividad ajusta el tiempo inactivo para que no supere al tiempo de respuesta.
//
// Parámetros: inactivo, los segundos que informó el navegador (puede faltar); mostrado y
// respondido, las dos marcas de tiempo del intento.
// Devuelve el valor a guardar, entre 0 y el tiempo de respuesta, o nil si no se informó.
// Existe por la regla K17. El dato viene del reloj del navegador, que puede ir desfasado;
// se acota en vez de rechazar la respuesta entera por un dato de telemetría.
func acotarInactividad(inactivo *int, mostrado, respondido time.Time) *int {
	if inactivo == nil {
		return nil
	}
	maximo := int(respondido.Sub(mostrado).Seconds())
	valor := max(0, min(*inactivo, maximo))
	return &valor
}

// motivoDeVariante redacta el porqué de la variante elegida.
//
// Parámetros: posicion, con sus variantes; eleccion, el resultado del motor.
// Devuelve una frase en minúscula, lista para ir detrás de «porque…».
// Existe por el principio del producto «la adaptación se puede explicar».
func motivoDeVariante(posicion model.PosicionDeMision, eleccion motor.EleccionDeVariante) string {
	if len(posicion.Variantes) == 1 {
		return motivoUnicaVariante
	}
	return fmt.Sprintf(motivoVarianteCercana,
		len(posicion.Variantes), nombreDeVariante(posicion, eleccion.Elegida.ID), int(motor.Meta*porcentaje))
}

// nombreDeVariante busca el nombre (Estándar, Guiada) de una variante dentro de su posición.
//
// Parámetros: posicion; varianteID. Devuelve el nombre, o "" si no está.
func nombreDeVariante(posicion model.PosicionDeMision, varianteID string) string {
	for _, variante := range posicion.Variantes {
		if variante.VarianteID == varianteID {
			return variante.Nombre
		}
	}
	return ""
}

// detalleDeCandidatas arma la lista «P de cada candidata» que se guarda con la decisión.
//
// Parámetros: posicion; eleccion. Devuelve una entrada por variante permitida.
// Existe para poder auditar después por qué ganó una variante y no otra.
func detalleDeCandidatas(posicion model.PosicionDeMision, eleccion motor.EleccionDeVariante) []map[string]any {
	detalle := make([]map[string]any, 0, len(eleccion.Evaluadas))
	for indice, evaluada := range eleccion.Evaluadas {
		variante := posicion.Variantes[indice] // mismo orden: Evaluadas conserva el de entrada
		detalle = append(detalle, map[string]any{
			"variante_id":  evaluada.ID,
			"nombre":       variante.Nombre,
			"por_defecto":  variante.PorDefecto,
			"dificultad":   variante.Dificultad,
			"opciones":     variante.Opciones,
			"probabilidad": evaluada.Probabilidad,
			"distancia":    evaluada.Distancia,
			"elegida":      evaluada.ID == eleccion.Elegida.ID,
		})
	}
	return detalle
}

// sinContinuacionesPrematuras quita de la lista de misiones habilitadas las que CONTINÚAN la
// historia de un caso cuando el alumno todavía no completó ninguna misión anterior de ese caso.
//
// Parámetro: misiones, las habilitadas. Devuelve las que sí se pueden recomendar, en el mismo orden.
// Regla D-43. Una misión continúa una historia si antes hay otra misión del MISMO caso: su
// `orden_inicio` es menor (el tramo empieza antes en el orden clínico del caso) o, a igual
// orden_inicio, su `nivel_progresion` es menor. Una continuación muestra datos posteriores al
// diagnóstico del caso, así que sin haber jugado el comienzo sería un spoiler.
// Esta es la ÚNICA función que aplica la regla: sirve a la regla 0 (diagnóstico), a la 1
// (refuerzo) y a la 2 (META), porque las tres parten de esta misma lista. Quita solo de lo
// que se RECOMIENDA: en explorar las continuaciones siguen visibles y se pueden empezar.
func sinContinuacionesPrematuras(misiones []model.MisionHabilitada) []model.MisionHabilitada {
	permitidas := make([]model.MisionHabilitada, 0, len(misiones))
	for _, mision := range misiones {
		if mision.Continuacion && !mision.AnteriorCompletada {
			continue
		}
		permitidas = append(permitidas, mision)
	}
	return permitidas
}

// sinCompletar aplica la interpretación de HABILITADAS() de la decisión D-13: se prefieren
// las misiones que el alumno aún no completó.
//
// Parámetro: misiones, todas las habilitadas.
// Devuelve las que faltan por completar y false; o, si ya las completó todas, la lista
// entera y true (toca repetir).
// Existe para que el motor no recomiende una y otra vez la misma misión.
func sinCompletar(misiones []model.MisionHabilitada) ([]model.MisionHabilitada, bool) {
	var pendientes []model.MisionHabilitada
	for _, mision := range misiones {
		if !mision.Completada {
			pendientes = append(pendientes, mision)
		}
	}
	if len(pendientes) == 0 {
		return misiones, len(misiones) > 0
	}
	return pendientes, false
}

// misionesParaElMotor traduce las misiones leídas de la base a las estructuras del motor.
//
// Parámetro: misiones habilitadas. Devuelve las mismas, en el mismo orden, sin datos de más.
// Existe porque el paquete motor no conoce el paquete model: solo recibe números.
func misionesParaElMotor(misiones []model.MisionHabilitada) []motor.MisionCandidata {
	candidatas := make([]motor.MisionCandidata, 0, len(misiones))
	for _, mision := range misiones {
		candidata := motor.MisionCandidata{ID: mision.ID}
		for _, posicion := range mision.Posiciones {
			variantes := make([]motor.NivelVariante, 0, len(posicion.Variantes))
			for _, variante := range posicion.Variantes {
				variantes = append(variantes, motor.NivelVariante{
					Dificultad: variante.Dificultad, Respuestas: variante.Respuestas, Opciones: variante.Opciones,
				})
			}
			candidata.Posiciones = append(candidata.Posiciones, motor.PosicionCandidata{
				CompetenciaCodigo: posicion.CompetenciaCodigo, Variantes: variantes,
			})
		}
		candidatas = append(candidatas, candidata)
	}
	return candidatas
}

// erroresParaElMotor traduce los errores del alumno a la estructura del motor.
//
// Parámetro: errores, ya ordenados por el repositorio. Devuelve los mismos, en el mismo orden.
func erroresParaElMotor(errores []model.ErrorDelAlumno) []motor.ErrorCometido {
	cometidos := make([]motor.ErrorCometido, 0, len(errores))
	for _, cometido := range errores {
		cometidos = append(cometidos, motor.ErrorCometido{
			Codigo: cometido.Codigo, Veces: cometido.Veces, CompetenciaCodigo: cometido.CompetenciaCodigo,
		})
	}
	return cometidos
}

// decisionDeRecomendacion convierte el resultado del motor en la fila que se va a registrar.
//
// Parámetros: estudianteID; origen, la última sesión terminada (puede ser nil); recomendacion
// del motor; errores del alumno, para poner el título del error en el motivo; esRepeticion,
// si ya no quedaban misiones sin completar.
// Devuelve la decisión de tipo «Misión», aún sin id.
// Existe para separar «qué decidió el motor» de «cómo se cuenta y se guarda».
func decisionDeRecomendacion(estudianteID string, origen *model.Sesion, recomendacion motor.Recomendacion, errores []model.ErrorDelAlumno, esRepeticion bool) model.DecisionAdaptativa {
	probabilidad := recomendacion.Probabilidad
	decision := model.DecisionAdaptativa{
		EstudianteID:         estudianteID,
		MisionElegidaID:      recomendacion.MisionID,
		ProbabilidadEstimada: &probabilidad,
		Tipo:                 model.DecisionMision,
		ReglaCodigo:          model.ReglaCercanaALaMeta,
		Motivo:               motivoMisionCercana,
		Detalle: map[string]any{
			"regla":         int(recomendacion.Regla),
			"motivo_motor":  recomendacion.Motivo, // el texto literal del pseudocódigo
			"distancia":     recomendacion.Distancia,
			"meta":          motor.Meta,
			"es_repeticion": esRepeticion,
			"evaluadas":     detalleDeMisiones(recomendacion.Evaluadas),
		},
	}
	if origen != nil {
		decision.SesionOrigenID = &origen.ID
	}
	if recomendacion.Regla == motor.ReglaErrorRepetido {
		titulo := tituloDelError(errores, recomendacion.ErrorCodigo)
		decision.ReglaCodigo = model.ReglaErrorRepetido
		decision.Motivo = fmt.Sprintf(motivoMisionDeRefuerzo, titulo)
		decision.Detalle["error_codigo"] = recomendacion.ErrorCodigo
		decision.Detalle["error_titulo"] = titulo
		decision.Detalle["competencia_codigo"] = recomendacion.CompetenciaCodigo
	}
	return decision
}

// decisionDeDiagnostico convierte la recomendación de la regla 0 en la fila que se va a registrar.
//
// Parámetros: estudianteID; origen, la última sesión terminada (nil si es la primera); diagnostico,
// lo que eligió el motor; completadas y total, para dejar constancia de en qué punto del diagnóstico
// estaba el alumno; esRepeticion, si ya no quedaban misiones sin completar.
// Devuelve la decisión de tipo «Misión» con la regla MOT-0004, aún sin id.
func decisionDeDiagnostico(estudianteID string, origen *model.Sesion, diagnostico motor.RecomendacionDeDiagnostico, completadas, total int, esRepeticion bool) model.DecisionAdaptativa {
	probabilidad := diagnostico.Probabilidad
	motivo := motivoDeDiagnosticoCerca
	if diagnostico.CompetenciasNuevas > 0 {
		motivo = motivoDeDiagnostico
	}
	decision := model.DecisionAdaptativa{
		EstudianteID:         estudianteID,
		MisionElegidaID:      diagnostico.MisionID,
		ProbabilidadEstimada: &probabilidad,
		Tipo:                 model.DecisionMision,
		ReglaCodigo:          model.ReglaDiagnostico,
		Motivo:               motivo,
		Detalle: map[string]any{
			"regla":                 0,
			"competencias_nuevas":   diagnostico.CompetenciasNuevas,
			"distancia":             diagnostico.Distancia,
			"probabilidad_objetivo": motor.ProbabilidadDeMaximaInformacion,
			"misiones_completadas":  completadas,
			"misiones_diagnostico":  total,
			"es_repeticion":         esRepeticion,
		},
	}
	if origen != nil {
		decision.SesionOrigenID = &origen.ID
	}
	return decision
}

// detalleDeMisiones arma la lista de misiones comparadas, con su distancia a la meta.
//
// Parámetro: evaluadas por el motor. Devuelve una entrada por misión.
func detalleDeMisiones(evaluadas []motor.MisionEvaluada) []map[string]any {
	detalle := make([]map[string]any, 0, len(evaluadas))
	for _, evaluada := range evaluadas {
		detalle = append(detalle, map[string]any{
			"mision_id": evaluada.ID, "distancia": evaluada.Distancia, "probabilidad": evaluada.Probabilidad,
		})
	}
	return detalle
}

// tituloDelError busca el título legible de un error por su código.
//
// Parámetros: errores del alumno; codigo buscado. Devuelve el título, o el propio código si
// no aparece en la lista.
func tituloDelError(errores []model.ErrorDelAlumno, codigo string) string {
	for _, cometido := range errores {
		if cometido.Codigo == codigo {
			return cometido.Titulo
		}
	}
	return codigo
}

// esDemo dice si la misión recomendada es contenido de demostración.
//
// Parámetros: misiones habilitadas; misionID elegida. Devuelve la marca es_demo de esa misión.
// Existe para que la decisión herede la marca: lo de demostración no entra en la analítica
// de producción (regla K20).
func esDemo(misiones []model.MisionHabilitada, misionID string) bool {
	for _, mision := range misiones {
		if mision.ID == misionID {
			return mision.EsDemo
		}
	}
	return false
}

// mismaSesion dice si una recomendación ya registrada se hizo con la misma evidencia que hay
// ahora, es decir, tras la misma «última sesión terminada».
//
// Parámetros: origenRegistrado, el sesion_origen_id de la recomendación; origenActual, la
// última sesión terminada del alumno (nil si no tiene).
// Devuelve true si coinciden (también cuando ninguna de las dos existe).
func mismaSesion(origenRegistrado *string, origenActual *model.Sesion) bool {
	if origenRegistrado == nil || origenActual == nil {
		return origenRegistrado == nil && origenActual == nil
	}
	return *origenRegistrado == origenActual.ID
}

// puntero devuelve la dirección de una copia del valor recibido.
//
// Parámetro: valor de cualquier tipo. Devuelve un puntero a él.
// Existe porque en Go no se puede escribir `&"texto"`: hace falta una variable intermedia.
//
// Propio de Go: `[T any]` es un genérico (≈ <T> de Java).
func puntero[T any](valor T) *T {
	return &valor
}
