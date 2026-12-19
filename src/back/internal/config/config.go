// Paquete config: la configuración de la aplicación.
//
// Capa: configuración.
// Responsabilidad: leer las variables de entorno UNA vez al arrancar, validarlas y
// entregarlas como una estructura con tipos. El resto del código nunca llama a os.Getenv.
//
// Equivalente en Java/Spring: una clase @ConfigurationProperties que se llena desde
// application.properties o desde variables de entorno.
package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Valores por defecto. Están aquí con nombre para que no haya números ni textos sueltos.
const (
	puertoPorDefecto  = "8080"
	entornoPorDefecto = EntornoDemo
	// Sin CORS_ORIGENES solo se autoriza el front local (nunca «*»).
	origenCORSPorDefecto = "http://localhost:5173,http://127.0.0.1:5173"
	megasExcelPorDefecto = 20
	bytesPorMega         = 1 << 20 // 1 048 576: desplazar 1 veinte bits a la izquierda es 2^20
	migrarPorDefecto     = true
	variableBaseDeDatos  = "DATABASE_URL"
	variablePuerto       = "PUERTO"
	// PORT la define la plataforma (Render); manda sobre PUERTO.
	variablePuertoDePlataforma = "PORT"
	variableEntorno            = "ENTORNO"
	variableOrigenesCORS       = "CORS_ORIGENES"
	variablePatronesCORS       = "CORS_PATRON_PREVIEW"
	variableMigrar             = "MIGRAR_AL_INICIAR"
	variableMegasExcel         = "TAMANO_MAXIMO_EXCEL_MB"
	variableSoloAdaptables     = "SOLO_MISIONES_ADAPTABLES"
	variableDiagnostico        = "DIAGNOSTICO_MISIONES"
	diagnosticoPorDefecto      = 5
	separadorDeOrigenes        = ","
)

// Entornos válidos. Deciden qué contenido se puede cargar (regla 6 del importador):
// en demo entra todo; en prod, solo lo validado y que no sea de demostración.
const (
	EntornoDemo = "demo"
	EntornoProd = "prod"
)

// Config reúne todo lo que la aplicación necesita saber de su entorno.
type Config struct {
	// URLBaseDeDatos es la cadena de conexión a PostgreSQL (postgres://usuario:clave@host:puerto/base).
	URLBaseDeDatos string
	// Puerto en el que escucha el servidor HTTP.
	Puerto string
	// Entorno por defecto de la API: "demo" o "prod".
	Entorno string
	// OrigenesCORS son las direcciones del front que pueden llamar a la API desde un navegador.
	OrigenesCORS []string
	// PatronesCORS autorizan además direcciones que cambian en cada despliegue (las «preview» de
	// Vercel): un «*» en la primera parte del dominio, p. ej. https://oddysmedic-mvp-*-equipo.vercel.app.
	PatronesCORS []string
	// MigrarAlIniciar indica si la API aplica las migraciones pendientes al arrancar.
	MigrarAlIniciar bool
	// BytesMaximosExcel es el tamaño máximo del .xlsx que acepta la pantalla de carga.
	BytesMaximosExcel int64
	// SoloMisionesAdaptables: si es true, solo se ofrecen las misiones que tienen al menos una
	// casilla con 2 o más variantes permitidas (ver repository.PoliticaDeVisibilidad). Por
	// defecto está activada en el entorno demo y desactivada en prod.
	SoloMisionesAdaptables bool
	// MisionesDeDiagnostico: mientras el alumno tenga menos misiones completadas que esto, el motor
	// recomienda con la regla 0 (diagnóstico). 0 la desactiva. Por defecto 5 (D-44).
	MisionesDeDiagnostico int
}

