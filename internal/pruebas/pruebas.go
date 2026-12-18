// Paquete pruebas: utilidades compartidas por las pruebas que necesitan una base de datos
// real o el banco de Excel.
//
// Capa: soporte de pruebas (no forma parte de la aplicación).
// Responsabilidad: dar a cada prueba una base PostgreSQL limpia y aislada, y localizar
// docs/banco.xlsx.
//
// Equivalente en Java: una clase base de pruebas con @Testcontainers, o un perfil de test
// con una base aparte.
//
// Aislamiento, en dos niveles:
//
//  1. Una BASE aparte (por defecto `oddysmedic_test`, en el mismo servidor Postgres de la demo).
//     Se crea sola la primera vez y NUNCA es la base de la demo: si TEST_DATABASE_URL apunta a
//     una base cuyo nombre no termina en «_test», la prueba se detiene en vez de usarla. Así
//     `go test ./...` no puede volver a dejar sesiones de prueba ni mover la calibración de
//     las variantes reales (la dificultad_motor y las n_respuestas de la demo).
//  2. Un ESQUEMA por prueba (un espacio de nombres con sus propias tablas), creado al empezar
//     y borrado al terminar, con las migraciones ya aplicadas. Así las pruebas pueden correr a
//     la vez sin pisarse.
package pruebas

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"oddysmedic/internal/repository"
)

const (
	// VariableBaseDePruebas es la variable de entorno con la URL de PostgreSQL para pruebas.
	// Es opcional: sin ella se usa URLPorDefecto.
	VariableBaseDePruebas = "TEST_DATABASE_URL"
	// URLPorDefecto es la base de pruebas del Postgres que levanta `docker compose up -d postgres`.
	// Es OTRA base que la de la demo (oddysmedic), en el mismo servidor.
	URLPorDefecto = "postgres://oddys:oddys_local@localhost:54330/oddysmedic_test?sslmode=disable"
	// sufijoDeBaseDePruebas es lo que debe terminar el nombre de la base para aceptarla.
	sufijoDeBaseDePruebas = "_test"
	// baseDeAdministracion es la base que trae todo Postgres; desde ella se crea la de pruebas.
	baseDeAdministracion = "postgres"
	// códigos de error de PostgreSQL que significan «esa base ya existe» (por ejemplo, porque
	// otro paquete de pruebas la acaba de crear a la vez).
	codigoBaseDuplicada  = "42P04"
	codigoClaveDuplicada = "23505"
	// VariableBanco permite indicar otra ruta para el banco de Excel.
	VariableBanco = "BANCO_XLSX"

	prefijoEsquema       = "prueba_"
	bytesAleatorios      = 6
	rutaRelativaDelBanco = "docs/banco.xlsx"
	nivelesHaciaArriba   = 8
	plazoDePreparacion   = 60 * time.Second
)

// Base es una base de datos de prueba: un esquema aislado con las migraciones aplicadas.
type Base struct {
	// BD es lo que reciben los repositorios, igual que en la aplicación real.
	BD *repository.BaseDeDatos
	// URL incluye el esquema; sirve para volver a migrar o deshacer migraciones.
	URL string
	// pool permite a la prueba ejecutar SQL directo para preparar y comprobar datos.
	pool *pgxpool.Pool
}

