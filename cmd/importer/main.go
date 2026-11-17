// Programa importer: valida o carga un banco de Excel desde la línea de comandos.
//
// Capa: arranque (punto de entrada).
// Responsabilidad: leer los argumentos, construir ImportacionService y mostrar el reporte.
// Usa EL MISMO servicio que la API (POST /api/admin/importaciones): aquí no hay lógica de
// importación, solo entrada y salida por consola.
//
// Uso:
//
//	importer -archivo docs/banco.xlsx                       valida (no escribe contenido)
//	importer -archivo docs/banco.xlsx -modo cargar          valida y, si no hay bloqueos, carga
//	importer -archivo docs/banco.xlsx -modo cargar -entorno prod
//
// La base se toma de la variable DATABASE_URL. Código de salida: 0 si todo fue bien, 1 si
// hay bloqueos o la carga falló, 2 si los argumentos son inválidos.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// Códigos de salida del programa.
const (
	salidaCorrecta  = 0
	salidaConFallos = 1
	salidaMalUso    = 2
	avisosMostrados = 20 // los avisos pueden ser cientos: se muestran los primeros
)

// main traduce el resultado de ejecutar en un código de salida.
func main() {
	os.Exit(ejecutar(os.Args[1:], os.Stdout, os.Stderr))
}

// ejecutar hace todo el trabajo de la CLI.
//
// Parámetros: argumentos de la línea de comandos; salida y errores, donde escribir.
// Devuelve el código de salida.
// Existe separada de main para poder probarla y para usar `defer` con normalidad.
func ejecutar(argumentos []string, salida, errores io.Writer) int {
	// El paquete flag de la biblioteca estándar interpreta los argumentos «-nombre valor».
	opciones := flag.NewFlagSet("importer", flag.ContinueOnError)
	opciones.SetOutput(errores)
	archivo := opciones.String("archivo", "", "ruta del banco en formato .xlsx (obligatorio)")
	modo := opciones.String("modo", model.ModoValidar, "validar (no escribe contenido) o cargar")
	entorno := opciones.String("entorno", config.EntornoDemo, "demo (carga todo) o prod (solo lo validado)")
	if err := opciones.Parse(argumentos); err != nil {
		return salidaMalUso
	}
	if *archivo == "" {
		fmt.Fprintln(errores, "Falta indicar el archivo: importer -archivo docs/banco.xlsx")
		return salidaMalUso
	}

	contenido, err := os.ReadFile(*archivo)
	if err != nil {
		fmt.Fprintf(errores, "No se pudo leer %s: %v\n", *archivo, err)
		return salidaMalUso
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fmt.Fprintln(errores, "Falta la variable de entorno DATABASE_URL (cadena de conexión a PostgreSQL).")
		return salidaMalUso
	}

	ctx := context.Background()
	if err := repository.Migrar(url); err != nil {
		fmt.Fprintf(errores, "No se pudo preparar el esquema: %v\n", err)
		return salidaConFallos
	}
	bd, err := repository.Conectar(ctx, url)
	if err != nil {
		fmt.Fprintf(errores, "No se pudo conectar a la base: %v\n", err)
		return salidaConFallos
	}
	defer bd.Cerrar()

	// La misma construcción que hace la API en cmd/api/aplicacion.go.
	importaciones := service.NuevoImportacionService(bd, repository.NuevoImportacionPG(bd), repository.NuevoCargaPG(bd))
	importacion, err := importaciones.Ejecutar(ctx, service.SolicitudDeImportacion{
		Archivo: filepath.Base(*archivo), Contenido: contenido, Modo: *modo, Entorno: *entorno,
	})
	if err != nil {
		var deValidacion *model.ErrorDeValidacion
		if errors.As(err, &deValidacion) {
			fmt.Fprintf(errores, "Argumento inválido (%s): %s\n", deValidacion.Campo, deValidacion.Mensaje)
			return salidaMalUso
		}
		fmt.Fprintf(errores, "La importación no se pudo ejecutar: %v\n", err)
		return salidaConFallos
	}

	imprimirReporte(salida, importacion)
	if importacion.Estado == model.ImportacionConBloqueos || importacion.Estado == model.ImportacionFallida {
		return salidaConFallos
	}
	return salidaCorrecta
}

// imprimirReporte escribe el resultado en texto, con el formato del ejemplo del PDF:
//
//	BLOQUEA  PREGUNTAS  fila 14  PRE-0014-v01  K06  No tiene ninguna opción marcada como correcta.
//
// Parámetros: salida; importacion. No devuelve nada.
func imprimirReporte(salida io.Writer, importacion model.Importacion) {
	resumen := importacion.Resumen
	fmt.Fprintf(salida, "Archivo: %s · entorno: %s · modo: %s\n", importacion.Archivo, importacion.Entorno, resumen.Modo)
	fmt.Fprintf(salida, "Resultado: %s. %s\n", importacion.Estado, resumen.Mensaje)
	fmt.Fprintf(salida, "Bloqueos: %d · avisos: %d\n\n", resumen.Bloqueos, resumen.Avisos)

	avisos := 0
	for _, hallazgo := range resumen.Hallazgos {
		if hallazgo.Severidad == model.SeveridadAviso {
			avisos++
			if avisos > avisosMostrados {
				continue
			}
		}
		fmt.Fprintf(salida, "%-8s %-18s fila %-4d %-14s %-11s %s\n",
			hallazgo.Severidad, hallazgo.Hoja, hallazgo.Fila, hallazgo.Clave, hallazgo.Regla, hallazgo.Mensaje)
	}
	if avisos > avisosMostrados {
		fmt.Fprintf(salida, "... y %d avisos más.\n", avisos-avisosMostrados)
	}

	fmt.Fprintf(salida, "\n%-20s %7s %8s %12s %12s %9s\n", "tabla", "leídas", "creadas", "actualizadas", "sin cambios", "omitidas")
	for _, tabla := range resumen.Tablas {
		fmt.Fprintf(salida, "%-20s %7d %8d %12d %12d %9d\n",
			tabla.Tabla, tabla.Leidas, tabla.Creadas, tabla.Actualizadas, tabla.SinCambios, tabla.Omitidas)
	}
}
