package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowMigrationsDefineApplicationOwnedRelations(t *testing.T) {
	up := readWorkflowFile(t, "236_workflow_tables.up.sql")

	for _, table := range []string{
		"workflow",
		"workflow_version",
		"workflow_run",
		"workflow_node_run",
	} {
		if !strings.Contains(up, "CREATE TABLE "+table+" ") {
			t.Errorf("workflow migration does not create %s", table)
		}
	}

	if strings.Contains(strings.ToUpper(up), "REFERENCES ") {
		t.Fatal("workflow tables must not use database foreign keys")
	}

	for _, status := range []string{
		"'draft'", "'published'", "'archived'",
		"'pending'", "'running'", "'paused'", "'succeeded'", "'cancelled'",
		"'backlog'", "'ready'", "'failed'",
	} {
		if !strings.Contains(up, status) {
			t.Errorf("workflow migration does not constrain status %s", status)
		}
	}
}

func TestWorkflowIndexesUseOneConcurrentMigrationEach(t *testing.T) {
	files := []string{
		"237_workflow_workspace_updated_index.up.sql",
		"238_workflow_version_unique_index.up.sql",
		"239_workflow_run_active_root_unique_index.up.sql",
		"240_workflow_node_run_unique_index.up.sql",
		"241_workflow_run_workspace_updated_index.up.sql",
		"242_workflow_node_run_run_status_index.up.sql",
		"243_workflow_workspace_slug_unique_index.up.sql",
	}

	for _, name := range files {
		sql := strings.ToUpper(readWorkflowFile(t, name))
		if got := strings.Count(sql, "CREATE "); got != 1 {
			t.Errorf("%s has %d CREATE statements, want 1", name, got)
		}
		if !strings.Contains(sql, " INDEX CONCURRENTLY ") {
			t.Errorf("%s must create its index concurrently", name)
		}
	}

	slugIndex := strings.ToUpper(readWorkflowFile(t, "243_workflow_workspace_slug_unique_index.up.sql"))
	if !strings.Contains(slugIndex, "CREATE UNIQUE INDEX CONCURRENTLY") {
		t.Fatal("workflow workspace slug index must be unique")
	}
}

func TestWorkflowQueriesCoverTemplateVersionAndRunLifecycle(t *testing.T) {
	contents, err := os.ReadFile(filepath.Join(realMigrationsDir(t), "..", "pkg", "db", "queries", "workflow.sql"))
	if err != nil {
		t.Fatalf("read workflow queries: %v", err)
	}
	sql := string(contents)

	for _, query := range []string{
		"CreateWorkflow",
		"ListWorkflows",
		"GetWorkflowInWorkspace",
		"UpdateWorkflowDraft",
		"CreateWorkflowVersion",
		"ListWorkflowVersions",
		"CreateWorkflowRun",
		"LockWorkflowRun",
		"CreateWorkflowNodeRun",
		"UpdateWorkflowNodeRunStatus",
		"ListWorkflowRunsForReconciliation",
	} {
		if !strings.Contains(sql, "-- name: "+query+" ") {
			t.Errorf("workflow.sql does not define %s", query)
		}
	}
}

func readWorkflowFile(t *testing.T, name string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(realMigrationsDir(t), name))
	if err != nil {
		t.Fatalf("read workflow migration %s: %v", name, err)
	}
	return string(contents)
}
