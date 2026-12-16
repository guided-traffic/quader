// Package tools is the assistant's tool registry (agent.md R-AGENT-010 to R-AGENT-012): what the model may ask for, each with the
// JSON schema of its arguments, and how the one dispatch point of internal/agent runs it. No tool writes (R-AGENT-004).
//
// The registry holds every view of the UI (the route table of R-UI-003) and every form and dialog (the operation each names in its
// marker), both generated into ui.json by ./uigen, and the API's operations from api/openapi.yaml, read through kin-openapi at the
// first turn that needs them ([ForAPI]): the read operations are every GET of /api/v1 whose answer is JSON, a form's input is the
// body of the operation it submits. The model reaches them through five tools (Q-AGENT-34): ui_state, ui_navigate, form_fill,
// ui_catalog and api_read.
package tools

//go:generate go run ./uigen -root ../../..

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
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
	// Catalog is answered on the server from the registry itself (ui_catalog): its views, forms and read operations.
	Catalog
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
	case Catalog:
		return "catalog"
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
	// fills; the other arguments are the query. api_read names its operation in its arguments instead.
	Path string

	// check is what the schema cannot say: that a route, a form or an operation is the registry's, and a form's values.
	check func(r *Registry, args map[string]any) error
}

var nameRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Registry holds the tools by name, each with its compiled schema, and the views, forms and operations the UI tools check against.
type Registry struct {
	byName map[string]entry
	names  []string
	ui     *uiIndex
	api    *lazyAPI
}

type entry struct {
	tool   Tool
	schema *jsonschema.Schema
}

