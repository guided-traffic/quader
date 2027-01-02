package conan

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/archive"
	"github.com/guided-traffic/quader/internal/formats/conan/conaninfo"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/recipe"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The files a remote stores (R-CONAN-018, Q-CONAN-21): each is fetched once and held to its revision before it is stored, by the checks of
// an upload. The revision is the hash of its manifest, so the manifest is fetched before any other file of it.
//
//	GET conan_package.tgz ─▶ BeforeArtifact ─┬▶ latest, else revisions: names the revision and its time, else 404
//	                                         └▶ conanmanifest.txt, where it is not stored (a remote that stores none: passed_manifest.go)
//	                      ─▶ InspectFill: the manifest ↔ the revision; conanfile.py, conaninfo.txt, the archive's members ↔ the manifest
//	                      ─▶ OnCommit: the file's row; with the manifest and the named file the revision is complete, at the upstream's time

var (
	_ formats.FillInspector     = remoteAdapter{}
	_ formats.FillStreamer      = remoteAdapter{}
	_ formats.LeadFillInspector = remoteAdapter{}
)

// fetchedFile reads the path of a file of a revision a remote stores as an artifact.
func fetchedFile(p formats.Path) (location, bool) {
	l, ok := parseStored(p.Path)
	return l, ok && !p.Folder && l.kind() != fileMetadata
}

// BeforeArtifact makes sure the remote knows the revision of a file before the file is fetched: its time from the upstream's latest or
// revisions, and its manifest, which every other file is held to. No digest is announced, as the upstream's lists name none. A stored file
// and the cache view ask nothing.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	l, ok := fetchedFile(p)
	if !ok || rq.CacheView {
		return formats.Digests{}, nil
	}
	manifestsOf(ctx).only(manifestKey{repo: rq.Repo.NumericID(), path: l.stored(manifest.FileName)})
	if _, found, err := h.Remote().Cached(ctx, rq, p); err != nil || found {
		return formats.Digests{}, err
	}
	if l.kind() == fileManifest {
		return formats.Digests{}, listedUpstream(ctx, h, rq, l)
	}
	return formats.Digests{}, fetchManifest(ctx, h, rq, l)
}

// listedUpstream is 404 for a revision neither latest nor revisions of the upstream names: without its time it could be listed nowhere.
func listedUpstream(ctx context.Context, h formats.Host, rq *formats.Request, l location) error {
	for _, d := range revisionDocs(l) {
		doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: l.document(d.seg())}, "")
		if err != nil {
			return err
		}
		if doc.Status.Negative {
			continue
		}
		a, err := readDocument(ctx, d, doc)
		if err != nil {
			return err
		}
		if _, ok := a.timeOf(l.revision()); ok {
			return nil
		}
	}
	return notFound("revision " + l.revision() + " of " + l.ref.String())
}

// revisionDocs are the documents that name the location's revision with its time: latest, which an install has just read, then revisions.
func revisionDocs(l location) []document {
	return []document{{kind: docLatest, l: l}, {kind: docRevisions, l: l}}
}

// timeOf is the time the answer gives a revision.
func (a docAnswer) timeOf(rev string) (time.Time, bool) {
	i := slices.IndexFunc(a.revisions, func(d rows.Dated) bool { return d.Revision == rev })
	if i < 0 {
		return time.Time{}, false
	}
	return a.revisions[i].RevisedAt, true
}

// fetchManifest has the engine store the revision's manifest, unless the remote holds it, and on a remote that stores no artifact fetches
// it for the request alone. One whose object is lost is fetched again (Q-REPO-202).
func fetchManifest(ctx context.Context, h formats.Host, rq *formats.Request, l location) error {
	p := formats.Path{Path: l.stored(manifest.FileName)}
	if _, found, err := h.Remote().Cached(ctx, rq, p); found || err != nil && !errs.ContentLost(err) {
		return err
	}
	if s, ok := rq.Repo.Remote(); ok && !s.Cache.StoreArtifacts {
		return fetchPassed(ctx, h, rq, l, p)
	}
	_, err := h.Remote().FetchOwn(ctx, rq, p, formats.Digests{}, 0)
	return manifestUnread(l, err)
}

