package docgen

import (
	"context"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The changelog of a collection version (R-ANS-053, Q-ANS-98). Its source is the first of: changelogs/changelog.yaml, the changelog of
// antsibull-changelog, which the generator renders as Markdown as antsibull-changelog writes it, with the titles and the order of the
// collection's changelogs/config.yaml, in the language that file writes them; CHANGELOG.md at the root, Markdown as it is; CHANGELOG.rst at
// the root, reStructuredText, which is kept as text and not rendered (the root's names are matched without regard to case). Nothing of a
// changelog is translated: it is the author's document (the owner's rule of Q-ANS-98). The Markdown reaches a browser only through the
// README renderer and its sanitizer (R-ANS-039); the rendered changelog.yaml escapes every character of an entry and of a title that
// Markdown would read, so they are text, with an entry's inline literals as code and its http and https links as links. A changelog is cut,
// never refused: at most [ChangelogSource] bytes of the member are read, and the stored body is at most [ChangelogBody] bytes, cut after
// the last whole version (or line) that fits, with Truncated set.

const (
	// ChangelogSource is the most bytes of a changelog member read.
	ChangelogSource = 4 << 20
	// ChangelogBody is the most bytes of a stored changelog: the README renderer's source bound of R-UI-008.
	ChangelogBody = 512 << 10
	// maxChangelogNodes bounds the nodes of changelog.yaml; the largest changelog of the community package of 2026 has about 8,000.
	maxChangelogNodes = 100_000
	// changelogConfigSource is the most bytes of changelogs/config.yaml read; antsibull-changelog's own is about 1 KiB.
	changelogConfigSource = 64 << 10
	// maxChangelogConfigNodes bounds the nodes of changelogs/config.yaml.
	maxChangelogConfigNodes = 10_000
)

// changelogSource and changelogBody are the bounds in force: the constants, lowered by a test.
var changelogSource, changelogBody = ChangelogSource, ChangelogBody

// The warning codes of the changelog.
const (
	CodeChangelogTooLarge = "docs_changelog_too_large"
	CodeChangelogUnread   = "docs_changelog_not_read"
)

const (
	changelogYAML       = "changelogs/changelog.yaml"
	changelogYML        = "changelogs/changelog.yml"
	changelogConfigFile = "changelogs/config.yaml"
)

// ChangelogReader is the tap that keeps the changelog members of an archive (collection.Tap) and changelogs/config.yaml, whose titles
// antsibull-changelog renders. The generator uses one for a local publish; the fill of a remote's archive uses one alone (R-ANS-053), since
// a remote's other documentation is the upstream's.
type ChangelogReader struct {
	bodies map[string][]byte
	config []byte
	warns  []rows.DocWarning
	// held is what the reader keeps or has reserved, at most max; dropped says a changelog member did not fit and was not read.
	held, max int64
	dropped   bool
	room      *room
}

// ChangelogHeld is the most bytes a reader used alone keeps: four changelog members and the configuration at their bounds. An archive
// names a changelog in a handful of places, but the root's and docs/'s names are matched without regard to case, so it can name hundreds.
const ChangelogHeld = 4*(ChangelogSource+1) + changelogConfigSource + 1

// NewChangelogReader returns an empty reader that keeps at most ChangelogHeld bytes, charged to the request ctx carries. The caller calls
// [ChangelogReader.Release] when it is done.
func NewChangelogReader(ctx context.Context) *ChangelogReader {
	return newChangelogReader(newRoom(ctx), ChangelogHeld)
}

// Release gives back what the reader is charged.
func (c *ChangelogReader) Release() { c.room.close() }

// newChangelogReader returns a reader that keeps at most held bytes; the generator's own reserves against the generator's budget and
// shares its room.
func newChangelogReader(r *room, held int64) *ChangelogReader {
	return &ChangelogReader{room: r, bodies: map[string][]byte{}, max: held}
}

// changelogKind is the kind of a changelog member: "yaml", "md", "rst", or "" for any other member. A Markdown or reStructuredText
// changelog is CHANGELOG.md or CHANGELOG.rst at the root or in docs/, the places Galaxy's importer looks (R-ANS-053, R-ANS-062); the
// root's sorts before docs/ and is read first.
func changelogKind(p string) string {
	switch p {
	case changelogYAML, changelogYML:
		return "yaml"
	}
	name, _ := strings.CutPrefix(p, "docs/")
	if strings.Contains(name, "/") {
		return ""
	}
	switch strings.ToLower(name) {
	case "changelog.md":
		return "md"
	case "changelog.rst":
		return "rst"
	}
	return ""
}

// Wants implements the tap: a changelog member, at most ChangelogSource bytes and one more to tell a longer one, and the configuration.
func (c *ChangelogReader) Wants(p string, size int64) (int64, bool) {
	n, ok := c.cap(p)
	if !ok {
		return 0, false
	}
	n = min(n, max(size, 0))
	if c.held+n > c.max {
		c.dropped = c.dropped || changelogKind(p) != ""
		return 0, false
	}
	c.held += n
	if !c.room.hold(n) {
		return 0, false // the pass ends with the guard's refusal, in Changelog
	}
	return n, true
}

// cap says whether p is a changelog member or the configuration and the most bytes of it read.
func (c *ChangelogReader) cap(p string) (int64, bool) {
	switch {
	case p == changelogConfigFile:
		return changelogConfigSource + 1, true
	case changelogKind(p) == "":
		return 0, false
	}
	return int64(changelogSource) + 1, true
}

// Take implements the tap.
func (c *ChangelogReader) Take(p string, body []byte) {
	switch {
	case p == changelogConfigFile:
		c.config = body
	case changelogKind(p) != "":
		c.bodies[p] = body
	}
}

// Warnings are what the last Changelog left out.
func (c *ChangelogReader) Warnings() []rows.DocWarning { return c.warns }

// Seen says that the archive has a changelog member at all, read or not: an archive without one is warned of at its import (R-ANS-062),
// one whose changelog could not be read has the warning of that.
func (c *ChangelogReader) Seen() bool { return len(c.bodies) > 0 || c.dropped }

// Changelog builds the changelog of the collection named collection ("<namespace>.<name>"); nil when the archive holds none that can be
// read. The error is the memory guard's refusal alone.
func (c *ChangelogReader) Changelog(collection string) (*rows.DocChangelog, error) {
	c.warns = nil
	for _, kind := range []string{"yaml", "md", "rst"} {
		names := make([]string, 0, 1)
		for p := range c.bodies {
			if changelogKind(p) == kind {
				names = append(names, p)
			}
		}
		sort.Strings(names)
		for _, p := range names {
			out := c.one(p, kind, collection)
			if c.room.err != nil {
				return nil, c.room.err
			}
			if out != nil {
				return out, nil
			}
		}
	}
	return nil, c.room.err
}

func (c *ChangelogReader) warn(p, code, msg string) {
	c.warns = append(c.warns, rows.DocWarning{Path: p, Code: code, Message: msg})
}

func (c *ChangelogReader) one(p, kind, collection string) *rows.DocChangelog {
	defer c.room.drop(c.room.mark())
	body := c.bodies[p]
	over := int64(len(body)) > int64(changelogSource)
	if over {
		body = body[:changelogSource]
	}
	if !utf8.Valid(body) && !over {
		c.warn(p, CodeFileNotUTF8, "the changelog is not UTF-8")
		return nil
	}
	if kind != "yaml" {
		format := rows.DocFormatMarkdown
		if kind == "rst" {
			format = rows.DocFormatText
		}
		text, cut := cutLines(storedtext.Clean(validPrefix(body)), changelogBody)
		return &rows.DocChangelog{Source: p, Format: format, Body: text, Truncated: over || cut}
	}
	if over {
		c.warn(p, CodeChangelogTooLarge, "the changelog is larger than 4 MiB and is not read")
		return nil
	}
	n, err := c.room.parseYAMLWithin(string(body), maxChangelogNodes)
	if err != nil {
		c.warn(p, CodeYAMLRefused, err.Error())
		return nil
	}
	md, cut, ok := renderChangelog(n, collection, c.room.readChangelogConfig(c.config))
	if !ok {
		c.warn(p, CodeChangelogUnread, "the changelog has no releases")
		return nil
	}
	return &rows.DocChangelog{Source: p, Format: rows.DocFormatMarkdown, Body: md, Truncated: cut}
}

// validPrefix is the longest prefix of b that is valid UTF-8 (a cut member may end inside a character).
func validPrefix(b []byte) string {
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size == 1 {
			return string(b[:i])
		}
		i += size
	}
	return string(b)
}

