DROP INDEX IF EXISTS estudiante_correo_unico;
ALTER TABLE estudiante
    DROP COLUMN IF EXISTS correo,
    DROP COLUMN IF EXISTS nombre;
