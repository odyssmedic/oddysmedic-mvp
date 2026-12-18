// Paquete service · navegación y progreso.
//
// Capa: servicio.
// Responsabilidad: CatalogoService atiende lo que el alumno ve FUERA de una misión: el mapa
// (mundos, territorios, misiones), la ficha de una misión, el siguiente caso recomendado y
// su progreso.
package service

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/model"
	"oddysmedic/internal/motor"
	"oddysmedic/internal/repository"
)

// Nombres de las reglas del motor en la API (más legibles que MOT-0001).
const (
	reglaAPIErrorRepetido = "error_repetido"
	reglaAPICercana       = "cercana_a_tu_nivel"
	reglaAPIDiagnostico   = "diagnostico"

	decisionesEnElProgreso = 30
	tipoSiguienteCaso      = "Siguiente misión"
	formatoDeVariante      = "%s, parada %d: versión %s"
)

// nivelesDeConfianza son los tres valores que se cruzan con los aciertos, en orden.
var nivelesDeConfianza = []string{model.ConfianzaPoco, model.ConfianzaAlgo, model.ConfianzaMucho}

// CatalogoService atiende la navegación y el progreso del alumno.
type CatalogoService struct {
	motor        *MotorService
	contenido    repository.ContenidoRepository
	competencias repository.CompetenciaRepository
	estudiantes  repository.EstudianteRepository
}

// NuevoCatalogoService construye el servicio de navegación.
//
// Parámetros: motor; contenido; competencias; estudiantes. Devuelve el servicio listo.
func NuevoCatalogoService(motor *MotorService, contenido repository.ContenidoRepository, competencias repository.CompetenciaRepository, estudiantes repository.EstudianteRepository) *CatalogoService {
	return &CatalogoService{motor: motor, contenido: contenido, competencias: competencias, estudiantes: estudiantes}
}

// CrearEstudiante crea un estudiante anónimo.
//
// Parámetro: ctx. Devuelve su id.
// Errores: fallo de la base.
// Existe porque todavía no hay autenticación: cada navegador pide un id la primera vez y lo
// guarda. TODO(auth): cuando haya cuentas, el estudiante se creará al registrarse.
func (s *CatalogoService) CrearEstudiante(ctx context.Context) (dto.Estudiante, error) {
	estudiante, err := s.estudiantes.Crear(ctx)
	if err != nil {
		return dto.Estudiante{}, err
	}
	return dto.Estudiante{ID: estudiante.ID}, nil
}

// CompletarTutorial marca como visto el tutorial de la primera misión.
//
// Parámetros: ctx; estudianteID. Errores: model.ErrNoEncontrado si el estudiante no existe.
// Existe para que «Omitir» y «Terminar» del tutorial lo apaguen para siempre: la marca vive en el
// estudiante (no en el navegador) y «Reiniciar este perfil» la quita (D-46).
func (s *CatalogoService) CompletarTutorial(ctx context.Context, estudianteID string) error {
	return s.estudiantes.MarcarTutorial(ctx, estudianteID, true)
}

// EstadoDelAlumno dice si hay algo que mostrarle al alumno antes del inicio.
//
// Parámetros: ctx; estudianteID. Devuelve si la bienvenida está pendiente.
// Errores: model.ErrNoEncontrado si el estudiante no existe.
func (s *CatalogoService) EstadoDelAlumno(ctx context.Context, estudianteID string) (dto.EstadoDelAlumno, error) {
	estudiante, err := s.estudiantes.Obtener(ctx, estudianteID)
	if err != nil {
		return dto.EstadoDelAlumno{}, err
	}
	return dto.EstadoDelAlumno{BienvenidaPendiente: !estudiante.BienvenidaVista}, nil
}

// CompletarBienvenida marca como vistas (u omitidas) las pantallas de bienvenida.
//
// Parámetros: ctx; estudianteID. Errores: model.ErrNoEncontrado si el estudiante no existe.
// Existe para que se muestren una sola vez por alumno (D-48); «Reiniciar este perfil» las reactiva.
func (s *CatalogoService) CompletarBienvenida(ctx context.Context, estudianteID string) error {
	return s.estudiantes.MarcarBienvenida(ctx, estudianteID, true)
}

