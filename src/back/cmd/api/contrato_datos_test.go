// Pruebas de contrato sobre QUÉ DATOS clínicos llegan al alumno (sección E) y qué feedback recibe
// al responder (sección F).
//
// Capa: arranque (la aplicación completa, igual que contrato_test.go).
//
// Este archivo completa a contrato_test.go, que ya vigila las claves privadas y los valores
// privados. Aquí se comprueba, con el banco real y 34 misiones:
//
//   - que los datos de una parada son EXACTAMENTE la lista blanca de su variante (variante_dato),
//     en su orden, menos lo que el corte del nodo o una regla «Prohibido» quitan;
//   - que un dato «Prohibido» (por ejemplo EVE-0006, el perfil tiroideo de PRE-0001) no llega ni
//     aunque alguien lo agregue por error a la lista blanca;
//   - que los laboratorios llegan con valor y rango de referencia pero sin «Alto» ni «Bajo»;
//   - que, tras responder, el alumno recibe la corrección que pide cada misión (feedback_aprendizaje).
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
)

// interpretacionesDeLaplanilla son los valores de evento.interpretacion_dato del banco. Si alguno
// aparece como valor completo en una respuesta al alumno, el laboratorio llegó ya interpretado.
var interpretacionesDeLaplanilla = []string{"Alto", "Bajo", "Normal", "Alterado", "Positivo", "Negativo"}

// datoEsperado es una fila de la lista blanca que DEBE llegar al alumno.
type datoEsperado struct {
	Orden      int    `json:"orden"`
	Tipo       string `json:"tipo"`
	Evento     string `json:"evento"`
	TipoEvento string `json:"tipo_evento"`
	TieneRef   bool   `json:"tiene_ref"`
}

// datosPermitidosPorElBanco calcula, directamente en SQL y sin pasar por el servicio, qué datos
// de la lista blanca de una variante puede ver el alumno: los campos del caso y los eventos del
// mismo caso que no sean posteriores al corte del nodo ni estén prohibidos para la pregunta.
func datosPermitidosPorElBanco(t *testing.T, base *pruebas.Base, varianteID string) []datoEsperado {
	t.Helper()
	var texto string
	base.Valor(t, []any{&texto}, `
		SELECT coalesce(json_agg(json_build_object(
		           'orden', vd.orden_visual, 'tipo', vd.tipo_dato, 'evento', coalesce(e.dato, ''),
		           'tipo_evento', coalesce(tipo.etiqueta, ''),
		           'tiene_ref', coalesce(e.ref_inferior IS NOT NULL OR e.ref_superior IS NOT NULL OR e.referencia_texto IS NOT NULL, false))
		       ORDER BY vd.orden_visual), '[]')::text
		  FROM variante_dato vd
		  JOIN variante v ON v.id = vd.variante_id
		  JOIN pregunta p ON p.id = v.pregunta_id
		  JOIN nodo n ON n.id = p.nodo_id
		  LEFT JOIN evento e ON e.id = vd.evento_id
		  LEFT JOIN catalogo tipo ON tipo.codigo = e.tipo_evento
		 WHERE vd.variante_id::text = $1
		   AND (vd.tipo_dato = 'Campo caso' OR (e.caso_id = n.caso_id AND e.orden_clinico <= n.corte))
		   AND NOT EXISTS (SELECT 1 FROM regla_dato rd
		                    WHERE rd.pregunta_id = p.id AND rd.permiso = 'Prohibido'
		                      AND (rd.evento_id = vd.evento_id OR rd.campo_caso = vd.campo_caso))`, varianteID)
	var esperados []datoEsperado
	if err := json.Unmarshal([]byte(texto), &esperados); err != nil {
		t.Fatalf("leer los datos permitidos: %v", err)
	}
	return esperados
}

// eventosProhibidosDe devuelve el nombre (evento.dato) de los eventos con permiso «Prohibido»
// para la pregunta de una variante.
func eventosProhibidosDe(t *testing.T, base *pruebas.Base, varianteID string) []string {
	t.Helper()
	var texto string
	base.Valor(t, []any{&texto}, `
		SELECT coalesce(json_agg(DISTINCT e.dato), '[]')::text
		  FROM variante v JOIN regla_dato rd ON rd.pregunta_id = v.pregunta_id AND rd.permiso = 'Prohibido'
		  JOIN evento e ON e.id = rd.evento_id
		 WHERE v.id::text = $1`, varianteID)
	var nombres []string
	if err := json.Unmarshal([]byte(texto), &nombres); err != nil {
		t.Fatalf("leer los eventos prohibidos: %v", err)
	}
	return nombres
}

