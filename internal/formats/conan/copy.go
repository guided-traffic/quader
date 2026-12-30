package conan

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/archive"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The copy and the move into another local Conan repository (R-CONAN-015, storage.md R-STOR-019). The unit is a version, and of it the
// revisions at the path that was named:
//
//	<ref> or the version itself         every recipe revision with its binaries
//	<ref>/<rrev>                        the recipe revision with its binaries
//	<ref>/<rrev>/export                 the recipe revision alone
//	<ref>/<rrev>/package[/<pkgid>]      every binary, every revision of one
//	<ref>/<rrev>/package/<pkgid>/<prev> one package revision
//
// A path inside a revision names the revision, which is never taken in part.
//
// A remote holds of a revision what clients asked for, often a recipe without its sources (H-4392). A copy out of one takes the revisions
// the remote holds and has the missing files fetched first (Q-CONAN-57, Q-CONAN-10500):
//
//	CopyFetches ─▶ each revision's `files`, the upstream's list ─▶ the archives it names, .tgz, .txz or .tzst, and its metadata/ files
//	            ─▶ the remote's own fetch and check (fill.go; 404: none)
//	VersionClosure ─▶ the files the remote holds, and its metadata/ files, which it stores as documents
//	OnItemsCopied  ─▶ the manifest names a member no file holds ─▶ 409 conan_not_cached, nothing of the version is copied

var (
	_ formats.VersionCopier = (*Format)(nil)
	_ formats.CopyFetcher   = (*Format)(nil)
	_ formats.ItemsCopier   = (*Format)(nil)
)

// maxCopiedMetadata bounds the metadata/ files of one revision a copy fetches through a remote: each is a request to the upstream.
const maxCopiedMetadata = 100

// VersionClosure implements formats.VersionCopier: the files of the named revisions the source holds, at their own paths, without a
// revision the target holds in other bytes (Q-CONAN-55). What a remote stores below a revision's metadata/ is a document and goes with it.
func (f *Format) VersionClosure(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ref := rows.Reference{Name: v.Package, Version: v.Version}
	held, err := st.HeldRevisions(ctx, nil, repo.ID, ref)
	if err != nil {
		return nil, err
	}
	if len(held) == 0 {
		return nil, notFound("version " + v.Version + " of " + v.Package)
	}
	there := map[rows.Key]rows.HeldRevision{}
	if v.Target.ID != 0 {
		target, err := st.HeldRevisions(ctx, nil, v.Target.ID, ref)
		if err != nil {
			return nil, err
		}
		for _, r := range target {
			there[r.Key] = r
		}
	}
	var documents []string
	if repo.Class == formats.Remote {
		at, err := refs.ParseVersionText(v.Package, v.Version)
		if err != nil {
			return nil, err
		}
		if documents, err = st.StoredMetadata(ctx, nil, repo.ID, at.Path()); err != nil {
			return nil, err
		}
	}
	var out []formats.ClosureItem
	for _, r := range held {
		k := r.Key
		k.RepoID = v.Target.ID
		if !named(r, v.Path) || differs(r, there[k]) {
			continue
		}
		first := len(out)
		for _, x := range r.Files {
			out = append(out, formats.ClosureItem{Source: x.Stored, Target: x.Stored})
		}
		if repo.Class == formats.Remote && len(out) > first {
			out[first].Read = readRevision(ctx, st, repo.ID, r)
		}
		for _, p := range documents {
			if l, ok := parseStored(p); ok && l.key(repo.ID) == r.Key {
				out = append(out, formats.ClosureItem{Source: p, Target: p, Document: true})
			}
		}
	}
	return out, nil
}

// revisionRead is what the closure read for the copier of a revision a remote holds, before the copy's transaction (architecture.md
// R-ARCH-019): it travels with the revision's first file.
type revisionRead struct {
	manifest formats.DocumentRead[*manifest.Manifest] // nil: the remote stores none
	metadata formats.DocumentRead[listedMetadata]
}