// cutLines cuts s after the last whole line within max bytes.
func cutLines(s string, max int) (string, bool) {
	if len(s) <= max {
		return s, false
	}
	s = s[:max]
	if i := strings.LastIndexByte(s, '\n'); i > 0 {
		s = s[:i+1]
	}
	return validPrefix([]byte(s)), true
}

// changelogDefaultSections are antsibull-changelog's DEFAULT_SECTIONS: the categories, in order, with their titles, of a collection whose
// changelogs/config.yaml has no sections.
var changelogDefaultSections = [...][2]string{
	{"major_changes", "Major Changes"},
	{"minor_changes", "Minor Changes"},
	{"breaking_changes", "Breaking Changes / Porting Guide"},
	{"deprecated_features", "Deprecated Features"},
	{"removed_features", "Removed Features (previously deprecated)"},
	{"security_fixes", "Security Fixes"},
	{"bugfixes", "Bugfixes"},
	{"known_issues", "Known Issues"},
}

// changelogConfig is what antsibull-changelog's rendering takes from changelogs/config.yaml: the key and title of the release summary
// (prelude_section_name, prelude_section_title), the key of the category it never renders (trivial_section_name) and the categories with
// their titles, in order (sections, which replace the defaults). A changelog is rendered with the titles the collection's own tooling
// writes, in the language that tooling writes them (the owner's rule of Q-ANS-98).
type changelogConfig struct {
	prelude, preludeTitle, trivial string
	sections                       [][2]string
}

