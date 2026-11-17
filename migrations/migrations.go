// Paquete migrations: el SQL versionado del esquema (DER v2).
//
// Capa: infraestructura de base de datos.
// Responsabilidad: empaquetar los archivos .sql DENTRO del ejecutable, para que la API y el
// importador puedan crear o actualizar el esquema sin depender de archivos sueltos en disco.
//
// Equivalente en Java/Spring: la carpeta `src/main/resources/db/migration` de Flyway, que
// también viaja dentro del .jar.
//
// Convención de nombres (la de golang-migrate):
//
//	000001_nombre.up.sql    aplica el cambio
//	000001_nombre.down.sql  lo deshace
//
// Para agregar una tabla o columna se crea una pareja NUEVA con el siguiente número. Una
// migración ya aplicada en algún entorno no se edita nunca.
package migrations

import "embed"

// Archivos contiene todos los .sql de esta carpeta.
//
// Propio de Go: la directiva `//go:embed` (un comentario especial, sin espacio tras las
// barras) hace que el compilador copie esos archivos dentro del binario. embed.FS se usa
// como un sistema de archivos de solo lectura. En Java sería leer un recurso del classpath
// con getResourceAsStream.
//
//go:embed *.sql
var Archivos embed.FS