// Cargar lee las variables de entorno y devuelve la configuración validada.
//
// No recibe parámetros: su única entrada es el entorno del proceso.
// Devuelve la configuración lista para usar.
// Errores: falta DATABASE_URL, el entorno no es "demo" ni "prod", o un número o booleano
// está mal escrito. El mensaje dice qué variable corregir.
// Existe para fallar al arrancar con un mensaje claro, y no a media petición.
func Cargar() (Config, error) {
	cfg := Config{
		URLBaseDeDatos: os.Getenv(variableBaseDeDatos),
		Puerto:         valorO(variablePuertoDePlataforma, valorO(variablePuerto, puertoPorDefecto)),
		Entorno:        valorO(variableEntorno, entornoPorDefecto),
		OrigenesCORS:   normalizarOrigenes(separarLista(valorO(variableOrigenesCORS, origenCORSPorDefecto))),
		PatronesCORS:   normalizarOrigenes(separarLista(os.Getenv(variablePatronesCORS))),
	}

	if cfg.URLBaseDeDatos == "" {
		return Config{}, fmt.Errorf("falta la variable de entorno %s (cadena de conexión a PostgreSQL)", variableBaseDeDatos)
	}
	if err := ValidarEntorno(cfg.Entorno); err != nil {
		return Config{}, fmt.Errorf("variable %s: %w", variableEntorno, err)
	}
	for _, patron := range cfg.PatronesCORS {
		if !patronDeOrigenValido.MatchString(patron) {
			return Config{}, fmt.Errorf("variable %s: el patrón %q no es válido: usa la forma https://nombre-*.vercel.app "+
				"(un «*» solo en la primera parte del dominio y con texto fijo, para no autorizar cualquier sitio)",
				variablePatronesCORS, patron)
		}
	}

	migrar, err := booleanoO(variableMigrar, migrarPorDefecto)
	if err != nil {
		return Config{}, err
	}
	cfg.MigrarAlIniciar = migrar

	megas, err := enteroO(variableMegasExcel, megasExcelPorDefecto)
	if err != nil {
		return Config{}, err
	}
	cfg.BytesMaximosExcel = int64(megas) * bytesPorMega

	// Por defecto, solo misiones adaptables en demo; la variable permite cambiarlo en cualquier entorno.
	soloAdaptables, err := booleanoO(variableSoloAdaptables, cfg.Entorno == EntornoDemo)
	if err != nil {
		return Config{}, err
	}
	cfg.SoloMisionesAdaptables = soloAdaptables

	diagnostico, err := enteroNoNegativoO(variableDiagnostico, diagnosticoPorDefecto)
	if err != nil {
		return Config{}, err
	}
	cfg.MisionesDeDiagnostico = diagnostico

	return cfg, nil
}

// patronDeOrigenValido exige «https://», un «*» solo en la primera parte del dominio y algo de texto
// fijo en ella: «https://*.vercel.app» autorizaría cualquier proyecto de Vercel y se rechaza.
var patronDeOrigenValido = regexp.MustCompile(`^https://([a-z0-9-]+\*[a-z0-9*-]*|\*[a-z0-9*-]*[a-z0-9][a-z0-9*-]*)(\.[a-z0-9-]+)+$`)

// normalizarOrigenes quita la barra final y pasa a minúsculas: el navegador envía el origen así
// (https://app.vercel.app), y al copiar la dirección es fácil pegarla con «/» al final.
func normalizarOrigenes(origenes []string) []string {
	for i, origen := range origenes {
		origenes[i] = strings.ToLower(strings.TrimRight(origen, "/"))
	}
	return origenes
}

// ValidarEntorno comprueba que un entorno sea uno de los dos permitidos.
//
// Parámetro: entorno, el texto recibido ("demo", "prod" u otro).
// Devuelve nil si es válido.
// Errores: cualquier otro valor.
// Existe porque el entorno llega de tres sitios (variable, CLI y formulario web) y los tres
// deben aceptar exactamente lo mismo.
func ValidarEntorno(entorno string) error {
	if entorno != EntornoDemo && entorno != EntornoProd {
		return fmt.Errorf("el entorno debe ser %q o %q, y llegó %q", EntornoDemo, EntornoProd, entorno)
	}
	return nil
}

