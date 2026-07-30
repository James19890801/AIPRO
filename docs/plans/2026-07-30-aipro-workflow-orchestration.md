# AIPRO Workflow Orchestration Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add a production-shaped workflow capability in which one root issue executes through YAML-defined serial, parallel, and join nodes represented by real child issues, with visual authoring and natural-language draft generation.

**Architecture:** Keep AIPRO's existing issue, task, agent, squad, runtime, and event systems as the execution substrate. Compile a versioned YAML workflow into normalized JSON, materialize every node as a child issue, and let an idempotent orchestrator promote dependency-ready nodes and observe existing issue/task completion events. Published workflow versions are immutable; every run stores a snapshot so later edits cannot change in-flight work.

**Tech Stack:** Go 1.26, Chi, PostgreSQL 17, sqlc, `gopkg.in/yaml.v3`, Next.js 16, React, TypeScript, Zod, TanStack Query, React Flow, dagre, Vitest, Playwright, Docker Compose.

---

### Task 1: Add workflow persistence and generated queries

**Files:**
- Create: `server/migrations/236_workflow_tables.up.sql`
- Create: `server/migrations/236_workflow_tables.down.sql`
- Create: `server/migrations/237_workflow_workspace_updated_index.up.sql`
- Create: `server/migrations/237_workflow_workspace_updated_index.down.sql`
- Create: `server/migrations/238_workflow_version_unique_index.up.sql`
- Create: `server/migrations/238_workflow_version_unique_index.down.sql`
- Create: `server/migrations/239_workflow_run_active_root_unique_index.up.sql`
- Create: `server/migrations/239_workflow_run_active_root_unique_index.down.sql`
- Create: `server/migrations/240_workflow_node_run_unique_index.up.sql`
- Create: `server/migrations/240_workflow_node_run_unique_index.down.sql`
- Create: `server/migrations/241_workflow_run_workspace_updated_index.up.sql`
- Create: `server/migrations/241_workflow_run_workspace_updated_index.down.sql`
- Create: `server/migrations/242_workflow_node_run_run_status_index.up.sql`
- Create: `server/migrations/242_workflow_node_run_run_status_index.down.sql`
- Create: `server/pkg/db/queries/workflow.sql`
- Regenerate: `server/pkg/db/generated/workflow.sql.go`
- Regenerate: `server/pkg/db/generated/models.go`
- Test: `server/internal/service/workflow_test.go`

**Step 1: Write a failing persistence test**

Add a database-backed service test that creates a workflow, publishes version 1,
starts a run snapshot, and inserts two node-run records. Assert:

- template slugs are workspace-scoped;
- published version numbers are unique per workflow;
- only one non-terminal run may own a root issue;
- node keys are unique inside a run;
- deleting a template is rejected by the service while an active run exists.

**Step 2: Run the focused test**

```bash
cd server && go test ./internal/service -run 'TestWorkflowPersistence' -count=1
```

Expected: FAIL because the tables and queries do not exist.

**Step 3: Add the reversible table migration**

Create `workflow`, `workflow_version`, `workflow_run`, and
`workflow_node_run`. Use UUID primary keys, timestamps, explicit status columns,
JSONB snapshots, and no database foreign keys or cascades. Keep all relationship
cleanup inside service transactions.

Use these stable status values:

```text
workflow: draft | published | archived
workflow_run: pending | running | paused | succeeded | cancelled
workflow_node_run: backlog | ready | running | succeeded | failed | cancelled
```

**Step 4: Add one concurrent index per migration**

Each index migration contains one `CREATE [UNIQUE] INDEX CONCURRENTLY` statement
and its down file contains the matching `DROP INDEX CONCURRENTLY`.

**Step 5: Add sqlc queries**

Cover template CRUD, version creation/listing, run creation/locking/listing,
node-run creation/status transitions, active-run reconciliation, and application
cleanup. All update queries must return the updated row where the service needs
compare-and-set behavior.

**Step 6: Generate code and run tests**

```bash
cd server
make sqlc
go test ./internal/service -run 'TestWorkflowPersistence' -count=1
```

Expected: PASS.

**Step 7: Commit**

