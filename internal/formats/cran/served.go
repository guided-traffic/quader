package cran

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The answers of a remote repository (R-CRAN-016, R-CRAN-018): the three forms of an index and archive.rds rendered from the stored
// upstream documents and the rows of the files the remote holds, per request through the rendition cache, and the package files as items
// fetched once (R-CRAN-015, R-CRAN-017). The headers are a local's (R-CRAN-005, R-CRAN-009), with the engine's Cache-Status.
//
//	GET <dir>/PACKAGES[.gz|.rds] ─▶ caller's view ─▶ the stored upstream index (fetched or revalidated) ─▶ key: its digest, the
//	                                directory's revision, the rules ─▶ 304, or the rendition: the upstream's entries the view lets pass,
//	                                then the newest stored version of each name the upstream no longer lists (Q-CRAN-19)
//	GET src/contrib/Meta/archive.rds ─▶ the same over the stored archive.rds ─▶ the upstream's archived files joined with the stored
//	                                source versions that are not the current one of their name (Q-CRAN-21)
//
// A caller who may not fill the remote is listed what it stores alone, by the rule a virtual repository's part of it follows (storedIndex,
// Q-CRAN-81): every other entry would answer it 403.

// remoteListView decides a caller's read of a remote's list (R-CRAN-008, R-CRAN-016): listView's, and for a caller whose read depends on
// the name the request whose fetch of the document decides the populate check anywhere in the repository (formats.Request.
// WithRepositoryFill): its grants name packages and no list, and what it is served of the list is filtered by name.
func remoteListView(ctx context.Context, rq *formats.Request, path string) (*formats.Request, nameFilter, error) {
	filter, err := listView(ctx, rq, path)
	if err != nil || filter == nil {
		return rq, filter, err
	}
	return rq.WithRepositoryFill(), filter, nil
}

// storedOnly reports a caller of the list who may bring nothing into the remote's cache (R-AUTHZ-008): the list then names what the remote
// stores. The right is asked anywhere in the repository, as a virtual's plan asks it: a caller who may fill the packages of one name
// alone keeps the whole list, since it can fetch what the list names of them.
func storedOnly(ctx context.Context, rq *formats.Request, path string) bool {
	return !rq.Host.Remote().MayAsk(ctx, rq.WithRepositoryFill(), formats.Path{Path: path})
}

// absentList is the 404 of a list the upstream does not have, with the engine's Cache-Status.
func absentList(path string, doc *formats.RemoteDocument) error {
	if doc == nil {
		return notServed(path)
	}
	return errs.NotFoundBecause("the upstream has no "+short(path), errs.WithHeader("Cache-Status", doc.Status.Header))
}

// remoteList is a list a remote renders: the key's parts the documents and the directory give, and the renderer.
type remoteList struct {
	path, media string
	// docs are the digests of the stored documents the list is rendered from, "-" for one the upstream does not have.
	docs []string
	// stored says that the list names what the remote stores alone (storedOnly): another rendition.
	stored bool
	// status is the engine's Cache-Status of the first document; fetched the newest fetch of them.
	status  string
	fetched time.Time
	dir     string
	render  func(ctx context.Context, st Store, filter nameFilter) ([]byte, error)
}

