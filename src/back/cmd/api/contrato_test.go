// Pruebas de contrato de la API.
//
// Capa: arranque (se prueba la aplicación completa, armada con construirAplicacion, igual
// que en producción: router → middleware → controller → service → repository → PostgreSQL).
//
// Qué comprueban: el CONTRATO DE VISIBILIDAD. Fallan si alguna respuesta al alumno incluye:
//
//   - `es_correcta` antes de que la corrección pueda mostrarse;
//   - alguna de las claves privadas: interpretacion_dato, rol_problema, tema_codigo,
//     objetivo, titulo_interno o notas;
//   - el VALOR de un dato privado (un título interno, un objetivo, una nota editorial),
//     aunque viniera bajo otro nombre.
//
// La primera prueba recorre las 34 misiones del banco real de principio a fin.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"oddysmedic/internal/config"
	"oddysmedic/internal/middleware"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// clavesPrivadas son los nombres de campo que nunca pueden aparecer en una respuesta al
// alumno (decisión D13 del PDF de mapeo y pedido de la etapa 5).
var clavesPrivadas = []string{
	"interpretacion_dato", "rol_problema", "tema_codigo", "tema", "objetivo", "titulo_interno",
	"notas", "notas_editoriales", "nota_editorial",
}

// claveDeCorreccion es el campo que solo puede aparecer tras responder.
const claveDeCorreccion = "es_correcta"

// cliente hace peticiones a la aplicación en memoria, como lo haría el navegador.
type cliente struct {
	t          *testing.T
	aplicacion http.Handler
	estudiante string
}

// respuesta es lo que devolvió la API: el código, el texto crudo y el JSON ya interpretado.
type respuesta struct {
	estado    int
	cuerpo    string
	json      any
	cabeceras http.Header
}

// pedir envía una petición JSON y devuelve la respuesta.
func (c *cliente) pedir(metodo, ruta string, cuerpo any) respuesta {
	c.t.Helper()
	var contenido bytes.Buffer
	if cuerpo != nil {
		if err := json.NewEncoder(&contenido).Encode(cuerpo); err != nil {
			c.t.Fatalf("codificar el cuerpo: %v", err)
		}
	}
	peticion := httptest.NewRequest(metodo, ruta, &contenido)
	peticion.Header.Set("Content-Type", "application/json")
	if c.estudiante != "" {
		peticion.Header.Set(middleware.CabeceraEstudiante, c.estudiante)
	}
	// httptest.NewRecorder es una respuesta falsa que guarda lo que el servidor escribe:
	// permite probar la API sin abrir un puerto.
	grabadora := httptest.NewRecorder()
	c.aplicacion.ServeHTTP(grabadora, peticion)

	r := respuesta{estado: grabadora.Code, cuerpo: grabadora.Body.String(), cabeceras: grabadora.Header()}
	if r.cuerpo != "" {
		if err := json.Unmarshal(grabadora.Body.Bytes(), &r.json); err != nil {
			c.t.Fatalf("%s %s devolvió algo que no es JSON: %s", metodo, ruta, r.cuerpo)
		}
	}
	return r
}

// ok exige un código 2xx y devuelve el cuerpo como objeto JSON.
func (c *cliente) ok(metodo, ruta string, cuerpo any) map[string]any {
	c.t.Helper()
	r := c.pedir(metodo, ruta, cuerpo)
	if r.estado < 200 || r.estado > 299 {
		c.t.Fatalf("%s %s respondió %d: %s", metodo, ruta, r.estado, r.cuerpo)
	}
	objeto, _ := r.json.(map[string]any)
	return objeto
}

// clavesDe recorre un JSON entero y devuelve todos los nombres de campo que aparecen.
//
// Es recursiva: un objeto puede contener listas y otros objetos a cualquier profundidad.
func clavesDe(valor any, encontradas map[string]bool) {
	switch v := valor.(type) {
	case map[string]any:
		for clave, hijo := range v {
			encontradas[clave] = true
			clavesDe(hijo, encontradas)
		}
	case []any:
		for _, hijo := range v {
			clavesDe(hijo, encontradas)
		}
	}
}

// vigilante acumula lo que NO debe aparecer y revisa cada respuesta.
type vigilante struct {
	t *testing.T
	// valoresPrivados son textos sacados de la base (títulos internos, objetivos, notas).
	valoresPrivados []string
	// textosDeCorreccion son textos que SOLO pueden salir tras responder: los títulos y contenidos
	// de las perlas. Antes de que la corrección pueda mostrarse, no deben aparecer.
	textosDeCorreccion []string
}

