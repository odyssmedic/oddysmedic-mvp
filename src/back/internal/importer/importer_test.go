// Pruebas del importador contra docs/banco.xlsx (sin base de datos).
//
// Capa: importación.
// Qué comprueban: que el banco real del equipo médico se lee y se valida sin bloqueos; que
// el mapeo hoja → tabla produce lo esperado; y que un banco con errores puestos a propósito
// da el reporte correcto: hoja, fila, columna, regla y gravedad.
package importer_test

import (
	"strings"
	"testing"

	"oddysmedic/internal/importer"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
)

// buscar devuelve el primer hallazgo de una regla en una fila de una hoja.
func buscar(hallazgos []model.Hallazgo, regla, hoja string, fila int) (model.Hallazgo, bool) {
	for _, hallazgo := range hallazgos {
		if hallazgo.Regla == regla && hallazgo.Hoja == hoja && hallazgo.Fila == fila {
			return hallazgo, true
		}
	}
	return model.Hallazgo{}, false
}

// TestAnalizar_BancoReal: el banco del equipo médico pasa la validación y se convierte en
// las entidades esperadas.
func TestAnalizar_BancoReal(t *testing.T) {
	resultado, err := importer.Analizar(pruebas.LeerBanco(t), "demo")
	if err != nil {
		t.Fatalf("analizar el banco: %v", err)
	}
	if resultado.Bloqueos() != 0 {
		t.Fatalf("el banco real no debería tener bloqueos y tiene %d; el primero: %+v",
			resultado.Bloqueos(), resultado.Hallazgos[0])
	}

	// Los únicos avisos del banco actual son los dos usos que D-16 documenta.
	porRegla := map[string]int{}
	for _, hallazgo := range resultado.Hallazgos {
		porRegla[hallazgo.Regla]++
	}
	// K05: 94 eventos no diagnósticos con rol + 7 casos sin diagnóstico principal = 101.
	// K28: 13 vínculos de recursos tipo Error con momento de uso + 2 usos automáticos de
	//      recursos en borrador = 15.
	if porRegla["K05"] != 101 || porRegla["K28"] != 15 || len(porRegla) != 2 {
		t.Errorf("avisos por regla = %v; se esperaba K05: 101 y K28: 15", porRegla)
	}

	// Cifras del banco (las mismas de la auditoría citada en el documento de Transferencia:
	// 25 casos + el de demostración, 423 eventos, 98 preguntas, 392 opciones, 128 variantes,
	// 34 misiones).
	banco := resultado.Banco
	conteos := []struct {
		nombre             string
		obtenido, esperado int
	}{
		{"casos", len(banco.Casos), 26},
		{"eventos", len(banco.Eventos), 423},
		{"nodos", len(banco.Nodos), 98},
		{"preguntas", len(banco.Preguntas), 98},
		{"opciones", len(banco.Opciones), 392},
		{"variantes", len(banco.Variantes), 128},
		{"datos de variante", len(banco.VarianteDatos), 726},
		{"recursos", len(banco.Recursos), 79},
		{"vínculos", len(banco.Vinculos), 226},
		{"misiones", len(banco.Misiones), 34},
		{"posiciones (puestos distintos)", len(banco.Posiciones), 109},
		{"variantes por posición", len(banco.PosicionVariantes), 141},
		{"mundos", len(banco.Mundos), 2},
		{"territorios", len(banco.Territorios), 3},
		// 242 filas de CATALOGOS menos 2 mundos y 3 territorios, que tienen tabla propia.
		{"catálogos", len(banco.Catalogos), 237},
	}
	for _, conteo := range conteos {
		if conteo.obtenido != conteo.esperado {
			t.Errorf("%s: %d; se esperaban %d", conteo.nombre, conteo.obtenido, conteo.esperado)
		}
	}
}

