package workflow

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var nodeIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,62}$`)

func Compile(source string) (*CompiledWorkflow, []Diagnostic) {
	var root yaml.Node
	decoder := yaml.NewDecoder(strings.NewReader(source))
	if err := decoder.Decode(&root); err != nil {
		return nil, []Diagnostic{{
			Severity: "error",
			Code:     "invalid_yaml",
			Message:  err.Error(),
		}}
	}
	if len(root.Content) == 0 {
		return nil, []Diagnostic{{
			Severity: "error",
			Code:     "invalid_yaml",
			Message:  "workflow document is empty",
		}}
	}

	diagnostics := validateYAMLStructure(root.Content[0])
	if HasErrors(diagnostics) {
		return nil, diagnostics
	}

	var raw document
	if err := root.Content[0].Decode(&raw); err != nil {
		return nil, []Diagnostic{{
			Severity: "error",
			Code:     "invalid_yaml",
			Message:  err.Error(),
		}}
	}

	compiled, semanticDiagnostics := compileDocument(raw)
	diagnostics = append(diagnostics, semanticDiagnostics...)
	if HasErrors(diagnostics) {
		return nil, diagnostics
	}
	return compiled, diagnostics
}

func HasErrors(diagnostics []Diagnostic) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == "error" {
			return true
		}
	}
	return false
}

func compileDocument(raw document) (*CompiledWorkflow, []Diagnostic) {
	var diagnostics []Diagnostic

	if raw.APIVersion != APIVersion {
		diagnostics = append(diagnostics, errorDiagnostic(
			"unsupported_api_version",
			fmt.Sprintf("apiVersion must be %q", APIVersion),
			0,
			0,
			"apiVersion",
		))
	}
	if raw.Kind != Kind {
		diagnostics = append(diagnostics, errorDiagnostic(
			"invalid_kind",
			fmt.Sprintf("kind must be %q", Kind),
			0,
			0,
			"kind",
		))
	}

	name := strings.TrimSpace(raw.Metadata.Name)
	if name == "" {
		diagnostics = append(diagnostics, errorDiagnostic(
			"required",
			"metadata.name is required",
			0,
			0,
			"metadata.name",
		))
	}
	if len(raw.Spec.Nodes) == 0 {
		diagnostics = append(diagnostics, errorDiagnostic(
			"required",
			"spec.nodes must contain at least one node",
			0,
			0,
			"spec.nodes",
		))
	}

	defaults := CompiledDefaults{
		FailurePolicy: "pause",
		MaxAttempts:   1,
	}
	if raw.Spec.Defaults.FailurePolicy != "" {
		defaults.FailurePolicy = raw.Spec.Defaults.FailurePolicy
	}
	if raw.Spec.FailurePolicy.Mode != "" {
		defaults.FailurePolicy = raw.Spec.FailurePolicy.Mode
	}
	if raw.Spec.Defaults.MaxAttempts != 0 {
		defaults.MaxAttempts = raw.Spec.Defaults.MaxAttempts
	}
	if raw.Spec.FailurePolicy.MaxAttempts != 0 {
		defaults.MaxAttempts = raw.Spec.FailurePolicy.MaxAttempts
	}
	if defaults.FailurePolicy != "pause" {
		diagnostics = append(diagnostics, errorDiagnostic(
			"invalid_failure_policy",
			"failure policy must be pause",
			0,
			0,
			"spec.defaults.failurePolicy",
		))
	}
	if defaults.MaxAttempts < 1 || defaults.MaxAttempts > 10 {
		diagnostics = append(diagnostics, errorDiagnostic(
			"invalid_max_attempts",
			"maxAttempts must be between 1 and 10",
			0,
			0,
			"spec.defaults.maxAttempts",
		))
	}

	nodesByID := make(map[string]nodeSpec, len(raw.Spec.Nodes))
	for index, node := range raw.Spec.Nodes {
		path := fmt.Sprintf("spec.nodes[%d]", index)
		node.ID = strings.TrimSpace(node.ID)
		if !nodeIDPattern.MatchString(node.ID) {
			diagnostics = append(diagnostics, errorDiagnostic(
				"invalid_node_id",
				"node id must start with a lowercase letter and contain only lowercase letters, numbers, underscores, or hyphens",
				node.line,
				node.column,
				path+".id",
			))
		} else if _, exists := nodesByID[node.ID]; exists {
			diagnostics = append(diagnostics, errorDiagnostic(
				"duplicate_node",
				fmt.Sprintf("node %q is defined more than once", node.ID),
				node.line,
				node.column,
				path+".id",
			))
		}

		node.Type = strings.TrimSpace(node.Type)
		if node.Type == "" {
			node.Type = "issue"
		}
		if node.Type != "issue" {
			diagnostics = append(diagnostics, errorDiagnostic(
				"invalid_node_type",
				"node type must be issue",
				node.line,
				node.column,
				path+".type",
			))
		}

		node.Title = strings.TrimSpace(node.Title)
		if node.Title == "" {
			node.Title = strings.TrimSpace(node.Name)
		}
		if node.Title == "" {
			diagnostics = append(diagnostics, errorDiagnostic(
				"required",
				"node title is required",
				node.line,
				node.column,
				path+".title",
			))
		}

		node.Assignee.Type = strings.TrimSpace(node.Assignee.Type)
		switch node.Assignee.Type {
		case "agent", "squad", "member":
		default:
			diagnostics = append(diagnostics, errorDiagnostic(
				"invalid_assignee_type",
				"assignee type must be agent, squad, or member",
				node.line,
				node.column,
				path+".assignee.type",
			))
		}
		node.Assignee.Ref = strings.TrimSpace(node.Assignee.Ref)
		if node.Assignee.Ref == "" {
			diagnostics = append(diagnostics, errorDiagnostic(
				"required",
				"assignee ref is required",
				node.line,
				node.column,
				path+".assignee.ref",
			))
		}

		if node.FailurePolicy == "" {
			node.FailurePolicy = defaults.FailurePolicy
		}
		if node.FailurePolicy != "pause" {
			diagnostics = append(diagnostics, errorDiagnostic(
				"invalid_failure_policy",
				"node failurePolicy must be pause",
				node.line,
				node.column,
				path+".failurePolicy",
			))
		}
		if node.MaxAttempts == 0 {
			node.MaxAttempts = defaults.MaxAttempts
		}
		if node.MaxAttempts < 1 || node.MaxAttempts > 10 {
			diagnostics = append(diagnostics, errorDiagnostic(
				"invalid_max_attempts",
				"node maxAttempts must be between 1 and 10",
				node.line,
				node.column,
				path+".maxAttempts",
			))
		}

		seenNeeds := make(map[string]struct{}, len(node.Needs))
		for needIndex, dependency := range node.Needs {
			dependency = strings.TrimSpace(dependency)
			node.Needs[needIndex] = dependency
			if _, exists := seenNeeds[dependency]; exists {
				diagnostics = append(diagnostics, errorDiagnostic(
					"duplicate_dependency",
					fmt.Sprintf("dependency %q is repeated", dependency),
					node.line,
					node.column,
					path+".needs",
				))
			}
			seenNeeds[dependency] = struct{}{}
		}
		sort.Strings(node.Needs)
		if node.ID != "" {
			nodesByID[node.ID] = node
		}
	}

	for _, node := range raw.Spec.Nodes {
		for _, dependency := range node.Needs {
			if dependency == node.ID {
				diagnostics = append(diagnostics, errorDiagnostic(
					"self_dependency",
					fmt.Sprintf("node %q cannot depend on itself", node.ID),
					node.line,
					node.column,
					"spec.nodes."+node.ID+".needs",
				))
				continue
			}
			if _, exists := nodesByID[dependency]; !exists {
				diagnostics = append(diagnostics, errorDiagnostic(
					"unknown_dependency",
					fmt.Sprintf("node %q depends on unknown node %q", node.ID, dependency),
					node.line,
					node.column,
					"spec.nodes."+node.ID+".needs",
				))
			}
		}
	}

	if HasErrors(diagnostics) {
		return nil, diagnostics
	}

	stages, cyclic := calculateStages(nodesByID)
	if len(cyclic) > 0 {
		diagnostics = append(diagnostics, errorDiagnostic(
			"cycle",
			fmt.Sprintf("workflow contains a dependency cycle involving: %s", strings.Join(cyclic, ", ")),
			0,
			0,
			"spec.nodes",
		))
		return nil, diagnostics
	}

	nodes := make([]CompiledNode, 0, len(nodesByID))
	edges := make([]CompiledEdge, 0)
	for _, node := range nodesByID {
		needs := append([]string(nil), node.Needs...)
		if needs == nil {
			needs = []string{}
		}
		nodes = append(nodes, CompiledNode{
			ID:            node.ID,
			Type:          node.Type,
			Title:         node.Title,
			Instruction:   strings.TrimSpace(node.Instruction),
			Needs:         needs,
			Assignee:      CompiledAssignee{Type: node.Assignee.Type, Ref: node.Assignee.Ref},
			FailurePolicy: node.FailurePolicy,
			MaxAttempts:   node.MaxAttempts,
			Stage:         stages[node.ID],
		})
		for _, dependency := range node.Needs {
			edges = append(edges, CompiledEdge{From: dependency, To: node.ID})
		}
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Stage != nodes[j].Stage {
			return nodes[i].Stage < nodes[j].Stage
		}
		return nodes[i].ID < nodes[j].ID
	})
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})

	return &CompiledWorkflow{
		CompilerVersion: CompilerVersion,
		APIVersion:      APIVersion,
		Kind:            Kind,
		Name:            name,
		Description:     strings.TrimSpace(raw.Metadata.Description),
		Defaults:        defaults,
		Nodes:           nodes,
		Edges:           edges,
	}, diagnostics
}

func calculateStages(nodes map[string]nodeSpec) (map[string]int, []string) {
	indegree := make(map[string]int, len(nodes))
	outgoing := make(map[string][]string, len(nodes))
	stages := make(map[string]int, len(nodes))

	for id, node := range nodes {
		indegree[id] = len(node.Needs)
		stages[id] = 1
		for _, dependency := range node.Needs {
			outgoing[dependency] = append(outgoing[dependency], id)
		}
	}
	for id := range outgoing {
		sort.Strings(outgoing[id])
	}

	ready := make([]string, 0, len(nodes))
	for id, count := range indegree {
		if count == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)

	visited := 0
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		visited++
		for _, dependent := range outgoing[id] {
			if stages[dependent] < stages[id]+1 {
				stages[dependent] = stages[id] + 1
			}
			indegree[dependent]--
			if indegree[dependent] == 0 {
				ready = append(ready, dependent)
				sort.Strings(ready)
			}
		}
	}

	if visited == len(nodes) {
		return stages, nil
	}
	cyclic := make([]string, 0)
	for id, count := range indegree {
		if count > 0 {
			cyclic = append(cyclic, id)
		}
	}
	sort.Strings(cyclic)
	return nil, cyclic
}

func validateYAMLStructure(root *yaml.Node) []Diagnostic {
	if root.Kind != yaml.MappingNode {
		return []Diagnostic{errorDiagnostic(
			"invalid_yaml",
			"workflow document must be a mapping",
			root.Line,
			root.Column,
			"",
		)}
	}

	var diagnostics []Diagnostic
	diagnostics = append(diagnostics, validateMapping(root, "", setOf("apiVersion", "kind", "metadata", "spec"))...)

	metadataNode := mappingValue(root, "metadata")
	if metadataNode != nil {
		diagnostics = append(diagnostics, validateMapping(metadataNode, "metadata", setOf("name", "description"))...)
	}

	specNode := mappingValue(root, "spec")
	if specNode == nil {
		return diagnostics
	}
	diagnostics = append(diagnostics, validateMapping(specNode, "spec", setOf("defaults", "failurePolicy", "nodes"))...)

	defaultsNode := mappingValue(specNode, "defaults")
	if defaultsNode != nil {
		diagnostics = append(diagnostics, validateMapping(
			defaultsNode,
			"spec.defaults",
			setOf("failurePolicy", "maxAttempts"),
		)...)
	}
	failurePolicyNode := mappingValue(specNode, "failurePolicy")
	if failurePolicyNode != nil {
		diagnostics = append(diagnostics, validateMapping(
			failurePolicyNode,
			"spec.failurePolicy",
			setOf("mode", "maxAttempts"),
		)...)
	}

	nodesNode := mappingValue(specNode, "nodes")
	if nodesNode == nil {
		return diagnostics
	}
	switch nodesNode.Kind {
	case yaml.SequenceNode:
		for index, node := range nodesNode.Content {
			path := fmt.Sprintf("spec.nodes[%d]", index)
			diagnostics = append(diagnostics, validateNodeMapping(node, path)...)
		}
	case yaml.MappingNode:
		diagnostics = append(diagnostics, duplicateKeyDiagnostics(nodesNode, "spec.nodes")...)
		for index := 0; index < len(nodesNode.Content); index += 2 {
			key := nodesNode.Content[index]
			node := nodesNode.Content[index+1]
			diagnostics = append(diagnostics, validateNodeMapping(node, "spec.nodes."+key.Value)...)
		}
	default:
		diagnostics = append(diagnostics, errorDiagnostic(
			"invalid_yaml",
			"spec.nodes must be a sequence or mapping",
			nodesNode.Line,
			nodesNode.Column,
			"spec.nodes",
		))
	}

	return diagnostics
}

func validateNodeMapping(node *yaml.Node, path string) []Diagnostic {
	diagnostics := validateMapping(
		node,
		path,
		setOf("id", "type", "name", "title", "needs", "assignee", "instruction", "failurePolicy", "maxAttempts"),
	)
	assigneeNode := mappingValue(node, "assignee")
	if assigneeNode != nil {
		diagnostics = append(diagnostics, validateMapping(
			assigneeNode,
			path+".assignee",
			setOf("type", "ref"),
		)...)
	}
	return diagnostics
}

func validateMapping(node *yaml.Node, path string, allowed map[string]struct{}) []Diagnostic {
	if node.Kind != yaml.MappingNode {
		return []Diagnostic{errorDiagnostic(
			"invalid_yaml",
			fmt.Sprintf("%s must be a mapping", displayPath(path)),
			node.Line,
			node.Column,
			path,
		)}
	}

	diagnostics := duplicateKeyDiagnostics(node, path)
	for index := 0; index < len(node.Content); index += 2 {
		key := node.Content[index]
		if _, ok := allowed[key.Value]; ok {
			continue
		}
		diagnostics = append(diagnostics, errorDiagnostic(
			"unknown_field",
			fmt.Sprintf("unknown field %q", key.Value),
			key.Line,
			key.Column,
			joinPath(path, key.Value),
		))
	}
	return diagnostics
}

func duplicateKeyDiagnostics(node *yaml.Node, path string) []Diagnostic {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	seen := make(map[string]struct{}, len(node.Content)/2)
	var diagnostics []Diagnostic
	for index := 0; index < len(node.Content); index += 2 {
		key := node.Content[index]
		if _, exists := seen[key.Value]; exists {
			diagnostics = append(diagnostics, errorDiagnostic(
				"duplicate_key",
				fmt.Sprintf("key %q is defined more than once", key.Value),
				key.Line,
				key.Column,
				joinPath(path, key.Value),
			))
		}
		seen[key.Value] = struct{}{}
	}
	return diagnostics
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for index := 0; index < len(node.Content); index += 2 {
		if node.Content[index].Value == key {
			return node.Content[index+1]
		}
	}
	return nil
}

func errorDiagnostic(code, message string, line, column int, path string) Diagnostic {
	return Diagnostic{
		Severity: "error",
		Code:     code,
		Message:  message,
		Line:     line,
		Column:   column,
		Path:     path,
	}
}

func setOf(values ...string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func displayPath(path string) string {
	if path == "" {
		return "document"
	}
	return path
}