// revisar comprueba que una respuesta al alumno no filtra nada privado.
//
// Parámetros: donde, la petición que se revisa; r, su respuesta; permiteCorreccion, si en
// este punto ya puede aparecer es_correcta.
func (v *vigilante) revisar(donde string, r respuesta, permiteCorreccion bool) {
	v.t.Helper()
	claves := map[string]bool{}
	clavesDe(r.json, claves)

	for _, privada := range clavesPrivadas {
		if claves[privada] {
			v.t.Errorf("%s: la respuesta incluye la clave privada %q", donde, privada)
		}
	}
	if !permiteCorreccion {
		for _, clave := range []string{claveDeCorreccion, "explicacion", "error_probable", "para_recordar", "perla", "perlas"} {
			if claves[clave] {
				v.t.Errorf("%s: la respuesta incluye %q antes de que la corrección pueda mostrarse", donde, clave)
			}
		}
		for _, texto := range v.textosDeCorreccion {
			if strings.Contains(r.cuerpo, texto) {
				v.t.Errorf("%s: la respuesta contiene el texto de una perla antes de responder: %q", donde, texto)
			}
		}
	}
	for _, privado := range v.valoresPrivados {
		// El título de una perla del banco coincide con el objetivo de su nodo (misma redacción en el
		// Excel). Tras responder la perla puede mostrarse, y con ella ese texto; antes, nunca (arriba
		// se vigila el texto de cada perla).
		if permiteCorreccion && v.textosDeCorreccion != nil && slices.Contains(v.textosDeCorreccion, privado) {
			continue
		}
		if strings.Contains(r.cuerpo, privado) {
			v.t.Errorf("%s: la respuesta contiene un dato privado: %q", donde, privado)
		}
	}
}

// nuevaAplicacion arma la API sobre una base de prueba.
func nuevaAplicacion(t *testing.T, base *pruebas.Base) *cliente {
	t.Helper()
	cfg := config.Config{Entorno: config.EntornoDemo, BytesMaximosExcel: 20 << 20, OrigenesCORS: []string{"http://localhost:5173"}}
	return &cliente{t: t, aplicacion: construirAplicacion(cfg, base.BD)}
}

// conEstudiante crea un estudiante por la API y devuelve un cliente identificado como él.
func (c *cliente) conEstudiante() *cliente {
	c.t.Helper()
	creado := c.ok(http.MethodPost, "/api/estudiantes", nil)
	return &cliente{t: c.t, aplicacion: c.aplicacion, estudiante: creado["id"].(string)}
}

// cargarBancoReal carga docs/banco.xlsx en la base de prueba, en entorno demo.
func cargarBancoReal(t *testing.T, base *pruebas.Base) {
	t.Helper()
	importador := service.NuevoImportacionService(base.BD, repository.NuevoImportacionPG(base.BD), repository.NuevoCargaPG(base.BD))
	importacion, err := importador.Ejecutar(context.Background(), service.SolicitudDeImportacion{
		Archivo: "banco.xlsx", Contenido: pruebas.LeerBanco(t), Modo: model.ModoCargar, Entorno: config.EntornoDemo,
	})
	if err != nil || importacion.Estado != model.ImportacionCargada {
		t.Fatalf("cargar el banco: estado %q, error %v", importacion.Estado, err)
	}
}

// valoresPrivadosDeLaBase reúne los textos privados que hay en la base: si alguno aparece en
// una respuesta al alumno, hay una fuga.
func valoresPrivadosDeLaBase(t *testing.T, base *pruebas.Base) []string {
	t.Helper()
	var valores []string
	// string_agg junta todos los valores con un separador que no aparece en el contenido.
	const separador = "␞"
	consultas := []string{
		`SELECT string_agg(titulo_interno, '` + separador + `') FROM caso`,
		`SELECT string_agg(notas_editoriales, '` + separador + `') FROM caso WHERE notas_editoriales IS NOT NULL`,
		`SELECT string_agg(DISTINCT tema_codigo, '` + separador + `') FROM caso`,
		`SELECT string_agg(objetivo, '` + separador + `') FROM nodo`,
		`SELECT string_agg(objetivo, '` + separador + `') FROM mision WHERE objetivo IS NOT NULL`,
		`SELECT string_agg(nota_editorial, '` + separador + `') FROM evento WHERE nota_editorial IS NOT NULL`,
	}
	for _, consulta := range consultas {
		var junto *string
		base.Valor(t, []any{&junto}, consulta)
		if junto != nil {
			valores = append(valores, strings.Split(*junto, separador)...)
		}
	}
	if len(valores) == 0 {
		t.Fatal("no se encontraron valores privados en la base: la prueba no estaría comprobando nada")
	}
	return valores
}

// textosDeLasPerlas reúne los títulos y contenidos de todas las perlas de la base: no pueden
// aparecer en ninguna respuesta anterior a la corrección (la perla solo sale tras responder).
func textosDeLasPerlas(t *testing.T, base *pruebas.Base) []string {
	t.Helper()
	textos := base.Mapa(t, `SELECT clave_excel, titulo || '␞' || contenido FROM recurso WHERE tipo = 'Perla'`)
	var lista []string
	for _, junto := range textos {
		lista = append(lista, strings.Split(junto, "␞")...)
	}
	if len(lista) == 0 {
		t.Fatal("el banco no tiene perlas: la prueba no estaría comprobando nada")
	}
	return lista
}

// textosDeExamen reúne las explicaciones y los «para recordar» de las preguntas tipo examen: como las
// perlas, no pueden aparecer en ninguna respuesta anterior a la corrección.
func textosDeExamen(t *testing.T, base *pruebas.Base) []string {
	t.Helper()
	textos := base.Mapa(t, `SELECT codigo, explicacion || '␞' || coalesce(retroalimentacion, '') FROM pregunta WHERE formato = 'Examen'`)
	var lista []string
	for _, junto := range textos {
		for _, texto := range strings.Split(junto, "␞") {
			if texto != "" {
				lista = append(lista, texto)
			}
		}
	}
	if len(lista) == 0 {
		t.Fatal("no hay preguntas tipo examen: la prueba no estaría comprobando nada")
	}
	return lista
}

