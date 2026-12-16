-- Run once with psql -X -f bin/postgres_open_tasks.sql on the app database
-- after the tasks table exists. Leave autocommit on for concurrent builds.
-- If a build was interrupted, inspect the named index and rebuild it with
-- REINDEX INDEX CONCURRENTLY before rerunning this file.
\set ON_ERROR_STOP on
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_tasks_open_id ON tasks (id)
    WHERE status NOT IN ('FAILURE', 'SUCCESS');
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_tasks_open_submit_time ON tasks (submit_time)
    WHERE status NOT IN ('FAILURE', 'SUCCESS');
DO $$
DECLARE
    idx text;
BEGIN
    FOREACH idx IN ARRAY ARRAY['idx_tasks_open_id', 'idx_tasks_open_submit_time'] LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_index
                       WHERE indrelid = 'tasks'::regclass AND indexrelid = to_regclass(idx) AND indisvalid) THEN
            RAISE EXCEPTION 'Missing or invalid task index %', idx;
        END IF;
    END LOOP;
END $$;