// serveRemoteList answers a remote's list for the caller (R-CRAN-016, R-CRAN-018) as serveList answers a local's: a caller who reads the
// whole repository gets the rendition every such caller gets, keyed by the stored documents' digests, the directory's revision (the rows
// of the files the remote holds) and the delivery rules, so a revalidation costs the engine's lookup and one indexed query; a caller whose
// read depends on the name renders on every request, its ETag the key's with the body's digest.
func serveRemoteList(ctx context.Context, rq *formats.Request, w http.ResponseWriter, filter nameFilter, l remoteList) error {
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	rev, err := st.Revision(ctx, rq.RepoRef().ID, l.dir)
	if err != nil {
		return err
	}
	part := ""
	if l.stored {
		part = "!stored"
	}
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: l.path + part + "@" + strings.Join(l.docs, "+") + "#" + formats.DocumentFingerprint(rq), Encoding: "identity",
		Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint, Settings: strconv.FormatInt(rq.Repo.Version, 10),
		RenderVersion: RenderVersion, RevSeq: formats.RevSeq(rev.Revision),
	}
	cache := listPrivate
	if rq.Host.ReadableAnonymously(ctx, rq) {
		cache = listPublic
	}
	changed := l.fetched
	if rev.ChangedAt.After(changed) {
		changed = rev.ChangedAt
	}
	if l.status != "" {
		w.Header().Set("Cache-Status", l.status)
	}
	var body []byte
	etag := keyETag(key, nil)
	if filter == nil {
		if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
			return notModified(w, cache, etag, changed)
		}
		if body, err = rq.Host.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) { return l.render(ctx, st, nil) }); err != nil {
			return err
		}
	} else {
		if body, err = l.render(ctx, st, filter); err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		if etag = keyETag(key, sum[:]); ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
			return notModified(w, cache, etag, changed)
		}
	}
	return writeList(w, rq.Method, l.media, cache, body, etag, changed)
}

// docDigest names a stored document in a rendition's key.
func docDigest(doc *formats.RemoteDocument) string {
	if absentDoc(doc) {
		return "-"
	}
	return hex.EncodeToString(doc.Digest[:16])
}

// handleRemoteIndex is GET and HEAD of a contrib directory's PACKAGES, PACKAGES.gz and PACKAGES.rds of a remote (R-CRAN-016): the three
// forms rendered from the one stored upstream index, PACKAGES.gz or else PACKAGES (Q-CRAN-18), for the caller's view. A directory the
// upstream has no index of is 404.
func (f *Format) handleRemoteIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, loc location, media string) error {
	rq, filter, err := remoteListView(ctx, rq, loc.path())
	if err != nil {
		return err
	}
	x, doc, err := f.upstreamIndexOf(ctx, rq, loc.dir)
	if err != nil {
		return err
	}
	if x == nil {
		return absentList(loc.path(), doc)
	}
	if x.dropped > 0 {
		logOf(ctx, rq).Warn("cran remote index left out entries whose file would leave the repository's root", "dir", loc.dir.String(),
			"entries", x.dropped)
	}
	view, stored := formats.DocumentView(rq), storedOnly(ctx, rq, loc.path())
	return serveRemoteList(ctx, rq, w, filter, remoteList{
		path: loc.path(), media: media, docs: []string{docDigest(doc)}, stored: stored, status: doc.Status.Header, fetched: doc.FetchedAt,
		dir: loc.dir.String(),
		render: func(ctx context.Context, st Store, filter nameFilter) ([]byte, error) {
			if stored {
				files, err := storedFiles(filesView(rq).directory(func(begin func(rows.Revision) error, file func(*rows.File) error) error {
					return st.Directory(ctx, rq.RepoRef().ID, loc.dir.String(), begin, file)
				}), filter)
				if err != nil {
					return nil, err
				}
				ix, err := storedIndex(x, files, view)
				if err != nil {
					return nil, err
				}
				return ix.form(ctx, loc.file)
			}
			held, err := heldFiles(ctx, st, rq.RepoRef().ID, x, filter, view)
			if err != nil {
				return nil, err
			}
			ix, err := servedIndex(x, filter, view, held)
			if err != nil {
				return nil, err
			}
			return ix.form(ctx, loc.file)
		},
	})
}

