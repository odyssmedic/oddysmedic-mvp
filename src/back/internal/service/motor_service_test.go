// Pruebas de MotorService contra una base PostgreSQL real.
//
// Capa: servicio.
// Qué comprueban: que el tutor persiste lo que el pseudocódigo dice (θ, d, n, intentos,
// sesión) y que cada elección de variante y cada recomendación queda en decision_adaptativa
// con su motivo. Usan el contenido mínimo de internal/pruebas; los números esperados están
// calculados a mano en los comentarios, igual que en las pruebas de internal/motor.
package service_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

const tolerancia = 1e-9

// casi compara dos decimales dentro de la tolerancia.
func casi(a, b float64) bool {
	return math.Abs(a-b) <= tolerancia
}

// entorno reúne lo que una prueba del motor necesita.
type entorno struct {
	base      *pruebas.Base
	motor     *service.MotorService
	contenido *repository.MotorPG
	sesiones  *repository.SesionPG
}

// nuevoEntorno prepara una base con el contenido mínimo y un MotorService conectado a ella.
// El reloj es de mentira y avanza 30 segundos en cada consulta: así los tiempos de respuesta
// son siempre los mismos y las pruebas no dependen de la hora real.
func nuevoEntorno(t *testing.T) *entorno {
	t.Helper()
	base := pruebas.NuevaBase(t)
	pruebas.SembrarContenidoMinimo(t, base)

	instante := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	reloj := func() time.Time {
		instante = instante.Add(30 * time.Second)
		return instante
	}

	contenido := repository.NuevoMotorPG(base.BD, repository.PoliticaDeVisibilidad{})
	sesiones := repository.NuevoSesionPG(base.BD)
	motor := service.NuevoMotorService(base.BD, contenido, repository.NuevoCompetenciaPG(base.BD),
		repository.NuevoDecisionPG(base.BD), sesiones, reloj)
	return &entorno{base: base, motor: motor, contenido: contenido, sesiones: sesiones}
}

// mostrar hace de «el servidor envió la parada»: registra la posición como mostrada.
func (e *entorno) mostrar(t *testing.T, sesion model.Sesion, decision model.DecisionAdaptativa) {
	t.Helper()
	ctx := context.Background()
	posiciones, err := e.contenido.PosicionesDeMision(ctx, sesion.MisionID)
	if err != nil {
		t.Fatalf("leer posiciones: %v", err)
	}
	for _, posicion := range posiciones {
		if posicion.ID == *decision.PosicionID {
			if _, err := e.motor.MostrarPosicion(ctx, sesion, posicion.ID, posicion.PreguntaID, *decision.VarianteElegidaID); err != nil {
				t.Fatalf("mostrar posición %d: %v", posicion.Orden, err)
			}
			return
		}
	}
	t.Fatalf("la posición %s del plan no pertenece a la misión", *decision.PosicionID)
}

// responder envía una opción para una posición ya mostrada.
func (e *entorno) responder(t *testing.T, sesion model.Sesion, posicionID, opcionID string) model.ResultadoDeIntento {
	t.Helper()
	resultado, err := e.motor.RegistrarRespuesta(context.Background(), sesion.EstudianteID, model.RespuestaDelAlumno{
		SesionID: sesion.ID, PosicionID: posicionID, TipoRespuesta: model.RespuestaOpcion, OpcionID: &opcionID,
		Confianza: model.ConfianzaAlgo,
	})
	if err != nil {
		t.Fatalf("responder la posición %s: %v", posicionID, err)
	}
	return resultado
}

// jugar recorre una misión entera respondiendo cada posición con la opción indicada, en orden.
func (e *entorno) jugar(t *testing.T, misionID string, opciones ...string) model.Sesion {
	t.Helper()
	sesion, plan, err := e.motor.IniciarMision(context.Background(), pruebas.IDEstudiante, misionID)
	if err != nil {
		t.Fatalf("iniciar la misión: %v", err)
	}
	if len(plan) != len(opciones) {
		t.Fatalf("la misión tiene %d posiciones y se dieron %d respuestas", len(plan), len(opciones))
	}
	for indice, decision := range plan {
		e.mostrar(t, sesion, decision)
		e.responder(t, sesion, *decision.PosicionID, opciones[indice])
	}
	return sesion
}

