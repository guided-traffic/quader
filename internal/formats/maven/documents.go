package maven

import (
	"context"
	"crypto/md5"  //nolint:gosec // Maven's checksum files: transport integrity a client checks, never a decision of Quader's (R-MVN-012)
	"crypto/sha1" //nolint:gosec // as above
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// documentCacheControl is the Cache-Control of a computed document (R-MVN-010): rendered from the rows at each request, so a client
// revalidates every time, which the ETag makes a 304; private, because the files a caller may read decide what it lists.
const documentCacheControl = "private, max-age=0, must-revalidate"

// documentType is the media type of a maven-metadata.xml, as Maven Central serves it.
const documentType = "text/xml"

// handleDocument is GET and HEAD of a maven-metadata.xml, a snapshot's base-version name and their checksum files (R-MVN-002):
//
//	maven-metadata.xml[.sha1] ─▶ read on the path ─▶ the live rows of its levels ─▶ PathsAllowed ─▶ metadata.Render ─▶ ETag? 304
//	                                                                                                                 ─▶ else the bytes, or their digest
//	<a>-<base>-SNAPSHOT[-<c>].<ext>[.sha1] ─▶ the newest build's file of the kind the caller may read ─▶ its item, or its digest
//
// A document is computed at each read (Q-MVN-9) and a level with nothing the caller may read answers 404 (R-MVN-010); the read needs read
// on the path, so a caller learns nothing of a package it may not read.
func (f *Format) handleDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	p := rq.Params.Get(paramPath)
	lp, err := layout.Parse(p)
	if err != nil || lp.Kind == layout.KindFile {
		return notFound()
	}
	switch rq.RepoRef().Class {
	case formats.Remote:
		if lp.Kind == layout.KindSnapshotName {
			return f.remoteSnapshotName(ctx, rq, w, lp)
		}
		return f.handleRemoteDocument(ctx, rq, w, lp)
	case formats.Virtual:
		if lp.Kind == layout.KindSnapshotName {
			return f.virtualSnapshotName(ctx, rq, w, lp)
		}
		return f.handleVirtualDocument(ctx, rq, w, lp)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	if lp.Kind == layout.KindSnapshotName {
		return f.snapshotName(ctx, rq, w, st, lp)
	}
	target := formats.Target{Package: rq.Params.Get(paramPackage), Version: lp.Document.Snapshot.Version, Path: p, Actions: []formats.Action{formats.ActionRead}}
	d, err := authorizeDocument(ctx, rq, lp.Document, target)
	if err != nil {
		return err
	}
	body, err := renderDocument(ctx, rq, st, d)
	if err != nil {
		return err
	}
	if lp.Checksum != "" {
		writeDigest(rq, w, sidecar.Algorithm(lp.Checksum), digestsOf(body))
		return nil
	}
	return writeDocument(w, rq, body)
}

// renderDocument computes the document of a folder from the rows the caller may read (R-MVN-010). A folder whose last segment is a
// snapshot version (`org/acme/lib/4.3-SNAPSHOT`) is read as that version's level; only when that level lists nothing does the same folder
// answer as the artifact's level it also names (the artifact `org.acme.lib:4.3-SNAPSHOT`, Q-MVN-30). A group's plugin prefixes join
// either level, as the model allows. Nothing to list is 404.
func renderDocument(ctx context.Context, rq *formats.Request, st Store, d layout.Document) ([]byte, error) {
	var doc metadata.Document
	if s := d.Snapshot; s.ArtifactID != "" {
		files, err := readableFiles(ctx, rq, st, s.GroupID, s.ArtifactID, s.Version)
		if err != nil {
			return nil, err
		}
		if len(files) > 0 {
			doc.Snapshot = &metadata.Snapshot{GroupID: s.GroupID, ArtifactID: s.ArtifactID, Version: s.Version, Files: buildFiles(files)}
		}
	}
	if a := d.Artifact; doc.Snapshot == nil && a.ArtifactID != "" {
		files, err := readableFiles(ctx, rq, st, a.GroupID, a.ArtifactID, "")
		if err != nil {
			return nil, err
		}
		if len(files) > 0 {
			doc.Artifact = &metadata.Artifact{GroupID: a.GroupID, ArtifactID: a.ArtifactID, Versions: versionsOf(files)}
		}
	}
	if d.Group != "" {
		ps, err := plugins(ctx, rq, st, d.Group)
		if err != nil {
			return nil, err
		}
		doc.Plugins = ps
	}
	body, err := metadata.Render(doc)
	switch {
	case errors.Is(err, metadata.ErrEmpty):
		return nil, notFound()
	case err != nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "maven: the rows render no document", errs.WithCause(err))
	}
	return body, nil
}

