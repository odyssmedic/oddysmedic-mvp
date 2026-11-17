-- Mantener compatibilidad con las sesiones creadas antes de integrar la LSTM.
ALTER TABLE sessions ADD COLUMN history jsonb NOT NULL DEFAULT '[]';
CREATE INDEX sessions_student_created_idx ON sessions(student_id,created_at DESC);