// TestIniciarMision_FijaElPlanYRegistraCadaVariante: JUGAR-MISIÓN decide todas las variantes
// antes de empezar y deja una fila en decision_adaptativa por cada una.
func TestIniciarMision_FijaElPlanYRegistraCadaVariante(t *testing.T) {
	e := nuevoEntorno(t)

	sesion, plan, err := e.motor.IniciarMision(context.Background(), pruebas.IDEstudiante, pruebas.IDMision1)
	if err != nil {
		t.Fatalf("iniciar la misión: %v", err)
	}

	if sesion.Estado != model.SesionEnCurso {
		t.Errorf("la sesión nace %q; se esperaba %q", sesion.Estado, model.SesionEnCurso)
	}
	if sesion.PropositoExposicion == nil || *sesion.PropositoExposicion != "VOC-PRO-1" {
		t.Errorf("propósito = %v; es la primera vez y se esperaba el código de «Primera exposición»", sesion.PropositoExposicion)
	}
	if len(plan) != 2 {
		t.Fatalf("el plan tiene %d decisiones; la misión 1 tiene 2 posiciones", len(plan))
	}

	// Posición 1, alumno nuevo (θ = 0), k = 4:
	//   Guiada   (d = −0,5): P = 0,25 + 0,75 · σ(0,5) = 0,7168444984 → distancia 0,0331555016  ← elegida
	//   Estándar (d =  0  ): P = 0,625                                → distancia 0,125
	if *plan[0].VarianteElegidaID != pruebas.IDVarianteA1Guiada {
		t.Errorf("posición 1: eligió %s; se esperaba la guiada", *plan[0].VarianteElegidaID)
	}
	if !casi(*plan[0].ProbabilidadEstimada, 0.7168444984) {
		t.Errorf("posición 1: P = %.10f; se esperaba 0.7168444984", *plan[0].ProbabilidadEstimada)
	}
	// Posición 2: una sola variante (d = 0) → P = 0,625.
	if *plan[1].VarianteElegidaID != pruebas.IDVarianteA2Estandar {
		t.Errorf("posición 2: eligió %s; se esperaba la única variante", *plan[1].VarianteElegidaID)
	}
	if !casi(*plan[1].ProbabilidadEstimada, 0.625) {
		t.Errorf("posición 2: P = %.10f; se esperaba 0.625", *plan[1].ProbabilidadEstimada)
	}

	// REGISTRAR-DECISIÓN: en la base hay una fila por variante elegida, con su motivo y con
	// la P de cada candidata dentro de `detalle`.
	var filas, candidatasDeLaPrimera int
	var motivo string
	e.base.Valor(t, []any{&filas},
		`SELECT count(*) FROM decision_adaptativa WHERE sesion_destino_id = $1 AND tipo = 'Variante'`, sesion.ID)
	e.base.Valor(t, []any{&candidatasDeLaPrimera, &motivo},
		`SELECT jsonb_array_length(detalle -> 'candidatas'), motivo
		   FROM decision_adaptativa WHERE sesion_destino_id = $1 AND posicion_id = $2`, sesion.ID, pruebas.IDPosicion1A)
	if filas != 2 {
		t.Errorf("hay %d decisiones de variante registradas; se esperaban 2", filas)
	}
	if candidatasDeLaPrimera != 2 {
		t.Errorf("la decisión de la posición 1 guarda %d candidatas; se esperaban 2", candidatasDeLaPrimera)
	}
	if !strings.Contains(motivo, "Guiada") || !strings.Contains(motivo, "75 %") {
		t.Errorf("el motivo no explica la elección: %q", motivo)
	}
}

// TestIniciarMision_UnAlumnoConBuenNivelRecibeLaEstandar: la misma posición, otro alumno.
func TestIniciarMision_UnAlumnoConBuenNivelRecibeLaEstandar(t *testing.T) {
	e := nuevoEntorno(t)
	e.base.Ejecutar(t, `INSERT INTO estado_competencia (estudiante_id, competencia_codigo, theta, n, estado)
	                    VALUES ($1, $2, 1, 5, 'En progreso')`, pruebas.IDEstudiante, pruebas.CodigoCompetencia1)

	_, plan, err := e.motor.IniciarMision(context.Background(), pruebas.IDEstudiante, pruebas.IDMision1)
	if err != nil {
		t.Fatalf("iniciar la misión: %v", err)
	}
	// θ = 1:
	//   Guiada   (d = −0,5): θ − d = 1,5 → P = 0,8631808571 → distancia 0,1131808571
	//   Estándar (d =  0  ): θ − d = 1   → P = 0,7982939340 → distancia 0,0482939340  ← elegida
	if *plan[0].VarianteElegidaID != pruebas.IDVarianteA1Estandar {
		t.Errorf("eligió %s; con θ = 1 se esperaba la estándar", *plan[0].VarianteElegidaID)
	}
	if !casi(*plan[0].ProbabilidadEstimada, 0.7982939340) {
		t.Errorf("P = %.10f; se esperaba 0.7982939340", *plan[0].ProbabilidadEstimada)
	}
}

