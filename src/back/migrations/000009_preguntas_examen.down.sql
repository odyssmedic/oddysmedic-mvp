DROP INDEX IF EXISTS decision_refuerzo_unico;
DELETE FROM decision_adaptativa WHERE tipo = 'Refuerzo';
ALTER TABLE decision_adaptativa DROP CONSTRAINT decision_variante_completa;
ALTER TABLE decision_adaptativa ADD CONSTRAINT decision_variante_completa CHECK (
    (tipo = 'Variante' AND posicion_id IS NOT NULL AND variante_elegida_id IS NOT NULL AND sesion_destino_id IS NOT NULL)
    OR (tipo = 'Misión' AND posicion_id IS NULL AND variante_elegida_id IS NULL));
ALTER TABLE decision_adaptativa DROP CONSTRAINT decision_adaptativa_tipo_check;
ALTER TABLE decision_adaptativa ADD CONSTRAINT decision_adaptativa_tipo_check CHECK (tipo IN ('Misión', 'Variante'));

DROP INDEX IF EXISTS intento_refuerzo_unico;
DELETE FROM intento WHERE tipo_parada = 'Refuerzo';
ALTER TABLE intento DROP CONSTRAINT intento_parada_coherente;
ALTER TABLE intento DROP COLUMN orden_refuerzo, DROP COLUMN tipo_parada;
ALTER TABLE intento ALTER COLUMN posicion_id SET NOT NULL;

DELETE FROM opcion WHERE pregunta_id IN (SELECT id FROM pregunta WHERE formato = 'Examen');
DELETE FROM vinculo_recurso WHERE pregunta_id IN (SELECT id FROM pregunta WHERE formato = 'Examen');
DELETE FROM variante WHERE pregunta_id IN (SELECT id FROM pregunta WHERE formato = 'Examen');
DELETE FROM pregunta WHERE formato = 'Examen';
ALTER TABLE pregunta DROP CONSTRAINT pregunta_examen_sin_nodo;
ALTER TABLE pregunta ALTER COLUMN nodo_id SET NOT NULL;
ALTER TABLE pregunta DROP CONSTRAINT pregunta_formato_check;
ALTER TABLE pregunta ADD CONSTRAINT pregunta_formato_check CHECK (formato = 'SBA');
