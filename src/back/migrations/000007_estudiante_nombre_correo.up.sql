-- Tarea 2: el estudiante puede tener nombre y correo.
--
-- Hoy solo los llenan los perfiles de la demo (Bruno y «Alumno nuevo»); los alumnos anónimos que
-- crea POST /api/estudiantes quedan con ambos en NULL. La Tarea 4 (inicio de sesión con Supabase)
-- los usará para los alumnos reales. Por eso son NULL-ables.
ALTER TABLE estudiante
    ADD COLUMN nombre text,
    ADD COLUMN correo text;

-- Un correo identifica a un solo estudiante (sin distinguir mayúsculas). Los NULL no cuentan.
CREATE UNIQUE INDEX estudiante_correo_unico ON estudiante (lower(correo)) WHERE correo IS NOT NULL;
