// Pruebas de ImportacionService con docs/banco.xlsx y una base PostgreSQL real.
//
// Capa: servicio.
// Qué comprueban: los dos modos (validar no escribe contenido; cargar entra en una sola
// transacción), la idempotencia (cargar dos veces no duplica), la protección de versiones
// usadas (K15), los entornos demo y prod, y que cada ejecución queda en la tabla importacion.
package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/service"
)

// nuevoImportador prepara una base vacía (solo el esquema) y un ImportacionService.
func nuevoImportador(t *testing.T) (*service.ImportacionService, *pruebas.Base) {
	t.Helper()
	base := pruebas.NuevaBase(t)
	importador := service.NuevoImportacionService(base.BD, repository.NuevoImportacionPG(base.BD), repository.NuevoCargaPG(base.BD))
	return importador, base
}

// importar ejecuta el importador y exige que no dé un error técnico.
func importar(t *testing.T, importador *service.ImportacionService, contenido []byte, modo, entorno string) model.Importacion {
	t.Helper()
	importacion, err := importador.Ejecutar(context.Background(), service.SolicitudDeImportacion{
		Archivo: "banco.xlsx", Contenido: contenido, Modo: modo, Entorno: entorno,
	})
	if err != nil {
		t.Fatalf("ejecutar el importador (%s, %s): %v", modo, entorno, err)
	}
	return importacion
}

// conteoDe devuelve el conteo de una tabla dentro del resumen.
func conteoDe(t *testing.T, importacion model.Importacion, tabla string) model.ConteoDeTabla {
	t.Helper()
	for _, conteo := range importacion.Resumen.Tablas {
		if conteo.Tabla == tabla {
			return conteo
		}
	}
	t.Fatalf("el resumen no trae la tabla %s", tabla)
	return model.ConteoDeTabla{}
}

// filasEn cuenta las filas de una tabla de la base.
func filasEn(t *testing.T, base *pruebas.Base, tabla string) int {
	t.Helper()
	var filas int
	base.Valor(t, []any{&filas}, "SELECT count(*) FROM "+tabla)
	return filas
}

// TestImportacion_ValidarNoEscribeContenido: el modo «validar» es un ensayo.
func TestImportacion_ValidarNoEscribeContenido(t *testing.T) {
	importador, base := nuevoImportador(t)

	importacion := importar(t, importador, pruebas.LeerBanco(t), model.ModoValidar, "demo")

	if importacion.Estado != model.ImportacionSinBloqueos {
		t.Errorf("estado = %q; el banco real no tiene bloqueos", importacion.Estado)
	}
	if importacion.Resumen.Bloqueos != 0 || importacion.Resumen.Avisos != 116 {
		t.Errorf("bloqueos %d, avisos %d; se esperaban 0 y 116", importacion.Resumen.Bloqueos, importacion.Resumen.Avisos)
	}
	if conteoDe(t, importacion, "caso").Leidas != 26 {
		t.Errorf("el resumen debía decir que leyó 26 casos: %+v", conteoDe(t, importacion, "caso"))
	}
	for _, tabla := range []string{"caso", "evento", "pregunta", "mision", "catalogo"} {
		if filas := filasEn(t, base, tabla); filas != 0 {
			t.Errorf("validar escribió %d filas en %s y no debía escribir ninguna", filas, tabla)
		}
	}
	// ...pero la ejecución sí queda registrada.
	if filasEn(t, base, "importacion") != 1 {
		t.Error("cada ejecución, también un «validar», debe quedar en la tabla importacion")
	}
}