// readChangelogConfig reads changelogs/config.yaml; a file that is absent, past its bound or not readable gives antsibull-changelog's
// defaults, and nothing in it is a reason to refuse the changelog.
func (r *room) readChangelogConfig(body []byte) changelogConfig {
	out := changelogConfig{prelude: "release_summary", preludeTitle: "Release Summary", trivial: "trivial", sections: changelogDefaultSections[:]}
	if body == nil || len(body) > changelogConfigSource || !utf8.Valid(body) {
		return out
	}
	n, err := r.parseYAMLWithin(string(body), maxChangelogConfigNodes)
	if err != nil {
		return out
	}
	for key, to := range map[string]*string{"prelude_section_name": &out.prelude, "prelude_section_title": &out.preludeTitle, "trivial_section_name": &out.trivial} {
		if s := strings.TrimSpace(text(member(n, key))); s != "" {
			*to = s
		}
	}
	if s := sectionsOf(member(n, "sections"), out.prelude); len(s) > 0 {
		out.sections = s
	}
	return out
}

// sectionsOf reads the sections of changelogs/config.yaml as antsibull-changelog accepts them: a list of pairs of a key and a title, or a
// mapping of key to title; a key twice, the prelude's key, an empty key or title is left out.
func sectionsOf(n *yamlNode, prelude string) [][2]string {
	var out [][2]string
	seen := map[string]bool{prelude: true}
	add := func(key, title string) {
		title = strings.TrimSpace(title)
		if key != "" && title != "" && !seen[key] {
			seen[key] = true
			out = append(out, [2]string{key, title})
		}
	}
	switch {
	case n == nil:
	case n.Kind == sequenceKind:
		for _, p := range n.Content {
			if p.Kind == sequenceKind && len(p.Content) >= 2 {
				add(text(p.Content[0]), text(p.Content[1]))
			}
		}
	case n.Kind == mappingKind:
		keys, vals := pairs(n)
		for i, k := range keys {
			add(k, text(vals[i]))
		}
	}
	return out
}

