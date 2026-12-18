// Paquete sembrador · siembra de alumnos de la demo.
//
// Capa: herramienta (la usa el comando cmd/sembrar_bruno y sus pruebas; la API no lo importa).
// Responsabilidad: «jugar» como Bruno, un alumno con una historia creíble, usando la lógica REAL
// de los servicios y del motor. Nada se escribe a mano en la base: cada respuesta pasa por
// SesionService.Responder, así que θ, d, n, las decisiones del motor, los tiempos y las
// calificaciones son los que el sistema produciría de verdad. Lo único que se simula es la
// HORA (un reloj inyectable, ver RelojSimulado) y las decisiones del alumno (qué misión elige y
// qué responde), que salen de un generador de números aleatorios con semilla: la misma semilla y
// la misma fecha de referencia dan siempre el mismo Bruno.
package sembrador

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/model"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// Perfil de desempeño de Bruno: cuánto acierta en cada competencia (probabilidad de acertar una
// parada). Las cifras son el perfil pedido: fuerte en un tema, débil en otro, intermedio en el resto.
const (
	competenciaFuerte = "Formulación diagnóstica"
	competenciaDebil  = "Manejo terapéutico"
	aciertoFuerte     = 0.70
	aciertoDebil      = 0.35
	aciertoIntermedio = 0.55
)

// Comportamiento del alumno simulado.
const (
	// misionesPorDefecto: cuántas misiones completa Bruno (el encargo pedía entre 12 y 15).
	misionesPorDefecto = 14
	// diasDeHistoria: la historia de Bruno abarca los últimos ~3 semanas (el primer día es hoy − 20).
	diasDeHistoria = 20
	// probabilidadNoSe: con qué frecuencia responde «No sé» cuando la parada lo permite.
	probabilidadNoSe = 0.07
	// probabilidadAceptarRecomendacion: con qué frecuencia juega la misión que le sugiere el motor
	// (si no, elige otra, favoreciendo las de menor nivel de progresión).
	probabilidadAceptarRecomendacion = 0.6
	// probabilidadCalificar: con qué frecuencia califica la misión con estrellas al terminar.
	probabilidadCalificar = 0.65
	// probabilidadComentar: con qué frecuencia agrega un comentario a su calificación.
	probabilidadComentar = 0.25
	// probabilidadCambiarRespuesta: con qué frecuencia dudó y cambió de opción antes de responder.
	probabilidadCambiarRespuesta = 0.1
	// vecesDelErrorObjetivo: cuántas veces comete Bruno el mismo error probable (≥ 2 dispara la
	// regla 1 del motor; con 3 queda claramente como «el error que más se repite»).
	vecesDelErrorObjetivo = 3
	// topeDeOtrosErrores: ningún otro error probable se repite más de esto, para que el error
	// objetivo sea siempre el más repetido y su refuerzo sea la siguiente misión.
	topeDeOtrosErrores = 2
	// misionesMinimasEnElObjetivo: para que exista un refuerzo posible, el error objetivo debe
	// aparecer en preguntas de al menos tantas misiones distintas.
	misionesMinimasEnElObjetivo = 3
	// Tiempo por decisión, en segundos: nunca 0 s; entre 40 y 120.
	segundosMinimosPorDecision = 40
	segundosMaximosPorDecision = 120
	// Lo que tarda en leer la corrección antes de pasar a la parada siguiente.
	segundosMinimosDeLectura = 8
	segundosMaximosDeLectura = 30
	// Antes de empezar una misión, el alumno mira lo que le sugieren: este es ese margen.
	antesDeEmpezar = 90 * time.Second
	// Las sesiones se reparten entre estas horas del día (hora local).
	primeraHora = 9
	ultimaHora  = 21
	// El perfil se «da de alta» este tiempo antes de su primera sesión.
	altaAntesDeLaPrimeraSesion = 24 * time.Hour
	reglaErrorRepetido         = "error_repetido"
	// Las estrellas de la calificación van de 1 a 5.
	estrellasMinimas = 1
	estrellasMaximas = 5
)

// comentariosPosibles son los comentarios cortos que a veces deja Bruno al calificar.
var comentariosPosibles = []string{
	"Buena explicación de por qué no era la otra opción.",
	"Me costó la parte del tratamiento.",
	"Los datos del laboratorio ayudaron a decidir.",
	"Me gustaría ver más casos parecidos.",
}

// Dependencias son los servicios y repositorios que usa el sembrador. Se arman con Construir.
type Dependencias struct {
	Sesiones  *service.SesionService
	Catalogo  *service.CatalogoService
	Demo      *service.DemoService
	Contenido repository.ContenidoRepository
	// Decisiones se lee para saber qué preguntas tipo examen planificó el motor como refuerzo.
	Decisiones repository.DecisionRepository
	Reinicio   repository.ReinicioRepository
	Reloj      *RelojSimulado
}