// TestImportacion_CargarEsIdempotente: la primera carga crea todo; la segunda, con el mismo
// archivo, no crea ni actualiza nada.
func TestImportacion_CargarEsIdempotente(t *testing.T) {
	importador, base := nuevoImportador(t)
	banco := pruebas.LeerBanco(t)

	primera := importar(t, importador, banco, model.ModoCargar, "demo")
	if primera.Estado != model.ImportacionCargada {
		t.Fatalf("estado = %q (%s)", primera.Estado, primera.Resumen.Mensaje)
	}

	esperadas := map[string]int{
		"catalogo": 237, "mundo": 2, "territorio": 3, "caso": 26, "evento": 423, "nodo": 98,
		"caso_etiqueta": 58, "recurso": 79, "pregunta": 98, "opcion": 392, "variante": 128,
		"variante_dato": 726, "regla_dato": 78, "vinculo_recurso": 226, "mision": 34, "posicion": 109,
		"posicion_variante": 141, "validacion": 3,
	}
	for tabla, filas := range esperadas {
		if creadas := conteoDe(t, primera, tabla).Creadas; creadas != filas {
			t.Errorf("%s: el resumen dice %d creadas; se esperaban %d", tabla, creadas, filas)
		}
		if enLaBase := filasEn(t, base, tabla); enLaBase != filas {
			t.Errorf("%s: hay %d filas en la base; se esperaban %d", tabla, enLaBase, filas)
		}
	}
	// regla_adaptacion: las 2 del banco más las 5 del motor que sembraron las migraciones (MOT-0001..0005).
	if filasEn(t, base, "regla_adaptacion") != 7 {
		t.Errorf("regla_adaptacion: %d filas; se esperaban 7", filasEn(t, base, "regla_adaptacion"))
	}

	segunda := importar(t, importador, banco, model.ModoCargar, "demo")
	for tabla, filas := range esperadas {
		conteo := conteoDe(t, segunda, tabla)
		if conteo.Creadas != 0 || conteo.Actualizadas != 0 || conteo.SinCambios != filas {
			t.Errorf("%s en la segunda carga: %+v; se esperaba todo «sin cambios»", tabla, conteo)
		}
		if enLaBase := filasEn(t, base, tabla); enLaBase != filas {
			t.Errorf("%s: tras la segunda carga hay %d filas; no debía duplicarse nada", tabla, enLaBase)
		}
	}
}

// TestImportacion_ContenidoCargado comprueba detalles de lo que quedó en la base: las
// referencias resueltas, la segunda pasada de eventos y el estado de mundos y territorios.
func TestImportacion_ContenidoCargado(t *testing.T) {
	importador, base := nuevoImportador(t)
	importar(t, importador, pruebas.LeerBanco(t), model.ModoCargar, "demo")

	// La referencia del Excel (caso_rev) quedó como clave foránea real.
	var casoDelEvento, tipo string
	base.Valor(t, []any{&casoDelEvento, &tipo},
		`SELECT c.clave_excel, te.etiqueta FROM evento e
		   JOIN caso c ON c.id = e.caso_id JOIN catalogo te ON te.codigo = e.tipo_evento
		  WHERE e.clave_excel = 'EVE-0007'`)
	if casoDelEvento != "CAS-0001-v01" || tipo != "Laboratorio" {
		t.Errorf("EVE-0007: caso %s, tipo %s", casoDelEvento, tipo)
	}

	// Segunda pasada: el banco tiene 6 eventos con evento_relacionado.
	var relacionados int
	base.Valor(t, []any{&relacionados}, `SELECT count(*) FROM evento WHERE evento_relacionado_id IS NOT NULL`)
	if relacionados != 6 {
		t.Errorf("eventos con relacionado: %d; se esperaban 6", relacionados)
	}

	// Estado de la navegación (D-15): Endocrinología tiene misiones → Disponible, y con ella
	// Medicina Interna. Cardiología y Emergencias no tienen nada → Próximamente.
	estados := map[string]string{}
	for _, codigo := range []string{"TER-ENDO", "TER-CARD"} {
		var estado string
		base.Valor(t, []any{&estado}, `SELECT estado FROM territorio WHERE codigo = $1`, codigo)
		estados[codigo] = estado
	}
	for _, codigo := range []string{"MUN-MI", "MUN-EM"} {
		var estado string
		base.Valor(t, []any{&estado}, `SELECT estado FROM mundo WHERE codigo = $1`, codigo)
		estados[codigo] = estado
	}
	esperados := map[string]string{
		"TER-ENDO": "Disponible", "TER-CARD": "Próximamente", "MUN-MI": "Disponible", "MUN-EM": "Próximamente",
	}
	for codigo, esperado := range esperados {
		if estados[codigo] != esperado {
			t.Errorf("%s: %q; se esperaba %q", codigo, estados[codigo], esperado)
		}
	}

	// Toda pregunta quedó con exactamente una opción correcta y una competencia principal.
	var sinCorrecta, sinCompetencia int
	base.Valor(t, []any{&sinCorrecta},
		`SELECT count(*) FROM pregunta p WHERE (SELECT count(*) FROM opcion o WHERE o.pregunta_id = p.id AND o.es_correcta) <> 1`)
	base.Valor(t, []any{&sinCompetencia},
		`SELECT count(*) FROM pregunta p WHERE NOT EXISTS (
		     SELECT 1 FROM vinculo_recurso v WHERE v.pregunta_id = p.id AND v.rol = 'Principal')`)
	if sinCorrecta != 0 || sinCompetencia != 0 {
		t.Errorf("preguntas sin una única correcta: %d; sin competencia principal: %d", sinCorrecta, sinCompetencia)
	}
}

