CREATE INDEX CONCURRENTLY workflow_run_workspace_updated_idx
    ON workflow_run (workspace_id, status, updated_at DESC);
