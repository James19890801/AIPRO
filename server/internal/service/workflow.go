package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/util"
	workflowdsl "github.com/multica-ai/multica/server/internal/workflow"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

var (
	ErrWorkflowNotFound          = errors.New("workflow not found")
	ErrWorkflowActiveRuns        = errors.New("workflow has active runs")
	ErrWorkflowAssigneeNotFound  = errors.New("workflow assignee not found")
	ErrWorkflowAssigneeAmbiguous = errors.New("workflow assignee is ambiguous")
	ErrWorkflowSlugConflict      = errors.New("workflow slug already exists")
)

type WorkflowValidationError struct {
	Diagnostics []workflowdsl.Diagnostic
}

func (e *WorkflowValidationError) Error() string {
	return "workflow definition is invalid"
}

type WorkflowService struct {
	Queries   *db.Queries
	TxStarter TxStarter
}

func NewWorkflowService(q *db.Queries, tx TxStarter) *WorkflowService {
	return &WorkflowService{Queries: q, TxStarter: tx}
}

type WorkflowValidationResult struct {
	Compiled    *workflowdsl.CompiledWorkflow
	Diagnostics []workflowdsl.Diagnostic
}

type CreateWorkflowParams struct {
	WorkspaceID    pgtype.UUID
	Slug           string
	Title          string
	Description    pgtype.Text
	DefinitionYAML string
	CreatedBy      pgtype.UUID
}

type UpdateWorkflowDraftParams struct {
	WorkspaceID      pgtype.UUID
	WorkflowID       pgtype.UUID
	Title            pgtype.Text
	Description      pgtype.Text
	ClearDescription bool
	DefinitionYAML   pgtype.Text
}

type PublishWorkflowParams struct {
	WorkspaceID pgtype.UUID
	WorkflowID  pgtype.UUID
	PublishedBy pgtype.UUID
}

type CloneWorkflowVersionParams struct {
	WorkspaceID pgtype.UUID
	WorkflowID  pgtype.UUID
	VersionID   pgtype.UUID
}

func (s *WorkflowService) Validate(source string) WorkflowValidationResult {
	compiled, diagnostics := workflowdsl.Compile(source)
	return WorkflowValidationResult{
		Compiled:    compiled,
		Diagnostics: diagnostics,
	}
}

func (s *WorkflowService) Create(ctx context.Context, params CreateWorkflowParams) (db.Workflow, error) {
	created, err := s.Queries.CreateWorkflow(ctx, db.CreateWorkflowParams{
		WorkspaceID:      params.WorkspaceID,
		Slug:             strings.TrimSpace(params.Slug),
		Title:            strings.TrimSpace(params.Title),
		Description:      params.Description,
		CurrentDraftYaml: pgtype.Text{String: params.DefinitionYAML, Valid: true},
		CreatedBy:        params.CreatedBy,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return db.Workflow{}, ErrWorkflowSlugConflict
		}
		return db.Workflow{}, fmt.Errorf("create workflow: %w", err)
	}
	return created, nil
}