// TestImportacion_ConBloqueosNoCarga: un solo bloqueo impide toda la carga.
func TestImportacion_ConBloqueosNoCarga(t *testing.T) {
	importador, base := nuevoImportador(t)
	conError := pruebas.ModificarBanco(t, pruebas.LeerBanco(t), func(e *pruebas.Edicion) {
		e.Poner("EVENTOS_CLINICOS", "evento_id", "EVE-0007", "unidad", "") // K04
	})

	importacion := importar(t, importador, conError, model.ModoCargar, "demo")

	if importacion.Estado != model.ImportacionConBloqueos || importacion.Resumen.Bloqueos != 1 {
		t.Errorf("estado %q con %d bloqueos; se esperaba «Con bloqueos» y 1", importacion.Estado, importacion.Resumen.Bloqueos)
	}
	if filasEn(t, base, "caso") != 0 || filasEn(t, base, "catalogo") != 0 {
		t.Error("con bloqueos no debía entrar nada: ni siquiera los catálogos")
	}
}

// TestImportacion_ProtegeVersionesUsadas: regla K15. Lo que un alumno ya vio no se
// sobrescribe; un borrador que nadie usó sí se puede corregir.
func TestImportacion_ProtegeVersionesUsadas(t *testing.T) {
	importador, base := nuevoImportador(t)
	banco := pruebas.LeerBanco(t)
	importar(t, importador, banco, model.ModoCargar, "demo")

	// Un alumno juega la primera parada de la misión de Elena (MIS-0001-v01): a partir de
	// aquí, su caso, su misión, la pregunta PRE-0001 y la variante que vio están «usadas».
	jugarPrimeraParada(t, base, "MIS-0001-v01")

	t.Run("cambiar una pregunta ya usada bloquea y no cambia nada", func(t *testing.T) {
		cambiado := pruebas.ModificarBanco(t, banco, func(e *pruebas.Edicion) {
			e.Poner("PREGUNTAS", "pregunta_rev", "PRE-0001-v01", "enunciado", "Un enunciado reescrito")
		})
		importacion := importar(t, importador, cambiado, model.ModoCargar, "demo")

		if importacion.Estado != model.ImportacionConBloqueos {
			t.Fatalf("estado = %q; se esperaba «Con bloqueos» por K15", importacion.Estado)
		}
		var bloqueo model.Hallazgo
		for _, hallazgo := range importacion.Resumen.Hallazgos {
			if hallazgo.Regla == "K15" {
				bloqueo = hallazgo
			}
		}
		if bloqueo.Clave != "PRE-0001-v01" || bloqueo.Hoja != "PREGUNTAS" || bloqueo.Fila != 2 {
			t.Errorf("bloqueo K15 inesperado: %+v", bloqueo)
		}
		// El mensaje dice qué hacer: crear la versión siguiente.
		if !strings.Contains(bloqueo.Mensaje, "PRE-0001-v02") || !strings.Contains(bloqueo.Mensaje, "alumnos") {
			t.Errorf("el mensaje debe pedir crear -v02 y decir por qué: %s", bloqueo.Mensaje)
		}

		var enunciado string
		base.Valor(t, []any{&enunciado}, `SELECT enunciado FROM pregunta WHERE clave_excel = 'PRE-0001-v01'`)
		if enunciado == "Un enunciado reescrito" {
			t.Error("la pregunta usada se sobrescribió a pesar del bloqueo")
		}
	})

	t.Run("corregir un borrador que nadie usó sí se permite", func(t *testing.T) {
		cambiado := pruebas.ModificarBanco(t, banco, func(e *pruebas.Edicion) {
			e.Poner("PREGUNTAS", "pregunta_rev", "PRE-0050-v01", "enunciado", "Enunciado corregido")
			e.Poner("OPCIONES", "opcion_id", "OPC-0197", "texto", "Opción corregida") // es de PRE-0050
		})
		importacion := importar(t, importador, cambiado, model.ModoCargar, "demo")

		if importacion.Estado != model.ImportacionCargada {
			t.Fatalf("estado = %q (%s)", importacion.Estado, importacion.Resumen.Mensaje)
		}
		preguntas := conteoDe(t, importacion, "pregunta")
		if preguntas.Actualizadas != 1 || preguntas.SinCambios != 97 || preguntas.Creadas != 0 {
			t.Errorf("preguntas: %+v; se esperaba 1 actualizada y 97 sin cambios", preguntas)
		}
		// Sus 4 opciones se reescriben con ella; las demás no se tocan.
		if opciones := conteoDe(t, importacion, "opcion"); opciones.Actualizadas != 4 || opciones.SinCambios != 388 {
			t.Errorf("opciones: %+v; se esperaban 4 actualizadas y 388 sin cambios", opciones)
		}
		var enunciado, opcion string
		base.Valor(t, []any{&enunciado}, `SELECT enunciado FROM pregunta WHERE clave_excel = 'PRE-0050-v01'`)
		base.Valor(t, []any{&opcion}, `SELECT texto FROM opcion WHERE clave_excel = 'OPC-0197'`)
		if enunciado != "Enunciado corregido" || opcion != "Opción corregida" {
			t.Errorf("no se guardó la corrección: %q / %q", enunciado, opcion)
		}
	})

	t.Run("lo que aprendió el motor sobrevive a una recarga", func(t *testing.T) {
		importar(t, importador, banco, model.ModoCargar, "demo")
		var respuestas int
		base.Valor(t, []any{&respuestas}, `SELECT sum(n_respuestas) FROM variante`)
		if respuestas != 1 {
			t.Errorf("n_respuestas total = %d; la recarga no debía borrar la respuesta registrada", respuestas)
		}
	})
}