// listedMetadata are the metadata/ files the upstream lists of a revision; known is false where the remote stores no list that reads.
type listedMetadata struct {
	names []string
	known bool
}

func readRevision(ctx context.Context, st Store, repoID int64, r rows.HeldRevision) *revisionRead {
	l, ok := parseStored(r.Files[0].Stored)
	if !ok {
		return nil
	}
	l.file = ""
	var out revisionRead
	data, sum, found, err := st.StoredFile(ctx, repoID, l.stored(manifest.FileName), manifest.MaxBytes)
	if out.manifest.SHA256, out.manifest.Err = sum, err; found && err == nil {
		out.manifest.Value, out.manifest.Err = manifest.Parse(data)
	}
	names, known, sum, err := listedFiles(ctx, st, repoID, l)
	out.metadata.SHA256, out.metadata.Err = sum, err
	out.metadata.Value = listedMetadata{names: slices.DeleteFunc(names, func(n string) bool { return !isMetadata(n) }), known: known}
	return &out
}

// lacking is a revision of a copy's unit by the files the remote holds of it.
type lacking struct {
	l     location
	names []string // the paths in the revision
}

// has reports a file of the archive kind of the name.
func (r lacking) has(name string) bool {
	a, _ := archive.ParseName(name)
	return slices.ContainsFunc(r.names, func(held string) bool { h, ok := archive.ParseName(held); return ok && h.Kind == a.Kind })
}

// CopyFetches implements formats.CopyFetcher (Q-CONAN-10500): of each revision the upstream's list of its files first, and by that list
// the file that identifies the revision and the archives the remote holds no file of, under the names the upstream has them, and the
// metadata/ files, of which one the remote stores already is read again once its period is over. Without a list the revision's manifest
// says what is missing, and an archive is asked for by the name Conan gives it by default; OnItemsCopied holds the revision to its
// manifest either way.
func (*Format) CopyFetches(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, paths []string) ([]formats.CopyFetch, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	var out []formats.CopyFetch
	for _, r := range revisionsAt(paths) {
		out = append(out, formats.CopyFetch{Path: r.l.document(segFiles), Listing: true})
		listed, known, _, err := listedFiles(ctx, st, repo.ID, r.l)
		if err != nil {
			return nil, err
		}
		if !known {
			if listed, err = r.byManifest(ctx, st, repo.ID); err != nil {
				return nil, err
			}
		}
		if !slices.Contains(r.names, r.l.named()) {
			out = append(out, formats.CopyFetch{Path: r.l.stored(r.l.named())})
		}
		var missing, stored []formats.CopyFetch
		for _, name := range listed {
			at := r.l
			at.file = name
			switch kind := at.kind(); {
			case kind == fileArchive && !r.has(name):
				r.names = append(r.names, name)
				out = append(out, formats.CopyFetch{Path: r.l.stored(name)})
			case kind == fileMetadata && slices.Contains(r.names, name):
				stored = append(stored, formats.CopyFetch{Path: r.l.stored(name), Optional: true})
			case kind == fileMetadata:
				missing = append(missing, formats.CopyFetch{Path: r.l.stored(name), Optional: true})
			}
		}
		// Those the remote lacks first: a copy made again brings the next of a revision past the bound.
		metadata := append(missing, stored...)
		out = append(out, metadata[:min(len(metadata), maxCopiedMetadata)]...)
	}
	return out, nil
}

// revisionsAt sorts the stored paths by revision, in the order of the first path of each.
func revisionsAt(paths []string) []*lacking {
	at := map[location]*lacking{}
	var out []*lacking
	for _, p := range paths {
		l, ok := parseStored(p)
		if !ok {
			continue
		}
		file := l.file
		l.file = ""
		if at[l] == nil {
			at[l] = &lacking{l: l}
			out = append(out, at[l])
		}
		at[l].names = append(at[l].names, file)
	}
	return out
}