// MarcarRefuerzoExplicado marca que ya se le explicó al alumno qué es una parada de refuerzo.
//
// Parámetros: ctx; estudianteID. Errores: model.ErrNoEncontrado si el estudiante no existe.
func (s *CatalogoService) MarcarRefuerzoExplicado(ctx context.Context, estudianteID string) error {
	return s.estudiantes.MarcarRefuerzoExplicado(ctx, estudianteID, true)
}

// etapaDeDiagnostico arma el indicador «misión 2 de 5», o nil si el alumno ya salió del diagnóstico.
func (s *CatalogoService) etapaDeDiagnostico(ctx context.Context, estudianteID string) (*dto.EtapaDeDiagnostico, error) {
	return etapaDeDiagnostico(ctx, s.motor, estudianteID)
}

// ExisteEstudiante dice si un id corresponde a un estudiante.
//
// Parámetros: ctx; id. Devuelve true si existe. Errores: fallo de la base.
// Existe para el middleware EstudianteActual.
func (s *CatalogoService) ExisteEstudiante(ctx context.Context, id string) (bool, error) {
	return s.estudiantes.Existe(ctx, id)
}

// Mundos devuelve el mapa de mundos.
//
// Parámetro: ctx. Devuelve todos los mundos, los disponibles primero.
// Errores: fallo de la base.
func (s *CatalogoService) Mundos(ctx context.Context) (dto.Mundos, error) {
	mundos, err := s.contenido.Mundos(ctx)
	if err != nil {
		return dto.Mundos{}, err
	}
	respuesta := dto.Mundos{Mundos: make([]dto.Mundo, 0, len(mundos))}
	for _, mundo := range mundos {
		respuesta.Mundos = append(respuesta.Mundos, dto.Mundo{
			Codigo: mundo.Codigo, Nombre: mundo.Nombre, Estado: mundo.Estado,
			Territorios: mundo.Territorios, Misiones: mundo.Misiones,
		})
	}
	return respuesta, nil
}

// Territorios devuelve los territorios de un mundo.
//
// Parámetros: ctx; mundoCodigo. Devuelve el mundo y sus territorios.
// Errores: model.ErrNoEncontrado si el mundo no existe.
func (s *CatalogoService) Territorios(ctx context.Context, mundoCodigo string) (dto.Territorios, error) {
	mundos, err := s.contenido.Mundos(ctx)
	if err != nil {
		return dto.Territorios{}, err
	}
	var respuesta dto.Territorios
	for _, mundo := range mundos {
		if mundo.Codigo == mundoCodigo {
			respuesta.Mundo = dto.Referencia{Codigo: mundo.Codigo, Nombre: mundo.Nombre}
		}
	}
	if respuesta.Mundo.Codigo == "" {
		return dto.Territorios{}, fmt.Errorf("el mundo %s no existe: %w", mundoCodigo, model.ErrNoEncontrado)
	}

	territorios, err := s.contenido.Territorios(ctx, mundoCodigo)
	if err != nil {
		return dto.Territorios{}, err
	}
	respuesta.Territorios = make([]dto.Territorio, 0, len(territorios))
	for _, territorio := range territorios {
		respuesta.Territorios = append(respuesta.Territorios, dto.Territorio{
			Codigo: territorio.Codigo, Nombre: territorio.Nombre, Estado: territorio.Estado,
			Icono: territorio.Icono, Misiones: territorio.Misiones,
		})
	}
	return respuesta, nil
}