// manifestUnread names the revision in the error of a manifest that did not arrive whole; any other error stays, nil included.
func manifestUnread(l location, err error) error {
	if errors.Is(err, formats.ErrOwnFetchCut) {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The manifest of the revision "+l.revision()+" could not be read.", errs.WithCause(err))
	}
	return err
}

// InspectsFill declares the check of every file of a revision.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, ok := fetchedFile(p)
	return ok
}

// StreamsFill lets an archive reach the client while it arrives, as a package of hundreds of megabytes would outlast the client's read
// timeout: the check runs before its last bytes go out, and a refusal cuts the answer.
func (remoteAdapter) StreamsFill(p formats.Path) bool {
	l, ok := fetchedFile(p)
	return ok && l.kind() == fileArchive
}

// LeadsFill names conanfile.py the file that stands for a version.
func (remoteAdapter) LeadsFill(p formats.Path) bool {
	l, ok := fetchedFile(p)
	return ok && l.isRecipe() && l.kind() == fileNamed
}

// InspectFill holds a fetched file to its revision (R-CONAN-018). A file that does not match, or that does not read, is 502 and is not
// stored; an archive past the bounds of the check alone is stored with a mark (Q-CONAN-49).
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	l, ok := fetchedFile(p)
	if !ok {
		return nil, nil
	}
	out := &formats.Inspection{Package: l.ref.Name, Version: l.ref.VersionText()}
	own, err := a.hold(ctx, rc, l, sp)
	switch e, refused := errs.As(err); {
	case err == nil:
		out.Payload = fetchedRevisionOf(ctx, rc, l, own)
		return out, nil
	case l.kind() == fileArchive && pastBounds(err):
		out.Properties = map[string]string{rows.PropUnchecked: "true"}
		out.Payload = fetchedRevisionOf(ctx, rc, l, nil)
		return out, nil
	case refused && e.Kind == errs.Invalid:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The upstream's file does not match its revision.",
			errs.WithCause(err))
	}
	return nil, err
}

// pastBounds tells an archive the check gave up on, for its size or for the time it took, from one it refused: the archive check names
// the bound it crossed as the cause of its refusal.
func pastBounds(err error) bool { return untrusted.IsTooLarge(errors.Unwrap(err)) }

// namedFacts is what the check of a named file read for the commit, which keeps it in the revision's row: a conaninfo.txt's text, or the
// facts of a conanfile.py (Q-CONAN-63).
type namedFacts struct {
	conaninfo, recipe []byte
}

// fetchedRevision is the payload of a fetched file's inspection: what the commit completes the file's revision with. What the remote stores of
// it is read here and not in the commit's transaction, which compares the digests (architecture.md R-ARCH-019).
type fetchedRevision struct {
	complete bool                              // the revision is complete: own and named are not read
	own      *namedFacts                       // the fetched file is the named file
	named    formats.DocumentRead[*namedFacts] // otherwise the stored one; nil where none is stored
	answers  []formats.DocumentRead[listing]   // of revisionDocs, up to the first that lists the revision
}

// listing is what a stored latest or revisions says of a revision: that it lists it, with its time, or, of a revisions, which speaks for
// every revision of its level, that it leaves it out or lists none at all (R-REPO-079, Q-CONAN-79).
type listing struct {
	listed         bool
	at             time.Time
	unlisted, none bool
}

// fetchedRevisionOf reads what the commit needs of the revision of the location. It is nil for a file that is passed through.
func fetchedRevisionOf(ctx context.Context, rc formats.RemoteContext, l location, own *namedFacts) *fetchedRevision {
	st, ok := rc.Data.(Store)
	if !ok || st == nil || rc.Repo == nil || rc.PassesThrough {
		return nil
	}
	repoID := rc.Repo.NumericID()
	r, found, err := st.Revision(ctx, nil, l.key(repoID))
	out := &fetchedRevision{complete: err == nil && found && r.Complete, own: own}
	if own == nil && !out.complete {
		out.named = storedNamed(ctx, st, repoID, l)
	}
	for _, d := range revisionDocs(l) {
		says := storedListing(ctx, st, repoID, d)
		out.answers = append(out.answers, says)
		if says.Err != nil || says.Value.listed {
			break
		}
	}
	return out
}

