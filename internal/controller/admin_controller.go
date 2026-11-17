// Paquete controller · administración y salud.
//
// Capa: controlador.
// Responsabilidad: los endpoints de administración (subir y cargar el banco, ver el
// historial) y el de salud. Los de administración pasan por el middleware RequireAdmin.
package controller

import (
	"context"
	"errors"
	"io"
	"net/http"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/model"
	"oddysmedic/internal/service"
)

// Nombres de los campos del formulario multipart de POST /api/admin/importaciones.
const (
	campoArchivo = "archivo"
	campoModo    = "modo"
	campoEntorno = "entorno"
)

// AdminController atiende los endpoints de administración.
type AdminController struct {
	importaciones *service.ImportacionService
	// bytesMaximos es el tamaño máximo del .xlsx que se acepta.
	bytesMaximos int64
}

// NuevoAdminController construye el controller de administración.
//
// Parámetros: importaciones, el servicio; bytesMaximos, el límite del archivo.
func NuevoAdminController(importaciones *service.ImportacionService, bytesMaximos int64) *AdminController {
	return &AdminController{importaciones: importaciones, bytesMaximos: bytesMaximos}
}

// Importar atiende POST /api/admin/importaciones.
//
// Recibe un formulario multipart con tres campos: `archivo` (el .xlsx), `modo` (validar o
// cargar) y `entorno` (demo o prod). Devuelve la importación con su reporte.
// Responde 200 también cuando el banco tiene bloqueos: validar y encontrar problemas es un
// resultado correcto de la operación, no un error HTTP. El estado va en el cuerpo.
func (c *AdminController) Importar(respuesta http.ResponseWriter, peticion *http.Request) {
	// MaxBytesReader corta la lectura si el envío supera el límite.
	peticion.Body = http.MaxBytesReader(respuesta, peticion.Body, c.bytesMaximos)
	archivo, cabecera, err := peticion.FormFile(campoArchivo)
	if err != nil {
		responderError(respuesta, peticion, model.NuevoErrorDeValidacion(campoArchivo,
			"adjunta el banco en formato Excel (.xlsx); puede que el archivo sea demasiado grande"))
		return
	}
	// defer: el archivo temporal se cierra al salir de la función, pase lo que pase.
	defer archivo.Close()

	contenido, err := io.ReadAll(archivo)
	if err != nil {
		responderError(respuesta, peticion, model.NuevoErrorDeValidacion(campoArchivo, "no se pudo leer el archivo enviado"))
		return
	}

	importacion, err := c.importaciones.Ejecutar(peticion.Context(), service.SolicitudDeImportacion{
		Archivo:   cabecera.Filename,
		Contenido: contenido,
		Modo:      peticion.FormValue(campoModo),
		Entorno:   peticion.FormValue(campoEntorno),
	})
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	responderJSON(respuesta, http.StatusOK, importacionDTO(importacion, true))
}

// Historial atiende GET /api/admin/importaciones: las últimas ejecuciones.
//
// Devuelve cada importación con sus conteos por tabla, pero sin la lista de hallazgos (que
// puede tener cientos de líneas por ejecución).
func (c *AdminController) Historial(respuesta http.ResponseWriter, peticion *http.Request) {
	historial, err := c.importaciones.Historial(peticion.Context())
	if err != nil {
		responderError(respuesta, peticion, err)
		return
	}
	cuerpo := dto.Importaciones{Importaciones: make([]dto.Importacion, 0, len(historial))}
	for _, importacion := range historial {
		cuerpo.Importaciones = append(cuerpo.Importaciones, importacionDTO(importacion, false))
	}
	responderJSON(respuesta, http.StatusOK, cuerpo)
}

// importacionDTO convierte una importación del dominio en su DTO.
//
// Parámetros: importacion; conHallazgos, si se incluye el reporte línea a línea.
// Existe aquí (y no en un servicio) porque es pura traducción de forma, sin decisiones.
func importacionDTO(importacion model.Importacion, conHallazgos bool) dto.Importacion {
	resumen := importacion.Resumen
	resultado := dto.Importacion{
		ID: importacion.ID, Archivo: importacion.Archivo, Entorno: importacion.Entorno, Modo: resumen.Modo,
		Estado: importacion.Estado, Mensaje: resumen.Mensaje, Bloqueos: resumen.Bloqueos, Avisos: resumen.Avisos,
		CreadoEn:  importacion.CreadoEn,
		Tablas:    make([]dto.ConteoDeTabla, 0, len(resumen.Tablas)),
		Hallazgos: []dto.Hallazgo{},
	}
	for _, tabla := range resumen.Tablas {
		// Las dos estructuras tienen los mismos campos en el mismo orden, así que Go permite
		// convertir una en otra directamente.
		resultado.Tablas = append(resultado.Tablas, dto.ConteoDeTabla(tabla))
	}
	if conHallazgos {
		for _, hallazgo := range resumen.Hallazgos {
			resultado.Hallazgos = append(resultado.Hallazgos, dto.Hallazgo(hallazgo))
		}
	}
	return resultado
}

// SaludController atiende el endpoint de salud.
type SaludController struct {
	// responde comprueba que la base de datos contesta.
	responde func(ctx context.Context) error
	entorno  string
}

// NuevoSaludController construye el controller de salud.
//
// Parámetros: responde, la comprobación de la base; entorno, para informarlo.
func NuevoSaludController(responde func(ctx context.Context) error, entorno string) *SaludController {
	return &SaludController{responde: responde, entorno: entorno}
}

// Salud atiende GET /api/salud.
//
// Responde 200 si la API y su base están disponibles, y 503 si la base no contesta. Lo usa
// docker compose para saber cuándo puede arrancar el front.
func (c *SaludController) Salud(respuesta http.ResponseWriter, peticion *http.Request) {
	if err := c.responde(peticion.Context()); err != nil {
		// Si el cliente canceló la petición no hay nada que informar.
		if errors.Is(err, context.Canceled) {
			return
		}
		responderJSON(respuesta, http.StatusServiceUnavailable, dto.Salud{Estado: "sin base de datos", Entorno: c.entorno})
		return
	}
	responderJSON(respuesta, http.StatusOK, dto.Salud{Estado: "ok", Entorno: c.entorno})
}
