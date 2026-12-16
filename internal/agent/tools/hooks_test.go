package tools

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The forms' fill hooks over the web's sources (R-AGENT-011, Q-AGENT-47): which forms of the registry take a fill, against the
// allowlist of the forms that do not yet, and every map of agentFill against its operation's input. It reads the .ts files of
// web/src/app (about 1,000, a few MB) once, in well under a second; no data is moved.

const (
	webSources = "../../../web/src/app"
	// withoutFill lists the forms of the registry that do not take a fill yet, one id per line; a form leaves it with its hook.
	withoutFill = "testdata/forms-without-fill.txt"
)

var (
	// agentFillCall is the helper of web/src/app/shared/agent-fill-map.ts: its first argument names the form, its second maps the
	// input's members to the form's signals.
	// It stands where a field of the form's component is initialized; a method of that name (a hook by hand) is none.
	agentFillCall = regexp.MustCompile(`=\s*agentFill\(`)
	// registerCall is a hook written by hand, AgentForms.register({ form: …, values, fill }).
	registerCall = regexp.MustCompile(`\.register\(\s*\{`)
	// openerCall is a view's opener of a dialog, which is a confirmation's hook: the confirmation itself takes the fill of
	// ConfirmDialog.
	openerCall = regexp.MustCompile(`\bregisterOpener\(`)
	// confirmationForm is the member agentForm of a confirmation's ConfirmData, as uigen reads it.
	confirmationForm = regexp.MustCompile(`\bagentForm:`)
	quotedWord       = regexp.MustCompile(`'([A-Za-z][A-Za-z0-9]*)'`)
	formMember       = regexp.MustCompile(`(?:^|[,{]\s*)form(?::\s*|\s*(?:,|$))`)
	identifier       = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
	// notDeclared are the words of an expression that name no declaration of the file.
	notDeclared = map[string]bool{"this": true, "null": true, "undefined": true, "true": true, "false": true, "as": true, "const": true, "new": true, "typeof": true}
	objectKey   = regexp.MustCompile(`^\s*(?:'([^']+)'|([A-Za-z_$][\w$]*))\s*(?::|$)`)
)

// fillHooks are the hooks the sources hold: the forms with a hook of their own, the forms a view opens, the confirmations, and the
// maps of agentFill by form.
type fillHooks struct {
	targets, openers, confirmations map[string][]string // form → files
	maps                            []fillMap
}

type fillMap struct {
	file    string
	forms   []string
	members []string
}

func readHooks(t *testing.T, forms map[string]bool) fillHooks {
	t.Helper()
	h := fillHooks{targets: map[string][]string{}, openers: map[string][]string{}, confirmations: map[string][]string{}}
	err := filepath.WalkDir(webSources, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".spec.ts") || d.Name() == "agent-fill-map.ts" {
			return err
		}
		b, err := os.ReadFile(path) // #nosec G304 -- a file of the repository
		if err != nil {
			return err
		}
		src, file := string(b), strings.TrimPrefix(filepath.ToSlash(path), "../../../")
		for _, at := range agentFillCall.FindAllStringIndex(src, -1) {
			args := arguments(src[at[1]:])
			if len(args) < 2 {
				t.Errorf("%s: agentFill without its form and its map", file)
				continue
			}
			m := fillMap{file: file, forms: formIDs(forms, src, args[0], 2), members: keys(args[1])}
			for _, f := range m.forms {
				h.targets[f] = append(h.targets[f], file)
			}
			h.maps = append(h.maps, m)
		}
		for _, at := range registerCall.FindAllStringIndex(src, -1) {
			args := arguments(src[at[1]-1:])
			if len(args) == 0 {
				continue
			}
			if expr, ok := formOf(args[0]); ok {
				for _, f := range formIDs(forms, src, expr, 2) {
					h.targets[f] = append(h.targets[f], file)
				}
			}
		}
		for _, at := range openerCall.FindAllStringIndex(src, -1) {
			if args := arguments(src[at[1]:]); len(args) > 0 {
				for _, f := range formIDs(forms, src, args[0], 2) {
					h.openers[f] = append(h.openers[f], file)
				}
			}
		}
		sc := bufio.NewScanner(strings.NewReader(src))
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			if loc := confirmationForm.FindStringIndex(sc.Text()); loc != nil {
				// uigen reads a confirmation's form as a quoted id, so the check does too.
				for _, f := range formIDs(forms, src, sc.Text()[loc[1]:], 0) {
					h.confirmations[f] = append(h.confirmations[f], file)
				}
			}
		}
		return sc.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// hooked: a form with a hook of its own, or a confirmation a view opens (the confirmation's dialog takes the fill of every
