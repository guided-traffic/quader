package docgen

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// The converter of the Ansible markup of a documentation string to HTML (R-ANS-039, Q-ANS-59). Every character of the text is escaped before it
// is written; the macros only decide which fixed tags surround the escaped text. The caller still runs the result through the Host's
// sanitizer, so the converter is not the one weak point.
//
// The links to the documentation itself (R-ANS-048, Q-ANS-94): M(), P(), O() and RV() become links only to what the version's own tree
// holds, and the address is built here from the names that were found, never taken from the text. An address is page-relative:
// "?doc=<type>/<name>" opens an entry, "#parameter-<path>" and "#return-<path>" an option or a return value of the entry that is open, and
// the two together one of another entry; an option of a role's entry point is "#parameter-<entry point>--<path>" (R-ANS-052). A reference
// to another collection the reader may read here is the same address behind the path of that collection's page,
// "/projects/<project>/packages/ansible/<namespace>.<name>" (R-ANS-048); one to ansible.builtin is the public documentation's page of the
// entry, an https address. [PageLink] is the grammar of exactly the relative addresses; the sanitizer of the operations keeps a relative
// link only when it matches.

// MarkupVersion is the version of what the converter makes of a text. It is raised with every change of its output or of [PageLink]: the
// documentation is converted on every read, so nothing stored changes with it; the sanitized prose is cached under a key that names it, and
// the public catalogue of a Bastion, which keeps the converted pages, renders them again when it changes (bastion.md R-BAS-124).
const MarkupVersion = 3

// MaxMarkupInput is the longest text one conversion reads; more is cut (R-ANS-039).
const MaxMarkupInput = 64 << 10

// maxMarkupDepth is how deeply emphasis macros nest before the rest is text.
const maxMarkupDepth = 4

// linkRel is the rel of every link the converter makes.
const linkRel = "nofollow noopener noreferrer"

// Links is what the converter knows of the page a text is shown on (R-ANS-048): the collection, the entry the text belongs to, the names the
// version's tree holds and the option and return value paths of the entry. A nil *Links makes no link to the documentation.
type Links struct {
	// Collection is the full name of the collection, "<namespace>.<name>".
	Collection string
	// Entries reports whether the tree of the version holds the entry; nil holds none.
	Entries func(typ, name string) bool
	// Options and Returns are the paths of the entry's own options (with their aliases) and return values, as [OptionPath] spells them.
	Options, Returns map[string]bool
	// EntryPoint is the entry point of a role whose prose this is (R-ANS-052), "" for a plugin: an option's anchor is then
	// "parameter-<entry point>--<path>", as the documentation site spells it.
	EntryPoint string
	// Collections returns the project whose page of another collection, "<namespace>.<name>", the reference links to, when the reader
	// may read that collection here (R-ANS-048); ok is false for one it may not read. nil links to no other collection. ansible.builtin is
	// never asked: it links to the public documentation.
	Collections func(collection string) (project string, ok bool)
}

// BuiltinCollection is the collection of ansible-core, which no Galaxy serves; a reference to it links to [BuiltinDocs] (R-ANS-048).
const BuiltinCollection = "ansible.builtin"

// BuiltinDocs is the address of ansible.builtin's pages in the public documentation, read on 2026-12-05: an entry is
// "<name>_<type>.html", and its options and return values carry the anchors of R-ANS-048.
const BuiltinDocs = "https://docs.ansible.com/projects/ansible/latest/collections/ansible/builtin/"

// CollectionPage is the address of the page of a collection in a project, "/projects/<project>/packages/ansible/<namespace>.<name>"; ""
// when the project key or the collection's name is outside its grammar (R-ANS-048).
func CollectionPage(project, collection string) string {
	if !projectKey.MatchString(project) || !collectionName.MatchString(collection) {
		return ""
	}
	return "/projects/" + project + "/packages/ansible/" + collection
}

