// Package tools is the assistant's tool registry (agent.md R-AGENT-010 to R-AGENT-012): what the model may ask for, each with the
// JSON schema of its arguments, and how the one dispatch point of internal/agent runs it. No tool writes (R-AGENT-004).
//
// The registry here is the seam the generated registry fills (the package AG-8: every view and form of the UI, the GET operations the
// views read); Default holds the UI tools and a few read tools, enough for the loop and its tests.
package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Kind says where a tool runs.
type Kind int

const (
	// Read is a GET operation of the management API, run in process through the authorization of the turn's session (R-AGENT-006,
	// R-AGENT-012); its result goes back to the model in the same turn.
	Read Kind = iota
	// View is answered on the server from the view the turn's request carries (ui_state, Q-AGENT-20).
	View
	// Action is carried out by the browser (ui_navigate, form_fill): it ends the turn, and its result comes back with the next one.
	Action
	// Docs is a tool of the manual's search, called over MCP at the address of R-AGENT-020.
	Docs
)

func (k Kind) String() string {
	switch k {
	case Read:
		return "read"
	case View:
		return "view"
	case Action:
		return "action"
	case Docs:
		return "docs"
	}
	return fmt.Sprintf("kind(%d)", int(k))
}

// Tool is one entry of the registry.
type Tool struct {
	// Name is what the model calls: 1 to 64 letters, digits, '_' and '-'.
	Name        string
	Description string
	Kind        Kind
	// Parameters is the JSON schema of the arguments, an object.
	Parameters map[string]any
	// Path is a Read tool's operation: the path below the API with {name} for each path parameter, which the argument of that name
	// fills; the other arguments are the query.
	Path string
}

var nameRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Registry holds the tools by name, each with its compiled schema.
type Registry struct {
	byName map[string]entry
	names  []string
}

type entry struct {
	tool   Tool
	schema *jsonschema.Schema
}

