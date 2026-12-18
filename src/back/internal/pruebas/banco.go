// Paquete pruebas · el banco de Excel en las pruebas.
//
// Capa: soporte de pruebas.
// Responsabilidad: leer docs/banco.xlsx y fabricar, en memoria, copias con errores puestos a
// propósito. El archivo real nunca se modifica.
package pruebas

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

// filaDeEncabezados es la fila de Excel donde están los nombres de las columnas.
const filaDeEncabezados = 1

// LeerBanco devuelve el contenido de docs/banco.xlsx.
//
// Parámetro: t. Devuelve los bytes del archivo. Si no existe, salta la prueba (ver
// RutaDelBanco).
func LeerBanco(t *testing.T) []byte {
	t.Helper()
	datos, err := os.ReadFile(RutaDelBanco(t))
	if err != nil {
		t.Fatalf("leer el banco: %v", err)
	}
	return datos
}

// Edicion permite cambiar celdas de una copia del banco usando los nombres de las columnas
// y las claves de las filas, igual que las vería una persona en Excel.
type Edicion struct {
	t       *testing.T
	archivo *excelize.File
}

// ModificarBanco aplica cambios a una copia en memoria del banco.
//
// Parámetros: t; datos, el banco original; cambios, la función que edita la copia.
// Devuelve los bytes del banco modificado.
// Existe para probar el importador con errores concretos sin tener archivos de prueba
// sueltos que se desactualicen cuando el banco real cambie.
func ModificarBanco(t *testing.T, datos []byte, cambios func(e *Edicion)) []byte {
	t.Helper()
	archivo, err := excelize.OpenReader(bytes.NewReader(datos))
	if err != nil {
		t.Fatalf("abrir el banco para modificarlo: %v", err)
	}
	defer archivo.Close()

	cambios(&Edicion{t: t, archivo: archivo})

	var salida bytes.Buffer
	if err := archivo.Write(&salida); err != nil {
		t.Fatalf("guardar el banco modificado: %v", err)
	}
	return salida.Bytes()
}

// Fila devuelve el número de fila de Excel donde está una clave.
//
// Parámetros: hoja; columnaClave, el encabezado de la columna clave; clave buscada.
// Devuelve el número de fila. Si no la encuentra, detiene la prueba.
func (e *Edicion) Fila(hoja, columnaClave, clave string) int {
	e.t.Helper()
	columna := e.columna(hoja, columnaClave)
	filas, err := e.archivo.GetRows(hoja, excelize.Options{RawCellValue: true})
	if err != nil {
		e.t.Fatalf("leer la hoja %s: %v", hoja, err)
	}
	for indice, celdas := range filas {
		if columna-1 < len(celdas) && celdas[columna-1] == clave {
			return indice + 1
		}
	}
	e.t.Fatalf("no se encontró %s en la columna %s de la hoja %s", clave, columnaClave, hoja)
	return 0
}

// Poner escribe un valor en la celda de una fila (identificada por su clave) y una columna
// (identificada por su encabezado).
//
// Parámetros: hoja; columnaClave y clave, que identifican la fila; columna a cambiar; valor.
// Devuelve el número de fila modificada, para poder comprobarlo luego en el reporte.
func (e *Edicion) Poner(hoja, columnaClave, clave, columna string, valor any) int {
	e.t.Helper()
	fila := e.Fila(hoja, columnaClave, clave)
	celda, err := excelize.CoordinatesToCellName(e.columna(hoja, columna), fila)
	if err != nil {
		e.t.Fatalf("calcular la celda: %v", err)
	}
	if err := e.archivo.SetCellValue(hoja, celda, valor); err != nil {
		e.t.Fatalf("escribir %s!%s: %v", hoja, celda, err)
	}
	return fila
}

// RenombrarHoja cambia el nombre de una hoja (para probar la validación de estructura).
//
// Parámetros: actual; nuevo.
func (e *Edicion) RenombrarHoja(actual, nuevo string) {
	e.t.Helper()
	if err := e.archivo.SetSheetName(actual, nuevo); err != nil {
		e.t.Fatalf("renombrar la hoja %s: %v", actual, err)
	}
}

// RenombrarColumna cambia el encabezado de una columna.
//
// Parámetros: hoja; actual; nuevo.
func (e *Edicion) RenombrarColumna(hoja, actual, nuevo string) {
	e.t.Helper()
	celda, err := excelize.CoordinatesToCellName(e.columna(hoja, actual), filaDeEncabezados)
	if err != nil {
		e.t.Fatalf("calcular la celda del encabezado: %v", err)
	}
	if err := e.archivo.SetCellValue(hoja, celda, nuevo); err != nil {
		e.t.Fatalf("renombrar la columna %s: %v", actual, err)
	}
}

// columna devuelve el número de columna (1 = A) de un encabezado.
func (e *Edicion) columna(hoja, encabezado string) int {
	e.t.Helper()
	filas, err := e.archivo.GetRows(hoja)
	if err != nil || len(filas) == 0 {
		e.t.Fatalf("leer los encabezados de %s: %v", hoja, err)
	}
	for indice, nombre := range filas[0] {
		if nombre == encabezado {
			return indice + 1
		}
	}
	e.t.Fatalf("la hoja %s no tiene la columna %s", hoja, encabezado)
	return 0
}

// LeerBancoDeExamen devuelve el contenido de docs/banco_examen_ejemplo.xlsx, el banco de preguntas
// tipo examen de ejemplo (D-45). Está junto a docs/banco.xlsx.
//
// Parámetro: t. Devuelve los bytes del archivo; si no existe, la prueba falla.
func LeerBancoDeExamen(t *testing.T) []byte {
	t.Helper()
	ruta := filepath.Join(filepath.Dir(RutaDelBanco(t)), "banco_examen_ejemplo.xlsx")
	datos, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("leer el banco de examen de ejemplo: %v", err)
	}
	return datos
}