// TestAnalizar_MapeoDeElena comprueba, campo a campo, las transformaciones de la sección 8
// del PDF sobre el caso de demostración (Elena, CAS-0001-v01).
func TestAnalizar_MapeoDeElena(t *testing.T) {
	resultado, err := importer.Analizar(pruebas.LeerBanco(t), "demo")
	if err != nil {
		t.Fatalf("analizar el banco: %v", err)
	}
	banco := resultado.Banco

	caso := banco.Casos[0]
	if caso.ClaveExcel != "CAS-0001-v01" || caso.Codigo != "CAS-0001" || caso.Version.Version != 1 {
		t.Errorf("claves del caso: %s / %s / v%d", caso.ClaveExcel, caso.Codigo, caso.Version.Version)
	}
	if !caso.EsDemo || caso.EstadoEditorial != "Borrador" || caso.TemaCodigo != "TEM-HIPOT" {
		t.Errorf("caso: es_demo=%v estado=%q tema=%q", caso.EsDemo, caso.EstadoEditorial, caso.TemaCodigo)
	}
	if caso.Edad == nil || *caso.Edad != 68 || caso.UnidadEdad == nil || *caso.UnidadEdad != "Años" {
		t.Errorf("edad del caso: %v %v", caso.Edad, caso.UnidadEdad)
	}
	if caso.CreadoEn == nil || caso.CreadoEn.Format("2006-01-02") != "2026-09-28" {
		t.Errorf("fecha de creación: %v; se esperaba 2026-09-28 (fecha de Excel → date)", caso.CreadoEn)
	}
	if caso.Huella == "" {
		t.Error("toda revisión debe salir con su huella calculada")
	}

	// EVE-0007: TSH 24 mUI/L, referencia 0,4 a 4. La etiqueta «Laboratorio» pasa a código.
	var tsh model.Evento
	for _, evento := range banco.Eventos {
		if evento.ClaveExcel == "EVE-0007" {
			tsh = evento
		}
	}
	if tsh.Dato != "TSH" || tsh.ValorNumero == nil || *tsh.ValorNumero != 24 || *tsh.Unidad != "mUI/L" {
		t.Errorf("EVE-0007: %+v", tsh)
	}
	if tsh.RefInferior == nil || *tsh.RefInferior != 0.4 || *tsh.RefSuperior != 4 || tsh.OrdenClinico != 20 {
		t.Errorf("EVE-0007: referencia %v–%v, orden %d", tsh.RefInferior, tsh.RefSuperior, tsh.OrdenClinico)
	}
	if !strings.HasPrefix(tsh.TipoEvento, "VOC-") || !strings.HasPrefix(tsh.MomentoClinico, "VOC-") {
		t.Errorf("tipo y momento deben ser códigos de catálogo: %q, %q", tsh.TipoEvento, tsh.MomentoClinico)
	}
	// «No aplica» → NULL.
	if tsh.Presencia != nil {
		t.Errorf("presencia «No aplica» debía quedar vacía y es %q", *tsh.Presencia)
	}

	// Dificultad inicial (D3 + pseudocódigo): VAR-0001 es Guiada y Básica → −1 − 0,5 = −1,5;
	// VAR-0002 es Estándar e Intermedia → 0.
	dificultades := map[string]float64{}
	for _, variante := range banco.Variantes {
		dificultades[variante.ClaveExcel] = variante.DificultadMotor
	}
	if dificultades["VAR-0001-v01"] != -1.5 || dificultades["VAR-0002-v01"] != 0 {
		t.Errorf("dificultad inicial: guiada básica = %v (−1,5), estándar intermedia = %v (0)",
			dificultades["VAR-0001-v01"], dificultades["VAR-0002-v01"])
	}

	// MISION_PREGUNTAS → posicion + posicion_variante: la misión 1 tiene 3 puestos y el
	// primero admite dos variantes (MIT-0001 por defecto y MIT-0002).
	puestos, variantesDelPuesto1 := 0, 0
	for _, posicion := range banco.Posiciones {
		if posicion.MisionClave == "MIS-0001-v01" {
			puestos++
		}
	}
	for _, autorizada := range banco.PosicionVariantes {
		if autorizada.MisionClave == "MIS-0001-v01" && autorizada.Orden == 1 {
			variantesDelPuesto1++
			if (autorizada.ClaveExcel == "MIT-0001") != autorizada.PorDefecto {
				t.Errorf("%s: por_defecto = %v", autorizada.ClaveExcel, autorizada.PorDefecto)
			}
		}
	}
	if puestos != 3 || variantesDelPuesto1 != 2 {
		t.Errorf("misión 1: %d puestos y %d variantes en el primero; se esperaban 3 y 2", puestos, variantesDelPuesto1)
	}
}

