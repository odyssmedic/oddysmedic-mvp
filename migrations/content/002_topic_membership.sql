-- Curriculum topics reuse published cases without copying patients or history.
CREATE TABLE topic_cases (
 topic_id uuid NOT NULL REFERENCES topics(id),
 case_id uuid NOT NULL REFERENCES cases(id),
 PRIMARY KEY(topic_id,case_id)
);
CREATE INDEX topic_cases_case ON topic_cases(case_id);
