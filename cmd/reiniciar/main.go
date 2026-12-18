// Programa reiniciar: borra TODO el progreso de los alumnos y devuelve cada variante a su
// calibración inicial, sin tocar el contenido cargado del banco.
//
// Capa: arranque (punto de entrada).
// Responsabilidad: leer los argumentos, mostrar qué se va a borrar, pedir confirmación y llamar
// a ReinicioService. Aquí no hay lógica de negocio.
//
// Qué borra: estudiantes, sesiones, intentos, niveles de competencia (θ, n), decisiones del
// motor y calificaciones de sesión. Qué restaura: dificultad_motor (según la dificultad
// editorial y si la variante es guiada) y n_respuestas = 0. Qué NO toca: casos, eventos,
// preguntas, variantes (su contenido), misiones, reglas ni el historial de importaciones.
//
// Uso (normalmente a través de scripts/reiniciar_progreso.sh, que ya apunta a la base de la demo):
//
//	reiniciar            muestra lo que borraría y pide escribir REINICIAR para continuar
//	reiniciar -si        no pregunta (para scripts)
//
// La base se toma de la variable DATABASE_URL. Código de salida: 0 si terminó o si el usuario
// canceló, 1 si falló, 2 si los argumentos o el entorno son inválidos.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"oddysmedic/internal/model"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// Códigos de salida del programa.
const (
	salidaCorrecta  = 0
	salidaConFallos = 1
	salidaMalUso    = 2
)

// palabraDeConfirmacion es lo que hay que escribir para que el borrado siga adelante.
const palabraDeConfirmacion = "REINICIAR"

// main traduce el resultado de ejecutar en un código de salida.
func main() {
	os.Exit(ejecutar(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// ejecutar hace todo el trabajo de la CLI.
//
// Parámetros: argumentos; entrada, de donde se lee la confirmación; salida y errores.
// Devuelve el código de salida.
// Existe separada de main para poder probarla y para usar `defer` con normalidad.
func ejecutar(argumentos []string, entrada io.Reader, salida, errores io.Writer) int {
	opciones := flag.NewFlagSet("reiniciar", flag.ContinueOnError)
	opciones.SetOutput(errores)
	sinPreguntar := opciones.Bool("si", false, "no pedir confirmación")
	if err := opciones.Parse(argumentos); err != nil {
		return salidaMalUso
	}
	direccion := os.Getenv("DATABASE_URL")
	if direccion == "" {
		fmt.Fprintln(errores, "Falta la variable de entorno DATABASE_URL (cadena de conexión a PostgreSQL).")
		return salidaMalUso
	}

	ctx := context.Background()
	bd, err := repository.Conectar(ctx, direccion)
	if err != nil {
		fmt.Fprintf(errores, "No se pudo conectar a la base: %v\n", err)
		return salidaConFallos
	}
	defer bd.Cerrar()
	reinicio := service.NuevoReinicioService(bd, repository.NuevoReinicioPG(bd))

	hay, err := reinicio.Resumen(ctx)
	if err != nil {
		fmt.Fprintf(errores, "No se pudo contar el progreso: %v\n", err)
		return salidaConFallos
	}
	fmt.Fprintf(salida, "Base: %s\n", describirBase(direccion))
	fmt.Fprintf(salida, "Se borrará TODO el progreso de los alumnos: %d estudiantes, %d sesiones, %d respuestas,\n"+
		"%d niveles de competencia, %d decisiones del motor y %d calificaciones.\n",
		hay.Estudiantes, hay.Sesiones, hay.Intentos, hay.Niveles, hay.Decisiones, hay.Calificaciones)
	fmt.Fprintln(salida, "Cada variante vuelve a su dificultad inicial con n_respuestas = 0. El contenido cargado no se toca.")

	if !*sinPreguntar && !confirmado(entrada, salida) {
		fmt.Fprintln(salida, "Cancelado: no se cambió nada.")
		return salidaCorrecta
	}

	resultado, err := reinicio.Reiniciar(ctx)
	if err != nil {
		fmt.Fprintf(errores, "El reinicio falló y no se cambió nada: %v\n", err)
		return salidaConFallos
	}
	imprimirResultado(salida, resultado)
	return salidaCorrecta
}

// confirmado pregunta si se debe seguir y lee la respuesta.
//
// Parámetros: entrada, de donde se lee; salida, donde se pregunta.
// Devuelve true solo si se escribió exactamente REINICIAR (cualquier otra cosa cancela).
func confirmado(entrada io.Reader, salida io.Writer) bool {
	fmt.Fprintf(salida, "Escribe %s para continuar: ", palabraDeConfirmacion)
	respuesta, _ := bufio.NewReader(entrada).ReadString('\n')
	return strings.TrimSpace(respuesta) == palabraDeConfirmacion
}

// imprimirResultado cuenta lo que hizo el reinicio.
func imprimirResultado(salida io.Writer, resultado model.ResultadoDelReinicio) {
	borrado := resultado.Borrado
	fmt.Fprintf(salida, "Listo. Se borraron %d estudiantes, %d sesiones, %d respuestas, %d niveles, %d decisiones y %d calificaciones.\n",
		borrado.Estudiantes, borrado.Sesiones, borrado.Intentos, borrado.Niveles, borrado.Decisiones, borrado.Calificaciones)
	fmt.Fprintf(salida, "%d variantes volvieron a su dificultad inicial con n_respuestas = 0.\n", resultado.VariantesRestauradas)
}

// describirBase resume a qué base se va a conectar, SIN mostrar la contraseña.
//
// Parámetro: direccion, la cadena de conexión. Devuelve «servidor:puerto/base».
func describirBase(direccion string) string {
	partes, err := url.Parse(direccion)
	if err != nil {
		return "(dirección no interpretable)"
	}
	return partes.Host + partes.Path
}