// SplitCollection splits a full name, "<namespace>.<name>.<entry>", into its collection and the entry's name; ok is false when the
// collection's name is outside its grammar or the entry's name is missing.
func SplitCollection(full string) (collection, name string, ok bool) {
	ns, rest, ok1 := strings.Cut(full, ".")
	coll, name, ok2 := strings.Cut(rest, ".")
	if !ok1 || !ok2 || name == "" || !collectionName.MatchString(ns+"."+coll) {
		return "", "", false
	}
	return ns + "." + coll, name, true
}

// Target is the address of the entry a full name of the type names (R-ANS-048): one of this collection's tree, the entry on the
// page of another collection the reader may read here, or the public documentation's page of an ansible.builtin plugin; "" for none.
// The address is built from names that matched their grammars, never taken from the text.
func (l *Links) Target(full, typ string) string {
	if l == nil {
		return ""
	}
	if name, ok := l.Entry(full, typ); ok {
		return EntryDoc(typ, name)
	}
	coll, name, ok := SplitCollection(full)
	if !ok || coll == l.Collection || len(name) > rows.MaxDocNameLength || !entryName.MatchString(name) || !entryType.MatchString(typ) {
		return ""
	}
	if coll == BuiltinCollection {
		// ansible-core has no roles; a role of it has no page.
		if typ == "role" {
			return ""
		}
		return BuiltinDocs + name + "_" + typ + ".html"
	}
	if l.Collections == nil {
		return ""
	}
	project, ok := l.Collections(coll)
	page := CollectionPage(project, coll)
	if !ok || page == "" {
		return ""
	}
	return page + EntryDoc(typ, name)
}

// EntryPointAnchor is the anchor of an option of a role's entry point without its "parameter-": "<entry point>--<path>" (R-ANS-052).
func EntryPointAnchor(entryPoint, path string) string { return entryPoint + "--" + path }

// Entry reports whether a full name such as ns.coll.mount names an entry of the type in this collection's tree, and returns its name.
func (l *Links) Entry(full, typ string) (string, bool) {
	if l == nil || l.Entries == nil || l.Collection == "" || !strings.HasPrefix(full, l.Collection+".") {
		return "", false
	}
	name := strings.TrimPrefix(full, l.Collection+".")
	if !entryName.MatchString(name) || !entryType.MatchString(typ) || !l.Entries(typ, name) {
		return "", false
	}
	return name, true
}

// own is the set of paths of the entry's options (O) or return values (RV).
func (l *Links) own(macro string) map[string]bool {
	switch {
	case l == nil:
		return nil
	case macro == "RV":
		return l.Returns
	}
	return l.Options
}

var (
	entryType = regexp.MustCompile(`^[a-z_]{1,32}$`)
	entryName = regexp.MustCompile(`^[a-z_][a-z0-9_]*(\.[a-z_][a-z0-9_]*)*$`)
	pathSeg   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	// projectKey is the grammar of qname.ValidProjectKey, which this leaf package may not import; collectionName that of a collection's
	// namespace and name, as the generator reads them (validName).
	projectKey     = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}[a-z0-9]$`)
	collectionName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,63}\.[a-z_][a-z0-9_]{0,63}$`)
	pageLink       = regexp.MustCompile(`^(/projects/[a-z][a-z0-9-]{0,30}[a-z0-9]/packages/ansible/[a-z_][a-z0-9_]{0,63}\.[a-z_][a-z0-9_]{0,63}\?doc=[a-z_]{1,32}/[a-z_][a-z0-9_.]{0,255}|\?doc=[a-z_]{1,32}/[a-z_][a-z0-9_.]{0,255})?(#(parameter|return)-[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*)?$`)
)

// maxPageLink is the longest page-relative address: a collection's page, an entry and a path of 12 names of 128 characters.
const maxPageLink = 2304

// EntryDoc is the page-relative address of an entry: "?doc=<type>/<name>".
func EntryDoc(typ, name string) string { return "?doc=" + typ + "/" + name }

