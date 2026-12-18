// Paquete pruebas · contenido mínimo.
//
// Capa: soporte de pruebas.
// Responsabilidad: un banco diminuto, escrito a mano, con el que se puede jugar de verdad.
// Sirve para probar el esquema, los repositorios y el motor sin depender del Excel. Las
// pruebas de extremo a extremo usan el banco real (docs/banco.xlsx).
//
// Qué contiene:
//
//	Caso A (CAS-A)                         Caso B (CAS-B)
//	  pregunta A1 → competencia COM-1        pregunta B1 → competencia COM-1
//	    variante Guiada   (d = −0,5)           variante Estándar (d = −1)
//	    variante Estándar (d =  0)
//	  pregunta A2 → competencia COM-2
//	    variante Estándar (d =  0)
//
//	Misión 1 (MIS-1, caso A, feedback «Tras confirmar»)
//	  posición 1: pregunta A1, variantes Guiada (por defecto) y Estándar
//	  posición 2: pregunta A2, variante Estándar
//	Misión 2 (MIS-2, caso B, feedback «Al finalizar»)
//	  posición 1: pregunta B1, variante Estándar
//
// Todas las preguntas tienen 4 opciones (k = 4). El distractor «Error» de A1 y de B1 lleva
// el mismo error probable (ERR-1), para poder probar la regla del error repetido.
package pruebas

import "testing"

// Identificadores fijos: se leen mejor que un uuid aleatorio y permiten escribir los datos
// esperados en las pruebas.
const (
	IDCasoA = "00000000-0000-0000-0000-00000000000a"
	IDCasoB = "00000000-0000-0000-0000-00000000000b"

	IDEventoA  = "00000000-0000-0000-0000-0000000000e1" // TSH del caso A, orden 20
	IDEventoA2 = "00000000-0000-0000-0000-0000000000e3" // diagnóstico del caso A, orden 30 (futuro para A1)
	IDEventoB  = "00000000-0000-0000-0000-0000000000e2" // glucosa del caso B

	IDNodoA1 = "00000000-0000-0000-0000-0000000000d1" // corte 20
	IDNodoA2 = "00000000-0000-0000-0000-0000000000d2" // corte 30
	IDNodoB1 = "00000000-0000-0000-0000-0000000000d3"

	IDCompetencia1 = "00000000-0000-0000-0000-0000000000c1" // COM-1
	IDCompetencia2 = "00000000-0000-0000-0000-0000000000c2" // COM-2
	IDError1       = "00000000-0000-0000-0000-0000000000c3" // ERR-1

	IDPreguntaA1 = "00000000-0000-0000-0000-0000000000f1"
	IDPreguntaA2 = "00000000-0000-0000-0000-0000000000f2"
	IDPreguntaB1 = "00000000-0000-0000-0000-0000000000f3"

	IDOpcionA1Correcta = "00000000-0000-0000-0000-000000000111"
	IDOpcionA1Error    = "00000000-0000-0000-0000-000000000112" // distractor con ERR-1
	IDOpcionA2Correcta = "00000000-0000-0000-0000-000000000121"
	IDOpcionA2Mala     = "00000000-0000-0000-0000-000000000122" // distractor sin error asociado
	IDOpcionB1Correcta = "00000000-0000-0000-0000-000000000131"
	IDOpcionB1Error    = "00000000-0000-0000-0000-000000000132" // distractor con ERR-1

	IDVarianteA1Guiada   = "00000000-0000-0000-0000-000000000201"
	IDVarianteA1Estandar = "00000000-0000-0000-0000-000000000202"
	IDVarianteA2Estandar = "00000000-0000-0000-0000-000000000203"
	IDVarianteB1Estandar = "00000000-0000-0000-0000-000000000204"

	IDMision1 = "00000000-0000-0000-0000-000000000301"
	IDMision2 = "00000000-0000-0000-0000-000000000302"

	IDPosicion1A = "00000000-0000-0000-0000-000000000401" // misión 1, posición 1
	IDPosicion1B = "00000000-0000-0000-0000-000000000402" // misión 1, posición 2
	IDPosicion2A = "00000000-0000-0000-0000-000000000403" // misión 2, posición 1

	IDEstudiante = "00000000-0000-0000-0000-000000000501"

	CodigoCompetencia1 = "COM-1"
	CodigoCompetencia2 = "COM-2"
	CodigoError1       = "ERR-1"

	// Textos privados del contenido mínimo. Las pruebas de visibilidad comprueban que NO
	// aparecen en ninguna respuesta al alumno.
	TituloInternoCasoA = "TITULO-INTERNO-PRIVADO-A"
	ObjetivoPrivado    = "OBJETIVO-PRIVADO"
	NotaPrivada        = "NOTA-EDITORIAL-PRIVADA"
)