// Construir arma los servicios con la misma estructura que cmd/api/aplicacion.go, pero con un
// reloj simulado en lugar del reloj real.
//
// Parámetros: bd, la conexión; visibilidad, la política de misiones visibles (la misma que usa la
// API); misionesDeDiagnostico, la duración del diagnóstico de inicio (DIAGNOSTICO_MISIONES);
// reloj, el reloj simulado.
// Devuelve las dependencias listas.
func Construir(bd *repository.BaseDeDatos, visibilidad repository.PoliticaDeVisibilidad, misionesDeDiagnostico int, reloj *RelojSimulado) Dependencias {
	estudiantes := repository.NuevoEstudiantePG(bd)
	competencias := repository.NuevoCompetenciaPG(bd)
	contenidoDelMotor := repository.NuevoMotorPG(bd, visibilidad)
	contenidoVisible := repository.NuevoContenidoPG(bd, visibilidad)
	decisiones := repository.NuevoDecisionPG(bd)
	sesiones := repository.NuevoSesionPG(bd)
	reinicio := repository.NuevoReinicioPG(bd)

	motor := service.NuevoMotorService(bd, contenidoDelMotor, competencias, decisiones, sesiones, reloj.Ahora).
		ConDiagnostico(misionesDeDiagnostico)
	return Dependencias{
		Sesiones:   service.NuevoSesionService(motor, contenidoVisible, sesiones, decisiones, estudiantes),
		Catalogo:   service.NuevoCatalogoService(motor, contenidoVisible, competencias, estudiantes),
		Demo:       service.NuevoDemoService(bd, estudiantes, reinicio),
		Contenido:  contenidoVisible,
		Decisiones: decisiones,
		Reinicio:   reinicio,
		Reloj:      reloj,
	}
}

// Opciones controlan cómo se siembra a Bruno.
type Opciones struct {
	// Semilla del generador aleatorio: la misma semilla (y la misma fecha) da el mismo Bruno.
	Semilla int64
	// Hoy es la fecha de referencia: la historia ocupa los 20 días anteriores.
	Hoy time.Time
	// Territorio del que se eligen las misiones (por ejemplo TER-ENDO).
	Territorio string
	// Misiones es cuántas misiones completa Bruno.
	Misiones int
}

// OpcionesPorDefecto devuelve las opciones de la demo: 14 misiones de Endocrinología.
//
// Parámetros: semilla; hoy, la fecha de referencia.
func OpcionesPorDefecto(semilla int64, hoy time.Time) Opciones {
	return Opciones{Semilla: semilla, Hoy: hoy, Territorio: "TER-ENDO", Misiones: misionesPorDefecto}
}

// MisionJugada resume una misión que completó Bruno.
type MisionJugada struct {
	Codigo       string
	Titulo       string
	Paciente     string
	Inicio       time.Time
	Fin          time.Time
	Aciertos     int
	Total        int
	NoSe         int
	Refuerzo     int // preguntas tipo examen que respondió al final (0 si no falló nada)
	Calificacion int // 0 si no la calificó
	Comentario   string
}

// CompetenciaFinal es el resultado de Bruno en una competencia.
type CompetenciaFinal struct {
	Codigo   string
	Nombre   string
	Aciertos int
	Total    int
	Theta    float64
	Nivel    int // σ(θ) en porcentaje
	Estado   string
}

// Resumen es el perfil final de Bruno, para contarlo (consola e informe).
type Resumen struct {
	EstudianteID  string
	Semilla       int64
	Misiones      []MisionJugada
	Competencias  []CompetenciaFinal
	ErrorTitulo   string // el error probable que repite
	ErrorCodigo   string
	ErrorVeces    int
	Siguiente     dto.SiguienteCaso
	SegundosMedio int // tiempo medio por decisión
}

// infoDeMision es lo que el sembrador necesita saber de una misión para jugarla: sus paradas y la
// corrección de cada pregunta. Lo lee del repositorio (esa corrección es lo que el alumno «sabe»).
type infoDeMision struct {
	mision       dto.Mision
	paradas      []model.ParadaDeMision
	resoluciones map[string]model.PreguntaResuelta // por id de pregunta
}

// errorObjetivo es el error probable que Bruno va a repetir.
type errorObjetivo struct {
	Codigo            string
	Titulo            string
	CompetenciaNombre string
	// EnCompetenciaDebil dice que el error aparece en misiones suficientes DENTRO de la competencia
	// débil: Bruno solo lo comete ahí, así que el refuerzo que el motor recomienda (la competencia de
	// la última vez que se cometió) es la de su debilidad.
	EnCompetenciaDebil bool
}

// jugador guarda el estado de la simulación (el generador, los contadores de errores y de aciertos).
type jugador struct {
	rng                  *rand.Rand
	objetivo             errorObjetivo
	vecesObjetivo        int
	vecesPorError        map[string]int
	aciertosPorCompeten  map[string]int
	totalPorCompetencia  map[string]int
	segundosDeDecision   int
	decisionesRespondida int
	// acumulador lleva, por competencia, cuánto «crédito de acierto» se ha juntado: a cada
	// parada se le suma la probabilidad de acierto de la competencia y se acierta cuando llega a 1.
	// Así la tasa de aciertos sigue el perfil (70 %, 35 %…) de forma estable aun con pocas
	// paradas, en lugar de depender de la suerte de un sorteo (con 3 paradas, un sorteo puro puede
	// dar 0 % o 100 %). La posición de partida y un pequeño ruido salen del generador con semilla.
	acumulador map[string]float64
	// nombreDeCompetencia traduce el código (COM-0009) al nombre con el que se llevan las cuentas.
	nombreDeCompetencia map[string]string
}

