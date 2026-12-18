-- Deshace la migración 3, en orden inverso.
DROP VIEW IF EXISTS evidencia;
DROP TABLE IF EXISTS feedback_sesion;
DROP TABLE IF EXISTS decision_adaptativa;
DROP TABLE IF EXISTS regla_adaptacion;
DROP TABLE IF EXISTS estado_competencia;
DROP TABLE IF EXISTS intento;
DROP TABLE IF EXISTS sesion;
DROP TABLE IF EXISTS estudiante;
