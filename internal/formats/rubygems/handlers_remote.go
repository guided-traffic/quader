package rubygems

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The answers of a remote beyond info (R-GEMS-015, R-GEMS-016): versions, names and the specs files served as stored, a .rz and a .gem
// fetched once and kept.
//
//	versions, names, specs ─▶ read scope ─▶ Metadata ─▶ 404 remembered │ as stored: ETag, Repr-Digest, Range (Bundler's tail)
//	                                                                   │ a caller or a rule that narrows names: filtered while sent
//	quick/…/<full>.gemspec.rz ─▶ read ─▶ Artifact (immutable)
//	gems/<full>.gem          ─▶ read ─▶ Artifact: BeforeArtifact's checksum held (R-GEMS-017); a HEAD is a probe (R-GEMS-018)

// remoteFilter decides a caller's read of a document of many names on a remote (R-GEMS-015, Q-GEMS-43): nil for a caller who reads every
// gem of the repository through a request nothing narrows, the refusal of the path for one who reads no gem, and otherwise the filter of
// names, the caller's read of each by name and the exposure and delivery rules of the request on the name (serveFiltered decides the
// versions). The request returned is the one
// the handler goes on with: for a caller with a filter one whose fetch of the document decides the populate check anywhere in the
// repository (formats.Request.WithRepositoryFill), since its grants name gems, not the document.
func remoteFilter(ctx context.Context, rq *formats.Request) (*formats.Request, func(string) bool, error) {
	repo := rq.Repo.Name
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{repo})
	if err != nil {
		return nil, nil, err
	}
	view := formats.DocumentView(rq)
	switch scope.Shape(repo) {
	case formats.ReadAll:
		if view == nil {
			return rq, nil, nil
		}
		return rq, view.Package, nil
	case formats.ReadRows:
		return rq.WithRepositoryFill(), func(name string) bool { return scope.MayRead(repo, name, "") && (view == nil || view.Package(name)) }, nil
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return nil, nil, err
	}
	return nil, nil, notFound("gem the caller may read")
}