// jugarPrimeraParada crea un alumno, inicia una misión y responde su primera parada.
func jugarPrimeraParada(t *testing.T, base *pruebas.Base, misionClave string) {
	t.Helper()
	ctx := context.Background()
	contenido := repository.NuevoMotorPG(base.BD, repository.PoliticaDeVisibilidad{})
	motor := service.NuevoMotorService(base.BD, contenido, repository.NuevoCompetenciaPG(base.BD),
		repository.NuevoDecisionPG(base.BD), repository.NuevoSesionPG(base.BD), time.Now)

	estudiante, err := repository.NuevoEstudiantePG(base.BD).Crear(ctx)
	if err != nil {
		t.Fatalf("crear estudiante: %v", err)
	}
	var misionID string
	base.Valor(t, []any{&misionID}, `SELECT id::text FROM mision WHERE clave_excel = $1`, misionClave)

	sesion, plan, err := motor.IniciarMision(ctx, estudiante.ID, misionID)
	if err != nil {
		t.Fatalf("iniciar la misión: %v", err)
	}
	posiciones, err := contenido.PosicionesDeMision(ctx, misionID)
	if err != nil {
		t.Fatalf("leer posiciones: %v", err)
	}
	if _, err := motor.MostrarPosicion(ctx, sesion, posiciones[0].ID, posiciones[0].PreguntaID, *plan[0].VarianteElegidaID); err != nil {
		t.Fatalf("mostrar la posición: %v", err)
	}
	var opcionID string
	base.Valor(t, []any{&opcionID}, `SELECT id::text FROM opcion WHERE pregunta_id = $1 AND es_correcta`, posiciones[0].PreguntaID)
	if _, err := motor.RegistrarRespuesta(ctx, estudiante.ID, model.RespuestaDelAlumno{
		SesionID: sesion.ID, PosicionID: posiciones[0].ID, TipoRespuesta: model.RespuestaOpcion, OpcionID: &opcionID,
	}); err != nil {
		t.Fatalf("responder: %v", err)
	}
}

