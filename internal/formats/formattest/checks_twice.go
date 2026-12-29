package formattest

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckTrashTwice is check 36 (storage.md R-STOR-022, R-STOR-023, Q-STOR-857, Q-STOR-858, Q-ARCH-1548): a file that was deleted twice comes
// back whole, and the purge of one deletion takes nothing of another. What a content case of the class local seeds is stored, trashed and
// stored again in a fresh Host; then the two deletions are purged and restored in each order of twiceHistories, and the repository has
// to end as the same history without the detour ends: the same items, versions, attributes and properties, the same answers of the routes
// and the same facts of the package page. A format that refuses to store the coordinates again while they lie in the trash can answers
// so: the refusal must then leave the deletion as it was, whole for a restore. One that takes them stores Fixture.Again instead, with the
// same bytes and with other ones. A version's files deleted apart are held to the same rule. In process, bytes, a tenth of a second.
const CheckTrashTwice Check = 36

// AgainFixture are the two stores of check 36: First and Second each store the same coordinates (a package and its version, a tag, a path)
// through the format's own publish, with different content. It is required of a format that stores the coordinates of a deleted file
// again, and of one whose content cases seed rows no publish wrote. Second may be refused, which is then the answer the check holds the
// format to.
type AgainFixture struct {
	First, Second func(h *Host) error
}

// twiceHistory is a detour through the trash can and the history without it that ends the same.
type twiceHistory struct{ detour, plain []string }

// twiceHistories are the histories of check 36, in the steps of [twice.step].
func twiceHistories() []twiceHistory {
	return []twiceHistory{
		{[]string{"store", "trash", "again", "trash", "purge 1", "restore 2"}, []string{"again", "trash", "restore 1"}},
		{[]string{"store", "trash", "again", "trash", "purge 2", "restore 1"}, []string{"store", "trash", "restore 1"}},
		{[]string{"store", "trash", "again", "purge 1"}, []string{"again"}},
		{[]string{"store", "trash", "again", "delete", "restore 1"}, []string{"store", "trash", "restore 1"}},
		{[]string{"store", "trash", "again", "trash", "purge 1", "purge 2"}, []string{"again", "trash", "purge 1"}},
	}
}

// refusedHistories are those of a format that refuses the second store.
func refusedHistories() []twiceHistory {
	return []twiceHistory{
		{[]string{"store", "trash", "refused", "restore 1"}, []string{"store", "trash", "restore 1"}},
		{[]string{"store", "trash", "refused", "purge 1"}, []string{"store", "trash", "purge 1"}},
	}
}

// apartHistories delete the first file of a version and its others apart: whether the one deletion is purged before or after the other is
// restored makes no difference (standAlone).
func apartHistories() []twiceHistory {
	return []twiceHistory{
		{[]string{"store", "trash first", "trash others", "purge 1", "restore 2"}, []string{"store", "trash first", "trash others", "restore 2", "purge 1"}},
		{[]string{"store", "trash first", "trash others", "purge 2", "restore 1"}, []string{"store", "trash first", "trash others", "restore 1", "purge 2"}},
	}
}

// twiceCase is one thing stored twice, and the paths whose answers count.
type twiceCase struct {
	name         string
	store, again func(h *Host) error
	paths        []string
}