// handleRemoteIndex is GET and HEAD of versions, names and a specs file on a remote (R-GEMS-015, R-GEMS-016): the upstream's document
// brought up to date through the engine (versions by its tail) and served as stored, with its ETag, its Repr-Digest and a Range, so a
// Bundler client reads only the tail it lacks. A caller whose names are filtered, or an endpoint that exposes a part, is served versions
// and names with the lines of the names and the versions it may not see left out while they are sent, without ETag, Repr-Digest and
// Range, and no specs file, whose Marshal the format does not read (Q-GEMS-4, Q-GEMS-43). A remote with delivery rules serves its build
// (handleBuilt, R-GEMS-020).
func (f *Format) handleRemoteIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, contentType string) error {
	frq, keep, err := remoteFilter(ctx, rq)
	if err != nil {
		return err
	}
	if keep != nil && rq.Path.Path != pathVersions && rq.Path.Path != pathNames {
		return errs.NotFoundBecause("a remote's specs files are served to a caller who may read every gem of it, through no rule that " +
			"narrows the gems; Bundler and gem install read the compact index")
	}
	doc, err := frq.Host.Remote().Metadata(ctx, frq, formats.Path{Path: rq.Path.Path}, "")
	if err != nil {
		return err
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	if doc.Status.Negative {
		return notFound("file " + rq.Path.Path)
	}
	if keep == nil {
		return serveStored(ctx, w, rq, doc, contentType)
	}
	return serveFiltered(ctx, w, rq, doc, keep)
}

// serveStored answers a stored document as it is (R-GEMS-016): its ETag, the hex of its SHA-256, and its Repr-Digest, 304 to an
// If-None-Match that names the ETag, and one range of it where the request asks one, as Bundler asks the tail of versions it lacks
// (`Range: bytes=<size-1>-`); an If-Range that names another ETag, and more than one range, are answered whole. The document is opened
// before the status is sent, so a stored object that is lost answers 503, not a cut body.
func serveStored(ctx context.Context, w http.ResponseWriter, rq *formats.Request, doc *formats.RemoteDocument, contentType string) error {
	etag := `"` + hex.EncodeToString(doc.Digest[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", docCacheControl)
	h.Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(doc.Digest[:])+":")
	h.Set("Accept-Ranges", "bytes")
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	spec := rq.Header.Get("Range")
	if ir := rq.Header.Get("If-Range"); ir != "" && strings.TrimPrefix(strings.TrimSpace(ir), "W/") != etag {
		spec = ""
	}
	off, n, partial, ok := byteRange(spec, doc.Size)
	if !ok {
		h.Set("Content-Range", "bytes */"+strconv.FormatInt(doc.Size, 10))
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return nil
	}
	var body io.ReadCloser
	if rq.Method != http.MethodHead && n > 0 {
		var err error
		if body, err = openStored(ctx, doc, off, n); err != nil {
			return err
		}
		defer func() { _ = body.Close() }()
	}
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.FormatInt(n, 10))
	status := http.StatusOK
	if partial {
		h.Set("Content-Range", "bytes "+strconv.FormatInt(off, 10)+"-"+strconv.FormatInt(off+n-1, 10)+"/"+strconv.FormatInt(doc.Size, 10))
		status = http.StatusPartialContent
	}
	w.WriteHeader(status)
	if body == nil {
		return nil
	}
	_, err := io.CopyN(w, body, n)
	return err
}

// byteRange reads a Range header of one range against a document of size bytes: the offset and the length to send and whether that is
// a part. No header, another unit and more than one range are the whole document; ok is false for a range that starts past its end.
func byteRange(spec string, size int64) (off, n int64, partial, ok bool) {
	r, found := strings.CutPrefix(strings.TrimSpace(spec), "bytes=")
	if !found || strings.Contains(r, ",") {
		return 0, size, false, true
	}
	first, last, found := strings.Cut(strings.TrimSpace(r), "-")
	if !found {
		return 0, size, false, true
	}
	if first == "" { // the last bytes: -<n>
		k, err := strconv.ParseInt(last, 10, 64)
		if err != nil || k <= 0 {
			return 0, size, false, true
		}
		k = min(k, size)
		return size - k, k, true, size > 0
	}
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil || start < 0 {
		return 0, size, false, true
	}
	if start >= size {
		return 0, 0, false, false
	}
	end := size - 1
	if last != "" {
		e, err := strconv.ParseInt(last, 10, 64)
		if err != nil || e < start {
			return 0, size, false, true
		}
		end = min(e, size-1)
	}
	return start, end - start + 1, true, true
}

// openStored opens n bytes of a stored document from off: through the engine's ranged read where it has one, else from its start.
func openStored(ctx context.Context, doc *formats.RemoteDocument, off, n int64) (io.ReadCloser, error) {
	if doc.OpenRange != nil {
		return doc.OpenRange(ctx, off, n)
	}
	rc, err := doc.Open(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := io.CopyN(io.Discard, rc, off); err != nil {
		_ = rc.Close()
		return nil, err
	}
	return rc, nil
}

// serveFiltered answers versions or names with the lines of the names keep refuses left out while they are sent: every line before the
// separator, then what a remoteLines keeps of each. A line too long to read is left out, whoever asks (Q-GEMS-58).
func serveFiltered(ctx context.Context, w http.ResponseWriter, rq *formats.Request, doc *formats.RemoteDocument, keep func(string) bool) error {
	f := remoteLines{keep: keep, tainted: map[string]bool{}}
	if rq.Path.Path == pathVersions {
		f.view = formats.DocumentView(rq)
	}
	rc, err := doc.Open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	w.Header().Set("Content-Type", mediaText)
	w.Header().Set("Cache-Control", docCacheControl)
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	src := newUpstreamLines(rc)
	out := bufio.NewWriterSize(w, 64<<10)
	past := false
	for {
		line, ok, err := src.next()
		switch {
		case errors.Is(err, io.EOF):
			return out.Flush()
		case err != nil:
			return err
		case past:
			line, ok = f.line(line, ok)
		default:
			past = string(line) == index.Separator
		}
		if !ok {
			continue
		}
		if _, err := out.Write(line); err != nil {
			return err
		}
		if err := out.WriteByte('\n'); err != nil {
			return err
		}
	}
}

// remoteLines filters the lines of an upstream's versions or names for a caller: a line stays when keep admits its first word, the gem's
// name, and a line of versions loses the versions view hides (R-GEMS-026).
type remoteLines struct {
	keep func(string) bool
	// view is nil for names and where nothing hides a version.
	view formats.ExposureView
	// tainted are the names a version was left out of: from there on their lines carry zeroMD5, since their info as served is not the
	// upstream's (Q-GEMS-25).
	tainted map[string]bool
}

// line is what the caller is sent of a line; whole is false for one too long to read, and ok for one the caller is not sent.
func (f remoteLines) line(line []byte, whole bool) (out []byte, ok bool) {
	name := lineName(line)
	switch {
	case name == "" || !f.keep(name):
		return nil, false
	case !whole:
		f.tainted[name] = true
		return nil, false
	case f.view == nil:
		return line, true
	}
	return viewLine(line, f.view, f.tainted)
}

// handleRemoteFile is GET and HEAD of a .gem or a .rz on a remote (R-GEMS-015, R-GEMS-017): the file fetched once and kept; the read is
// decided on the gem and the version the path names, and the exposure and delivery rules hold the version back. A .gem's download is held
// to its line's checksum (BeforeArtifact); its HEAD is a probe of the version (R-GEMS-018).
func (f *Format) handleRemoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, readings []names.Full, gem bool) error {
	r, err := gemReading(ctx, rq, readings)
	if err != nil {
		return err
	}
	version := r.Version.String()
	target := formats.Target{Package: r.Name, Version: version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if err := formats.Undelivered(rq, r.Name, version, rules.KindArtifact); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && (!view.Package(r.Name) || !view.Version(r.Name, version)) {
		return notFound("file " + rq.Path.Path)
	}
	p := formats.Path{Path: rq.Path.Path}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if gem && rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: r.Name, Version: version, Files: []formats.Path{p}})
	}
	return nil
}

// viewLine is a line of versions with the versions the view hides left out; ok is false for a line left without a version, and for one that
// does not read, to which the view cannot be applied (Q-GEMS-58).
func viewLine(line []byte, view formats.ExposureView, tainted map[string]bool) ([]byte, bool) {
	l, err := index.ParseVersionsLine(string(line))
	if err != nil {
		tainted[lineName(line)] = true
		return nil, false
	}
	kept := l.Versions[:0]
	for _, e := range l.Versions {
		if view.Version(l.Name, e.Version) {
			kept = append(kept, e)
		} else if !e.Removed {
			tainted[l.Name] = true
		}
	}
	if len(kept) == 0 {
		return nil, false
	}
	l.Versions = kept
	if tainted[l.Name] {
		l.MD5 = zeroMD5
	}
	return []byte(l.String()), true
}