// PageLink reports whether href is one of the relative addresses the converter makes (Q-ANS-94): an entry, an option or a return value of
// the open entry, or both; or an entry, with or without its option or return value, on the page of another collection (R-ANS-048). The
// sanitizer of the documentation operations keeps a relative link only when it is one.
func PageLink(href string) bool {
	return href != "" && len(href) <= maxPageLink && pageLink.MatchString(href)
}

// OptionPath is the path of an option or a return value in the markup's spelling, "a.b[].c", as the anchor spells it, "a/b/c"; "" when a
// part is no plain name. The UI builds the same path from the names of the nested lists (R-ANS-048).
func OptionPath(spelled string) string {
	parts := strings.Split(strings.ReplaceAll(spelled, "[]", ""), ".")
	if len(parts) > 12 {
		return ""
	}
	for _, p := range parts {
		if !pathSeg.MatchString(p) {
			return ""
		}
	}
	return strings.Join(parts, "/")
}

// RenderMarkup converts the Ansible markup of a documentation string to HTML: I(x) emphasis, B(x) strong, C(x), V(x), E(x) and R(text,ref)
// code, U(url) and L(text,url) a link when the URL is http or https and the text otherwise, HORIZONTALLINE a rule, and the backslash
// escapes of the markup. M(x), P(x), O(x) and RV(x) are code, inside a link to the entry, the option or the return value when links finds
// it (R-ANS-048). A macro that does not close, or nests deeper than 4, is text. The input is cut at [MaxMarkupInput] bytes. The caller
// sanitizes the result with the policy of R-UI-008.
func RenderMarkup(text string, links *Links) string {
	var b strings.Builder
	r := newRenderer(&b, cut(text))
	r.links = links
	r.run(0, len(r.src), 0)
	return b.String()
}

// PlainText is the text of a documentation string without its markup: the content of every macro, no tags. It builds the search text of an
// entry.
func PlainText(text string) string {
	var b strings.Builder
	r := newRenderer(&b, cut(text))
	r.plain = true
	r.run(0, len(r.src), 0)
	return b.String()
}

func cut(s string) string {
	if len(s) <= MaxMarkupInput {
		return s
	}
	s = s[:MaxMarkupInput]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s
}

// renderer converts one cut text, src. Every scan of src, the one of run and the one of a macro's argument, skips the character after a
// backslash and starts at 0 or after a parenthesis that is not escaped, so all of them read the same characters as escaped: where an
// argument closes depends only on where it opens, and [pairParens] finds it for every opening parenthesis in one pass. A conversion is
// therefore linear in the length of src (R-ANS-039); scanning ahead from every macro that never closes was quadratic.
type renderer struct {
	out   *strings.Builder
	src   string
	plain bool
	links *Links
	// opens are the positions of the parentheses that are not escaped, ascending; nested[k] is the position of the parenthesis that closes
	// opens[k] when the parentheses between count, first[k] of the first one that is not escaped; -1 for none.
	opens, nested, first []int
}

func newRenderer(out *strings.Builder, src string) *renderer {
	r := &renderer{out: out, src: src}
	r.pairParens()
	return r
}

// pairParens finds, in one pass, where the argument of every opening parenthesis closes: with the parentheses inside counted (a stack) and
// at the first closing one (every opening one since the last closing one closes there).
func (r *renderer) pairParens() {
	var stack []int
	pending := 0
	for i := 0; i < len(r.src); i++ {
		switch r.src[i] {
		case '\\':
			i++
		case '(':
			stack = append(stack, len(r.opens))
			r.opens = append(r.opens, i)
			r.nested = append(r.nested, -1)
			r.first = append(r.first, -1)
		case ')':
			if n := len(stack); n > 0 {
				r.nested[stack[n-1]] = i
				stack = stack[:n-1]
			}
			for ; pending < len(r.opens); pending++ {
				r.first[pending] = i
			}
		}
	}
}

