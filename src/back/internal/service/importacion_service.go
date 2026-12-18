// Paquete service · importación del banco.
//
// Capa: servicio.
// Responsabilidad: ImportacionService coordina una ejecución completa del importador:
// analizar el archivo, aplicar la regla K15 contra la base, cargar en una transacción y
// dejar constancia en la tabla importacion.
//
// Lo usan DOS entradas: la API (POST /api/admin/importaciones) y la CLI (cmd/importer). Las
// dos llaman a Ejecutar, así que validan y cargan exactamente igual.
package service

import (
	"context"
	"fmt"

	"oddysmedic/internal/config"
	"oddysmedic/internal/importer"
	"oddysmedic/internal/model"
	"oddysmedic/internal/repository"
)

// Límite del historial que se devuelve a la pantalla de administración.
const importacionesEnElHistorial = 50

// SolicitudDeImportacion es lo que se pide al importador.
type SolicitudDeImportacion struct {
	// Archivo es el nombre del .xlsx (solo para el registro).
	Archivo string
	// Contenido es el archivo completo.
	Contenido []byte
	// Modo es «validar» (ensayo, no escribe contenido) o «cargar».
	Modo string
	// Entorno es «demo» o «prod».
	Entorno string
}

// ImportacionService valida y carga bancos de Excel.
type ImportacionService struct {
	transacciones repository.Transaccionador
	importaciones repository.ImportacionRepository
	destino       importer.Destino
}

// NuevoImportacionService construye el servicio de importación.
//
// Parámetros: transacciones; importaciones, el historial y las versiones; destino, dónde se
// guarda el banco.
// Devuelve el servicio listo.
func NuevoImportacionService(transacciones repository.Transaccionador, importaciones repository.ImportacionRepository, destino importer.Destino) *ImportacionService {
	return &ImportacionService{transacciones: transacciones, importaciones: importaciones, destino: destino}
}

// Ejecutar valida un banco y, si se pidió y no hay bloqueos, lo carga.
//
// Parámetros: ctx; solicitud.
// Devuelve la importación registrada, con su estado, sus conteos y el reporte completo.
// Errores:
//   - *model.ErrorDeValidacion: modo o entorno inválidos, o archivo vacío. No se registra.
//   - fallo al registrar en la base.
//
// Un archivo que no es un Excel, un banco con bloqueos o una carga que falla NO son errores
// de esta función: quedan registrados como una importación «Fallida» o «Con bloqueos», y el
// detalle va en el resumen. Así quien sube el archivo siempre recibe un reporte.
// Existe para que cada ejecución quede registrada y para que la carga sea «todo o nada».
func (s *ImportacionService) Ejecutar(ctx context.Context, solicitud SolicitudDeImportacion) (model.Importacion, error) {
	if err := validarSolicitud(solicitud); err != nil {
		return model.Importacion{}, err
	}
	importacion := model.Importacion{
		Archivo: solicitud.Archivo,
		Entorno: solicitud.Entorno,
		Resumen: model.ResumenDeImportacion{Modo: solicitud.Modo, Tablas: []model.ConteoDeTabla{}, Hallazgos: []model.Hallazgo{}},
	}

	// Pasos 1 a 3 y 6: leer, validar, reportar y filtrar por entorno.
	resultado, err := importer.Analizar(solicitud.Contenido, solicitud.Entorno)
	if err != nil {
		importacion.Estado = model.ImportacionFallida
		importacion.Resumen.Mensaje = "No se pudo leer el archivo. Comprueba que sea el banco en formato Excel (.xlsx)."
		return s.importaciones.Registrar(ctx, importacion)
	}

	// Paso 5: proteger versiones (K15). Solo tiene sentido si el resto está limpio.
	plan := importer.Plan{}
	if resultado.Bloqueos() == 0 {
		existentes, err := s.importaciones.VersionesExistentes(ctx)
		if err != nil {
			return model.Importacion{}, err
		}
		// Un banco de examen cita competencias y errores que deben estar ya en la base (D-45).
		recursos := make(map[string]bool, len(existentes[model.TablaRecurso]))
		for clave := range existentes[model.TablaRecurso] {
			recursos[clave] = true
		}
		resultado.ValidarReferencias(recursos)
		if resultado.Bloqueos() == 0 {
			plan = resultado.ProtegerVersiones(existentes)
		}
	}

	conteos := conteosIniciales(resultado)
	switch {
	case resultado.Bloqueos() > 0:
		importacion.Estado = model.ImportacionConBloqueos
		importacion.Resumen.Mensaje = fmt.Sprintf(
			"Hay %d problemas que impiden la carga. Corrígelos en el Excel y vuelve a validar.", resultado.Bloqueos())

	case solicitud.Modo == model.ModoValidar:
		importacion.Estado = model.ImportacionSinBloqueos
		importacion.Resumen.Mensaje = "El banco está listo para cargarse: no hay ningún problema que lo impida."

	default:
		// Paso 4: cargar en una sola transacción.
		cargados, err := s.cargar(ctx, resultado, plan, solicitud.Entorno)
		if err != nil {
			importacion.Estado = model.ImportacionFallida
			importacion.Resumen.Mensaje = "La carga falló y no se guardó nada. Detalle técnico: " + err.Error()
		} else {
			importacion.Estado = model.ImportacionCargada
			importacion.Resumen.Mensaje = "El banco se cargó completo."
			combinarConteos(conteos, cargados)
		}
	}

	importacion.Resumen.Bloqueos = resultado.Bloqueos()
	importacion.Resumen.Avisos = resultado.Avisos()
	importacion.Resumen.Hallazgos = append(importacion.Resumen.Hallazgos, resultado.Hallazgos...)
	importacion.Resumen.Tablas = conteos
	return s.importaciones.Registrar(ctx, importacion)
}

