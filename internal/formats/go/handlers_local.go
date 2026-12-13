package gomod

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

// docCacheControl is the Cache-Control of a module's list, @latest and .info (R-GO-008): computed from the rows at each request, so a
// client revalidates every time, which the ETag makes a 304; private, because the versions a caller may read decide what it lists.
const docCacheControl = "private, max-age=0, must-revalidate"

// fileCacheControl is the Cache-Control of a version's .zip and .mod (R-GO-008): a version is published once (R-GO-007), so its bytes
// never change and a client keeps them for a year. Private: whether the anonymous principal may read the file is a decision of the
// repository's policies, which a shared cache cannot follow.
const fileCacheControl = "private, max-age=31536000, immutable"

// The media types of the computed documents (R-GO-008).
const (
	mediaList = "text/plain; charset=utf-8"
	mediaInfo = "application/json"
)

// info is the body of `.info` and `@latest`: the version and the time of its publish (R-GO-008), as the go command reads it.
type info struct {
	Version string    `json:"Version"`
	Time    time.Time `json:"Time"`
}

// handleList is GET and HEAD of `<emodule>/@v/list` (R-GO-008): the module's releases and pre-releases the caller may read, one per
// line, oldest first; no pseudo-version (Q-GO-6). A module without a version the caller may read is 404.
func (f *Format) handleList(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteList(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualList(ctx, rq, w)
	}
	module := rq.Params.Get(paramModule)
	vs, err := f.versions(ctx, rq, module, rq.Path.Path, "")
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, v := range vs {
		if !version.IsPseudo(v.Version) {
			b.WriteString(v.Version)
			b.WriteByte('\n')
		}
	}
	return writeDoc(w, rq, mediaList, []byte(b.String()))
}

// handleLatest is GET and HEAD of `<emodule>/@latest` (R-GO-008, Q-GO-6): the highest release the caller may read, else the highest
// pre-release, else the highest pseudo-version.
func (f *Format) handleLatest(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteLatest(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualLatest(ctx, rq, w)
	}
	module := rq.Params.Get(paramModule)
	vs, err := f.versions(ctx, rq, module, rq.Path.Path, "")
	if err != nil {
		return err
	}
	return writeInfo(w, rq, latest(vs))
}

// handleInfo is GET and HEAD of `<emodule>/@v/<version>.info` (R-GO-008): the version and the time of its publish. A version that is
// not canonical has no answer in a local repository (R-GO-004).
func (f *Format) handleInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteInfo(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualInfo(ctx, rq, w)
	}
	module, v := rq.Params.Get(paramModule), rq.Params.Get(paramVersion)
	if version.Check(module, v) != nil {
		return notFound(module, v)
	}
	vs, err := f.versions(ctx, rq, module, rq.Path.Path, v)
	if err != nil {
		return err
	}
	for _, r := range vs {
		if r.Version == v {
			return writeInfo(w, rq, r)
		}
	}
	return notFound(module, v)
}

// versions decides the read of a module's document at p (of the version v, "" for the module's) and returns the module's live versions
// whose zip the caller may read, oldest first; a module without one is 404.
func (f *Format) versions(ctx context.Context, rq *formats.Request, module, p, v string) ([]formats.VersionRow, error) {
	target := formats.Target{Package: module, Version: v, Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, err
	}
	all, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), module)
	if err != nil {
		return nil, err
	}
	vs, err := readable(ctx, rq, module, all)
	if err != nil {
		return nil, err
	}
	if len(vs) == 0 {
		return nil, notFound(module, v)
	}
	slices.SortFunc(vs, func(a, b formats.VersionRow) int { return version.Compare(a.Version, b.Version) })
	return vs, nil
}

// latest picks @latest of versions sorted oldest first (Q-GO-6): the highest release, else the highest pre-release, else the highest
// pseudo-version.
func latest(vs []formats.VersionRow) formats.VersionRow {
	return vs[latestIndex(len(vs), func(i int) string { return vs[i].Version })]
}

// latestOf picks @latest of canonical versions in any order by the rule of latest; ok is false for none.
func latestOf(vs []string) (string, bool) {
	if len(vs) == 0 {
		return "", false
	}
	sorted := slices.Clone(vs)
	slices.SortFunc(sorted, version.Compare)
	return sorted[latestIndex(len(sorted), func(i int) string { return sorted[i] })], true
}

// latestIndex is the index of @latest among n versions sorted oldest first, at(i) the i-th (Q-GO-6); n is at least 1.
func latestIndex(n int, at func(int) string) int {
	pre, pseudo := -1, -1
	for i := n - 1; i >= 0; i-- {
		switch v := at(i); {
		case version.IsPseudo(v):
			if pseudo < 0 {
				pseudo = i
			}
		case version.IsPrerelease(v):
			if pre < 0 {
				pre = i
			}
		default:
			return i
		}
	}
	if pre >= 0 {
		return pre
	}
	return pseudo
}

func writeInfo(w http.ResponseWriter, rq *formats.Request, v formats.VersionRow) error {
	body, err := json.Marshal(info{Version: v.Version, Time: v.CreatedAt.UTC()})
	if err != nil {
		return err
	}
	return writeDoc(w, rq, mediaInfo, body)
}

// writeDoc answers a computed document with a strong ETag of its bytes, and 304 to it.
func writeDoc(w http.ResponseWriter, rq *formats.Request, contentType string, body []byte) error {
	sum := sha256.Sum256(body)
	etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", docCacheControl)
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

// handleFile is GET and HEAD of a version's `.mod` and `.zip` (R-GO-008): the stored item, with the ETag and the conditional answers of
// every download; on a remote the item or its one fetch (handleRemoteFile), on a virtual repository a member's (handleVirtualFile). A
// version that is not canonical is 404 (R-GO-004).
func (f *Format) handleFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	module, v := rq.Params.Get(paramModule), rq.Params.Get(paramVersion)
	if version.Check(module, v) != nil {
		return notFound(module, v)
	}
	p, _ := ZipPath(module, v)
	if rq.Route.Name == routeMod {
		p, _ = ModPath(module, v)
	}
	target := formats.Target{Package: module, Version: v, Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteFile(ctx, rq, w, module, v, p)
	case formats.Virtual:
		return f.handleVirtualFile(ctx, rq, w, module, v, p)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: p})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound(module, v)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{w}, it, formats.ServeStored)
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

// immutableWriter sets the Cache-Control of a version's file on the status line of an answer that carries or validates it (R-GO-008):
// the core's serving sets the revalidation header of a stored file, which a file of a version published once outgrows.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", fileCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