// TestAnalizar_ErroresAProposito estropea una copia del banco de quince maneras distintas y
// comprueba que cada error aparece en el reporte con su hoja, fila, columna, regla y gravedad.
func TestAnalizar_ErroresAProposito(t *testing.T) {
	// esperado describe un hallazgo que debe aparecer. La fila se conoce al aplicar el cambio.
	type esperado struct {
		nombre, regla, hoja, columna, severidad string
		fila                                    int
		contiene                                string // un trozo del mensaje
	}
	var esperados []esperado

	datos := pruebas.ModificarBanco(t, pruebas.LeerBanco(t), func(e *pruebas.Edicion) {
		// anotar registra lo que se espera encontrar tras cada cambio.
		anotar := func(nombre, regla, hoja, columna, severidad string, fila int, contiene string) {
			esperados = append(esperados, esperado{nombre, regla, hoja, columna, severidad, fila, contiene})
		}

		// K06: se desmarca la única opción correcta de PRE-0014-v01 (su primera opción).
		e.Poner("OPCIONES", "opcion_id", "OPC-0053", "es_correcta", "No")
		anotar("pregunta sin opción correcta", "K06", "PREGUNTAS", "", model.SeveridadBloquea,
			e.Fila("PREGUNTAS", "pregunta_rev", "PRE-0014-v01"), "ninguna opción marcada como correcta")

		// K04: la TSH de Elena pierde su unidad.
		anotar("valor numérico sin unidad", "K04", "EVENTOS_CLINICOS", "unidad", model.SeveridadBloquea,
			e.Poner("EVENTOS_CLINICOS", "evento_id", "EVE-0007", "unidad", ""), "le falta la unidad")

		// K27: rango de referencia al revés. Es un AVISO: no impide la carga.
		fila := e.Poner("EVENTOS_CLINICOS", "evento_id", "EVE-0008", "ref_inferior", 4)
		e.Poner("EVENTOS_CLINICOS", "evento_id", "EVE-0008", "ref_superior", 0.4)
		anotar("rango de referencia invertido", "K27", "EVENTOS_CLINICOS", "ref_inferior", model.SeveridadAviso,
			fila, "mayor que el superior")

		// K03: un caso con edad pero sin unidad.
		anotar("edad sin unidad", "K03", "CASOS_MAESTROS", "unidad_edad", model.SeveridadBloquea,
			e.Poner("CASOS_MAESTROS", "caso_rev", "CAS-0005-v01", "unidad_edad", ""), "le falta la unidad")

		// K02: un evento apunta a un caso que no existe.
		anotar("referencia a un caso inexistente", "K02", "EVENTOS_CLINICOS", "caso_rev", model.SeveridadBloquea,
			e.Poner("EVENTOS_CLINICOS", "evento_id", "EVE-0100", "caso_rev", "CAS-9999-v01"), "no existe en la hoja CASOS_MAESTROS")

		// K02: un valor escrito a mano en vez de elegido del desplegable.
		anotar("valor fuera de la lista", "K02", "CASOS_MAESTROS", "sexo", model.SeveridadBloquea,
			e.Poner("CASOS_MAESTROS", "caso_rev", "CAS-0006-v01", "sexo", "Mujer"), "no es un valor válido")

		// K01: dos opciones con el mismo identificador.
		anotar("identificador repetido", "K01", "OPCIONES", "opcion_id", model.SeveridadBloquea,
			e.Poner("OPCIONES", "opcion_id", "OPC-0200", "opcion_id", "OPC-0199"), "está repetido")

		// K11: la variante estándar de Elena (corte 20) intenta mostrar el tratamiento, que
		// ocurre en el orden 40.
		anotar("evento posterior al corte", "K11", "VARIANTE_DATOS", "evento_id", model.SeveridadBloquea,
			e.Poner("VARIANTE_DATOS", "variante_dato_id", "VDA-0010", "evento_id", "EVE-0013"), "información del futuro")

		// K24: la lista blanca nombra un campo privado.
		anotar("campo privado en la lista blanca", "K24", "VARIANTE_DATOS", "campo_caso", model.SeveridadBloquea,
			e.Poner("VARIANTE_DATOS", "variante_dato_id", "VDA-0001", "campo_caso", "titulo_interno"), "privado")

		// K13: el puesto 1 de la misión 1 queda con dos variantes por defecto.
		e.Poner("MISION_PREGUNTAS", "mision_item_id", "MIT-0002", "por_defecto", "Sí")
		anotar("dos variantes por defecto", "K13", "MISION_PREGUNTAS", "por_defecto", model.SeveridadBloquea,
			e.Fila("MISION_PREGUNTAS", "mision_item_id", "MIT-0001"), "exactamente una")

		// K16: «Validado» sin una revisión real aprobada.
		anotar("validado sin revisión", "K16", "CASOS_MAESTROS", "estado_editorial", model.SeveridadBloquea,
			e.Poner("CASOS_MAESTROS", "caso_rev", "CAS-0003-v01", "estado_editorial", "Validado"), "revisión real")

		// K20: una pregunta de demostración colgando de un caso que no lo es.
		anotar("demo mezclado con contenido real", "K20", "PREGUNTAS", "es_demo", model.SeveridadBloquea,
			e.Poner("PREGUNTAS", "pregunta_rev", "PRE-0030-v01", "es_demo", "Sí"), "hereda la marca de su caso")

		// K08: un vínculo con dos destinos.
		anotar("vínculo con dos destinos", "K08", "VINCULOS_RECURSOS", "", model.SeveridadBloquea,
			e.Poner("VINCULOS_RECURSOS", "vinculo_id", "VIN-0001", "nodo_id", "NOD-0001"), "exactamente un destino")

		// FORMATO: una palabra donde va un número.
		anotar("texto en una columna numérica", model.ReglaFormato, "NODOS_DECISION", "orden_corte", model.SeveridadBloquea,
			e.Poner("NODOS_DECISION", "nodo_id", "NOD-0040", "orden_corte", "veinte"), "número entero")

		// OBLIGATORIO: una pregunta sin enunciado.
		anotar("dato obligatorio vacío", model.ReglaObligatorio, "PREGUNTAS", "enunciado", model.SeveridadBloquea,
			e.Poner("PREGUNTAS", "pregunta_rev", "PRE-0050-v01", "enunciado", ""), "Falta completar")
	})

	resultado, err := importer.Analizar(datos, "demo")
	if err != nil {
		t.Fatalf("analizar el banco modificado: %v", err)
	}

	for _, caso := range esperados {
		t.Run(caso.nombre, func(t *testing.T) {
			hallazgo, encontrado := buscar(resultado.Hallazgos, caso.regla, caso.hoja, caso.fila)
			if !encontrado {
				t.Fatalf("no apareció un hallazgo %s en %s fila %d", caso.regla, caso.hoja, caso.fila)
			}
			if hallazgo.Severidad != caso.severidad {
				t.Errorf("gravedad %s; se esperaba %s", hallazgo.Severidad, caso.severidad)
			}
			if hallazgo.Columna != caso.columna {
				t.Errorf("columna %q; se esperaba %q", hallazgo.Columna, caso.columna)
			}
			if !strings.Contains(hallazgo.Mensaje, caso.contiene) {
				t.Errorf("el mensaje no menciona %q: %s", caso.contiene, hallazgo.Mensaje)
			}
			if hallazgo.Clave == "" {
				t.Error("el hallazgo debe decir a qué fila se refiere con su identificador")
			}
		})
	}

	// Con bloqueos no se entrega nada para cargar.
	if resultado.Bloqueos() == 0 {
		t.Error("el banco modificado debía tener bloqueos")
	}
	if len(resultado.Banco.Casos) != 0 {
		t.Errorf("con bloqueos el banco a cargar debe quedar vacío y trae %d casos", len(resultado.Banco.Casos))
	}
	// El reporte sale ordenado: todos los bloqueos antes que el primer aviso.
	vistoAviso := false
	for _, hallazgo := range resultado.Hallazgos {
		if hallazgo.Severidad == model.SeveridadAviso {
			vistoAviso = true
		} else if vistoAviso {
			t.Fatal("hay un bloqueo después de un aviso: el reporte no está ordenado")
		}
	}
}