// contenidoMinimo es el SQL que carga todo lo descrito arriba.
const contenidoMinimo = `
INSERT INTO catalogo (codigo, grupo, etiqueta) VALUES
    ('TEM-X', 'tema', 'Tema X'),
    ('VOC-MOM', 'momento_clinico', 'Pruebas'),
    ('VOC-MOM-D', 'momento_clinico', 'Diagnóstico'),
    ('VOC-TIP', 'tipo_evento', 'Laboratorio'),
    ('VOC-TIP-D', 'tipo_evento', 'Diagnóstico'),
    ('VOC-DEC', 'tipo_decision', 'Diagnóstico'),
    ('VOC-DEC-T', 'tipo_decision', 'Tratamiento'),
    ('VOC-PRO-1', 'proposito_exposicion', 'Primera exposición'),
    ('VOC-PRO-2', 'proposito_exposicion', 'Repetición'),
    ('VOC-PRO-3', 'proposito_exposicion', 'Reutilización');
INSERT INTO mundo (codigo, nombre, estado, orden) VALUES ('MUN-1', 'Mundo de prueba', 'Disponible', 1);
INSERT INTO territorio (codigo, mundo_codigo, nombre, estado, orden)
VALUES ('TER-1', 'MUN-1', 'Territorio de prueba', 'Disponible', 1);

INSERT INTO caso (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, titulo_interno, alias_paciente,
                  edad, estado_edad, unidad_edad, sexo, motivo_consulta, historia_actual, antecedentes,
                  alergias, contexto_asistencial, contexto_geografico, idioma, tema_codigo, notas_editoriales)
VALUES
    ('` + IDCasoA + `', 'CAS-A', 1, 'CAS-A-v01', 'Borrador', true, 'h', '` + TituloInternoCasoA + `', 'Ana (ficticia)',
     68, 'Definido', 'Años', 'Femenino', 'Cansancio', 'Historia de Ana', 'Antecedentes de Ana', 'Niega alergias',
     'Consulta ambulatoria', 'Internacional', 'es', 'TEM-X', '` + NotaPrivada + `'),
    ('` + IDCasoB + `', 'CAS-B', 1, 'CAS-B-v01', 'Borrador', true, 'h', 'TITULO-INTERNO-PRIVADO-B', 'Beto (ficticio)',
     40, 'Definido', 'Años', 'Masculino', 'Sed', 'Historia de Beto', 'Antecedentes de Beto', 'Niega alergias',
     'Emergencia', 'Internacional', 'es', 'TEM-X', NULL);

INSERT INTO evento (id, clave_excel, caso_id, orden_clinico, momento_clinico, tipo_evento, dato, estado_dato,
                    valor_numero, valor_texto, unidad, ref_inferior, ref_superior, interpretacion_dato, rol_problema, nota_editorial)
VALUES
    ('` + IDEventoA + `', 'EVE-A', '` + IDCasoA + `', 20, 'VOC-MOM', 'VOC-TIP', 'TSH', 'Definido',
     24, NULL, 'mUI/L', 0.4, 4, 'Alto', NULL, '` + NotaPrivada + `'),
    ('` + IDEventoA2 + `', 'EVE-A2', '` + IDCasoA + `', 30, 'VOC-MOM-D', 'VOC-TIP-D', 'Diagnóstico', 'Definido',
     NULL, 'DIAGNOSTICO-FUTURO', NULL, NULL, NULL, NULL, 'Principal', NULL),
    ('` + IDEventoB + `', 'EVE-B', '` + IDCasoB + `', 20, 'VOC-MOM', 'VOC-TIP', 'Glucosa', 'Definido',
     130, NULL, 'mg/dL', 70, 100, 'Alto', NULL, NULL);

INSERT INTO nodo (id, clave_excel, caso_id, tipo_decision, objetivo, corte) VALUES
    ('` + IDNodoA1 + `', 'NOD-A1', '` + IDCasoA + `', 'VOC-DEC', '` + ObjetivoPrivado + `', 20),
    ('` + IDNodoA2 + `', 'NOD-A2', '` + IDCasoA + `', 'VOC-DEC-T', '` + ObjetivoPrivado + `', 30),
    ('` + IDNodoB1 + `', 'NOD-B1', '` + IDCasoB + `', 'VOC-DEC', '` + ObjetivoPrivado + `', 20);

INSERT INTO recurso (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, tipo, titulo, contenido, gravedad)
VALUES
    ('` + IDCompetencia1 + `', 'COM-1', 1, 'COM-1-v01', 'Borrador', true, 'h', 'Competencia', 'Interpretación de resultados', 'Texto', 'No aplica'),
    ('` + IDCompetencia2 + `', 'COM-2', 1, 'COM-2-v01', 'Borrador', true, 'h', 'Competencia', 'Manejo terapéutico', 'Texto', 'No aplica'),
    ('` + IDError1 + `', 'ERR-1', 1, 'ERR-1-v01', 'Borrador', true, 'h', 'Error', 'Confunde A con B', 'Texto', 'Habitual');

INSERT INTO pregunta (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, nodo_id, enunciado, formato,
                      explicacion, retroalimentacion, modo_datos)
VALUES
    ('` + IDPreguntaA1 + `', 'PRE-A1', 1, 'PRE-A1-v01', 'Borrador', true, 'h', '` + IDNodoA1 + `', '¿Qué diagnóstico explica el perfil?', 'SBA', 'Explicación de A1', 'Recordatorio de A1', 'Manual cerrada'),
    ('` + IDPreguntaA2 + `', 'PRE-A2', 1, 'PRE-A2-v01', 'Borrador', true, 'h', '` + IDNodoA2 + `', '¿Qué tratamiento corresponde?', 'SBA', 'Explicación de A2', 'Recordatorio de A2', 'Manual cerrada'),
    ('` + IDPreguntaB1 + `', 'PRE-B1', 1, 'PRE-B1-v01', 'Borrador', true, 'h', '` + IDNodoB1 + `', '¿Cómo interpretas la glucosa?', 'SBA', 'Explicación de B1', 'Recordatorio de B1', 'Manual cerrada');

INSERT INTO opcion (id, clave_excel, pregunta_id, orden, texto, es_correcta, explicacion, error_principal_id) VALUES
    ('` + IDOpcionA1Correcta + `', 'OPC-A1-1', '` + IDPreguntaA1 + `', 1, 'A1 correcta', true, 'Por qué sí', NULL),
    ('` + IDOpcionA1Error + `', 'OPC-A1-2', '` + IDPreguntaA1 + `', 2, 'A1 con error', false, 'Por qué no', '` + IDError1 + `'),
    (gen_random_uuid(), 'OPC-A1-3', '` + IDPreguntaA1 + `', 3, 'A1 distractor 3', false, 'Por qué no', NULL),
    (gen_random_uuid(), 'OPC-A1-4', '` + IDPreguntaA1 + `', 4, 'A1 distractor 4', false, 'Por qué no', NULL),
    ('` + IDOpcionA2Correcta + `', 'OPC-A2-1', '` + IDPreguntaA2 + `', 1, 'A2 correcta', true, 'Por qué sí', NULL),
    ('` + IDOpcionA2Mala + `', 'OPC-A2-2', '` + IDPreguntaA2 + `', 2, 'A2 distractor 2', false, 'Por qué no', NULL),
    (gen_random_uuid(), 'OPC-A2-3', '` + IDPreguntaA2 + `', 3, 'A2 distractor 3', false, 'Por qué no', NULL),
    (gen_random_uuid(), 'OPC-A2-4', '` + IDPreguntaA2 + `', 4, 'A2 distractor 4', false, 'Por qué no', NULL),
    ('` + IDOpcionB1Correcta + `', 'OPC-B1-1', '` + IDPreguntaB1 + `', 1, 'B1 correcta', true, 'Por qué sí', NULL),
    ('` + IDOpcionB1Error + `', 'OPC-B1-2', '` + IDPreguntaB1 + `', 2, 'B1 con error', false, 'Por qué no', '` + IDError1 + `'),
    (gen_random_uuid(), 'OPC-B1-3', '` + IDPreguntaB1 + `', 3, 'B1 distractor 3', false, 'Por qué no', NULL),
    (gen_random_uuid(), 'OPC-B1-4', '` + IDPreguntaB1 + `', 4, 'B1 distractor 4', false, 'Por qué no', NULL);

INSERT INTO vinculo_recurso (clave_excel, recurso_id, rol, pregunta_id) VALUES
    ('VIN-A1', '` + IDCompetencia1 + `', 'Principal', '` + IDPreguntaA1 + `'),
    ('VIN-A2', '` + IDCompetencia2 + `', 'Principal', '` + IDPreguntaA2 + `'),
    ('VIN-B1', '` + IDCompetencia1 + `', 'Principal', '` + IDPreguntaB1 + `');

INSERT INTO variante (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, pregunta_id, nombre,
                      dificultad_editorial, dificultad_motor, tiempo_estimado_s, pide_confianza, permite_no_se)
VALUES
    ('` + IDVarianteA1Guiada + `', 'VAR-A1G', 1, 'VAR-A1G-v01', 'Borrador', true, 'h', '` + IDPreguntaA1 + `', 'Guiada', 'Intermedia', -0.5, 90, true, true),
    ('` + IDVarianteA1Estandar + `', 'VAR-A1E', 1, 'VAR-A1E-v01', 'Borrador', true, 'h', '` + IDPreguntaA1 + `', 'Estándar', 'Intermedia', 0, 75, true, true),
    ('` + IDVarianteA2Estandar + `', 'VAR-A2E', 1, 'VAR-A2E-v01', 'Borrador', true, 'h', '` + IDPreguntaA2 + `', 'Estándar', 'Intermedia', 0, 60, false, false),
    ('` + IDVarianteB1Estandar + `', 'VAR-B1E', 1, 'VAR-B1E-v01', 'Borrador', true, 'h', '` + IDPreguntaB1 + `', 'Estándar', 'Básica', -1, 60, false, true);

INSERT INTO variante_dato (clave_excel, variante_id, tipo_dato, campo_caso, evento_id, funcion, orden_visual) VALUES
    ('VDA-1', '` + IDVarianteA1Guiada + `', 'Campo caso', 'edad', NULL, 'Esencial', 1),
    ('VDA-2', '` + IDVarianteA1Guiada + `', 'Campo caso', 'antecedentes', NULL, 'Complementario', 2),
    ('VDA-3', '` + IDVarianteA1Guiada + `', 'Evento', NULL, '` + IDEventoA + `', 'Esencial', 3),
    ('VDA-4', '` + IDVarianteA1Estandar + `', 'Campo caso', 'edad', NULL, 'Esencial', 1),
    ('VDA-5', '` + IDVarianteA1Estandar + `', 'Evento', NULL, '` + IDEventoA + `', 'Esencial', 2),
    -- Dato FUTURO a propósito (orden 30 > corte 20). El importador lo bloquearía (K11); aquí
    -- sirve para comprobar que el servidor además filtra por el corte al mostrar.
    ('VDA-9', '` + IDVarianteA1Estandar + `', 'Evento', NULL, '` + IDEventoA2 + `', 'Complementario', 3),
    ('VDA-6', '` + IDVarianteA2Estandar + `', 'Evento', NULL, '` + IDEventoA + `', 'Esencial', 1),
    ('VDA-7', '` + IDVarianteA2Estandar + `', 'Evento', NULL, '` + IDEventoA2 + `', 'Esencial', 2),
    ('VDA-8', '` + IDVarianteB1Estandar + `', 'Evento', NULL, '` + IDEventoB + `', 'Esencial', 1);

INSERT INTO mision (id, codigo, version, clave_excel, estado_editorial, es_demo, huella, territorio_codigo, caso_id,
                    titulo_publico, objetivo, orden_inicio, orden_fin, nivel_progresion, feedback_aprendizaje,
                    tiempo_lectura_inicial_s, tiempo_transiciones_s)
VALUES
    ('` + IDMision1 + `', 'MIS-1', 1, 'MIS-1-v01', 'Borrador', true, 'h', 'TER-1', '` + IDCasoA + `',
     'Consulta por cansancio', '` + ObjetivoPrivado + `', 20, 30, 1, 'Tras confirmar', 60, 30),
    ('` + IDMision2 + `', 'MIS-2', 1, 'MIS-2-v01', 'Borrador', true, 'h', 'TER-1', '` + IDCasoB + `',
     'Una consulta por sed', '` + ObjetivoPrivado + `', 20, 20, 2, 'Al finalizar', 60, 0);

INSERT INTO posicion (id, mision_id, orden, pregunta_id) VALUES
    ('` + IDPosicion1A + `', '` + IDMision1 + `', 1, '` + IDPreguntaA1 + `'),
    ('` + IDPosicion1B + `', '` + IDMision1 + `', 2, '` + IDPreguntaA2 + `'),
    ('` + IDPosicion2A + `', '` + IDMision2 + `', 1, '` + IDPreguntaB1 + `');

INSERT INTO posicion_variante (clave_excel, posicion_id, variante_id, pregunta_id, por_defecto) VALUES
    ('MIT-1', '` + IDPosicion1A + `', '` + IDVarianteA1Guiada + `', '` + IDPreguntaA1 + `', true),
    ('MIT-2', '` + IDPosicion1A + `', '` + IDVarianteA1Estandar + `', '` + IDPreguntaA1 + `', false),
    ('MIT-3', '` + IDPosicion1B + `', '` + IDVarianteA2Estandar + `', '` + IDPreguntaA2 + `', true),
    ('MIT-4', '` + IDPosicion2A + `', '` + IDVarianteB1Estandar + `', '` + IDPreguntaB1 + `', true);

INSERT INTO estudiante (id) VALUES ('` + IDEstudiante + `');
`

// SembrarContenidoMinimo carga el contenido mínimo en una base de prueba.
//
// Parámetros: t, la prueba en curso; base, recién creada con NuevaBase.
// No devuelve nada: si el SQL falla, detiene la prueba.
// Existe para que cada prueba parta del mismo contenido conocido.
func SembrarContenidoMinimo(t *testing.T, base *Base) {
	t.Helper()
	base.Ejecutar(t, contenidoMinimo)
}
