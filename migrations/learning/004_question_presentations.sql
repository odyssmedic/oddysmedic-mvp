-- El momento de mostrar una pregunta es un hecho distinto de seleccionarla.
CREATE TABLE question_presentations (
 session_id uuid NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
 question_id uuid NOT NULL,
 presented_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(session_id,question_id)
);