// TestImportacion_EntornoProd: en producción solo entra lo validado. Con el banco actual
// (nada validado) se cargan los catálogos y ningún caso.
func TestImportacion_EntornoProd(t *testing.T) {
	importador, base := nuevoImportador(t)

	importacion := importar(t, importador, pruebas.LeerBanco(t), model.ModoCargar, "prod")

	if importacion.Estado != model.ImportacionCargada || importacion.Entorno != "prod" {
		t.Fatalf("estado %q, entorno %q", importacion.Estado, importacion.Entorno)
	}
	if casos := conteoDe(t, importacion, "caso"); casos.Omitidas != 26 || casos.Creadas != 0 {
		t.Errorf("casos: %+v; se esperaban 26 omitidos y 0 creados", casos)
	}
	if filasEn(t, base, "caso") != 0 || filasEn(t, base, "mision") != 0 || filasEn(t, base, "catalogo") != 237 {
		t.Errorf("en la base: %d casos, %d misiones, %d catálogos", filasEn(t, base, "caso"), filasEn(t, base, "mision"), filasEn(t, base, "catalogo"))
	}
	// Sin misiones validadas, todo queda «Próximamente».
	var disponibles int
	base.Valor(t, []any{&disponibles}, `SELECT count(*) FROM territorio WHERE estado = 'Disponible'`)
	if disponibles != 0 {
		t.Errorf("hay %d territorios disponibles sin misiones validadas", disponibles)
	}
}

// TestImportacion_ValidadoSinRevisionNoEntra: regla K16. Marcar «Validado» a mano en el Excel
// no basta para llegar a producción: cada pieza necesita su revisión real aprobada.
func TestImportacion_ValidadoSinRevisionNoEntra(t *testing.T) {
	importador, base := nuevoImportador(t)

	// Se marca como «Validado» la cadena completa de la misión MIS-0008-v01 (2 puestos del
	// caso de DM2): su caso, sus 2 preguntas, sus 2 variantes y la propia misión. La hoja
	// VALIDACION sigue sin ninguna revisión aprobada para ellas.
	piezas := []struct{ tipo, hoja, columna, clave string }{
		{"Caso", "CASOS_MAESTROS", "caso_rev", "CAS-0002-v01"},
		{"Misión", "MISIONES", "mision_rev", "MIS-0008-v01"},
		{"Pregunta", "PREGUNTAS", "pregunta_rev", "PRE-0006-v01"},
		{"Pregunta", "PREGUNTAS", "pregunta_rev", "PRE-0007-v01"},
		{"Variante", "VARIANTES", "variante_rev", "VAR-0009-v01"},
		{"Variante", "VARIANTES", "variante_rev", "VAR-0010-v01"},
	}
	validado := pruebas.ModificarBanco(t, pruebas.LeerBanco(t), func(e *pruebas.Edicion) {
		for _, pieza := range piezas {
			e.Poner(pieza.hoja, pieza.columna, pieza.clave, "estado_editorial", "Validado")
		}
	})

	sinRevision := importar(t, importador, validado, model.ModoValidar, "prod")
	bloqueosK16 := 0
	for _, hallazgo := range sinRevision.Resumen.Hallazgos {
		if hallazgo.Regla == "K16" {
			bloqueosK16++
		}
	}
	if sinRevision.Estado != model.ImportacionConBloqueos || bloqueosK16 != len(piezas) {
		t.Fatalf("estado %q con %d bloqueos K16; se esperaba un bloqueo por cada una de las %d piezas",
			sinRevision.Estado, bloqueosK16, len(piezas))
	}
	if filasEn(t, base, "caso") != 0 {
		t.Error("no debía cargarse nada")
	}
}