// Misiones devuelve las misiones de un territorio con su estado para el alumno.
//
// Parámetros: ctx; territorioCodigo; estudianteID.
// Devuelve las misiones: primero la recomendada, luego las disponibles y al final las
// completadas.
// Errores: model.ErrNoEncontrado si el territorio no existe.
// Existe para la lista de misiones. Cada una se muestra con su título público: nunca el tema
// ni el diagnóstico.
func (s *CatalogoService) Misiones(ctx context.Context, territorioCodigo, estudianteID string) (dto.Misiones, error) {
	territorios, err := s.contenido.Territorios(ctx, "")
	if err != nil {
		return dto.Misiones{}, err
	}
	var respuesta dto.Misiones
	for _, territorio := range territorios {
		if territorio.Codigo == territorioCodigo {
			respuesta.Territorio = dto.Referencia{Codigo: territorio.Codigo, Nombre: territorio.Nombre}
			respuesta.Mundo = dto.Referencia{Codigo: territorio.MundoCodigo, Nombre: territorio.MundoNombre}
		}
	}
	if respuesta.Territorio.Codigo == "" {
		return dto.Misiones{}, fmt.Errorf("el territorio %s no existe: %w", territorioCodigo, model.ErrNoEncontrado)
	}

	misiones, err := s.contenido.MisionesDeTerritorio(ctx, territorioCodigo, estudianteID)
	if err != nil {
		return dto.Misiones{}, err
	}
	recomendada, err := s.recomendacion(ctx, estudianteID)
	if err != nil {
		return dto.Misiones{}, err
	}

	respuesta.Misiones = make([]dto.Mision, 0, len(misiones))
	for _, mision := range misiones {
		respuesta.Misiones = append(respuesta.Misiones, misionDTO(mision, recomendada))
	}
	// sort.SliceStable conserva el orden original (nivel de progresión) entre las del mismo estado.
	prioridad := map[string]int{model.MisionRecomendada: 0, model.MisionDisponible: 1, model.MisionCompletada: 2}
	sort.SliceStable(respuesta.Misiones, func(i, j int) bool {
		return prioridad[respuesta.Misiones[i].Estado] < prioridad[respuesta.Misiones[j].Estado]
	})
	return respuesta, nil
}

// Mision devuelve la ficha de una misión antes de empezarla.
//
// Parámetros: ctx; misionID; estudianteID.
// Devuelve la misión, su ruta de paradas y las competencias que practica con el nivel actual
// del alumno.
// Errores: model.ErrNoEncontrado.
func (s *CatalogoService) Mision(ctx context.Context, misionID, estudianteID string) (dto.MisionDetalle, error) {
	// Una misión oculta por la política de visibilidad no tiene ficha, aunque se conozca su id.
	visible, err := s.contenido.EsMisionVisible(ctx, misionID)
	if err != nil {
		return dto.MisionDetalle{}, err
	}
	if !visible {
		return dto.MisionDetalle{}, fmt.Errorf("la misión %s no se ofrece: %w", misionID, model.ErrNoEncontrado)
	}
	mision, err := s.contenido.Mision(ctx, misionID, estudianteID)
	if err != nil {
		return dto.MisionDetalle{}, err
	}
	paradas, err := s.contenido.Paradas(ctx, misionID)
	if err != nil {
		return dto.MisionDetalle{}, err
	}
	recomendada, err := s.recomendacion(ctx, estudianteID)
	if err != nil {
		return dto.MisionDetalle{}, err
	}
	niveles, err := s.nivelesDelAlumno(ctx, estudianteID)
	if err != nil {
		return dto.MisionDetalle{}, err
	}

	detalle := dto.MisionDetalle{Mision: misionDTO(mision, recomendada), Competencias: []dto.Competencia{}}
	if detalle.Diagnostico, err = s.etapaDeDiagnostico(ctx, estudianteID); err != nil {
		return dto.MisionDetalle{}, err
	}
	vistas := map[string]bool{}
	for _, parada := range paradas {
		detalle.Paradas = append(detalle.Paradas, dto.ParadaDeRuta{Orden: parada.Orden, Titulo: parada.Titulo, Estado: paradaPendiente})
		if parada.CompetenciaCodigo == "" || vistas[parada.CompetenciaCodigo] {
			continue
		}
		vistas[parada.CompetenciaCodigo] = true
		nivel := niveles[parada.CompetenciaCodigo]
		detalle.Competencias = append(detalle.Competencias,
			competenciaDTO(parada.CompetenciaCodigo, parada.CompetenciaNombre, nivel.Theta, nivel.N))
	}
	return detalle, nil
}