// TestContrato_NingunaRespuestaAlAlumnoFiltraDatosPrivados juega las 34 misiones del banco
// real, parada por parada, y revisa cada respuesta de la API.
func TestContrato_NingunaRespuestaAlAlumnoFiltraDatosPrivados(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	// Con el banco de examen cargado, quien falla recibe además paradas de refuerzo (D-45): también se vigilan.
	cargarBancoDeExamen(t, base)
	anonimo := nuevaAplicacion(t, base)
	alumno := anonimo.conEstudiante()
	guardia := &vigilante{t: t, valoresPrivados: valoresPrivadosDeLaBase(t, base), textosDeCorreccion: textosDeLasPerlas(t, base)}
	guardia.textosDeCorreccion = append(guardia.textosDeCorreccion, textosDeExamen(t, base)...)
	refuerzosVistos := 0

	// --- Navegación: nada de esto puede traer correcciones.
	guardia.revisar("GET /api/mundos", alumno.pedir(http.MethodGet, "/api/mundos", nil), false)
	guardia.revisar("GET territorios", alumno.pedir(http.MethodGet, "/api/mundos/MUN-MI/territorios", nil), false)
	lista := alumno.pedir(http.MethodGet, "/api/territorios/TER-ENDO/misiones", nil)
	guardia.revisar("GET misiones", lista, false)
	guardia.revisar("GET siguiente-caso", alumno.pedir(http.MethodGet, "/api/siguiente-caso", nil), false)

	misiones := lista.json.(map[string]any)["misiones"].([]any)
	if len(misiones) != 34 {
		t.Fatalf("el territorio debía listar 34 misiones y lista %d", len(misiones))
	}

	// Cuántas misiones tienen «Al finalizar» en el Excel: la política efectiva las ignora.
	conExcelAlFinalizar := 0
	for _, elemento := range misiones {
		mision := elemento.(map[string]any)
		id, titulo := mision["id"].(string), mision["titulo_publico"].(string)

		guardia.revisar("GET misión «"+titulo+"»", alumno.pedir(http.MethodGet, "/api/misiones/"+id, nil), false)

		creada := alumno.pedir(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": id})
		if creada.estado != http.StatusCreated {
			t.Fatalf("iniciar «%s»: %d %s", titulo, creada.estado, creada.cuerpo)
		}
		guardia.revisar("POST sesión «"+titulo+"»", creada, false)
		sesion := creada.json.(map[string]any)
		sesionID := sesion["id"].(string)
		// La política que informa la API es siempre la efectiva (D-34), no la del Excel.
		if sesion["feedback_aprendizaje"] != model.PoliticaDeFeedbackEfectiva {
			t.Errorf("«%s»: la sesión informa la política «%s»; debía ser «%s»",
				titulo, sesion["feedback_aprendizaje"], model.PoliticaDeFeedbackEfectiva)
		}
		var politicaDelExcel string
		base.Valor(t, []any{&politicaDelExcel}, `SELECT feedback_aprendizaje FROM mision WHERE id::text = $1`, id)
		if politicaDelExcel == model.FeedbackAlFinalizar {
			conExcelAlFinalizar++
		}

		paradas := len(sesion["paradas"].([]any))
		for orden := 1; orden <= paradas; orden++ {
			donde := fmt.Sprintf("«%s» parada %d", titulo, orden)

			// La parada, ANTES de responder: nunca trae la corrección.
			vista := alumno.pedir(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
			if vista.estado != http.StatusOK {
				t.Fatalf("%s: %d %s", donde, vista.estado, vista.cuerpo)
			}
			guardia.revisar("GET "+donde, vista, false)
			parada := vista.json.(map[string]any)
			opciones := parada["opciones"].([]any)
			if parada["tipo"] == model.ParadaRefuerzo {
				// Una pregunta tipo examen no tiene paciente ni datos: solo enunciado y cuatro opciones.
				refuerzosVistos++
				if len(opciones) != 4 || len(parada["datos"].([]any)) != 0 {
					t.Errorf("%s (refuerzo): %d opciones y %d datos", donde, len(opciones), len(parada["datos"].([]any)))
				}
			} else {
				// Sección E: los datos son exactamente la lista blanca de la variante (ver contrato_datos_test.go).
				verificarDatosDeLaParada(t, base, donde, sesionID, orden, vista)
				if len(opciones) < 2 || len(parada["datos"].([]any)) == 0 {
					t.Errorf("%s: %d opciones y %d datos", donde, len(opciones), len(parada["datos"].([]any)))
				}
			}

			// Se responde con la primera opción.
			enviado := alumno.pedir(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
				"orden": orden, "tipo_respuesta": model.RespuestaOpcion,
				"opcion_id": opciones[0].(map[string]any)["id"], "confianza": model.ConfianzaAlgo,
			})
			if enviado.estado != http.StatusCreated {
				t.Fatalf("responder %s: %d %s", donde, enviado.estado, enviado.cuerpo)
			}
			// Tras responder: la corrección llega SIEMPRE, en todas las misiones (D-34).
			guardia.revisar("POST intento "+donde, enviado, true)
			if _, traeCorreccion := enviado.json.(map[string]any)["correccion"]; !traeCorreccion {
				t.Errorf("%s: la respuesta no trae corrección", donde)
			}
			// Si falló, la respuesta abre la parada de refuerzo: se sigue hasta que la misión termine.
			if siguiente, hay := enviado.json.(map[string]any)["siguiente_orden"].(float64); hay && int(siguiente) > paradas {
				paradas = int(siguiente)
			}

			// La sesión y la parada ya respondida siguen abiertas a la consulta: ninguna misión
			// devuelve 409 por «sesión abierta» al pedir la corrección de una parada respondida.
			guardia.revisar("GET sesión tras "+donde, alumno.pedir(http.MethodGet, "/api/sesiones/"+sesionID, nil), true)
			releida := alumno.pedir(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
			if releida.estado != http.StatusOK {
				t.Fatalf("%s: releer la parada respondida dio %d (¿409 por sesión abierta?): %s", donde, releida.estado, releida.cuerpo)
			}
			guardia.revisar("GET parada respondida "+donde, releida, true)
			if _, traeCorreccion := releida.json.(map[string]any)["correccion"]; !traeCorreccion {
				t.Errorf("%s: la parada respondida no trae su corrección", donde)
			}
		}

		// El resultado: aquí SÍ debe venir la corrección completa.
		resultado := alumno.pedir(http.MethodGet, "/api/sesiones/"+sesionID+"/resultado", nil)
		if resultado.estado != http.StatusOK {
			t.Fatalf("resultado de «%s»: %d %s", titulo, resultado.estado, resultado.cuerpo)
		}
		guardia.revisar("GET resultado «"+titulo+"»", resultado, true)
		claves := map[string]bool{}
		clavesDe(resultado.json, claves)
		if !claves[claveDeCorreccion] {
			t.Errorf("el resultado de «%s» no trae la corrección", titulo)
		}
	}

	if refuerzosVistos == 0 {
		t.Error("ninguna misión abrió una parada de refuerzo: la prueba no vigiló ese camino")
	}

	// El Excel marca «Al finalizar» en 33 de las 34 misiones; la prueba confirma que el banco
	// real sigue así, o sea, que el comportamiento inmediato viene de la política y no del dato.
	if conExcelAlFinalizar != 33 {
		t.Errorf("misiones con «Al finalizar» en el Excel: %d; se esperaban 33", conExcelAlFinalizar)
	}

	// --- Con todo jugado: progreso y siguiente caso.
	guardia.revisar("GET progreso", alumno.pedir(http.MethodGet, "/api/progreso", nil), true)
	guardia.revisar("GET siguiente-caso (final)", alumno.pedir(http.MethodGet, "/api/siguiente-caso", nil), false)
	guardia.revisar("GET misiones (final)", alumno.pedir(http.MethodGet, "/api/territorios/TER-ENDO/misiones", nil), false)
}

// TestContrato_ElProgresoCuentaLaRespuestaAlInstante: con el feedback inmediato en todas las
// misiones, una misión que el Excel marca «Al finalizar» y que está a medias ya aparece en el
// progreso con la respuesta dada. El RESULTADO de la sesión, en cambio, sigue siendo del final:
// pedirlo con la sesión abierta da 409.
func TestContrato_ElProgresoCuentaLaRespuestaAlInstante(t *testing.T) {
	base := pruebas.NuevaBase(t)
	pruebas.SembrarContenidoMinimo(t, base)
	alumno := (&cliente{t: t, aplicacion: nuevaAplicacion(t, base).aplicacion, estudiante: pruebas.IDEstudiante})

	// Misión 1 (2 paradas). El Excel la marca «Al finalizar» y se responde solo la primera.
	base.Ejecutar(t, `UPDATE mision SET feedback_aprendizaje = 'Al finalizar' WHERE id = $1`, pruebas.IDMision1)
	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": pruebas.IDMision1})
	sesionID := sesion["id"].(string)
	alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID+"/paradas/1", nil)
	enviado := alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
		"orden": 1, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": pruebas.IDOpcionA1Error,
	})
	if _, hay := enviado["correccion"]; !hay {
		t.Error("la respuesta de una misión «Al finalizar» en el Excel debía traer la corrección")
	}

	progreso := alumno.ok(http.MethodGet, "/api/progreso", nil)
	if historial := progreso["historial"].([]any); len(historial) != 1 {
		t.Errorf("el progreso muestra %d respuestas y debía mostrar la 1 ya dada", len(historial))
	}
	resultado := alumno.pedir(http.MethodGet, "/api/sesiones/"+sesionID+"/resultado", nil)
	if resultado.estado != http.StatusConflict {
		t.Errorf("pedir el RESULTADO de una sesión abierta debía dar 409 y dio %d", resultado.estado)
	}
}

