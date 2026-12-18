// Paquete importer · punto de entrada.
//
// Capa: importación.
// Responsabilidad: encadenar los pasos 1, 2, 3 y 6 del importador sobre un archivo: leer,
// validar, armar el reporte, convertir a entidades y filtrar por entorno. No toca la base de
// datos: eso lo hace ImportacionService con el resultado que sale de aquí.
package importer

import (
	"fmt"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
)

// Resultado es lo que se sabe de un archivo después de analizarlo.
type Resultado struct {
	// Banco es el contenido listo para cargar, ya filtrado por entorno y con huellas. Queda
	// vacío si el archivo tiene bloqueos.
	Banco model.Banco
	// Hallazgos es el reporte: bloqueos y avisos, ordenados.
	Hallazgos []model.Hallazgo
	// Leidas es cuántas filas del Excel van a cada tabla; Omitidas, cuántas dejó fuera el
	// entorno.
	Leidas   map[string]int
	Omitidas map[string]int

	libro *Libro
	// referencias son las claves de competencias y errores que cita un banco de examen y que
	// deben existir en la base (ver ValidarReferencias).
	referencias []referenciaExterna
}

// Bloqueos cuenta los hallazgos que impiden la carga.
func (r *Resultado) Bloqueos() int {
	return contar(r.Hallazgos, model.SeveridadBloquea)
}

// Avisos cuenta los hallazgos que solo informan.
func (r *Resultado) Avisos() int {
	return contar(r.Hallazgos, model.SeveridadAviso)
}

// Analizar lee un banco de Excel, lo valida y lo convierte en entidades.
//
// Parámetros: datos, el contenido del .xlsx; entorno, «demo» o «prod».
// Devuelve el resultado con el reporte y, si no hay bloqueos, el banco listo para cargar.
// Errores: solo si el archivo no se puede abrir como Excel. Los problemas de contenido NO
// son errores: son hallazgos del reporte.
// Existe para que la CLI y la API validen exactamente igual: las dos llaman a esta función
// a través de ImportacionService.
func Analizar(datos []byte, entorno string) (*Resultado, error) {
	libro, err := LeerLibro(datos)
	if err != nil {
		return nil, err
	}
	// Un archivo con PREGUNTAS_EXAMEN y sin casos es un banco de examen (D-45): flujo propio.
	if esBancoDeExamen(libro) {
		return analizarExamen(libro, entorno), nil
	}
	a := nuevoAnalisis(libro)
	resultado := &Resultado{libro: libro, Leidas: map[string]int{}, Omitidas: map[string]int{}}

	// Paso 1: estructura. Si falta una hoja o una columna, se detiene aquí.
	validarEstructura(a)
	if a.hayBloqueos() {
		resultado.Hallazgos = ordenar(a.hallazgos)
		return resultado, nil
	}

	// Paso 2: las reglas del banco, fila por fila.
	for _, r := range reglasDelBanco {
		r.ejecuta(a)
	}
	if a.hayBloqueos() {
		resultado.Hallazgos = ordenar(a.hallazgos)
		return resultado, nil
	}

	// Hoja → tabla, y paso 6: filtro por entorno.
	completo := mapear(a)
	resultado.Leidas = filasPorTabla(completo)
	resultado.Banco = filtrarPorEntorno(completo, entorno)
	despues := filasPorTabla(resultado.Banco)
	for tabla, leidas := range resultado.Leidas {
		resultado.Omitidas[tabla] = leidas - despues[tabla]
	}
	if omitidos := resultado.Omitidas[model.TablaCaso]; entorno == config.EntornoProd && omitidos > 0 {
		a.hallazgos = append(a.hallazgos, model.Hallazgo{
			Severidad: model.SeveridadAviso, Hoja: hojaCasos, Regla: model.ReglaEntorno,
			Mensaje: fmt.Sprintf("En producción solo entra lo que tiene es_demo = No y estado «Validado»: "+
				"%d de %d casos quedan fuera de esta carga.", omitidos, resultado.Leidas[model.TablaCaso]),
		})
	}

	calcularHuellas(&resultado.Banco)
	resultado.Hallazgos = ordenar(a.hallazgos)
	return resultado, nil
}