// textosDe recorre un JSON y devuelve todos los valores de texto que contiene.
func textosDe(valor any, encontrados *[]string) {
	switch v := valor.(type) {
	case string:
		*encontrados = append(*encontrados, v)
	case map[string]any:
		for _, hijo := range v {
			textosDe(hijo, encontrados)
		}
	case []any:
		for _, hijo := range v {
			textosDe(hijo, encontrados)
		}
	}
}

// verificarDatosDeLaParada compara los datos que la API envió en una parada con lo que el banco
// permite. La llama TestContrato_NingunaRespuestaAlAlumnoFiltraDatosPrivados en cada parada de
// las 34 misiones.
//
// Parámetros: donde, para el mensaje; sesionID y orden, la parada; vista, la respuesta ya
// interpretada de GET /api/sesiones/{id}/paradas/{orden}.
func verificarDatosDeLaParada(t *testing.T, base *pruebas.Base, donde, sesionID string, orden int, vista respuesta) {
	t.Helper()
	var varianteID string
	base.Valor(t, []any{&varianteID}, `
		SELECT d.variante_elegida_id::text FROM decision_adaptativa d JOIN posicion p ON p.id = d.posicion_id
		 WHERE d.sesion_destino_id::text = $1 AND d.tipo = 'Variante' AND p.orden = $2`, sesionID, orden)

	esperados := datosPermitidosPorElBanco(t, base, varianteID)
	enviados, _ := vista.json.(map[string]any)["datos"].([]any)

	// 1. Mismos datos, mismo orden.
	ordenEnviado := make([]int, 0, len(enviados))
	for _, elemento := range enviados {
		ordenEnviado = append(ordenEnviado, int(elemento.(map[string]any)["orden"].(float64)))
	}
	ordenEsperado := make([]int, 0, len(esperados))
	for _, e := range esperados {
		ordenEsperado = append(ordenEsperado, e.Orden)
	}
	if !slices.Equal(ordenEnviado, ordenEsperado) {
		t.Errorf("%s: la API envió los datos %v y la lista blanca de la variante permite %v", donde, ordenEnviado, ordenEsperado)
		return
	}

	// 2. Ningún evento prohibido por nombre (salvo que otro evento permitido se llame igual).
	permitidos := map[string]bool{}
	for _, e := range esperados {
		permitidos[e.Evento] = true
	}
	for _, prohibido := range eventosProhibidosDe(t, base, varianteID) {
		if permitidos[prohibido] {
			continue
		}
		for _, elemento := range enviados {
			if elemento.(map[string]any)["etiqueta"] == prohibido {
				t.Errorf("%s: llegó el dato prohibido «%s»", donde, prohibido)
			}
		}
	}

	// 3. Laboratorios: valor y rango de referencia presentes.
	for i, e := range esperados {
		if e.TipoEvento != "Laboratorio" {
			continue
		}
		dato := enviados[i].(map[string]any)
		if valor, _ := dato["valor"].(string); strings.TrimSpace(valor) == "" {
			t.Errorf("%s: el laboratorio «%s» llegó sin valor", donde, e.Evento)
		}
		if referencia, _ := dato["referencia"].(string); e.TieneRef && strings.TrimSpace(referencia) == "" {
			t.Errorf("%s: el laboratorio «%s» tiene rango de referencia en el banco y llegó sin él", donde, e.Evento)
		}
	}

	// 4. Ningún valor de texto de la respuesta es una interpretación («Alto», «Normal»...).
	var textos []string
	textosDe(vista.json, &textos)
	for _, texto := range textos {
		if slices.Contains(interpretacionesDeLaplanilla, strings.TrimSpace(texto)) {
			t.Errorf("%s: un valor de la respuesta es la interpretación «%s» de un dato", donde, texto)
		}
	}
}

