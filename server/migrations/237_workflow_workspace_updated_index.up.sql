CREATE INDEX CONCURRENTLY workflow_workspace_updated_idx
    ON workflow (workspace_id, updated_at DESC);
