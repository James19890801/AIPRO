CREATE INDEX CONCURRENTLY workflow_node_run_run_status_idx
    ON workflow_node_run (workflow_run_id, status, stage);
