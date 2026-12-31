package cargo

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A remote's index file (R-CARGO-015, R-CARGO-016, Q-CARGO-18): the upstream's lines as they came and, appended, the line of every
// version the remote holds that the upstream's file no longer lists, so that a Cargo.lock that pinned it keeps resolving.
//
//	upstream's file (stored, fresh 600 s)   a 1.0.0 ⏎ a 1.1.0 (yanked) ⏎
//	the remote's rows (live)                a 0.9.0 ⏎ a 1.0.0 ⏎
//	served                                  a 1.0.0 ⏎ a 1.1.0 (yanked) ⏎ a 0.9.0 ⏎   less what the rules hold back and the caller may not read

// maxIndexLines is the most lines of an index file a remote reads (Q-ARCH-1588): crates.io's longest found, swc_core's, has 1,520 [V-live].
// A variable so that a unit test passes it with a few lines.
var maxIndexLines = 100_000

// indexLineCost is what a kept line costs beside its text, with the slices and maps its caller makes of it, an estimate from their sizes;
// chargeStep is how much is charged at a time.
const (
	indexLineCost = 512
	chargeStep    = 64 << 10
)

// readMeter charges what a reader of an index file keeps to the replica's memory guard; the caller releases it when it is done with the
// lines.
func readMeter(ctx context.Context) *workmem.Meter { return workmem.NewMeter(ctx, chargeStep) }

// upstreamLine is one line of an upstream's index file: its bytes as they came, without their "\n" and a part of the document, and what the
// remote reads of it.
type upstreamLine struct {
	raw []byte
	// name is the crate's name as the line spells it, vers the version as published, versionCanon its canonical version.
	name, vers, versionCanon string
	cksum                    [32]byte
	yanked                   bool
}

// stored is the line as a version's row keeps it and a client reads it, with its "\n"; a copy.
func (l upstreamLine) stored() []byte { return append(bytes.Clone(l.raw), '\n') }

// indexFill is what PrepareFill hands OnFill of an index file: the crate and the file's lines.
type indexFill struct {
	canonical, lname string
	lines            []upstreamLine
}

// errFound ends the walk of a caller that has the line it looked for.
var errFound = errors.New("cargo: the walk of an index file found its line")

// walkIndex hands the lines of an upstream's index file of the lower-case name lname to fn, in the file's order (R-CARGO-016,
// Q-CARGO-49): a line is read when it is one of that crate, the name in any case, a version of R-CARGO-005 and a cksum of 64 hexadecimal
// digits, as Cargo needs every line it reads to be. A line that is not is left out, alone: the crate's other versions stay served, and
// Cargo, which skips a line it cannot parse, resolves as it would against the upstream. A file of which no line is read is no index file,
// 502 upstream_error, and the stored file stays; so is one of more than maxIndexLines, counted before the first line is read, a refusal of
// Quader's own (remote-curation.md R-CUR-034). A file of no line is read as none.
func walkIndex(doc []byte, lname string, fn func(upstreamLine) error) error {
	at, read := 0, false
	why, first := "", 0
	err := untrusted.WalkText(bytes.TrimSuffix(doc, []byte("\n")), "\n", maxIndexLines, func(raw []byte) error {
		at++
		if len(bytes.TrimSpace(raw)) == 0 {
			return nil
		}
		l, bad := readLine(raw, lname)
		if bad != "" {
			if why == "" {
				why, first = bad, at
			}
			return nil
		}
		read = true
		return fn(l)
	})
	_, over := errs.BoundIs(err, errs.BoundUpstreamDocumentLines)
	switch {
	case errors.Is(err, errFound):
		return nil
	case over:
		return notAnIndex(names.IndexPath(lname), "it has more than "+strconv.Itoa(maxIndexLines)+" lines, the most a Cargo remote reads", errs.WithCause(err))
	case err != nil:
		return err
	case !read && why != "":
		return notAnIndex(names.IndexPath(lname), "line "+strconv.Itoa(first)+" "+why)
	}
	return nil
}

// readIndex keeps every line walkIndex reads, and charges m for each and for the file written of it. The lines hold doc.
func readIndex(m *workmem.Meter, doc []byte, lname string) ([]upstreamLine, error) {
	var out []upstreamLine
	err := walkIndex(doc, lname, func(l upstreamLine) error {
		if err := m.Add(indexLineCost + int64(len(l.raw)+len(l.name)+len(l.vers)+len(l.versionCanon))); err != nil {
			return err
		}
		out = append(out, l)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// findLine is the line of a version in an index file, by the name as the .crate's path spells it and the version as published, and ends the
// walk there; found is false for a version the file does not list.
func findLine(doc []byte, name, v string) (line upstreamLine, found bool, err error) {
	err = walkIndex(doc, strings.ToLower(name), func(l upstreamLine) error {
		if l.name != name || l.vers != v {
			return nil
		}
		line, found = l, true
		return errFound
	})
	return line, found, err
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
		raw: raw, name: l.Name, vers: l.Vers, versionCanon: v.Canon(), cksum: sum, yanked: l.Yanked,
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
	m := readMeter(ctx)
	defer m.Release()
	var lines []upstreamLine
	if !doc.Status.Negative {
		b, err := doc.Bytes(ctx)
		if err != nil {
			return err
		}
		if lines, err = readIndex(m, b, lname); err != nil {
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
			body.WriteByte('\n')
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
		out = append(out, upstreamLine{raw: bytes.TrimSuffix(h.Line, []byte("\n")), name: h.Name, vers: h.Version, versionCanon: vc})
	}
	return out
}