// NuevaBase crea un esquema vacío, le aplica las migraciones y devuelve una conexión a él.
//
// Parámetro: t, la prueba en curso.
// Devuelve la base de prueba lista.
// Errores: no devuelve errores; si algo falla, detiene la prueba con t.Fatalf.
// Se SALTA la prueba (no se da por buena ni por mala) si no hay un Postgres al que conectarse.
// Se DETIENE si TEST_DATABASE_URL apunta a una base que no es de pruebas.
// Existe para que escribir una prueba con base de datos sea una sola línea.
func NuevaBase(t *testing.T) *Base {
	// t.Helper() hace que, si algo falla aquí, el reporte señale la línea de la prueba que
	// llamó a esta función y no una línea de este archivo.
	t.Helper()

	urlBase := urlDeLaBaseDePruebas(t)

	ctx, cancelar := context.WithTimeout(context.Background(), plazoDePreparacion)
	defer cancelar()

	esquema := prefijoEsquema + textoAleatorio(t)
	ejecutarSuelto(t, ctx, urlBase, "CREATE SCHEMA "+esquema)
	// t.Cleanup registra una función que se ejecuta al terminar la prueba, falle o no
	// (≈ @AfterEach de JUnit).
	t.Cleanup(func() {
		ctxLimpieza, cancelarLimpieza := context.WithTimeout(context.Background(), plazoDePreparacion)
		defer cancelarLimpieza()
		ejecutarSuelto(t, ctxLimpieza, urlBase, "DROP SCHEMA IF EXISTS "+esquema+" CASCADE")
	})

	url := conEsquema(urlBase, esquema)
	if err := repository.Migrar(url); err != nil {
		t.Fatalf("aplicar las migraciones en el esquema de prueba: %v", err)
	}
	bd, err := repository.Conectar(ctx, url)
	if err != nil {
		t.Fatalf("conectar al esquema de prueba: %v", err)
	}
	t.Cleanup(bd.Cerrar)

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("abrir la conexión auxiliar de la prueba: %v", err)
	}
	t.Cleanup(pool.Close)
	return &Base{BD: bd, URL: url, pool: pool}
}

// urlDeLaBaseDePruebas decide a qué base se conectan las pruebas y se asegura de que exista.
//
// Parámetro: t, la prueba en curso.
// Devuelve la URL de la base de pruebas (TEST_DATABASE_URL, o URLPorDefecto si no se definió).
// Errores: detiene la prueba si la base elegida no se llama «…_test»; la salta si no hay servidor.
// Existe para que NINGUNA prueba pueda tocar la base de la demo: es una guarda de seguridad,
// no una comodidad. Si alguien apunta TEST_DATABASE_URL a `oddysmedic`, falla con un mensaje
// claro antes de crear un solo esquema.
func urlDeLaBaseDePruebas(t *testing.T) string {
	t.Helper()

	direccion := os.Getenv(VariableBaseDePruebas)
	if direccion == "" {
		direccion = URLPorDefecto
	}
	partes, err := url.Parse(direccion)
	if err != nil {
		t.Fatalf("%s no es una URL válida: %v", VariableBaseDePruebas, err)
	}
	nombre := strings.TrimPrefix(partes.Path, "/")
	if !strings.HasSuffix(nombre, sufijoDeBaseDePruebas) {
		t.Fatalf("%s apunta a la base %q, que no es de pruebas. Las pruebas solo se conectan a bases cuyo "+
			"nombre termina en %q (por ejemplo oddysmedic_test), para no tocar nunca la base de la demo.",
			VariableBaseDePruebas, nombre, sufijoDeBaseDePruebas)
	}

	creacionDeLaBase.Do(func() { errorAlCrearLaBase = crearBaseSiFalta(partes, nombre) })
	if errorAlCrearLaBase != nil {
		t.Skipf("se salta: no se pudo preparar la base de pruebas %q (¿está corriendo `docker compose up -d postgres`?): %v",
			nombre, errorAlCrearLaBase)
	}
	return direccion
}

var (
	// creacionDeLaBase hace que la base se compruebe una sola vez por proceso de pruebas
	// (≈ un bloque `static {}` de Java que corre una vez).
	creacionDeLaBase   sync.Once
	errorAlCrearLaBase error
)

