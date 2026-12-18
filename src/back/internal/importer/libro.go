// Paquete importer: del Excel del equipo médico a la base de datos.
//
// Capa: importación (dominio + lectura de archivos; sin SQL y sin HTTP).
// Responsabilidad: los seis pasos del importador (PDF de mapeo, sección 9):
//
//  1. leer el archivo y comprobar hojas y columnas      libro.go, esquema.go
//  2. validar cada fila con las reglas K                reglas_*.go
//  3. devolver el reporte por hoja, fila, columna       analisis.go
//  4. cargar en una transacción, con upsert             cargador.go
//  5. proteger versiones usadas o validadas (K15)       versiones.go
//  6. filtrar por entorno (demo / prod)                 entorno.go
//
// El paso de «hoja → tabla» (convertir filas de Excel en entidades) está en mapeador.go.
//
// Este archivo en concreto: el lector. Abre el .xlsx y lo deja en memoria como hojas y filas
// de texto, sin interpretar nada todavía.
//
// Equivalente en Java: leer el libro con Apache POI y volcarlo a una lista de mapas.
package importer

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// Textos con los que el banco escribe verdadero y falso.
const (
	textoSi = "Sí"
	textoNo = "No"
)

// Formatos de fecha que aparecen en el banco cuando la celda es texto y no una fecha de Excel.
var formatosDeFecha = []string{"2006-01-02", "2006-01-02 15:04:05", "02/01/2006"}

// Fila es una fila de una hoja: su número en Excel y el texto de cada celda por nombre de
// columna.
type Fila struct {
	// Hoja es el nombre de la hoja a la que pertenece (PREGUNTAS).
	Hoja string
	// Numero es el número de fila tal como se ve en Excel (la 1 es el encabezado).
	Numero int
	// Clave es el valor de la columna clave de la hoja (PRE-0014-v01). Puede estar vacía.
	Clave string

	valores map[string]string
}

// Texto devuelve el contenido de una celda, sin espacios al inicio ni al final.
//
// Parámetro: columna, el nombre del encabezado. Devuelve "" si la celda está vacía o la
// columna no existe.
// Existe para que todo el importador lea las celdas igual.
func (f Fila) Texto(columna string) string {
	return strings.TrimSpace(f.valores[columna])
}

// Vacia dice si una celda no tiene contenido.
//
// Parámetro: columna. Devuelve true si está vacía.
func (f Fila) Vacia(columna string) bool {
	return f.Texto(columna) == ""
}

// Opcional devuelve el contenido de una celda como puntero: nil si está vacía.
//
// Parámetro: columna. Devuelve un puntero al texto, o nil.
// Existe porque «celda vacía → NULL» es una regla general del mapeo (PDF, sección 8).
func (f Fila) Opcional(columna string) *string {
	texto := f.Texto(columna)
	if texto == "" {
		return nil
	}
	return &texto
}

// Entero interpreta una celda como número entero.
//
// Parámetro: columna. Devuelve el número y true; o 0 y false si la celda está vacía o no es
// un entero.
// Existe porque Excel guarda «20» como 20.0: se acepta siempre que no tenga decimales.
func (f Fila) Entero(columna string) (int, bool) {
	decimal, valido := f.Decimal(columna)
	if !valido || decimal != math.Trunc(decimal) {
		return 0, false
	}
	return int(decimal), true
}

// Decimal interpreta una celda como número con decimales.
//
// Parámetro: columna. Devuelve el número y true; o 0 y false si está vacía o no es un número.
func (f Fila) Decimal(columna string) (float64, bool) {
	texto := f.Texto(columna)
	if texto == "" {
		return 0, false
	}
	numero, err := strconv.ParseFloat(texto, 64)
	if err != nil {
		return 0, false
	}
	return numero, true
}

// EsSi dice si una celda contiene «Sí».
//
// Parámetro: columna. Devuelve true solo para «Sí» (regla del mapeo: Sí/No → boolean).
func (f Fila) EsSi(columna string) bool {
	return f.Texto(columna) == textoSi
}

// Fecha interpreta una celda como fecha.
//
// Parámetro: columna. Devuelve la fecha y true; o nil y true si la celda está vacía; o nil y
// false si tiene algo que no es una fecha.
// Existe porque en el banco conviven fechas de Excel (que se guardan como un número de días)
// y fechas escritas como texto («2026-09-29»).
func (f Fila) Fecha(columna string) (*time.Time, bool) {
	texto := f.Texto(columna)
	if texto == "" {
		return nil, true
	}
	for _, formato := range formatosDeFecha {
		if fecha, err := time.Parse(formato, texto); err == nil {
			return &fecha, true
		}
	}
	// Una fecha de Excel leída «en crudo» es el número de días desde 1900.
	if dias, err := strconv.ParseFloat(texto, 64); err == nil {
		if fecha, err := excelize.ExcelDateToTime(dias, false); err == nil {
			return &fecha, true
		}
	}
	return nil, false
}

// Hoja es una hoja del libro: su nombre, sus encabezados y sus filas con datos.
type Hoja struct {
	Nombre string
	// Existe es false si el libro no trae esta hoja.
	Existe   bool
	Columnas []string
	Filas    []Fila

	porClave map[string]Fila
}