// TestRegistrarRespuesta_MueveAlAlumnoYALaVariante sigue una misión completa y comprueba, en
// la base, cada número que ACTUALIZAR debe dejar.
func TestRegistrarRespuesta_MueveAlAlumnoYALaVariante(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := context.Background()
	sesion, plan, err := e.motor.IniciarMision(ctx, pruebas.IDEstudiante, pruebas.IDMision1)
	if err != nil {
		t.Fatalf("iniciar la misión: %v", err)
	}

	// --- Posición 1: variante guiada (d = −0,5, n = 0, k = 4), alumno θ = 0, n = 0. Acierta.
	//   P = 0,7168444984        ∆ = 1 − P = 0,2831555016
	//   θ = 0    + PASO(0) · ∆ = 0,2831555016
	//   d = −0,5 − PASO(0) · ∆ = −0,7831555016
	e.mostrar(t, sesion, plan[0])
	primera := e.responder(t, sesion, pruebas.IDPosicion1A, pruebas.IDOpcionA1Correcta)

	if primera.SesionFinalizada {
		t.Error("la sesión se cerró tras la primera de dos posiciones")
	}
	if primera.Cambio == nil {
		t.Fatal("una respuesta calificada debe devolver el cambio de nivel")
	}
	if !casi(primera.Cambio.Antes.Theta, 0) || !casi(primera.Cambio.Despues.Theta, 0.2831555016) {
		t.Errorf("θ pasó de %.10f a %.10f; se esperaba de 0 a 0.2831555016",
			primera.Cambio.Antes.Theta, primera.Cambio.Despues.Theta)
	}
	// Con una sola respuesta todavía no hay evidencia suficiente para dar un estado.
	if primera.Cambio.Despues.Estado != "Sin evidencia suficiente" {
		t.Errorf("estado = %q; con n = 1 se esperaba «Sin evidencia suficiente»", primera.Cambio.Despues.Estado)
	}
	if primera.Intento.Resultado == nil || *primera.Intento.Resultado != model.ResultadoCorrecta {
		t.Errorf("resultado = %v; se esperaba Correcta", primera.Intento.Resultado)
	}
	if primera.Intento.SegundosDeRespuesta() != 30 {
		t.Errorf("tiempo de respuesta = %d s; el reloj de la prueba avanza 30 s", primera.Intento.SegundosDeRespuesta())
	}

	var dificultad float64
	var respuestasVariante int
	e.base.Valor(t, []any{&dificultad, &respuestasVariante},
		`SELECT dificultad_motor, n_respuestas FROM variante WHERE id = $1`, pruebas.IDVarianteA1Guiada)
	if !casi(dificultad, -0.7831555016) || respuestasVariante != 1 {
		t.Errorf("variante: d = %.10f, n = %d; se esperaba d = -0.7831555016, n = 1", dificultad, respuestasVariante)
	}

	// --- Posición 2: variante estándar (d = 0, k = 4), competencia COM-2 (θ = 0). Falla.
	//   P = 0,625               ∆ = 0 − 0,625 = −0,625
	//   θ = 0 + 1 · (−0,625) = −0,625          d = 0 − 1 · (−0,625) = +0,625
	e.mostrar(t, sesion, plan[1])
	segunda := e.responder(t, sesion, pruebas.IDPosicion1B, pruebas.IDOpcionA2Mala)

	if !segunda.SesionFinalizada {
		t.Error("tras responder la última posición la sesión debía cerrarse (CERRAR-SESIÓN)")
	}
	if !casi(segunda.Cambio.Despues.Theta, -0.625) {
		t.Errorf("θ de COM-2 = %.10f; se esperaba -0.625", segunda.Cambio.Despues.Theta)
	}

	// Lo guardado en la base coincide con lo devuelto.
	var theta1, theta2 float64
	var n1, n2 int
	var estadoSesion string
	e.base.Valor(t, []any{&theta1, &n1},
		`SELECT theta, n FROM estado_competencia WHERE estudiante_id = $1 AND competencia_codigo = $2`,
		pruebas.IDEstudiante, pruebas.CodigoCompetencia1)
	e.base.Valor(t, []any{&theta2, &n2},
		`SELECT theta, n FROM estado_competencia WHERE estudiante_id = $1 AND competencia_codigo = $2`,
		pruebas.IDEstudiante, pruebas.CodigoCompetencia2)
	e.base.Valor(t, []any{&estadoSesion}, `SELECT estado FROM sesion WHERE id = $1 AND fin IS NOT NULL`, sesion.ID)
	if !casi(theta1, 0.2831555016) || n1 != 1 || !casi(theta2, -0.625) || n2 != 1 {
		t.Errorf("niveles guardados: COM-1 θ=%.10f n=%d, COM-2 θ=%.10f n=%d", theta1, n1, theta2, n2)
	}
	if estadoSesion != model.SesionFinalizada {
		t.Errorf("estado de la sesión = %q; se esperaba Finalizada", estadoSesion)
	}

	// El intento guarda la foto del motor: P esperada y θ antes y después (D-10).
	var probabilidad, antes, despues float64
	e.base.Valor(t, []any{&probabilidad, &antes, &despues},
		`SELECT probabilidad_estimada, theta_antes, theta_despues FROM intento WHERE sesion_id = $1 AND posicion_id = $2`,
		sesion.ID, pruebas.IDPosicion1A)
	if !casi(probabilidad, 0.7168444984) || !casi(antes, 0) || !casi(despues, 0.2831555016) {
		t.Errorf("foto del intento: P=%.10f antes=%.10f después=%.10f", probabilidad, antes, despues)
	}
}

