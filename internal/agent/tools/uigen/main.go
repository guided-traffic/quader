// Command uigen writes the UI half of the assistant's registry (agent.md R-AGENT-010, Q-AGENT-35) from where it is written:
//
//   - the views: every route of the route table of R-UI-003 in docs/spec/api-and-ui.md that is built (the table the web test
//     app.route-table.spec.ts holds equal to the router), with its parameters, its query and what it shows;
//   - the forms: the operation every form and dialog of web/src/app names in its marker, the attribute data-agent-form of a <form>
//     element and of a dialog's title (quaderDialogTitle), and the member agentForm of a confirmation (ConfirmData);
//   - each form's secret members, as api/openapi.yaml marks them (R-AGENT-005), for the browser's fill, which never sets one.
//
// A <form> or a dialog title without a marker fails the generation with its file and line, so no form goes without an entry. It
// writes internal/agent/tools/ui.json, which the server embeds, and web/src/app/core/agent-registry.generated.ts:
//
//	go run ./internal/agent/tools/uigen -root .
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/agent/tools"
)

// The files the command reads and writes, relative to the repository's root.
const (
	specPage = "docs/spec/api-and-ui.md"
	apiDoc   = "api/openapi.yaml"
	webApp   = "web/src/app"
	outJSON  = "internal/agent/tools/ui.json"
	outTS    = "web/src/app/core/agent-registry.generated.ts"
)

// None is a marker's value for a form or dialog that submits nothing to the API: a search, a filter, a sign-in, a message.
const None = "none"

// View is a route of the UI.
type View struct {
	Route        string   `json:"route"`
	Params       []string `json:"params"`
	Query        []string `json:"query,omitempty"`
	Shows        string   `json:"shows"`
	Requirements string   `json:"requirements"`
}

// Form is an operation a form or dialog of the UI submits, with the files that name it.
type Form struct {
	ID      string   `json:"id"`
	Sources []string `json:"sources"`
}

// UI is the generated file.
type UI struct {
	Views []View `json:"views"`
	Forms []Form `json:"forms"`
	// Secrets are the secret members of each form's input, by the API document's marks; the registry reads them from the document
	// itself, so they go to the browser's file alone.
	Secrets map[string][]string `json:"-"`
}

func main() {
	root := flag.String("root", ".", "the repository's root")
	flag.Parse()
	if err := run(*root); err != nil {
		fmt.Fprintln(os.Stderr, "uigen:", err)
		os.Exit(1)
	}
}

func run(root string) error {
	ui, err := Build(root)
	if err != nil {
		return err
	}
	j, ts, err := Render(ui)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, outJSON), j, 0o644); err != nil { // #nosec G306 -- a source file of the repository
		return err
	}
	return os.WriteFile(filepath.Join(root, outTS), ts, 0o644) // #nosec G306 -- a source file of the repository
}

// Build reads the route table and the markers below root.
func Build(root string) (UI, error) {
	page, err := os.ReadFile(filepath.Join(root, specPage)) // #nosec G304 -- a file of the repository
	if err != nil {
		return UI{}, err
	}
	views, err := Views(string(page))
	if err != nil {
		return UI{}, err
	}
	forms, err := Forms(os.DirFS(filepath.Join(root, webApp)), webApp)
	if err != nil {
		return UI{}, err
	}
	spec, err := os.ReadFile(filepath.Join(root, apiDoc)) // #nosec G304 -- a file of the repository
	if err != nil {
		return UI{}, err
	}
	ids := make([]string, len(forms))
	for i, f := range forms {
		ids[i] = f.ID
	}
	secrets, err := tools.FormSecrets(spec, ids)
	if err != nil {
		return UI{}, err
	}
	return UI{Views: views, Forms: forms, Secrets: secrets}, nil
}

var (
	backquoted = regexp.MustCompile("`([^`]+)`")
	mdLink     = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	param      = regexp.MustCompile(`\{([^}]+)\}`)
	queryKey   = regexp.MustCompile(`[?&]([A-Za-z][A-Za-z0-9_]*)=`)
)

