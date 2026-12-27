-- The output is identical for equal databases. COLLATE "C" keeps the order independent of the database locale.
-- Parentheses are left out, because PostgreSQL regroups AND conditions when a dump is restored.
SELECT table_name, (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM %I.%I', table_schema, table_name), false, true, '')))[1]::text AS row_count
FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name COLLATE "C";
SELECT conrelid::regclass::text COLLATE "C" AS table_name, conname, translate(pg_get_constraintdef(oid), '()', '') AS definition FROM pg_constraint WHERE connamespace = 'public'::regnamespace ORDER BY 1, 2;
SELECT indexname, indexdef FROM pg_indexes WHERE schemaname = 'public' ORDER BY 1;
SELECT max(version_id) AS migration FROM goose_db_version WHERE is_applied;