// crearBaseSiFalta crea la base de pruebas si todavía no existe.
//
// Parámetros: partes, la URL ya separada; nombre, la base que se necesita.
// Devuelve nil si la base existe al terminar, o el error de conexión o de creación.
// Existe para que «crear la base de pruebas» no sea un paso manual: la primera ejecución la crea
// y las siguientes la reutilizan. Cada paquete de Go corre en su propio proceso y puede llegar
// a la vez, así que «ya existe» (por una carrera) no se trata como error. Las migraciones se
// aplican después, en el esquema de cada prueba (ver NuevaBase).
func crearBaseSiFalta(partes *url.URL, nombre string) error {
	ctx, cancelar := context.WithTimeout(context.Background(), plazoDePreparacion)
	defer cancelar()

	// Se entra por la base «postgres», que siempre existe: no se puede crear una base estando
	// conectado a ella.
	administracion := *partes
	administracion.Path = "/" + baseDeAdministracion
	conexion, err := pgx.Connect(ctx, administracion.String())
	if err != nil {
		return err
	}
	defer conexion.Close(ctx)

	var existe bool
	if err := conexion.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", nombre).Scan(&existe); err != nil {
		return err
	}
	if existe {
		return nil
	}
	// El nombre ya se validó (termina en «_test»); aun así se cita como identificador porque
	// CREATE DATABASE no admite parámetros ($1).
	_, err = conexion.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{nombre}.Sanitize())
	var errorDePostgres *pgconn.PgError
	if errors.As(err, &errorDePostgres) && (errorDePostgres.Code == codigoBaseDuplicada || errorDePostgres.Code == codigoClaveDuplicada) {
		return nil // otro paquete de pruebas la creó justo antes
	}
	return err
}

// RutaDelBanco devuelve la ruta de docs/banco.xlsx.
//
// Parámetro: t, la prueba en curso.
// Devuelve la ruta absoluta del archivo.
// Si no lo encuentra, SALTA la prueba con un mensaje que dice cómo indicarlo.
// Existe porque el banco vive en docs/, fuera del repo del backend: se busca subiendo
// carpetas desde donde corre la prueba, o se toma de la variable BANCO_XLSX.
func RutaDelBanco(t *testing.T) string {
	t.Helper()

	if indicada := os.Getenv(VariableBanco); indicada != "" {
		if _, err := os.Stat(indicada); err != nil {
			t.Fatalf("%s apunta a %q, que no se puede leer: %v", VariableBanco, indicada, err)
		}
		return indicada
	}

	carpeta, err := os.Getwd()
	if err != nil {
		t.Fatalf("averiguar la carpeta actual: %v", err)
	}
	for nivel := 0; nivel < nivelesHaciaArriba; nivel++ {
		candidata := filepath.Join(carpeta, filepath.FromSlash(rutaRelativaDelBanco))
		if _, err := os.Stat(candidata); err == nil {
			return candidata
		}
		carpeta = filepath.Dir(carpeta)
	}
	t.Skipf("se salta: no se encontró %s; indica la ruta con la variable %s", rutaRelativaDelBanco, VariableBanco)
	return ""
}

// conEsquema agrega a la URL el parámetro search_path, que le dice a PostgreSQL en qué
// esquema buscar y crear las tablas.
//
// Parámetros: la URL de la base y el nombre del esquema.
// Devuelve la URL con el parámetro añadido. No da errores.
// Existe para que las migraciones y las consultas de la prueba caigan en su esquema aislado.
func conEsquema(url, esquema string) string {
	separador := "?"
	if strings.Contains(url, "?") {
		separador = "&"
	}
	return url + separador + "search_path=" + esquema
}

// ejecutarSuelto abre una conexión, ejecuta una sentencia y la cierra.
//
// Parámetros: t; ctx; url de la base; sql, la sentencia.
// No devuelve nada: si falla, detiene la prueba.
// Existe para crear y borrar el esquema, que ocurre antes y después de tener el pool.
func ejecutarSuelto(t *testing.T, ctx context.Context, url, sql string) {
	t.Helper()
	conexion, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("conectar a la base de pruebas: %v", err)
	}
	defer conexion.Close(ctx)
	if _, err := conexion.Exec(ctx, sql); err != nil {
		t.Fatalf("ejecutar %q: %v", sql, err)
	}
}