```bash
git add server/migrations server/pkg/db server/internal/service/workflow_test.go
git commit -m "feat(workflow): add persistence model"
```

### Task 2: Implement the YAML workflow compiler

**Files:**
- Create: `server/internal/workflow/spec.go`
- Create: `server/internal/workflow/compiler.go`
- Create: `server/internal/workflow/compiler_test.go`
- Modify: `server/go.mod`
- Modify: `server/go.sum`

**Step 1: Write failing compiler tests**

Cover:

- the smallest valid serial workflow;
- parallel fan-out and multi-dependency join;
- duplicate node keys;
- unknown dependencies;
- cyclic dependencies;
- unknown YAML fields;
- invalid assignee types;
- duplicate YAML keys;
- deterministic normalized JSON and topological order;
- derived `stage` values for child issues.

The canonical input shape is:

```yaml
apiVersion: aipro.ai/v1alpha1
kind: Workflow
metadata:
  name: 内容发布流程
spec:
  failurePolicy:
    mode: pause
    maxAttempts: 2
  nodes:
    - id: research
      name: 调研
      assignee:
        type: agent
        ref: research-agent
      instruction: 收集并归纳资料
    - id: draft
      name: 起草
      needs: [research]
      assignee:
        type: agent
        ref: writing-agent
      instruction: 根据调研结果形成初稿
```

**Step 2: Run tests to verify failure**

```bash
cd server && go test ./internal/workflow -count=1
```

Expected: FAIL because the package is absent.

**Step 3: Implement strict decoding and validation**

Use `yaml.v3` nodes to reject duplicate keys, then decode with known-fields
checking. Compile to a normalized structure with explicit empty arrays, defaults,
dependency levels, and deterministic ordering. Return diagnostics with YAML line,
column, code, and Chinese-ready message keys.

**Step 4: Run tests**

```bash
cd server && go test ./internal/workflow -count=1
```

Expected: PASS.

**Step 5: Commit**

```bash
git add server/internal/workflow server/go.mod server/go.sum
git commit -m "feat(workflow): compile and validate yaml specifications"
```

### Task 3: Add workflow template and version services

**Files:**
- Create: `server/internal/service/workflow.go`
- Create: `server/internal/service/workflow_test.go`
- Modify: `server/internal/service/service.go`
- Modify: `server/internal/service/service_test.go`

**Step 1: Write failing service tests**

Test create, update draft, validate, publish, clone-published-as-draft, archive,
list, and fetch. Assert that publishing resolves agent/squad/human assignees
inside the workspace and that a published version cannot be edited.

**Step 2: Run tests**

```bash
cd server && go test ./internal/service -run 'Workflow' -count=1
```

Expected: FAIL because `WorkflowService` is absent.

**Step 3: Implement service transactions**

The service owns authorization, assignee resolution, compilation, version
numbering, and application-level relation cleanup. Store source YAML plus
normalized JSON and compiler version on every published version.

**Step 4: Run tests and commit**

```bash
cd server && go test ./internal/service -run 'Workflow' -count=1
git add server/internal/service
git commit -m "feat(workflow): manage templates and immutable versions"
```

### Task 4: Expose typed workflow HTTP APIs

**Files:**
- Create: `server/internal/handler/workflow.go`
- Create: `server/internal/handler/workflow_test.go`
- Modify: `server/internal/handler/handler.go`
- Modify: `server/cmd/server/router.go`

**Step 1: Write failing handler tests**

Cover authenticated workspace access and the following routes:

```text
GET    /api/workflows
POST   /api/workflows
GET    /api/workflows/{workflowID}
PATCH  /api/workflows/{workflowID}
POST   /api/workflows/{workflowID}/validate
POST   /api/workflows/{workflowID}/publish
GET    /api/workflows/{workflowID}/versions
POST   /api/workflows/{workflowID}/versions/{versionID}/clone
DELETE /api/workflows/{workflowID}
```

Assert validation errors return structured diagnostics rather than a generic
500 response.

**Step 2: Run tests**

```bash
cd server && go test ./internal/handler -run 'Workflow' -count=1
```

Expected: FAIL because routes are absent.