// byManifest names by default the archives the revision may lack, none of one its stored manifest says is whole.
func (r *lacking) byManifest(ctx context.Context, st Store, repoID int64) ([]string, error) {
	data, _, found, err := st.StoredFile(ctx, repoID, r.l.stored(manifest.FileName), manifest.MaxBytes)
	if err != nil {
		return nil, err
	}
	if found {
		if m, err := manifest.Parse(data); err == nil && archive.Missing(m, r.l.isRecipe(), r.names) == "" {
			return nil, nil
		}
	}
	if r.l.isRecipe() {
		return []string{archive.Export.Default(), archive.Sources.Default()}, nil
	}
	return []string{archive.Package.Default()}, nil
}

// CopyFetchFailed implements formats.CopyFetcher: a file of a revision the remote could neither give nor fetch refuses the version.
func (*Format) CopyFetchFailed(path string) error {
	return errs.E(errs.Conflict, errs.CodeConanNotCached, "The remote does not hold "+path+" and could not fetch it.")
}

// whole holds a revision copied out of a remote to what an upload of it must bring: every file its manifest names members of, and no
// archive the check gave up on.
func (c *change) whole(source formats.RepoRef, r copied) error {
	if source.Class != formats.Remote {
		return nil
	}
	name := "the revision " + r.l.revision() + " of " + r.l.ref.String()
	if r.source.Unchecked != "" {
		return untrusted.UploadRefusedBecause(name, r.source.Unchecked+" is past the bounds of the archive check.")
	}
	if r.read == nil {
		return errs.DocumentChanged() // the closure reads it of every revision of a remote
	}
	m, err := r.read.manifest.Of(c.st.FileDigest(c.ctx, c.tx, source.ID, r.l.stored(manifest.FileName)))
	if err != nil {
		return err
	}
	missing := manifest.FileName
	if m != nil {
		names := make([]string, len(r.files))
		for i, f := range r.files {
			names[i] = f.path
		}
		missing = archive.Missing(m, r.l.isRecipe(), names)
	}
	if missing == "" {
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeConanNotCached,
		"The remote holds "+name+" without its "+missing+", which the upstream did not give; copy the folder of a revision it holds whole.")
}

// named reports whether a copy of path takes the revision: a file of it lies at or below the path, or the path inside the revision.
func named(r rows.HeldRevision, path string) bool {
	if path == "" {
		return true
	}
	if l, ok := parseStored(path); ok {
		l.file = ""
		return slices.ContainsFunc(r.Files, func(f rows.File) bool { return strings.HasPrefix(f.Stored, l.dir()) })
	}
	return slices.ContainsFunc(r.Files, func(f rows.File) bool { return strings.HasPrefix(f.Stored, path+"/") }) || insideOf(r, path)
}

// insideOf reports a folder inside the revision, below its metadata/.
func insideOf(r rows.HeldRevision, path string) bool {
	for _, f := range r.Files {
		if f.Path == manifest.FileName {
			return strings.HasPrefix(path+"/", strings.TrimSuffix(f.Stored, manifest.FileName))
		}
	}
	return false
}

// differs reports a revision the target holds whose files are not the source's bytes: the same content packed another time. The target
// keeps its own.
func differs(r, target rows.HeldRevision) bool {
	if target.ID == 0 {
		return false
	}
	sums := make(map[string][32]byte, len(target.Files))
	for _, f := range target.Files {
		sums[f.Path] = f.SHA256
	}
	return slices.ContainsFunc(r.Files, func(f rows.File) bool {
		return !isMetadata(f.Path) && sums[f.Path] != f.SHA256
	})
}

// copied is a revision of a copy's unit: the linked files of the target and the source's row.
type copied struct {
	changedRevision
	items  []formats.CopiedItem // of files, in the same order
	source rows.HeldRevision
	read   *revisionRead // of a remote source
	// fresh says that the target did not hold the revision.
	fresh bool
}

// stored are the revision's files in the target.
func (r copied) stored() []rows.File {
	out := make([]rows.File, len(r.items))
	for i, it := range r.items {
		out[i] = rows.File{ItemID: it.Target.ID, Path: r.files[i].path, Stored: it.Target.Path, SHA256: [32]byte(it.SHA256), Size: it.Size}
	}
	return out
}