// TestAnalizar_Estructura: paso 1 del importador. Si alguien renombró una hoja o una
// columna, se detiene ahí con un mensaje claro y no sigue validando.
func TestAnalizar_Estructura(t *testing.T) {
	original := pruebas.LeerBanco(t)
	casos := []struct {
		nombre   string
		cambio   func(e *pruebas.Edicion)
		hoja     string
		columna  string
		contiene string
	}{
		{
			nombre:   "hoja renombrada",
			cambio:   func(e *pruebas.Edicion) { e.RenombrarHoja("OPCIONES", "ALTERNATIVAS") },
			hoja:     "OPCIONES",
			contiene: "Falta la hoja OPCIONES",
		},
		{
			nombre:   "columna renombrada",
			cambio:   func(e *pruebas.Edicion) { e.RenombrarColumna("PREGUNTAS", "enunciado", "texto_pregunta") },
			hoja:     "PREGUNTAS",
			columna:  "enunciado",
			contiene: "falta la columna «enunciado»",
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			resultado, err := importer.Analizar(pruebas.ModificarBanco(t, original, caso.cambio), "demo")
			if err != nil {
				t.Fatalf("analizar: %v", err)
			}
			if len(resultado.Hallazgos) != 1 {
				t.Fatalf("se esperaba un único hallazgo de estructura y hay %d", len(resultado.Hallazgos))
			}
			hallazgo := resultado.Hallazgos[0]
			if hallazgo.Regla != model.ReglaEstructura || hallazgo.Severidad != model.SeveridadBloquea ||
				hallazgo.Hoja != caso.hoja || hallazgo.Columna != caso.columna {
				t.Errorf("hallazgo inesperado: %+v", hallazgo)
			}
			if !strings.Contains(hallazgo.Mensaje, caso.contiene) {
				t.Errorf("mensaje: %s", hallazgo.Mensaje)
			}
		})
	}
}