**Step 3: Implement handlers and route wiring**

Decode and validate every request with bounded bodies. Keep wire fields in
snake_case and map them to camelCase internally. Reuse existing workspace auth
and error response helpers.

**Step 4: Run tests and commit**

```bash
cd server && go test ./internal/handler -run 'Workflow' -count=1
git add server/internal/handler server/cmd/server/router.go
git commit -m "feat(workflow): expose template and version api"
```

### Task 5: Materialize and start serial workflow runs

**Files:**
- Create: `server/internal/service/workflow_orchestrator.go`
- Create: `server/internal/service/workflow_orchestrator_test.go`
- Modify: `server/internal/service/issue.go`
- Modify: `server/internal/service/task.go`

**Step 1: Write failing orchestration tests**

For a three-node serial workflow, assert that starting from a root issue:

- creates one run snapshot;
- creates three real child issues and three node-run records;
- gives child issues deterministic stages `1`, `2`, `3`;
- leaves all children in `backlog` except the first dependency-ready node;
- promotes the first node to `todo`;
- reuses current assignment dispatch for agent and squad nodes;
- leaves human nodes ready for manual completion;
- starting the same root issue twice is idempotent.

**Step 2: Run tests**

```bash
cd server && go test ./internal/service -run 'WorkflowOrchestrator.*Start' -count=1
```

Expected: FAIL.

**Step 3: Implement run creation**

Lock the root issue, verify there is no active run, load the immutable version,
create all child issues and node-run records in one transaction, then promote
dependency-ready nodes after commit. Include run/node identifiers in issue
metadata or the existing relation mechanism without adding a database foreign
key.

**Step 4: Run tests and commit**

```bash
cd server && go test ./internal/service -run 'WorkflowOrchestrator.*Start' -count=1
git add server/internal/service
git commit -m "feat(workflow): start serial issue workflows"
```

### Task 6: Advance, pause, retry, and reconcile runs

**Files:**
- Create: `server/internal/service/workflow_reconciler.go`
- Create: `server/internal/service/workflow_reconciler_test.go`
- Modify: `server/internal/service/workflow_orchestrator.go`
- Modify: `server/internal/service/task.go`
- Modify: `server/internal/handler/issue.go`
- Create: `server/internal/handler/workflow_run.go`
- Create: `server/internal/handler/workflow_run_test.go`
- Modify: `server/internal/handler/handler.go`
- Modify: `server/cmd/server/router.go`

**Step 1: Write failing lifecycle tests**

Cover:

- child success promotes exactly the next serial node;
- duplicate task events do not double-promote;
- final child success moves the root issue to `in_review`;
- failure exhausts attempts, blocks the child/root, and pauses the run;
- retry changes the assignee if requested and returns the node to ready;
- cancel marks remaining nodes cancelled;
- reconciliation repairs a run after a simulated process crash.

**Step 2: Run tests**

```bash
cd server && go test ./internal/service ./internal/handler -run 'Workflow.*(Advance|Retry|Reconcile|Cancel)' -count=1
```

Expected: FAIL.

**Step 3: Add event hooks and idempotent transitions**

Call the orchestrator only after existing task/issue completion transactions
succeed. Lock the run row, compare-and-set node status, recompute dependency
readiness, and emit existing issue events.

**Step 4: Add run APIs**

```text
POST /api/issues/{issueID}/workflow-runs
GET  /api/issues/{issueID}/workflow-runs/active
POST /api/workflow-runs/{runID}/cancel
POST /api/workflow-node-runs/{nodeRunID}/retry
```

**Step 5: Wire periodic reconciliation**

Start a bounded reconciler beside existing background services. Scan only
active runs updated before a configurable threshold and process each run
idempotently.

**Step 6: Run tests and commit**

```bash
cd server && go test ./internal/service ./internal/handler -run 'Workflow' -count=1
git add server/internal/service server/internal/handler server/cmd/server/router.go
git commit -m "feat(workflow): advance and recover workflow runs"
```

### Task 7: Add the typed frontend workflow domain