// readableFiles are the live files of an artifact (of one version when v is not empty) the request may see and the caller may read: the
// view of its documents (formats.DocumentView: an endpoint's exposure, R-MVN-024) and the read of each file.
func readableFiles(ctx context.Context, rq *formats.Request, st Store, g, a, v string) ([]rows.File, error) {
	files, err := st.LiveFiles(ctx, nil, rq.RepoRef().ID, g, a, v)
	if err != nil || len(files) == 0 {
		return nil, err
	}
	if files = visible(rq, files); len(files) == 0 {
		return nil, nil
	}
	paths := make([]string, len(files))
	for i, r := range files {
		paths[i] = r.Path
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	out := files[:0]
	for i, r := range files {
		if allowed[i] {
			out = append(out, r)
		}
	}
	return out, nil
}

// visible keeps the files whose version the request's view lets through, all of them where nothing narrows the request.
func visible(rq *formats.Request, files []rows.File) []rows.File {
	view := formats.DocumentView(rq)
	if view == nil {
		return files
	}
	return slices.DeleteFunc(files, func(r rows.File) bool {
		pkg := r.GroupID + ":" + r.ArtifactID
		return !view.Package(pkg) || !view.Version(pkg, r.Version)
	})
}

// buildFiles are a snapshot version's files as its document reads them: each with its build's stamp and when it was stored.
func buildFiles(files []rows.File) []metadata.BuildFile {
	out := make([]metadata.BuildFile, 0, len(files))
	for _, r := range files {
		if r.BuildNumber > 0 {
			out = append(out, metadata.BuildFile{
				Classifier: r.Classifier, Extension: r.Extension, Build: layout.Build{Time: r.BuildTime, Number: r.BuildNumber}, Updated: r.StoredAt,
			})
		}
	}
	return out
}

// versionsOf are an artifact's versions as its document reads them: each when a file of it was stored; the writer keeps the latest.
func versionsOf(files []rows.File) []metadata.Version {
	out := make([]metadata.Version, len(files))
	for i, r := range files {
		out[i] = metadata.Version{Version: r.Version, Updated: r.StoredAt}
	}
	return out
}

// plugins are a group's plugin prefixes (R-MVN-010, Q-MVN-12): per artifact whose main JAR the request may see and the caller may read,
// the newest version that has one, and its goal prefix as the upload read it from the JAR's descriptor, with the POM's name (else the
// descriptor's). An artifact whose newest version names no prefix is no plugin, so a prefix is always the newest version's (H-3423). The
// read costs two statements of the data port whatever the group's size: the main JARs, then the facts of each artifact's newest version.
func plugins(ctx context.Context, rq *formats.Request, st Store, group string) ([]metadata.Plugin, error) {
	repo := rq.RepoRef()
	jars, err := st.GroupJARs(ctx, repo.ID, group)
	if err != nil || len(jars) == 0 {
		return nil, err
	}
	if jars = visible(rq, jars); len(jars) == 0 {
		return nil, nil
	}
	paths := make([]string, len(jars))
	for i, r := range jars {
		paths[i] = r.Path
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	newest := map[string]string{}
	for i, r := range jars {
		if v, ok := newest[r.ArtifactID]; allowed[i] && (!ok || version.Compare(r.Version, v) > 0) {
			newest[r.ArtifactID] = r.Version
		}
	}
	held, err := st.GroupPluginFacts(ctx, repo.ID, group, newest)
	if err != nil {
		return nil, err
	}
	artifacts := make([]string, 0, len(held))
	for a := range held {
		artifacts = append(artifacts, a)
	}
	slices.Sort(artifacts)
	var out []metadata.Plugin
	for _, a := range artifacts {
		var fx facts
		if json.Unmarshal(held[a], &fx) != nil || fx.GoalPrefix == "" {
			continue
		}
		name := fx.Name
		if name == "" {
			name = fx.PluginName
		}
		if !documentText(name) {
			name = ""
		}
		out = append(out, metadata.Plugin{Prefix: fx.GoalPrefix, ArtifactID: a, Name: name})
	}
	return out, nil
}

// documentText reports whether a name a POM or a descriptor gave can stand in a document: UTF-8 of at most 1,024 bytes without control
// characters. Another is left out, so that one plugin's name cannot make its group's document fail.
func documentText(s string) bool {
	return len(s) <= 1024 && utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}

// snapshotName answers a snapshot's base-version name `<a>-<base>-SNAPSHOT[-<c>].<ext>` and its checksum files (R-MVN-008): the file of
// the newest build that holds one of the classifier and extension, among the files the caller may read, with that file's ETag; 404 when
// no build has one.
func (f *Format) snapshotName(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st Store, lp layout.Path) error {
	file, p := lp.File, lp.String()
	target := formats.Target{Package: file.Package(), Version: file.Version, Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	files, err := readableFiles(ctx, rq, st, file.GroupID, file.ArtifactID, file.Version)
	if err != nil {
		return err
	}
	ext := file.Extension
	if lp.Signature {
		ext += ".asc"
	}
	newest, ok := metadata.Newest(buildFiles(files), file.Classifier, ext)
	if !ok {
		return notFound()
	}
	i := slices.IndexFunc(files, func(r rows.File) bool {
		return r.Classifier == file.Classifier && r.Extension == ext && r.BuildNumber == newest.Build.Number && r.BuildTime.Equal(newest.Build.Time) &&
			r.StoredAt.Equal(newest.Updated)
	})
	if i < 0 {
		return notFound()
	}
	// The build's file is what is answered, so its own path is authorized too: a grant's path pattern decides the
	// file, not only the name it was asked by (R-AUTHZ-005).
	target.Path = files[i].Path
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: files[i].Path})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound()
	}
	if lp.Checksum != "" {
		writeDigest(rq, w, sidecar.Algorithm(lp.Checksum), it.Digests)
		return nil
	}
	return rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeStored)
}

// writeDocument answers a computed document with a strong ETag, the SHA-256 of its bytes (R-MVN-002), and 304 to it.
func writeDocument(w http.ResponseWriter, rq *formats.Request, body []byte) error {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", documentCacheControl)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", documentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// digestsOf are the four digests of a rendered document, which its checksum files answer (R-MVN-012).
func digestsOf(b []byte) formats.Digests {
	s256, s512 := sha256.Sum256(b), sha512.Sum512(b)
	s1, m5 := sha1.Sum(b), md5.Sum(b) //nolint:gosec // see the imports
	return formats.Digests{SHA256: s256[:], SHA512: s512[:], SHA1: s1[:], MD5: m5[:]}
}