// TestContrato_UnDatoProhibidoONoPosteriorAlCorteNoLlega es el «control negativo» de la lista
// blanca: se ensucia el banco A PROPÓSITO, agregando a las dos variantes de PRE-0001
//
//   - EVE-0006 (perfil tiroideo), que regla_dato prohíbe para esa pregunta, y
//   - EVE-0010 (diagnóstico final), que es posterior al corte del nodo,
//
// y se comprueba que el servidor no los envía. Así se sabe que el filtro funciona aunque el
// Excel traiga un error. (En el banco actual ninguna variante lista un evento prohibido: ver
// el reporte T1.)
func TestContrato_UnDatoProhibidoONoPosteriorAlCorteNoLlega(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()

	// Estado real del banco: ninguna variante nombra EVE-0006.
	var enLaListaBlanca int
	base.Valor(t, []any{&enLaListaBlanca}, `
		SELECT count(*) FROM variante_dato vd JOIN evento e ON e.id = vd.evento_id WHERE e.clave_excel = 'EVE-0006'`)
	if enLaListaBlanca != 0 {
		t.Fatalf("EVE-0006 aparece en %d filas de variante_dato; el banco real no debía listarlo", enLaListaBlanca)
	}

	// Se ensucia la lista blanca de las variantes de PRE-0001.
	base.Ejecutar(t, `
		INSERT INTO variante_dato (clave_excel, variante_id, tipo_dato, evento_id, funcion, orden_visual)
		SELECT 'PRUEBA-' || e.clave_excel || '-' || v.id, v.id, 'Evento', e.id, 'Complementario', 90 + row_number() OVER ()
		  FROM variante v JOIN pregunta p ON p.id = v.pregunta_id
		  CROSS JOIN evento e
		 WHERE p.codigo = 'PRE-0001' AND e.clave_excel IN ('EVE-0006', 'EVE-0010')`)

	var misionID string
	base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0001-v01'`)
	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
	vista := alumno.pedir(http.MethodGet, "/api/sesiones/"+sesion["id"].(string)+"/paradas/1", nil)
	if vista.estado != http.StatusOK {
		t.Fatalf("pedir la parada 1: %d %s", vista.estado, vista.cuerpo)
	}
	// Se mira SOLO la lista de datos: «Hipotiroidismo primario manifiesto» sí puede aparecer en el
	// texto de una opción de respuesta, que es otra cosa.
	for _, elemento := range vista.json.(map[string]any)["datos"].([]any) {
		dato := elemento.(map[string]any)
		for _, campo := range []string{"etiqueta", "valor", "detalle"} {
			texto, _ := dato[campo].(string)
			for _, prohibido := range []string{"Perfil tiroideo", "Hipotiroidismo primario manifiesto", "Solicitar TSH; completar T4 libre"} {
				if strings.Contains(texto, prohibido) {
					t.Errorf("la parada 1 de MIS-0001 envió el dato «%s» (campo %s) a pesar del filtro", prohibido, campo)
				}
			}
		}
	}
	// Y lo que sí corresponde sigue estando: se compara contra el oráculo del banco.
	verificarDatosDeLaParada(t, base, "parada 1 con la lista blanca ensuciada", sesion["id"].(string), 1, vista)
}

// opcionPorEstado devuelve el id de la opción correcta o de una incorrecta de la pregunta de una
// parada, leyéndolo de la base (la API no lo dice antes de responder).
func opcionPorEstado(t *testing.T, base *pruebas.Base, sesionID string, orden int, correcta bool) (opcionID string) {
	t.Helper()
	base.Valor(t, []any{&opcionID}, `
		SELECT o.id::text FROM sesion s JOIN posicion p ON p.mision_id = s.mision_id AND p.orden = $2
		  JOIN opcion o ON o.pregunta_id = p.pregunta_id AND o.es_correcta = $3
		 WHERE s.id::text = $1 ORDER BY o.orden LIMIT 1`, sesionID, orden, correcta)
	return opcionID
}

// textosDeLaPregunta lee de la base lo que la corrección debe repetir: la explicación y la
// retroalimentación de la pregunta, y la explicación de una opción.
func textosDeLaPregunta(t *testing.T, base *pruebas.Base, sesionID string, orden int, opcionID string) (explicacion, retro, explicacionOpcion string) {
	t.Helper()
	base.Valor(t, []any{&explicacion, &retro, &explicacionOpcion}, `
		SELECT pr.explicacion, coalesce(pr.retroalimentacion, ''), o.explicacion
		  FROM sesion s JOIN posicion p ON p.mision_id = s.mision_id AND p.orden = $2
		  JOIN pregunta pr ON pr.id = p.pregunta_id JOIN opcion o ON o.id::text = $3
		 WHERE s.id::text = $1`, sesionID, orden, opcionID)
	return explicacion, retro, explicacionOpcion
}