// TieneColumna dice si la hoja trae un encabezado con ese nombre.
//
// Parámetro: columna. Devuelve true si existe.
func (h *Hoja) TieneColumna(columna string) bool {
	for _, existente := range h.Columnas {
		if existente == columna {
			return true
		}
	}
	return false
}

// Buscar devuelve la fila que tiene una clave dada.
//
// Parámetro: clave, el valor de la columna clave. Devuelve la fila y true, o false si no hay
// ninguna (o si la clave viene vacía).
// Existe para resolver referencias entre hojas: «¿existe el caso CAS-0001-v01?».
func (h *Hoja) Buscar(clave string) (Fila, bool) {
	if clave == "" {
		return Fila{}, false
	}
	fila, existe := h.porClave[clave]
	return fila, existe
}

// Libro es el archivo de Excel completo, ya leído.
type Libro struct {
	hojas map[string]*Hoja
}

// Hoja devuelve una hoja por su nombre.
//
// Parámetro: nombre. Devuelve la hoja; si el libro no la trae, devuelve una hoja vacía con
// Existe = false (nunca nil, para no tener que comprobarlo en cada regla).
func (l *Libro) Hoja(nombre string) *Hoja {
	if hoja, existe := l.hojas[nombre]; existe {
		return hoja
	}
	return &Hoja{Nombre: nombre, porClave: map[string]Fila{}}
}

// LeerLibro abre un .xlsx y lee las hojas de datos del banco.
//
// Parámetro: datos, el contenido completo del archivo.
// Devuelve el libro en memoria.
// Errores: el contenido no es un Excel válido, o una hoja no se pudo leer.
// Existe porque es el paso 1 del importador. Solo lee las hojas declaradas en esquema.go:
// las de ayuda (README, DICCIONARIO, FICHA_AUTORIA_CASO...) se ignoran, como pide el PDF.
func LeerLibro(datos []byte) (*Libro, error) {
	archivo, err := excelize.OpenReader(bytes.NewReader(datos))
	if err != nil {
		return nil, fmt.Errorf("el archivo no es un Excel (.xlsx) que se pueda abrir: %w", err)
	}
	defer archivo.Close()

	presentes := map[string]bool{}
	for _, nombre := range archivo.GetSheetList() {
		presentes[nombre] = true
	}

	libro := &Libro{hojas: map[string]*Hoja{}}
	// Además de las hojas del banco de casos, se lee PREGUNTAS_EXAMEN si el archivo la trae.
	for _, definicion := range append(append([]definicionDeHoja{}, hojasDelBanco...), definicionExamen) {
		if !presentes[definicion.Nombre] {
			continue // la falta de la hoja la reporta la validación de estructura
		}
		// RawCellValue devuelve el valor guardado y no el «formateado»: así un 0,5 llega como
		// "0.5" y una fecha como su número de días, sin depender del formato de la celda.
		celdas, err := archivo.GetRows(definicion.Nombre, excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, fmt.Errorf("leer la hoja %s: %w", definicion.Nombre, err)
		}
		libro.hojas[definicion.Nombre] = armarHoja(definicion, celdas)
	}
	return libro, nil
}

// armarHoja convierte la cuadrícula de celdas de una hoja en filas con nombre de columna.
//
// Parámetros: definicion de la hoja; celdas, la cuadrícula tal como la entrega excelize (la
// primera fila son los encabezados).
// Devuelve la hoja con sus filas de datos.
// Existe para descartar las filas vacías: las tablas del banco vienen con cientos de filas
// preparadas que solo tienen fórmulas.
func armarHoja(definicion definicionDeHoja, celdas [][]string) *Hoja {
	hoja := &Hoja{Nombre: definicion.Nombre, Existe: true, porClave: map[string]Fila{}}
	if len(celdas) == 0 {
		return hoja
	}
	for _, encabezado := range celdas[0] {
		hoja.Columnas = append(hoja.Columnas, strings.TrimSpace(encabezado))
	}

	for indice, celdasDeLaFila := range celdas[1:] {
		valores := map[string]string{}
		tieneDatos := false
		for posicion, valor := range celdasDeLaFila {
			if posicion >= len(hoja.Columnas) || hoja.Columnas[posicion] == "" {
				continue
			}
			columna := hoja.Columnas[posicion]
			valores[columna] = valor
			// Una fila «tiene datos» si alguien escribió algo en una columna que no sea
			// calculada. Las calculadas (control_excel, slot_clave...) las llena una fórmula.
			if strings.TrimSpace(valor) != "" && !definicion.esCalculada(columna) {
				tieneDatos = true
			}
		}
		if !tieneDatos {
			continue
		}
		fila := Fila{
			Hoja:    definicion.Nombre,
			Numero:  indice + 2, // +1 porque Excel cuenta desde 1, +1 por el encabezado
			Clave:   strings.TrimSpace(valores[definicion.Clave]),
			valores: valores,
		}
		hoja.Filas = append(hoja.Filas, fila)
		// Si la clave se repite se conserva la primera; la repetición la reporta K01.
		if _, repetida := hoja.porClave[fila.Clave]; fila.Clave != "" && !repetida {
			hoja.porClave[fila.Clave] = fila
		}
	}
	return hoja
}