// New builds a registry of the tools given; a tool without a valid name or schema, or a name twice, is an error.
func New(list ...Tool) (*Registry, error) {
	r := &Registry{byName: map[string]entry{}}
	for _, t := range list {
		if err := r.add(t); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// ForAPI builds the assistant's registry: the UI tools over the generated views and forms, and ui_catalog and api_read over the API
// document spec returns (api/openapi.yaml), which is read at the first call that needs it.
func ForAPI(spec func() []byte) (*Registry, error) {
	ui, err := loadUI()
	if err != nil {
		return nil, err
	}
	r, err := New(append(UI(), apiTools()...)...)
	if err != nil {
		return nil, err
	}
	r.ui, r.api = ui, &lazyAPI{spec: spec}
	return r, nil
}

// With returns a registry of r's tools and more.
func (r *Registry) With(more ...Tool) (*Registry, error) {
	out := &Registry{byName: map[string]entry{}, ui: r.ui, api: r.api}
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
	if t.Kind == Read && t.check == nil && !strings.HasPrefix(t.Path, "/api/v1/") {
		return fmt.Errorf("tools: the read tool %s names no operation below /api/v1/", t.Name)
	}
	if t.Parameters == nil {
		t.Parameters = object(map[string]any{})
	}
	sch, err := compile("tools/"+t.Name, t.Parameters)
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

// Arguments reads a call's arguments, a JSON object, and checks them against the tool's schema and the registry; the error says
// what is refused, for the model.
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
	if e.tool.check != nil {
		if err := e.tool.check(r, args); err != nil {
			return nil, err
		}
	}
	return args, nil
}

// object is the schema of an object of the properties, the required ones named, no others.
func object(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		sort.Strings(required)
		list := make([]any, len(required))
		for i, n := range required {
			list[i] = n
		}
		out["required"] = list
	}
	return out
}

func text(desc string, max int) map[string]any {
	return map[string]any{"type": "string", "description": desc, "minLength": 1, "maxLength": max}
}

// strings16 is an object of up to 16 string members.
func strings16(desc string) map[string]any {
	return map[string]any{
		"type": "object", "description": desc, "maxProperties": 16,
		"additionalProperties": map[string]any{"type": "string", "minLength": 1, "maxLength": 512},
	}
}

// UI are the UI tools (R-AGENT-011): ui_state answers from the turn's view; ui_navigate and form_fill are actions the browser carries
// out, which never submit. The registry checks a route, a dialog and a form's values against its entries.
func UI() []Tool {
	return []Tool{
		{
			Name: "ui_state", Kind: View, Parameters: object(map[string]any{}),
			Description: "What the user sees now: the route with its parameters, the open dialog, the forms of the view, and the open form with its values.",
		},
		{
			Name: "ui_navigate", Kind: Action, check: checkNavigate,
			Description: "Opens a view of Quader's UI in the user's browser, and optionally a dialog of it. Nothing is saved. " +
				"The route is one of ui_catalog's, written as it writes it (/projects/{project}/repositories/{key}), its parameters by name.",
			Parameters: object(map[string]any{
				"route":  map[string]any{"type": "string", "pattern": "^/", "maxLength": 512, "description": "A route of ui_catalog, such as /projects/{project}."},
				"params": strings16("The route's parameters by name, such as {\"project\": \"web\"}."),
				"query":  strings16("The view's query, such as {\"q\": \"lodash\"} on /search."),
				"dialog": map[string]any{"type": "string", "maxLength": 128, "description": "A form of ui_catalog that opens in a dialog of the view."},
			}, "route"),
		},
		{
			Name: "form_fill", Kind: Action, check: checkFill,
			Description: "Fills fields of a form in the user's browser and marks them; the form is never submitted: the user saves it. " +
				"The form is the id of ui_catalog's (the operation it submits); the values are members of its input, any subset of them. " +
				"A secret field (a password, a token, a key) is never filled: the user types it.",
			Parameters: object(map[string]any{
				"form":   text("A form of ui_catalog, such as createProjectRepository.", 128),
				"values": map[string]any{"type": "object", "maxProperties": 64, "description": "Members of the form's input."},
			}, "form", "values"),
		},
	}
}

// apiTools are the tools over the API document: the catalog of the registry and the one read tool (Q-AGENT-34).
func apiTools() []Tool {
	return []Tool{
		{
			Name: "ui_catalog", Kind: Catalog,
			Description: "Looks up Quader's UI and API: without arguments every view's route; with query the views, forms and read operations " +
				"whose words match; with view, form or operation that entry in full (a form's input schema, an operation's parameters).",
			Parameters: object(map[string]any{
				"query":     text("Words to look for, such as \"npm remote\".", 256),
				"view":      text("A route, such as /projects/{project}/repositories/new/{format}.", 512),
				"form":      text("A form's id, such as createProjectRepository.", 128),
				"operation": text("A read operation's id, such as listProjectRepositories.", 128),
			}),
		},
		{
			Name: "api_read", Kind: Read, check: checkRead,
			Description: "Reads from Quader's management API with the user's rights: a GET operation of ui_catalog by its id, with its " +
				"parameters. The answer is what the API answers this user, without secret fields.",
			Parameters: object(map[string]any{
				"operation": map[string]any{"type": "string", "pattern": "^[A-Za-z][A-Za-z0-9]*$", "maxLength": 128, "description": "A read operation's id, such as getRepository."},
				"params":    map[string]any{"type": "object", "maxProperties": 32, "description": "Its path and query parameters by name."},
			}, "operation"),
		},
	}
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

// index is the API half; a registry built with New has none.
func (r *Registry) index() (*apiIndex, error) {
	if r.api == nil {
		return nil, fmt.Errorf("this registry holds no API operations")
	}
	idx, err := r.api.get()
	if err != nil {
		return nil, fmt.Errorf("the registry's operations are unavailable: %w", err)
	}
	return idx, nil
}

func checkNavigate(r *Registry, args map[string]any) error {
	if r.ui == nil {
		return fmt.Errorf("this registry holds no views")
	}
	route, _ := args["route"].(string)
	v, ok := r.ui.views[route]
	if !ok {
		return fmt.Errorf("no view has the route %q; ui_catalog lists them", route)
	}
	params, _ := args["params"].(map[string]any)
	for _, p := range v.Params {
		if _, ok := params[p]; !ok {
			return fmt.Errorf("the route %s needs the parameter %q", route, p)
		}
	}
	for name := range params {
		if !contains(v.Params, name) {
			return fmt.Errorf("the route %s has no parameter %q", route, name)
		}
	}
	if d, _ := args["dialog"].(string); d != "" {
		if _, ok := r.ui.forms[d]; !ok {
			return fmt.Errorf("no form or dialog is named %q; ui_catalog lists them", d)
		}
	}
	return nil
}

func checkFill(r *Registry, args map[string]any) error {
	id, _ := args["form"].(string)
	if r.ui == nil {
		return fmt.Errorf("this registry holds no forms")
	}
	if _, ok := r.ui.forms[id]; !ok {
		return fmt.Errorf("no form is named %q; ui_catalog lists them", id)
	}
	idx, err := r.index()
	if err != nil {
		return err
	}
	o := idx.ops[id]
	if o == nil {
		return fmt.Errorf("the form %q submits no operation of the API", id)
	}
	values, _ := args["values"].(map[string]any)
	if at := secretIn(values, o.full, docDefs(o.full), "", 0); at != "" {
		return fmt.Errorf("the member %s of the form %s is a secret field: the user types it, it is never filled", at, id)
	}
	sch, err := o.check()
	if err != nil {
		return fmt.Errorf("the form %s cannot be checked: %w", id, err)
	}
	if err := sch.Validate(values); err != nil {
		return fmt.Errorf("the values break the input of the form %s: %w", id, err)
	}
	return nil
}

func checkRead(r *Registry, args map[string]any) error {
	idx, err := r.index()
	if err != nil {
		return err
	}
	id, _ := args["operation"].(string)
	o := idx.reads[id]
	if o == nil {
		return fmt.Errorf("no read operation is named %q; ui_catalog lists them", id)
	}
	params, _ := args["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
	}
	if err := o.params.Validate(params); err != nil {
		return fmt.Errorf("the parameters break the operation %s: %w", id, err)
	}
	return nil
}

// Request is the path a Read tool's call reads: its operation's path with the path parameters filled in, each escaped as one
// segment, and the other arguments as the query.
func (r *Registry) Request(name string, args map[string]any) (string, error) {
	t, ok := r.Lookup(name)
	if !ok || t.Kind != Read {
		return "", fmt.Errorf("no read tool is named %q", name)
	}
	if t.check == nil {
		return fillPath(t.Path, args)
	}
	idx, err := r.index()
	if err != nil {
		return "", err
	}
	id, _ := args["operation"].(string)
	o := idx.reads[id]
	if o == nil {
		return "", fmt.Errorf("no read operation is named %q", id)
	}
	params, _ := args["params"].(map[string]any)
	return fillPath(o.Path, params)
}

// Answer is what the model reads of a Read tool's answer: the status and the body, where an operation of the document answered,
// without its secret members (R-AGENT-005). An answer that cannot be read whole as JSON is not passed on: it may have been cut
// before a secret member was seen.
func (r *Registry) Answer(name string, args map[string]any, status int, body []byte) string {
	head := fmt.Sprintf("HTTP %d\n", status)
	t, ok := r.Lookup(name)
	if !ok || t.check == nil || status >= 300 {
		return head + string(body)
	}
	idx, err := r.index()
	if err != nil {
		return "Error: " + err.Error()
	}
	id, _ := args["operation"].(string)
	o := idx.reads[id]
	if o == nil {
		return "Error: no read operation is named " + id
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return head + "The answer could not be read whole as JSON: it is too large or cut. Ask for less: a smaller limit, a narrower query."
	}
	return head + marshal(idx.filterAnswer(o, v))
}

// State is ui_state's answer: the view the browser sent, the open form's values without a secret or unknown member.
func (r *Registry) State(view json.RawMessage) string {
	var v map[string]any
	dec := json.NewDecoder(bytes.NewReader(view))
	dec.UseNumber()
	if len(bytes.TrimSpace(view)) == 0 || dec.Decode(&v) != nil || v == nil {
		return "{}"
	}
	if form, ok := v["form"].(map[string]any); ok {
		form["values"] = r.formValues(form)
	}
	return marshal(v)
}

// formValues are the open form's values as the model may read them: the members its input describes, at any depth, without a secret
// or read-only member (R-AGENT-005); nothing of a form the registry does not know.
func (r *Registry) formValues(form map[string]any) map[string]any {
	id, _ := form["id"].(string)
	values, _ := form["values"].(map[string]any)
	idx, err := r.index()
	if err != nil || values == nil || idx.ops[id] == nil {
		return map[string]any{}
	}
	o := idx.ops[id]
	out, _ := described(values, []map[string]any{o.Input}, docDefs(o.Input), 0).(map[string]any)
	if out == nil {
		return map[string]any{}
	}
	return redact(out, o.full)
}

// described is v with only the members the schemas describe, at every depth: a member a property or a schema of
// additionalProperties names, of any branch of a composite; a member no schema names is dropped, and so is one below
// additionalProperties: true, whose content no schema says. The input the model reads names no secret and no read-only member, so
// they go too.
func described(v any, schemas []map[string]any, defs func(string) map[string]any, depth int) any {
	if depth > 64 {
		return nil
	}
	all := expand(schemas, defs)
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for name, member := range x {
			var child []map[string]any
			for _, s := range all {
				props, _ := s["properties"].(map[string]any)
				if m, ok := props[name].(map[string]any); ok {
					child = append(child, m)
				} else if m, ok := s["additionalProperties"].(map[string]any); ok {
					child = append(child, m)
				}
			}
			if len(child) > 0 {
				out[name] = described(member, child, defs, depth+1)
			}
		}
		return out
	case []any:
		var items []map[string]any
		for _, s := range all {
			if m, ok := s["items"].(map[string]any); ok {
				items = append(items, m)
			}
		}
		if len(items) == 0 {
			return []any{}
		}
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = described(e, items, defs, depth+1)
		}
		return out
	}
	return v
}

