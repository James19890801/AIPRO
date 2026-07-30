package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/multica-ai/multica/server/internal/workflow"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestWorkflowServiceValidate(t *testing.T) {
	service := &WorkflowService{}

	result := service.Validate(validServiceWorkflowYAML("editor"))
	if workflow.HasErrors(result.Diagnostics) {
		t.Fatalf("Validate() diagnostics = %#v", result.Diagnostics)
	}
	if result.Compiled == nil || len(result.Compiled.Nodes) != 3 {
		t.Fatalf("Validate() compiled = %#v", result.Compiled)
	}

	invalid := service.Validate("kind: Workflow")
	if !workflow.HasErrors(invalid.Diagnostics) {
		t.Fatalf("Validate(invalid) diagnostics = %#v, want errors", invalid.Diagnostics)
	}
}

func TestWorkflowServiceLifecycle(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("integration test requires Postgres at DATABASE_URL")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to Postgres: %v", err)
	}
	defer pool.Close()

	fixture := createWorkflowServiceFixture(t, ctx, pool)
	defer fixture.cleanup(t, ctx, pool)

	service := NewWorkflowService(db.New(pool), pool)
	created, err := service.Create(ctx, CreateWorkflowParams{
		WorkspaceID:    fixture.workspaceID,
		Slug:           "content-release",
		Title:          "Content release",
		Description:    pgtype.Text{String: "Research through review", Valid: true},
		DefinitionYAML: validServiceWorkflowYAML(fixture.memberName),
		CreatedBy:      fixture.userID,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Status != "draft" || created.CurrentDraftYaml == "" {
		t.Fatalf("Create() workflow = %#v", created)
	}

	list, err := service.List(ctx, fixture.workspaceID, false)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("List() = %#v", list)
	}

	version, err := service.Publish(ctx, PublishWorkflowParams{
		WorkspaceID: fixture.workspaceID,
		WorkflowID:  created.ID,
		PublishedBy: fixture.userID,
	})
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if version.Version != 1 || version.Status != "published" || !version.PublishedAt.Valid {
		t.Fatalf("Publish() version = %#v", version)
	}

	var compiled workflow.CompiledWorkflow
	if err := json.Unmarshal(version.CompiledDefinition, &compiled); err != nil {
		t.Fatalf("unmarshal compiled definition: %v", err)
	}
	assigneeIDs := make(map[string]string, len(compiled.Nodes))
	for _, node := range compiled.Nodes {
		assigneeIDs[node.ID] = node.Assignee.ID
	}
	if assigneeIDs["research"] != uuidString(fixture.agentID) {
		t.Fatalf("agent assignee id = %q, want %q", assigneeIDs["research"], uuidString(fixture.agentID))
	}
	if assigneeIDs["draft"] != uuidString(fixture.squadID) {
		t.Fatalf("squad assignee id = %q, want %q", assigneeIDs["draft"], uuidString(fixture.squadID))
	}
	if assigneeIDs["review"] != uuidString(fixture.userID) {
		t.Fatalf("member assignee id = %q, want %q", assigneeIDs["review"], uuidString(fixture.userID))
	}

	updated, err := service.UpdateDraft(ctx, UpdateWorkflowDraftParams{
		WorkspaceID:    fixture.workspaceID,
		WorkflowID:     created.ID,
		Title:          pgtype.Text{String: "Content release v2", Valid: true},
		DefinitionYAML: pgtype.Text{String: validServiceWorkflowYAML(fixture.memberName), Valid: true},
	})
	if err != nil {
		t.Fatalf("UpdateDraft() error = %v", err)
	}
	if updated.Title != "Content release v2" {
		t.Fatalf("UpdateDraft() title = %q", updated.Title)
	}

	versions, err := service.ListVersions(ctx, fixture.workspaceID, created.ID)
	if err != nil {
		t.Fatalf("ListVersions() error = %v", err)
	}
	if len(versions) != 1 || versions[0].DefinitionYaml != version.DefinitionYaml {
		t.Fatalf("published version changed after draft update: %#v", versions)
	}

	cloned, err := service.CloneVersionAsDraft(ctx, CloneWorkflowVersionParams{
		WorkspaceID: fixture.workspaceID,
		WorkflowID:  created.ID,
		VersionID:   version.ID,
	})
	if err != nil {
		t.Fatalf("CloneVersionAsDraft() error = %v", err)
	}
	if cloned.CurrentDraftYaml != version.DefinitionYaml {
		t.Fatal("CloneVersionAsDraft() did not restore published source")
	}

	archived, err := service.Archive(ctx, fixture.workspaceID, created.ID)
	if err != nil {
		t.Fatalf("Archive() error = %v", err)
	}
	if archived.Status != "archived" || !archived.ArchivedAt.Valid {
		t.Fatalf("Archive() workflow = %#v", archived)
	}
	if _, err := service.UpdateDraft(ctx, UpdateWorkflowDraftParams{
		WorkspaceID: fixture.workspaceID,
		WorkflowID:  created.ID,
		Title:       pgtype.Text{String: "should fail", Valid: true},
	}); !errors.Is(err, ErrWorkflowNotFound) {
		t.Fatalf("UpdateDraft(archived) error = %v, want ErrWorkflowNotFound", err)
	}
}

