-- Explicit local demonstration only. Never included in migrations or application startup.
-- psql -v content_url='postgres://.../content' -v learning_url='postgres://.../learning' -f scripts/sql/stakeholder_demo.sql
-- Accounts: nuevo, diagnostico, mejora @demo.odyss.test; password Odyss-Demo-2026!
\set ON_ERROR_STOP on
\connect :content_url
SELECT COALESCE(jsonb_agg(jsonb_build_object('snapshot',v.snapshot,'discipline_id',sp.discipline_id,'specialty_id',sp.id,'topic_id',t.id,'name',t.name) ORDER BY c.id),'[]'::jsonb)::text AS demo_bank
FROM cases c JOIN case_versions v ON v.case_id=c.id AND v.version=c.version
JOIN topics t ON t.id=c.topic_id JOIN specialties sp ON sp.id=t.specialty_id
WHERE c.status='published' AND c.editorial_metadata->>'content_kind'='clinical_demo'
\gset
\connect :learning_url
BEGIN;
CREATE TEMP TABLE demo_cases ON COMMIT DROP AS SELECT value AS item FROM jsonb_array_elements(:'demo_bank'::jsonb);
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM demo_cases) THEN RAISE EXCEPTION 'No published project cases available'; END IF; END $$;
CREATE TEMP TABLE demo_users(id uuid, email text, name text, rounds int) ON COMMIT DROP;
INSERT INTO demo_users VALUES
 ('d0000000-0000-4000-8000-000000000001','nuevo@demo.odyss.test','Demo · Desde cero',0),
 ('d0000000-0000-4000-8000-000000000002','diagnostico@demo.odyss.test','Demo · Refuerzo de diagnóstico',2),
 ('d0000000-0000-4000-8000-000000000003','mejora@demo.odyss.test','Demo · Mejora progresiva',4);
DO $$ BEGIN IF EXISTS(SELECT 1 FROM students s JOIN demo_users u ON s.id=u.id WHERE s.data_origin<>'stakeholder_demo') OR EXISTS(SELECT 1 FROM accounts a JOIN demo_users u ON a.email=u.email WHERE a.student_id<>u.id) THEN RAISE EXCEPTION 'Demo identities conflict with existing accounts'; END IF; END $$;
INSERT INTO students(id,name,stage,university,career,training_goal,entry_mode,data_origin)
SELECT id,name,'intern','Universidad de demostración','Medicina','Demostración con historial simulado','explore','stakeholder_demo' FROM demo_users ON CONFLICT DO NOTHING;
INSERT INTO accounts(student_id,email,password_hash)
SELECT id,email,'$argon2id$v=19$m=65536,t=3,p=4$b2R5c3MtZGVtby1sb2NhbA$gsvLfcNnUlphkfMOx1HVftn0QoKjuv6Ee09pSX6DDZo' FROM demo_users ON CONFLICT(student_id) DO UPDATE SET password_hash=EXCLUDED.password_hash;
INSERT INTO enrollments(student_id,discipline_id,specialty_ids)
SELECT u.id,(c.item->>'discipline_id')::uuid,jsonb_agg(DISTINCT c.item->'specialty_id') FROM demo_users u CROSS JOIN demo_cases c GROUP BY u.id,c.item->>'discipline_id' ON CONFLICT DO NOTHING;
INSERT INTO routes(id,student_id,name,discipline_id,specialty_id,topic_id,mode,initial_difficulty)
SELECT DISTINCT md5(u.id::text||(c.item->>'topic_id'))::uuid,u.id,'Demo · '||(c.item->>'name'),(c.item->>'discipline_id')::uuid,(c.item->>'specialty_id')::uuid,(c.item->>'topic_id')::uuid,'from_zero','basic'
FROM demo_users u CROSS JOIN demo_cases c ON CONFLICT DO NOTHING;
CREATE TEMP TABLE demo_sessions ON COMMIT DROP AS
SELECT md5(u.id::text||(c.item->'snapshot'->>'id')||r.n)::uuid AS id,u.id AS student_id,u.email,r.n AS round,
 md5(u.id::text||(c.item->>'topic_id'))::uuid AS route_id,(c.item->>'topic_id')::uuid AS topic_id,
 c.item->'snapshot' AS snapshot,
 now()-interval '30 days'+r.n*interval '3 days'+row_number() OVER(ORDER BY u.id,r.n,c.item->'snapshot'->>'id')*interval '10 minutes' AS started
FROM demo_users u CROSS JOIN demo_cases c CROSS JOIN LATERAL generate_series(1,u.rounds) r(n);
INSERT INTO sessions(id,route_id,student_id,topic_id,case_count,questions_per_case,status,exp,config,profiles,exposure,used_case_ids,presented_at,created_at,history)
SELECT id,route_id,student_id,topic_id,1,jsonb_array_length(snapshot->'questions'),'completed',0,
 '{"version":"rules-v1","recommendation_mode":"hybrid_lstm","neural_weight":0.25,"gap_weight":0.6,"coverage_weight":0.25,"exploration_weight":0.15,"window":5,"up":0.8,"down":0.4,"correct_exp":10,"complete_exp":20}'::jsonb,
 '{}'::jsonb,'{}'::jsonb,jsonb_build_array(snapshot->>'id'),started,started,'[]'::jsonb FROM demo_sessions ON CONFLICT DO NOTHING;