// SembrarBruno juega las misiones de Bruno y devuelve su perfil final.
//
// Parámetros: ctx; deps; opciones.
// Devuelve el resumen.
// Errores: Bruno ya tiene progreso (hay que reiniciarlo antes); no hay misiones visibles
// suficientes; la historia no terminó con un refuerzo recomendado (regla 1), lo que indicaría que
// la siembra no quedó como se pidió.
// Existe para que la demo tenga a un alumno con historia: unas 14 misiones en las últimas tres
// semanas, fuerte en Formulación diagnóstica, débil en Manejo terapéutico, con un error que se
// repite (y por tanto un refuerzo como siguiente misión), tiempos realistas, algún «No sé» y
// calificaciones. Todo por los servicios reales: nada de escribir θ ni d a mano.
func SembrarBruno(ctx context.Context, deps Dependencias, opciones Opciones) (Resumen, error) {
	if opciones.Misiones < 1 {
		return Resumen{}, fmt.Errorf("Misiones debe ser al menos 1")
	}
	rng := rand.New(rand.NewSource(opciones.Semilla))
	horarios := programarSesiones(rng, opciones.Hoy, opciones.Misiones)

	// Los dos perfiles de la demo. El alumno nuevo queda vacío.
	bruno, err := deps.Demo.AsegurarPerfil(ctx, service.PerfilBruno, horarios[0].Add(-altaAntesDeLaPrimeraSesion))
	if err != nil {
		return Resumen{}, err
	}
	// Bruno ya pasó por el tutorial de la primera misión: no debe volver a verlo (el alumno nuevo sí).
	if err := deps.Catalogo.CompletarTutorial(ctx, bruno.ID); err != nil {
		return Resumen{}, err
	}
	// Tampoco ve la bienvenida ni la explicación del refuerzo: ya conoce la plataforma.
	if err := deps.Catalogo.CompletarBienvenida(ctx, bruno.ID); err != nil {
		return Resumen{}, err
	}
	if err := deps.Catalogo.MarcarRefuerzoExplicado(ctx, bruno.ID); err != nil {
		return Resumen{}, err
	}
	nuevo, err := deps.Demo.AsegurarPerfil(ctx, service.PerfilNuevo, time.Time{})
	if err != nil {
		return Resumen{}, err
	}
	if err := deps.Reinicio.BorrarProgresoDe(ctx, nuevo.ID); err != nil {
		return Resumen{}, err
	}
	previo, err := deps.Contenido.Historial(ctx, bruno.ID, "")
	if err != nil {
		return Resumen{}, err
	}
	if len(previo) > 0 {
		return Resumen{}, fmt.Errorf("Bruno ya tiene %d respuestas: reinicia el progreso antes de sembrarlo (scripts/reiniciar_progreso.sh)", len(previo))
	}

	// Las misiones que se le ofrecen a Bruno (las visibles) y lo que hay que saber de cada una.
	ofrecidas, err := deps.Catalogo.Misiones(ctx, opciones.Territorio, bruno.ID)
	if err != nil {
		return Resumen{}, err
	}
	if len(ofrecidas.Misiones) < opciones.Misiones+2 {
		return Resumen{}, fmt.Errorf("el territorio %s ofrece %d misiones y hacen falta al menos %d", opciones.Territorio, len(ofrecidas.Misiones), opciones.Misiones+2)
	}
	infos, err := cargarInformacion(ctx, deps.Contenido, ofrecidas.Misiones)
	if err != nil {
		return Resumen{}, err
	}
	objetivo, err := elegirErrorObjetivo(infos)
	if err != nil {
		return Resumen{}, err
	}
	juego := &jugador{
		rng: rng, objetivo: objetivo, vecesPorError: map[string]int{},
		aciertosPorCompeten: map[string]int{}, totalPorCompetencia: map[string]int{},
		acumulador: map[string]float64{}, nombreDeCompetencia: nombresDeCompetencia(infos),
	}

	// Las misiones con paradas de la competencia FUERTE son pocas (3 en el banco actual): Bruno
	// las juega todas, en momentos al azar, para que su fortaleza tenga evidencia.
	obligatorias := misionesConCompetencia(infos, competenciaFuerte)
	huecos := map[int]*infoDeMision{}
	for orden, posicion := range rng.Perm(len(horarios))[:min(len(obligatorias), len(horarios))] {
		huecos[posicion] = obligatorias[orden]
	}
	reservadas := map[string]bool{}
	for _, info := range obligatorias {
		reservadas[info.mision.ID] = true
	}

	completadas := map[string]bool{}
	resumen := Resumen{EstudianteID: bruno.ID, Semilla: opciones.Semilla}
	for k, inicio := range horarios {
		// Antes de empezar, el alumno mira qué le sugiere el motor (queda registrada la decisión).
		deps.Reloj.Fijar(inicio.Add(-antesDeEmpezar))
		sugerida, err := deps.Catalogo.SiguienteCaso(ctx, bruno.ID)
		if err != nil {
			return Resumen{}, err
		}
		elegida, esObligatoria := huecos[k]
		if !esObligatoria {
			elegida = juego.elegirMision(sugerida, infos, completadas, reservadas)
		}
		completadas[elegida.mision.ID] = true

		deps.Reloj.Fijar(inicio)
		jugada, err := juego.jugarMision(ctx, deps, bruno.ID, elegida)
		if err != nil {
			return Resumen{}, fmt.Errorf("misión %s: %w", elegida.mision.Codigo, err)
		}
		resumen.Misiones = append(resumen.Misiones, jugada)
	}

	// El cierre de la historia: lo que el motor le recomienda ahora debe ser el REFUERZO del error repetido.
	deps.Reloj.Avanzar(3 * time.Minute)
	siguiente, err := deps.Catalogo.SiguienteCaso(ctx, bruno.ID)
	if err != nil {
		return Resumen{}, err
	}
	if siguiente.Regla != reglaErrorRepetido {
		return Resumen{}, fmt.Errorf("la siembra no quedó como se pidió: la siguiente misión sale por la regla %q y no por un refuerzo (error objetivo %s repetido %d veces)",
			siguiente.Regla, objetivo.Codigo, juego.vecesObjetivo)
	}
	if err := juego.comprobarQueElObjetivoEsElMasRepetido(); err != nil {
		return Resumen{}, err
	}
	resumen.Siguiente = siguiente
	resumen.ErrorCodigo, resumen.ErrorTitulo, resumen.ErrorVeces = objetivo.Codigo, objetivo.Titulo, juego.vecesObjetivo
	if juego.decisionesRespondida > 0 {
		resumen.SegundosMedio = juego.segundosDeDecision / juego.decisionesRespondida
	}

	progreso, err := deps.Catalogo.Progreso(ctx, bruno.ID)
	if err != nil {
		return Resumen{}, err
	}
	for _, competencia := range progreso.Competencias {
		if juego.totalPorCompetencia[competencia.Nombre] == 0 {
			continue
		}
		resumen.Competencias = append(resumen.Competencias, CompetenciaFinal{
			Codigo: competencia.Codigo, Nombre: competencia.Nombre,
			Aciertos: juego.aciertosPorCompeten[competencia.Nombre], Total: juego.totalPorCompetencia[competencia.Nombre],
			Theta: competencia.Theta, Nivel: competencia.Nivel, Estado: competencia.Estado,
		})
	}
	return resumen, nil
}