// TestRegistrarRespuesta_NoSeYOmision: «No sé» cuenta como r = 0; la omisión no cuenta.
func TestRegistrarRespuesta_NoSeYOmision(t *testing.T) {
	casos := []struct {
		nombre           string
		tipo             string
		thetaEsperada    float64
		respuestasAlumno int
		resultado        string // "" = sin resultado
		hayCambio        bool
	}{
		{
			// Guiada: P = 0,7168444984.  r = 0 → ∆ = −0,7168444984 → θ = −0,7168444984
			nombre: "«No sé» baja el nivel como una respuesta incorrecta",
			tipo:   model.RespuestaNoSe, thetaEsperada: -0.7168444984, respuestasAlumno: 1,
			resultado: model.ResultadoNoSe, hayCambio: true,
		},
		{
			// «if respuesta = omisión then return»: ni θ ni n cambian, y no hay resultado.
			nombre: "la omisión no aporta evidencia",
			tipo:   model.RespuestaOmision, thetaEsperada: 0, respuestasAlumno: 0,
			resultado: "", hayCambio: false,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			e := nuevoEntorno(t)
			ctx := context.Background()
			sesion, plan, err := e.motor.IniciarMision(ctx, pruebas.IDEstudiante, pruebas.IDMision1)
			if err != nil {
				t.Fatalf("iniciar la misión: %v", err)
			}
			e.mostrar(t, sesion, plan[0])

			resultado, err := e.motor.RegistrarRespuesta(ctx, pruebas.IDEstudiante, model.RespuestaDelAlumno{
				SesionID: sesion.ID, PosicionID: pruebas.IDPosicion1A, TipoRespuesta: caso.tipo, Confianza: model.ConfianzaMucho,
			})
			if err != nil {
				t.Fatalf("registrar la respuesta: %v", err)
			}

			if (resultado.Cambio != nil) != caso.hayCambio {
				t.Errorf("¿hubo cambio de nivel? %v; se esperaba %v", resultado.Cambio != nil, caso.hayCambio)
			}
			if caso.resultado == "" && resultado.Intento.Resultado != nil {
				t.Errorf("resultado = %q; una omisión no se califica", *resultado.Intento.Resultado)
			}
			if caso.resultado != "" && (resultado.Intento.Resultado == nil || *resultado.Intento.Resultado != caso.resultado) {
				t.Errorf("resultado = %v; se esperaba %q", resultado.Intento.Resultado, caso.resultado)
			}
			// K19: sin una opción elegida no se recoge la confianza, aunque el cliente la envíe.
			if resultado.Intento.Confianza != model.ConfianzaNoRecogida {
				t.Errorf("confianza = %q; se esperaba «No recogida»", resultado.Intento.Confianza)
			}

			nivel, err := repository.NuevoCompetenciaPG(e.base.BD).Nivel(ctx, pruebas.IDEstudiante, pruebas.CodigoCompetencia1, false)
			if err != nil {
				t.Fatalf("leer el nivel: %v", err)
			}
			if !casi(nivel.Theta, caso.thetaEsperada) || nivel.N != caso.respuestasAlumno {
				t.Errorf("θ = %.10f, n = %d; se esperaba θ = %.10f, n = %d",
					nivel.Theta, nivel.N, caso.thetaEsperada, caso.respuestasAlumno)
			}
		})
	}
}