// cargar guarda el banco dentro de una transacción.
//
// Parámetros: ctx; resultado del análisis; plan de K15; entorno.
// Devuelve los conteos por tabla.
// Errores: cualquier fallo de la carga; la transacción se deshace entera.
// Existe para cumplir «toda la carga va en una sola transacción: o entra completa o no
// entra nada» (PDF, sección 8).
func (s *ImportacionService) cargar(ctx context.Context, resultado *importer.Resultado, plan importer.Plan, entorno string) (map[string]*model.ConteoDeTabla, error) {
	var conteos map[string]*model.ConteoDeTabla
	err := s.transacciones.EnTransaccion(ctx, func(ctx context.Context) error {
		cargados, err := importer.Cargar(ctx, s.destino, resultado.Banco, plan, entorno)
		conteos = cargados
		return err
	})
	return conteos, err
}

// Historial devuelve las últimas ejecuciones del importador.
//
// Parámetro: ctx. Devuelve las importaciones de la más reciente a la más antigua.
// Errores: fallo de la base.
// Existe para la sección «historial de cargas» de la pantalla de administración.
func (s *ImportacionService) Historial(ctx context.Context) ([]model.Importacion, error) {
	return s.importaciones.Listar(ctx, importacionesEnElHistorial)
}

// validarSolicitud comprueba el modo, el entorno y que haya un archivo.
//
// Parámetro: solicitud. Devuelve nil si es válida.
// Errores: *model.ErrorDeValidacion con el campo que falla.
func validarSolicitud(solicitud SolicitudDeImportacion) error {
	if solicitud.Modo != model.ModoValidar && solicitud.Modo != model.ModoCargar {
		return model.NuevoErrorDeValidacion("modo",
			fmt.Sprintf("debe ser «%s» o «%s»", model.ModoValidar, model.ModoCargar))
	}
	if err := config.ValidarEntorno(solicitud.Entorno); err != nil {
		return model.NuevoErrorDeValidacion("entorno", err.Error())
	}
	if len(solicitud.Contenido) == 0 {
		return model.NuevoErrorDeValidacion("archivo", "el archivo está vacío")
	}
	return nil
}

// conteosIniciales arma la lista de tablas con lo que se leyó del Excel y lo que el entorno
// dejó fuera.
//
// Parámetro: resultado del análisis. Devuelve un conteo por tabla, en el orden de carga.
func conteosIniciales(resultado *importer.Resultado) []model.ConteoDeTabla {
	conteos := make([]model.ConteoDeTabla, 0, len(importer.TablasEnOrden()))
	for _, tabla := range importer.TablasEnOrden() {
		conteos = append(conteos, model.ConteoDeTabla{
			Tabla: tabla, Leidas: resultado.Leidas[tabla], Omitidas: resultado.Omitidas[tabla],
		})
	}
	return conteos
}

// combinarConteos copia a la lista los resultados de la carga (creadas, actualizadas, sin
// cambios).
//
// Parámetros: conteos, la lista que se completa; cargados, lo que devolvió el cargador.
func combinarConteos(conteos []model.ConteoDeTabla, cargados map[string]*model.ConteoDeTabla) {
	// Se recorre por índice porque `for _, c := range` entrega una COPIA de cada elemento:
	// modificarla no cambiaría la lista.
	for i := range conteos {
		if cargado, hay := cargados[conteos[i].Tabla]; hay {
			conteos[i].Creadas = cargado.Creadas
			conteos[i].Actualizadas = cargado.Actualizadas
			conteos[i].SinCambios = cargado.SinCambios
		}
	}
}
