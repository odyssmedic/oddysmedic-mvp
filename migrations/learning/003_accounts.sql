CREATE TABLE accounts (
 student_id uuid PRIMARY KEY REFERENCES students(id),
 email text NOT NULL UNIQUE CHECK (email=lower(email)),
 password_hash text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE auth_sessions (
 token_hash text PRIMARY KEY,
 student_id uuid NOT NULL REFERENCES accounts(student_id),
 csrf_hash text NOT NULL,
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX auth_sessions_student ON auth_sessions(student_id);
CREATE INDEX auth_sessions_expiry ON auth_sessions(expires_at);
CREATE TABLE password_resets (
 token_hash text PRIMARY KEY,
 student_id uuid NOT NULL REFERENCES accounts(student_id),
 expires_at timestamptz NOT NULL,
 used_at timestamptz
);
CREATE INDEX password_resets_student ON password_resets(student_id);
CREATE TABLE auth_rate_limits (
 bucket text PRIMARY KEY,
 attempts integer NOT NULL,
 expires_at timestamptz NOT NULL
);
CREATE TABLE mail_outbox (
 id uuid PRIMARY KEY,
 recipient text NOT NULL,
 body text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 sent_at timestamptz,
 attempts integer NOT NULL DEFAULT 0,
 next_attempt_at timestamptz NOT NULL DEFAULT now()
);