// programarSesiones reparte las sesiones en los últimos 20 días, con horas de la mañana a la noche.
//
// Parámetros: rng; hoy; cantidad.
// Devuelve las horas de inicio, de la más antigua a la más reciente. Siempre incluye el día
// hoy−20 y el día hoy−1 (la última sesión es «ayer»); el resto de los días se sortea sin repetir.
// Existe para que las fechas sean creíbles (varios días con huecos, a horas distintas) y
// reproducibles (todo sale del generador con semilla).
func programarSesiones(rng *rand.Rand, hoy time.Time, cantidad int) []time.Time {
	dias := []int{diasDeHistoria, 1}
	if cantidad == 1 {
		dias = []int{1}
	}
	intermedios := rng.Perm(diasDeHistoria - 2) // 0..17 → días 2..19
	for _, i := range intermedios {
		if len(dias) >= cantidad {
			break
		}
		dias = append(dias, i+2)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(dias))) // del día más lejano al más cercano

	horas := make([]time.Time, 0, len(dias))
	for _, dia := range dias {
		hora := primeraHora + rng.Intn(ultimaHora-primeraHora+1)
		horas = append(horas, time.Date(hoy.Year(), hoy.Month(), hoy.Day()-dia, hora, rng.Intn(60), rng.Intn(60), 0, time.Local))
	}
	return horas
}

// cargarInformacion lee las paradas y las correcciones de cada misión ofrecida.
//
// Parámetros: ctx; contenido; misiones. Devuelve la información por id de misión.
// Errores: fallo de la base.
func cargarInformacion(ctx context.Context, contenido repository.ContenidoRepository, misiones []dto.Mision) (map[string]*infoDeMision, error) {
	infos := make(map[string]*infoDeMision, len(misiones))
	for _, mision := range misiones {
		paradas, err := contenido.Paradas(ctx, mision.ID)
		if err != nil {
			return nil, err
		}
		info := &infoDeMision{mision: mision, paradas: paradas, resoluciones: map[string]model.PreguntaResuelta{}}
		for _, parada := range paradas {
			resuelta, err := contenido.Resolucion(ctx, parada.PreguntaID)
			if err != nil {
				return nil, err
			}
			info.resoluciones[parada.PreguntaID] = resuelta
		}
		infos[mision.ID] = info
	}
	return infos, nil
}

