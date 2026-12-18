// Programa api: el servidor HTTP de OddysMedic.
//
// Capa: arranque (punto de entrada).
// Responsabilidad: leer la configuración, conectar a la base, aplicar migraciones, construir
// los objetos de la aplicación «a mano» y dejar el servidor escuchando.
//
// Equivalente en Java/Spring: la clase con @SpringBootApplication más el contenedor de
// inyección de dependencias. Aquí no hay contenedor ni anotaciones: cada objeto se crea con
// su constructor y se le pasa lo que necesita. Se lee de arriba abajo, sin magia.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"oddysmedic/internal/config"
	"oddysmedic/internal/repository"
)

// Plazos del servidor. Con nombre para que no haya números sueltos.
const (
	plazoDeArranque      = 30 * time.Second // conectar a la base y migrar
	plazoDeCierre        = 10 * time.Second // terminar las peticiones en curso al apagar
	plazoLecturaCabecera = 10 * time.Second // protege de clientes que nunca terminan de enviar
)

// main es el punto de entrada. Solo delega en ejecutar y traduce su error en un código de
// salida, porque main no puede devolver errores.
func main() {
	if err := ejecutar(); err != nil {
		slog.Error("la API se detuvo por un error", "error", err)
		os.Exit(1)
	}
}

// ejecutar arranca la aplicación y bloquea hasta que el proceso recibe la orden de apagarse.
//
// No recibe parámetros (lee la configuración del entorno).
// Devuelve nil si se apagó de forma ordenada.
// Errores: configuración inválida, base inalcanzable, migración fallida o puerto ocupado.
// Existe separada de main para poder usar `defer` y devolver errores con normalidad.
func ejecutar() error {
	cfg, err := config.Cargar()
	if err != nil {
		return fmt.Errorf("cargar la configuración: %w", err)
	}

	// ctx se cancela cuando llega Ctrl+C o la señal de apagado de Docker. Los contextos son
	// la forma de Go de propagar «hay que parar» por toda la cadena de llamadas.
	ctx, detenerSenales := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer detenerSenales()

	ctxArranque, cancelarArranque := context.WithTimeout(ctx, plazoDeArranque)
	defer cancelarArranque()

	if cfg.MigrarAlIniciar {
		if err := repository.Migrar(cfg.URLBaseDeDatos); err != nil {
			return fmt.Errorf("migrar el esquema: %w", err)
		}
		slog.Info("esquema de base de datos al día")
	}

	bd, err := repository.Conectar(ctxArranque, cfg.URLBaseDeDatos)
	if err != nil {
		return fmt.Errorf("conectar a la base de datos: %w", err)
	}
	defer bd.Cerrar()

	servidor := &http.Server{
		Addr:              ":" + cfg.Puerto,
		Handler:           construirAplicacion(cfg, bd),
		ReadHeaderTimeout: plazoLecturaCabecera,
	}
	return servirHastaLaSenal(ctx, servidor, cfg)
}

// servirHastaLaSenal pone el servidor a escuchar y lo apaga con orden cuando ctx se cancela.
//
// Parámetros: ctx, que se cancela con la señal de apagado; servidor; cfg, solo para el log.
// Devuelve nil tras un apagado limpio.
// Errores: el puerto está ocupado, o el cierre no terminó dentro del plazo.
// Existe para que un `docker compose down` no corte peticiones a la mitad.
func servirHastaLaSenal(ctx context.Context, servidor *http.Server, cfg config.Config) error {
	errorDelServidor := make(chan error, 1)

	// `go` lanza la función en una goroutine: un hilo ligero que corre en paralelo.
	// ListenAndServe bloquea, así que va aparte para que esta función pueda esperar la señal.
	// En Java sería enviar la tarea a un ExecutorService.
	go func() {
		slog.Info("API escuchando", "puerto", cfg.Puerto, "entorno", cfg.Entorno)
		errorDelServidor <- servidor.ListenAndServe()
	}()

	// select espera a lo primero que ocurra: que el servidor falle o que llegue la señal.
	select {
	case err := <-errorDelServidor:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("servidor HTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		slog.Info("señal de apagado recibida; cerrando")
	}

	ctxCierre, cancelarCierre := context.WithTimeout(context.Background(), plazoDeCierre)
	defer cancelarCierre()
	if err := servidor.Shutdown(ctxCierre); err != nil {
		return fmt.Errorf("apagar el servidor: %w", err)
	}
	return nil
}