// TestContrato_ElServidorFiltraPorElCorte: aunque la lista blanca de una variante nombrara
// un evento del futuro, el servidor no lo envía. El contenido mínimo trae ese caso a
// propósito (ver internal/pruebas/contenido.go).
func TestContrato_ElServidorFiltraPorElCorte(t *testing.T) {
	base := pruebas.NuevaBase(t)
	pruebas.SembrarContenidoMinimo(t, base)
	// Con θ = 1 el motor elige la variante estándar, que es la que lista el evento futuro.
	base.Ejecutar(t, `INSERT INTO estado_competencia (estudiante_id, competencia_codigo, theta, n, estado)
	                  VALUES ($1, $2, 1, 5, 'En progreso')`, pruebas.IDEstudiante, pruebas.CodigoCompetencia1)
	alumno := &cliente{t: t, aplicacion: nuevaAplicacion(t, base).aplicacion, estudiante: pruebas.IDEstudiante}

	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": pruebas.IDMision1})
	vista := alumno.pedir(http.MethodGet, "/api/sesiones/"+sesion["id"].(string)+"/paradas/1", nil)

	parada := vista.json.(map[string]any)
	if parada["variante"].(map[string]any)["nombre"] != "Estándar" {
		t.Fatalf("la prueba necesita la variante estándar y salió %v", parada["variante"])
	}
	prohibidos := map[string]string{
		"DIAGNOSTICO-FUTURO":       "un evento posterior al corte del nodo",
		pruebas.TituloInternoCasoA: "el título interno del caso",
		pruebas.ObjetivoPrivado:    "el objetivo del nodo o de la misión",
		pruebas.NotaPrivada:        "una nota editorial",
		`"Alto"`:                   "la interpretación del dato (el laboratorio va sin «alto» ni «bajo»)",
	}
	for texto, que := range prohibidos {
		if strings.Contains(vista.cuerpo, texto) {
			t.Errorf("la parada revela %s: aparece %s", que, texto)
		}
	}
	// Lo autorizado y anterior al corte sí está, con su valor crudo y su referencia.
	for _, esperado := range []string{`"TSH"`, `"24 mUI/L"`, `"0.4–4 mUI/L"`, `"68 años"`} {
		if !strings.Contains(vista.cuerpo, esperado) {
			t.Errorf("la parada debía incluir %s: %s", esperado, vista.cuerpo)
		}
	}
	// La variante estándar no autoriza «antecedentes» (la guiada sí): no debe verse.
	if strings.Contains(vista.cuerpo, "Antecedentes de Ana") {
		t.Error("la parada muestra un campo del caso que su variante no autoriza")
	}
}