// confirmation, so its opener is its hook).
func (h fillHooks) hooked(form string) bool {
	return len(h.targets[form]) > 0 || len(h.confirmations[form]) > 0 && len(h.openers[form]) > 0
}

// TestR_AGENT_011_EveryFormTakesAFillOrIsListed: the forms of the registry without a hook are exactly the allowlist's; a form that
// gains a hook leaves the list in the same change, and one that loses its hook fails.
func TestR_AGENT_011_EveryFormTakesAFillOrIsListed(t *testing.T) {
	r, _, _ := realRegistry(t)
	forms := map[string]bool{}
	for _, f := range r.Forms() {
		forms[f.ID] = true
	}
	h := readHooks(t, forms)
	listed := readList(t)
	for id := range listed {
		if !forms[id] {
			t.Errorf("%s lists %s, which is no form of the registry", withoutFill, id)
		}
	}
	var gained, lost []string
	for _, f := range r.Forms() {
		switch {
		case h.hooked(f.ID) && listed[f.ID]:
			gained = append(gained, f.ID)
		case !h.hooked(f.ID) && !listed[f.ID]:
			lost = append(lost, f.ID+" ("+strings.Join(f.Sources, ", ")+")")
		}
	}
	if len(gained) > 0 {
		t.Errorf("these forms take a fill now; delete their lines from %s: %s", withoutFill, strings.Join(gained, ", "))
	}
	if len(lost) > 0 {
		t.Errorf("these forms take no fill (no agentFill, no register, no opener of a confirmation): %s", strings.Join(lost, "; "))
	}
	if len(h.targets) < 2 {
		t.Fatalf("the scan found %d forms with a hook: it reads the sources no more", len(h.targets))
	}
}

// TestR_AGENT_005_EveryFillMapNamesInputMembersAndNoSecret: each member of an agentFill map is a member of its operation's input
// in api/openapi.yaml (a dotted name walks into an object), of one of them for a form of several operations, and in none of them a
// secret field or an object that holds one.
func TestR_AGENT_005_EveryFillMapNamesInputMembersAndNoSecret(t *testing.T) {
	r, ops, _ := realRegistry(t)
	forms := map[string]bool{}
	for _, f := range r.Forms() {
		forms[f.ID] = true
	}
	h := readHooks(t, forms)
	if len(h.maps) == 0 {
		t.Fatal("the scan found no map of agentFill")
	}
	for _, m := range h.maps {
		if len(m.forms) == 0 {
			t.Errorf("%s: an agentFill names no form of the registry (a quoted id, or a name of the file that holds one)", m.file)
		}
		if len(m.members) == 0 {
			t.Errorf("%s: the map of agentFill(%v) names no member", m.file, m.forms)
		}
		for _, name := range m.members {
			found := false
			for _, f := range m.forms {
				o := ops[f]
				for _, s := range o.Secrets {
					if s == name || strings.HasPrefix(s, name+".") {
						t.Errorf("%s: the map of %s names %s, which is or holds the secret field %s", m.file, f, name, s)
					}
				}
				found = found || hasMember(o.full, o.full, strings.Split(name, "."))
			}
			if len(m.forms) > 0 && !found {
				t.Errorf("%s: the map of %v names %s, which no input of them in %s has", m.file, m.forms, name, apiDocument)
			}
		}
	}
}