// TestRegistrarRespuesta_RechazaLoQueNoCorresponde recorre las respuestas que el servidor no
// debe aceptar y el tipo de error que debe dar cada una.
func TestRegistrarRespuesta_RechazaLoQueNoCorresponde(t *testing.T) {
	const otroEstudiante = "00000000-0000-0000-0000-000000000599"
	opcionAjena := pruebas.IDOpcionB1Correcta // es de la pregunta B1, no de la A1 ni de la A2

	casos := []struct {
		nombre     string
		estudiante string
		posicion   string
		mostrar    bool // si la posición se muestra antes de responder
		respuesta  model.RespuestaDelAlumno
		// Exactamente uno de los tres siguientes describe el error esperado.
		campoInvalido string // *model.ErrorDeValidacion sobre este campo
		conflicto     bool   // model.ErrConflicto
		noEncontrado  bool   // model.ErrNoEncontrado
	}{
		{
			nombre: "una opción de otra pregunta", estudiante: pruebas.IDEstudiante, posicion: pruebas.IDPosicion1A, mostrar: true,
			respuesta:     model.RespuestaDelAlumno{TipoRespuesta: model.RespuestaOpcion, OpcionID: &opcionAjena},
			campoInvalido: "opcion_id",
		},
		{
			nombre: "tipo «Opción» sin opción", estudiante: pruebas.IDEstudiante, posicion: pruebas.IDPosicion1A, mostrar: true,
			respuesta:     model.RespuestaDelAlumno{TipoRespuesta: model.RespuestaOpcion},
			campoInvalido: "opcion_id",
		},
		{
			nombre: "un tipo de respuesta inventado", estudiante: pruebas.IDEstudiante, posicion: pruebas.IDPosicion1A, mostrar: true,
			respuesta:     model.RespuestaDelAlumno{TipoRespuesta: "Tal vez"},
			campoInvalido: "tipo_respuesta",
		},
		{
			nombre: "una confianza fuera de la lista", estudiante: pruebas.IDEstudiante, posicion: pruebas.IDPosicion1A, mostrar: true,
			respuesta: model.RespuestaDelAlumno{TipoRespuesta: model.RespuestaOpcion,
				OpcionID: puntero(pruebas.IDOpcionA1Correcta), Confianza: "Muchísimo"},
			campoInvalido: "confianza",
		},
		{
			nombre: "responder una parada que no se ha mostrado", estudiante: pruebas.IDEstudiante, posicion: pruebas.IDPosicion1A, mostrar: false,
			respuesta: model.RespuestaDelAlumno{TipoRespuesta: model.RespuestaOpcion, OpcionID: puntero(pruebas.IDOpcionA1Correcta)},
			conflicto: true,
		},
		{
			nombre: "la sesión de otro alumno", estudiante: otroEstudiante, posicion: pruebas.IDPosicion1A, mostrar: true,
			respuesta:    model.RespuestaDelAlumno{TipoRespuesta: model.RespuestaOpcion, OpcionID: puntero(pruebas.IDOpcionA1Correcta)},
			noEncontrado: true,
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			e := nuevoEntorno(t)
			ctx := context.Background()
			sesion, plan, err := e.motor.IniciarMision(ctx, pruebas.IDEstudiante, pruebas.IDMision1)
			if err != nil {
				t.Fatalf("iniciar la misión: %v", err)
			}
			if caso.mostrar {
				e.mostrar(t, sesion, plan[0])
			}
			caso.respuesta.SesionID = sesion.ID
			caso.respuesta.PosicionID = caso.posicion

			_, err = e.motor.RegistrarRespuesta(ctx, caso.estudiante, caso.respuesta)

			var deValidacion *model.ErrorDeValidacion
			switch {
			case caso.campoInvalido != "":
				if !errors.As(err, &deValidacion) || deValidacion.Campo != caso.campoInvalido {
					t.Fatalf("se esperaba un error de validación en %q y llegó: %v", caso.campoInvalido, err)
				}
			case caso.conflicto:
				if !errors.Is(err, model.ErrConflicto) {
					t.Fatalf("se esperaba ErrConflicto y llegó: %v", err)
				}
			case caso.noEncontrado:
				if !errors.Is(err, model.ErrNoEncontrado) {
					t.Fatalf("se esperaba ErrNoEncontrado y llegó: %v", err)
				}
			}

			// Una respuesta rechazada no deja rastro: el nivel sigue en su valor inicial.
			var niveles int
			e.base.Valor(t, []any{&niveles},
				`SELECT count(*) FROM estado_competencia WHERE estudiante_id = $1 AND n > 0`, pruebas.IDEstudiante)
			if niveles != 0 {
				t.Errorf("una respuesta rechazada modificó %d niveles", niveles)
			}
		})
	}
}