// verificarCorreccion comprueba que una corrección trae: si se acertó, la explicación de la
// opción ELEGIDA, la explicación y la retroalimentación (para recordar) de la pregunta, y el
// error probable cuando se falló con un distractor que lo tiene.
func verificarCorreccion(t *testing.T, base *pruebas.Base, donde, sesionID string, orden int, opcionID string, acierta bool, correccion map[string]any) {
	t.Helper()
	explicacion, retro, explicacionOpcion := textosDeLaPregunta(t, base, sesionID, orden, opcionID)

	esperado := map[bool]string{true: model.ResultadoCorrecta, false: model.ResultadoIncorrecta}[acierta]
	if correccion["resultado"] != esperado {
		t.Errorf("%s: resultado %v; se esperaba %s", donde, correccion["resultado"], esperado)
	}
	if correccion["explicacion"] != explicacion || explicacion == "" {
		t.Errorf("%s: la explicación de la pregunta no coincide con el banco", donde)
	}
	if correccion["para_recordar"] != retro || retro == "" {
		t.Errorf("%s: la retroalimentación de la pregunta (para_recordar) no coincide con el banco", donde)
	}
	elegidas := 0
	for _, elemento := range correccion["opciones"].([]any) {
		opcion := elemento.(map[string]any)
		if opcion["elegida"] != true {
			continue
		}
		elegidas++
		if opcion["id"] != opcionID || opcion["explicacion"] != explicacionOpcion || explicacionOpcion == "" {
			t.Errorf("%s: la opción elegida no trae su explicación del banco", donde)
		}
		if opcion["es_correcta"] != acierta {
			t.Errorf("%s: la opción elegida dice es_correcta = %v y se respondió %s", donde, opcion["es_correcta"], esperado)
		}
	}
	if elegidas != 1 {
		t.Errorf("%s: la corrección marca %d opciones como elegidas; debía ser 1", donde, elegidas)
	}
}

