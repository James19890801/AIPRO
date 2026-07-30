package workflow

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCompileSerialWorkflow(t *testing.T) {
	source := `
apiVersion: aipro.ai/v1alpha1
kind: Workflow
metadata:
  name: 内容发布流程
spec:
  defaults:
    failurePolicy: pause
    maxAttempts: 2
  nodes:
    - id: research
      title: 调研
      assignee:
        type: agent
        ref: research-agent
      instruction: 收集并归纳资料
    - id: draft
      title: 起草
      needs: [research]
      assignee:
        type: agent
        ref: writing-agent
      instruction: 根据调研结果形成初稿
`

	got, diagnostics := Compile(source)
	if HasErrors(diagnostics) {
		t.Fatalf("Compile() diagnostics = %#v", diagnostics)
	}
	if got == nil {
		t.Fatal("Compile() returned nil workflow")
	}
	if got.CompilerVersion != CompilerVersion {
		t.Fatalf("compiler version = %q, want %q", got.CompilerVersion, CompilerVersion)
	}
	if got.Defaults.FailurePolicy != "pause" || got.Defaults.MaxAttempts != 2 {
		t.Fatalf("defaults = %#v", got.Defaults)
	}
	if len(got.Nodes) != 2 {
		t.Fatalf("node count = %d, want 2", len(got.Nodes))
	}
	if got.Nodes[0].ID != "research" || got.Nodes[0].Stage != 1 {
		t.Fatalf("first node = %#v", got.Nodes[0])
	}
	if got.Nodes[1].ID != "draft" || got.Nodes[1].Stage != 2 {
		t.Fatalf("second node = %#v", got.Nodes[1])
	}
	if len(got.Edges) != 1 || got.Edges[0].From != "research" || got.Edges[0].To != "draft" {
		t.Fatalf("edges = %#v", got.Edges)
	}
}

func TestCompileSupportsMappingNodeSyntax(t *testing.T) {
	source := `
apiVersion: aipro.ai/v1alpha1
kind: Workflow
metadata:
  name: 内容发布流程
spec:
  nodes:
    research:
      type: issue
      title: 调研
      assignee:
        type: agent
        ref: research-agent
    draft:
      title: 起草
      needs: [research]
      assignee:
        type: member
        ref: editor
`

	got, diagnostics := Compile(source)
	if HasErrors(diagnostics) {
		t.Fatalf("Compile() diagnostics = %#v", diagnostics)
	}
	if got.Nodes[0].ID != "research" || got.Nodes[1].ID != "draft" {
		t.Fatalf("node order = %#v", got.Nodes)
	}
}

func TestCompileParallelJoinStages(t *testing.T) {
	source := validWorkflow(`
    - id: research
      title: 调研
      assignee: {type: agent, ref: researcher}
    - id: draft
      title: 起草
      needs: [research]
      assignee: {type: agent, ref: writer}
    - id: visual
      title: 配图
      needs: [research]
      assignee: {type: squad, ref: designers}
    - id: review
      title: 审稿
      needs: [draft, visual]
      assignee: {type: member, ref: editor}
`)

	got, diagnostics := Compile(source)
	if HasErrors(diagnostics) {
		t.Fatalf("Compile() diagnostics = %#v", diagnostics)
	}

	stages := map[string]int{}
	for _, node := range got.Nodes {
		stages[node.ID] = node.Stage
	}
	want := map[string]int{"research": 1, "draft": 2, "visual": 2, "review": 3}
	if !reflect.DeepEqual(stages, want) {
		t.Fatalf("stages = %#v, want %#v", stages, want)
	}
	if len(got.Edges) != 4 {
		t.Fatalf("edge count = %d, want 4", len(got.Edges))
	}
}

func TestCompileRejectsInvalidDefinitions(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		code string
	}{
		{
			name: "duplicate node ids",
			yaml: validWorkflow(`
    - id: research
      title: A
      assignee: {type: agent, ref: one}
    - id: research
      title: B
      assignee: {type: agent, ref: two}
`),
			code: "duplicate_node",
		},
		{
			name: "unknown dependency",
			yaml: validWorkflow(`
    - id: research
      title: A
      needs: [missing]
      assignee: {type: agent, ref: one}
`),
			code: "unknown_dependency",
		},
		{
			name: "cycle",
			yaml: validWorkflow(`
    - id: one
      title: A
      needs: [two]
      assignee: {type: agent, ref: one}
    - id: two
      title: B
      needs: [one]
      assignee: {type: agent, ref: two}
`),
			code: "cycle",
		},
		{
			name: "unknown field",
			yaml: `
apiVersion: aipro.ai/v1alpha1
kind: Workflow
metadata:
  name: Test
  surprise: true
spec:
  nodes: []
`,
			code: "unknown_field",
		},
		{
			name: "invalid assignee",
			yaml: validWorkflow(`
    - id: research
      title: A
      assignee: {type: robot, ref: one}
`),
			code: "invalid_assignee_type",
		},
		{
			name: "duplicate yaml key",
			yaml: `
apiVersion: aipro.ai/v1alpha1
kind: Workflow
metadata:
  name: One
  name: Two
spec:
  nodes: []
`,
			code: "duplicate_key",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, diagnostics := Compile(tc.yaml)
			if got != nil {
				t.Fatalf("Compile() workflow = %#v, want nil", got)
			}
			if !hasDiagnosticCode(diagnostics, tc.code) {
				t.Fatalf("diagnostics = %#v, want code %q", diagnostics, tc.code)
			}
		})
	}
}

func TestCompileProducesDeterministicJSON(t *testing.T) {
	source := validWorkflow(`
    - id: visual
      title: 配图
      needs: [research]
      assignee: {type: agent, ref: visual}
    - id: research
      title: 调研
      assignee: {type: agent, ref: research}
    - id: draft
      title: 起草
      needs: [research]
      assignee: {type: agent, ref: writer}
`)

	first, firstDiagnostics := Compile(source)
	second, secondDiagnostics := Compile(source)
	if HasErrors(firstDiagnostics) || HasErrors(secondDiagnostics) {
		t.Fatalf("unexpected diagnostics: %#v / %#v", firstDiagnostics, secondDiagnostics)
	}
	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("compiled JSON is not deterministic:\n%s\n%s", firstJSON, secondJSON)
	}
	if first.Nodes[1].ID != "draft" || first.Nodes[2].ID != "visual" {
		t.Fatalf("same-stage nodes are not sorted by id: %#v", first.Nodes)
	}
}

func validWorkflow(nodes string) string {
	return `
apiVersion: aipro.ai/v1alpha1
kind: Workflow
metadata:
  name: Test workflow
spec:
  nodes:
` + nodes
}

func hasDiagnosticCode(diagnostics []Diagnostic, code string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			return true
		}
	}
	return false
}
