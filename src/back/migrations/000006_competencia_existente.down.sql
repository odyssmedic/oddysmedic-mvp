-- Deshace la migración 6: quita los dos disparadores y sus funciones.
DROP TRIGGER IF EXISTS recurso_competencia_con_estado ON recurso;
DROP FUNCTION IF EXISTS proteger_competencia_con_estado();
DROP TRIGGER IF EXISTS estado_competencia_codigo_existe ON estado_competencia;
DROP FUNCTION IF EXISTS exigir_competencia_existente();