// TestContrato_FlujoDelAlumno recorre una misión con corrección inmediata y comprueba, valor
// por valor, lo que el servidor envía en cada paso.
func TestContrato_FlujoDelAlumno(t *testing.T) {
	base := pruebas.NuevaBase(t)
	pruebas.SembrarContenidoMinimo(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()

	// Siguiente caso para un alumno nuevo: la misión 2 (ver el cálculo en
	// internal/service/motor_service_test.go).
	siguiente := alumno.ok(http.MethodGet, "/api/siguiente-caso", nil)
	if siguiente["mision"].(map[string]any)["id"] != pruebas.IDMision2 || siguiente["regla"] != "cercana_a_tu_nivel" {
		t.Errorf("siguiente caso inesperado: %v", siguiente)
	}

	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": pruebas.IDMision1})
	sesionID := sesion["id"].(string)
	if sesion["parada_actual"].(float64) != 1 || sesion["estado"] != model.SesionEnCurso {
		t.Errorf("sesión recién creada: %v", sesion)
	}

	// No se puede saltar a la parada 2 sin responder la 1.
	if salto := alumno.pedir(http.MethodGet, "/api/sesiones/"+sesionID+"/paradas/2", nil); salto.estado != http.StatusConflict {
		t.Errorf("pedir la parada 2 antes de tiempo debía dar 409 y dio %d", salto.estado)
	}

	parada := alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID+"/paradas/1", nil)
	eleccion := parada["eleccion"].(map[string]any)
	// Alumno nuevo: el motor elige la guiada, con P = 0,7168 → 72 %.
	if parada["variante"].(map[string]any)["nombre"] != "Guiada" || eleccion["probabilidad"].(float64) != 72 ||
		eleccion["hubo_alternativas"] != true {
		t.Errorf("variante y elección: %v / %v", parada["variante"], eleccion)
	}
	if parada["titulo"] != "Diagnóstico" || parada["total"].(float64) != 2 {
		t.Errorf("título %v, total %v", parada["titulo"], parada["total"])
	}

	// Se responde con el distractor que tiene un error probable.
	intento := alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
		"orden": 1, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": pruebas.IDOpcionA1Error, "confianza": model.ConfianzaMucho,
	})
	correccion := intento["correccion"].(map[string]any)
	if correccion["resultado"] != model.ResultadoIncorrecta || intento["siguiente_orden"].(float64) != 2 || intento["sesion_finalizada"] != false {
		t.Errorf("intento: %v", intento)
	}
	var correctas, elegidasConError int
	for _, elemento := range correccion["opciones"].([]any) {
		opcion := elemento.(map[string]any)
		if opcion["es_correcta"] == true {
			correctas++
		}
		if opcion["elegida"] == true && opcion["error_probable"] == "Confunde A con B" {
			elegidasConError++
		}
	}
	if correctas != 1 || elegidasConError != 1 {
		t.Errorf("corrección: %d correctas y %d elegidas con su error probable; se esperaba 1 y 1", correctas, elegidasConError)
	}
	// Guiada (d = −0,5): P = 0,7168; falla → θ = −0,7168 → σ(θ) = 0,328 → 33 %. Con una sola
	// respuesta todavía no hay evidencia suficiente.
	despues := correccion["competencia"].(map[string]any)["despues"].(map[string]any)
	if despues["nivel"].(float64) != 33 || despues["tiene_evidencia"] != false || despues["estado"] != "Sin evidencia suficiente" {
		t.Errorf("competencia después: %v", despues)
	}

	// Segunda y última parada: «No sé» no está permitido en esa variante.
	alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID+"/paradas/2", nil)
	noSe := alumno.pedir(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{"orden": 2, "tipo_respuesta": model.RespuestaNoSe})
	if noSe.estado != http.StatusBadRequest || noSe.json.(map[string]any)["campo"] != "tipo_respuesta" {
		t.Errorf("«No sé» no permitido debía dar 400 en tipo_respuesta: %d %s", noSe.estado, noSe.cuerpo)
	}
	ultimo := alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
		"orden": 2, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": pruebas.IDOpcionA2Correcta,
	})
	if ultimo["sesion_finalizada"] != true {
		t.Errorf("la última respuesta debía cerrar la sesión: %v", ultimo)
	}
	// Responder otra vez la misma parada: conflicto.
	if repetido := alumno.pedir(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
		"orden": 2, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": pruebas.IDOpcionA2Correcta,
	}); repetido.estado != http.StatusConflict {
		t.Errorf("responder dos veces debía dar 409 y dio %d", repetido.estado)
	}

	// Calificación al cerrar el caso.
	if fuera := alumno.pedir(http.MethodPost, "/api/sesiones/"+sesionID+"/feedback", map[string]any{"calificacion": 6}); fuera.estado != http.StatusBadRequest {
		t.Errorf("una calificación de 6 debía dar 400 y dio %d", fuera.estado)
	}
	alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/feedback", map[string]any{"calificacion": 4, "comentario": "Me gustó el caso"})

	resultado := alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID+"/resultado", nil)
	resumen := resultado["resumen"].(map[string]any)
	if resumen["total"].(float64) != 2 || resumen["correctas"].(float64) != 1 || resumen["incorrectas"].(float64) != 1 {
		t.Errorf("resumen: %v", resumen)
	}
	if len(resultado["competencias"].([]any)) != 2 || len(resultado["paradas"].([]any)) != 2 {
		t.Errorf("el resultado debía traer 2 competencias y 2 paradas: %v", resultado)
	}
	if feedback := resultado["feedback"].(map[string]any); feedback["calificacion"].(float64) != 4 || feedback["comentario"] != "Me gustó el caso" {
		t.Errorf("feedback: %v", feedback)
	}
	var calificacion int
	base.Valor(t, []any{&calificacion}, `SELECT calificacion FROM feedback_sesion WHERE sesion_id = $1`, sesionID)
	if calificacion != 4 {
		t.Errorf("feedback_sesion.calificacion = %d", calificacion)
	}

	// Progreso: lo que se ve tras un caso.
	progreso := alumno.ok(http.MethodGet, "/api/progreso", nil)
	general := progreso["resumen"].(map[string]any)
	if general["respuestas"].(float64) != 2 || general["correctas"].(float64) != 1 || general["muy_seguro_y_erro"].(float64) != 1 {
		t.Errorf("resumen del progreso: %v", general)
	}
	if errores := progreso["errores"].([]any); len(errores) != 1 || errores[0].(map[string]any)["titulo"] != "Confunde A con B" {
		t.Errorf("errores: %v", progreso["errores"])
	}
	avance := progreso["avance"].([]any)[0].(map[string]any)
	if avance["completadas"].(float64) != 1 || avance["total"].(float64) != 2 {
		t.Errorf("avance: %v", avance)
	}
	// Decisiones del sistema: la variante elegida para la parada 1 y la recomendación.
	if len(progreso["decisiones"].([]any)) < 2 {
		t.Errorf("se esperaban al menos 2 decisiones del sistema: %v", progreso["decisiones"])
	}

	// La misión jugada aparece como completada, con sus marcas.
	lista := alumno.ok(http.MethodGet, "/api/territorios/TER-1/misiones", nil)
	for _, elemento := range lista["misiones"].([]any) {
		mision := elemento.(map[string]any)
		if mision["id"] == pruebas.IDMision1 && (mision["estado"] != model.MisionCompletada || len(mision["marcas"].([]any)) != 2) {
			t.Errorf("la misión 1 debía estar completada con 2 marcas: %v", mision)
		}
	}
}