// Views reads the built routes of the route table of R-UI-003: every backquoted value of the first column that starts with "/",
// a value "?a=&b=" after a route as that route's query; a row that says "not built" is no view.
func Views(page string) ([]View, error) {
	start := strings.Index(page, "### R-UI-003 ")
	if start < 0 {
		return nil, errors.New("the heading of R-UI-003 is gone from " + specPage)
	}
	at := strings.Index(page[start:], "| Route | Screen | Requirement |")
	if at < 0 {
		return nil, errors.New("the route table of R-UI-003 is gone from " + specPage)
	}
	lines := strings.Split(page[start+at:], "\n")
	var out []View
	seen := map[string]bool{}
	for _, line := range lines[2:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		if strings.Contains(line, "not built") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 4 {
			return nil, fmt.Errorf("a row of the route table has fewer than three cells: %s", line)
		}
		shows, reqs := plain(cells[2]), plain(cells[3])
		var last *View
		for _, m := range backquoted.FindAllStringSubmatch(cells[1], -1) {
			v := m[1]
			switch {
			case strings.HasPrefix(v, "/"):
				if seen[v] {
					return nil, fmt.Errorf("the route %s is twice in the route table", v)
				}
				seen[v] = true
				view := View{Route: v, Params: []string{}, Shows: shows, Requirements: reqs}
				for _, p := range param.FindAllStringSubmatch(v, -1) {
					view.Params = append(view.Params, strings.TrimSuffix(p[1], "…"))
				}
				out = append(out, view)
				last = &out[len(out)-1]
			case strings.HasPrefix(v, "?") && last != nil:
				for _, q := range queryKey.FindAllStringSubmatch(v, -1) {
					if !contains(last.Query, q[1]) {
						last.Query = append(last.Query, q[1])
					}
				}
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("the route table of R-UI-003 holds no route")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Route < out[j].Route })
	return out, nil
}

// plain is a cell's text without Markdown links, emphasis and code marks.
func plain(cell string) string {
	s := mdLink.ReplaceAllString(cell, "$1")
	s = strings.NewReplacer("**", "", "`", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

var (
	// startTag is an element's start tag with its attributes; a quoted value may hold '>'.
	startTag = regexp.MustCompile(`<([a-zA-Z][\w-]*)((?:\s+[^\s=>/"']+(?:\s*=\s*(?:"[^"]*"|'[^']*'))?)*)\s*/?>`)
	// marker is the static attribute; a bound one ([attr.data-agent-form]) is the confirmation's, which names its form in code.
	marker      = regexp.MustCompile(`(?:^|\s)data-agent-form\s*=\s*"([^"]*)"`)
	boundMarker = regexp.MustCompile(`(?:^|\s)\[attr\.data-agent-form\]\s*=`)
	dialogTitle = regexp.MustCompile(`(?:^|\s)quaderDialogTitle(?:\s|=|$)`)
	// confirmation is the member agentForm of a ConfirmData literal, which the type ties to operationIds; every quoted word of
	// its expression is an id ("agentForm: project ? 'a' : 'b'", an array of them). An expression without a quoted word (the
	// member's declaration, a value passed on) names none.
	confirmation = regexp.MustCompile(`\bagentForm:`)
	quoted       = regexp.MustCompile(`'([^']*)'`)
	formID       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
)

// Forms reads the markers of every template below fsys (web/src/app): each <form> element and each dialog title carries
// data-agent-form with an operationId or "none", each confirmation an agentForm. prefix is fsys's path from the root, for the
// sources and the errors.
func Forms(fsys fs.FS, prefix string) ([]Form, error) {
	sources := map[string]map[string]bool{}
	var missing []string
	// add takes a marker's value: "none", or the operationIds the form submits, separated by spaces (a form that creates or
	// replaces, a dialog of the instance and of a project).
	add := func(value, file string, line int) {
		ids := strings.Fields(value)
		if len(ids) == 1 && ids[0] == None {
			return
		}
		if len(ids) == 0 {
			missing = append(missing, fmt.Sprintf("%s:%d: an empty marker", file, line))
		}
		for _, id := range ids {
			if !formID.MatchString(id) {
				missing = append(missing, fmt.Sprintf("%s:%d: the marker %q is no operationId", file, line, id))
				continue
			}
			if sources[id] == nil {
				sources[id] = map[string]bool{}
			}
			sources[id][file] = true
		}
	}
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == "api/generated" || path == "api/testing" || path == "testing" {
				return fs.SkipDir
			}
			return nil
		}
		if skipped(path) {
			return nil
		}
		raw, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		text, file := string(raw), prefix+"/"+path
		for _, m := range startTag.FindAllStringSubmatchIndex(text, -1) {
			name, attrs := text[m[2]:m[3]], text[m[4]:m[5]]
			if name != "form" && !dialogTitle.MatchString(attrs) {
				continue
			}
			line := 1 + strings.Count(text[:m[0]], "\n")
			if v := marker.FindStringSubmatch(attrs); v != nil {
				add(v[1], file, line)
				continue
			}
			if boundMarker.MatchString(attrs) {
				continue
			}
			what := "a <form>"
			if name != "form" {
				what = "a dialog title"
			}
			missing = append(missing, fmt.Sprintf("%s:%d: %s without data-agent-form", file, line, what))
		}
		if strings.HasSuffix(path, ".ts") {
			for _, m := range confirmation.FindAllStringIndex(text, -1) {
				var ids []string
				for _, q := range quoted.FindAllStringSubmatch(expression(text[m[1]:]), -1) {
					ids = append(ids, q[1])
				}
				if len(ids) > 0 {
					add(strings.Join(ids, " "), file, 1+strings.Count(text[:m[0]], "\n"))
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("every form and dialog names the operation it submits, or %q (agent.md R-AGENT-010):\n  %s",
			None, strings.Join(missing, "\n  "))
	}
	out := make([]Form, 0, len(sources))
	for id, files := range sources {
		f := Form{ID: id}
		for s := range files {
			f.Sources = append(f.Sources, s)
		}
		sort.Strings(f.Sources)
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// expression is the value of an object's member at the start of s: up to the ',', ';', '}' or ')' that ends it, or the end of the
// line, outside brackets and quotes.
func expression(s string) string {
	depth, quote := 0, byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '[' || c == '(' || c == '{':
			depth++
		case depth > 0 && (c == ']' || c == ')' || c == '}'):
			depth--
		case depth == 0 && strings.IndexByte(",;})]\n", c) >= 0:
			return s[:i]
		}
	}
	return s
}

// skipped is a file that holds no template of the application: a test, a generated file, anything but TypeScript and HTML.
func skipped(path string) bool {
	if !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".html") {
		return true
	}
	return strings.HasSuffix(path, ".spec.ts") || strings.HasSuffix(path, ".generated.ts")
}

// Render writes the two files.
func Render(ui UI) (jsonFile, tsFile []byte, err error) {
	var j bytes.Buffer
	enc := json.NewEncoder(&j)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(ui); err != nil {
		return nil, nil, err
	}
	var b bytes.Buffer
	b.WriteString("// Generated by internal/agent/tools/uigen from the route table of R-UI-003 and the forms' markers (go generate\n")
	b.WriteString("// ./internal/agent/tools); do not edit.\n\n")
	b.WriteString("/** A view of the assistant's registry (R-AGENT-010): a route as the route table writes it, and its parameters. */\n")
	b.WriteString("export interface AgentView {\n  readonly route: string;\n  readonly params: readonly string[];\n}\n\n")
	b.WriteString("/** Every route of the UI, as the route table of R-UI-003 writes it. */\n")
	b.WriteString("export const AGENT_VIEWS: readonly AgentView[] = [\n")
	for _, v := range ui.Views {
		quoted := make([]string, len(v.Params))
		for i, p := range v.Params {
			quoted[i] = "'" + p + "'"
		}
		line := fmt.Sprintf("  { route: '%s', params: [%s] },\n", v.Route, strings.Join(quoted, ", "))
		if len(line) > 101 {
			line = fmt.Sprintf("  {\n    route: '%s',\n    params: [%s],\n  },\n", v.Route, strings.Join(quoted, ", "))
		}
		b.WriteString(line)
	}
	b.WriteString("];\n\n")
	b.WriteString("/** The operations the forms and dialogs of the UI submit, each the id of a form of the registry (R-AGENT-010). */\n")
	b.WriteString("export const AGENT_FORMS = [\n")
	for _, f := range ui.Forms {
		b.WriteString("  '" + f.ID + "',\n")
	}
	b.WriteString("] as const;\n\n")
	b.WriteString("/** The id of a form of the registry. */\n")
	b.WriteString("export type AgentFormId = (typeof AGENT_FORMS)[number];\n\n")
	b.WriteString("/**\n * The secret members of a form's input as dotted paths, as the API document marks them (R-AGENT-005): a fill never sets them, and\n")
	b.WriteString(" * a turn's view leaves them out. `[]` stands for any item of a list, `*` for any member of a map.\n */\n")
	b.WriteString("export const AGENT_FORM_SECRETS: Readonly<Partial<Record<AgentFormId, readonly string[]>>> = {\n")
	for _, f := range ui.Forms {
		paths := ui.Secrets[f.ID]
		if len(paths) == 0 {
			continue
		}
		quoted := make([]string, len(paths))
		for i, p := range paths {
			quoted[i] = "'" + p + "'"
		}
		line := fmt.Sprintf("  %s: [%s],\n", f.ID, strings.Join(quoted, ", "))
		if len(line) > 101 {
			line = fmt.Sprintf("  %s: [\n    %s,\n  ],\n", f.ID, strings.Join(quoted, ",\n    "))
		}
		b.WriteString(line)
	}
	b.WriteString("};\n")
	return j.Bytes(), b.Bytes(), nil
}
