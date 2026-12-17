package conda

import (
	"context"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
)

// The answers of a package file and a shard (R-CONDA-002, R-CONDA-006): neither changes once written, a file for good (Q-CONDA-6) and a
// shard by its hash. A repository may be private, so neither is marked for a shared cache (Q-CONDA-35).
const (
	immutableCacheControl = "private, max-age=31536000, immutable"
	mediaShard            = "application/octet-stream"
)

// handleFile is GET and HEAD of a package file (R-CONDA-002): the stored item, as it was uploaded, with the ETag and the conditional
// answers of every download.
func (f *Format) handleFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	info := f.Classify(rq.Path)
	target := formats.Target{Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteFile(ctx, rq, w)
	case formats.Virtual:
		cp, ok := parsePath(rq.Path.Path)
		if !ok || cp.kind != kindFile {
			return notFound(rq.Path.Path)
		}
		return f.handleVirtualFile(ctx, rq, w, cp)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound("package file " + rq.Path.Path)
	}
	return rq.Host.Items().Serve(ctx, rq, fileWriter{ResponseWriter: w}, it, formats.ServeStored)
}

// fileWriter gives a package file its media type and its caching on an answer with a body.
type fileWriter struct{ http.ResponseWriter }

func (w fileWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent:
		w.Header().Set("Content-Type", MediaType)
		w.Header().Set("Cache-Control", immutableCacheControl)
	case http.StatusNotModified:
		w.Header().Set("Cache-Control", immutableCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w fileWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// handleShard is GET and HEAD of `<subdir>/<hex>.msgpack.zst` of a local repository (R-CONDA-006, R-CONDA-010): the shard the commit
// wrote, current or replaced within seven days (Q-CONDA-36). A caller whose read depends on the package gets it when the name passes its
// filter (Q-CONDA-37), else 404, as for a hash the repository does not hold.
func (f *Format) handleShard(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.handleRemoteShard(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualShard(ctx, rq, w)
	}
	cp, ok := parsePath(rq.Path.Path)
	if !ok || cp.kind != kindShard {
		return notFound(rq.Path.Path)
	}
	all, _, err := readAccess(ctx, rq, cp.path())
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	s, found, err := st.Shard(ctx, rq.RepoRef().ID, cp.subdir, cp.hash, time.Now().Add(-shardKeep))
	if err != nil {
		return err
	}
	if !found {
		return notFound("shard " + cp.path())
	}
	if !all {
		ok, err := nameAllowed(ctx, rq, st, cp.subdir, s.Name)
		if err != nil {
			return err
		}
		if !ok {
			return notFound("shard " + cp.path())
		}
	}
	return serveShard(w, rq, s)
}

// serveShard answers a shard a local repository wrote (R-CONDA-006): immutable, its hash the ETag.
func serveShard(w http.ResponseWriter, rq *formats.Request, s rows.Shard) error {
	etag := `"` + hex.EncodeToString(s.SHA256[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", immutableCacheControl)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", mediaShard)
	h.Set("Content-Length", strconv.Itoa(len(s.Body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(s.Body)
	return err
}

// nameAllowed is the caller's filter (callerFilter) for one name: the subdir holds a live file of it and the caller reads every one.
func nameAllowed(ctx context.Context, rq *formats.Request, st Store, subdir, name string) (bool, error) {
	recs, err := st.NameRecords(ctx, nil, rq.RepoRef().ID, subdir, name)
	if err != nil || len(recs) == 0 {
		return false, err
	}
	paths := make([]string, len(recs))
	for i, r := range recs {
		paths[i] = filePath(subdir, r.File)
	}
	ok, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return false, err
	}
	for _, a := range ok {
		if !a {
			return false, nil
		}
	}
	return true, nil
}