// expand is the schemas with their references resolved and the branches of their composites added.
func expand(schemas []map[string]any, defs func(string) map[string]any) []map[string]any {
	var out []map[string]any
	seen := map[string]bool{}
	var add func(s map[string]any, depth int)
	add = func(s map[string]any, depth int) {
		if s == nil || depth > 16 {
			return
		}
		if name := refName(s); name != "" {
			if seen[name] {
				return
			}
			seen[name] = true
			add(defs(name), depth+1)
			return
		}
		out = append(out, s)
		for _, k := range []string{"allOf", "oneOf", "anyOf"} {
			list, _ := s[k].([]any)
			for _, b := range list {
				m, _ := b.(map[string]any)
				add(m, depth+1)
			}
		}
	}
	for _, s := range schemas {
		add(s, 0)
	}
	return out
}

// redact removes every secret member from a form's values, wherever it is.
func redact(values map[string]any, full map[string]any) map[string]any {
	defs := docDefs(full)
	for {
		at := secretIn(values, full, defs, "", 0)
		if at == "" {
			return values
		}
		removeAt(values, strings.Split(strings.TrimPrefix(at, "/"), "/"))
	}
}

// removeAt deletes the member a pointer's segments name.
func removeAt(v any, segs []string) {
	for len(segs) > 1 {
		switch x := v.(type) {
		case map[string]any:
			v = x[segs[0]]
		case []any:
			i, err := strconv.Atoi(segs[0])
			if err != nil || i < 0 || i >= len(x) {
				return
			}
			v = x[i]
		default:
			return
		}
		segs = segs[1:]
	}
	if m, ok := v.(map[string]any); ok {
		delete(m, segs[0])
	}
}

func marshal(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "{}"
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
