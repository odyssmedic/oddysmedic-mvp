// Programa api · construcción de la aplicación.
//
// Capa: arranque.
// Responsabilidad: la «inyección de dependencias a mano». Este es el único archivo que conoce
// todas las capas a la vez y decide qué implementación recibe cada una.
//
// Equivalente en Java/Spring: lo que hace el contenedor al arrancar, cuando crea cada @Bean y
// se lo pasa a quien lo pide por constructor. Aquí se lee de arriba abajo:
//
//	repositorios  (hablan con PostgreSQL)
//	   ↓ se pasan a
//	servicios     (reglas de negocio)
//	   ↓ se pasan a
//	controllers   (HTTP)
//	   ↓ se pasan a
//	router        (rutas y middlewares)
package main

import (
	"net/http"
	"time"

	"oddysmedic/internal/config"
	"oddysmedic/internal/controller"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/router"
	"oddysmedic/internal/service"
)

// construirAplicacion crea todos los objetos y devuelve el manejador HTTP raíz.
//
// Parámetros: cfg, la configuración; bd, la conexión a la base.
// Devuelve el http.Handler que atiende todas las peticiones.
// No da errores: solo conecta piezas ya construidas.
// Existe para que el orden de construcción se lea en un solo lugar. Para agregar un servicio
// nuevo: créalo aquí y pásaselo al controller que lo use.
func construirAplicacion(cfg config.Config, bd *repository.BaseDeDatos) http.Handler {
	// 1. Repositorios. Todos comparten la misma conexión.
	estudiantes := repository.NuevoEstudiantePG(bd)
	competencias := repository.NuevoCompetenciaPG(bd)
	// La política de visibilidad (qué misiones se ofrecen) es la misma para el motor y para las pantallas.
	visibilidad := repository.PoliticaDeVisibilidad{SoloAdaptables: cfg.SoloMisionesAdaptables}
	contenidoDelMotor := repository.NuevoMotorPG(bd, visibilidad)
	contenidoVisible := repository.NuevoContenidoPG(bd, visibilidad)
	decisiones := repository.NuevoDecisionPG(bd)
	sesiones := repository.NuevoSesionPG(bd)
	importaciones := repository.NuevoImportacionPG(bd)
	carga := repository.NuevoCargaPG(bd)

	// 2. Servicios. `bd` se pasa también como «transaccionador»: es quien abre transacciones.
	// time.Now es el reloj real; las pruebas pasan uno de mentira.
	// ConDiagnostico activa la regla 0 durante las primeras misiones de un alumno (DIAGNOSTICO_MISIONES).
	motor := service.NuevoMotorService(bd, contenidoDelMotor, competencias, decisiones, sesiones, time.Now).
		ConDiagnostico(cfg.MisionesDeDiagnostico)
	sesionService := service.NuevoSesionService(motor, contenidoVisible, sesiones, decisiones, estudiantes)
	catalogo := service.NuevoCatalogoService(motor, contenidoVisible, competencias, estudiantes)
	importacionService := service.NuevoImportacionService(bd, importaciones, carga)

	// Perfiles de la demo: solo existen en el entorno demo. TEMPORAL hasta la Tarea 4.
	var demo *controller.DemoController
	if cfg.Entorno == config.EntornoDemo {
		demo = controller.NuevoDemoController(service.NuevoDemoService(bd, estudiantes, repository.NuevoReinicioPG(bd)))
	}

	// 3. Controllers y 4. router.
	return router.Nuevo(router.Dependencias{
		Demo:             demo,
		Alumno:           controller.NuevoAlumnoController(catalogo, sesionService),
		Admin:            controller.NuevoAdminController(importacionService, cfg.BytesMaximosExcel),
		Salud:            controller.NuevoSaludController(bd.Responde, cfg.Entorno),
		ExisteEstudiante: catalogo.ExisteEstudiante,
		OrigenesCORS:     cfg.OrigenesCORS,
		PatronesCORS:     cfg.PatronesCORS,
	})
}