// SiguienteCaso devuelve la misión que el motor recomienda y por qué.
//
// Parámetros: ctx; estudianteID.
// Devuelve la misión recomendada, el motivo y la probabilidad de acierto estimada.
// Errores: model.ErrNoEncontrado si no hay ninguna misión disponible.
// Existe para «siguiente caso»: es RECOMENDAR-MISIÓN del pseudocódigo, que además deja la
// decisión registrada.
func (s *CatalogoService) SiguienteCaso(ctx context.Context, estudianteID string) (dto.SiguienteCaso, error) {
	decision, err := s.motor.RecomendarMision(ctx, estudianteID)
	if err != nil {
		return dto.SiguienteCaso{}, err
	}
	mision, err := s.contenido.Mision(ctx, decision.MisionElegidaID, estudianteID)
	if err != nil {
		return dto.SiguienteCaso{}, err
	}

	respuesta := dto.SiguienteCaso{Mision: misionDTO(mision, &decision), Motivo: decision.Motivo, Regla: reglaAPICercana}
	if decision.ProbabilidadEstimada != nil {
		respuesta.Probabilidad = enPorcentaje(*decision.ProbabilidadEstimada)
	}
	switch decision.ReglaCodigo {
	case model.ReglaErrorRepetido:
		respuesta.Regla = reglaAPIErrorRepetido
		respuesta.Competencia, _ = decision.Detalle["competencia_codigo"].(string)
	case model.ReglaDiagnostico:
		respuesta.Regla = reglaAPIDiagnostico
	}
	etapa, err := s.etapaDeDiagnostico(ctx, estudianteID)
	if err != nil {
		return dto.SiguienteCaso{}, err
	}
	respuesta.Diagnostico = etapa
	return respuesta, nil
}

// Progreso devuelve todo lo que la pantalla «Mi progreso» necesita.
//
// Parámetros: ctx; estudianteID.
// Devuelve indicadores, avance por territorio, niveles por competencia, historial, errores
// repetidos y las decisiones del sistema.
// Errores: fallo de la base.
// Existe para «progreso». Todas las cifras se calculan aquí, en el servidor: el navegador
// solo las dibuja. Cuentan todas las respuestas ya dadas: con el feedback inmediato en todas
// las misiones (model.PoliticaDeFeedbackEfectiva) no hay respuestas con la corrección pendiente.
func (s *CatalogoService) Progreso(ctx context.Context, estudianteID string) (dto.Progreso, error) {
	historial, err := s.contenido.Historial(ctx, estudianteID, "")
	if err != nil {
		return dto.Progreso{}, err
	}

	progreso := dto.Progreso{
		Historial:  historialDTO(historial),
		Confianza:  confianzaDTO(historial),
		Errores:    erroresDTO(historial),
		Resumen:    resumenDTO(historial),
		Avance:     []dto.AvanceDeTerritorio{},
		Decisiones: []dto.DecisionDelSistema{},
	}

	avance, err := s.contenido.Avance(ctx, estudianteID)
	if err != nil {
		return dto.Progreso{}, err
	}
	for _, territorio := range avance {
		progreso.Avance = append(progreso.Avance, dto.AvanceDeTerritorio{
			Territorio: dto.Referencia{Codigo: territorio.TerritorioCodigo, Nombre: territorio.TerritorioNombre},
			Mundo:      territorio.MundoNombre, Completadas: territorio.Completadas, Total: territorio.Total,
		})
	}

	if progreso.Competencias, err = s.competenciasDelAlumno(ctx, estudianteID); err != nil {
		return dto.Progreso{}, err
	}

	decisiones, err := s.contenido.Decisiones(ctx, estudianteID, decisionesEnElProgreso)
	if err != nil {
		return dto.Progreso{}, err
	}
	for _, decision := range decisiones {
		progreso.Decisiones = append(progreso.Decisiones, decisionDTO(decision))
	}
	return progreso, nil
}

// recomendacion devuelve la recomendación vigente del motor, o nil si no hay contenido.
//
// Parámetros: ctx; estudianteID.
// Existe para marcar la misión «Recomendada» en las listas. Que no haya nada que recomendar
// no es un error para quien solo está listando.
func (s *CatalogoService) recomendacion(ctx context.Context, estudianteID string) (*model.DecisionAdaptativa, error) {
	decision, err := s.motor.RecomendarMision(ctx, estudianteID)
	if errors.Is(err, model.ErrNoEncontrado) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &decision, nil
}