// valorO devuelve el valor de una variable de entorno, o el valor por defecto si está vacía.
//
// Parámetros: nombre de la variable y su valor por defecto.
// Devuelve el texto a usar. No da errores.
// Existe para no repetir el mismo `if` por cada variable opcional.
func valorO(nombre, porDefecto string) string {
	if valor := strings.TrimSpace(os.Getenv(nombre)); valor != "" {
		return valor
	}
	return porDefecto
}

// booleanoO lee una variable de entorno como verdadero o falso.
//
// Parámetros: nombre de la variable y su valor por defecto.
// Devuelve el booleano leído, o el de por defecto si la variable no existe.
// Errores: el texto no es un booleano reconocible (true, false, 1, 0...).
// Existe para que un "ture" mal escrito detenga el arranque en vez de leerse como falso.
func booleanoO(nombre string, porDefecto bool) (bool, error) {
	texto := strings.TrimSpace(os.Getenv(nombre))
	if texto == "" {
		return porDefecto, nil
	}
	valor, err := strconv.ParseBool(texto)
	if err != nil {
		// %w envuelve el error original: quien lo reciba puede ver la causa con errors.Is /
		// errors.As. En Java sería `new IllegalArgumentException(mensaje, causa)`.
		return false, fmt.Errorf("variable %s: %q no es verdadero ni falso: %w", nombre, texto, err)
	}
	return valor, nil
}

// enteroNoNegativoO lee una variable de entorno como número entero de 0 en adelante.
//
// Parámetros: nombre de la variable y su valor por defecto.
// Devuelve el entero leído, o el de por defecto si la variable no existe.
// Errores: el texto no es un número o es negativo.
// Existe porque para algunas funciones 0 significa «desactivada» (por ejemplo, DIAGNOSTICO_MISIONES).
func enteroNoNegativoO(nombre string, porDefecto int) (int, error) {
	texto := strings.TrimSpace(os.Getenv(nombre))
	if texto == "" {
		return porDefecto, nil
	}
	valor, err := strconv.Atoi(texto)
	if err != nil || valor < 0 {
		return 0, fmt.Errorf("variable %s: %q debe ser un número entero de 0 en adelante (0 desactiva la función)", nombre, texto)
	}
	return valor, nil
}

// enteroO lee una variable de entorno como número entero positivo.
//
// Parámetros: nombre de la variable y su valor por defecto.
// Devuelve el entero leído, o el de por defecto si la variable no existe.
// Errores: el texto no es un número, o es cero o negativo.
// Existe por la misma razón que booleanoO: fallar pronto y con un mensaje útil.
func enteroO(nombre string, porDefecto int) (int, error) {
	texto := strings.TrimSpace(os.Getenv(nombre))
	if texto == "" {
		return porDefecto, nil
	}
	valor, err := strconv.Atoi(texto)
	if err != nil {
		return 0, fmt.Errorf("variable %s: %q no es un número entero: %w", nombre, texto, err)
	}
	if valor <= 0 {
		return 0, fmt.Errorf("variable %s: debe ser mayor que cero y llegó %d", nombre, valor)
	}
	return valor, nil
}

// separarLista convierte "a, b,c" en ["a", "b", "c"], sin espacios ni elementos vacíos.
//
// Parámetro: el texto con elementos separados por comas.
// Devuelve la lista limpia (vacía si el texto no tenía nada).
// Existe para aceptar varios orígenes CORS en una sola variable de entorno.
func separarLista(texto string) []string {
	var lista []string
	for _, parte := range strings.Split(texto, separadorDeOrigenes) {
		if limpio := strings.TrimSpace(parte); limpio != "" {
			lista = append(lista, limpio)
		}
	}
	return lista
}
