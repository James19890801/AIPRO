CREATE UNIQUE INDEX CONCURRENTLY workflow_run_active_root_unique_idx
    ON workflow_run (root_issue_id)
    WHERE status IN ('pending', 'running', 'paused');
