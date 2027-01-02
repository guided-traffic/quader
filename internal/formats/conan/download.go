package conan

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// fileCacheControl is the Cache-Control of a file of a revision: its path carries the revision, so its bytes never change (R-CONAN-005).
// Private: whether the anonymous principal may read the file is a decision of the repository's policies, which a shared cache cannot
// follow.
const fileCacheControl = "private, max-age=31536000, immutable"

// handleFile is GET and HEAD of a file of a recipe revision or of a package revision (R-CONAN-002): the stored item with its ETag, Range
// and the conditional answers of every download. ServeCheck refuses a pending file (R-CONAN-014). A file below metadata/ may be replaced
// (R-CONAN-013), so it keeps the header of a file that is asked for again. A remote fetches a file it does not hold once (fill.go); its
// metadata/ files are documents (documents.go). A virtual serves the file of the member that holds it (virtual_read.go).
func (f *Format) handleFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l, err := locate(rq.Params)
	if err != nil {
		return err
	}
	stored := l.stored(l.file)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{
		Package: l.ref.Name, Version: l.ref.VersionText(), Path: stored, Actions: []formats.Action{formats.ActionRead},
	}); err != nil {
		return err
	}
	if l.kind() == fileUnknown {
		return notFound("file " + short(l.file) + " of a revision")
	}
	switch rq.RepoRef().Class {
	case formats.Remote:
		return f.remoteFile(ctx, rq, w, l)
	case formats.Virtual:
		return f.virtualFile(ctx, rq, w, l)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: stored})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound("file " + stored)
	}
	if l.kind() != fileMetadata {
		w = immutableWriter{w}
	}
	return rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeStored)
}

// remoteFile answers a file of a revision on a remote, once the caller may read it: a version the delivery rules hold back is refused
// before anything is asked of the upstream. A HEAD of a recipe revision's conanfile.py is a probe of the version (R-REPO-065). The
// manifest of a file that is passed through lives as long as the request (passed_manifest.go).
func (f *Format) remoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location) error {
	name, v, p := l.ref.Name, l.ref.VersionText(), formats.Path{Path: l.stored(l.file)}
	kind := rules.KindArtifact
	if l.kind() == fileMetadata {
		kind = rules.KindDocument
	}
	if err := formats.Undelivered(rq, name, v, kind); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && (!view.Package(name) || !view.Version(name, v)) {
		return notFound("file " + p.Path)
	}
	if l.kind() == fileMetadata {
		return handleMetadataFile(ctx, rq, w, p)
	}
	passing, done := f.withManifests(ctx)
	defer done()
	if err := rq.Host.Remote().Artifact(passing, rq, p, formats.Digests{}, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && l.isRecipe() && l.kind() == fileNamed {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: name, Version: v, Files: []formats.Path{{Path: l.stored(manifest.FileName)}, p}})
	}
	return nil
}

// immutableWriter sets fileCacheControl on the status line of an answer that carries or validates the file: the core's serving sets the
// revalidation header of a stored file.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", fileCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
