-- Migración 6: una competencia de estado_competencia tiene que existir en el banco.
--
-- Problema: estado_competencia.competencia_codigo guarda un CÓDIGO LÓGICO («COM-0003», decisión
-- D9), no el id de una revisión, para que una versión nueva de la competencia no borre lo que
-- el alumno aprendió. Pero un código lógico no puede ser clave foránea: en `recurso` el código
-- se repite (COM-0003 v01 y COM-0003 v02), así que `recurso.codigo` no es único y PostgreSQL
-- no permite apuntar a él con un FOREIGN KEY.
--
-- Solución: un disparador (trigger) que hace lo que haría la clave foránea. Antes de guardar
-- una fila de estado_competencia comprueba que exista algún recurso de tipo «Competencia» con
-- ese código; si no, rechaza la fila con el mismo error que un FOREIGN KEY (código 23503).
-- Un segundo disparador cubre el otro sentido: no deja borrar la última revisión de una
-- competencia mientras algún alumno tenga estado guardado para ella.

-- Igual que al crear un FOREIGN KEY, la migración falla si ya hay filas que no cumplirían la regla.
DO $$
DECLARE
    huerfanos text;
BEGIN
    SELECT string_agg(DISTINCT ec.competencia_codigo, ', ')
      INTO huerfanos
      FROM estado_competencia ec
     WHERE NOT EXISTS (SELECT 1 FROM recurso r WHERE r.tipo = 'Competencia' AND r.codigo = ec.competencia_codigo);
    IF huerfanos IS NOT NULL THEN
        RAISE EXCEPTION 'estado_competencia tiene competencias que no existen en el banco: %', huerfanos;
    END IF;
END
$$;

-- Antes de insertar o cambiar el código en estado_competencia: el código debe existir.
CREATE FUNCTION exigir_competencia_existente() RETURNS trigger AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM recurso WHERE tipo = 'Competencia' AND codigo = NEW.competencia_codigo) THEN
        RAISE EXCEPTION 'la competencia % no existe en el banco (ningún recurso de tipo Competencia tiene ese código)',
            NEW.competencia_codigo
            USING ERRCODE = 'foreign_key_violation', CONSTRAINT = 'estado_competencia_competencia_codigo_fkey';
    END IF;
    RETURN NEW;
END
$$ LANGUAGE plpgsql;

CREATE TRIGGER estado_competencia_codigo_existe
    BEFORE INSERT OR UPDATE OF competencia_codigo ON estado_competencia
    FOR EACH ROW EXECUTE FUNCTION exigir_competencia_existente();

-- Antes de borrar un recurso de tipo Competencia: no puede ser la última revisión de ese código
-- si hay alumnos con estado guardado.
CREATE FUNCTION proteger_competencia_con_estado() RETURNS trigger AS $$
BEGIN
    IF OLD.tipo = 'Competencia'
       AND EXISTS (SELECT 1 FROM estado_competencia WHERE competencia_codigo = OLD.codigo)
       AND NOT EXISTS (SELECT 1 FROM recurso WHERE tipo = 'Competencia' AND codigo = OLD.codigo AND id <> OLD.id) THEN
        RAISE EXCEPTION 'no se puede borrar la competencia %: hay alumnos con estado guardado para ella', OLD.codigo
            USING ERRCODE = 'foreign_key_violation', CONSTRAINT = 'estado_competencia_competencia_codigo_fkey';
    END IF;
    RETURN OLD;
END
$$ LANGUAGE plpgsql;

CREATE TRIGGER recurso_competencia_con_estado
    BEFORE DELETE ON recurso
    FOR EACH ROW EXECUTE FUNCTION proteger_competencia_con_estado();