// TestContrato_Errores comprueba el código HTTP y la forma del cuerpo de cada tipo de error.
func TestContrato_Errores(t *testing.T) {
	base := pruebas.NuevaBase(t)
	pruebas.SembrarContenidoMinimo(t, base)
	anonimo := nuevaAplicacion(t, base)
	alumno := &cliente{t: t, aplicacion: anonimo.aplicacion, estudiante: pruebas.IDEstudiante}
	const idQueNoExiste = "00000000-0000-0000-0000-00000000ffff"

	casos := []struct {
		nombre       string
		cliente      *cliente
		metodo, ruta string
		cuerpo       any
		estado       int
		codigo       string
	}{
		{"sin identificar al estudiante", anonimo, http.MethodGet, "/api/progreso", nil, http.StatusUnauthorized, "sin_estudiante"},
		{"estudiante que no existe", &cliente{t: t, aplicacion: anonimo.aplicacion, estudiante: idQueNoExiste},
			http.MethodGet, "/api/progreso", nil, http.StatusUnauthorized, "estudiante_desconocido"},
		{"estudiante con un id mal formado", &cliente{t: t, aplicacion: anonimo.aplicacion, estudiante: "no-soy-un-uuid"},
			http.MethodGet, "/api/progreso", nil, http.StatusUnauthorized, "estudiante_desconocido"},
		{"misión que no existe", alumno, http.MethodGet, "/api/misiones/" + idQueNoExiste, nil, http.StatusNotFound, "no_encontrado"},
		{"misión con un id mal formado", alumno, http.MethodGet, "/api/misiones/abc", nil, http.StatusNotFound, "no_encontrado"},
		{"mundo que no existe", alumno, http.MethodGet, "/api/mundos/MUN-NO/territorios", nil, http.StatusNotFound, "no_encontrado"},
		{"territorio que no existe", alumno, http.MethodGet, "/api/territorios/TER-NO/misiones", nil, http.StatusNotFound, "no_encontrado"},
		{"sesión que no existe", alumno, http.MethodGet, "/api/sesiones/" + idQueNoExiste, nil, http.StatusNotFound, "no_encontrado"},
		{"iniciar sin decir qué misión", alumno, http.MethodPost, "/api/sesiones", map[string]any{}, http.StatusBadRequest, "validacion"},
		{"un campo que la API no conoce", alumno, http.MethodPost, "/api/sesiones", map[string]any{"mision": "x"}, http.StatusBadRequest, "validacion"},
		{"iniciar una misión que no existe", alumno, http.MethodPost, "/api/sesiones", map[string]any{"mision_id": idQueNoExiste}, http.StatusNotFound, "no_encontrado"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			r := caso.cliente.pedir(caso.metodo, caso.ruta, caso.cuerpo)
			cuerpo, _ := r.json.(map[string]any)
			if r.estado != caso.estado || cuerpo["codigo"] != caso.codigo {
				t.Fatalf("respondió %d %v; se esperaba %d %s", r.estado, cuerpo, caso.estado, caso.codigo)
			}
			if mensaje, _ := cuerpo["mensaje"].(string); mensaje == "" {
				t.Error("todo error debe traer un mensaje para la persona")
			}
		})
	}

	// La sesión de otro alumno se responde igual que una que no existe: 404.
	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": pruebas.IDMision1})
	otro := anonimo.conEstudiante()
	if ajena := otro.pedir(http.MethodGet, "/api/sesiones/"+sesion["id"].(string), nil); ajena.estado != http.StatusNotFound {
		t.Errorf("ver la sesión de otro alumno debía dar 404 y dio %d", ajena.estado)
	}
}