// TestAnalizar_ArchivoQueNoEsExcel: un archivo cualquiera da un error, no un reporte.
func TestAnalizar_ArchivoQueNoEsExcel(t *testing.T) {
	if _, err := importer.Analizar([]byte("esto no es un excel"), "demo"); err == nil {
		t.Fatal("un archivo que no es .xlsx debía dar un error")
	}
}

// TestAnalizar_EntornoProd: en producción solo entra lo validado y que no sea demo. El banco
// actual no tiene nada validado, así que se quedan fuera todos los casos; los catálogos sí
// entran.
func TestAnalizar_EntornoProd(t *testing.T) {
	resultado, err := importer.Analizar(pruebas.LeerBanco(t), "prod")
	if err != nil {
		t.Fatalf("analizar: %v", err)
	}
	if len(resultado.Banco.Casos) != 0 || len(resultado.Banco.Misiones) != 0 || len(resultado.Banco.Eventos) != 0 {
		t.Errorf("en prod no debía entrar contenido sin validar: %d casos, %d misiones, %d eventos",
			len(resultado.Banco.Casos), len(resultado.Banco.Misiones), len(resultado.Banco.Eventos))
	}
	if len(resultado.Banco.Catalogos) != 237 || len(resultado.Banco.Mundos) != 2 {
		t.Errorf("los catálogos y mundos sí entran: %d y %d", len(resultado.Banco.Catalogos), len(resultado.Banco.Mundos))
	}
	if resultado.Omitidas[model.TablaCaso] != 26 || resultado.Leidas[model.TablaCaso] != 26 {
		t.Errorf("casos leídos %d, omitidos %d; se esperaban 26 y 26",
			resultado.Leidas[model.TablaCaso], resultado.Omitidas[model.TablaCaso])
	}
	if _, avisado := buscar(resultado.Hallazgos, model.ReglaEntorno, "CASOS_MAESTROS", 0); !avisado {
		t.Error("debía avisar de que el entorno dejó casos fuera")
	}
}