// nivelesDelAlumno devuelve θ y n del alumno por código de competencia.
func (s *CatalogoService) nivelesDelAlumno(ctx context.Context, estudianteID string) (map[string]model.EstadoCompetencia, error) {
	estados, err := s.competencias.ListarDeEstudiante(ctx, estudianteID)
	if err != nil {
		return nil, err
	}
	niveles := make(map[string]model.EstadoCompetencia, len(estados))
	for _, estado := range estados {
		niveles[estado.CompetenciaCodigo] = estado
	}
	return niveles, nil
}

// competenciasDelAlumno devuelve TODAS las competencias del banco con el nivel del alumno
// (las que aún no practicó salen con los valores iniciales y «Sin evidencia suficiente»).
func (s *CatalogoService) competenciasDelAlumno(ctx context.Context, estudianteID string) ([]dto.Competencia, error) {
	catalogo, err := s.contenido.Competencias(ctx)
	if err != nil {
		return nil, err
	}
	niveles, err := s.nivelesDelAlumno(ctx, estudianteID)
	if err != nil {
		return nil, err
	}
	competencias := make([]dto.Competencia, 0, len(catalogo))
	for _, competencia := range catalogo {
		nivel := niveles[competencia.Codigo]
		competencias = append(competencias, competenciaDTO(competencia.Codigo, competencia.Nombre, nivel.Theta, nivel.N))
	}
	return competencias, nil
}

// --- Funciones auxiliares sin estado ---

// historialDTO convierte el historial para la pantalla de progreso.
func historialDTO(historial []model.IntentoDelHistorial) []dto.IntentoDeHistorial {
	resultado := make([]dto.IntentoDeHistorial, 0, len(historial))
	for _, intento := range historial {
		fila := dto.IntentoDeHistorial{
			SesionID: intento.SesionID, SesionFinalizada: intento.SesionFinalizada, MisionTitulo: intento.MisionTitulo,
			Paciente: textoO(intento.PacienteAlias, "Paciente"), PerfilPaciente: perfilDelHistorial(intento),
			Orden: intento.Orden, Titulo: intento.Titulo,
			CompetenciaCodigo: textoO(intento.CompetenciaCodigo, ""), TipoRespuesta: intento.TipoRespuesta,
			Resultado: textoO(intento.Resultado, ""), Confianza: intento.Confianza, TiempoS: intento.Segundos,
			RespondidoEn: intento.RespondidoEn,
		}
		if intento.ThetaDespues != nil {
			fila.NivelDespues = puntero(enPorcentaje(motor.NivelDeReferencia(*intento.ThetaDespues)))
		}
		if textoO(intento.Resultado, "") == model.ResultadoIncorrecta {
			fila.ErrorProbable = textoO(intento.ErrorTitulo, "")
		}
		resultado = append(resultado, fila)
	}
	return resultado
}

// resumenDTO calcula los indicadores generales a partir del historial.
func resumenDTO(historial []model.IntentoDelHistorial) dto.ResumenDeProgreso {
	var resumen dto.ResumenDeProgreso
	segundos, estimados := 0, 0
	for _, intento := range historial {
		resultado := textoO(intento.Resultado, "")
		if resultado == "" {
			continue // una omisión no cuenta como respuesta
		}
		resumen.Respuestas++
		segundos += intento.Segundos
		if intento.TiempoEstimadoS != nil {
			estimados += *intento.TiempoEstimadoS
		}
		switch resultado {
		case model.ResultadoCorrecta:
			resumen.Correctas++
		case model.ResultadoIncorrecta:
			resumen.Incorrectas++
			if intento.Confianza == model.ConfianzaMucho {
				resumen.MuySeguroYErro++
			}
		case model.ResultadoNoSe:
			resumen.NoSe++
		}
	}
	if resumen.Respuestas > 0 {
		resumen.TiempoMedioS = segundos / resumen.Respuestas
		resumen.TiempoEstimadoMedioS = estimados / resumen.Respuestas
	}
	return resumen
}

