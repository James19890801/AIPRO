-- name: CreateWorkflow :one
INSERT INTO workflow (
    workspace_id, slug, title, description, status, current_draft_yaml, created_by
) VALUES (
    @workspace_id, @slug, @title, sqlc.narg('description'),
    COALESCE(sqlc.narg('status')::text, 'draft'),
    COALESCE(sqlc.narg('current_draft_yaml')::text, ''),
    @created_by
)
RETURNING *;

-- name: ListWorkflows :many
SELECT * FROM workflow
WHERE workspace_id = @workspace_id
  AND (
    sqlc.narg('include_archived')::boolean IS TRUE
    OR status <> 'archived'
  )
ORDER BY updated_at DESC, id;

-- name: GetWorkflow :one
SELECT * FROM workflow
WHERE id = @id;

-- name: GetWorkflowInWorkspace :one
SELECT * FROM workflow
WHERE id = @id
  AND workspace_id = @workspace_id;

-- name: LockWorkflowInWorkspace :one
SELECT * FROM workflow
WHERE id = @id
  AND workspace_id = @workspace_id
FOR UPDATE;

-- name: UpdateWorkflowDraft :one
UPDATE workflow
SET title = COALESCE(sqlc.narg('title')::text, title),
    description = CASE
        WHEN sqlc.narg('clear_description')::boolean IS TRUE THEN NULL
        ELSE COALESCE(sqlc.narg('description')::text, description)
    END,
    current_draft_yaml = COALESCE(sqlc.narg('current_draft_yaml')::text, current_draft_yaml),
    updated_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND status <> 'archived'
RETURNING *;

-- name: SetWorkflowPublished :one
UPDATE workflow
SET status = 'published',
    updated_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND status <> 'archived'
RETURNING *;

-- name: ArchiveWorkflow :one
UPDATE workflow
SET status = 'archived',
    archived_at = now(),
    updated_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND status <> 'archived'
RETURNING *;

-- name: DeleteWorkflow :exec
DELETE FROM workflow
WHERE id = @id
  AND workspace_id = @workspace_id;

-- name: CreateWorkflowVersion :one
INSERT INTO workflow_version (
    workspace_id, workflow_id, version, status, definition_yaml,
    compiled_definition, compiler_version, node_count, created_by, published_at
) VALUES (
    @workspace_id, @workflow_id, @version,
    COALESCE(sqlc.narg('status')::text, 'published'),
    @definition_yaml, @compiled_definition, @compiler_version, @node_count,
    @created_by, sqlc.narg('published_at')
)
RETURNING *;

-- name: NextWorkflowVersion :one
SELECT COALESCE(MAX(version), 0)::integer + 1
FROM workflow_version
WHERE workflow_id = @workflow_id;

-- name: ListWorkflowVersions :many
SELECT * FROM workflow_version
WHERE workflow_id = @workflow_id
  AND workspace_id = @workspace_id
ORDER BY version DESC;

-- name: GetWorkflowVersion :one
SELECT * FROM workflow_version
WHERE id = @id;

-- name: GetWorkflowVersionInWorkspace :one
SELECT * FROM workflow_version
WHERE id = @id
  AND workspace_id = @workspace_id;

-- name: GetLatestPublishedWorkflowVersion :one
SELECT * FROM workflow_version
WHERE workflow_id = @workflow_id
  AND workspace_id = @workspace_id
  AND status = 'published'
ORDER BY version DESC
LIMIT 1;

-- name: DeleteWorkflowVersions :exec
DELETE FROM workflow_version
WHERE workflow_id = @workflow_id
  AND workspace_id = @workspace_id;

-- name: CreateWorkflowRun :one
INSERT INTO workflow_run (
    workspace_id, workflow_id, workflow_version_id, root_issue_id, status,
    definition_snapshot, created_by, started_at
) VALUES (
    @workspace_id, @workflow_id, @workflow_version_id, @root_issue_id,
    COALESCE(sqlc.narg('status')::text, 'pending'),
    @definition_snapshot, @created_by, sqlc.narg('started_at')
)
RETURNING *;