func TestWorkflowServicePublishRejectsUnknownAssignee(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("integration test requires Postgres at DATABASE_URL")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to Postgres: %v", err)
	}
	defer pool.Close()

	fixture := createWorkflowServiceFixture(t, ctx, pool)
	defer fixture.cleanup(t, ctx, pool)

	service := NewWorkflowService(db.New(pool), pool)
	created, err := service.Create(ctx, CreateWorkflowParams{
		WorkspaceID:    fixture.workspaceID,
		Slug:           "missing-assignee",
		Title:          "Missing assignee",
		DefinitionYAML: validServiceWorkflowYAML("nobody-with-this-name"),
		CreatedBy:      fixture.userID,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	_, err = service.Publish(ctx, PublishWorkflowParams{
		WorkspaceID: fixture.workspaceID,
		WorkflowID:  created.ID,
		PublishedBy: fixture.userID,
	})
	if !errors.Is(err, ErrWorkflowAssigneeNotFound) {
		t.Fatalf("Publish() error = %v, want ErrWorkflowAssigneeNotFound", err)
	}
}

type workflowServiceFixture struct {
	workspaceID pgtype.UUID
	userID      pgtype.UUID
	runtimeID   pgtype.UUID
	agentID     pgtype.UUID
	squadID     pgtype.UUID
	memberName  string
}

func createWorkflowServiceFixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool) workflowServiceFixture {
	t.Helper()
	suffix := time.Now().UTC().UnixNano()
	fixture := workflowServiceFixture{
		memberName: fmt.Sprintf("Workflow Editor %d", suffix),
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO "user" (name, email, email_verified_at)
		VALUES ($1, $2, now())
		RETURNING id
	`, fixture.memberName, fmt.Sprintf("workflow-%d@example.test", suffix)).Scan(&fixture.userID); err != nil {
		t.Fatalf("create fixture user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO workspace (name, slug)
		VALUES ($1, $2)
		RETURNING id
	`, "Workflow Test", fmt.Sprintf("workflow-test-%d", suffix)).Scan(&fixture.workspaceID); err != nil {
		t.Fatalf("create fixture workspace: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO member (workspace_id, user_id, role)
		VALUES ($1, $2, 'owner')
	`, fixture.workspaceID, fixture.userID); err != nil {
		t.Fatalf("create fixture member: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agent_runtime (
			workspace_id, name, runtime_mode, provider, owner_id
		) VALUES ($1, 'Workflow Runtime', 'local', 'codex', $2)
		RETURNING id
	`, fixture.workspaceID, fixture.userID).Scan(&fixture.runtimeID); err != nil {
		t.Fatalf("create fixture runtime: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agent (
			workspace_id, name, runtime_mode, runtime_id, owner_id
		) VALUES ($1, 'research-agent', 'local', $2, $3)
		RETURNING id
	`, fixture.workspaceID, fixture.runtimeID, fixture.userID).Scan(&fixture.agentID); err != nil {
		t.Fatalf("create fixture agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO squad (workspace_id, name, leader_id, creator_id)
		VALUES ($1, 'writers', $2, $3)
		RETURNING id
	`, fixture.workspaceID, fixture.agentID, fixture.userID).Scan(&fixture.squadID); err != nil {
		t.Fatalf("create fixture squad: %v", err)
	}
	return fixture
}

func (f workflowServiceFixture) cleanup(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	for _, statement := range []string{
		`DELETE FROM workflow_node_run WHERE workspace_id = $1`,
		`DELETE FROM workflow_run WHERE workspace_id = $1`,
		`DELETE FROM workflow_version WHERE workspace_id = $1`,
		`DELETE FROM workflow WHERE workspace_id = $1`,
		`DELETE FROM squad WHERE workspace_id = $1`,
		`DELETE FROM agent WHERE workspace_id = $1`,
		`DELETE FROM agent_runtime WHERE workspace_id = $1`,
		`DELETE FROM workspace WHERE id = $1`,
	} {
		if _, err := pool.Exec(ctx, statement, f.workspaceID); err != nil {
			t.Errorf("cleanup %q: %v", statement, err)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM "user" WHERE id = $1`, f.userID); err != nil {
		t.Errorf("cleanup user: %v", err)
	}
}

func uuidString(value pgtype.UUID) string {
	return fmt.Sprintf(
		"%08x-%04x-%04x-%04x-%012x",
		value.Bytes[0:4],
		value.Bytes[4:6],
		value.Bytes[6:8],
		value.Bytes[8:10],
		value.Bytes[10:16],
	)
}

func validServiceWorkflowYAML(memberName string) string {
	return fmt.Sprintf(`
apiVersion: aipro.ai/v1alpha1
kind: Workflow
metadata:
  name: Content release
spec:
  nodes:
    - id: research
      title: Research
      assignee: {type: agent, ref: research-agent}
    - id: draft
      title: Draft
      needs: [research]
      assignee: {type: squad, ref: writers}
    - id: review
      title: Review
      needs: [draft]
      assignee: {type: member, ref: %q}
`, memberName)
}
