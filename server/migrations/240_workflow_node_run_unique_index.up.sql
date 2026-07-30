CREATE UNIQUE INDEX CONCURRENTLY workflow_node_run_unique_idx
    ON workflow_node_run (workflow_run_id, node_key);