// TestRegistrarRespuesta_UnaRespuestaNoSeReescribe: «INTENTO: solo se agrega».
func TestRegistrarRespuesta_UnaRespuestaNoSeReescribe(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := context.Background()
	sesion, plan, err := e.motor.IniciarMision(ctx, pruebas.IDEstudiante, pruebas.IDMision1)
	if err != nil {
		t.Fatalf("iniciar la misión: %v", err)
	}
	e.mostrar(t, sesion, plan[0])
	e.responder(t, sesion, pruebas.IDPosicion1A, pruebas.IDOpcionA1Error)

	// Segundo envío para la misma parada, ahora con la opción correcta.
	_, err = e.motor.RegistrarRespuesta(ctx, pruebas.IDEstudiante, model.RespuestaDelAlumno{
		SesionID: sesion.ID, PosicionID: pruebas.IDPosicion1A,
		TipoRespuesta: model.RespuestaOpcion, OpcionID: puntero(pruebas.IDOpcionA1Correcta),
	})
	if !errors.Is(err, model.ErrConflicto) {
		t.Fatalf("el segundo envío debía dar ErrConflicto y dio: %v", err)
	}

	var resultado string
	var respuestasAlumno int
	e.base.Valor(t, []any{&resultado}, `SELECT resultado FROM intento WHERE sesion_id = $1 AND posicion_id = $2`,
		sesion.ID, pruebas.IDPosicion1A)
	e.base.Valor(t, []any{&respuestasAlumno},
		`SELECT n FROM estado_competencia WHERE estudiante_id = $1 AND competencia_codigo = $2`,
		pruebas.IDEstudiante, pruebas.CodigoCompetencia1)
	if resultado != model.ResultadoIncorrecta {
		t.Errorf("el intento quedó como %q; debía conservar la primera respuesta (Incorrecta)", resultado)
	}
	if respuestasAlumno != 1 {
		t.Errorf("n = %d; el segundo envío no debía contar como otra respuesta", respuestasAlumno)
	}
}

// TestMostrarPosicion_EsIdempotente: recargar la página no crea otro intento ni mueve la hora.
func TestMostrarPosicion_EsIdempotente(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := context.Background()
	sesion, plan, err := e.motor.IniciarMision(ctx, pruebas.IDEstudiante, pruebas.IDMision1)
	if err != nil {
		t.Fatalf("iniciar la misión: %v", err)
	}

	primero, err := e.motor.MostrarPosicion(ctx, sesion, pruebas.IDPosicion1A, pruebas.IDPreguntaA1, *plan[0].VarianteElegidaID)
	if err != nil {
		t.Fatalf("mostrar la primera vez: %v", err)
	}
	segundo, err := e.motor.MostrarPosicion(ctx, sesion, pruebas.IDPosicion1A, pruebas.IDPreguntaA1, *plan[0].VarianteElegidaID)
	if err != nil {
		t.Fatalf("mostrar la segunda vez: %v", err)
	}

	if primero.ID != segundo.ID || !primero.MostradoEn.Equal(segundo.MostradoEn) {
		t.Errorf("mostrar dos veces cambió el intento: %s/%v y %s/%v",
			primero.ID, primero.MostradoEn, segundo.ID, segundo.MostradoEn)
	}
	if primero.TipoRespuesta != model.RespuestaPendiente || primero.NIntento != 1 {
		t.Errorf("intento recién mostrado: tipo %q, n_intento %d; se esperaba Pendiente y 1", primero.TipoRespuesta, primero.NIntento)
	}
}