**Files:**
- Create: `packages/core/types/workflow.ts`
- Modify: `packages/core/types/index.ts`
- Modify: `packages/core/api/schemas.ts`
- Modify: `packages/core/api/schema.test.ts`
- Modify: `packages/core/api/client.ts`
- Modify: `packages/core/api/client.test.ts`
- Create: `packages/core/workflows/queries.ts`
- Create: `packages/core/workflows/mutations.ts`
- Create: `packages/core/workflows/index.ts`
- Modify: `packages/core/package.json`

**Step 1: Write failing schema/client tests**

Assert snake_case API payloads parse into the exact domain types, diagnostics
preserve line/column information, and all template/run endpoints send the
expected method and body.

**Step 2: Run tests**

```bash
pnpm --filter @multica/core test -- api
```

Expected: FAIL.

**Step 3: Implement schemas, client calls, and query keys**

All external JSON must use `parseWithFallback`. Use workspace-scoped query keys
and invalidate list, detail, issue, and run queries after mutations.

**Step 4: Run tests and commit**

```bash
pnpm --filter @multica/core test -- api
git add packages/core
git commit -m "feat(workflow): add typed frontend api"
```

### Task 8: Add routes, navigation, localization, and workflow list

**Files:**
- Modify: `packages/core/paths/paths.ts`
- Modify: `packages/core/paths/paths.test.ts`
- Modify: `packages/core/paths/route-icons.ts`
- Modify: `packages/core/paths/route-icons.test.ts`
- Modify: `packages/views/layout/app-sidebar.tsx`
- Modify: `packages/views/layout/route-icon-components.tsx`
- Modify: `packages/views/layout/route-icon-components.test.tsx`
- Create: `packages/views/workflows/components/workflow-list.tsx`
- Create: `packages/views/workflows/components/workflow-list.test.tsx`
- Create: `packages/views/workflows/index.ts`
- Create: `packages/views/locales/en/workflows.json`
- Create: `packages/views/locales/zh-Hans/workflows.json`
- Create: `packages/views/locales/ja/workflows.json`
- Create: `packages/views/locales/ko/workflows.json`
- Modify: `packages/views/locales/en/layout.json`
- Modify: `packages/views/locales/zh-Hans/layout.json`
- Modify: `packages/views/locales/ja/layout.json`
- Modify: `packages/views/locales/ko/layout.json`
- Modify: `packages/views/locales/index.ts`
- Create: `apps/web/app/[workspaceSlug]/(dashboard)/workflows/page.tsx`
- Create: `apps/web/app/[workspaceSlug]/(dashboard)/workflows/[workflowID]/page.tsx`
- Create: `apps/desktop/src/renderer/src/pages/workflows.tsx`
- Create: `apps/desktop/src/renderer/src/pages/workflow-detail.tsx`
- Modify: `apps/desktop/src/renderer/src/routes.tsx`

**Step 1: Write failing route and navigation tests**

Assert `/workflows` and `/workflows/{id}` paths, the `GitBranch` icon mapping,
and the sidebar order `项目 → 工作流 → 自动化`.

**Step 2: Run tests**

```bash
pnpm --filter @multica/core test -- paths
pnpm --filter @multica/views test -- layout workflow-list
```

Expected: FAIL.

**Step 3: Implement list and routing**

The first list surface includes title, status, published version, node count,
updated time, creator, and create/archive actions. Use “工作流” consistently in
Chinese while retaining `issue` per project language conventions.

**Step 4: Run tests and commit**

```bash
pnpm --filter @multica/core test -- paths
pnpm --filter @multica/views test -- layout workflow-list
git add packages/core/paths packages/views apps/web apps/desktop
git commit -m "feat(workflow): add navigation and workflow list"
```

### Task 9: Build the YAML editor and validation experience

**Files:**
- Create: `packages/views/workflows/components/workflow-editor.tsx`
- Create: `packages/views/workflows/components/workflow-editor.test.tsx`
- Create: `packages/views/workflows/components/yaml-editor.tsx`
- Create: `packages/views/workflows/components/workflow-diagnostics.tsx`
- Create: `packages/views/workflows/components/node-properties.tsx`
- Modify: `packages/views/workflows/index.ts`

**Step 1: Write failing editor tests**