// renderChangelog renders the releases of changelog.yaml, the newest first, with the titles of cfg; ok is false when there are none.
func renderChangelog(n *yamlNode, collection string, cfg changelogConfig) (md string, truncated, ok bool) {
	versions, rels := pairs(member(n, "releases"))
	if len(versions) == 0 {
		return "", false, false
	}
	order := make([]int, len(versions))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return newer(versions[order[a]], versions[order[b]]) })
	var b strings.Builder
	for _, i := range order {
		sec := storedtext.Clean(release(versions[i], rels[i], collection, cfg)) // before it is measured: the column counts bytes
		if b.Len()+len(sec) > changelogBody {
			if b.Len() == 0 {
				sec, _ = cutLines(sec, changelogBody)
				b.WriteString(sec)
			}
			return b.String(), true, true
		}
		b.WriteString(sec)
	}
	return b.String(), false, true
}

// newer orders two versions of the changelog, the higher first: semantic versions by precedence, before anything that is none, which is
// ordered by its text.
func newer(a, b string) bool {
	va, ea := version.Parse(a)
	vb, eb := version.Parse(b)
	switch {
	case ea == nil && eb == nil:
		return version.Compare(va, vb) > 0
	case ea == nil:
		return true
	case eb == nil:
		return false
	}
	return a > b
}

// release renders one release as antsibull-changelog does: its heading, the summary, the categories of the configuration in its order and
// with its titles, and the plugins, modules and other objects it added. A category the configuration does not list, which
// antsibull-changelog leaves out, follows by its key, so nothing of the changelog is lost; the one it never renders (trivial) is left out.
func release(ver string, rel *yamlNode, collection string, cfg changelogConfig) string {
	var b strings.Builder
	b.WriteString("## v" + mdText(ver) + "\n\n")
	// The categories by name, each with the value of its first key, read in one pass: a lookup per key was quadratic in them.
	keys, vals := pairs(member(rel, "changes"))
	first := make(map[string]*yamlNode, len(keys))
	for i, k := range keys {
		if _, seen := first[k]; !seen {
			first[k] = vals[i]
		}
	}
	if s := text(first[cfg.prelude]); s != "" {
		b.WriteString("### " + mdText(cfg.preludeTitle) + "\n\n" + mdInline(s) + "\n\n")
	}
	done := map[string]bool{cfg.prelude: true, cfg.trivial: true}
	for _, s := range cfg.sections {
		done[s[0]] = true
		list(&b, "### "+mdText(s[1]), textList(first[s[0]]))
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !done[k] {
			done[k] = true
			list(&b, "### "+mdText(title(k)), textList(first[k]))
		}
	}
	types, plugins := pairs(member(rel, "plugins"))
	if len(types) > 0 {
		var p strings.Builder
		for _, i := range sortedIndex(types) {
			list(&p, "#### "+mdText(title(types[i])), added(plugins[i], collection))
		}
		if p.Len() > 0 {
			b.WriteString("### New Plugins\n\n" + p.String())
		}
	}
	list(&b, "### New Modules", added(member(rel, "modules"), collection))
	kinds, objects := pairs(member(rel, "objects"))
	for _, i := range sortedIndex(kinds) {
		list(&b, "### New "+mdText(title(kinds[i]))+"s", added(objects[i], collection))
	}
	return b.String()
}

func sortedIndex(names []string) []int {
	out := make([]int, len(names))
	for i := range out {
		out[i] = i
	}
	sort.SliceStable(out, func(a, b int) bool { return names[out[a]] < names[out[b]] })
	return out
}

// list writes a heading and a list of Markdown lines, nothing when the list is empty.
func list(b *strings.Builder, heading string, items []string) {
	if len(items) == 0 {
		return
	}
	b.WriteString(heading + "\n\n")
	for _, it := range items {
		b.WriteString("- " + mdInline(it) + "\n")
	}
	b.WriteString("\n")
}

// added is the list of the plugins, modules or objects a release added, as "<collection>.<name> - <description>".
func added(n *yamlNode, collection string) []string {
	if n == nil || n.Kind != sequenceKind {
		return nil
	}
	var out []string
	for _, e := range n.Content {
		name := text(member(e, "name"))
		if name == "" {
			continue
		}
		line := name
		if collection != "" {
			line = collection + "." + name
		}
		if d := text(member(e, "description")); d != "" {
			line += " - " + d
		}
		out = append(out, line)
	}
	return out
}

