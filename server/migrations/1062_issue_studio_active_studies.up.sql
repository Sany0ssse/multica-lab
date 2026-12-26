-- Limit the restart/reconciliation scan to studies waiting on the worker.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_issue_studio_active_studies
    ON issue_studio (issue_id)
    WHERE data #>> '{research,flow,status}' = 'running'
       OR (data #>> '{research,flow,status}' = 'waiting_decision'
           AND data #>> '{research,status}' = 'verify');
