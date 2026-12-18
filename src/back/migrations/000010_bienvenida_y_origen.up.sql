-- Tarea 3C: bienvenida, explicación del refuerzo y origen de las preguntas tipo examen (D-48 a D-50).
--
-- 1. estudiante.bienvenida_vista: las pantallas de bienvenida se muestran UNA vez por alumno antes del
--    primer inicio. Como el tutorial (D-46), la marca vive en el estudiante y «Reiniciar este perfil»
--    la vuelve a activar.
-- 2. estudiante.refuerzo_explicado: la primera vez que un alumno ve una parada de refuerzo se le explica
--    qué es; después ya no.
-- 3. pregunta.origen_codigo: código lógico (PRE-0034) de la pregunta de caso de la que se reformuló una
--    pregunta de examen de ejemplo. Sirve para decir «Práctica basada en el caso de <paciente>» cuando la
--    pregunta no trae una fuente real (fuente, p. ej. «ENAM 2023»). Opcional.
ALTER TABLE estudiante ADD COLUMN bienvenida_vista boolean NOT NULL DEFAULT false;
ALTER TABLE estudiante ADD COLUMN refuerzo_explicado boolean NOT NULL DEFAULT false;
ALTER TABLE pregunta ADD COLUMN origen_codigo text;