// closing returns the position of the parenthesis that closes the argument opened at open, before limit: the one that balances it with nest,
// the first one without. The caller has read open as a parenthesis that is not escaped.
func (r *renderer) closing(open, limit int, nest bool) (int, bool) {
	k, found := slices.BinarySearch(r.opens, open)
	if !found {
		return 0, false
	}
	at := r.first[k]
	if nest {
		at = r.nested[k]
	}
	if at < 0 || at >= limit {
		return 0, false
	}
	return at, true
}

// macroTag returns the tag of a macro ("" for the macros that write a link or text only) and whether its argument is literal text.
func macroTag(name string) (tag string, code, ok bool) {
	switch name {
	case "I":
		return "em", false, true
	case "B":
		return "strong", false, true
	case "C", "O", "V", "RV", "M", "P", "R", "E":
		return "code", true, true
	case "U", "L":
		return "", true, true
	}
	return "", false, false
}

func (r *renderer) text(s string) {
	if r.plain {
		r.out.WriteString(s)
		return
	}
	r.out.WriteString(html.EscapeString(s))
}

// run writes src[from:to], finding the macros in it. depth is the nesting of emphasis macros. The argument of a macro is the text up to the
// first closing parenthesis that is not escaped; with nest the parentheses inside count, so an emphasis macro can hold another macro and a
// URL can hold parentheses.
func (r *renderer) run(from, to, depth int) {
	s := r.src
	i, last := from, from
	flush := func(end int) {
		if end > last {
			r.text(unescapeMarkup(s[last:end]))
		}
	}
	for i < to {
		c := s[i]
		if c == '\\' {
			i += 2
			continue
		}
		if !isUpper(c) || i > from && isWordByte(s[i-1]) {
			i++
			continue
		}
		j := i
		for j < to && isUpper(s[j]) {
			j++
		}
		name := s[i:j]
		if name == "HORIZONTALLINE" && (j >= to || !isWordByte(s[j])) {
			flush(i)
			if r.plain {
				r.out.WriteByte(' ')
			} else {
				r.out.WriteString("<hr>")
			}
			i, last = j, j
			continue
		}
		tag, code, ok := macroTag(name)
		if !ok || j >= to || s[j] != '(' {
			i = j
			continue
		}
		closeAt, closed := r.closing(j, to, !code || name == "U" || name == "L" || name == "R")
		if !closed || !code && depth >= maxMarkupDepth {
			i = j
			continue
		}
		flush(i)
		r.macro(name, tag, code, j+1, closeAt, depth)
		i, last = closeAt+1, closeAt+1
	}
	flush(to)
}

// macro writes the macro name whose argument is src[from:to].
func (r *renderer) macro(name, tag string, code bool, from, to, depth int) {
	arg := r.src[from:to]
	switch name {
	case "R", "L":
		text, ref := splitArgument(arg)
		if name == "R" {
			r.wrap("code", unescapeMarkup(text))
			return
		}
		url := strings.TrimSpace(unescapeMarkup(ref))
		if r.plain || !httpURL(url) {
			r.text(unescapeMarkup(text))
			return
		}
		r.out.WriteString(`<a href="` + html.EscapeString(url) + `" rel="` + linkRel + `">`)
		r.text(unescapeMarkup(text))
		r.out.WriteString("</a>")
	case "U":
		url := strings.TrimSpace(unescapeMarkup(arg))
		if r.plain || !httpURL(url) {
			r.text(url)
			return
		}
		r.out.WriteString(`<a href="` + html.EscapeString(url) + `" rel="` + linkRel + `">`)
		r.text(url)
		r.out.WriteString("</a>")
	case "M", "P", "O", "RV":
		href, shown := r.reference(name, unescapeMarkup(arg))
		if r.plain || href == "" {
			r.wrap("code", shown)
			return
		}
		if strings.HasPrefix(href, BuiltinDocs) {
			// The public documentation is another site: the link carries the rel of every link that leaves Quader.
			r.out.WriteString(`<a href="` + html.EscapeString(href) + `" rel="` + linkRel + `">`)
		} else {
			r.out.WriteString(`<a href="` + html.EscapeString(href) + `">`)
		}
		r.wrap("code", shown)
		r.out.WriteString("</a>")
	default:
		if code {
			r.wrap(tag, unescapeMarkup(arg))
			return
		}
		if !r.plain {
			r.out.WriteString("<" + tag + ">")
		}
		r.run(from, to, depth+1)
		if !r.plain {
			r.out.WriteString("</" + tag + ">")
		}
	}
}