// TestContrato_CORS: el navegador solo recibe permiso si llama desde un origen autorizado.
func TestContrato_CORS(t *testing.T) {
	base := pruebas.NuevaBase(t)
	aplicacion := nuevaAplicacion(t, base).aplicacion

	casos := []struct {
		nombre, origen, permitido string
	}{
		{"origen autorizado", "http://localhost:5173", "http://localhost:5173"},
		{"origen desconocido", "http://sitio-ajeno.example", ""},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			// La «consulta previa» que hace el navegador antes de un POST con JSON.
			peticion := httptest.NewRequest(http.MethodOptions, "/api/sesiones", nil)
			peticion.Header.Set("Origin", caso.origen)
			grabadora := httptest.NewRecorder()
			aplicacion.ServeHTTP(grabadora, peticion)

			if grabadora.Code != http.StatusNoContent {
				t.Errorf("la consulta previa respondió %d", grabadora.Code)
			}
			if permitido := grabadora.Header().Get("Access-Control-Allow-Origin"); permitido != caso.permitido {
				t.Errorf("Access-Control-Allow-Origin = %q; se esperaba %q", permitido, caso.permitido)
			}
		})
	}
}

// subirBanco envía un .xlsx a POST /api/admin/importaciones como lo hace el formulario web.
func subirBanco(t *testing.T, aplicacion http.Handler, contenido []byte, modo, entorno string) respuesta {
	t.Helper()
	var cuerpo bytes.Buffer
	formulario := multipart.NewWriter(&cuerpo)
	archivo, err := formulario.CreateFormFile("archivo", "banco.xlsx")
	if err != nil {
		t.Fatalf("crear el campo del archivo: %v", err)
	}
	if _, err := archivo.Write(contenido); err != nil {
		t.Fatalf("escribir el archivo: %v", err)
	}
	_ = formulario.WriteField("modo", modo)
	_ = formulario.WriteField("entorno", entorno)
	formulario.Close()

	peticion := httptest.NewRequest(http.MethodPost, "/api/admin/importaciones", &cuerpo)
	peticion.Header.Set("Content-Type", formulario.FormDataContentType())
	grabadora := httptest.NewRecorder()
	aplicacion.ServeHTTP(grabadora, peticion)

	r := respuesta{estado: grabadora.Code, cuerpo: grabadora.Body.String(), cabeceras: grabadora.Header()}
	if err := json.Unmarshal(grabadora.Body.Bytes(), &r.json); err != nil {
		t.Fatalf("la importación devolvió algo que no es JSON: %s", r.cuerpo)
	}
	return r
}