// elegirErrorObjetivo escoge el error probable que Bruno va a repetir.
//
// Parámetro: infos, las misiones visibles.
// Devuelve el error: el que aparece en preguntas de más misiones distintas dentro de su competencia
// débil (Manejo terapéutico); si ninguno cumple, el más frecuente de cualquier competencia. A igual
// frecuencia, el de código menor (para que sea reproducible).
// Errores: ningún error aparece en misiones suficientes como para que exista un refuerzo.
func elegirErrorObjetivo(infos map[string]*infoDeMision) (errorObjetivo, error) {
	type apariciones struct {
		objetivo errorObjetivo
		misiones map[string]bool
		// enDebil son las misiones donde el error aparece en una parada de la competencia débil.
		enDebil map[string]bool
	}
	porCodigo := map[string]*apariciones{}
	// Un mapa de Go se recorre en orden ALEATORIO. Aquí el orden importa (la competencia de un
	// error se toma de la primera pregunta donde aparece), así que se recorre por código de misión:
	// de lo contrario dos siembras con la misma semilla podrían dar Brunos distintos.
	for _, info := range misionesOrdenadas(infos) {
		for _, parada := range info.paradas {
			for _, opcion := range info.resoluciones[parada.PreguntaID].Opciones {
				if opcion.ErrorCodigo == nil {
					continue
				}
				a, existe := porCodigo[*opcion.ErrorCodigo]
				if !existe {
					titulo := ""
					if opcion.ErrorTitulo != nil {
						titulo = *opcion.ErrorTitulo
					}
					a = &apariciones{objetivo: errorObjetivo{Codigo: *opcion.ErrorCodigo, Titulo: titulo, CompetenciaNombre: parada.CompetenciaNombre}, misiones: map[string]bool{}, enDebil: map[string]bool{}}
					porCodigo[*opcion.ErrorCodigo] = a
				}
				a.misiones[info.mision.ID] = true
				if parada.CompetenciaNombre == competenciaDebil {
					a.enDebil[info.mision.ID] = true
				}
			}
		}
	}
	codigos := make([]string, 0, len(porCodigo))
	for codigo := range porCodigo {
		codigos = append(codigos, codigo)
	}
	sort.Strings(codigos)

	// Se prefiere un error que aparezca en al menos 3 misiones dentro de la competencia débil; si
	// ninguno cumple, el que aparezca en más misiones de cualquier competencia.
	mejor, mejorEsDebil, mejorMisiones := "", false, 0
	for _, codigo := range codigos {
		a := porCodigo[codigo]
		esDebil := len(a.enDebil) >= misionesMinimasEnElObjetivo
		apariciones := len(a.misiones)
		if esDebil {
			apariciones = len(a.enDebil)
		}
		if apariciones < misionesMinimasEnElObjetivo && !esDebil {
			continue
		}
		if mejor == "" || (esDebil && !mejorEsDebil) || (esDebil == mejorEsDebil && apariciones > mejorMisiones) {
			mejor, mejorEsDebil, mejorMisiones = codigo, esDebil, apariciones
		}
	}
	if mejor == "" {
		return errorObjetivo{}, fmt.Errorf("ningún error probable aparece en %d misiones distintas: no habría refuerzo posible", misionesMinimasEnElObjetivo)
	}
	elegido := porCodigo[mejor].objetivo
	elegido.EnCompetenciaDebil = mejorEsDebil
	return elegido, nil
}

// elegirMision decide qué misión juega Bruno: acepta la sugerencia del motor la mayoría de las
// veces; si no, elige otra sin completar favoreciendo las de menor nivel de progresión.
//
// Parámetros: sugerida, la recomendación del motor; infos; completadas.
// Devuelve la misión elegida.
// Una sugerencia de REFUERZO (regla 1) no se acepta durante la historia: así el error objetivo sigue
// «pendiente» y es lo que el motor recomienda al final.
func (j *jugador) elegirMision(sugerida dto.SiguienteCaso, infos map[string]*infoDeMision, completadas, reservadas map[string]bool) *infoDeMision {
	aceptar := j.rng.Float64() < probabilidadAceptarRecomendacion
	if aceptar && sugerida.Regla != reglaErrorRepetido && !completadas[sugerida.Mision.ID] && !reservadas[sugerida.Mision.ID] {
		if info, existe := infos[sugerida.Mision.ID]; existe && info.sePuedeEmpezar(completadas) {
			return info
		}
	}
	pendientes := make([]*infoDeMision, 0, len(infos))
	for _, info := range infos {
		if !completadas[info.mision.ID] && !reservadas[info.mision.ID] && info.sePuedeEmpezar(completadas) {
			pendientes = append(pendientes, info)
		}
	}
	// Orden fijo (código) para que el sorteo sea reproducible: el mapa no tiene orden.
	sort.Slice(pendientes, func(a, b int) bool { return pendientes[a].mision.Codigo < pendientes[b].mision.Codigo })

	// Sorteo con pesos: pesa más una misión con paradas de la competencia débil (hay que ver su
	// debilidad con suficiente evidencia) o con el error objetivo (para poder repetirlo).
	pesos := make([]int, len(pendientes))
	total := 0
	for i, info := range pendientes {
		pesos[i] = 1 + info.paradasDe(competenciaDebil) + pesoDelError*info.tieneElError(j.objetivo.Codigo)
		total += pesos[i]
	}
	sorteo := j.rng.Intn(total)
	for i, peso := range pesos {
		if sorteo < peso {
			return pendientes[i]
		}
		sorteo -= peso
	}
	return pendientes[len(pendientes)-1]
}

// sePuedeEmpezar dice si Bruno puede jugar la misión ahora: una continuación (cuya historia ya
// empezó en otra misión) solo se juega si completó antes la misión anterior. Un alumno que jugara el
// final de una historia sin haber visto el comienzo no sería creíble (D-43).
func (i *infoDeMision) sePuedeEmpezar(completadas map[string]bool) bool {
	continuacion := i.mision.Continuacion
	if continuacion == nil {
		return true
	}
	return continuacion.AnteriorID != nil && completadas[*continuacion.AnteriorID]
}

