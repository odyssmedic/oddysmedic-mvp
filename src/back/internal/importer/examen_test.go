// Pruebas del importador del banco de examen (docs/banco_examen_ejemplo.xlsx), sin base de datos.
//
// Capa: importación.
// Qué comprueban: que el ejemplo se lee sin bloqueos y se convierte en preguntas de formato
// «Examen» sin nodo, con cuatro opciones (una correcta), una variante y un vínculo a su
// competencia; que cada regla X01–X08 bloquea lo que debe, con hoja, fila y columna; y que en
// producción no entra nada que no sea Validado y real.
package importer_test

import (
	"testing"

	"oddysmedic/internal/importer"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
)

const hojaDeExamen = "PREGUNTAS_EXAMEN"

// TestExamen_EjemploSeConvierteEnEntidades: el archivo de ejemplo pasa y produce lo esperado.
func TestExamen_EjemploSeConvierteEnEntidades(t *testing.T) {
	resultado, err := importer.Analizar(pruebas.LeerBancoDeExamen(t), "demo")
	if err != nil {
		t.Fatalf("analizar: %v", err)
	}
	if resultado.Bloqueos() != 0 {
		t.Fatalf("el ejemplo no debería tener bloqueos; el primero: %+v", resultado.Hallazgos[0])
	}
	banco := resultado.Banco
	if len(banco.Preguntas) != 8 || len(banco.Opciones) != 32 || len(banco.Variantes) != 8 || len(banco.Vinculos) != 8 {
		t.Fatalf("conteos = %d preguntas, %d opciones, %d variantes, %d vínculos; se esperaban 8/32/8/8",
			len(banco.Preguntas), len(banco.Opciones), len(banco.Variantes), len(banco.Vinculos))
	}
	if len(banco.Casos) != 0 || len(banco.Nodos) != 0 || len(banco.Misiones) != 0 {
		t.Error("un banco de examen no debe traer casos, nodos ni misiones")
	}

	correctas := map[string]int{}
	for _, opcion := range banco.Opciones {
		if opcion.EsCorrecta {
			correctas[opcion.PreguntaClave]++
		}
	}
	competencias := map[string]bool{}
	for _, pregunta := range banco.Preguntas {
		if pregunta.Formato != "Examen" || pregunta.NodoClave != "" {
			t.Errorf("%s: formato %q y nodo %q; debe ser «Examen» y sin nodo", pregunta.ClaveExcel, pregunta.Formato, pregunta.NodoClave)
		}
		if !pregunta.EsDemo || pregunta.EstadoEditorial != model.EditorialBorrador {
			t.Errorf("%s: debe ser demo y Borrador", pregunta.ClaveExcel)
		}
		if correctas[pregunta.ClaveExcel] != 1 {
			t.Errorf("%s: %d opciones correctas; debe haber exactamente una", pregunta.ClaveExcel, correctas[pregunta.ClaveExcel])
		}
		if pregunta.OrigenCodigo == nil || pregunta.Fuente != nil {
			t.Errorf("%s: el ejemplo trae pregunta_origen y no trae fuente real (origen %v, fuente %v)", pregunta.ClaveExcel, pregunta.OrigenCodigo, pregunta.Fuente)
		}
		if pregunta.Huella == "" {
			t.Errorf("%s: sin huella", pregunta.ClaveExcel)
		}
	}
	for _, vinculo := range banco.Vinculos {
		competencias[vinculo.RecursoClave] = true
		if vinculo.Rol != "Principal" || vinculo.PreguntaClave == nil {
			t.Errorf("%s: el vínculo debe ser «Principal» y apuntar a una pregunta", vinculo.ClaveExcel)
		}
	}
	if len(competencias) < 4 || !competencias["COM-0009-v02"] {
		t.Errorf("competencias del ejemplo = %v; se piden al menos 4 distintas, con Manejo terapéutico (COM-0009)", competencias)
	}
}