// TestContrato_Administracion sube el banco real por la API: validar, cargar e historial.
func TestContrato_Administracion(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cliente := nuevaAplicacion(t, base)
	banco := pruebas.LeerBanco(t)

	validado := subirBanco(t, cliente.aplicacion, banco, model.ModoValidar, config.EntornoDemo)
	cuerpo := validado.json.(map[string]any)
	if validado.estado != http.StatusOK || cuerpo["estado"] != model.ImportacionSinBloqueos || cuerpo["bloqueos"].(float64) != 0 {
		t.Fatalf("validar: %d %v", validado.estado, cuerpo["estado"])
	}
	if len(cuerpo["hallazgos"].([]any)) != 116 || len(cuerpo["tablas"].([]any)) != 19 {
		t.Errorf("validar: %d hallazgos y %d tablas; se esperaban 116 y 19", len(cuerpo["hallazgos"].([]any)), len(cuerpo["tablas"].([]any)))
	}

	cargado := subirBanco(t, cliente.aplicacion, banco, model.ModoCargar, config.EntornoDemo).json.(map[string]any)
	if cargado["estado"] != model.ImportacionCargada {
		t.Fatalf("cargar: %v (%v)", cargado["estado"], cargado["mensaje"])
	}

	// Tras cargar por la API, el alumno ya ve el contenido.
	mundos := cliente.ok(http.MethodGet, "/api/mundos", nil)["mundos"].([]any)
	primero := mundos[0].(map[string]any)
	if primero["codigo"] != "MUN-MI" || primero["estado"] != model.EstadoDisponible || primero["misiones"].(float64) != 34 {
		t.Errorf("el primer mundo debía ser Medicina Interna, disponible y con 34 misiones: %v", primero)
	}

	// Entradas inválidas del formulario.
	if malModo := subirBanco(t, cliente.aplicacion, banco, "simular", config.EntornoDemo); malModo.estado != http.StatusBadRequest {
		t.Errorf("un modo inválido debía dar 400 y dio %d", malModo.estado)
	}
	noExcel := subirBanco(t, cliente.aplicacion, []byte("no soy un excel"), model.ModoValidar, config.EntornoDemo)
	if noExcel.estado != http.StatusOK || noExcel.json.(map[string]any)["estado"] != model.ImportacionFallida {
		t.Errorf("un archivo que no es Excel: %d %s", noExcel.estado, noExcel.cuerpo)
	}

	historial := cliente.ok(http.MethodGet, "/api/admin/importaciones", nil)["importaciones"].([]any)
	if len(historial) != 3 {
		t.Fatalf("el historial debía tener 3 ejecuciones y tiene %d", len(historial))
	}
	// La más reciente primero; el historial no repite la lista de hallazgos.
	reciente := historial[0].(map[string]any)
	if reciente["estado"] != model.ImportacionFallida || len(historial[2].(map[string]any)["hallazgos"].([]any)) != 0 {
		t.Errorf("historial inesperado: %v", reciente)
	}
}

// TestContrato_TodaRutaDeAdministracionPasaPorRequireAdmin protege el enganche de la
// autenticación: si alguien agrega una ruta bajo /api/admin sin el middleware, esta prueba
// falla. RequireAdmin deja su marca en una cabecera de la respuesta.
func TestContrato_TodaRutaDeAdministracionPasaPorRequireAdmin(t *testing.T) {
	base := pruebas.NuevaBase(t)
	aplicacion := nuevaAplicacion(t, base).aplicacion

	rutas := []struct{ metodo, ruta string }{
		{http.MethodPost, "/api/admin/importaciones"},
		{http.MethodGet, "/api/admin/importaciones"},
	}
	for _, r := range rutas {
		t.Run(r.metodo+" "+r.ruta, func(t *testing.T) {
			grabadora := httptest.NewRecorder()
			aplicacion.ServeHTTP(grabadora, httptest.NewRequest(r.metodo, r.ruta, nil))
			if grabadora.Header().Get(middleware.CabeceraGuardiaAdmin) == "" {
				t.Errorf("%s %s no pasó por RequireAdmin", r.metodo, r.ruta)
			}
		})
	}

	// Y al revés: una ruta del alumno no lleva esa marca.
	grabadora := httptest.NewRecorder()
	aplicacion.ServeHTTP(grabadora, httptest.NewRequest(http.MethodGet, "/api/mundos", nil))
	if grabadora.Header().Get(middleware.CabeceraGuardiaAdmin) != "" {
		t.Error("una ruta pública no debería pasar por RequireAdmin")
	}
}