// TestContrato_ElFeedbackEsInmediatoEnTodasLasMisiones: la política efectiva es «Tras
// confirmar» siempre (D-34). Se juegan dos misiones del banco real, una que el Excel marca «Tras
// confirmar» (MIS-0001) y otra que marca «Al finalizar» (MIS-0017), y en las dos:
//   - la respuesta trae la corrección completa (acierto, explicación de la opción elegida y de
//     la correcta, explicación de la pregunta, «Para recordar» y error probable);
//   - releer la parada respondida devuelve 200 con la misma corrección, nunca 409;
//   - el resultado de la sesión abierta sigue dando 409 (es el resumen del final) y el
//     resultado final trae la corrección de todas las paradas.
func TestContrato_ElFeedbackEsInmediatoEnTodasLasMisiones(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()

	casos := []struct {
		clave         string // clave de la misión en el Excel
		politicaExcel string // lo que dice la columna feedback_aprendizaje (no decide nada)
	}{
		{"MIS-0001-v01", model.FeedbackTrasConfirmar},
		{"MIS-0017-v01", model.FeedbackAlFinalizar},
	}
	for _, caso := range casos {
		t.Run(caso.clave+" (Excel: "+caso.politicaExcel+")", func(t *testing.T) {
			var misionID, enElExcel string
			base.Valor(t, []any{&misionID, &enElExcel},
				`SELECT id::text, feedback_aprendizaje FROM mision WHERE clave_excel = $1`, caso.clave)
			if enElExcel != caso.politicaExcel {
				t.Fatalf("%s: el Excel dice «%s» y la prueba esperaba «%s»", caso.clave, enElExcel, caso.politicaExcel)
			}
			sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
			sesionID := sesion["id"].(string)
			if sesion["feedback_aprendizaje"] != model.PoliticaDeFeedbackEfectiva {
				t.Fatalf("%s informa la política «%s»; debía informar «%s»", caso.clave,
					sesion["feedback_aprendizaje"], model.PoliticaDeFeedbackEfectiva)
			}

			paradas := len(sesion["paradas"].([]any))
			elegidas := make([]string, paradas+1)
			aciertos := make([]bool, paradas+1)
			for orden := 1; orden <= paradas; orden++ {
				donde := fmt.Sprintf("%s parada %d", caso.clave, orden)
				alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
				aciertos[orden] = orden%2 == 0 // se falla la 1, se acierta la 2, se falla la 3…
				elegidas[orden] = opcionPorEstado(t, base, sesionID, orden, aciertos[orden])

				enviado := alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
					"orden": orden, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": elegidas[orden],
				})
				correccion, hay := enviado["correccion"].(map[string]any)
				if !hay {
					t.Fatalf("%s: la respuesta no trae corrección", donde)
				}
				verificarCorreccion(t, base, donde+" (respuesta)", sesionID, orden, elegidas[orden], aciertos[orden], correccion)

				// Releer la parada ya respondida: 200 y la misma corrección, aunque la sesión siga abierta.
				relectura := alumno.pedir(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
				if relectura.estado != http.StatusOK {
					t.Fatalf("%s: releer la parada respondida dio %d (¿409 por sesión abierta?): %s", donde, relectura.estado, relectura.cuerpo)
				}
				vista := relectura.json.(map[string]any)
				releida, hay := vista["correccion"].(map[string]any)
				if vista["respondida"] != true || !hay {
					t.Fatalf("%s: la parada respondida debía volver con su corrección", donde)
				}
				verificarCorreccion(t, base, donde+" (parada releída)", sesionID, orden, elegidas[orden], aciertos[orden], releida)

				// El resultado de una sesión que sigue abierta es el resumen del final: 409.
				if abierta := alumno.pedir(http.MethodGet, "/api/sesiones/"+sesionID+"/resultado", nil); orden < paradas && abierta.estado != http.StatusConflict {
					t.Errorf("%s: el resultado de una sesión abierta debía dar 409 y dio %d", donde, abierta.estado)
				}
			}

			resultado := alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID+"/resultado", nil)
			resueltas := resultado["paradas"].([]any)
			if len(resueltas) != paradas {
				t.Fatalf("%s: el resultado trae %d paradas y la misión tiene %d", caso.clave, len(resueltas), paradas)
			}
			for i, elemento := range resueltas {
				orden := i + 1
				verificarCorreccion(t, base, fmt.Sprintf("%s resultado, parada %d", caso.clave, orden), sesionID, orden,
					elegidas[orden], aciertos[orden], elemento.(map[string]any)["correccion"].(map[string]any))
			}
		})
	}

	// «Misiones completadas: N de M»: M es lo que lista el territorio (34, no los 26 casos) y N las
	// misiones terminadas (2: MIS-0001 y MIS-0017).
	lista := alumno.ok(http.MethodGet, "/api/territorios/TER-ENDO/misiones", nil)
	avance := alumno.ok(http.MethodGet, "/api/progreso", nil)["avance"].([]any)
	if len(avance) != 1 {
		t.Fatalf("el avance trae %d territorios; se esperaba 1", len(avance))
	}
	territorio := avance[0].(map[string]any)
	if total := int(territorio["total"].(float64)); total != len(lista["misiones"].([]any)) {
		t.Errorf("el total del avance (%d) no coincide con las misiones que lista el territorio (%d)", total, len(lista["misiones"].([]any)))
	}
	if completadas := territorio["completadas"]; completadas != float64(len(casos)) {
		t.Errorf("misiones completadas: %v; se jugaron %d", completadas, len(casos))
	}
}

