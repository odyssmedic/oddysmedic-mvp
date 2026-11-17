// Paquete model: las entidades del dominio.
//
// Capa: dominio (≈ las clases @Entity de Java, pero sin anotaciones ni ORM).
// Responsabilidad: describir los datos con los nombres del DER v2, en español. Aquí no hay
// SQL, ni HTTP, ni lógica: solo estructuras, constantes del vocabulario y errores.
//
// Este archivo en concreto: los errores de negocio que cruzan las capas.
//
// Cómo viajan los errores (no hay excepciones en Go):
//
//	repository  devuelve ErrNoEncontrado cuando una consulta no trae filas
//	service     devuelve ErrConflicto o *ErrorDeValidacion cuando se rompe una regla
//	controller  traduce cada uno a un código HTTP (404, 409, 400)
//
// En Java serían excepciones propias más un @ControllerAdvice que las convierte en respuestas.
package model

import (
	"errors"
	"fmt"
)

// ErrNoEncontrado indica que lo pedido no existe (o no es visible para quien lo pide).
// El controller lo convierte en un 404.
var ErrNoEncontrado = errors.New("no encontrado")

// ErrConflicto indica que la operación no es válida en el estado actual: por ejemplo,
// responder una parada que ya se respondió. El controller lo convierte en un 409.
var ErrConflicto = errors.New("la operación no es válida en el estado actual")

// ErrorDeValidacion indica que un dato enviado por el cliente no cumple una regla.
// El controller lo convierte en un 400 y muestra el campo y el mensaje.
type ErrorDeValidacion struct {
	// Campo es el nombre del dato que falló, tal como lo envía el cliente (opcion_id...).
	Campo string
	// Mensaje explica en lenguaje llano qué se esperaba.
	Mensaje string
}

// Error devuelve el texto del error.
//
// Propio de Go: `error` es una interfaz con un solo método, Error() string. Cualquier tipo
// que lo tenga ES un error; no hace falta heredar de nada. En Java sería extender Exception.
func (e *ErrorDeValidacion) Error() string {
	return fmt.Sprintf("%s: %s", e.Campo, e.Mensaje)
}

// NuevoErrorDeValidacion crea un error de validación.
//
// Parámetros: campo, el dato que falló; mensaje, qué se esperaba.
// Devuelve el error listo para devolverse desde un servicio.
// Existe para escribir la validación en una sola línea.
func NuevoErrorDeValidacion(campo, mensaje string) error {
	return &ErrorDeValidacion{Campo: campo, Mensaje: mensaje}
}

// Conflicto crea un error de conflicto con una explicación concreta.
//
// Parámetro: explicacion, qué impide la operación.
// Devuelve un error que sigue siendo reconocible con errors.Is(err, ErrConflicto).
// Existe para que el 409 que recibe el front diga por qué, y no solo «conflicto».
func Conflicto(explicacion string) error {
	// %w envuelve ErrConflicto: el mensaje cambia, pero errors.Is lo sigue encontrando dentro.
	return fmt.Errorf("%s: %w", explicacion, ErrConflicto)
}