// nombresDeCompetencia arma la tabla código → nombre de las competencias de las misiones ofrecidas.
func nombresDeCompetencia(infos map[string]*infoDeMision) map[string]string {
	nombres := map[string]string{}
	for _, info := range infos {
		for _, parada := range info.paradas {
			nombres[parada.CompetenciaCodigo] = parada.CompetenciaNombre
		}
	}
	return nombres
}

// pesoDelError es cuánto más probable es elegir una misión que tiene una pregunta con el error
// objetivo (para que Bruno tenga ocasiones de repetirlo).
const pesoDelError = 3

// paradasDe cuenta las paradas de la misión que son de una competencia.
func (i *infoDeMision) paradasDe(competencia string) int {
	cuenta := 0
	for _, parada := range i.paradas {
		if parada.CompetenciaNombre == competencia {
			cuenta++
		}
	}
	return cuenta
}

// tieneElError devuelve 1 si alguna pregunta de la misión tiene una opción con ese error probable.
func (i *infoDeMision) tieneElError(codigo string) int {
	for _, resuelta := range i.resoluciones {
		for _, opcion := range resuelta.Opciones {
			if opcion.ErrorCodigo != nil && *opcion.ErrorCodigo == codigo {
				return 1
			}
		}
	}
	return 0
}

// misionesOrdenadas devuelve las misiones por código (el orden de un mapa de Go no es estable).
func misionesOrdenadas(infos map[string]*infoDeMision) []*infoDeMision {
	misiones := make([]*infoDeMision, 0, len(infos))
	for _, info := range infos {
		misiones = append(misiones, info)
	}
	sort.Slice(misiones, func(a, b int) bool { return misiones[a].mision.Codigo < misiones[b].mision.Codigo })
	return misiones
}

// misionesConCompetencia devuelve, por código, las misiones con al menos una parada de esa competencia.
func misionesConCompetencia(infos map[string]*infoDeMision, competencia string) []*infoDeMision {
	var misiones []*infoDeMision
	for _, info := range infos {
		if info.paradasDe(competencia) > 0 {
			misiones = append(misiones, info)
		}
	}
	sort.Slice(misiones, func(a, b int) bool { return misiones[a].mision.Codigo < misiones[b].mision.Codigo })
	return misiones
}

// comprobarQueElObjetivoEsElMasRepetido verifica que el error objetivo se repite ≥ 2 veces y más
// que cualquier otro: es lo que garantiza que su refuerzo sea la siguiente misión.
func (j *jugador) comprobarQueElObjetivoEsElMasRepetido() error {
	if j.vecesObjetivo < 2 {
		return fmt.Errorf("el error objetivo %s solo se repitió %d veces (hacen falta al menos 2)", j.objetivo.Codigo, j.vecesObjetivo)
	}
	for codigo, veces := range j.vecesPorError {
		if veces >= j.vecesObjetivo {
			return fmt.Errorf("el error %s se repitió %d veces, igual o más que el objetivo %s (%d)", codigo, veces, j.objetivo.Codigo, j.vecesObjetivo)
		}
	}
	return nil
}

// jugarMision completa una misión: inicia la sesión, responde cada parada y, a veces, la califica.
//
// Parámetros: ctx; deps; estudianteID; info, la misión.
// Devuelve el resumen de la misión.
// Errores: los de los servicios.
func (j *jugador) jugarMision(ctx context.Context, deps Dependencias, estudianteID string, info *infoDeMision) (MisionJugada, error) {
	sesion, err := deps.Sesiones.Iniciar(ctx, estudianteID, info.mision.ID)
	if err != nil {
		return MisionJugada{}, err
	}
	jugada := MisionJugada{Codigo: info.mision.Codigo, Titulo: info.mision.TituloPublico, Paciente: info.mision.Paciente.Alias, Inicio: deps.Reloj.Ahora()}

	var siguiente *int
	for _, paradaDeMision := range info.paradas {
		var err error
		siguiente, err = j.jugarParada(ctx, deps, estudianteID, sesion.ID, paradaDeMision, info.resoluciones[paradaDeMision.PreguntaID], &jugada, false)
		if err != nil {
			return MisionJugada{}, err
		}
	}

	// Si falló algo, el motor agregó preguntas tipo examen de refuerzo (D-45): también las responde.
	if siguiente != nil {
		plan, err := deps.Decisiones.RefuerzoDeSesion(ctx, sesion.ID)
		if err != nil {
			return MisionJugada{}, err
		}
		for siguiente != nil && *siguiente > len(info.paradas) {
			orden := *siguiente
			if orden-len(info.paradas) > len(plan) {
				return MisionJugada{}, fmt.Errorf("la parada %d no está en el plan de refuerzo", orden)
			}
			detalle := plan[orden-len(info.paradas)-1].Detalle
			preguntaID, _ := detalle["pregunta_id"].(string)
			competencia, _ := detalle["competencia_codigo"].(string)
			resuelta, err := deps.Contenido.Resolucion(ctx, preguntaID)
			if err != nil {
				return MisionJugada{}, err
			}
			refuerzo := model.ParadaDeMision{
				Orden: orden, Titulo: "Refuerzo", PreguntaID: preguntaID,
				CompetenciaCodigo: competencia, CompetenciaNombre: j.nombreDeCompetencia[competencia],
			}
			if siguiente, err = j.jugarParada(ctx, deps, estudianteID, sesion.ID, refuerzo, resuelta, &jugada, true); err != nil {
				return MisionJugada{}, err
			}
		}
	}
	jugada.Fin = deps.Reloj.Ahora()

	if j.rng.Float64() < probabilidadCalificar {
		jugada.Calificacion = j.estrellas(jugada.Aciertos, jugada.Total)
		if j.rng.Float64() < probabilidadComentar {
			jugada.Comentario = comentariosPosibles[j.rng.Intn(len(comentariosPosibles))]
		}
		if _, err := deps.Sesiones.Calificar(ctx, estudianteID, sesion.ID, dto.FeedbackDeSesion{Calificacion: jugada.Calificacion, Comentario: jugada.Comentario}); err != nil {
			return MisionJugada{}, err
		}
	}
	return jugada, nil
}

