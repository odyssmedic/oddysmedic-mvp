-- Deshace la migración 5: quita solo las reglas del motor.
DELETE FROM regla_adaptacion WHERE codigo IN ('MOT-0001', 'MOT-0002', 'MOT-0003');