// TestImportacion_ArchivoIlegibleQuedaRegistrado: un archivo que no es Excel no es un error
// técnico: queda como importación «Fallida» con un mensaje para la persona.
func TestImportacion_ArchivoIlegibleQuedaRegistrado(t *testing.T) {
	importador, base := nuevoImportador(t)

	importacion := importar(t, importador, []byte("no soy un excel"), model.ModoValidar, "demo")

	if importacion.Estado != model.ImportacionFallida || !strings.Contains(importacion.Resumen.Mensaje, "Excel") {
		t.Errorf("estado %q, mensaje %q", importacion.Estado, importacion.Resumen.Mensaje)
	}
	if filasEn(t, base, "importacion") != 1 {
		t.Error("la ejecución fallida también debe quedar registrada")
	}
}

// TestImportacion_SolicitudInvalida: modo, entorno o archivo incorrectos se rechazan antes
// de hacer nada.
func TestImportacion_SolicitudInvalida(t *testing.T) {
	importador, base := nuevoImportador(t)
	casos := []struct {
		nombre, modo, entorno, campo string
		contenido                    []byte
	}{
		{"modo desconocido", "simular", "demo", "modo", []byte("x")},
		{"entorno desconocido", model.ModoValidar, "pruebas", "entorno", []byte("x")},
		{"archivo vacío", model.ModoValidar, "demo", "archivo", nil},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			_, err := importador.Ejecutar(context.Background(), service.SolicitudDeImportacion{
				Archivo: "banco.xlsx", Contenido: caso.contenido, Modo: caso.modo, Entorno: caso.entorno,
			})
			var deValidacion *model.ErrorDeValidacion
			if !errors.As(err, &deValidacion) || deValidacion.Campo != caso.campo {
				t.Fatalf("se esperaba un error de validación en %q y llegó: %v", caso.campo, err)
			}
		})
	}
	if filasEn(t, base, "importacion") != 0 {
		t.Error("una solicitud inválida no debe registrarse como importación")
	}
}

// TestImportacion_Historial: las ejecuciones se listan de la más reciente a la más antigua.
func TestImportacion_Historial(t *testing.T) {
	importador, _ := nuevoImportador(t)
	importar(t, importador, []byte("no soy un excel"), model.ModoValidar, "demo")
	importar(t, importador, pruebas.LeerBanco(t), model.ModoValidar, "prod")

	historial, err := importador.Historial(context.Background())
	if err != nil {
		t.Fatalf("leer el historial: %v", err)
	}
	if len(historial) != 2 {
		t.Fatalf("el historial tiene %d ejecuciones; se esperaban 2", len(historial))
	}
	if historial[0].Entorno != "prod" || historial[0].Estado != model.ImportacionSinBloqueos ||
		historial[1].Estado != model.ImportacionFallida {
		t.Errorf("orden o contenido inesperado: %s/%s, luego %s", historial[0].Entorno, historial[0].Estado, historial[1].Estado)
	}
	// El resumen se guarda y se recupera completo, con el modo y los conteos por tabla.
	if historial[0].Resumen.Modo != model.ModoValidar || len(historial[0].Resumen.Tablas) == 0 {
		t.Errorf("resumen recuperado incompleto: %+v", historial[0].Resumen)
	}
}

