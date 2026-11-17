-- Deshace la migración 2, en orden inverso (primero las tablas que apuntan a otras).
DROP TABLE IF EXISTS validacion;
DROP TABLE IF EXISTS posicion_variante;
DROP TABLE IF EXISTS posicion;
DROP TABLE IF EXISTS mision;
DROP TABLE IF EXISTS vinculo_recurso;
DROP TABLE IF EXISTS regla_dato;
DROP TABLE IF EXISTS variante_dato;
DROP TABLE IF EXISTS variante;
DROP TABLE IF EXISTS opcion;
DROP TABLE IF EXISTS pregunta;
DROP TABLE IF EXISTS recurso;
DROP TABLE IF EXISTS nodo;
DROP TABLE IF EXISTS evento;
DROP TABLE IF EXISTS caso_etiqueta;
DROP TABLE IF EXISTS caso;