-- name: GetWorkflowRun :one
SELECT * FROM workflow_run
WHERE id = @id;

-- name: GetWorkflowRunInWorkspace :one
SELECT * FROM workflow_run
WHERE id = @id
  AND workspace_id = @workspace_id;

-- name: GetActiveWorkflowRunForRootIssue :one
SELECT * FROM workflow_run
WHERE root_issue_id = @root_issue_id
  AND workspace_id = @workspace_id
  AND status IN ('pending', 'running', 'paused')
ORDER BY created_at DESC
LIMIT 1;

-- name: LockWorkflowRun :one
SELECT * FROM workflow_run
WHERE id = @id
FOR UPDATE;

-- name: UpdateWorkflowRunStatus :one
UPDATE workflow_run
SET status = @status,
    failure_reason = CASE
        WHEN sqlc.narg('clear_failure_reason')::boolean IS TRUE THEN NULL
        ELSE COALESCE(sqlc.narg('failure_reason')::text, failure_reason)
    END,
    started_at = COALESCE(sqlc.narg('started_at')::timestamptz, started_at),
    completed_at = COALESCE(sqlc.narg('completed_at')::timestamptz, completed_at),
    updated_at = now()
WHERE id = @id
  AND status = ANY(@expected_statuses::text[])
RETURNING *;

-- name: ListWorkflowRunsForReconciliation :many
SELECT * FROM workflow_run
WHERE status IN ('pending', 'running', 'paused')
  AND updated_at < @updated_before
ORDER BY updated_at, id
LIMIT @row_limit;

-- name: DeleteWorkflowRuns :exec
DELETE FROM workflow_run
WHERE workflow_id = @workflow_id
  AND workspace_id = @workspace_id;

-- name: CountActiveWorkflowRunsForWorkflow :one
SELECT COUNT(*)
FROM workflow_run
WHERE workflow_id = @workflow_id
  AND workspace_id = @workspace_id
  AND status IN ('pending', 'running', 'paused');

-- name: CreateWorkflowNodeRun :one
INSERT INTO workflow_node_run (
    workspace_id, workflow_run_id, node_key, issue_id, status, stage,
    assignee_type, assignee_id, attempt, max_attempts
) VALUES (
    @workspace_id, @workflow_run_id, @node_key, @issue_id,
    COALESCE(sqlc.narg('status')::text, 'backlog'),
    @stage, @assignee_type, @assignee_id,
    COALESCE(sqlc.narg('attempt')::integer, 0),
    COALESCE(sqlc.narg('max_attempts')::integer, 1)
)
RETURNING *;

-- name: ListWorkflowNodeRuns :many
SELECT * FROM workflow_node_run
WHERE workflow_run_id = @workflow_run_id
ORDER BY stage, node_key;

-- name: GetWorkflowNodeRun :one
SELECT * FROM workflow_node_run
WHERE id = @id;

-- name: GetWorkflowNodeRunByIssue :one
SELECT * FROM workflow_node_run
WHERE issue_id = @issue_id;

-- name: LockWorkflowNodeRun :one
SELECT * FROM workflow_node_run
WHERE id = @id
FOR UPDATE;

-- name: UpdateWorkflowNodeRunStatus :one
UPDATE workflow_node_run
SET status = @status,
    attempt = COALESCE(sqlc.narg('attempt')::integer, attempt),
    last_error = CASE
        WHEN sqlc.narg('clear_last_error')::boolean IS TRUE THEN NULL
        ELSE COALESCE(sqlc.narg('last_error')::text, last_error)
    END,
    started_at = COALESCE(sqlc.narg('started_at')::timestamptz, started_at),
    completed_at = COALESCE(sqlc.narg('completed_at')::timestamptz, completed_at),
    updated_at = now()
WHERE id = @id
  AND status = ANY(@expected_statuses::text[])
RETURNING *;

-- name: UpdateWorkflowNodeRunAssignee :one
UPDATE workflow_node_run
SET assignee_type = @assignee_type,
    assignee_id = @assignee_id,
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: DeleteWorkflowNodeRuns :exec
DELETE FROM workflow_node_run
WHERE workflow_run_id = @workflow_run_id;
