// Programa sembrar_bruno: crea los perfiles de la demo y «juega» como Bruno.
//
// Capa: arranque (punto de entrada).
// Responsabilidad: leer los argumentos, conectar a la base y llamar a sembrador.SembrarBruno, que
// usa la lógica REAL de los servicios y del motor con un reloj simulado. Aquí no hay lógica.
//
// Qué deja en la base: el estudiante «Bruno» con unas 14 misiones completadas en las últimas ~3
// semanas (con su θ, d, decisiones del motor, tiempos y calificaciones), y el perfil «Alumno nuevo»
// vacío. Es DETERMINISTA: la misma semilla y la misma fecha dan el mismo Bruno.
//
// Uso (normalmente a través de scripts/preparar_demo.sh):
//
//	sembrar_bruno                          semilla 29, hoy como fecha de referencia
//	sembrar_bruno -semilla 7 -hoy 2026-03-20 -informe docs/verificacion/evidencia/bruno.md
//
// Falla si Bruno ya tiene progreso (reinícialo antes con scripts/reiniciar_progreso.sh). La base se
// toma de DATABASE_URL, y el territorio y la política de visibilidad (SOLO_MISIONES_ADAPTABLES, por
// defecto activada) igual que la API, para que Bruno solo juegue misiones visibles.
// Código de salida: 0 si todo fue bien, 1 si falló, 2 si los argumentos son inválidos.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"oddysmedic/internal/repository"
	"oddysmedic/internal/sembrador"
)

// Códigos de salida del programa.
const (
	salidaCorrecta    = 0
	salidaConFallos   = 1
	salidaMalUso      = 2
	semillaPorDefecto = 29
	formatoDeFecha    = "2006-01-02"
)

func main() {
	os.Exit(ejecutar(os.Args[1:], os.Stdout, os.Stderr))
}

// ejecutar hace todo el trabajo de la CLI.
//
// Parámetros: argumentos; salida y errores. Devuelve el código de salida.
func ejecutar(argumentos []string, salida, errores io.Writer) int {
	opciones := flag.NewFlagSet("sembrar_bruno", flag.ContinueOnError)
	opciones.SetOutput(errores)
	semilla := opciones.Int64("semilla", semillaPorDefecto, "semilla del generador aleatorio (misma semilla = mismo Bruno)")
	hoyTexto := opciones.String("hoy", "", "fecha de referencia AAAA-MM-DD (por defecto, hoy)")
	territorio := opciones.String("territorio", "TER-ENDO", "territorio del que Bruno elige misiones")
	informe := opciones.String("informe", "", "ruta donde guardar el perfil de Bruno en Markdown (opcional)")
	if err := opciones.Parse(argumentos); err != nil {
		return salidaMalUso
	}
	hoy := time.Now()
	if *hoyTexto != "" {
		fecha, err := time.ParseInLocation(formatoDeFecha, *hoyTexto, time.Local)
		if err != nil {
			fmt.Fprintf(errores, "-hoy debe ser una fecha AAAA-MM-DD: %v\n", err)
			return salidaMalUso
		}
		hoy = fecha
	}
	direccion := os.Getenv("DATABASE_URL")
	if direccion == "" {
		fmt.Fprintln(errores, "Falta la variable de entorno DATABASE_URL (cadena de conexión a PostgreSQL).")
		return salidaMalUso
	}
	// Misma política que la API: por defecto, solo misiones adaptables (el entorno de la demo).
	soloAdaptables := os.Getenv("SOLO_MISIONES_ADAPTABLES") != "false"
	// Y la misma duración del diagnóstico de inicio (DIAGNOSTICO_MISIONES, por defecto 5).
	misionesDeDiagnostico := 5
	if texto := os.Getenv("DIAGNOSTICO_MISIONES"); texto != "" {
		if _, err := fmt.Sscanf(texto, "%d", &misionesDeDiagnostico); err != nil {
			fmt.Fprintf(errores, "DIAGNOSTICO_MISIONES debe ser un número entero: %v\n", err)
			return salidaMalUso
		}
	}

	ctx := context.Background()
	bd, err := repository.Conectar(ctx, direccion)
	if err != nil {
		fmt.Fprintf(errores, "No se pudo conectar a la base: %v\n", err)
		return salidaConFallos
	}
	defer bd.Cerrar()

	reloj := sembrador.NuevoRelojSimulado(hoy)
	deps := sembrador.Construir(bd, repository.PoliticaDeVisibilidad{SoloAdaptables: soloAdaptables}, misionesDeDiagnostico, reloj)
	datos := sembrador.OpcionesPorDefecto(*semilla, hoy)
	datos.Territorio = *territorio
	resumen, err := sembrador.SembrarBruno(ctx, deps, datos)
	if err != nil {
		fmt.Fprintf(errores, "No se pudo sembrar a Bruno: %v\n", err)
		return salidaConFallos
	}

	fmt.Fprint(salida, resumen.Markdown())
	if *informe != "" {
		if err := os.WriteFile(*informe, []byte(resumen.Markdown()), 0o644); err != nil {
			fmt.Fprintf(errores, "No se pudo escribir el informe: %v\n", err)
			return salidaConFallos
		}
	}
	return salidaCorrecta
}
