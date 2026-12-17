package cargo

import (
	"bytes"
	"context"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// A remote's index file (R-CARGO-015, R-CARGO-016, Q-CARGO-18): the upstream's lines as they came and, appended, the line of every
// version the remote holds that the upstream's file no longer lists, so that a Cargo.lock that pinned it keeps resolving.
//
//	upstream's file (stored, fresh 600 s)   a 1.0.0 ⏎ a 1.1.0 (yanked) ⏎
//	the remote's rows (live)                a 0.9.0 ⏎ a 1.0.0 ⏎
//	served                                  a 1.0.0 ⏎ a 1.1.0 (yanked) ⏎ a 0.9.0 ⏎   less what the rules hold back and the caller may not read

// upstreamLine is one line of an upstream's index file: its bytes as they came, with their "\n", and what the remote reads of it.
type upstreamLine struct {
	raw []byte
	// name is the crate's name as the line spells it, vers the version as published, versionCanon its canonical version.
	name, vers, versionCanon string
	cksum                    [32]byte
	yanked                   bool
}

// indexFill is what PrepareFill hands OnFill of an index file: the crate and the file's lines.
type indexFill struct {
	canonical, lname string
	lines            []upstreamLine
}

// readIndex reads an upstream's index file of the lower-case name lname (R-CARGO-016, Q-CARGO-49): a line is read when it is one of
// that crate, the name in any case, a version of R-CARGO-005 and a cksum of 64 hexadecimal digits, as Cargo needs every line it reads
// to be. A line that is not is left out, alone: the crate's other versions stay served, and Cargo, which skips a line it cannot parse,
// resolves as it would against the upstream. A file of which no line is read is no index file, 502 upstream_error, and the stored file
// stays. A file of no line is read as none.
func readIndex(doc []byte, lname string) ([]upstreamLine, error) {
	var out []upstreamLine
	why, first := "", 0
	for i, raw := range bytes.Split(doc, []byte("\n")) {
		if len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		l, bad := readLine(raw, lname)
		if bad != "" {
			if why == "" {
				why, first = bad, i
			}
			continue
		}
		out = append(out, l)
	}
	if len(out) == 0 && why != "" {
		return nil, notAnIndex(names.IndexPath(lname), lineNumber(first)+" "+why)
	}
	return out, nil
}

// readLine reads one line of the index file of lname, or says why it is no line of that crate.
func readLine(raw []byte, lname string) (upstreamLine, string) {
	l, err := index.ParseLine(raw)
	if err != nil {
		return upstreamLine{}, "is no line of the Book's index format"
	}
	if strings.ToLower(l.Name) != lname || names.Valid(l.Name) != nil {
		return upstreamLine{}, "names another crate"
	}
	v, err := semver.Parse(l.Vers)
	if err != nil {
		return upstreamLine{}, "names no version"
	}
	var sum [32]byte
	if n, err := hex.Decode(sum[:], []byte(l.Cksum)); err != nil || n != len(sum) || len(l.Cksum) != 2*len(sum) {
		return upstreamLine{}, "has no SHA-256 as its cksum"
	}
	return upstreamLine{
		raw: append(bytes.Clone(raw), '\n'), name: l.Name, vers: l.Vers, versionCanon: v.Canon(), cksum: sum, yanked: l.Yanked,
	}, ""
}

// handleRemoteIndex is GET and HEAD of a remote's `<dir>/<lname>` (R-CARGO-015, R-CARGO-016): the stored upstream file (fresh,
// revalidated, or the last one stored), the held lines appended, less the versions the delivery rules hold back and the ones the caller
// may not read. A crate the rules do not deliver answers their refusal before the upstream is asked; one the upstream does not have, or
// of which nothing is left, is 404.
func (f *Format) handleRemoteIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	canonical, lname := rq.Params.Get(paramName), rq.Params.Get(paramCrate)
	target := formats.Target{Package: canonical, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if err := formats.Undelivered(rq, canonical, "", rules.KindDocument); err != nil {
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
	cacheStatus := errs.WithHeader("Cache-Status", doc.Status.Header)
	var lines []upstreamLine
	if !doc.Status.Negative {
		b, err := doc.Bytes(ctx)
		if err != nil {
			return err
		}
		if lines, err = readIndex(b, lname); err != nil {
			return err
		}
	}
	all, err := withHeld(ctx, st, rq.RepoRef().ID, canonical, lname, lines)
	if err != nil {
		return err
	}
	vs := make([]listed, len(all))
	for i, l := range all {
		vs[i] = listed{canonical: canonical, name: l.name, version: l.vers}
	}
	ok, err := readable(ctx, rq, vs, false)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	for i, l := range all {
		if ok[i] {
			body.Write(l.raw)
		}
	}
	if body.Len() == 0 {
		return errs.NotFoundBecause("the registry holds no crate "+lname, cacheStatus)
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	return writeDoc(w, rq, mediaIndex, body.Bytes(), time.Time{})
}

// withHeld appends the lines of the versions the remote holds that the upstream's file does not list (Q-CARGO-18, R-REPO-079): a
// stored .crate is served whatever the upstream deleted since, so its line stays in the file. Only the lines of the file's spelling
// count; a held line keeps the yank the remote last recorded.
func withHeld(ctx context.Context, st Store, repoID int64, canonical, lname string, lines []upstreamLine) ([]upstreamLine, error) {
	held, err := st.Lines(ctx, nil, repoID, canonical)
	if err != nil {
		return nil, err
	}
	return appendHeld(lines, held, lname), nil
}

// appendHeld appends to an upstream's lines the remote's rows of the spelling lname whose versions the lines do not list.
func appendHeld(lines []upstreamLine, held []rows.Line, lname string) []upstreamLine {
	if len(held) == 0 {
		return lines
	}
	listed := make(map[string]bool, len(lines))
	for _, l := range lines {
		listed[l.versionCanon] = true
	}
	out := lines
	for _, h := range held {
		vc := semver.Canon(h.Version)
		if listed[vc] || strings.ToLower(h.Name) != lname {
			continue
		}
		listed[vc] = true
		out = append(out, upstreamLine{raw: h.Line, name: h.Name, vers: h.Version, versionCanon: vc})
	}
	return out
}
