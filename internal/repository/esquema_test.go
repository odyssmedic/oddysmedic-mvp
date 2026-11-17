// Pruebas del esquema (las migraciones del DER v2).
//
// Capa: repositorio / base de datos.
// Qué comprueban: que las migraciones se aplican y se deshacen, que existen todas las tablas
// del DER, que las restricciones (PK, FK, UK, CHECK) rechazan los datos inválidos y que la
// vista `evidencia` cruza bien un intento con sus etiquetas.
//
// Propio de Go: el paquete se llama repository_test (con sufijo). Eso lo convierte en un
// paquete «externo»: solo ve lo público de repository, igual que lo vería otro paquete.
package repository_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
)

// Identificadores fijos para los datos de prueba: se leen mejor que un uuid aleatorio.
const (
	idCasoA      = "00000000-0000-0000-0000-00000000000a"
	idCasoB      = "00000000-0000-0000-0000-00000000000b"
	idEventoA    = "00000000-0000-0000-0000-0000000000e1"
	idEventoB    = "00000000-0000-0000-0000-0000000000e2"
	idNodoA      = "00000000-0000-0000-0000-0000000000d1"
	idCompetenc  = "00000000-0000-0000-0000-0000000000c1"
	idError      = "00000000-0000-0000-0000-0000000000c2"
	idPreguntaA  = "00000000-0000-0000-0000-0000000000f1"
	idPreguntaB  = "00000000-0000-0000-0000-0000000000f2"
	idOpcionOk   = "00000000-0000-0000-0000-000000000101"
	idOpcionMal  = "00000000-0000-0000-0000-000000000102"
	idOpcionOtra = "00000000-0000-0000-0000-000000000103"
	idVarianteA  = "00000000-0000-0000-0000-000000000201"
	idVarianteB  = "00000000-0000-0000-0000-000000000202"
	idMision     = "00000000-0000-0000-0000-000000000301"
	idPosicion   = "00000000-0000-0000-0000-000000000401"
	idEstudiante = "00000000-0000-0000-0000-000000000501"
	idSesion     = "00000000-0000-0000-0000-000000000601"
)