// title is a key as a heading: underscores as spaces, the first letter upper case.
func title(k string) string {
	k = strings.ReplaceAll(k, "_", " ")
	if k == "" {
		return k
	}
	return strings.ToUpper(k[:1]) + k[1:]
}

// mdPunct are the characters an entry's text escapes: every ASCII punctuation Markdown or HTML reads, so the text stays text.
const mdPunct = "\\`*_{}[]<>()#+-.!|~&\"'=:;$%^?@,/"

// mdText escapes every ASCII punctuation character of s.
func mdText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 && strings.ContainsRune(mdPunct, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// mdInline is the text of a changelog entry as Markdown (Q-ANS-98): its lines joined, a reStructuredText literal (“x“ or `x`) a code
// span, a link `text <url>`_ to an http or https URL a link, a role such as :ref:`text <target>` its text, a bare http or https URL an
// autolink, and every other character escaped.
func mdInline(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case s[i] == '`':
			end, out := backquoted(s, i)
			b.WriteString(out)
			i = end
		case s[i] == ':' && roleAt(s, i) > 0:
			i = roleAt(s, i)
		case strings.HasPrefix(s[i:], "http://") || strings.HasPrefix(s[i:], "https://"):
			u := bareURL(s[i:])
			b.WriteString("<" + u + ">")
			i += len(u)
		default:
			_, size := utf8.DecodeRuneInString(s[i:])
			b.WriteString(mdText(s[i : i+size]))
			i += size
		}
	}
	return b.String()
}

// roleAt returns the index of the backquote after a role name that starts at i (":ref:`"), or 0 when none starts there.
func roleAt(s string, i int) int {
	j := i + 1
	for j < len(s) && (s[j] >= 'a' && s[j] <= 'z' || s[j] == '-' || s[j] == '_') {
		j++
	}
	if j == i+1 || j+1 >= len(s) || s[j] != ':' || s[j+1] != '`' {
		return 0
	}
	return j + 1
}

// backquoted reads the reStructuredText construct that starts with the backquote at i and returns the index after it and its Markdown.
func backquoted(s string, i int) (int, string) {
	if strings.HasPrefix(s[i:], "``") {
		if end := strings.Index(s[i+2:], "``"); end >= 0 {
			return i + 2 + end + 2, codeSpan(s[i+2 : i+2+end])
		}
		return i + 2, mdText("``")
	}
	end := strings.IndexByte(s[i+1:], '`')
	if end < 0 {
		return i + 1, mdText("`")
	}
	inner := s[i+1 : i+1+end]
	next := i + 1 + end + 1
	for next < len(s) && s[next] == '_' {
		next++
	}
	if lt := strings.LastIndex(inner, "<"); lt >= 0 && strings.HasSuffix(inner, ">") {
		txt, target := strings.TrimSpace(inner[:lt]), inner[lt+1:len(inner)-1]
		if httpURL(target) && !strings.ContainsAny(target, "<>") {
			if txt == "" {
				txt = target
			}
			return next, "[" + mdText(txt) + "](<" + target + ">)"
		}
		return next, mdText(txt)
	}
	return next, codeSpan(inner)
}

// codeSpan is s as a Markdown code span, fenced by one more backquote than the longest run in it.
func codeSpan(s string) string {
	longest, run := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	return fence + " " + s + " " + fence
}

// bareURL is the URL at the start of s: to the first space or angle bracket, without trailing punctuation and without a closing
// parenthesis it does not open.
func bareURL(s string) string {
	end := strings.IndexAny(s, " <>`")
	if end < 0 {
		end = len(s)
	}
	u := s[:end]
	// The parentheses are counted once: counting them again per character stripped was quadratic.
	opened, closed := strings.Count(u, "("), strings.Count(u, ")")
	for len(u) > 0 {
		last := u[len(u)-1]
		switch {
		case last == ')' && opened < closed:
			closed--
		case strings.IndexByte(".,;:!?'\"", last) < 0:
			return u
		}
		u = u[:len(u)-1]
	}
	return u
}
