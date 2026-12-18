package sembrador

import "time"

// RelojSimulado es un reloj que solo avanza cuando se le dice. El sembrador se lo entrega a los
// servicios (MotorService recibe una función `func() time.Time`) para que las sesiones de Bruno
// tengan fechas y horas de las últimas semanas SIN tocar timestamps con SQL: el servicio sigue
// ejecutando exactamente la misma lógica que en producción y solo cambia «qué hora es».
//
// Equivalente en Java: un java.time.Clock fijo (Clock.fixed) que se va moviendo.
type RelojSimulado struct {
	ahora time.Time
}

// NuevoRelojSimulado crea un reloj detenido en una hora.
//
// Parámetro: inicio, la hora de partida. Devuelve el reloj.
func NuevoRelojSimulado(inicio time.Time) *RelojSimulado {
	return &RelojSimulado{ahora: inicio}
}

// Ahora devuelve la hora del reloj. Es lo que se le pasa a los servicios como su «reloj».
func (r *RelojSimulado) Ahora() time.Time {
	return r.ahora
}

// Fijar pone el reloj en una hora. Parámetro: hora. Solo debe usarse hacia adelante: las
// sesiones se juegan en orden cronológico.
func (r *RelojSimulado) Fijar(hora time.Time) {
	r.ahora = hora
}

// Avanzar mueve el reloj hacia adelante. Parámetro: duracion.
func (r *RelojSimulado) Avanzar(duracion time.Duration) {
	r.ahora = r.ahora.Add(duracion)
}
