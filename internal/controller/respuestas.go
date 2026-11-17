// Paquete controller: los manejadores HTTP.
//
// Capa: controlador (≈ las clases @RestController de Spring).
// Responsabilidad: traducir entre HTTP y los servicios, y nada más. Un controller:
//
//  1. lee la petición (parámetros de la ruta, cuerpo JSON, archivo subido);
//  2. llama a UN método de un servicio;
//  3. escribe la respuesta (JSON y código de estado).
//
// Un controller no contiene reglas de negocio ni SQL. Si aquí aparece un `if` que decide
// algo del dominio, ese `if` va en el servicio.
//
// Este archivo en concreto: las utilidades compartidas para leer y responder JSON, y la
// traducción de errores del dominio a códigos HTTP (≈ un @ControllerAdvice).
package controller

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/model"
)

// bytesMaximosDeJSON limita el tamaño de un cuerpo JSON: ninguna petición del alumno
// necesita más, y así un envío enorme no agota la memoria.
const bytesMaximosDeJSON = 64 << 10 // 64 KiB

// Códigos de error estables que el front puede reconocer.
const (
	codigoNoEncontrado = "no_encontrado"
	codigoConflicto    = "conflicto"
	codigoValidacion   = "validacion"
	codigoInterno      = "error_interno"
)

// responderJSON escribe un objeto como JSON con el código de estado indicado.
//
// Parámetros: respuesta; estado HTTP; cuerpo, cualquier estructura con etiquetas json.
// No devuelve nada. Si no se puede escribir (el cliente cerró la conexión), lo anota en el log.
func responderJSON(respuesta http.ResponseWriter, estado int, cuerpo any) {
	respuesta.Header().Set("Content-Type", "application/json; charset=utf-8")
	respuesta.WriteHeader(estado)
	if err := json.NewEncoder(respuesta).Encode(cuerpo); err != nil {
		slog.Warn("no se pudo escribir la respuesta", "error", err)
	}
}

// responderError traduce un error de la aplicación a una respuesta HTTP.
//
// Parámetros: respuesta; peticion (para el log); err, el error devuelto por un servicio.
// No devuelve nada.
// Existe para que TODOS los endpoints respondan igual ante el mismo tipo de error:
//
//	*model.ErrorDeValidacion → 400, con el campo que falló
//	model.ErrNoEncontrado    → 404
//	model.ErrConflicto       → 409, con la explicación
//	cualquier otro           → 500, sin detalles (el detalle va al log, no al cliente)
func responderError(respuesta http.ResponseWriter, peticion *http.Request, err error) {
	var deValidacion *model.ErrorDeValidacion
	switch {
	// errors.As / errors.Is miran también dentro de los errores envueltos con %w.
	case errors.As(err, &deValidacion):
		responderJSON(respuesta, http.StatusBadRequest,
			dto.Error{Codigo: codigoValidacion, Mensaje: deValidacion.Mensaje, Campo: deValidacion.Campo})
	case errors.Is(err, model.ErrNoEncontrado):
		responderJSON(respuesta, http.StatusNotFound,
			dto.Error{Codigo: codigoNoEncontrado, Mensaje: "No encontramos lo que buscas."})
	case errors.Is(err, model.ErrConflicto):
		responderJSON(respuesta, http.StatusConflict,
			dto.Error{Codigo: codigoConflicto, Mensaje: mensajeDeConflicto(err)})
	default:
		slog.Error("error al atender la petición", "ruta", peticion.URL.Path, "error", err)
		responderJSON(respuesta, http.StatusInternalServerError,
			dto.Error{Codigo: codigoInterno, Mensaje: "Ocurrió un problema inesperado. Inténtalo de nuevo."})
	}
}

// mensajeDeConflicto extrae la explicación escrita para el alumno de un error de conflicto.
//
// Parámetro: err, creado con model.Conflicto y quizá envuelto por las capas intermedias.
// Devuelve la explicación más cercana al origen, con mayúscula inicial.
// Existe porque las capas agregan contexto técnico al envolver («registrar la respuesta: …»)
// y eso no debe llegar a la pantalla.
func mensajeDeConflicto(err error) string {
	explicacion := "La operación no es válida en este momento."
	// errors.Unwrap devuelve el error que hay dentro de otro; se baja hasta el que envuelve
	// directamente a ErrConflicto, que es el que escribió model.Conflicto.
	for actual := err; actual != nil; actual = errors.Unwrap(actual) {
		if errors.Unwrap(actual) == model.ErrConflicto {
			texto := actual.Error()
			sufijo := ": " + model.ErrConflicto.Error()
			if len(texto) > len(sufijo) {
				explicacion = texto[:len(texto)-len(sufijo)]
			}
		}
	}
	return mayusculaInicial(explicacion) + "."
}

// mayusculaInicial pone en mayúscula la primera letra de un texto.
func mayusculaInicial(texto string) string {
	letras := []rune(texto) // []rune permite tratar bien las letras con tilde
	if len(letras) == 0 {
		return texto
	}
	if letras[0] >= 'a' && letras[0] <= 'z' {
		letras[0] -= 'a' - 'A'
	}
	return string(letras)
}

// leerJSON lee el cuerpo de la petición y lo convierte en una estructura.
//
// Parámetros: respuesta y peticion; destino, un puntero a la estructura que se quiere llenar.
// Devuelve nil si el cuerpo era un JSON válido para esa estructura.
// Errores: *model.ErrorDeValidacion si el cuerpo no es JSON, es demasiado grande o trae un
// campo desconocido.
// Existe para validar la forma de la entrada en un solo lugar.
func leerJSON(respuesta http.ResponseWriter, peticion *http.Request, destino any) error {
	peticion.Body = http.MaxBytesReader(respuesta, peticion.Body, bytesMaximosDeJSON)
	decodificador := json.NewDecoder(peticion.Body)
	// Un campo que no existe en el DTO suele ser un error de quien llama (un nombre mal
	// escrito): es mejor decirlo que ignorarlo en silencio.
	decodificador.DisallowUnknownFields()
	if err := decodificador.Decode(destino); err != nil {
		return model.NuevoErrorDeValidacion("cuerpo", "el cuerpo de la petición no es un JSON válido para esta operación")
	}
	return nil
}