// trashTwice is check 36.
func (r *run) trashTwice() {
	if !slices.Contains(r.d.Classes, formats.Local) || r.d.SystemOnly {
		r.res.Skipped = "the format has no local repository whose files a user deletes and restores"
		return
	}
	var cases []twiceCase
	var paths []string
	for _, c := range r.fx.Content {
		if c.Remote != nil || c.Seed == nil || c.Method != "" && c.Method != http.MethodGet || c.Status >= http.StatusMultipleChoices {
			continue
		}
		cases = append(cases, twiceCase{name: c.Name, store: c.Seed, again: c.Seed, paths: []string{c.Path}})
		paths = append(paths, c.Path)
	}
	a := r.fx.Again
	if a != nil {
		cases = []twiceCase{
			{name: "the same bytes", store: a.First, again: a.First, paths: paths},
			{name: "other bytes", store: a.First, again: a.Second, paths: paths},
		}
	}
	stored, taken := 0, false
	for _, c := range cases {
		n, again := r.twiceCase(c)
		stored, taken = stored+n, taken || again
		if len(r.res.Failures) > 0 {
			return // the content cases share their seeds: the first that fails says what the others would repeat
		}
	}
	switch {
	case a == nil && taken:
		r.failf("%s: the format stores the coordinates of a deleted file again, and its fixture has no Again, which stores them with other bytes", CheckTrashTwice)
	case stored == 0:
		r.failf("%s: no case of the class local stores a file, so nothing was deleted twice", CheckTrashTwice)
	}
}

// twiceCase holds one case to the histories and returns how many files it stored and whether the format took them again after a deletion.
func (r *run) twiceCase(c twiceCase) (int, bool) {
	probe := r.twice(c)
	if err := probe.walk("store", "trash"); err != nil {
		r.failf("%s: %s: %v", CheckTrashTwice, c.name, err)
		return 0, false
	}
	if len(probe.ops) == 0 {
		return 0, false // the case stores nothing: a document of an empty repository
	}
	histories, again := twiceHistories(), true
	if err := c.again(probe.h); err != nil {
		if !takenAnswer(err) {
			r.failf("%s: %s: stored again after its deletion: %v", CheckTrashTwice, c.name, err)
			return probe.files, false
		}
		histories, again = refusedHistories(), false
	}
	for _, y := range histories {
		r.sameEnd(c, y)
	}
	if r.standAlone(c) {
		for _, y := range apartHistories() {
			r.sameEnd(c, y)
		}
	}
	return probe.files, again
}

// standAlone reports whether a case stores a version whose first file and whose others each hold it without the other: a version open for
// files, not an artifact with its signature or its documentation, whose version goes with the artifact.
func (r *run) standAlone(c twiceCase) bool {
	for _, half := range []string{"trash first", "trash others"} {
		t := r.twice(c)
		if err := t.walk("store"); err != nil || len(t.parts) < 2 {
			return false
		}
		if err := t.walk(half); err != nil || len(t.h.LiveVersionFiles(t.open)) == 0 {
			return false
		}
		t.h.mu.Lock()
		gone := t.h.vers[t.open].trashed
		t.h.mu.Unlock()
		if gone {
			return false
		}
	}
	return true
}

// takenAnswer reports whether a store answered that the coordinates are taken, by the error's kind or by the status a route answered.
func takenAnswer(err error) bool {
	return errs.KindOf(err) == errs.Conflict || regexp.MustCompile(`\b(400|403|409|422)\b`).MatchString(err.Error())
}

// sameEnd walks a history and its plain one and compares where they end.
func (r *run) sameEnd(c twiceCase, y twiceHistory) {
	var ends [2]string
	for i, steps := range [][]string{y.plain, y.detour} {
		t := r.twice(c)
		if err := t.walk(steps...); err != nil {
			r.failf("%s: %s: %s: %v", CheckTrashTwice, c.name, strings.Join(steps, ", "), err)
			return
		}
		ends[i] = t.state() + r.answers(t.h, c.paths) + r.pageFacts(t.h)
	}
	if ends[0] != ends[1] {
		r.failf("%s: %s: %s: the repository does not end as after %s:\n%s", CheckTrashTwice, c.name, strings.Join(y.detour, ", "),
			strings.Join(y.plain, ", "), lineDiff(ends[1], ends[0]))
	}
}

// twice is one history at work: ops are its trash operations in their order, files the number of files the first store left, and parts the
// files of open, the first version of the store that has more than one.
type twice struct {
	h     *Host
	c     twiceCase
	ops   []int64
	files int
	open  formats.VersionID
	parts []string
}

