-- Read a single consistent snapshot without changing the learner's interaction.
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout = '5s';
WITH selected_student AS (
 SELECT st.id FROM students st LEFT JOIN accounts ac ON ac.student_id=st.id
 WHERE (NULLIF(:'student_id','')::uuid=st.id)
    OR (:'email'<>'' AND ac.email=lower(:'email'))
    OR (EXISTS(SELECT 1 FROM sessions s WHERE s.id=NULLIF(:'session_id','')::uuid AND s.student_id=st.id))
), selected_session AS (
 SELECT s.* FROM sessions s JOIN selected_student st ON st.id=s.student_id
 WHERE (:'session_id'='' OR s.id=NULLIF(:'session_id','')::uuid)
 ORDER BY (s.status='active') DESC,s.created_at DESC,s.id DESC LIMIT 1
)
SELECT jsonb_build_object(
 'student_id', st.id,
 'total_exp', (SELECT COALESCE(sum(amount),0) FROM exp_movements WHERE student_id=st.id),
 'session', (SELECT jsonb_build_object(
  'id',s.id,'route_id',s.route_id,'topic_id',s.topic_id,'status',s.status,
  'created_at',s.created_at,'current_case_id',s.active_case_id,'current_question_id',s.current_question_id,
  'answered',(SELECT count(*) FROM attempts WHERE session_id=s.id),
  'correct',(SELECT count(*) FROM attempts WHERE session_id=s.id AND correct),
  'total_questions',s.case_count*s.questions_per_case,'exp',s.exp,
  'persisted_exp',(SELECT COALESCE(sum(amount),0) FROM exp_movements WHERE session_id=s.id),
  'presentations',(SELECT count(*) FROM question_presentations WHERE session_id=s.id),
  'decisions',(SELECT count(*) FROM decisions WHERE session_id=s.id),
  'idempotency_records',(SELECT count(*) FROM idempotency WHERE session_id=s.id),
  'last_answer_at',(SELECT max(answered_at) FROM attempts WHERE session_id=s.id),
  'current_question_presented_at',(SELECT presented_at FROM question_presentations WHERE session_id=s.id AND question_id=s.current_question_id),
  'cases',COALESCE((SELECT jsonb_agg(jsonb_build_object('case_id',case_id,'version',version,'content_kind',snapshot->'editorial_metadata'->>'content_kind') ORDER BY case_id) FROM session_content WHERE session_id=s.id),'[]'::jsonb)
 ) FROM selected_session s),
 'competencies',COALESCE((SELECT jsonb_agg(jsonb_build_object(
  'competency',m.competency,'answers',m.answers,'mastery',CASE WHEN m.answers>0 THEN round((100*m.alpha/(m.alpha+m.beta))::numeric,2) ELSE NULL END,'difficulty',m.difficulty
 ) ORDER BY m.competency) FROM mastery m JOIN selected_session s ON s.topic_id=m.topic_id WHERE m.student_id=st.id),'[]'::jsonb),
 'recent_attempts',COALESCE((SELECT jsonb_agg(jsonb_build_object(
  'question_id',a.question_id,'option_id',a.option_id,'correct',a.correct,'competency',a.competency,
  'difficulty',a.difficulty,'answered_at',a.answered_at,'duration_ms',a.duration_ms
 ) ORDER BY a.answered_at DESC,a.id DESC) FROM (
  SELECT a.* FROM attempts a JOIN selected_session s ON s.id=a.session_id ORDER BY a.answered_at DESC,a.id DESC LIMIT 10
 ) a),'[]'::jsonb)
) FROM selected_student st;
COMMIT;
