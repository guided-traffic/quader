package rubygems

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A remote's info file (R-GEMS-016, Q-GEMS-21): the upstream's lines as they came, in their order, then a line for each file the remote
// holds that the upstream's file no longer lists, in the stored line's form, so that a version the upstream yanked or deleted stays
// resolvable (Q-REPO-494, H-4232). A file nothing narrows is served as the upstream's bytes, so its MD5 is the one the upstream's versions
// names and Bundler keeps its copy; one with held lines or with lines a filter left out has an MD5 of its own, which Bundler asks again
// on each run and gets 304 from its ETag.
//
//	info/<name> ─▶ read, rules, exposure ─▶ Metadata(info/<name>) ─▶ the upstream's lines ─┬─ the held rows' lines ─▶ filter ─▶ ETag MD5
//	                                       404 remembered 600 s   ─▶ the held rows' lines ─┘

// infoEntry is a line of a served info file: the line as written, a part of the upstream's document or of a held row, and the file it
// names, ok false for an upstream line Quader cannot read.
type infoEntry struct {
	raw  []byte
	file listed
	ok   bool
}

// handleRemoteInfo is GET and HEAD of info/<name> on a remote (R-GEMS-015, R-GEMS-016): the upstream's file brought up to date through
// the engine (fresh 60 s, an absence remembered 600 s), with the held lines appended, less what the repository's delivery rules hold back
// and what the caller may not read. A gem the upstream does not have and the remote holds no file of, or of which the caller may read
// no line, is 404.
func (f *Format) handleRemoteInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params.Get(paramName)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	if err := formats.Undelivered(rq, name, "", rules.KindDocument); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && !view.Package(name) {
		return notFound("gem " + name)
	}
	all, err := readAccess(ctx, rq)
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: rq.Path.Path}, "")
	if err != nil {
		return err
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	var upstream []byte
	if !doc.Status.Negative {
		if upstream, err = doc.Bytes(ctx); err != nil {
			return err
		}
	}
	m := readMeter(ctx)
	defer m.Release()
	entries, err := upstreamEntries(m, name, upstream)
	if err != nil {
		return err
	}
	held, err := heldLines(ctx, st, rq.RepoRef().ID, name, entries)
	if err != nil {
		return err
	}
	if doc.Status.Negative && len(held) == 0 {
		return notFound("gem " + name)
	}
	entries = append(entries, held...)
	shown, err := shownEntries(ctx, rq, entries, all)
	if err != nil {
		return err
	}
	var body []byte
	switch {
	case len(shown) == 0 && len(entries) > 0:
		return notFound("gem " + name)
	case len(shown) == len(entries) && len(held) == 0:
		body = upstream
	default:
		body = renderEntries(shown)
	}
	return writeDoc(w, rq, mediaText, body, index.MD5(body))
}

// upstreamEntries reads the lines of an upstream's info file in their order, each as written, and charges m for them and for the file
// rendered of them; none for no file.
func upstreamEntries(m *workmem.Meter, name string, doc []byte) ([]infoEntry, error) {
	var out []infoEntry
	err := walkInfo(name, doc, func(raw []byte, l index.InfoLine, ok bool) error {
		if err := m.Add(infoLineCost + int64(len(raw))); err != nil {
			return err
		}
		e := infoEntry{raw: raw, ok: ok}
		if ok {
			e.file = listed{name: name, version: strings.Clone(l.Version), platform: strings.Clone(platformOf(l.Platform))}
		}
		out = append(out, e)
		return nil
	})
	return out, err
}

// heldLines are the lines of the files the remote holds live of the gem's spelling that the upstream's lines do not list, in RubyGems'
// order (R-GEMS-016). A file Quader did not read has none (R-GEMS-017).
func heldLines(ctx context.Context, st Store, repoID int64, name string, upstream []infoEntry) ([]infoEntry, error) {
	g, found, err := st.Gem(ctx, nil, repoID, keyOf(formats.Remote, name))
	if err != nil || !found || g.Name != name {
		return nil, err
	}
	files, err := st.Files(ctx, nil, repoID, g.Fold)
	if err != nil {
		return nil, err
	}
	listedNow := map[listed]bool{}
	for _, e := range upstream {
		if e.ok {
			listedNow[e.file] = true
		}
	}
	var held []rows.File
	for _, r := range files {
		if r.State == rows.StateLive && !r.Unread && !listedNow[listed{name: name, version: r.Version, platform: r.Platform}] {
			held = append(held, r)
		}
	}
	slices.SortStableFunc(held, func(a, b rows.File) int {
		va, ea := gemver.Parse(a.Version)
		vb, eb := gemver.Parse(b.Version)
		if ea == nil && eb == nil {
			if c := gemver.Compare(va, vb); c != 0 {
				return c
			}
		}
		return strings.Compare(a.Platform, b.Platform)
	})
	out := make([]infoEntry, len(held))
	for i, r := range held {
		out[i] = infoEntry{raw: []byte(r.Line), file: listed{name: name, version: r.Version, platform: r.Platform}, ok: true}
	}
	return out, nil
}

// shownEntries keeps the lines the caller may read and the request may see (readable): a line Quader cannot read only where nothing
// narrows the file, since no rule can be decided on it.
func shownEntries(ctx context.Context, rq *formats.Request, entries []infoEntry, all bool) ([]infoEntry, error) {
	narrowed := !all || formats.DocumentView(rq) != nil
	var files []listed
	var at []int
	for i, e := range entries {
		if e.ok {
			files, at = append(files, e.file), append(at, i)
		}
	}
	ok, err := readable(ctx, rq, files, all)
	if err != nil {
		return nil, err
	}
	keep := make([]bool, len(entries))
	for j, i := range at {
		keep[i] = ok[j]
	}
	out := make([]infoEntry, 0, len(entries))
	for i, e := range entries {
		if keep[i] || (!e.ok && !narrowed) {
			out = append(out, e)
		}
	}
	return out, nil
}

// renderEntries writes an info file of the lines given, in their order.
func renderEntries(entries []infoEntry) []byte {
	var b bytes.Buffer
	b.WriteString(index.Separator + "\n")
	for _, e := range entries {
		b.Write(e.raw)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

// platformOf is the last part of the file name a line of the compact index lists: ruby where it names none.
func platformOf(p string) string {
	if strings.TrimSpace(p) == "" {
		return gemver.Ruby
	}
	return p
}

// platformName is the platform a screen names a file by (R-GEMS-024): the last part of its file name, and for a content address, which is
// a hash and no platform (R-UI-283), builtFor, the platform its specification or its line's key platform has, "" where that is unknown.
// Three lines rubygems.org listed on 2026-12-24 write the key with an operator, "= arm64-darwin".
func platformName(part, builtFor string) string {
	if names.Address(part) {
		return strings.TrimSpace(strings.TrimPrefix(builtFor, "="))
	}
	return platformOf(part)
}
