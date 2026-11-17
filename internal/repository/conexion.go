// Paquete repository: acceso a datos.
//
// Capa: repositorio (≈ los JpaRepository de Spring, pero con el SQL a la vista).
// Responsabilidad: todo el SQL de la aplicación vive en este paquete y en ningún otro.
// Aquí NO hay reglas de negocio: un repositorio guarda y trae datos, y nada más.
//
// Este archivo en concreto: la conexión a PostgreSQL, las migraciones y las transacciones.
//
// Cómo se organiza el paquete:
//
//	repository.go     las interfaces (qué operaciones existen)
//	pg_*.go           la implementación de cada interfaz para PostgreSQL (el SQL)
//	conexion.go       este archivo
package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	// Importar un paquete con «_» lo carga solo por su efecto secundario: aquí, registrar el
	// controlador "pgx5" dentro de golang-migrate. En Java sería como tener el driver JDBC en
	// el classpath: no se usa por nombre, pero tiene que estar.
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"oddysmedic/migrations"
)

// Esquemas de URL. golang-migrate identifica su controlador por el esquema de la URL, y el
// de pgx versión 5 se llama "pgx5"; el resto de la aplicación usa el estándar "postgres".
const (
	esquemaPostgres      = "postgres://"
	esquemaPostgresLargo = "postgresql://"
	esquemaMigrate       = "pgx5://"
	carpetaMigraciones   = "."
)

// consultor es lo mínimo que hace falta para ejecutar SQL.
//
// Propio de Go: las interfaces son IMPLÍCITAS. Ni *pgxpool.Pool ni pgx.Tx dicen
// «implements consultor»; como los dos tienen estos tres métodos, los dos lo son. En Java
// habría que declarar la interfaz en cada clase. Gracias a esto, un repositorio no sabe (ni
// le importa) si está dentro de una transacción.
type consultor interface {
	Exec(ctx context.Context, sql string, argumentos ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, argumentos ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, argumentos ...any) pgx.Row
}

// claveTransaccion es la «etiqueta» con la que se guarda la transacción dentro del contexto.
// Es un tipo propio y vacío para que ningún otro paquete pueda pisarla por accidente.
type claveTransaccion struct{}

// BaseDeDatos envuelve el pool de conexiones a PostgreSQL.
//
// Equivalente en Java: el DataSource (HikariCP) más el TransactionManager de Spring.
// Todos los repositorios reciben un *BaseDeDatos en su constructor.
type BaseDeDatos struct {
	pool *pgxpool.Pool
}

// Conectar abre el pool de conexiones y comprueba que la base responde.
//
// Parámetros: ctx, el contexto (permite cancelar si el arranque se interrumpe); url, la
// cadena de conexión.
// Devuelve la base lista para usar. Quien la abre debe llamar a Cerrar al terminar.
// Errores: URL mal formada o base inalcanzable.
// Existe para que main tenga un único punto donde se decide a qué base se habla.
func Conectar(ctx context.Context, url string) (*BaseDeDatos, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("abrir el pool de conexiones: %w", err)
	}
	// El pool se crea «perezoso»: sin este Ping, un error de conexión aparecería recién en
	// la primera petición de un usuario.
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("la base de datos no responde: %w", err)
	}
	return &BaseDeDatos{pool: pool}, nil
}

// Cerrar libera todas las conexiones del pool.
//
// No recibe ni devuelve nada, y no da errores.
// Existe para llamarse con `defer` en main (defer ≈ el bloque finally de Java).
func (b *BaseDeDatos) Cerrar() {
	b.pool.Close()
}

// Responde comprueba que la base de datos está disponible.
//
// Parámetro: ctx. Devuelve nil si la base contesta.
// Errores: la base no contesta a tiempo.
// Existe para el endpoint de salud, que docker compose usa para saber si la API está lista.
func (b *BaseDeDatos) Responde(ctx context.Context) error {
	if err := b.pool.Ping(ctx); err != nil {
		return fmt.Errorf("la base de datos no responde: %w", err)
	}
	return nil
}

