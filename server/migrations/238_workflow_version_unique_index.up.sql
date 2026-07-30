CREATE UNIQUE INDEX CONCURRENTLY workflow_version_unique_idx
    ON workflow_version (workflow_id, version);
