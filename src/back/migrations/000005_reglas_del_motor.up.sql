-- =====================================================================================
-- Migración 5 · Reglas del motor (datos semilla)
--
-- decision_adaptativa.regla_id es obligatoria: toda decisión dice qué regla la produjo.
-- El pseudocódigo (docs/motor_elo_pseudocodigo.pdf) tiene tres puntos de decisión; cada uno
-- queda aquí como una fila, para poder referenciarlo.
--
-- Los códigos MOT-* son del motor. Las reglas RAD-* del banco se cargan aparte con el
-- importador y siguen deshabilitadas, como vienen en el Excel.
--
-- ON CONFLICT DO NOTHING hace la migración repetible: si la fila ya existe, no pasa nada.
-- =====================================================================================
INSERT INTO regla_adaptacion
    (codigo, version, clave_excel, prioridad, disparador, condicion, accion, parametros, habilitada, version_motor)
VALUES
    ('MOT-0001', 1, 'MOT-0001-v01', 10, 'Después de misión',
     'El alumno repitió el mismo error probable 2 veces o más.',
     'Recomendar una misión de refuerzo de la competencia de ese error.',
     '{"funcion": "RECOMENDAR-MISIÓN", "regla": 1, "veces_minimas": 2}'::jsonb,
     true, 'elo-mvp-1'),
    ('MOT-0002', 1, 'MOT-0002-v01', 20, 'Después de misión',
     'Ningún error repetido pendiente de refuerzo.',
     'Recomendar la misión cuya probabilidad de acierto promedio queda más cerca de la meta.',
     '{"funcion": "RECOMENDAR-MISIÓN", "regla": 2, "meta": 0.75}'::jsonb,
     true, 'elo-mvp-1'),
    ('MOT-0003', 1, 'MOT-0003-v01', 30, 'Antes de misión',
     'Al iniciar una sesión, para cada posición de la misión.',
     'Fijar la variante permitida cuya probabilidad de acierto queda más cerca de la meta.',
     '{"funcion": "ELEGIR-VARIANTE", "meta": 0.75}'::jsonb,
     true, 'elo-mvp-1')
ON CONFLICT (clave_excel) DO NOTHING;