// TestRecomendarMision_Regla2_LaMasCercanaALaMeta: alumno nuevo, sin errores.
func TestRecomendarMision_Regla2_LaMasCercanaALaMeta(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := context.Background()

	decision, err := e.motor.RecomendarMision(ctx, pruebas.IDEstudiante)
	if err != nil {
		t.Fatalf("recomendar: %v", err)
	}

	// θ = 0 en todo.
	//   Misión 1: posición 1 → mínimo entre guiada (0,0331555016) y estándar (0,125) = 0,0331555016
	//             posición 2 → estándar: 0,125
	//             D = (0,0331555016 + 0,125) / 2 = 0,0790777508
	//   Misión 2: posición 1 → d = −1: P = 0,7982939340 → D = 0,0482939340      ← la menor
	if decision.MisionElegidaID != pruebas.IDMision2 {
		t.Errorf("recomendó %s; se esperaba la misión 2", decision.MisionElegidaID)
	}
	if decision.ReglaCodigo != model.ReglaCercanaALaMeta || decision.Tipo != model.DecisionMision {
		t.Errorf("regla %s, tipo %s; se esperaba la regla 2 (MOT-0002) de tipo Misión", decision.ReglaCodigo, decision.Tipo)
	}
	if !casi(*decision.ProbabilidadEstimada, 0.7982939340) {
		t.Errorf("P = %.10f; se esperaba 0.7982939340", *decision.ProbabilidadEstimada)
	}
	if distancia, _ := decision.Detalle["distancia"].(float64); !casi(distancia, 0.0482939340) {
		t.Errorf("distancia registrada = %v; se esperaba 0.0482939340", decision.Detalle["distancia"])
	}
	if decision.Motivo == "" {
		t.Error("toda recomendación debe llevar su motivo")
	}

	// Pedirla otra vez sin evidencia nueva devuelve la MISMA decisión: no se duplica el registro.
	repetida, err := e.motor.RecomendarMision(ctx, pruebas.IDEstudiante)
	if err != nil {
		t.Fatalf("recomendar por segunda vez: %v", err)
	}
	var registradas int
	e.base.Valor(t, []any{&registradas},
		`SELECT count(*) FROM decision_adaptativa WHERE estudiante_id = $1 AND tipo = 'Misión'`, pruebas.IDEstudiante)
	if repetida.ID != decision.ID || registradas != 1 {
		t.Errorf("segunda llamada: id %s (antes %s), %d filas; se esperaba la misma decisión y 1 fila",
			repetida.ID, decision.ID, registradas)
	}
}

// TestRecomendarMision_Regla1_ErrorRepetido recorre el ciclo completo de la regla 1:
// el error se repite → refuerzo → el alumno lo juega → la regla deja de dispararse.
func TestRecomendarMision_Regla1_ErrorRepetido(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := context.Background()

	// El alumno elige el distractor con ERR-1 en la misión 1 (una vez)...
	e.jugar(t, pruebas.IDMision1, pruebas.IDOpcionA1Error, pruebas.IDOpcionA2Correcta)
	unaVez, err := e.motor.RecomendarMision(ctx, pruebas.IDEstudiante)
	if err != nil {
		t.Fatalf("recomendar tras un error: %v", err)
	}
	if unaVez.ReglaCodigo != model.ReglaCercanaALaMeta {
		t.Fatalf("con el error visto una sola vez se esperaba la regla 2 y salió %s", unaVez.ReglaCodigo)
	}

	// ...y otra vez en la misión 2, que es otro paciente: VECES(s, ERR-1) = 2.
	e.jugar(t, pruebas.IDMision2, pruebas.IDOpcionB1Error)
	refuerzo, err := e.motor.RecomendarMision(ctx, pruebas.IDEstudiante)
	if err != nil {
		t.Fatalf("recomendar tras repetir el error: %v", err)
	}
	if refuerzo.ReglaCodigo != model.ReglaErrorRepetido {
		t.Fatalf("con el error repetido se esperaba la regla 1 (MOT-0001) y salió %s", refuerzo.ReglaCodigo)
	}
	if refuerzo.Detalle["error_codigo"] != pruebas.CodigoError1 || refuerzo.Detalle["competencia_codigo"] != pruebas.CodigoCompetencia1 {
		t.Errorf("detalle del refuerzo: error %v, competencia %v", refuerzo.Detalle["error_codigo"], refuerzo.Detalle["competencia_codigo"])
	}
	if !strings.Contains(refuerzo.Motivo, "Confunde A con B") {
		t.Errorf("el motivo debe nombrar el error con su título: %q", refuerzo.Motivo)
	}

	// El alumno acepta el refuerzo y esta vez no repite el error.
	opciones := []string{pruebas.IDOpcionB1Correcta}
	if refuerzo.MisionElegidaID == pruebas.IDMision1 {
		opciones = []string{pruebas.IDOpcionA1Correcta, pruebas.IDOpcionA2Correcta}
	}
	sesionDeRefuerzo := e.jugar(t, refuerzo.MisionElegidaID, opciones...)

	// La recomendación quedó vinculada a la sesión en la que se aplicó.
	var destino string
	e.base.Valor(t, []any{&destino}, `SELECT sesion_destino_id::text FROM decision_adaptativa WHERE id = $1`, refuerzo.ID)
	if destino != sesionDeRefuerzo.ID {
		t.Errorf("sesion_destino_id = %s; se esperaba la sesión del refuerzo %s", destino, sesionDeRefuerzo.ID)
	}

	// Refuerzo jugado: el error ya no está pendiente y vuelve a mandar la regla 2 (D-13).
	siguiente, err := e.motor.RecomendarMision(ctx, pruebas.IDEstudiante)
	if err != nil {
		t.Fatalf("recomendar tras el refuerzo: %v", err)
	}
	if siguiente.ReglaCodigo != model.ReglaCercanaALaMeta {
		t.Errorf("tras jugar el refuerzo se esperaba la regla 2 y salió %s", siguiente.ReglaCodigo)
	}
}