Test draft loading, dirty state, debounced validation, line/column diagnostics,
node selection, save, publish confirmation, and immutable published versions.

**Step 2: Run tests**

```bash
pnpm --filter @multica/views test -- workflow-editor
```

Expected: FAIL.

**Step 3: Implement the four-region editor**

Render natural-language input at the top, graph center, selected node properties
at right, and collapsible YAML plus diagnostics below. For this task the graph
may use a deterministic plain preview; Task 11 replaces it with React Flow.

**Step 4: Run tests and commit**

```bash
pnpm --filter @multica/views test -- workflow-editor
git add packages/views/workflows
git commit -m "feat(workflow): add yaml authoring and validation"
```

### Task 10: Add issue execution mode and live run panel

**Files:**
- Modify: `packages/views/issues/components/issue-detail.tsx`
- Create: `packages/views/issues/components/workflow-run-panel.tsx`
- Create: `packages/views/issues/components/workflow-run-panel.test.tsx`
- Modify: `packages/views/issues/index.ts`

**Step 1: Write failing issue integration tests**

Assert an issue can choose “直接执行” or “按工作流执行”, select a published
workflow version, start once, view node states, retry failed nodes, cancel a run,
and open the real child issue behind each node.

**Step 2: Run tests**

```bash
pnpm --filter @multica/views test -- issue-detail workflow-run-panel
```

Expected: FAIL.

**Step 3: Implement execution and live status**

Reuse query invalidation and existing issue events/polling. Once a run is active,
lock execution-mode changes and show the version snapshot rather than the
workflow's current draft.

**Step 4: Run tests and commit**

```bash
pnpm --filter @multica/views test -- issue-detail workflow-run-panel
git add packages/views/issues
git commit -m "feat(workflow): execute workflows from issues"
```

### Task 11: Render serial, parallel, and join graphs

**Files:**
- Modify: `pnpm-workspace.yaml`
- Modify: `packages/views/package.json`
- Modify: `pnpm-lock.yaml`
- Create: `packages/views/workflows/components/workflow-graph.tsx`
- Create: `packages/views/workflows/components/workflow-graph.test.tsx`
- Create: `packages/views/workflows/lib/graph-layout.ts`
- Create: `packages/views/workflows/lib/graph-layout.test.ts`
- Modify: `packages/views/workflows/components/workflow-editor.tsx`
- Modify: `packages/views/issues/components/workflow-run-panel.tsx`

**Step 1: Write failing graph-layout tests**

Given normalized nodes, assert:

- serial nodes lay out left-to-right;
- siblings with the same dependency form parallel lanes;
- a node with multiple dependencies renders all incoming join edges;
- layout output is deterministic;
- keyboard focus and accessible node labels are present.

**Step 2: Run tests**

```bash
pnpm --filter @multica/views test -- graph-layout workflow-graph
```

Expected: FAIL.

**Step 3: Add MIT-licensed graph dependencies**

Add `@xyflow/react` and `@dagrejs/dagre` through the workspace catalog, then
update the lockfile. Record attribution in the repository's third-party notices
if present.

**Step 4: Implement graph rendering**

Use React Flow only as the interaction/rendering layer. The server compiler
remains the source of truth. The same graph component accepts edit mode and live
run-status mode.

**Step 5: Run tests and commit**

```bash
pnpm --filter @multica/views test -- graph-layout workflow-graph
git add pnpm-workspace.yaml pnpm-lock.yaml packages/views
git commit -m "feat(workflow): visualize serial and parallel graphs"
```

### Task 12: Generate workflow drafts from natural language

**Files:**
- Modify: `server/internal/service/workflow.go`
- Create: `server/internal/service/workflow_generation_test.go`
- Modify: `server/internal/handler/workflow.go`
- Modify: `server/internal/handler/workflow_test.go`
- Modify: `packages/core/api/client.ts`
- Modify: `packages/core/workflows/mutations.ts`
- Modify: `packages/views/workflows/components/workflow-editor.tsx`
- Create: `packages/views/workflows/components/workflow-prompt.tsx`
- Create: `packages/views/workflows/components/workflow-prompt.test.tsx`

**Step 1: Write failing generation tests**