// datosMinimos es el contenido más pequeño con el que se puede jugar una posición:
// dos casos, una pregunta con dos opciones, una variante, una misión y una sesión.
const datosMinimos = `
INSERT INTO catalogo (codigo, grupo, etiqueta) VALUES
    ('TEM-X', 'tema', 'Tema X'),
    ('VOC-MOM', 'momento_clinico', 'Pruebas'),
    ('VOC-TIP', 'tipo_evento', 'Laboratorio'),
    ('VOC-DEC', 'tipo_decision', 'Diagnóstico');
INSERT INTO mundo (codigo, nombre, estado) VALUES ('MUN-1', 'Mundo', 'Disponible');
INSERT INTO territorio (codigo, mundo_codigo, nombre, estado) VALUES ('TER-1', 'MUN-1', 'Territorio', 'Disponible');

INSERT INTO caso (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, titulo_interno,
                  edad, estado_edad, unidad_edad, sexo, motivo_consulta, historia_actual, antecedentes,
                  alergias, contexto_asistencial, contexto_geografico, idioma, tema_codigo)
VALUES
    ('` + idCasoA + `', 'CAS-A', 1, 'CAS-A-v01', 'Borrador', true, 'h', 'Título interno A',
     68, 'Definido', 'Años', 'Femenino', 'Motivo', 'Historia', 'Antecedentes', 'Alergias', 'Consulta', 'Internacional', 'es', 'TEM-X'),
    ('` + idCasoB + `', 'CAS-B', 1, 'CAS-B-v01', 'Borrador', true, 'h', 'Título interno B',
     40, 'Definido', 'Años', 'Masculino', 'Motivo', 'Historia', 'Antecedentes', 'Alergias', 'Consulta', 'Internacional', 'es', 'TEM-X');

INSERT INTO evento (id, clave_excel, caso_id, orden_clinico, momento_clinico, tipo_evento, dato, estado_dato, valor_numero, unidad)
VALUES
    ('` + idEventoA + `', 'EVE-A', '` + idCasoA + `', 20, 'VOC-MOM', 'VOC-TIP', 'TSH', 'Definido', 24, 'mUI/L'),
    ('` + idEventoB + `', 'EVE-B', '` + idCasoB + `', 20, 'VOC-MOM', 'VOC-TIP', 'Glucosa', 'Definido', 130, 'mg/dL');

INSERT INTO nodo (id, clave_excel, caso_id, tipo_decision, objetivo, corte)
VALUES ('` + idNodoA + `', 'NOD-A', '` + idCasoA + `', 'VOC-DEC', 'Objetivo privado', 20);

INSERT INTO recurso (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, tipo, titulo, contenido, gravedad)
VALUES
    ('` + idCompetenc + `', 'COM-1', 1, 'COM-1-v01', 'Borrador', true, 'h', 'Competencia', 'Interpretación', 'Texto', 'No aplica'),
    ('` + idError + `', 'ERR-1', 1, 'ERR-1-v01', 'Borrador', true, 'h', 'Error', 'Confunde A con B', 'Texto', 'Habitual');

INSERT INTO pregunta (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, nodo_id, enunciado, formato, explicacion, modo_datos)
VALUES
    ('` + idPreguntaA + `', 'PRE-A', 1, 'PRE-A-v01', 'Borrador', true, 'h', '` + idNodoA + `', '¿Qué diagnóstico?', 'SBA', 'Porque sí', 'Manual cerrada'),
    ('` + idPreguntaB + `', 'PRE-B', 1, 'PRE-B-v01', 'Borrador', true, 'h', '` + idNodoA + `', '¿Qué tratamiento?', 'SBA', 'Porque sí', 'Manual cerrada');

INSERT INTO opcion (id, clave_excel, pregunta_id, orden, texto, es_correcta, error_principal_id)
VALUES
    ('` + idOpcionOk + `', 'OPC-1', '` + idPreguntaA + `', 1, 'Correcta', true, NULL),
    ('` + idOpcionMal + `', 'OPC-2', '` + idPreguntaA + `', 2, 'Distractor', false, '` + idError + `'),
    ('` + idOpcionOtra + `', 'OPC-3', '` + idPreguntaB + `', 1, 'De otra pregunta', true, NULL);

INSERT INTO vinculo_recurso (clave_excel, recurso_id, rol, pregunta_id)
VALUES ('VIN-1', '` + idCompetenc + `', 'Principal', '` + idPreguntaA + `');

INSERT INTO variante (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, pregunta_id, nombre,
                      dificultad_editorial, dificultad_motor, tiempo_estimado_s, pide_confianza, permite_no_se)
VALUES
    ('` + idVarianteA + `', 'VAR-A', 1, 'VAR-A-v01', 'Borrador', true, 'h', '` + idPreguntaA + `', 'Estándar', 'Intermedia', 0, 90, true, true),
    ('` + idVarianteB + `', 'VAR-B', 1, 'VAR-B-v01', 'Borrador', true, 'h', '` + idPreguntaB + `', 'Estándar', 'Intermedia', 0, 90, true, true);

INSERT INTO mision (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, territorio_codigo, caso_id,
                    titulo_publico, objetivo, orden_inicio, orden_fin, nivel_progresion, feedback_aprendizaje)
VALUES ('` + idMision + `', 'MIS-1', 1, 'MIS-1-v01', 'Borrador', true, 'h', 'TER-1', '` + idCasoA + `',
        'Consulta por cansancio', 'Objetivo privado', 20, 40, 1, 'Tras confirmar');

INSERT INTO posicion (id, mision_id, orden, pregunta_id) VALUES ('` + idPosicion + `', '` + idMision + `', 1, '` + idPreguntaA + `');
INSERT INTO posicion_variante (clave_excel, posicion_id, variante_id, pregunta_id, por_defecto)
VALUES ('MIT-1', '` + idPosicion + `', '` + idVarianteA + `', '` + idPreguntaA + `', true);

INSERT INTO estudiante (id) VALUES ('` + idEstudiante + `');
INSERT INTO sesion (id, estudiante_id, mision_id) VALUES ('` + idSesion + `', '` + idEstudiante + `', '` + idMision + `');
`

