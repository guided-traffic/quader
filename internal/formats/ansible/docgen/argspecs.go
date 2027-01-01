package docgen

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The argument specs of a role (R-ANS-052, Q-ANS-97): ansible-doc documents a role by the entry points of its argument specs, read from the
// first of meta/argument_specs.yml, .yaml and .json and meta/main.yml, .yaml and .json that exists (ansible-core's RoleMixin, the order of
// C.YAML_FILENAME_EXTENSIONS), under the key argument_specs. Each entry point has a short description, a description and options, whose
// nested options are written as options (not suboptions); the generator shapes an entry point like a plugin's documentation, so the screens
// draw its options with the same tables. The file is YAML read under the refusals of every other YAML the generator reads, except that an
// anchor and a plain alias are expanded within the same bounds (parseYAMLExpanded); nothing in it is evaluated, and a role whose specs cannot
// be read keeps its README and has no entry points, with a warning and its code in the entry (DocEntry.OptionsRefused). A remote's documentation is the upstream's, which has no entry points,
// so an ArchiveTextsReader reads the specs of a collection's roles from the archive it caches (RoleSpecs).

// argSpecFiles are the files below a role's meta/ that can hold its argument specs, in the order ansible-doc tries them.
var argSpecFiles = [...]string{"argument_specs.yml", "argument_specs.yaml", "argument_specs.json", "main.yml", "main.yaml", "main.json"}

// argSpecFile reports whether a role's member below meta/ is one of argSpecFiles.
func argSpecFile(name string) bool {
	for _, f := range argSpecFiles {
		if name == f {
			return true
		}
	}
	return false
}

// entryPointKeys are the text members of an entry point that are kept as they are.
var entryPointKeys = [...]string{"version_added", "version_added_collection"}

// entryPoints reads the argument specs of a role of the collection, a file that cannot be read with a warning. refused is the code of specs
// that could not be read, "" for a role that has none or whose specs were read.
func (g *Generator) entryPoints(role string, w *searchWords) (eps []any, short, refused string) {
	files, dir := g.roleSpecs[role], "roles/"+role+"/meta/"
	eps, short, warn := g.room.readEntryPoints(files, g.lim.File, w)
	if warn != nil {
		g.warns.add(dir+warn.Path, warn.Code, warn.Message)
		return nil, "", refusedSpecs(warn, files[warn.Path])
	}
	for _, f := range argSpecFiles {
		if _, have := files[f]; !have {
			continue
		}
		if g.cutPaths[dir+f] && namesSpecs(f, nil) {
			refused = CodeBudgetExhausted // its warning is from Wants
		}
		break
	}
	return eps, short, refused
}

// refusedSpecs is the code of a file that could not be read where it holds the argument specs of its role; body is what is there of it.
func refusedSpecs(w *rows.DocWarning, body []byte) string {
	if w == nil || !namesSpecs(w.Path, body) {
		return ""
	}
	return w.Code
}

// namesSpecs reports whether one of argSpecFiles holds argument specs as far as that is known without reading it: meta/main, which every
// role has, does when its text names the key.
func namesSpecs(file string, body []byte) bool {
	return strings.HasPrefix(file, "argument_specs.") || bytes.Contains(body, []byte("argument_specs"))
}

// readEntryPoints reads the argument specs of one role from files, the bodies of those of argSpecFiles it has: the shaped entry points, in
// the order of the file, and the short description of the role, which is main's or else the first entry point's. No entry point is a role
// without argument specs; refused says why a file that is there, named by its Path, was not read. The file ansible-doc reads is the first
// there is, so a nil body, a file that did not fit and has its warning, ends the search as an empty one does.
func (r *room) readEntryPoints(files map[string][]byte, maxFile int64, w *searchWords) (eps []any, short string, refused *rows.DocWarning) {
	for _, f := range argSpecFiles {
		body, have := files[f]
		if !have {
			continue
		}
		if int64(len(body)) > maxFile {
			return nil, "", &rows.DocWarning{Path: f, Code: CodeFileTooLarge, Message: "the argument specs of the role are larger than the bound of a file"}
		}
		n, err := r.parseYAMLExpanded(string(body))
		if err != nil {
			return nil, "", &rows.DocWarning{Path: f, Code: CodeYAMLRefused, Message: err.Error()}
		}
		names, specs := pairs(member(n, "argument_specs"))
		main := false
		for i, name := range names {
			ep, s := entryPoint(name, specs[i], w)
			if ep == nil {
				continue
			}
			eps = append(eps, ep)
			if name == "main" || !main && len(eps) == 1 {
				short, main = s, name == "main"
			}
		}
		return eps, short, nil
	}
	return nil, "", nil
}

// entryPoint shapes one entry point; nil when its spec is not a mapping.
func entryPoint(name string, n *yamlNode, w *searchWords) (map[string]any, string) {
	if n == nil || n.Kind != mappingKind {
		return nil, ""
	}
	ep := map[string]any{"name": name}
	w.add(name)
	short := plainShort(text(member(n, "short_description")))
	if short != "" {
		ep["short_description"] = short
		w.add(PlainText(short))
	}
	for _, f := range entryPointKeys {
		if v := text(member(n, f)); v != "" {
			ep[f] = v
		}
	}
	for _, f := range []string{"description", "notes", "requirements", "author"} {
		if v := textList(member(n, f)); v != nil {
			ep[f] = v
		}
	}
	for _, d := range textList(member(n, "description")) {
		w.add(PlainText(d))
	}
	if o := optionList(member(n, "options"), w, 0, "options"); o != nil {
		ep["options"] = o
	}
	if s := seeAlso(member(n, "seealso")); s != nil {
		ep["seealso"] = s
	}
	if a := member(n, "attributes"); a != nil && a.Kind == mappingKind {
		ep["attributes"] = generic(a, 0)
	}
	return ep, short
}

// RoleSpecs are the roles with argument specs, in the order of their names, each as Build shapes its entry and within the bounds of an entry
// and a version (R-ANS-052). A role whose specs could not be read has its name and the code of the refusal: its entry stays the upstream's.
func (g *Generator) RoleSpecs() []rows.RoleSpecs {
	var out []rows.RoleSpecs
	var total int64
	for _, name := range slices.Sorted(maps.Keys(g.roleSpecs)) {
		e := g.role(name)
		if g.room.err != nil {
			return nil
		}
		if !e.HasDocs && e.OptionsRefused == "" {
			continue
		}
		if e.OptionsRefused != "" {
			e.SearchText = "" // of the name, by which the upstream's entry is found
		}
		total += int64(len(e.Doc) + len(e.SearchText) + len(e.ShortDescription))
		if total > g.lim.BytesPerVersion || int64(len(out)) >= g.lim.EntriesPerVersion {
			return out
		}
		out = append(out, rows.RoleSpecs{Name: name, Short: e.ShortDescription, Doc: e.Doc, SearchText: e.SearchText, Refused: e.OptionsRefused})
	}
	return out
}

// roleDoc is the stored documentation of a role with argument specs: doc_strings with the entry points in doc.entry_points.
func roleDoc(eps []any) ([]byte, error) {
	blob, err := json.Marshal(map[string]any{"doc": map[string]any{"entry_points": eps}, "return": nil, "examples": nil, "metadata": nil})
	return storedtext.JSON(blob), err
}

// roleMember returns the role and the file of a member roles/<role>/meta/<file>; ok is false for any other member.
func roleMember(segs []string) (role, file string, ok bool) {
	if len(segs) != 4 || segs[0] != "roles" || segs[2] != "meta" || !argSpecFile(segs[3]) {
		return "", "", false
	}
	return segs[1], segs[3], true
}
