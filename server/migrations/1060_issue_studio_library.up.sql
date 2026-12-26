CREATE INDEX CONCURRENTLY IF NOT EXISTS issue_studio_library_idx ON issue_studio(workspace_id,updated_at DESC) WHERE data @> '{"lessons":[{"approved":true}]}';