// storedNamed reads the named file of the location's revision, which an earlier fill stored.
func storedNamed(ctx context.Context, st Store, repoID int64, l location) (out formats.DocumentRead[*namedFacts]) {
	limit := int64(conaninfo.MaxBytes)
	if l.isRecipe() {
		limit = recipe.MaxBytes + 1
	}
	data, sum, found, err := st.StoredFile(ctx, repoID, l.stored(l.named()), limit)
	if out.SHA256, out.Err = sum, err; err != nil || !found {
		return out
	}
	if !l.isRecipe() {
		out.Value = &namedFacts{conaninfo: data}
		return out
	}
	facts, err := recipeFacts(func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil })
	out.Value, out.Err = &namedFacts{recipe: facts}, err
	return out
}

// storedListing reads what the answer the remote stores says of the document's revision; one that is not stored or does not read says
// nothing.
func storedListing(ctx context.Context, st Store, repoID int64, d document) (out formats.DocumentRead[listing]) {
	body, sum, found, err := st.StoredDocument(ctx, repoID, d.l.document(d.seg()), maxAnswerBytes)
	if out.SHA256, out.Err = sum, err; err != nil || !found {
		return out
	}
	if a, err := readAnswer(d, body); err == nil {
		at, ok := a.timeOf(d.l.revision())
		whole := d.kind == docRevisions
		out.Value = listing{listed: ok, at: at, unlisted: whole && !ok, none: whole && len(a.revisions) == 0}
	}
	return out
}

// hold runs the checks of R-CONAN-012 that one file allows, and returns what the commit keeps of a named file.
func (a remoteAdapter) hold(ctx context.Context, rc formats.RemoteContext, l location, sp formats.Spooled) (*namedFacts, error) {
	if l.kind() == fileManifest {
		release, err := workmem.Charge(ctx, manifest.Cost(sp.Size()))
		if err != nil {
			return nil, err
		}
		defer release()
		_, err = readManifest(l, sp)
		return nil, err
	}
	m, done, err := manifestOf(ctx, rc, l)
	if err != nil {
		return nil, err
	}
	defer done()
	rev := archive.NewPackage(m)
	if l.isRecipe() {
		rev = archive.NewRecipe(m)
	}
	if l.kind() != fileNamed {
		return nil, a.holdArchive(ctx, m, rev, l, sp)
	}
	sum := sp.Digests().MD5
	if len(sum) == 0 {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conan: a fetched file has no MD5")
	}
	if err := rev.Named(l.file, hex.EncodeToString(sum)); err != nil {
		return nil, err
	}
	if l.isRecipe() {
		facts, err := recipeFacts(sp.Open)
		return &namedFacts{recipe: facts}, err
	}
	info, err := readConaninfo(l, sp.Open)
	return &namedFacts{conaninfo: info}, err
}

// holdArchive holds an archive's members to the manifest, and for a package, whose one archive holds every line but conaninfo.txt's, the
// manifest to the archive.
func (a remoteAdapter) holdArchive(ctx context.Context, m *manifest.Manifest, rev *archive.Revision, l location, sp formats.Spooled) error {
	file, _ := archive.ParseName(l.file) // kind has read the name
	r, err := sp.Open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	ms, err := archive.Read(ctx, r, file, a.f.limits())
	if err != nil {
		return err
	}
	if err := rev.Archive(ms); err != nil || l.isRecipe() {
		return err
	}
	info, _ := m.MD5(conaninfo.FileName)
	if err := rev.Named(conaninfo.FileName, info); err != nil {
		return err
	}
	return rev.Done()
}

// manifestOf reads the manifest of the location's revision, which BeforeArtifact fetched and which was held to the revision then: the one
// the request holds for this repository, else the stored one. done lets go of it once the file was checked.
func manifestOf(ctx context.Context, rc formats.RemoteContext, l location) (m *manifest.Manifest, done func(), err error) {
	if rc.Repo == nil {
		return nil, nil, errs.E(errs.Internal, errs.CodeInternal, "conan: the fill has no repository")
	}
	if held, ok := manifestsOf(ctx).take(manifestKey{repo: rc.Repo.NumericID(), path: l.stored(manifest.FileName)}); ok {
		if m, err = manifest.Parse(held.data); err != nil {
			held.release()
			return nil, nil, err
		}
		return m, held.release, nil
	}
	m, err = storedManifest(ctx, rc, l)
	return m, func() {}, err
}

