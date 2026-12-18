ALTER TABLE estudiante DROP COLUMN IF EXISTS tutorial_completado;
DELETE FROM regla_adaptacion WHERE clave_excel IN ('MOT-0004-v01', 'MOT-0005-v01');