// textoAleatorio genera un sufijo único para el nombre del esquema.
//
// Parámetro: t. Devuelve 12 caracteres hexadecimales.
// Existe para que dos pruebas simultáneas no elijan el mismo nombre de esquema.
func textoAleatorio(t *testing.T) string {
	t.Helper()
	bytes := make([]byte, bytesAleatorios)
	if _, err := rand.Read(bytes); err != nil {
		t.Fatalf("generar un nombre de esquema: %v", err)
	}
	return hex.EncodeToString(bytes)
}

// Ejecutar corre una sentencia SQL de preparación y exige que funcione.
//
// Parámetros: t; sql y sus argumentos ($1, $2...).
// No devuelve nada: si la sentencia falla, detiene la prueba.
// Existe para insertar datos de prueba sin repetir el manejo de errores.
func (b *Base) Ejecutar(t *testing.T, sql string, argumentos ...any) {
	t.Helper()
	if err := b.Intentar(sql, argumentos...); err != nil {
		t.Fatalf("preparar datos (%s): %v", resumir(sql), err)
	}
}

// Intentar corre una sentencia SQL y devuelve su error en vez de detener la prueba.
//
// Parámetros: sql y sus argumentos.
// Devuelve nil si funcionó, o el error de PostgreSQL.
// Existe para las pruebas que comprueban que una restricción (CHECK, FK, UK) RECHAZA un dato.
func (b *Base) Intentar(sql string, argumentos ...any) error {
	_, err := b.pool.Exec(context.Background(), sql, argumentos...)
	return err
}

// Valor ejecuta una consulta que devuelve una sola fila y copia sus columnas en los destinos.
//
// Parámetros: t; destinos, punteros donde dejar cada columna; sql y sus argumentos.
// No devuelve nada: si la consulta falla o no trae filas, detiene la prueba.
// Existe para comprobar el estado de la base tras ejecutar el código que se prueba.
//
// Propio de Go: `&variable` es un puntero, la dirección de la variable. Se pasa para que
// la función pueda escribir en ella (Java siempre pasa objetos por referencia; en Go hay
// que pedirlo).
func (b *Base) Valor(t *testing.T, destinos []any, sql string, argumentos ...any) {
	t.Helper()
	if err := b.pool.QueryRow(context.Background(), sql, argumentos...).Scan(destinos...); err != nil {
		t.Fatalf("consultar (%s): %v", resumir(sql), err)
	}
}

// Mapa ejecuta una consulta de DOS columnas de texto y las devuelve como un mapa clave → valor.
//
// Parámetros: t; sql, que debe devolver exactamente dos columnas; sus argumentos.
// Devuelve el mapa. Si la consulta falla, detiene la prueba.
// Existe para sacar «fotos» de una tabla (por ejemplo, la calibración de todas las variantes) y
// compararlas antes y después de ejecutar algo.
func (b *Base) Mapa(t *testing.T, sql string, argumentos ...any) map[string]string {
	t.Helper()
	filas, err := b.pool.Query(context.Background(), sql, argumentos...)
	if err != nil {
		t.Fatalf("consultar (%s): %v", resumir(sql), err)
	}
	defer filas.Close()
	mapa := map[string]string{}
	for filas.Next() {
		var clave, valor string
		if err := filas.Scan(&clave, &valor); err != nil {
			t.Fatalf("leer (%s): %v", resumir(sql), err)
		}
		mapa[clave] = valor
	}
	if err := filas.Err(); err != nil {
		t.Fatalf("recorrer (%s): %v", resumir(sql), err)
	}
	return mapa
}

// resumir recorta una sentencia larga para que quepa en un mensaje de error.
//
// Parámetro: el SQL completo. Devuelve su primera línea, sin espacios sobrantes.
func resumir(sql string) string {
	primera, _, _ := strings.Cut(strings.TrimSpace(sql), "\n")
	return fmt.Sprintf("%.80s", primera)
}