// EnTransaccion ejecuta una función dentro de una transacción: o se guarda todo lo que hizo,
// o no se guarda nada.
//
// Parámetros: ctx; operacion, la función con el trabajo. Recibe un contexto NUEVO que lleva
// la transacción dentro: hay que pasarle ese contexto a los repositorios.
// Devuelve nil si se confirmó (commit).
// Errores: el que devuelva la operación (y entonces se deshace todo, rollback), o un fallo
// al abrir o confirmar la transacción.
// Existe porque un servicio a veces toca varias tablas a la vez (guardar el intento,
// mover θ del alumno y d de la variante) y eso debe ser atómico.
//
// Equivalente en Java: un método anotado con @Transactional. Spring guarda la transacción
// en una variable del hilo; Go no tiene «variables de hilo», así que viaja en el contexto.
func (b *BaseDeDatos) EnTransaccion(ctx context.Context, operacion func(ctx context.Context) error) error {
	// Si ya hay una transacción abierta se reutiliza: una operación que llama a otra forma
	// parte de la misma transacción (lo que en Spring es la propagación REQUIRED).
	if _, yaHay := ctx.Value(claveTransaccion{}).(pgx.Tx); yaHay {
		return operacion(ctx)
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir la transacción: %w", err)
	}
	// defer deja programado el Rollback para cuando la función termine, pase lo que pase.
	// Si antes ya se hizo Commit, este Rollback no hace nada (devuelve un error que se ignora).
	defer func() { _ = tx.Rollback(ctx) }()

	if err := operacion(context.WithValue(ctx, claveTransaccion{}, tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar la transacción: %w", err)
	}
	return nil
}

// consultor devuelve con qué ejecutar el SQL: la transacción en curso, si la hay, o el pool.
//
// Parámetro: ctx, donde EnTransaccion deja la transacción.
// Devuelve algo capaz de ejecutar consultas. No da errores.
// Existe para que cada método de repositorio funcione igual dentro y fuera de una transacción.
func (b *BaseDeDatos) consultor(ctx context.Context) consultor {
	if tx, hay := ctx.Value(claveTransaccion{}).(pgx.Tx); hay {
		return tx
	}
	return b.pool
}

// Migrar aplica las migraciones pendientes de la carpeta /migrations.
//
// Parámetro: url, la cadena de conexión a PostgreSQL.
// Devuelve nil si el esquema quedó al día (también si ya lo estaba).
// Errores: no se pudo leer el SQL embebido, conectar, o una migración falló. Si falla a
// medias, golang-migrate deja la base marcada como «sucia» y hay que revisarla a mano.
// Existe para que levantar el proyecto sea un solo comando: la API crea su propio esquema.
func Migrar(url string) error {
	fuente, err := iofs.New(migrations.Archivos, carpetaMigraciones)
	if err != nil {
		return fmt.Errorf("leer las migraciones embebidas: %w", err)
	}
	migrador, err := migrate.NewWithSourceInstance("iofs", fuente, urlParaMigrate(url))
	if err != nil {
		return fmt.Errorf("preparar las migraciones: %w", err)
	}
	defer migrador.Close()

	// ErrNoChange no es un fallo: solo dice que no había nada nuevo que aplicar.
	// errors.Is compara mirando también dentro de los errores envueltos con %w.
	if err := migrador.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("aplicar las migraciones: %w", err)
	}
	return nil
}

// DeshacerMigraciones revierte TODAS las migraciones y deja la base vacía.
//
// Parámetro: url, la cadena de conexión.
// Devuelve nil si se revirtieron (o si no había nada aplicado).
// Errores: los mismos que Migrar.
// Existe solo para las pruebas, que comprueban que cada .down.sql deshace su .up.sql.
// Es destructiva: no debe llamarse nunca contra una base con datos reales.
func DeshacerMigraciones(url string) error {
	fuente, err := iofs.New(migrations.Archivos, carpetaMigraciones)
	if err != nil {
		return fmt.Errorf("leer las migraciones embebidas: %w", err)
	}
	migrador, err := migrate.NewWithSourceInstance("iofs", fuente, urlParaMigrate(url))
	if err != nil {
		return fmt.Errorf("preparar las migraciones: %w", err)
	}
	defer migrador.Close()

	if err := migrador.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("deshacer las migraciones: %w", err)
	}
	return nil
}

// urlParaMigrate cambia el esquema de la URL al que espera golang-migrate.
//
// Parámetro: la URL estándar (postgres://... o postgresql://...).
// Devuelve la misma URL con el esquema pgx5://. Si ya venía con otro esquema, no la toca.
// Existe para que la configuración tenga una sola URL y no dos casi iguales.
func urlParaMigrate(url string) string {
	for _, esquema := range []string{esquemaPostgres, esquemaPostgresLargo} {
		if resto, coincide := strings.CutPrefix(url, esquema); coincide {
			return esquemaMigrate + resto
		}
	}
	return url
}