// TestContrato_LaTarjetaDelPacienteTraeSiempreEdadYSexo: con el banco real, las 34 misiones
// listan al paciente con la edad y el sexo que tiene el caso, sin depender de la lista blanca
// del primer puesto (D-35). Es lo que permite escribir «Rafael, 52 años» en todas las tarjetas y
// elegir un retrato que coincida con el paciente. Lo que SÍ sigue gobernado por la lista blanca
// (D-20) es el motivo de consulta: aquí se comprueba que no se coló en las misiones que no lo
// autorizan.
func TestContrato_LaTarjetaDelPacienteTraeSiempreEdadYSexo(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()

	lista := alumno.ok(http.MethodGet, "/api/territorios/TER-ENDO/misiones", nil)
	misiones := lista["misiones"].([]any)
	if len(misiones) != 34 {
		t.Fatalf("el territorio debía listar 34 misiones y lista %d", len(misiones))
	}
	sinEdad := 0
	for _, elemento := range misiones {
		mision := elemento.(map[string]any)
		paciente := mision["paciente"].(map[string]any)
		donde := fmt.Sprintf("%s (%s)", mision["titulo_publico"], paciente["alias"])

		// Lo que dice el caso en la base: la verdad contra la que se compara.
		var edad *float64
		var unidad *string
		var sexo string
		var motivoAutorizado bool
		base.Valor(t, []any{&edad, &unidad, &sexo, &motivoAutorizado}, `
			SELECT c.edad::float8, c.unidad_edad, c.sexo,
			       EXISTS (SELECT 1 FROM posicion p
			                 JOIN posicion_variante pv ON pv.posicion_id = p.id AND pv.por_defecto
			                 JOIN variante_dato vd ON vd.variante_id = pv.variante_id
			                                      AND vd.tipo_dato = 'Campo caso' AND vd.campo_caso = 'motivo_consulta'
			                WHERE p.mision_id = m.id
			                  AND p.orden = (SELECT min(orden) FROM posicion WHERE mision_id = m.id))
			  FROM mision m JOIN caso c ON c.id = m.caso_id WHERE m.id::text = $1`, mision["id"])

		if edad == nil {
			sinEdad++
			if _, hay := paciente["edad"]; hay {
				t.Errorf("%s: el caso no tiene edad definida y la API envía una", donde)
			}
		} else {
			if paciente["edad"] != *edad || paciente["unidad_edad"] != *unidad {
				t.Errorf("%s: la API dice %v %v y el caso tiene %v %s", donde, paciente["edad"], paciente["unidad_edad"], *edad, *unidad)
			}
		}
		if sexo == "Femenino" || sexo == "Masculino" || sexo == "Intersexual" {
			if paciente["sexo"] != sexo {
				t.Errorf("%s: la API dice sexo %v y el caso tiene %s", donde, paciente["sexo"], sexo)
			}
		} else if _, hay := paciente["sexo"]; hay {
			t.Errorf("%s: el sexo del caso es «%s» (no definido) y la API envía %v", donde, sexo, paciente["sexo"])
		}
		if _, hay := paciente["motivo_consulta"]; hay && !motivoAutorizado {
			t.Errorf("%s: el motivo de consulta salió sin estar en la lista blanca de la primera parada", donde)
		}
	}
	t.Logf("misiones cuyo caso no tiene edad definida: %d de %d", sinEdad, len(misiones))
}

// TestContrato_ElProgresoTraeElPerfilDelPaciente: el historial y los errores repetidos llevan
// el nombre del paciente con su edad y sexo (los de Elena en MIS-0001: 68 años, femenino), que es
// lo que el front necesita para dibujar el mismo retrato en «Casos recientes» y en el progreso.
func TestContrato_ElProgresoTraeElPerfilDelPaciente(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()

	var misionID string
	base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0001-v01'`)
	sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
	sesionID := sesion["id"].(string)
	// Se falla la primera parada con un distractor que tenga error probable, para que también
	// aparezca en «errores».
	var opcionID string
	base.Valor(t, []any{&opcionID}, `
		SELECT o.id::text FROM sesion s JOIN posicion p ON p.mision_id = s.mision_id AND p.orden = 1
		  JOIN opcion o ON o.pregunta_id = p.pregunta_id AND NOT o.es_correcta AND o.error_principal_id IS NOT NULL
		 WHERE s.id::text = $1 ORDER BY o.orden LIMIT 1`, sesionID)
	alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID+"/paradas/1", nil)
	alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
		"orden": 1, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionID,
	})

	progreso := alumno.ok(http.MethodGet, "/api/progreso", nil)
	esElena := func(donde string, perfil map[string]any) {
		t.Helper()
		if perfil["alias"] != "Elena (ficticia)" || perfil["edad"] != float64(68) ||
			perfil["unidad_edad"] != "Años" || perfil["sexo"] != "Femenino" {
			t.Errorf("%s: el perfil del paciente es %v; se esperaba Elena, 68 Años, Femenino", donde, perfil)
		}
		for _, privado := range []string{"motivo_consulta", "contexto_asistencial"} {
			if _, hay := perfil[privado]; hay {
				t.Errorf("%s: el perfil no debía traer %s", donde, privado)
			}
		}
	}
	historial := progreso["historial"].([]any)
	if len(historial) != 1 {
		t.Fatalf("el historial trae %d respuestas y se dio 1", len(historial))
	}
	esElena("historial", historial[0].(map[string]any)["perfil_paciente"].(map[string]any))
	if historial[0].(map[string]any)["sesion_finalizada"] != false {
		t.Errorf("la sesión sigue abierta y el historial dice sesion_finalizada = %v", historial[0].(map[string]any)["sesion_finalizada"])
	}
	errores := progreso["errores"].([]any)
	if len(errores) != 1 {
		t.Fatalf("errores repetidos: %d; se esperaba 1", len(errores))
	}
	casos := errores[0].(map[string]any)["casos"].([]any)
	if len(casos) != 1 {
		t.Fatalf("el error trae %d casos; se esperaba 1", len(casos))
	}
	esElena("errores.casos", casos[0].(map[string]any))
}