// OnItemsCopied implements formats.ItemsCopier: each revision of the unit is stored as the upload of its files stores it, in the copy's
// transaction. The files are the source's and were checked there, so nothing is read again. The target decides as it decides an upload: the
// package's ownership, the claim of a first version, the recipe revision a binary needs, and that a revision it holds never changes. The
// revisions take the target's time, in the source's order, so that "latest" is what arrived last (Q-CONAN-56).
func (f *Format) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	c := &change{
		ctx: ctx, tx: tx, st: st, repo: e.Target, packages: e.Packages, ref: rows.Reference{Name: e.TargetPackage, Version: e.TargetVersion},
	}
	if err := c.lock(); err != nil {
		return err
	}
	revisions, err := c.copiedRevisions(e)
	if err != nil {
		return err
	}
	live, err := c.packages.Versions(ctx, c.pkg)
	if err != nil {
		return err
	}
	_, at, err := c.packages.BumpRevision(ctx, c.pkg)
	if err != nil {
		return err
	}
	for i := range revisions {
		if err := c.whole(e.Source, revisions[i]); err != nil {
			return err
		}
		if err := c.take(&revisions[i], at.Add(-time.Duration(len(revisions)-1-i)*time.Microsecond)); err != nil {
			return err
		}
	}
	if err := c.publish(e, live, revisions); err != nil {
		return err
	}
	if err := c.sayMissingMetadata(e, revisions); err != nil {
		return err
	}
	return c.settle(true)
}

// noteMetadataMissing is the note of a version that was copied out of a remote without every metadata/ file its upstream has.
const noteMetadataMissing = "conan_metadata_missing"

// sayMissingMetadata tells whoever copies out of a remote that the copy lacks a metadata/ file the upstream lists, or that the upstream's
// list could not be read (Q-CONAN-10500).
func (c *change) sayMissingMetadata(e formats.CopyEvent, revisions []copied) error {
	if e.Source.Class != formats.Remote {
		return nil
	}
	missing := 0
	for _, r := range revisions {
		listed, err := r.read.metadata.Of(c.st.DocumentDigest(c.ctx, c.tx, e.Source.ID, r.l.document(segFiles)))
		if err != nil {
			return err
		}
		if !listed.known {
			e.Say(formats.CopyNote{Code: noteMetadataMissing, Text: "Whether the upstream of " + e.Source.Name.String() + " has files below metadata/ of " +
				r.l.ref.String() + " could not be learned; a copy made again later asks for them again."})
			return nil
		}
		for _, name := range listed.names {
			if !r.holds(name) {
				missing++
			}
		}
	}
	if missing > 0 {
		e.Say(formats.CopyNote{Code: noteMetadataMissing, Text: strconv.Itoa(missing) + " of the files below metadata/ that the upstream of " +
			e.Source.Name.String() + " lists of " + c.ref.Name + "/" + c.ref.Version + " are not in the copy; a copy made again later asks for them again."})
	}
	return nil
}

// copiedRevisions sorts a unit's files by revision, the recipe revisions first and each kind in the order of the source's times, and holds
// each revision to the source's row.
func (c *change) copiedRevisions(e formats.CopyEvent) ([]copied, error) {
	held, err := c.st.HeldRevisions(c.ctx, c.tx, e.Source.ID, rows.Reference{Name: e.Package, Version: e.Version})
	if err != nil {
		return nil, err
	}
	source := make(map[rows.Key]rows.HeldRevision, len(held))
	for _, r := range held {
		source[r.Key] = r
	}
	byPath := make(map[string]formats.CopiedItem, len(e.Items))
	targets := make([]formats.ItemRef, len(e.Items))
	for i, it := range e.Items {
		byPath[it.Target.Path], targets[i] = it, it.Target
	}
	var out []copied
	for _, g := range changesIn(targets) {
		for _, r := range g.revisions {
			src, ok := source[r.l.key(e.Source.ID)]
			if !ok || g.ref != c.ref || slices.ContainsFunc(src.Files, func(f rows.File) bool { return !isMetadata(f.Path) && !r.holds(f.Path) }) {
				return nil, errs.E(errs.Conflict, errs.CodeConflict,
					"The source no longer holds the revision "+r.l.revision()+" of "+r.l.ref.String()+" as the copy planned it; copy it again.")
			}
			x := copied{changedRevision: r, source: src}
			for _, f := range r.files {
				it := byPath[f.item.Path]
				x.items = append(x.items, it)
				if read, ok := it.Read.(*revisionRead); ok {
					x.read = read
				}
			}
			out = append(out, x)
		}
	}
	slices.SortStableFunc(out, func(a, b copied) int {
		if a.l.isRecipe() != b.l.isRecipe() {
			if a.l.isRecipe() {
				return -1
			}
			return 1
		}
		return cmp.Or(a.source.RevisedAt.Compare(b.source.RevisedAt), cmp.Compare(a.source.ID, b.source.ID))
	})
	return out, nil
}

