-- Migración 8 · Reglas de diagnóstico y de refuerzo tipo examen, y tutorial por estudiante (Tarea 3)
--
-- 1. Dos reglas nuevas del motor (decision_adaptativa.regla_id las referencia):
--    MOT-0004 · regla 0 «diagnóstico»: mientras el alumno lleva pocas misiones completadas, se le
--               recomienda lo que más información da (competencias sin evidencia y P cercana a 0,5).
--    MOT-0005 · «refuerzo tipo examen»: al terminar una misión con errores, se agregan 1–2 preguntas
--               de examen de la competencia que más falló.
--    Ver docs/DECISIONES.md, D-44 y D-45.
-- 2. estudiante.tutorial_completado: el tutorial de la primera misión se muestra una sola vez; se
--    guarda en el estudiante (no en el navegador) y «Reiniciar este perfil» lo vuelve a activar.
INSERT INTO regla_adaptacion
    (codigo, version, clave_excel, prioridad, disparador, condicion, accion, parametros, habilitada, version_motor)
VALUES
    ('MOT-0004', 1, 'MOT-0004-v01', 5, 'Después de misión',
     'El alumno tiene menos misiones completadas que DIAGNOSTICO_MISIONES (por defecto 5).',
     'Recomendar la misión que cubre más competencias sin evidencia y cuya probabilidad de acierto queda más cerca de 0,5.',
     '{"funcion": "RECOMENDAR-MISIÓN", "regla": 0, "probabilidad_objetivo": 0.5}'::jsonb,
     true, 'elo-mvp-1'),
    ('MOT-0005', 1, 'MOT-0005-v01', 40, 'Después de misión',
     'El alumno falló al menos una pregunta de la misión que acaba de terminar.',
     'Agregar al final 1 o 2 preguntas tipo examen de la competencia que más falló en la misión.',
     '{"funcion": "REFUERZO-EXAMEN", "maximo_preguntas": 2}'::jsonb,
     true, 'elo-mvp-1')
ON CONFLICT (clave_excel) DO NOTHING;

ALTER TABLE estudiante ADD COLUMN tutorial_completado boolean NOT NULL DEFAULT false;