// TestImportacion_BancoDeExamen: el banco de examen de ejemplo se carga sobre el banco de casos,
// queda sin nodo y con su competencia, y volver a cargarlo no duplica nada (D-45).
func TestImportacion_BancoDeExamen(t *testing.T) {
	importador, base := nuevoImportador(t)
	importar(t, importador, pruebas.LeerBanco(t), model.ModoCargar, "demo")
	preguntasDeCasos := filasEn(t, base, "pregunta")

	primera := importar(t, importador, pruebas.LeerBancoDeExamen(t), model.ModoCargar, "demo")
	if primera.Estado != model.ImportacionCargada {
		t.Fatalf("estado = %s; se esperaba Cargada: %+v", primera.Estado, primera.Resumen)
	}
	if creadas := conteoDe(t, primera, "pregunta").Creadas; creadas != 8 {
		t.Errorf("preguntas creadas = %d; se esperaban 8", creadas)
	}
	if total := filasEn(t, base, "pregunta"); total != preguntasDeCasos+8 {
		t.Errorf("preguntas en la base = %d; se esperaban %d", total, preguntasDeCasos+8)
	}

	var sinNodo, conCompetencia, conCuatroOpciones int
	base.Valor(t, []any{&sinNodo}, `SELECT count(*) FROM pregunta WHERE formato = 'Examen' AND nodo_id IS NULL`)
	base.Valor(t, []any{&conCompetencia}, `
		SELECT count(*) FROM pregunta p
		  JOIN vinculo_recurso v ON v.pregunta_id = p.id AND v.rol = 'Principal'
		  JOIN recurso r ON r.id = v.recurso_id AND r.tipo = 'Competencia'
		 WHERE p.formato = 'Examen'`)
	base.Valor(t, []any{&conCuatroOpciones}, `
		SELECT count(*) FROM pregunta p WHERE p.formato = 'Examen'
		   AND (SELECT count(*) FROM opcion o WHERE o.pregunta_id = p.id) = 4
		   AND (SELECT count(*) FROM opcion o WHERE o.pregunta_id = p.id AND o.es_correcta) = 1`)
	if sinNodo != 8 || conCompetencia != 8 || conCuatroOpciones != 8 {
		t.Errorf("preguntas de examen: %d sin nodo, %d con competencia, %d con 4 opciones y una correcta; se esperaban 8 de cada", sinNodo, conCompetencia, conCuatroOpciones)
	}

	segunda := importar(t, importador, pruebas.LeerBancoDeExamen(t), model.ModoCargar, "demo")
	if conteoDe(t, segunda, "pregunta").Creadas != 0 || conteoDe(t, segunda, "pregunta").SinCambios != 8 {
		t.Errorf("la segunda carga debe dejar las 8 sin cambios: %+v", conteoDe(t, segunda, "pregunta"))
	}
}

// TestImportacion_BancoDeExamenCitaAlgoQueNoExiste: una competencia o un error que no están en la
// base se reportan con su fila y columna, y no se carga nada (en vez de fallar a medias).
func TestImportacion_BancoDeExamenCitaAlgoQueNoExiste(t *testing.T) {
	importador, base := nuevoImportador(t)
	importar(t, importador, pruebas.LeerBanco(t), model.ModoCargar, "demo")

	roto := pruebas.ModificarBanco(t, pruebas.LeerBancoDeExamen(t), func(e *pruebas.Edicion) {
		e.Poner("PREGUNTAS_EXAMEN", "pregunta_rev", "EXA-0002-v01", "competencia_rev", "COM-0099-v01")
		e.Poner("PREGUNTAS_EXAMEN", "pregunta_rev", "EXA-0003-v01", "error_b", "ERR-0099-v01")
	})
	importacion := importar(t, importador, roto, model.ModoCargar, "demo")
	if importacion.Estado != model.ImportacionConBloqueos || importacion.Resumen.Bloqueos != 2 {
		t.Fatalf("estado = %s con %d bloqueos; se esperaba ConBloqueos con 2: %+v", importacion.Estado, importacion.Resumen.Bloqueos, importacion.Resumen.Hallazgos)
	}
	for _, hallazgo := range importacion.Resumen.Hallazgos {
		if hallazgo.Regla != "X06" || (hallazgo.Columna != "competencia_rev" && hallazgo.Columna != "error_b") || hallazgo.Fila == 0 {
			t.Errorf("hallazgo inesperado: %+v", hallazgo)
		}
	}
	var examen int
	base.Valor(t, []any{&examen}, `SELECT count(*) FROM pregunta WHERE formato = 'Examen'`)
	if examen != 0 {
		t.Errorf("no debe cargarse ninguna pregunta de examen con bloqueos y hay %d", examen)
	}
}