// TestExamen_ReglasBloquean: cada regla señala la fila y la columna del problema.
func TestExamen_ReglasBloquean(t *testing.T) {
	base := pruebas.LeerBancoDeExamen(t)
	casos := []struct {
		nombre  string
		regla   string
		columna string
		cambio  func(e *pruebas.Edicion)
	}{
		{"id sin el prefijo EXA", "X01", "id_pregunta", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "id_pregunta", "PRE-0001")
		}},
		{"clave que no coincide con id y versión", "X01", "pregunta_rev", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "version", 2)
		}},
		{"falta una opción", "X02", "opcion_d", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "opcion_d", "")
		}},
		{"falta la explicación", "X02", "explicacion", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "explicacion", "")
		}},
		{"opciones con el mismo texto", "X04", "opcion_b", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "opcion_b", "combinar ieca y ara-ii desde el inicio")
		}},
		{"la correcta no es A–D", "X03", "correcta", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "correcta", "E")
		}},
		{"estado inexistente", "X05", "estado_editorial", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "estado_editorial", "Publicado")
		}},
		{"Validado sin revisión", "X07", "estado_editorial", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "estado_editorial", "Validado")
		}},
		{"origen con mala forma", "X09", "pregunta_origen", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "pregunta_origen", "pregunta 34")
		}},
		{"dificultad inexistente", "X08", "dificultad_estimada", func(e *pruebas.Edicion) {
			e.Poner(hojaDeExamen, "pregunta_rev", "EXA-0001-v01", "dificultad_estimada", "Imposible")
		}},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			modificado := pruebas.ModificarBanco(t, base, caso.cambio)
			resultado, err := importer.Analizar(modificado, "demo")
			if err != nil {
				t.Fatalf("analizar: %v", err)
			}
			encontrado := false
			for _, hallazgo := range resultado.Hallazgos {
				if hallazgo.Regla == caso.regla && hallazgo.Columna == caso.columna && hallazgo.Hoja == hojaDeExamen && hallazgo.Fila == 2 {
					encontrado = true
				}
			}
			if !encontrado {
				t.Errorf("se esperaba un bloqueo %s en %s fila 2 columna %s; hay: %+v", caso.regla, hojaDeExamen, caso.columna, resultado.Hallazgos)
			}
		})
	}
}

// TestExamen_FaltaUnaColumnaObligatoria: renombrar un encabezado detiene la lectura con un mensaje claro.
func TestExamen_FaltaUnaColumnaObligatoria(t *testing.T) {
	modificado := pruebas.ModificarBanco(t, pruebas.LeerBancoDeExamen(t), func(e *pruebas.Edicion) {
		e.RenombrarColumna(hojaDeExamen, "correcta", "respuesta")
	})
	resultado, err := importer.Analizar(modificado, "demo")
	if err != nil {
		t.Fatalf("analizar: %v", err)
	}
	if resultado.Bloqueos() == 0 || resultado.Hallazgos[0].Regla != model.ReglaEstructura || resultado.Hallazgos[0].Columna != "correcta" {
		t.Errorf("se esperaba un bloqueo de estructura por la columna «correcta»; hay: %+v", resultado.Hallazgos)
	}
}

// TestExamen_ProduccionSoloAdmiteValidadoYReal: todas las del ejemplo son demo y borrador, así que
// en producción no entra ninguna y el reporte lo avisa.
func TestExamen_ProduccionSoloAdmiteValidadoYReal(t *testing.T) {
	resultado, err := importer.Analizar(pruebas.LeerBancoDeExamen(t), "prod")
	if err != nil {
		t.Fatalf("analizar: %v", err)
	}
	if resultado.Bloqueos() != 0 || len(resultado.Banco.Preguntas) != 0 || len(resultado.Banco.Opciones) != 0 {
		t.Errorf("en prod no debe entrar nada: %d bloqueos, %d preguntas", resultado.Bloqueos(), len(resultado.Banco.Preguntas))
	}
	if resultado.Omitidas[model.TablaPregunta] != 8 || resultado.Avisos() != 1 {
		t.Errorf("omitidas = %d y avisos = %d; se esperaban 8 y 1", resultado.Omitidas[model.TablaPregunta], resultado.Avisos())
	}
}

// TestExamen_UnBancoDeCasosSigueSuFlujo: un libro con CASOS_MAESTROS sigue el flujo del banco
// de casos (regresión: el banco real se analiza como siempre).
func TestExamen_UnBancoDeCasosSigueSuFlujo(t *testing.T) {
	resultado, err := importer.Analizar(pruebas.LeerBanco(t), "demo")
	if err != nil {
		t.Fatalf("analizar: %v", err)
	}
	if resultado.Bloqueos() != 0 || len(resultado.Banco.Casos) == 0 {
		t.Errorf("el banco de casos debe analizarse como siempre: %d bloqueos, %d casos", resultado.Bloqueos(), len(resultado.Banco.Casos))
	}
}