func readList(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(withoutFill)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	var order []string
	for _, line := range strings.Split(string(b), "\n") {
		id := strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if id == "" {
			continue
		}
		if out[id] {
			t.Errorf("%s lists %s twice", withoutFill, id)
		}
		out[id] = true
		order = append(order, id)
	}
	if !sort.StringsAreSorted(order) {
		t.Errorf("%s is not sorted", withoutFill)
	}
	return out
}

// hasMember walks a schema of doc by a member's path: an object's properties, a reference into $defs, the branches of
// allOf, oneOf and anyOf.
func hasMember(doc, s map[string]any, path []string) bool {
	if len(path) == 0 {
		return true
	}
	if name := refName(s); name != "" {
		defs, _ := doc["$defs"].(map[string]any)
		d, _ := defs[name].(map[string]any)
		return hasMember(doc, d, path)
	}
	if props, ok := s["properties"].(map[string]any); ok {
		if p, ok := props[path[0]].(map[string]any); ok && hasMember(doc, p, path[1:]) {
			return true
		}
	}
	for _, k := range []string{"allOf", "oneOf", "anyOf"} {
		list, _ := s[k].([]any)
		for _, b := range list {
			if m, ok := b.(map[string]any); ok && hasMember(doc, m, path) {
				return true
			}
		}
	}
	return false
}

// arguments are the top-level arguments of the call whose "(" was just read: src starts after it (or at a "(" itself).
func arguments(src string) []string {
	src = strings.TrimPrefix(src, "(")
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '\'', '"', '`':
			i = closing(src, i)
		case '/':
			if i+1 < len(src) && src[i+1] == '/' {
				if n := strings.IndexByte(src[i:], '\n'); n > 0 {
					i += n
				} else {
					i = len(src)
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return append(out, strings.TrimSpace(src[start:i]))
			}
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(src[start:i]))
				start = i + 1
			}
		}
	}
	return out
}

// member is an object's member's value: src up to the first comma or closing brace at its own depth.
func member(src string) string {
	depth := 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '\'', '"', '`':
			i = closing(src, i)
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return src[:i]
			}
			depth--
		case ',':
			if depth == 0 {
				return src[:i]
			}
		}
	}
	return src
}

// keys are the top-level keys of an object literal.
func keys(obj string) []string {
	obj = strings.TrimSpace(obj)
	if !strings.HasPrefix(obj, "{") {
		return nil
	}
	var out []string
	for _, entry := range arguments(obj[1:]) {
		if m := objectKey.FindStringSubmatch(entry); m != nil {
			out = append(out, m[1]+m[2])
		}
	}
	return out
}

// closing is the index of the quote that closes the string opened at i.
func closing(src string, i int) int {
	q := src[i]
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case q:
			return j
		}
	}
	return len(src)
}

// formOf is the expression of a register call's member form: `form: <expr>`, or the shorthand `form` that names a variable form.
func formOf(obj string) (string, bool) {
	loc := formMember.FindStringIndex(obj)
	if loc == nil {
		return "", false
	}
	if !strings.Contains(obj[loc[0]:loc[1]], ":") {
		return "form", true
	}
	return member(obj[loc[1]:]), true
}

// declarations are the texts that declare name in src: a constant's, a variable's or a field's initializer up to its end, and the
// body of a method or a function of that name.
func declarations(src, name string) []string {
	q := regexp.QuoteMeta(name)
	value := regexp.MustCompile(`(?m)(?:\b(?:const|let|var)\s+|^\s*(?:(?:private|protected|public|readonly|static|override)\s+)*)` + q + `\s*(?::[^=;\n]+)?=[^=>]`)
	body := regexp.MustCompile(`(?m)(?:\bfunction\s+|^\s*(?:(?:private|protected|public|static|async|override)\s+)*)` + q + `\s*(?:<[^>]*>)?\([^)]*\)\s*(?::\s*[^{;]+)?\{`)
	var out []string
	for _, at := range value.FindAllStringIndex(src, -1) {
		out = append(out, statement(src[at[1]-1:], true))
	}
	for _, at := range body.FindAllStringIndex(src, -1) {
		out = append(out, statement(src[at[1]:], false))
	}
	return out
}