func (s *WorkflowService) List(ctx context.Context, workspaceID pgtype.UUID, includeArchived bool) ([]db.Workflow, error) {
	workflows, err := s.Queries.ListWorkflows(ctx, db.ListWorkflowsParams{
		WorkspaceID:     workspaceID,
		IncludeArchived: pgtype.Bool{Bool: includeArchived, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list workflows: %w", err)
	}
	return workflows, nil
}

func (s *WorkflowService) Get(ctx context.Context, workspaceID, workflowID pgtype.UUID) (db.Workflow, error) {
	item, err := s.Queries.GetWorkflowInWorkspace(ctx, db.GetWorkflowInWorkspaceParams{
		ID:          workflowID,
		WorkspaceID: workspaceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Workflow{}, ErrWorkflowNotFound
	}
	if err != nil {
		return db.Workflow{}, fmt.Errorf("get workflow: %w", err)
	}
	return item, nil
}

func (s *WorkflowService) UpdateDraft(ctx context.Context, params UpdateWorkflowDraftParams) (db.Workflow, error) {
	updated, err := s.Queries.UpdateWorkflowDraft(ctx, db.UpdateWorkflowDraftParams{
		Title:            params.Title,
		ClearDescription: pgtype.Bool{Bool: params.ClearDescription, Valid: true},
		Description:      params.Description,
		CurrentDraftYaml: params.DefinitionYAML,
		ID:               params.WorkflowID,
		WorkspaceID:      params.WorkspaceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Workflow{}, ErrWorkflowNotFound
	}
	if err != nil {
		return db.Workflow{}, fmt.Errorf("update workflow draft: %w", err)
	}
	return updated, nil
}

func (s *WorkflowService) Publish(ctx context.Context, params PublishWorkflowParams) (db.WorkflowVersion, error) {
	tx, err := s.TxStarter.Begin(ctx)
	if err != nil {
		return db.WorkflowVersion{}, fmt.Errorf("begin workflow publish: %w", err)
	}
	defer tx.Rollback(ctx)
	qtx := s.Queries.WithTx(tx)

	template, err := qtx.LockWorkflowInWorkspace(ctx, db.LockWorkflowInWorkspaceParams{
		ID:          params.WorkflowID,
		WorkspaceID: params.WorkspaceID,
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && template.Status == "archived") {
		return db.WorkflowVersion{}, ErrWorkflowNotFound
	}
	if err != nil {
		return db.WorkflowVersion{}, fmt.Errorf("lock workflow for publish: %w", err)
	}

	compiled, diagnostics := workflowdsl.Compile(template.CurrentDraftYaml)
	if workflowdsl.HasErrors(diagnostics) {
		return db.WorkflowVersion{}, &WorkflowValidationError{Diagnostics: diagnostics}
	}
	if err := resolveWorkflowAssignees(ctx, qtx, params.WorkspaceID, compiled); err != nil {
		return db.WorkflowVersion{}, err
	}
	compiledJSON, err := json.Marshal(compiled)
	if err != nil {
		return db.WorkflowVersion{}, fmt.Errorf("marshal workflow definition: %w", err)
	}

	nextVersion, err := qtx.NextWorkflowVersion(ctx, template.ID)
	if err != nil {
		return db.WorkflowVersion{}, fmt.Errorf("calculate workflow version: %w", err)
	}
	now := time.Now().UTC()
	version, err := qtx.CreateWorkflowVersion(ctx, db.CreateWorkflowVersionParams{
		WorkspaceID:        params.WorkspaceID,
		WorkflowID:         template.ID,
		Version:            nextVersion,
		DefinitionYaml:     template.CurrentDraftYaml,
		CompiledDefinition: compiledJSON,
		CompilerVersion:    workflowdsl.CompilerVersion,
		NodeCount:          int32(len(compiled.Nodes)),
		CreatedBy:          params.PublishedBy,
		PublishedAt:        pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return db.WorkflowVersion{}, fmt.Errorf("create workflow version: %w", err)
	}
	if _, err := qtx.SetWorkflowPublished(ctx, db.SetWorkflowPublishedParams{
		ID:          template.ID,
		WorkspaceID: params.WorkspaceID,
	}); err != nil {
		return db.WorkflowVersion{}, fmt.Errorf("mark workflow published: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return db.WorkflowVersion{}, fmt.Errorf("commit workflow publish: %w", err)
	}
	return version, nil
}

func (s *WorkflowService) ListVersions(ctx context.Context, workspaceID, workflowID pgtype.UUID) ([]db.WorkflowVersion, error) {
	versions, err := s.Queries.ListWorkflowVersions(ctx, db.ListWorkflowVersionsParams{
		WorkflowID:  workflowID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return nil, fmt.Errorf("list workflow versions: %w", err)
	}
	return versions, nil
}

func (s *WorkflowService) CloneVersionAsDraft(ctx context.Context, params CloneWorkflowVersionParams) (db.Workflow, error) {
	version, err := s.Queries.GetWorkflowVersionInWorkspace(ctx, db.GetWorkflowVersionInWorkspaceParams{
		ID:          params.VersionID,
		WorkspaceID: params.WorkspaceID,
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && version.WorkflowID != params.WorkflowID) {
		return db.Workflow{}, ErrWorkflowNotFound
	}
	if err != nil {
		return db.Workflow{}, fmt.Errorf("get workflow version: %w", err)
	}
	return s.UpdateDraft(ctx, UpdateWorkflowDraftParams{
		WorkspaceID:    params.WorkspaceID,
		WorkflowID:     params.WorkflowID,
		DefinitionYAML: pgtype.Text{String: version.DefinitionYaml, Valid: true},
	})
}

func (s *WorkflowService) Archive(ctx context.Context, workspaceID, workflowID pgtype.UUID) (db.Workflow, error) {
	activeRuns, err := s.Queries.CountActiveWorkflowRunsForWorkflow(ctx, db.CountActiveWorkflowRunsForWorkflowParams{
		WorkflowID:  workflowID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return db.Workflow{}, fmt.Errorf("count active workflow runs: %w", err)
	}
	if activeRuns > 0 {
		return db.Workflow{}, ErrWorkflowActiveRuns
	}

	archived, err := s.Queries.ArchiveWorkflow(ctx, db.ArchiveWorkflowParams{
		ID:          workflowID,
		WorkspaceID: workspaceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Workflow{}, ErrWorkflowNotFound
	}
	if err != nil {
		return db.Workflow{}, fmt.Errorf("archive workflow: %w", err)
	}
	return archived, nil
}

func resolveWorkflowAssignees(
	ctx context.Context,
	queries *db.Queries,
	workspaceID pgtype.UUID,
	compiled *workflowdsl.CompiledWorkflow,
) error {
	agents, err := queries.ListAgents(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("list workflow agents: %w", err)
	}
	squads, err := queries.ListSquads(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("list workflow squads: %w", err)
	}
	members, err := queries.ListMembersWithUser(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("list workflow members: %w", err)
	}

	catalog := map[string]map[string][]pgtype.UUID{
		"agent":  {},
		"squad":  {},
		"member": {},
	}
	for _, agent := range agents {
		addWorkflowAssignee(catalog["agent"], agent.Name, agent.ID)
	}
	for _, squad := range squads {
		addWorkflowAssignee(catalog["squad"], squad.Name, squad.ID)
	}
	for _, member := range members {
		addWorkflowAssignee(catalog["member"], member.UserName, member.UserID)
	}

	for index := range compiled.Nodes {
		node := &compiled.Nodes[index]
		ids := catalog[node.Assignee.Type][normalizeWorkflowAssigneeRef(node.Assignee.Ref)]
		switch len(ids) {
		case 0:
			return fmt.Errorf(
				"%w: node %q references %s %q",
				ErrWorkflowAssigneeNotFound,
				node.ID,
				node.Assignee.Type,
				node.Assignee.Ref,
			)
		case 1:
			node.Assignee.ID = util.UUIDToString(ids[0])
		default:
			return fmt.Errorf(
				"%w: node %q references %s %q",
				ErrWorkflowAssigneeAmbiguous,
				node.ID,
				node.Assignee.Type,
				node.Assignee.Ref,
			)
		}
	}
	return nil
}

func addWorkflowAssignee(catalog map[string][]pgtype.UUID, name string, id pgtype.UUID) {
	key := normalizeWorkflowAssigneeRef(name)
	catalog[key] = append(catalog[key], id)
}

func normalizeWorkflowAssigneeRef(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