// TestMigraciones_SubenBajanYVuelvenASubir comprueba que cada .down.sql deshace su .up.sql.
// Si un «down» olvidara una tabla, el segundo «up» fallaría con «ya existe».
func TestMigraciones_SubenBajanYVuelvenASubir(t *testing.T) {
	base := pruebas.NuevaBase(t) // NuevaBase ya aplicó todas las migraciones una vez.

	if err := repository.DeshacerMigraciones(base.URL); err != nil {
		t.Fatalf("deshacer las migraciones: %v", err)
	}
	var tablasRestantes int
	base.Valor(t, []any{&tablasRestantes},
		`SELECT count(*) FROM information_schema.tables
		  WHERE table_schema = current_schema() AND table_name <> 'schema_migrations'`)
	if tablasRestantes != 0 {
		t.Fatalf("tras deshacer deberían quedar 0 tablas y quedan %d", tablasRestantes)
	}

	if err := repository.Migrar(base.URL); err != nil {
		t.Fatalf("volver a aplicar las migraciones: %v", err)
	}
}

// TestEsquema_ExistenLasTablasDelDER recorre la lista de tablas del DER v2 y la tabla nueva.
func TestEsquema_ExistenLasTablasDelDER(t *testing.T) {
	base := pruebas.NuevaBase(t)

	// Prueba «table-driven»: los casos son datos en una tabla y un único bucle los ejecuta.
	// Es el estilo habitual en Go (≈ @ParameterizedTest de JUnit).
	casos := []struct {
		nombre string
		tipo   string // BASE TABLE o VIEW
	}{
		// Navegación y catálogos (6.1)
		{"catalogo", "BASE TABLE"}, {"mundo", "BASE TABLE"}, {"territorio", "BASE TABLE"},
		// Contenido (6.2 a 6.5)
		{"caso", "BASE TABLE"}, {"caso_etiqueta", "BASE TABLE"}, {"evento", "BASE TABLE"},
		{"nodo", "BASE TABLE"}, {"recurso", "BASE TABLE"}, {"pregunta", "BASE TABLE"},
		{"opcion", "BASE TABLE"}, {"variante", "BASE TABLE"}, {"variante_dato", "BASE TABLE"},
		{"regla_dato", "BASE TABLE"}, {"vinculo_recurso", "BASE TABLE"}, {"mision", "BASE TABLE"},
		{"posicion", "BASE TABLE"}, {"posicion_variante", "BASE TABLE"}, {"validacion", "BASE TABLE"},
		// Operación (7)
		{"estudiante", "BASE TABLE"}, {"sesion", "BASE TABLE"}, {"intento", "BASE TABLE"},
		{"estado_competencia", "BASE TABLE"}, {"regla_adaptacion", "BASE TABLE"},
		{"decision_adaptativa", "BASE TABLE"}, {"feedback_sesion", "BASE TABLE"},
		{"evidencia", "VIEW"},
		// Tabla nueva
		{"importacion", "BASE TABLE"},
	}

	for _, caso := range casos {
		// t.Run crea una subprueba con nombre: si falla, el reporte dice cuál.
		t.Run(caso.nombre, func(t *testing.T) {
			var tipo string
			base.Valor(t, []any{&tipo},
				`SELECT table_type FROM information_schema.tables
				  WHERE table_schema = current_schema() AND table_name = $1`, caso.nombre)
			if tipo != caso.tipo {
				t.Errorf("%s debería ser %s y es %s", caso.nombre, caso.tipo, tipo)
			}
		})
	}
}

// TestEsquema_ReglasDelMotorSembradas comprueba la migración de datos semilla.
func TestEsquema_ReglasDelMotorSembradas(t *testing.T) {
	base := pruebas.NuevaBase(t)

	var reglas int
	base.Valor(t, []any{&reglas},
		`SELECT count(*) FROM regla_adaptacion WHERE codigo LIKE 'MOT-%' AND habilitada`)
	if reglas != 3 {
		t.Fatalf("deberían existir 3 reglas del motor habilitadas y hay %d", reglas)
	}
}

