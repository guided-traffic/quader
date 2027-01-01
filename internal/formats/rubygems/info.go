package rubygems

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// The media types of the documents (R-GEMS-005, R-GEMS-006).
const (
	mediaText  = "text/plain; charset=utf-8"
	mediaBytes = "application/octet-stream"
)

// docCacheControl is the Cache-Control of every document a local renders (R-GEMS-005): computed from the rows at each request, so a
// client revalidates every time, which the ETag makes a 304.
const docCacheControl = "no-cache"

// handleInfo is GET and HEAD of info/<name> (R-GEMS-005): `---`, then one line per file of an unyanked version the caller may read, in
// RubyGems' order, rendered from the rows at each request. The path must name the gem's spelling; a gem the repository does not hold,
// none of whose files is listed, or that the caller may not read, is 404. A remote's is held.go's.
func (f *Format) handleInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.Repo.Class {
	case formats.Remote:
		return f.handleRemoteInfo(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualInfo(ctx, rq, w)
	}
	name := rq.Params.Get(paramName)
	target := formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repoID := rq.RepoRef().ID
	g, found, err := st.Gem(ctx, nil, repoID, keyOf(rq.Repo.Class, name))
	switch {
	case err != nil:
		return err
	case !found || g.Name != name:
		return notFound("gem " + name)
	}
	files, err := st.Files(ctx, nil, repoID, g.Fold)
	if err != nil {
		return err
	}
	files = listedFiles(files)
	ok, err := readable(ctx, rq, listedOf(g.Name, files), false)
	if err != nil {
		return err
	}
	shown := files[:0]
	for i, f := range files {
		if ok[i] {
			shown = append(shown, f)
		}
	}
	if len(shown) == 0 {
		return notFound("gem " + name)
	}
	body, err := index.RenderKept(rows.IndexLines(shown))
	if err != nil {
		return err
	}
	return writeDoc(w, rq, mediaText, body, index.MD5(body))
}

// emptyInfo is the info of a gem without versions, and emptyInfoMD5 its MD5: what versions names in the line that removes a gem nobody
// serves any more (Q-GEMS-66970).
const emptyInfo = index.Separator + "\n"

var emptyInfoMD5 = index.MD5([]byte(emptyInfo))

// handleInfoRoute is GET and HEAD of info/<name> as a client asks for it: handleInfo, and the empty document in place of a miss or of a
// rule's refusal for a gem that the versions the caller is sent still names and nobody serves any more (namedOnly), so that the two
// documents agree (R-GEMS-020, Q-GEMS-66970). A virtual repository asks its members through handleInfo, which tells it the miss.
func (f *Format) handleInfoRoute(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	err := f.handleInfo(ctx, rq, w)
	if err == nil || !builds(rq) || (errs.KindOf(err) != errs.NotFound && !errs.IsRuleRefusal(err)) {
		return err
	}
	named, nerr := f.namedOnly(ctx, rq, rq.Params.Get(paramName))
	switch {
	case nerr != nil:
		return nerr
	case !named:
		return err
	}
	return writeDoc(w, rq, mediaText, []byte(emptyInfo), emptyInfoMD5)
}

// namedOnly reports whether the repository's stored versions names a gem nobody serves any more, to a caller who is sent that file as
// stored: one whose names are filtered is sent a versions without the gem.
func (f *Format) namedOnly(ctx context.Context, rq *formats.Request, name string) (bool, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return false, err
	}
	repoID := rq.RepoRef().ID
	if member, ok, err := st.BuildMember(ctx, repoID, name); err != nil || !ok || member != 0 {
		return false, err
	}
	vrq := *rq
	vrq.Path, vrq.Escaped, vrq.Params = formats.Path{Path: pathVersions}, "/"+pathVersions, nil
	_, caller, _, err := f.builtAccess(ctx, &vrq)
	switch {
	case errs.KindOf(err) == errs.NotFound:
		return false, nil
	case err != nil:
		return false, err
	}
	b, found, err := st.Build(ctx, repoID)
	return err == nil && found && caller.readsWhole(b), err
}

// listedFiles keeps the files an index lists (rows.File.InIndex).
func listedFiles(files []rows.File) []rows.File {
	out := make([]rows.File, 0, len(files))
	for _, f := range files {
		if f.InIndex() {
			out = append(out, f)
		}
	}
	return out
}

// listedOf names the files of a gem for the filter.
func listedOf(name string, files []rows.File) []listed {
	out := make([]listed, len(files))
	for i, f := range files {
		out[i] = listed{name: name, version: f.Version, platform: f.Platform}
	}
	return out
}

// refreshInfo writes the gem's info MD5 anew in tx, after its files changed (a push, a yank, an unyank).
func refreshInfo(ctx context.Context, st Store, tx formats.Tx, repoID int64, fold string) error {
	files, err := st.Files(ctx, tx, repoID, fold)
	if err != nil {
		return err
	}
	sum, err := index.InfoMD5(rows.IndexLines(files))
	if err != nil {
		return err
	}
	return st.SetInfoMD5(ctx, tx, repoID, fold, sum)
}

// indexPlatform is a platform as the compact index writes it: none for a pure gem.
func indexPlatform(p string) string {
	if p == gemver.Ruby {
		return ""
	}
	return p
}

// writeDoc answers a rendered document (R-GEMS-005, R-GEMS-006) with the ETag given, Repr-Digest of its SHA-256 and 304 to an
// If-None-Match that names the ETag. A Range is ignored: the whole document is answered with 200, which Bundler reads in one request
// (R-GEMS-002).
func writeDoc(w http.ResponseWriter, rq *formats.Request, contentType string, body []byte, tag string) error {
	etag := `"` + tag + `"`
	sum := sha256.Sum256(body)
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", docCacheControl)
	h.Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// ifNoneMatch reports whether an If-None-Match header names the ETag, by the weak comparison of RFC 9110 section 13.1.2, or is "*".
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}