// heldFiles reads the files the remote holds of a directory and keeps, of each name its upstream's index no longer lists, the newest
// version the view lets pass (R-CRAN-016, R-REPO-079): a client still installs what the remote holds.
func heldFiles(ctx context.Context, st Store, repoID int64, x *upstreamIndex, filter nameFilter, view formats.ExposureView) ([]*rows.File, error) {
	var (
		out  []*rows.File
		cur  string
		best newest
	)
	flush := func() {
		if best.best != nil {
			out = append(out, best.best)
		}
		best = newest{}
	}
	err := st.Directory(ctx, repoID, x.dir.String(), func(rows.Revision) error { return nil }, func(r *rows.File) error {
		if x.lists(r.Name) || (filter != nil && !filter(r.Name)) || (view != nil && !view.Version(r.Name, r.Version)) {
			return nil
		}
		if r.Name != cur {
			flush()
			cur = r.Name
		}
		best.offer(r)
		return nil
	})
	if err != nil {
		return nil, err
	}
	flush()
	return out, nil
}

// remoteUnion says whose entries a remote's index joins.
const remoteUnion = "The upstream's entries and the packages this remote still holds"

// servedIndex is the index a remote serves of a directory (Q-CRAN-19): every entry of its upstream's index that the caller's filter and
// the view let pass, as parsed, then the held files' entries rendered from their stored DESCRIPTIONs.
func servedIndex(x *upstreamIndex, filter nameFilter, view formats.ExposureView, held []*rows.File) (*index, error) {
	names := make([]string, 0, len(x.entries)+len(held))
	recs := make([]dcf.Record, 0, len(x.entries)+len(held))
	for _, e := range x.entries {
		if (filter != nil && !filter(e.name)) || (view != nil && !view.Version(e.name, e.version)) {
			continue
		}
		names, recs = append(names, e.name), append(recs, e.rec)
	}
	for _, r := range held {
		one := newIndex(x.dir.binary())
		if err := one.add(r); err != nil {
			return nil, err
		}
		if len(one.records) == 1 {
			names, recs = append(names, r.Name), append(recs, one.records[0])
		}
	}
	return recordsIndex(x.dir, remoteUnion, names, recs), nil
}

// servedForm is a form of the index served for a caller who reads every name, under no rule, of a remote that holds no file.
func servedForm(ctx context.Context, x *upstreamIndex, held []*rows.File, file string) ([]byte, error) {
	ix, err := servedIndex(x, nil, nil, held)
	if err != nil {
		return nil, err
	}
	return ix.form(ctx, file)
}

// recordsIndex is the index of records as they stand (Q-CRAN-6), joined of what union names. It holds no cell: only PACKAGES.rds needs
// the matrix (index.rds).
func recordsIndex(dir contribDir, union string, names []string, recs []dcf.Record) *index {
	return &index{binary: dir.binary(), names: names, records: recs, union: union, dir: dir.String(), max: indexLimits}
}