// twice starts a history. Every history's Host stores at the same time: a document may carry the checksum of another that names the publish
// times, as the versions file of RubyGems does of each gem's info file, or leave out a time equal to the one before it, as Composer's
// minified document does, and [timeless] finds neither. With the wall clock two histories that end the same differed whenever a second
// began between them. A twin that keeps times takes them from the same clock ([Clocked]).
func (r *run) twice(c twiceCase) *twice {
	at := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	return &twice{h: r.hostWith(formats.Local, func(o *HostOptions) { o.Now = func() time.Time { return at } }), c: c}
}

func (t *twice) walk(steps ...string) error {
	for _, s := range steps {
		if err := t.step(s); err != nil {
			return fmt.Errorf("%s: %w", s, err)
		}
	}
	return nil
}

func (t *twice) step(s string) error {
	verb, arg, _ := strings.Cut(s, " ")
	live := t.live()
	switch s {
	case "store":
		err := t.c.store(t.h)
		t.files = len(t.live())
		t.findOpen()
		return err
	case "again":
		return t.c.again(t.h)
	case "refused":
		if err := t.c.again(t.h); err == nil {
			return fmt.Errorf("the second store passed, and was refused before")
		}
		return nil
	case "delete":
		return t.h.Remove(context.Background(), nil, "delete", live...)
	case "trash first":
		live = t.parts[:min(1, len(t.parts))]
	case "trash others":
		live = t.parts[min(1, len(t.parts)):]
	}
	if verb == "trash" {
		return t.trash(live)
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 1 || n > len(t.ops) {
		return fmt.Errorf("the history has no deletion %q: %d were made", arg, len(t.ops))
	}
	op := map[int64]bool{t.ops[n-1]: true}
	if verb == "purge" {
		return t.h.purge(context.Background(), nil, op)
	}
	return t.h.restore(context.Background(), nil, func() []*itemRec { return t.h.trashed(op) })
}

// findOpen notes the first version, by its number of the row, that has more than one file.
func (t *twice) findOpen() {
	t.h.mu.Lock()
	defer t.h.mu.Unlock()
	for id := range t.h.vers {
		if live, _ := t.h.filesOf(id); len(live) > 1 && (t.open == 0 || id < t.open) {
			t.open, t.parts = id, live
		}
	}
}

// trash moves the paths to the trash can in one operation and notes it; nothing live is no deletion.
func (t *twice) trash(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	if err := t.h.Remove(context.Background(), nil, "trash", paths...); err != nil {
		return err
	}
	t.h.mu.Lock()
	defer t.h.mu.Unlock()
	var op int64
	for _, rec := range t.h.byID {
		op = max(op, rec.op)
	}
	t.ops = append(t.ops, op)
	return nil
}

func (t *twice) live() []string {
	var out []string
	for p := range t.h.livePaths() {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// state are the generic rows the history left, a line each: the items, live and in the trash can, with their version and properties, and
// the versions with their lead item and attributes.
func (t *twice) state() string {
	h := t.h
	h.mu.Lock()
	defer h.mu.Unlock()
	where := func(gone bool) string {
		if gone {
			return "in the trash can"
		}
		return "live"
	}
	name := func(id formats.VersionID) string {
		v, ok := h.vers[id]
		if !ok || v.deleted {
			return "none"
		}
		return h.pkgByID[v.pkg].name + " " + v.version + " " + where(v.trashed)
	}
	var out []string
	for id, rec := range h.byID {
		if rec.removed && rec.op == 0 {
			continue
		}
		props, _ := json.Marshal(h.props[id]) //nolint:errchkjson // a map of strings
		scripts, texts := h.scriptsOf(rec)
		out = append(out, fmt.Sprintf("item %s %s, %x, version %s, properties %s, scripts %s %+v", rec.ref.Path, where(rec.removed), rec.digests.SHA256[:4],
			name(rec.version), props, scripts, texts))
	}
	for id, v := range h.vers {
		if v.deleted {
			continue
		}
		lead := "none"
		if it, ok := h.byID[v.lead]; ok {
			lead = it.ref.Path
		}
		out = append(out, fmt.Sprintf("version %s, shown as %s, lead %s, attributes %s", name(id), v.display, lead, v.attrs))
	}
	slices.Sort(out)
	return timeless([]byte(strings.Join(out, "\n"))) + "\n"
}

// answers are what the format's routes answer at the paths.
func (r *run) answers(h *Host, paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
		if err != nil {
			fmt.Fprintf(&b, "GET %s: %v\n", p, err)
			continue
		}
		fmt.Fprintf(&b, "GET %s: %d %s\n%s\n", p, resp.Code, resp.Header().Get("Content-Type"), timeless(resp.Body.Bytes()))
	}
	return b.String()
}

// pageFacts are what the package page shows of every live version: the versions and tags the repository serves and each one's description.
func (r *run) pageFacts(h *Host) string {
	a := r.f.View()
	if a == nil {
		return ""
	}
	h.mu.Lock()
	byPackage := map[string][]formats.ViewVersion{}
	for id, v := range h.vers {
		if !v.trashed && !v.deleted {
			n := h.pkgByID[v.pkg].name
			byPackage[n] = append(byPackage[n], formats.ViewVersion{ID: id, Repo: h.ref, Package: n, Version: v.version})
		}
	}
	h.mu.Unlock()
	var out []string
	add := func(what string, v any, err error) {
		b, jerr := json.Marshal(v)
		out = append(out, fmt.Sprintf("%s: %s %v %v", what, timeless(b), err, jerr))
	}
	for pkg, vs := range byPackage {
		stored, err := a.Stored(context.Background(), h, formats.StoredQuery{Repo: h.ref, Package: pkg, Limit: len(vs) + 1, Tags: true})
		add("page of "+pkg, stored, err)
		data, err := a.Describe(context.Background(), h, vs, formats.ViewSummary|formats.ViewDetails|formats.ViewReadme|formats.ViewFacts, func(string) bool { return true })
		for _, v := range vs {
			add("page of "+pkg+" "+v.Version, data[v.ID], err)
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

// clock are the times an answer may carry, in the spellings the formats' documents have: a format, or the twin of its store, may read the wall
// clock, and two histories read it at two times.
var clock = regexp.MustCompile(`\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:?\d\d)?|[A-Z][a-z]{2}, \d\d [A-Z][a-z]{2} \d{4} \d\d:\d\d:\d\d( UTC| GMT| [+-]\d{4})?|\b1[6-9]\d{8}(\d{3})?(\.\d+)?\b|\b20\d{12}\b`)

// writes is a document's counter of the package's changes, which the detour's own changes raise.
var writes = regexp.MustCompile(`"rev":\d+`)

// timeless is a document without its times and its counter of changes, a gzip stream unpacked first. Of a binary one (a signed registry file, an RDS, a compressed
// shard) only that it is one is kept: its times and its signature stand in it as bytes no pattern finds, and the format's other documents,
// the rows and the page name the same versions.
func timeless(b []byte) string {
	if zr, err := gzip.NewReader(bytes.NewReader(b)); err == nil {
		if d, err := io.ReadAll(io.LimitReader(zr, 1<<20)); err == nil {
			b = d
		}
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "<binary>"
	}
	return writes.ReplaceAllString(clock.ReplaceAllString(string(b), "<time>"), `"rev":<writes>`)
}

// lineDiff lists the lines only one of two texts has, at most 12 of each.
func lineDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	only := func(sign string, a, b []string) (out []string) {
		for _, l := range a {
			if !slices.Contains(b, l) && len(out) < 12 {
				out = append(out, sign+l[:min(len(l), 400)])
			}
		}
		return out
	}
	d := append(only("  it has    ", g, w), only("  it misses ", w, g)...)
	if len(d) == 0 {
		return "  the same lines, another number of them"
	}
	return strings.Join(d, "\n")
}