// jugarParada muestra una parada, «piensa», responde y lee la corrección.
//
// Parámetros: ctx; deps; estudianteID; sesionID; paradaDeMision, su orden y competencia; resuelta, la
// corrección de la pregunta; jugada, donde se anotan las cuentas; esRefuerzo, si es una pregunta
// tipo examen del final (se cuenta en las competencias pero no en el «x de y» del caso).
// Devuelve el orden de la parada siguiente (nil si la misión terminó).
func (j *jugador) jugarParada(ctx context.Context, deps Dependencias, estudianteID, sesionID string, paradaDeMision model.ParadaDeMision, resuelta model.PreguntaResuelta, jugada *MisionJugada, esRefuerzo bool) (*int, error) {
	// Mostrar la parada (queda registrada la hora) y «pensar» antes de responder.
	parada, err := deps.Sesiones.Parada(ctx, estudianteID, sesionID, paradaDeMision.Orden)
	if err != nil {
		return nil, err
	}
	respuesta := j.responder(parada, paradaDeMision, resuelta)
	segundos := segundosMinimosPorDecision + j.rng.Intn(segundosMaximosPorDecision-segundosMinimosPorDecision+1)
	deps.Reloj.Avanzar(time.Duration(segundos) * time.Second)

	intento, err := deps.Sesiones.Responder(ctx, estudianteID, sesionID, dto.EnviarIntento{
		Orden: paradaDeMision.Orden, TipoRespuesta: respuesta.tipo, OpcionID: respuesta.opcionID,
		Confianza: respuesta.confianza, CambioRespuesta: respuesta.cambio,
	})
	if err != nil {
		return nil, err
	}
	j.segundosDeDecision += segundos
	j.decisionesRespondida++
	j.totalPorCompetencia[paradaDeMision.CompetenciaNombre]++
	if esRefuerzo {
		jugada.Refuerzo++
	} else {
		jugada.Total++
	}
	if intento.Correccion != nil {
		switch intento.Correccion.Resultado {
		case model.ResultadoCorrecta:
			if !esRefuerzo {
				jugada.Aciertos++
			}
			j.aciertosPorCompeten[paradaDeMision.CompetenciaNombre]++
		case model.ResultadoNoSe:
			if !esRefuerzo {
				jugada.NoSe++
			}
		}
	}
	// Lee la corrección antes de seguir.
	deps.Reloj.Avanzar(time.Duration(segundosMinimosDeLectura+j.rng.Intn(segundosMaximosDeLectura-segundosMinimosDeLectura+1)) * time.Second)
	return intento.SiguienteOrden, nil
}

// estrellas devuelve la calificación de 1 a 5 que da Bruno: sube con su desempeño en la misión,
// con un poco de ruido.
func (j *jugador) estrellas(aciertos, total int) int {
	proporcion := float64(aciertos) / float64(total)
	base := 2 + int(math.Round(proporcion*3)) // 2 (todo mal) a 5 (todo bien)
	base += j.rng.Intn(3) - 1                 // -1, 0 o +1
	return min(max(base, estrellasMinimas), estrellasMaximas)
}

// respuestaElegida es lo que Bruno envía en una parada.
type respuestaElegida struct {
	tipo      string
	opcionID  *string
	confianza string
	cambio    bool
}

