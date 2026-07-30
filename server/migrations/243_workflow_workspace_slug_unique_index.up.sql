CREATE UNIQUE INDEX CONCURRENTLY workflow_workspace_slug_unique_idx
    ON workflow (workspace_id, slug);