// take records the files of a copied revision in the target and completes one the target did not hold at its time.
func (c *change) take(r *copied, at time.Time) error {
	k := r.l.key(c.repo.ID)
	row, err := c.st.TakeRevision(c.ctx, c.tx, k)
	if err != nil {
		return err
	}
	name := "the revision " + r.l.revision() + " of " + r.l.ref.String()
	for i, f := range r.files {
		if row.Held && !isMetadata(f.path) && !r.items[i].Unchanged {
			return errs.E(errs.Conflict, errs.CodeConflict, "The target holds "+name+" with another "+f.path+"; a revision never changes.")
		}
		if err := c.st.PutFile(c.ctx, c.tx, row.ID, f.item.ID, f.path); err != nil {
			return err
		}
	}
	if row.Held {
		return nil
	}
	r.fresh = true
	if err := c.alone(row, r.changedRevision, name); err != nil {
		return err
	}
	if !r.l.isRecipe() {
		recipe, found, err := c.st.Revision(c.ctx, c.tx, k.Recipe())
		if err != nil {
			return err
		}
		if !found || !recipe.Held {
			return errs.E(errs.Conflict, errs.CodeConanRecipeMissing,
				"The target does not hold the recipe revision "+r.l.rrev+" of this binary; copy the folder of the recipe revision with its binaries.")
		}
	}
	return c.st.CompleteCopy(c.ctx, c.tx, row.ID, r.source.ID, at)
}

// publish decides the ownership of the revisions the target did not hold, links what arrived to the version and records each.
func (c *change) publish(e formats.CopyEvent, live []formats.VersionRow, revisions []copied) error {
	var pub rows.Published
	if i := slices.IndexFunc(revisions, func(r copied) bool { return r.fresh }); i >= 0 {
		target := formats.Target{
			Package: c.ref.Name, Version: c.ref.Version, Path: revisions[i].items[0].Target.Path, Actions: []formats.Action{formats.ActionDeploy},
		}
		if err := c.packages.Claim(c.ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
			return err
		}
		if len(live) == 0 {
			res, err := c.packages.AutoClaim(c.ctx, c.ref.Name)
			if err != nil {
				return err
			}
			pub.Claim = res.String()
		}
	}
	lead, err := c.newestRecipe()
	if err != nil {
		return err
	}
	v, err := c.version(live, lead, e.Actor)
	if err != nil {
		return err
	}
	for _, r := range revisions {
		for _, it := range r.items {
			if it.Unchanged && !r.fresh {
				continue
			}
			if err := c.packages.LinkItem(c.ctx, it.Target, v, false); err != nil {
				return err
			}
		}
		if !r.fresh {
			continue
		}
		pub.RepoKey, pub.Key, pub.Files = c.repo.Name.String(), r.l.key(c.repo.ID), r.stored()
		pub.Actor, pub.CopiedFrom = e.Actor, e.Source.Name.String()
		if err := c.st.RecordPublished(c.ctx, c.tx, pub); err != nil {
			return err
		}
		pub.Claim = "" // the claim is the first version's
	}
	return nil
}