// storedManifest reads the manifest the remote stores.
func storedManifest(ctx context.Context, rc formats.RemoteContext, l location) (*manifest.Manifest, error) {
	st, err := portOf(rc.Data)
	if err != nil {
		return nil, err
	}
	data, _, found, err := st.StoredFile(ctx, rc.Repo.NumericID(), l.stored(manifest.FileName), manifest.MaxBytes)
	if err != nil {
		return nil, err
	}
	if !found {
		// Removed since BeforeArtifact stored it, or passed through without a manifest of the request: no file goes out unchecked, and the
		// next request fetches the manifest again.
		return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "The manifest of the revision is gone; try again.", errs.WithRetryAfter(time.Second))
	}
	return manifest.Parse(data)
}

// commitFill records a file a remote stored, in its transaction: the file of its revision, and with the manifest and the named file the
// revision complete at the upstream's time, so that the held revisions, the search and the screens read a remote's revisions as a local's.
// The version comes with its first complete recipe revision and takes every file stored for it. Nothing is claimed and no event is
// recorded: nobody published anything.
func commitFill(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent) error {
	l, ok := fetchedFile(c.Path)
	if !ok {
		return nil
	}
	var read *fetchedRevision
	if c.Inspection != nil {
		read, _ = c.Inspection.Payload.(*fetchedRevision)
	}
	// The answers' rows before the package's, as their own fills take them: such a fill waits for this one and then finds the revision.
	says, err := read.holdAnswers(ctx, tx, st, c.Repo.ID, l)
	if err != nil {
		return err
	}
	pkg, live, err := lockPackage(ctx, c, l)
	if err != nil {
		return err
	}
	key := l.key(c.Repo.ID)
	r, err := st.TakeFetched(ctx, tx, key, says.unlisted)
	if err != nil {
		return err
	}
	if err := st.PutFile(ctx, tx, r.ID, c.Item.ID, l.file); err != nil {
		return err
	}
	if c.Inspection != nil && len(c.Inspection.Properties) > 0 {
		if err := c.Packages.SetProperties(ctx, c.Item, c.Inspection.Properties); err != nil {
			return err
		}
	}
	completed := false
	if !r.Complete {
		if r.Complete, err = completeFetched(ctx, tx, st, l, key, r.ID, read, says.at); err != nil {
			return err
		}
		completed = r.Complete
	}
	if err := linkFetched(ctx, tx, st, c, l, linkage{pkg: pkg, live: live, complete: r.Complete, unlisted: says.none}); err != nil {
		return err
	}
	if completed && l.isRecipe() {
		if err := putVersionDependencies(ctx, tx, st, c.Packages, pkg, l.ref.VersionText()); err != nil {
			return err
		}
	}
	_, _, err = c.Packages.BumpRevision(ctx, pkg)
	return err
}

// putVersionDependencies writes the dependencies of a live version from its newest recipe revision, which a commit may have changed
// (R-API-086); a version that is gone has none to write.
func putVersionDependencies(ctx context.Context, tx formats.Tx, st Store, w formats.PackageWriter, pkg formats.PackageRef, version string) error {
	live, err := w.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(live, func(v formats.VersionRow) bool { return v.Version == version })
	if i < 0 {
		return nil
	}
	return st.PutDependencies(ctx, tx, int64(live[i].ID))
}