// reference resolves the target of M(), P(), O() or RV() against the links (R-ANS-048). It returns the address, "" for none, and the text
// that is shown: the full name for M(ns.coll.mount) and P(ns.coll.env#lookup), what follows the entry for O(ns.coll.x#module:opt=value),
// and the argument for O(opt=value) and RV(key).
func (r *renderer) reference(macro, text string) (href, shown string) {
	switch macro {
	case "M":
		return r.links.Target(text, "module"), text
	case "P":
		full, typ, found := strings.Cut(text, "#")
		if !found {
			return "", text
		}
		return r.links.Target(full, typ), full
	}
	anchor := "parameter-"
	if macro == "RV" {
		anchor = "return-"
	}
	if rest, ok := strings.CutPrefix(text, "ignore:"); ok {
		return "", rest
	}
	full, rest, other := strings.Cut(text, "#")
	if !other {
		key, _, _ := strings.Cut(text, "=")
		if p := OptionPath(key); p != "" && r.links.own(macro)[p] {
			if ep := r.links.EntryPoint; ep != "" && macro == "O" {
				p = EntryPointAnchor(ep, p)
			}
			return "#" + anchor + p, text
		}
		return "", text
	}
	typ, opt, ok := strings.Cut(rest, ":")
	if !ok {
		return "", text
	}
	if typ == "role" {
		return r.roleOption(macro, full, opt)
	}
	key, _, _ := strings.Cut(opt, "=")
	if p, page := OptionPath(key), r.links.Target(full, typ); page != "" && p != "" {
		return page + "#" + anchor + p, opt
	}
	return "", opt
}

// roleOption resolves O(ns.coll.role#role:entry:option) (R-ANS-052): a link to the option's anchor on the role's page when the tree
// holds the role, or another collection the reader may read here holds it (R-ANS-048), and the entry point is a plain name; the shown text is
// entry:option, as the documentation site shows it.
func (r *renderer) roleOption(macro, full, opt string) (href, shown string) {
	ep, key, ok := strings.Cut(opt, ":")
	key, _, _ = strings.Cut(key, "=")
	page := r.links.Target(full, "role")
	if p := OptionPath(key); macro == "O" && ok && page != "" && p != "" && pathSeg.MatchString(ep) {
		return page + "#parameter-" + EntryPointAnchor(ep, p), opt
	}
	return "", opt
}

func (r *renderer) wrap(tag, text string) {
	if r.plain {
		r.text(text)
		return
	}
	r.out.WriteString("<" + tag + ">")
	r.text(text)
	r.out.WriteString("</" + tag + ">")
}

// splitArgument splits "text,ref" at the first comma that is not escaped.
func splitArgument(arg string) (text, ref string) {
	for i := 0; i < len(arg); i++ {
		switch arg[i] {
		case '\\':
			i++
		case ',':
			return arg[:i], arg[i+1:]
		}
	}
	return arg, ""
}

// unescapeMarkup removes the backslash of the escapes of the markup: \\, \(, \), \, and a backslash before any other character stays.
func unescapeMarkup(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte(`\(),`, s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// httpURL reports whether u is an absolute http or https URL without white space or control characters.
func httpURL(u string) bool {
	l := strings.ToLower(u)
	if !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") || len(u) <= len("http://") {
		return false
	}
	for _, c := range u {
		if c <= ' ' || c == 0x7f {
			return false
		}
	}
	return true
}

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }
func isWordByte(c byte) bool {
	return isUpper(c) || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_'
}