// responder decide qué contesta Bruno en una parada.
//
// Parámetros: parada, lo que ve el alumno (opciones sin corrección); paradaDeMision, su competencia;
// resuelta, la corrección de la pregunta (que el alumno «sabe» según su desempeño).
// Devuelve la respuesta.
// Orden de decisión: (1) si la pregunta tiene una opción con el error objetivo y aún no lo repitió
// las veces previstas, comete ese error; (2) a veces responde «No sé» (si se permite); (3) acierta
// con la probabilidad de su desempeño en esa competencia; (4) si falla, elige un distractor, evitando
// que otros errores se repitan más que el tope.
func (j *jugador) responder(parada dto.Parada, paradaDeMision model.ParadaDeMision, resuelta model.PreguntaResuelta) respuestaElegida {
	respuesta := respuestaElegida{tipo: model.RespuestaOpcion, cambio: j.rng.Float64() < probabilidadCambiarRespuesta}

	var correcta *model.OpcionResuelta
	distractores := make([]model.OpcionResuelta, 0, len(resuelta.Opciones))
	var delObjetivo *model.OpcionResuelta
	for i := range resuelta.Opciones {
		opcion := resuelta.Opciones[i]
		switch {
		case opcion.EsCorrecta:
			correcta = &resuelta.Opciones[i]
		case opcion.ErrorCodigo != nil && *opcion.ErrorCodigo == j.objetivo.Codigo:
			delObjetivo = &resuelta.Opciones[i]
		default:
			distractores = append(distractores, opcion)
		}
	}

	// ¿Le «toca» acertar? Según el crédito acumulado de la competencia (ver jugador.acumulador).
	toca := j.tocaAcertar(paradaDeMision.CompetenciaNombre)
	acierta := false
	switch {
	case delObjetivo != nil && j.vecesObjetivo < vecesDelErrorObjetivo &&
		(!j.objetivo.EnCompetenciaDebil || paradaDeMision.CompetenciaNombre == competenciaDebil):
		j.vecesObjetivo++
		respuesta.opcionID = &delObjetivo.ID
	case parada.Variante.PermiteNoSe && j.rng.Float64() < probabilidadNoSe:
		respuesta.tipo = model.RespuestaNoSe
	case toca && correcta != nil:
		acierta = true
		respuesta.opcionID = &correcta.ID
	default:
		elegido, hay := j.elegirDistractor(distractores)
		if !hay && correcta != nil {
			// Todos los distractores tienen un error que ya llegó al tope: para no igualar al error
			// objetivo, esta vez acierta.
			acierta = true
			respuesta.opcionID = &correcta.ID
			break
		}
		respuesta.opcionID = &elegido.ID
		if elegido.ErrorCodigo != nil {
			j.vecesPorError[*elegido.ErrorCodigo]++
		}
	}
	if acierta {
		j.acumulador[paradaDeMision.CompetenciaNombre]--
	}

	if respuesta.tipo == model.RespuestaOpcion && parada.Variante.PideConfianza {
		respuesta.confianza = j.confianza(acierta)
	}
	return respuesta
}

// tocaAcertar dice si, según el crédito acumulado, Bruno debería acertar esta parada de la competencia.
//
// Parámetro: competencia. Devuelve true si el crédito llegó a 1.
// Cada parada suma la probabilidad de acierto de la competencia (con un ruido pequeño) al crédito;
// quien responde resta 1 solo cuando de verdad acierta. Si «tocaba» acertar pero respondió otra
// cosa (el error objetivo, «No sé»), el crédito se conserva para la siguiente parada.
func (j *jugador) tocaAcertar(competencia string) bool {
	if _, existe := j.acumulador[competencia]; !existe {
		j.acumulador[competencia] = j.rng.Float64() // punto de partida al azar dentro del ciclo
	}
	j.acumulador[competencia] += probabilidadDeAcierto(competencia) + (j.rng.Float64()-0.5)*ruidoDelCredito
	return j.acumulador[competencia] >= 1
}

// ruidoDelCredito es la amplitud del ruido que se suma al crédito de cada parada.
const ruidoDelCredito = 0.2

// probabilidadDeAcierto devuelve la probabilidad de que Bruno acierte una parada de una competencia.
func probabilidadDeAcierto(competencia string) float64 {
	switch competencia {
	case competenciaFuerte:
		return aciertoFuerte
	case competenciaDebil:
		return aciertoDebil
	default:
		return aciertoIntermedio
	}
}

// elegirDistractor escoge qué opción incorrecta marca Bruno al fallar.
//
// Parámetro: distractores, las opciones incorrectas SIN el error objetivo.
// Devuelve la opción y true; o false si todos los distractores tienen un error probable que ya
// llegó al tope (entonces quien llama decide).
// Un distractor sin error probable asociado nunca llega a ningún tope.
func (j *jugador) elegirDistractor(distractores []model.OpcionResuelta) (model.OpcionResuelta, bool) {
	candidatos := make([]model.OpcionResuelta, 0, len(distractores))
	for _, opcion := range distractores {
		if opcion.ErrorCodigo == nil || j.vecesPorError[*opcion.ErrorCodigo] < topeDeOtrosErrores {
			candidatos = append(candidatos, opcion)
		}
	}
	if len(candidatos) == 0 {
		return model.OpcionResuelta{}, false
	}
	sort.Slice(candidatos, func(a, b int) bool { return candidatos[a].Orden < candidatos[b].Orden })
	return candidatos[j.rng.Intn(len(candidatos))], true
}

// confianza sortea el nivel de seguridad que declara Bruno: más seguro cuando acierta, y a veces
// muy seguro aunque falle (lo que aparece en «Tu seguridad frente a tus aciertos»).
func (j *jugador) confianza(acierta bool) string {
	sorteo := j.rng.Float64()
	if acierta {
		switch {
		case sorteo < 0.5:
			return model.ConfianzaMucho
		case sorteo < 0.85:
			return model.ConfianzaAlgo
		default:
			return model.ConfianzaPoco
		}
	}
	switch {
	case sorteo < 0.4:
		return model.ConfianzaAlgo
	case sorteo < 0.7:
		return model.ConfianzaPoco
	default:
		return model.ConfianzaMucho
	}
}