// completeFetched completes a revision whose manifest and named file are stored, at at, the time the upstream's documents give it, with
// what the fetched file's inspection read of both. The gate read that time from the documents a moment ago; a revision whose document went
// since has the time of its completion.
func completeFetched(ctx context.Context, tx formats.Tx, st Store, l location, key rows.Key, id int64, read *fetchedRevision, at time.Time) (bool, error) {
	files, err := st.Files(ctx, tx, id)
	if err != nil {
		return false, err
	}
	holds := func(name string) bool {
		return slices.ContainsFunc(files, func(f rows.File) bool { return f.Path == name })
	}
	if !holds(manifest.FileName) || !holds(l.named()) {
		return false, nil
	}
	if read == nil || read.complete {
		return false, errs.DocumentChanged() // the inspection found the revision complete, which it is no more: it reads both now
	}
	named := read.own
	if named == nil {
		if named, err = read.named.Of(st.FileDigest(ctx, tx, key.RepoID, l.stored(l.named()))); err != nil {
			return false, err
		}
	}
	switch {
	case named != nil:
	case l.isRecipe():
		named = &namedFacts{}
	default:
		return false, nil // a conaninfo.txt that does not read is no binary's
	}
	if at.IsZero() {
		at = time.Now().UTC().Truncate(time.Microsecond)
	}
	return true, st.Complete(ctx, tx, id, at, named.conaninfo, named.recipe)
}

// holdAnswers holds the answers the inspection read until tx ends (architecture.md Q-ARCH-150140) and returns what they say of the
// location's revision; nothing where the inspection read none. An answer replaced since gives the commit up (formats.DocumentRead).
func (r *fetchedRevision) holdAnswers(ctx context.Context, tx formats.Tx, st Store, repoID int64, l location) (listing, error) {
	var out listing
	if r == nil {
		return out, nil
	}
	docs := revisionDocs(l)
	for i, read := range r.answers {
		says, err := read.Of(st.HoldDocumentDigest(ctx, tx, repoID, l.document(docs[i].seg())))
		if err != nil || says.listed {
			return says, err
		}
		out = says
	}
	return out, nil
}

// linkage is what linkFetched knows of a fetched file's version: its locked package with the live versions, whether the file's revision is
// complete, and whether the upstream lists no revision of the version (Q-CONAN-78).
type linkage struct {
	pkg                formats.PackageRef
	live               []formats.VersionRow
	complete, unlisted bool
}

// linkFetched links a fetched file to the version of its reference. A complete recipe revision creates the version where there is none,
// with conanfile.py as its lead and every file stored before it; conanfile.py of the newest revision held is the lead from then on.
func linkFetched(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, l location, k linkage) error {
	item := func(f rows.File) formats.ItemRef { return formats.ItemRef{ID: f.ItemID, Repo: c.Repo, Path: f.Stored} }
	v, found := versionOf(k.live, l)
	if found && (!k.complete || !l.isRecipe()) {
		return c.Packages.LinkItem(ctx, c.Item, v, false)
	}
	if !k.complete || !l.isRecipe() {
		return nil // no recipe revision is complete: the version comes with it and takes this file then
	}
	newest, err := st.Revisions(ctx, tx, l.key(c.Repo.ID), 1)
	if err != nil {
		return err
	}
	files, err := st.VersionFiles(ctx, tx, c.Repo.ID, l.ref.Name, l.ref.VersionText())
	if err != nil {
		return err
	}
	lead := slices.IndexFunc(files, func(f rows.File) bool { return f.Stored == l.stored(l.named()) })
	switch leads := len(newest) == 0 || newest[0].Revision == l.rrev; {
	case !found && lead < 0:
		return nil // complete once, its conanfile.py lost since: the version comes with it again
	case found && lead >= 0 && leads:
		if err := c.Packages.LinkItem(ctx, item(files[lead]), v, true); err != nil || files[lead].ItemID == c.Item.ID {
			return err
		}
		fallthrough
	case found:
		return c.Packages.LinkItem(ctx, c.Item, v, false)
	}
	ref, text := item(files[lead]), l.ref.VersionText()
	v, err = c.Packages.InsertVersion(ctx, k.pkg, formats.NewVersion{
		Version: text, DisplayVersion: text, LeadItem: &ref, CreatedBy: c.Actor, Unlisted: k.unlisted,
	})
	if err != nil {
		return err
	}
	for i, f := range files {
		if i == lead {
			continue
		}
		if err := c.Packages.LinkItem(ctx, item(f), v, false); err != nil {
			return err
		}
	}
	return nil
}
