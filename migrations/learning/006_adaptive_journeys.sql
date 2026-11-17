ALTER TABLE students ADD COLUMN university text NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN career text NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN training_goal text NOT NULL DEFAULT '';
ALTER TABLE students ADD COLUMN entry_mode text NOT NULL DEFAULT 'explore';
ALTER TABLE students ADD COLUMN data_origin text NOT NULL DEFAULT 'real' CHECK(data_origin IN ('real','stakeholder_demo'));
CREATE TABLE enrollments (
 student_id uuid NOT NULL REFERENCES students(id),
 discipline_id uuid NOT NULL,
 specialty_ids jsonb NOT NULL DEFAULT '[]',
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(student_id,discipline_id)
);
ALTER TABLE sessions ADD COLUMN plan jsonb;
CREATE TABLE session_proposals (
 id uuid PRIMARY KEY,
 student_id uuid NOT NULL REFERENCES students(id),
 payload jsonb NOT NULL,
 expires_at timestamptz NOT NULL DEFAULT now()+interval '30 minutes',
 session_id uuid REFERENCES sessions(id)
);
