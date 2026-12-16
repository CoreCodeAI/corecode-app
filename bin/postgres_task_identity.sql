-- Run with psql -X in autocommit mode before rolling out new writers.
\set ON_ERROR_STOP on
SET lock_timeout = '5s';
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS upstream_identity char(64);
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS idx_tasks_upstream_identity
    ON tasks (upstream_identity) WHERE upstream_identity IS NOT NULL;
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_index WHERE indrelid = 'tasks'::regclass
                   AND indexrelid = 'idx_tasks_upstream_identity'::regclass AND indisvalid AND indisunique) THEN
        RAISE EXCEPTION 'Inspect and rebuild idx_tasks_upstream_identity before rollout';
    END IF;
END $$;