// handleRemoteArchive is GET and HEAD of src/contrib/Meta/archive.rds of a remote (R-CRAN-018): the upstream's archived versions read by
// the strict reader, joined with the source versions the remote holds that are not the current one of their name, rendered by R-CRAN-009's
// writer for the caller's view. An upstream without the file serves the stored versions alone, an empty list where there are none
// (H-4424), and so does a caller who may not fill the remote.
func (f *Format) handleRemoteArchive(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq, filter, err := remoteListView(ctx, rq, archivePath)
	if err != nil {
		return err
	}
	arch, adoc, err := f.upstreamArchiveOf(ctx, rq)
	if err != nil {
		return err
	}
	x, idoc, err := f.upstreamIndexOf(ctx, rq, contribDir{kind: dirSource})
	if err != nil {
		return err
	}
	view := formats.DocumentView(rq)
	l := remoteList{
		path: archivePath, media: mediaRDS, docs: []string{docDigest(adoc), docDigest(idoc)}, dir: dirSources, stored: storedOnly(ctx, rq, archivePath),
	}
	if l.stored {
		arch, x = nil, nil
	}
	for _, d := range []*formats.RemoteDocument{adoc, idoc} {
		if d != nil && l.status == "" {
			l.status = d.Status.Header
		}
		if d != nil && !absentDoc(d) && d.FetchedAt.After(l.fetched) {
			l.fetched = d.FetchedAt
		}
	}
	l.render = func(ctx context.Context, st Store, filter nameFilter) ([]byte, error) {
		stored, files := map[string][]rows.File{}, 0
		err := st.Directory(ctx, rq.RepoRef().ID, dirSources, func(rows.Revision) error { return nil }, func(r *rows.File) error {
			files++
			c := *r
			c.Description = nil
			stored[r.Name] = append(stored[r.Name], c)
			return nil
		})
		if err != nil {
			return nil, err
		}
		if arch != nil {
			files += arch.files
		}
		release, err := workmem.Charge(ctx, int64(files)*256)
		if err != nil {
			return nil, err
		}
		defer release()
		v, err := joinedArchive(arch, x, stored, filter, view).Value()
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err := rds.Write(&buf, v); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	return serveRemoteList(ctx, rq, w, filter, l)
}

// joinedArchive is the archive a remote serves (Q-CRAN-21): per name the filter lets pass, by name, the upstream's archived files of the
// versions the view lets pass, and the stored source files of the name whose version is not its current one (the newest the upstream's
// index lists, else the newest stored), each once, oldest first.
func joinedArchive(arch *upstreamArchive, x *upstreamIndex, stored map[string][]rows.File, filter nameFilter, view formats.ExposureView) rds.Archive {
	names := map[string]bool{}
	if arch != nil {
		for n := range arch.pkgs {
			names[n] = true
		}
	}
	for n := range stored {
		names[n] = true
	}
	out := rds.Archive{}
	for _, name := range sortedKeys(names) {
		if filter != nil && !filter(name) {
			continue
		}
		var files []rds.ArchivedFile
		seen := map[string]bool{}
		if arch != nil {
			for _, af := range arch.pkgs[name] {
				_, v, ok := fileName(af.Path[strings.LastIndexByte(af.Path, '/')+1:])
				if view != nil && (!ok || !view.Version(name, v)) {
					continue
				}
				files, seen[af.Path] = append(files, af), true
			}
		}
		current, known := currentVersion(x, name, stored[name])
		for _, r := range stored[name] {
			v, err := version.Parse(r.Version)
			p := name + "/" + r.File
			if seen[p] || (err == nil && known && version.Compare(v, current) == 0) || (view != nil && !view.Version(name, r.Version)) {
				continue
			}
			t := rds.Seconds(r.StoredAt)
			files, seen[p] = append(files, rds.ArchivedFile{Path: p, Size: float64(r.Size), Mode: fileMode, MTime: t, CTime: t, ATime: t}), true
		}
		if len(files) == 0 {
			continue
		}
		slices.SortStableFunc(files, func(a, b rds.ArchivedFile) int {
			return cmp.Or(cmp.Compare(a.MTime, b.MTime), cmp.Compare(a.Path, b.Path))
		})
		out = append(out, rds.ArchivedPackage{Name: name, Files: files})
	}
	return out
}

// currentVersion is a name's current version: the newest the upstream's source index lists, else the newest stored.
func currentVersion(x *upstreamIndex, name string, stored []rows.File) (version.Version, bool) {
	if x != nil {
		if v, ok := x.newest[name]; ok {
			return v, true
		}
	}
	var best newest
	for i := range stored {
		best.offer(&stored[i])
	}
	return best.v, best.ok
}

// handleRemoteFile answers GET and HEAD of a remote's package file at any of its addresses (R-CRAN-015, Q-CRAN-65): the item stored at
// <dir>/<file>, or one fetch from where the gate finds it, held to its entry. The engine refuses a version the rules do not deliver
// before it asks the gate. A HEAD names the file without sending it: a probe of that file (R-REPO-065).
func (f *Format) handleRemoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, loc location) error {
	p := formats.Path{Path: loc.dir.String() + "/" + loc.file}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, fileWriter{ResponseWriter: w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && loc.name != "" {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: loc.name, Version: loc.version, Files: []formats.Path{p}})
	}
	return nil
}