// TestSesiones_ClasificanLaExposicion: primera vez, repetición y reutilización.
func TestSesiones_ClasificanLaExposicion(t *testing.T) {
	e := nuevoEntorno(t)

	primera := e.jugar(t, pruebas.IDMision1, pruebas.IDOpcionA1Correcta, pruebas.IDOpcionA2Correcta)
	repetida := e.jugar(t, pruebas.IDMision1, pruebas.IDOpcionA1Correcta, pruebas.IDOpcionA2Correcta)
	otroCaso := e.jugar(t, pruebas.IDMision2, pruebas.IDOpcionB1Correcta)

	casos := []struct {
		nombre   string
		sesion   model.Sesion
		esperado string
	}{
		{"primera vez con el paciente", primera, "VOC-PRO-1"},
		{"la misma misión otra vez", repetida, "VOC-PRO-2"},
		{"otro paciente: vuelve a ser primera exposición", otroCaso, "VOC-PRO-1"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			if caso.sesion.PropositoExposicion == nil || *caso.sesion.PropositoExposicion != caso.esperado {
				t.Errorf("propósito = %v; se esperaba %s", caso.sesion.PropositoExposicion, caso.esperado)
			}
		})
	}

	// La segunda vez que ve la pregunta A1, n_intento es 2.
	var nIntento int
	e.base.Valor(t, []any{&nIntento}, `SELECT n_intento FROM intento WHERE sesion_id = $1 AND posicion_id = $2`,
		repetida.ID, pruebas.IDPosicion1A)
	if nIntento != 2 {
		t.Errorf("n_intento = %d; es la segunda exposición a la pregunta", nIntento)
	}
}

// TestMotor_SinContenidoDisponible: regla K23, sin candidata válida se informa, no se inventa.
func TestMotor_SinContenidoDisponible(t *testing.T) {
	e := nuevoEntorno(t)
	ctx := context.Background()
	e.base.Ejecutar(t, `UPDATE territorio SET estado = 'Próximamente'`)

	if _, err := e.motor.RecomendarMision(ctx, pruebas.IDEstudiante); !errors.Is(err, model.ErrNoEncontrado) {
		t.Errorf("recomendar sin misiones habilitadas debía dar ErrNoEncontrado y dio: %v", err)
	}
	if _, _, err := e.motor.IniciarMision(ctx, pruebas.IDEstudiante, pruebas.IDMision1); !errors.Is(err, model.ErrConflicto) {
		t.Errorf("iniciar una misión de un territorio no disponible debía dar ErrConflicto y dio: %v", err)
	}
	if _, _, err := e.motor.IniciarMision(ctx, pruebas.IDEstudiante, "00000000-0000-0000-0000-00000000ffff"); !errors.Is(err, model.ErrNoEncontrado) {
		t.Errorf("iniciar una misión que no existe debía dar ErrNoEncontrado y dio: %v", err)
	}
}

// puntero devuelve la dirección de una copia del valor (en Go no se puede escribir &"texto").
func puntero[T any](valor T) *T {
	return &valor
}