INSERT INTO session_content(session_id,case_id,version,snapshot)
SELECT id,(snapshot->>'id')::uuid,(snapshot->>'version')::int,snapshot FROM demo_sessions ON CONFLICT DO NOTHING;
INSERT INTO attempts(id,session_id,student_id,topic_id,case_id,question_id,option_id,correct,competency,difficulty,presented_at,answered_at,duration_ms)
SELECT md5(s.id::text||(q.value->>'id'))::uuid,s.id,s.student_id,s.topic_id,(s.snapshot->>'id')::uuid,(q.value->>'id')::uuid,
 CASE WHEN q.value->>'competency'='diagnosis' AND (s.email='diagnostico@demo.odyss.test' OR s.round<=2)
 THEN (SELECT o->>'id' FROM jsonb_array_elements(q.value->'options') o WHERE o->>'id'<>q.value->>'correct_option_id' LIMIT 1)
 ELSE q.value->>'correct_option_id' END,
 NOT(q.value->>'competency'='diagnosis' AND (s.email='diagnostico@demo.odyss.test' OR s.round<=2)),q.value->>'competency',q.value->>'difficulty',
 s.started+q.ordinality*interval '50 seconds',s.started+q.ordinality*interval '50 seconds'+interval '35 seconds',35000
FROM demo_sessions s CROSS JOIN LATERAL jsonb_array_elements(s.snapshot->'questions') WITH ORDINALITY q(value,ordinality) ON CONFLICT DO NOTHING;
INSERT INTO exp_movements(id,student_id,session_id,source_key,amount,created_at)
SELECT md5('answer:'||a.id)::uuid,a.student_id,a.session_id,'answer:'||a.session_id||':'||a.question_id,10,a.answered_at FROM attempts a JOIN demo_sessions d ON d.id=a.session_id WHERE a.correct ON CONFLICT DO NOTHING;
INSERT INTO exp_movements(id,student_id,session_id,source_key,amount,created_at)
SELECT md5('complete:'||id)::uuid,student_id,id,'complete:'||id,20,started+interval '9 minutes' FROM demo_sessions ON CONFLICT DO NOTHING;
UPDATE sessions s SET exp=(SELECT COALESCE(sum(amount),0) FROM exp_movements e WHERE e.session_id=s.id) WHERE s.id IN(SELECT id FROM demo_sessions);
-- Replay the same beta updates and five-answer difficulty windows as Go.
DO $$ DECLARE u record; a record; m record; lvl int; cfg jsonb;
BEGIN
 FOR u IN SELECT id FROM demo_users WHERE rounds>0 LOOP
  DELETE FROM mastery WHERE student_id=u.id;
  FOR a IN SELECT * FROM attempts WHERE student_id=u.id ORDER BY answered_at,id LOOP
   INSERT INTO mastery(student_id,topic_id,competency,alpha,beta,answers,difficulty,window_answers,window_correct) VALUES(u.id,a.topic_id,a.competency,1,1,0,'basic',0,0) ON CONFLICT DO NOTHING;
   SELECT * INTO m FROM mastery WHERE student_id=u.id AND topic_id=a.topic_id AND competency=a.competency;
   m.alpha:=m.alpha+CASE WHEN a.correct THEN 1 ELSE 0 END;m.beta:=m.beta+CASE WHEN a.correct THEN 0 ELSE 1 END;m.answers:=m.answers+1;m.window_answers:=m.window_answers+1;m.window_correct:=m.window_correct+CASE WHEN a.correct THEN 1 ELSE 0 END;
   IF m.window_answers>=5 THEN
    lvl:=array_position(ARRAY['basic','intermediate','advanced'],m.difficulty);
    IF m.window_correct::float/m.window_answers>=0.8 THEN lvl:=least(3,lvl+1);ELSIF m.window_correct::float/m.window_answers<=0.4 THEN lvl:=greatest(1,lvl-1);END IF;
    m.difficulty:=(ARRAY['basic','intermediate','advanced'])[lvl];m.window_answers:=0;m.window_correct:=0;
   END IF;
   UPDATE mastery SET alpha=m.alpha,beta=m.beta,answers=m.answers,difficulty=m.difficulty,window_answers=m.window_answers,window_correct=m.window_correct WHERE student_id=u.id AND topic_id=a.topic_id AND competency=a.competency;
   SELECT jsonb_object_agg(comp,COALESCE((SELECT jsonb_build_object('alpha',x.alpha,'beta',x.beta,'answers',x.answers,'difficulty',x.difficulty,'window_answers',x.window_answers,'window_correct',x.window_correct) FROM mastery x WHERE x.student_id=u.id AND x.topic_id=a.topic_id AND x.competency=comp),'{"alpha":1,"beta":1,"answers":0,"difficulty":"basic","window_answers":0,"window_correct":0}'::jsonb)) INTO cfg FROM unnest(ARRAY['initial_assessment','diagnosis','tests_reasoning','treatment_dosing','safety_adverse_effects']) comp;
   UPDATE sessions SET profiles=cfg WHERE id=a.session_id AND id IN(SELECT id FROM demo_sessions);
  END LOOP;
 END LOOP;
END $$;
COMMIT;
SELECT email,name FROM accounts JOIN students ON students.id=accounts.student_id WHERE data_origin='stakeholder_demo' ORDER BY email;
