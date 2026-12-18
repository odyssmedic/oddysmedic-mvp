-- Migración 9 · Preguntas tipo examen y paradas de refuerzo (Tarea 3)
--
-- Decisión D-45 (docs/DECISIONES.md): además de las preguntas de caso (formato SBA, ligadas a un
-- nodo de decisión de un caso clínico), habrá preguntas tipo examen (formato «Examen», estilo ENAM):
-- sin caso clínico, con 4 opciones, una explicación y una competencia Principal. Salen 1 o 2 al final
-- de una misión como refuerzo, cuando el alumno falló al menos una pregunta.
--
-- 1. pregunta: el nodo es opcional, y solo las preguntas de examen carecen de él.
-- 2. intento: una parada de refuerzo no pertenece a una posición de la misión. Se modela con
--    tipo_parada = 'Refuerzo', posicion_id vacío y orden_refuerzo (1, 2…): sigue siendo un intento
--    como cualquier otro (variante respondida, resultado, θ antes y después), así que actualiza θ y d
--    por el camino de siempre.
-- 3. decision_adaptativa: el motor deja constancia de CUÁLES preguntas de refuerzo eligió y por qué,
--    con tipo = 'Refuerzo'. Esas filas son el plan de refuerzo de la sesión (como las 'Variante' son
--    su plan de casos).

-- 1. pregunta ---------------------------------------------------------------------------
ALTER TABLE pregunta DROP CONSTRAINT pregunta_formato_check;
ALTER TABLE pregunta ADD CONSTRAINT pregunta_formato_check CHECK (formato IN ('SBA', 'Examen'));
ALTER TABLE pregunta ALTER COLUMN nodo_id DROP NOT NULL;
-- Examen ⇒ sin nodo; cualquier otro formato ⇒ nodo obligatorio.
ALTER TABLE pregunta ADD CONSTRAINT pregunta_examen_sin_nodo CHECK ((formato = 'Examen') = (nodo_id IS NULL));

-- 2. intento ----------------------------------------------------------------------------
ALTER TABLE intento ALTER COLUMN posicion_id DROP NOT NULL;
ALTER TABLE intento
    ADD COLUMN tipo_parada    text NOT NULL DEFAULT 'Caso' CHECK (tipo_parada IN ('Caso', 'Refuerzo')),
    ADD COLUMN orden_refuerzo smallint CHECK (orden_refuerzo >= 1);
-- Una parada de caso tiene posición y no orden de refuerzo; una de refuerzo, al revés.
ALTER TABLE intento ADD CONSTRAINT intento_parada_coherente CHECK (
    (tipo_parada = 'Caso' AND posicion_id IS NOT NULL AND orden_refuerzo IS NULL)
    OR (tipo_parada = 'Refuerzo' AND posicion_id IS NULL AND orden_refuerzo IS NOT NULL));
CREATE UNIQUE INDEX intento_refuerzo_unico ON intento (sesion_id, orden_refuerzo) WHERE tipo_parada = 'Refuerzo';

-- 3. decision_adaptativa ----------------------------------------------------------------
ALTER TABLE decision_adaptativa DROP CONSTRAINT decision_adaptativa_tipo_check;
ALTER TABLE decision_adaptativa ADD CONSTRAINT decision_adaptativa_tipo_check CHECK (tipo IN ('Misión', 'Variante', 'Refuerzo'));
ALTER TABLE decision_adaptativa DROP CONSTRAINT decision_variante_completa;
ALTER TABLE decision_adaptativa ADD CONSTRAINT decision_variante_completa CHECK (
    (tipo = 'Variante' AND posicion_id IS NOT NULL AND variante_elegida_id IS NOT NULL AND sesion_destino_id IS NOT NULL)
    OR (tipo = 'Misión' AND posicion_id IS NULL AND variante_elegida_id IS NULL)
    OR (tipo = 'Refuerzo' AND posicion_id IS NULL AND variante_elegida_id IS NOT NULL AND sesion_destino_id IS NOT NULL));
-- Un solo plan de refuerzo por sesión: (sesión, orden del refuerzo, guardado en detalle).
CREATE UNIQUE INDEX decision_refuerzo_unico ON decision_adaptativa (sesion_destino_id, ((detalle ->> 'orden')::int))
    WHERE tipo = 'Refuerzo';