// TestEsquema_RestriccionesRechazanDatosInvalidos intenta guardar datos que rompen una regla
// y comprueba que PostgreSQL los rechaza por la restricción esperada.
func TestEsquema_RestriccionesRechazanDatosInvalidos(t *testing.T) {
	base := pruebas.NuevaBase(t)
	base.Ejecutar(t, datosMinimos)

	const casoBase = `INSERT INTO caso (codigo, version, clave_excel, estado_editorial, es_demo, huella, titulo_interno,
		edad, estado_edad, unidad_edad, sexo, motivo_consulta, historia_actual, antecedentes, alergias,
		contexto_asistencial, contexto_geografico, idioma, tema_codigo) VALUES `
	const eventoBase = `INSERT INTO evento (clave_excel, caso_id, orden_clinico, momento_clinico, tipo_evento, dato,
		estado_dato, valor_numero, valor_texto, unidad, ref_inferior, ref_superior, evento_relacionado_id) VALUES `

	casos := []struct {
		nombre      string
		sql         string
		restriccion string // nombre de la restricción que debe saltar
	}{
		{
			nombre:      "clave_excel repetida (UK)",
			sql:         casoBase + `('CAS-Z', 1, 'CAS-A-v01', 'Borrador', true, 'h', 't', 1, 'Definido', 'Años', 'Femenino', 'm', 'h', 'a', 'a', 'c', 'g', 'es', 'TEM-X')`,
			restriccion: "caso_clave_excel_key",
		},
		{
			nombre:      "codigo + version repetidos (UK)",
			sql:         casoBase + `('CAS-A', 1, 'CAS-A-otra', 'Borrador', true, 'h', 't', 1, 'Definido', 'Años', 'Femenino', 'm', 'h', 'a', 'a', 'c', 'g', 'es', 'TEM-X')`,
			restriccion: "caso_codigo_version_key",
		},
		{
			nombre:      "K03: edad definida sin unidad",
			sql:         casoBase + `('CAS-Z', 1, 'CAS-Z-v01', 'Borrador', true, 'h', 't', 30, 'Definido', NULL, 'Femenino', 'm', 'h', 'a', 'a', 'c', 'g', 'es', 'TEM-X')`,
			restriccion: "caso_edad_coherente",
		},
		{
			nombre:      "tema que no existe en el catálogo (FK)",
			sql:         casoBase + `('CAS-Z', 1, 'CAS-Z-v01', 'Borrador', true, 'h', 't', 30, 'Definido', 'Años', 'Femenino', 'm', 'h', 'a', 'a', 'c', 'g', 'es', 'TEM-NO-EXISTE')`,
			restriccion: "caso_tema_codigo_fkey",
		},
		{
			nombre:      "estado editorial fuera de la lista (CHECK)",
			sql:         casoBase + `('CAS-Z', 1, 'CAS-Z-v01', 'Publicado', true, 'h', 't', 30, 'Definido', 'Años', 'Femenino', 'm', 'h', 'a', 'a', 'c', 'g', 'es', 'TEM-X')`,
			restriccion: "caso_estado_editorial_check",
		},
		{
			nombre:      "K04: evento con número y texto a la vez",
			sql:         eventoBase + `('EVE-Z', '` + idCasoA + `', 20, 'VOC-MOM', 'VOC-TIP', 'TSH', 'Definido', 24, 'alto', 'mUI/L', NULL, NULL, NULL)`,
			restriccion: "evento_un_valor",
		},
		{
			nombre:      "K04: número sin unidad",
			sql:         eventoBase + `('EVE-Z', '` + idCasoA + `', 20, 'VOC-MOM', 'VOC-TIP', 'TSH', 'Definido', 24, NULL, NULL, NULL, NULL, NULL)`,
			restriccion: "evento_numero_con_unidad",
		},
		{
			nombre:      "K27: límite inferior mayor que el superior",
			sql:         eventoBase + `('EVE-Z', '` + idCasoA + `', 20, 'VOC-MOM', 'VOC-TIP', 'TSH', 'Definido', 24, NULL, 'mUI/L', 4, 0.4, NULL)`,
			restriccion: "evento_rango_coherente",
		},
		{
			nombre:      "K04: evento relacionado de otro caso",
			sql:         eventoBase + `('EVE-Z', '` + idCasoA + `', 20, 'VOC-MOM', 'VOC-TIP', 'TSH', 'Definido', 24, NULL, 'mUI/L', NULL, NULL, '` + idEventoB + `')`,
			restriccion: "evento_relacionado_mismo_caso",
		},
		{
			nombre: "K06: segunda opción correcta en la misma pregunta",
			sql: `INSERT INTO opcion (clave_excel, pregunta_id, orden, texto, es_correcta)
			      VALUES ('OPC-Z', '` + idPreguntaA + `', 3, 'Otra correcta', true)`,
			restriccion: "opcion_una_correcta_idx",
		},
		{
			nombre: "K06: opción correcta con error probable",
			sql: `INSERT INTO opcion (clave_excel, pregunta_id, orden, texto, es_correcta, error_principal_id)
			      VALUES ('OPC-Z', '` + idPreguntaB + `', 2, 'Correcta con error', true, '` + idError + `')`,
			restriccion: "opcion_errores_solo_en_distractores",
		},
		{
			nombre: "K06: orden repetido en la misma pregunta",
			sql: `INSERT INTO opcion (clave_excel, pregunta_id, orden, texto, es_correcta)
			      VALUES ('OPC-Z', '` + idPreguntaA + `', 2, 'Mismo orden', false)`,
			restriccion: "opcion_pregunta_id_orden_key",
		},
		{
			nombre: "K24: la lista blanca no admite un campo privado",
			sql: `INSERT INTO variante_dato (clave_excel, variante_id, tipo_dato, campo_caso, funcion, orden_visual)
			      VALUES ('VDA-Z', '` + idVarianteA + `', 'Campo caso', 'titulo_interno', 'Esencial', 1)`,
			restriccion: "variante_dato_campo_permitido",
		},
		{
			nombre: "K09: dato con campo y evento a la vez",
			sql: `INSERT INTO variante_dato (clave_excel, variante_id, tipo_dato, campo_caso, evento_id, funcion, orden_visual)
			      VALUES ('VDA-Z', '` + idVarianteA + `', 'Evento', 'edad', '` + idEventoA + `', 'Esencial', 1)`,
			restriccion: "variante_dato_campo_o_evento",
		},
		{
			nombre: "K08: vínculo con dos destinos",
			sql: `INSERT INTO vinculo_recurso (clave_excel, recurso_id, rol, pregunta_id, nodo_id)
			      VALUES ('VIN-Z', '` + idCompetenc + `', 'Apoyo', '` + idPreguntaA + `', '` + idNodoA + `')`,
			restriccion: "vinculo_un_destino",
		},
		{
			nombre: "K08: vínculo sin destino",
			sql: `INSERT INTO vinculo_recurso (clave_excel, recurso_id, rol)
			      VALUES ('VIN-Z', '` + idCompetenc + `', 'Apoyo')`,
			restriccion: "vinculo_un_destino",
		},
		{
			nombre:      "misión con el tramo invertido",
			sql:         `UPDATE mision SET orden_inicio = 50, orden_fin = 20 WHERE id = '` + idMision + `'`,
			restriccion: "mision_tramo_coherente",
		},
		{
			nombre: "K13: variante de otra pregunta en la posición",
			sql: `INSERT INTO posicion_variante (clave_excel, posicion_id, variante_id, pregunta_id, por_defecto)
			      VALUES ('MIT-Z', '` + idPosicion + `', '` + idVarianteB + `', '` + idPreguntaB + `', false)`,
			restriccion: "posicion_variante_posicion_id_pregunta_id_fkey",
		},
		{
			nombre: "K18: la opción elegida es de otra pregunta",
			sql: `INSERT INTO intento (sesion_id, posicion_id, variante_id, pregunta_id, opcion_id, tipo_respuesta, resultado, respondido_en)
			      VALUES ('` + idSesion + `', '` + idPosicion + `', '` + idVarianteA + `', '` + idPreguntaA + `', '` + idOpcionOtra + `', 'Opción', 'Correcta', now())`,
			restriccion: "intento_opcion_id_pregunta_id_fkey",
		},
		{
			nombre: "K18: tipo «Opción» sin opción",
			sql: `INSERT INTO intento (sesion_id, posicion_id, variante_id, pregunta_id, tipo_respuesta, resultado, respondido_en)
			      VALUES ('` + idSesion + `', '` + idPosicion + `', '` + idVarianteA + `', '` + idPreguntaA + `', 'Opción', 'Correcta', now())`,
			restriccion: "intento_opcion_segun_tipo",
		},
		{
			nombre: "«No sé» calificado como correcta",
			sql: `INSERT INTO intento (sesion_id, posicion_id, variante_id, pregunta_id, tipo_respuesta, resultado, respondido_en)
			      VALUES ('` + idSesion + `', '` + idPosicion + `', '` + idVarianteA + `', '` + idPreguntaA + `', 'No sé', 'Correcta', now())`,
			restriccion: "intento_resultado_segun_tipo",
		},
		{
			nombre: "K17: respondido antes de mostrado",
			sql: `INSERT INTO intento (sesion_id, posicion_id, variante_id, pregunta_id, tipo_respuesta, resultado, mostrado_en, respondido_en)
			      VALUES ('` + idSesion + `', '` + idPosicion + `', '` + idVarianteA + `', '` + idPreguntaA + `', 'No sé', 'No sé', now(), now() - interval '1 minute')`,
			restriccion: "intento_respuesta_posterior",
		},
		{
			nombre:      "K17: sesión que termina antes de empezar",
			sql:         `UPDATE sesion SET fin = inicio - interval '1 minute' WHERE id = '` + idSesion + `'`,
			restriccion: "sesion_fin_posterior",
		},
		{
			nombre:      "calificación del feedback fuera de 1 a 5",
			sql:         `INSERT INTO feedback_sesion (sesion_id, calificacion) VALUES ('` + idSesion + `', 6)`,
			restriccion: "feedback_sesion_calificacion_check",
		},
		{
			nombre:      "importación con un entorno desconocido",
			sql:         `INSERT INTO importacion (archivo, entorno, estado) VALUES ('banco.xlsx', 'pruebas', 'Cargada')`,
			restriccion: "importacion_entorno_check",
		},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			err := base.Intentar(caso.sql)
			if err == nil {
				t.Fatalf("la base aceptó un dato inválido; debía rechazarlo la restricción %s", caso.restriccion)
			}
			// errors.As busca dentro del error (y de los que envuelve) uno del tipo pedido, y
			// lo copia en la variable. En Java sería un `catch (PSQLException e)`.
			var errorPostgres *pgconn.PgError
			if !errors.As(err, &errorPostgres) {
				t.Fatalf("se esperaba un error de PostgreSQL y llegó: %v", err)
			}
			if errorPostgres.ConstraintName != caso.restriccion {
				t.Errorf("saltó la restricción %q y se esperaba %q (%s)",
					errorPostgres.ConstraintName, caso.restriccion, errorPostgres.Message)
			}
		})
	}
}

