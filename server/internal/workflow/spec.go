package workflow

import "gopkg.in/yaml.v3"

const (
	CompilerVersion = "1"
	APIVersion      = "aipro.ai/v1alpha1"
	Kind            = "Workflow"
)

type Diagnostic struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Path     string `json:"path,omitempty"`
}

type CompiledWorkflow struct {
	CompilerVersion string           `json:"compiler_version"`
	APIVersion      string           `json:"api_version"`
	Kind            string           `json:"kind"`
	Name            string           `json:"name"`
	Description     string           `json:"description,omitempty"`
	Defaults        CompiledDefaults `json:"defaults"`
	Nodes           []CompiledNode   `json:"nodes"`
	Edges           []CompiledEdge   `json:"edges"`
}

type CompiledDefaults struct {
	FailurePolicy string `json:"failure_policy"`
	MaxAttempts   int    `json:"max_attempts"`
}

type CompiledNode struct {
	ID            string           `json:"id"`
	Type          string           `json:"type"`
	Title         string           `json:"title"`
	Instruction   string           `json:"instruction,omitempty"`
	Needs         []string         `json:"needs"`
	Assignee      CompiledAssignee `json:"assignee"`
	FailurePolicy string           `json:"failure_policy"`
	MaxAttempts   int              `json:"max_attempts"`
	Stage         int              `json:"stage"`
}

type CompiledAssignee struct {
	Type string `json:"type"`
	Ref  string `json:"ref"`
	ID   string `json:"id,omitempty"`
}

type CompiledEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type document struct {
	APIVersion string       `yaml:"apiVersion"`
	Kind       string       `yaml:"kind"`
	Metadata   metadata     `yaml:"metadata"`
	Spec       workflowSpec `yaml:"spec"`
}

type metadata struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

type workflowSpec struct {
	Defaults      defaultsSpec      `yaml:"defaults"`
	FailurePolicy failurePolicySpec `yaml:"failurePolicy"`
	Nodes         nodeCollection    `yaml:"nodes"`
}

type defaultsSpec struct {
	FailurePolicy string `yaml:"failurePolicy"`
	MaxAttempts   int    `yaml:"maxAttempts"`
}

type failurePolicySpec struct {
	Mode        string `yaml:"mode"`
	MaxAttempts int    `yaml:"maxAttempts"`
}

type nodeSpec struct {
	ID            string       `yaml:"id"`
	Type          string       `yaml:"type"`
	Name          string       `yaml:"name"`
	Title         string       `yaml:"title"`
	Needs         []string     `yaml:"needs"`
	Assignee      assigneeSpec `yaml:"assignee"`
	Instruction   string       `yaml:"instruction"`
	FailurePolicy string       `yaml:"failurePolicy"`
	MaxAttempts   int          `yaml:"maxAttempts"`
	line          int
	column        int
}

type assigneeSpec struct {
	Type string `yaml:"type"`
	Ref  string `yaml:"ref"`
}

type nodeCollection []nodeSpec

func (c *nodeCollection) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.SequenceNode:
		nodes := make([]nodeSpec, 0, len(value.Content))
		for _, item := range value.Content {
			var node nodeSpec
			if err := item.Decode(&node); err != nil {
				return err
			}
			node.line = item.Line
			node.column = item.Column
			nodes = append(nodes, node)
		}
		*c = nodes
		return nil
	case yaml.MappingNode:
		nodes := make([]nodeSpec, 0, len(value.Content)/2)
		for i := 0; i < len(value.Content); i += 2 {
			key := value.Content[i]
			item := value.Content[i+1]
			var node nodeSpec
			if err := item.Decode(&node); err != nil {
				return err
			}
			if node.ID == "" {
				node.ID = key.Value
			}
			node.line = key.Line
			node.column = key.Column
			nodes = append(nodes, node)
		}
		*c = nodes
		return nil
	default:
		return &yaml.TypeError{Errors: []string{"nodes must be a sequence or mapping"}}
	}
}
