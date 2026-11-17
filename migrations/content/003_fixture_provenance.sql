-- Classify only the known legacy fixtures; published snapshots stay immutable.
UPDATE cases
SET editorial_metadata = editorial_metadata || '{"content_kind":"software_fixture"}'::jsonb
WHERE id IN (
 '20000000-0000-4000-8000-000000000001', '20000000-0000-4000-8000-000000000002',
 '20000000-0000-4000-8000-000000000003', '20000000-0000-4000-8000-000000000004',
 '20000000-0000-4000-8000-000000000005', '20000000-0000-4000-8000-000000000006'
) AND source_key = 'DEMO-' || right(id::text, 3);