// TestEsquema_VistaEvidencia registra un intento incorrecto y comprueba lo que la vista deriva
// de él: la competencia principal de la pregunta y el error probable del distractor elegido.
func TestEsquema_VistaEvidencia(t *testing.T) {
	base := pruebas.NuevaBase(t)
	base.Ejecutar(t, datosMinimos)
	base.Ejecutar(t, `
		INSERT INTO intento (sesion_id, posicion_id, variante_id, pregunta_id, opcion_id, tipo_respuesta, resultado, respondido_en)
		VALUES ($1, $2, $3, $4, $5, 'Opción', 'Incorrecta', now())`,
		idSesion, idPosicion, idVarianteA, idPreguntaA, idOpcionMal)

	var (
		competencia, rol, errorCodigo, casoCodigo string
		correcta                                  bool
		previasCaso, previasPregunta              int
	)
	base.Valor(t,
		[]any{&competencia, &rol, &correcta, &errorCodigo, &casoCodigo, &previasCaso, &previasPregunta},
		`SELECT competencia_codigo, rol, correcta, error_codigo, caso_codigo, previas_caso, previas_pregunta
		   FROM evidencia WHERE estudiante_id = $1`, idEstudiante)

	if competencia != "COM-1" || rol != "Principal" {
		t.Errorf("competencia = %s (%s); se esperaba COM-1 (Principal)", competencia, rol)
	}
	if correcta {
		t.Error("el intento fue incorrecto y la vista dice que fue correcto")
	}
	if errorCodigo != "ERR-1" {
		t.Errorf("error_codigo = %s; se esperaba ERR-1", errorCodigo)
	}
	if casoCodigo != "CAS-A" {
		t.Errorf("caso_codigo = %s; se esperaba CAS-A", casoCodigo)
	}
	if previasCaso != 0 || previasPregunta != 0 {
		t.Errorf("es la primera exposición y la vista cuenta previas: caso %d, pregunta %d", previasCaso, previasPregunta)
	}
}
