CREATE INDEX CONCURRENTLY IF NOT EXISTS issue_studio_active_idx ON issue_studio(updated_at,issue_id) WHERE data->'pipeline'->>'stage' IN ('execute','review','rework','ci');