// New builds a registry; a tool without a valid name or schema, or a name twice, is an error.
func New(list ...Tool) (*Registry, error) {
	r := &Registry{byName: map[string]entry{}}
	for _, t := range list {
		if err := r.add(t); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// With returns a registry of r's tools and more.
func (r *Registry) With(more ...Tool) (*Registry, error) {
	out := &Registry{byName: map[string]entry{}}
	for _, n := range r.names {
		out.byName[n] = r.byName[n]
		out.names = append(out.names, n)
	}
	for _, t := range more {
		if err := out.add(t); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *Registry) add(t Tool) error {
	if !nameRE.MatchString(t.Name) {
		return fmt.Errorf("tools: the name %q is not 1 to 64 letters, digits, '_' and '-'", t.Name)
	}
	if _, dup := r.byName[t.Name]; dup {
		return fmt.Errorf("tools: %s twice", t.Name)
	}
	if t.Kind == Read && !strings.HasPrefix(t.Path, "/api/v1/") {
		return fmt.Errorf("tools: the read tool %s names no operation below /api/v1/", t.Name)
	}
	params := t.Parameters
	if params == nil {
		params = map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
		t.Parameters = params
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("tools: the schema of %s: %w", t.Name, err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("tools: the schema of %s: %w", t.Name, err)
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	url := "quader:agent/tools/" + t.Name + ".json"
	if err := c.AddResource(url, doc); err != nil {
		return fmt.Errorf("tools: the schema of %s: %w", t.Name, err)
	}
	sch, err := c.Compile(url)
	if err != nil {
		return fmt.Errorf("tools: the schema of %s: %w", t.Name, err)
	}
	r.byName[t.Name] = entry{tool: t, schema: sch}
	r.names = append(r.names, t.Name)
	sort.Strings(r.names)
	return nil
}

// Tools lists the tools by name.
func (r *Registry) Tools() []Tool {
	out := make([]Tool, len(r.names))
	for i, n := range r.names {
		out[i] = r.byName[n].tool
	}
	return out
}

// Lookup returns the tool of a name.
func (r *Registry) Lookup(name string) (Tool, bool) {
	e, ok := r.byName[name]
	return e.tool, ok
}

// Arguments reads a call's arguments, a JSON object, and checks them against the tool's schema; the error says what the schema
// refuses, for the model.
func (r *Registry) Arguments(name, raw string) (map[string]any, error) {
	e, ok := r.byName[name]
	if !ok {
		return nil, fmt.Errorf("no tool is named %q", name)
	}
	if strings.TrimSpace(raw) == "" {
		raw = "{}"
	}
	v, err := jsonschema.UnmarshalJSON(strings.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("the arguments are not JSON: %w", err)
	}
	if err := e.schema.Validate(v); err != nil {
		return nil, fmt.Errorf("the arguments break the tool's schema: %w", err)
	}
	args, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("the arguments are not an object")
	}
	return args, nil
}

// object is the schema of an object of the properties, the required ones named, no others.
func object(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func str(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "minLength": 1, "maxLength": 512}
}

// UI are the UI tools (R-AGENT-011): ui_state answers from the turn's view; ui_navigate and form_fill are actions the browser carries
// out, which never submit. Their inputs are bounded here; the generated registry checks a route and a form against their entries.
func UI() []Tool {
	return []Tool{
		{
			Name: "ui_state", Kind: View, Parameters: object(map[string]any{}),
			Description: "What the user sees now: the route with its parameters, the open dialog, and the open form with its values.",
		},
		{
			Name: "ui_navigate", Kind: Action,
			Description: "Opens a view of Quader's UI in the user's browser, and optionally a dialog of it. Nothing is saved.",
			Parameters: object(map[string]any{
				"route":  map[string]any{"type": "string", "pattern": "^/", "maxLength": 512, "description": "The route, such as /projects/{projectKey}."},
				"params": map[string]any{"type": "object", "maxProperties": 16, "additionalProperties": map[string]any{"type": "string", "maxLength": 512}},
				"dialog": map[string]any{"type": "string", "maxLength": 128},
			}, "route"),
		},
		{
			Name: "form_fill", Kind: Action,
			Description: "Fills fields of a form in the user's browser and marks them; the form is never submitted: the user saves it.",
			Parameters: object(map[string]any{
				"form":   map[string]any{"type": "string", "minLength": 1, "maxLength": 128},
				"values": map[string]any{"type": "object", "maxProperties": 64},
			}, "form", "values"),
		},
	}
}

// Reads are read tools of operations every view of a repository and of the user's account reads.
func Reads() []Tool {
	return []Tool{
		{
			Name: "getRepository", Kind: Read, Path: "/api/v1/projects/{projectKey}/repositories/{repoKey}",
			Description: "Reads a repository's settings, as the caller may read them.",
			Parameters: object(map[string]any{
				"projectKey": str("The project's key."), "repoKey": str("The repository's key within the project."),
			}, "projectKey", "repoKey"),
		},
		{
			Name: "listTokens", Kind: Read, Path: "/api/v1/tokens",
			Description: "Lists the caller's own tokens: names, scopes and dates, never a token's value.",
			Parameters:  object(map[string]any{}),
		},
	}
}

// Default is the registry of the UI tools and the read tools above.
func Default() *Registry {
	r, err := New(append(UI(), Reads()...)...)
	if err != nil {
		panic(err)
	}
	return r
}

// DocsTools are the two tools of the manual's search (R-AGENT-018, R-AGENT-020), offered only where an address of it is known.
func DocsTools() []Tool {
	return []Tool{
		{
			Name: "search_docs", Kind: Docs,
			Description: "Searches Quader's manual; each hit names its page, heading, anchor, version and a snippet.",
			Parameters: object(map[string]any{
				"query": map[string]any{"type": "string", "minLength": 1, "maxLength": 512},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 10},
			}, "query"),
		},
		{
			Name: "read_page", Kind: Docs,
			Description: "Reads a page of Quader's manual, or the section of an anchor, as Markdown.",
			Parameters: object(map[string]any{
				"page":   map[string]any{"type": "string", "minLength": 1, "maxLength": 512},
				"anchor": map[string]any{"type": "string", "maxLength": 256},
			}, "page"),
		},
	}
}