Assert the service queues a task with kind/context `workflow_authoring`, includes
the DSL schema and workspace assignee catalog, strips Markdown fences, validates
the returned YAML, and never publishes automatically.

**Step 2: Run tests**

```bash
cd server && go test ./internal/service ./internal/handler -run 'WorkflowGeneration' -count=1
pnpm --filter @multica/views test -- workflow-prompt
```

Expected: FAIL.

**Step 3: Implement generation**

Add:

```text
POST /api/workflows/generate
```

The response is always a draft containing YAML plus diagnostics. Invalid model
output remains editable and cannot be published until compiler validation passes.

**Step 4: Run tests and commit**

```bash
cd server && go test ./internal/service ./internal/handler -run 'WorkflowGeneration' -count=1
pnpm --filter @multica/views test -- workflow-prompt
git add server packages/core packages/views
git commit -m "feat(workflow): generate yaml drafts from natural language"
```

### Task 13: Enable parallel branches and dependency joins

**Files:**
- Modify: `server/internal/service/workflow_orchestrator.go`
- Modify: `server/internal/service/workflow_orchestrator_test.go`
- Modify: `server/internal/service/workflow_reconciler.go`
- Modify: `packages/views/issues/components/workflow-run-panel.tsx`

**Step 1: Write failing fan-out/join tests**

Use `research → [draft, legal_review] → publish` and assert:

- both branch nodes become ready after research;
- each is dispatched at most once;
- publish stays in backlog until both succeed;
- one failed branch pauses the run without losing the successful branch;
- retrying the failed branch eventually releases the join;
- reconciliation produces the same result as event-driven advancement.

**Step 2: Run tests**

```bash
cd server && go test ./internal/service -run 'WorkflowOrchestrator.*Parallel' -count=1
```

Expected: FAIL until readiness checks support dependency sets.

**Step 3: Generalize readiness evaluation**

A node is ready only when every dependency is succeeded. Promote all newly-ready
nodes in a deterministic batch after locking the run; dispatch outside the
transaction with idempotency keys derived from run ID and node key.

**Step 4: Run tests and commit**

```bash
cd server && go test ./internal/service -run 'WorkflowOrchestrator' -count=1
git add server/internal/service packages/views/issues
git commit -m "feat(workflow): execute parallel branches and joins"
```

### Task 14: Verify, document, restart locally, and publish

**Files:**
- Create: `apps/docs/content/docs/workflows/overview.mdx`
- Create: `apps/docs/content/docs/workflows/overview.zh.mdx`
- Create: `e2e/workflows.spec.ts`
- Modify: `docker-compose.yml` only if workflow runtime configuration is needed
- Modify: `.env.example` only if new reconciler settings are introduced

**Step 1: Add the end-to-end test**

Cover create from YAML, validate, publish, attach to root issue, run a serial
workflow, observe child issue completion, retry a failure, and complete a
parallel join.

**Step 2: Run all focused suites**

```bash
cd server && go test ./internal/workflow ./internal/service ./internal/handler -run 'Workflow' -count=1
pnpm --filter @multica/core test -- api paths
pnpm --filter @multica/views test -- workflow issue-detail
pnpm typecheck
pnpm exec playwright test e2e/workflows.spec.ts
```

Expected: PASS.

**Step 3: Run repository verification**

```bash
cd server && go test ./...
pnpm lint
pnpm test
pnpm build
```

Expected: PASS, or document an unrelated pre-existing failure with exact output.

**Step 4: Rebuild local services**

Rebuild/recreate the backend container from the final source state, restart the
frontend launch agent if needed, apply migrations, and verify:

```text
http://localhost:3100
http://localhost:8180/health
```

Use the browser to exercise the workflow list, editor, issue run panel, serial
completion, failure/retry, parallel fan-out, and join.

**Step 5: Commit documentation and verification**

```bash
git add apps/docs e2e docker-compose.yml .env.example
git commit -m "docs(workflow): document and verify orchestration"
```

**Step 6: Push the branch**

```bash
git push -u origin codex/aipro-transformation
```

Report the pushed commit, local URLs, verification commands, and any deferred
production-hardening items.
