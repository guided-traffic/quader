package rubygems

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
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
	g, found, err := st.Gem(ctx, nil, repoID, names.Fold(name))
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
	body, err := renderInfo(shown)
	if err != nil {
		return err
	}
	return writeDoc(w, rq, mediaText, body, index.MD5(body))
}

// listedFiles keeps the files an index lists: the live files of unyanked versions (R-GEMS-005, R-GEMS-012) that Quader read (R-GEMS-017).
func listedFiles(files []rows.File) []rows.File {
	out := make([]rows.File, 0, len(files))
	for _, f := range files {
		if f.State == rows.StateLive && !f.Yanked && !f.Unread {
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

// renderInfo writes the info file of the files given, in RubyGems' order (index.SortInfo): the kept lines read back and written again,
// so that the order is the one place that decides it.
func renderInfo(files []rows.File) ([]byte, error) {
	lines := make([]index.InfoLine, len(files))
	for i, f := range files {
		l, err := index.ParseInfoLine(f.Line)
		if err != nil {
			return nil, err
		}
		lines[i] = l
	}
	index.SortInfo(lines)
	return index.RenderInfo(lines), nil
}

// infoMD5 is the MD5 of the info file a gem's files give as served to a caller who reads them all, "" when none is listed: the last field
// of the gem's versions line (R-GEMS-005), kept with the gem's rows whenever its files change.
func infoMD5(files []rows.File) (string, error) {
	files = listedFiles(files)
	if len(files) == 0 {
		return "", nil
	}
	body, err := renderInfo(files)
	if err != nil {
		return "", err
	}
	return index.MD5(body), nil
}

// refreshInfo writes the gem's info MD5 anew in tx, after its files changed (a push, a yank, an unyank).
func refreshInfo(ctx context.Context, st Store, tx formats.Tx, repoID int64, fold string) error {
	files, err := st.Files(ctx, tx, repoID, fold)
	if err != nil {
		return err
	}
	sum, err := infoMD5(files)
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