// statement is src up to the end of the block it stands in, or, with semicolon, up to the first semicolon at its own depth before.
func statement(src string, semicolon bool) string {
	depth := 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '\'', '"', '`':
			i = closing(src, i)
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return src[:i]
			}
			depth--
		case ';':
			if semicolon && depth == 0 {
				return src[:i]
			}
		}
	}
	return src
}

// formIDs are the forms of the registry an expression names, however the hook is called: a quoted id, a list of them, or a name
// the same file declares (a constant, a field, a method or a function that returns the id), followed through declarations depth
// steps deep.
func formIDs(forms map[string]bool, src, expr string, depth int) []string {
	var out []string
	for _, m := range quotedWord.FindAllStringSubmatch(expr, -1) {
		if forms[m[1]] {
			out = append(out, m[1])
		}
	}
	if len(out) > 0 || depth == 0 {
		return out
	}
	seen := map[string]bool{}
	for _, name := range identifier.FindAllString(quotedWord.ReplaceAllString(expr, "''"), -1) {
		if seen[name] || notDeclared[name] {
			continue
		}
		seen[name] = true
		for _, decl := range declarations(src, name) {
			out = append(out, formIDs(forms, src, decl, depth-1)...)
		}
	}
	return out
}

// TestR_AGENT_011_TheCheckReadsAFormHoweverTheHookNamesIt: the scan finds the form of a hook written as a quoted id, a list, a
// constant, a field, a method that chooses between ids, and the shorthand member form of a register call.
func TestR_AGENT_011_TheCheckReadsAFormHoweverTheHookNamesIt(t *testing.T) {
	forms := map[string]bool{"createRule": true, "replaceRule": true, "createRepositoryRule": true}
	src := `
const FORMS = ['createRule', 'replaceRule'] as const;
export class Editor {
  private readonly kind = computed(() => (this.isNew() ? 'createRule' : 'replaceRule'));
  ngOnInit(): void {
    const form = this.formId();
    this.forms.register({ form, values: () => ({}), fill: (v) => this.fill(v) }, this.destroyed);
  }
  private formId(): AgentFormId {
    if (this.repository()) return 'createRepositoryRule';
    return this.isNew() ? 'createRule' : 'replaceRule';
  }
}`
	for _, c := range []struct {
		expr string
		want []string
	}{
		{`'createRule'`, []string{"createRule"}},
		{`['createRule', 'replaceRule']`, []string{"createRule", "replaceRule"}},
		{`FORMS`, []string{"createRule", "replaceRule"}},
		{`() => this.kind()`, []string{"createRule", "replaceRule"}},
		{`this.formId()`, []string{"createRepositoryRule", "createRule", "replaceRule"}},
		{`form`, []string{"createRepositoryRule", "createRule", "replaceRule"}},
		{`this.unknown()`, nil},
	} {
		got := formIDs(forms, src, c.expr, 2)
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("formIDs(%s) = %v, want %v", c.expr, got, c.want)
		}
	}
	obj := `{ form, values: () => ({}) }`
	if expr, ok := formOf(obj); !ok || expr != "form" {
		t.Errorf("formOf(%s) = %q, %v; want the shorthand form", obj, expr, ok)
	}
	if expr, ok := formOf(`{ form: this.formId(), values }`); !ok || strings.TrimSpace(expr) != "this.formId()" {
		t.Errorf("formOf of form: this.formId() = %q, %v", expr, ok)
	}
}