// confianzaDTO cruza la seguridad declarada con el resultado.
func confianzaDTO(historial []model.IntentoDelHistorial) []dto.ConfianzaFrenteAAciertos {
	filas := make([]dto.ConfianzaFrenteAAciertos, len(nivelesDeConfianza))
	for i, nivel := range nivelesDeConfianza {
		filas[i].Nivel = nivel
		for _, intento := range historial {
			if intento.Confianza != nivel {
				continue
			}
			filas[i].Total++
			if textoO(intento.Resultado, "") == model.ResultadoCorrecta {
				filas[i].Correctas++
			}
		}
	}
	return filas
}

// erroresDTO agrupa los errores probables de las respuestas incorrectas.
//
// Devuelve los errores del más repetido al menos repetido. Cada uno es una HIPÓTESIS: que
// se repita en pacientes distintos es lo que le da fuerza.
func erroresDTO(historial []model.IntentoDelHistorial) []dto.ErrorRepetido {
	indice := map[string]int{}
	errores := []dto.ErrorRepetido{}
	for _, intento := range historial {
		if intento.ErrorCodigo == nil || textoO(intento.Resultado, "") != model.ResultadoIncorrecta {
			continue
		}
		posicion, yaEsta := indice[*intento.ErrorCodigo]
		if !yaEsta {
			posicion = len(errores)
			indice[*intento.ErrorCodigo] = posicion
			errores = append(errores, dto.ErrorRepetido{Codigo: *intento.ErrorCodigo, Titulo: textoO(intento.ErrorTitulo, ""), Casos: []dto.Paciente{}})
		}
		errores[posicion].Veces++
		errores[posicion].ParaRecordar = textoO(intento.Retroalimentacion, errores[posicion].ParaRecordar)
		if perfil := perfilDelHistorial(intento); !incluyeAlPaciente(errores[posicion].Casos, perfil.Alias) {
			errores[posicion].Casos = append(errores[posicion].Casos, perfil)
		}
	}
	sort.SliceStable(errores, func(i, j int) bool { return errores[i].Veces > errores[j].Veces })
	return errores
}

// decisionDTO cuenta una decisión del motor en lenguaje llano.
func decisionDTO(decision model.DecisionVisible) dto.DecisionDelSistema {
	resultado := dto.DecisionDelSistema{Tipo: tipoSiguienteCaso, Eleccion: decision.MisionTitulo, Motivo: decision.Motivo, Fecha: decision.Fecha}
	if decision.Tipo == model.DecisionVariante && decision.PosicionOrden != nil {
		resultado.Tipo = model.DecisionVariante
		resultado.Eleccion = fmt.Sprintf(formatoDeVariante, decision.MisionTitulo, *decision.PosicionOrden, textoO(decision.VarianteNombre, ""))
	}
	if decision.Probabilidad != nil {
		resultado.Probabilidad = puntero(enPorcentaje(*decision.Probabilidad))
	}
	return resultado
}

// incluyeAlPaciente dice si un paciente (por su alias) ya está en una lista de pacientes.
func incluyeAlPaciente(lista []dto.Paciente, alias string) bool {
	for _, paciente := range lista {
		if paciente.Alias == alias {
			return true
		}
	}
	return false
}

// perfilDelHistorial arma el perfil del paciente de un intento: su nombre con la edad y el sexo
// que tenga definidos.
//
// Parámetro: intento, una fila del historial.
// Devuelve un dto.Paciente solo con alias, edad, unidad de edad y sexo (nada del motivo ni del
// contexto: eso depende de la lista blanca de cada variante).
// Existe para que el front dibuje el retrato y escriba «Nombre, 68 años» igual que en las
// tarjetas de misión.
func perfilDelHistorial(intento model.IntentoDelHistorial) dto.Paciente {
	return dto.Paciente{
		Alias:      textoO(intento.PacienteAlias, "Paciente"),
		Edad:       intento.PacienteEdad,
		UnidadEdad: intento.PacienteUnidadEdad,
		Sexo:       intento.PacienteSexo,
	}
}