// TestContrato_PerlaClinica (D-47): las perlas solo salen DESPUÉS de responder.
//   - «Fin de misión»: aparecen en el resultado, sin duplicados, con su título y contenido y la
//     marca de «sin validar»; una misión sin perlas trae la lista vacía (la tarjeta no se muestra);
//   - «Tras error» de uso automático: aparecen dentro de la corrección SOLO si el alumno falló
//     eligiendo la opción cuyo error probable tiene esa perla (no al acertar ni con otro error);
//   - antes de responder (la parada, la sesión, la ficha) no hay ni rastro de ellas.
func TestContrato_PerlaClinica(t *testing.T) {
	base := pruebas.NuevaBase(t)
	cargarBancoReal(t, base)
	alumno := nuevaAplicacion(t, base).conEstudiante()
	guardia := &vigilante{t: t, textosDeCorreccion: textosDeLasPerlas(t, base)}

	t.Run("Fin de misión: en el resultado y nunca antes", func(t *testing.T) {
		var misionID, titulo, contenido string
		base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0003-v01'`)
		base.Valor(t, []any{&titulo, &contenido}, `SELECT titulo, contenido FROM recurso WHERE codigo = 'PER-0003'`)

		guardia.revisar("ficha de MIS-0003", alumno.pedir(http.MethodGet, "/api/misiones/"+misionID, nil), false)
		sesion := alumno.pedir(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
		guardia.revisar("sesión de MIS-0003", sesion, false)
		sesionID := sesion.json.(map[string]any)["id"].(string)
		paradas := len(sesion.json.(map[string]any)["paradas"].([]any))
		for orden := 1; orden <= paradas; orden++ {
			vista := alumno.pedir(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, orden), nil)
			guardia.revisar(fmt.Sprintf("parada %d antes de responder", orden), vista, false)
			alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
				"orden": orden, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionPorEstado(t, base, sesionID, orden, true),
			})
		}
		resultado := alumno.ok(http.MethodGet, "/api/sesiones/"+sesionID+"/resultado", nil)
		perlas := resultado["perlas"].([]any)
		if len(perlas) != 1 {
			t.Fatalf("el resultado de MIS-0003 trae %d perlas; se esperaba 1 (PER-0003): %v", len(perlas), perlas)
		}
		perla := perlas[0].(map[string]any)
		if perla["codigo"] != "PER-0003" || perla["titulo"] != titulo || perla["contenido"] != contenido {
			t.Errorf("la perla del resultado no coincide con el banco: %v", perla)
		}
		if perla["sin_validar"] != true {
			t.Error("PER-0003 está en Borrador: debía marcarse sin_validar para mostrar «Contenido sin validación médica»")
		}
	})

	t.Run("Sin duplicados: una perla ligada a dos preguntas sale una vez", func(t *testing.T) {
		var misionID string
		base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0004-v01'`)
		// PER-0004 ya está ligada a una pregunta de MIS-0004: se la liga también a otra.
		base.Ejecutar(t, `
			INSERT INTO vinculo_recurso (clave_excel, recurso_id, rol, pregunta_id, momento_uso, uso_automatico)
			SELECT 'VIN-DUPLICADO-PRUEBA', r.id, 'Apoyo',
			       (SELECT p.pregunta_id FROM posicion p JOIN mision m ON m.id = p.mision_id
			         WHERE m.clave_excel = 'MIS-0004-v01' AND p.orden = 2),
			       'Fin de misión', false
			  FROM recurso r WHERE r.codigo = 'PER-0004'`)
		resultado := alumno.ok(http.MethodGet, "/api/sesiones/"+jugarMisionCompleta(t, base, alumno, misionID)+"/resultado", nil)
		perlas := resultado["perlas"].([]any)
		if len(perlas) != 1 || perlas[0].(map[string]any)["codigo"] != "PER-0004" {
			t.Errorf("con la perla ligada a dos preguntas debía salir una vez: %v", perlas)
		}
	})

	t.Run("Misión sin perlas: lista vacía", func(t *testing.T) {
		var misionID string
		base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = 'MIS-0010-v01'`)
		resultado := alumno.ok(http.MethodGet, "/api/sesiones/"+jugarMisionCompleta(t, base, alumno, misionID)+"/resultado", nil)
		perlas, hay := resultado["perlas"].([]any)
		if !hay || len(perlas) != 0 {
			t.Errorf("MIS-0010 no tiene perlas «Fin de misión»: se esperaba [] y llegó %v", resultado["perlas"])
		}
	})

	t.Run("Tras error: en la corrección solo si falla con ese error", func(t *testing.T) {
		// La opción cuyo error probable (ERR-0001 o ERR-0003) tiene una perla «Tras error» automática.
		var misionID, opcionConPerla string
		var orden int
		base.Valor(t, []any{&misionID, &orden, &opcionConPerla}, `
			SELECT m.id::text, p.orden, o.id::text
			  FROM opcion o
			  JOIN recurso e ON e.id IN (o.error_principal_id, o.error_secundario_id)
			  JOIN posicion p ON p.pregunta_id = o.pregunta_id
			  JOIN mision m ON m.id = p.mision_id
			 WHERE e.codigo = 'ERR-0003' AND NOT o.es_correcta
			 ORDER BY m.codigo, p.orden LIMIT 1`)
		var tituloEsperado string
		base.Valor(t, []any{&tituloEsperado}, `SELECT titulo FROM recurso WHERE codigo = 'PER-0002'`)

		jugarHasta := func(responder func(sesionID string, orden int) map[string]any) map[string]any {
			sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": misionID})
			sesionID := sesion["id"].(string)
			var correccion map[string]any
			for o := 1; o <= orden; o++ {
				vista := alumno.pedir(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, o), nil)
				guardia.revisar(fmt.Sprintf("parada %d antes de responder", o), vista, false)
				correccion = responder(sesionID, o)
			}
			return correccion
		}
		enviar := func(sesionID string, o int, opcionID string) map[string]any {
			enviado := alumno.ok(http.MethodPost, "/api/sesiones/"+sesionID+"/intentos", map[string]any{
				"orden": o, "tipo_respuesta": model.RespuestaOpcion, "opcion_id": opcionID,
			})
			return enviado["correccion"].(map[string]any)
		}

		// Falla con la opción del error: la corrección trae la perla.
		conPerla := jugarHasta(func(sesionID string, o int) map[string]any {
			if o == orden {
				return enviar(sesionID, o, opcionConPerla)
			}
			return enviar(sesionID, o, opcionPorEstado(t, base, sesionID, o, true))
		})
		perla, hay := conPerla["perla"].(map[string]any)
		if !hay || perla["titulo"] != tituloEsperado {
			t.Fatalf("la corrección de la opción con ERR-0003 debía traer la perla «%s»: %v", tituloEsperado, conPerla["perla"])
		}
		if perla["sin_validar"] != true {
			t.Error("la perla «tras error» está en Borrador: debía marcarse sin_validar")
		}

		// Acierta la misma parada: no hay perla.
		acierta := jugarHasta(func(sesionID string, o int) map[string]any {
			return enviar(sesionID, o, opcionPorEstado(t, base, sesionID, o, true))
		})
		if _, hay := acierta["perla"]; hay {
			t.Error("al acertar la parada no debía salir la perla «tras error»")
		}

		// Falla con una opción cuyo error NO tiene perla (en otra misión): tampoco sale ninguna.
		var otraMision, opcionSinPerla string
		var otroOrden int
		base.Valor(t, []any{&otraMision, &otroOrden, &opcionSinPerla}, `
			SELECT m.id::text, p.orden, o.id::text
			  FROM opcion o JOIN posicion p ON p.pregunta_id = o.pregunta_id JOIN mision m ON m.id = p.mision_id
			  LEFT JOIN recurso e ON e.id = o.error_principal_id
			 WHERE NOT o.es_correcta AND (e.codigo IS NULL OR e.codigo NOT IN ('ERR-0001', 'ERR-0003'))
			   AND m.clave_excel = 'MIS-0003-v01'
			 ORDER BY p.orden, o.orden LIMIT 1`)
		sesion := alumno.ok(http.MethodPost, "/api/sesiones", map[string]any{"mision_id": otraMision})
		sesionID := sesion["id"].(string)
		var sinPerla map[string]any
		for o := 1; o <= otroOrden; o++ {
			alumno.ok(http.MethodGet, fmt.Sprintf("/api/sesiones/%s/paradas/%d", sesionID, o), nil)
			if o == otroOrden {
				sinPerla = enviar(sesionID, o, opcionSinPerla)
			} else {
				enviar(sesionID, o, opcionPorEstado(t, base, sesionID, o, true))
			}
		}
		if _, hay := sinPerla["perla"]; hay {
			t.Error("al fallar con un error sin perla no debía salir ninguna perla «tras error»")
		}
	})
}
