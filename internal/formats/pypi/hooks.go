package pypi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// upload travels from the upload through the item store to OnCommit as the payload of the file's commit.
type upload struct {
	in            *incoming
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// companion is the payload of a file's companion committed beside it, a wheel's core metadata (R-PYPI-008) or a file's provenance
// (R-PYPI-027): an item of the project's folder that no version links, so that a read of it is no fetch of the version (FetchAnyFile,
// Q-PYPI-8).
type companion struct{}

var _ formats.ItemsRestorer = (*Format)(nil)

// OnCommit runs in the transaction that wrote an item (R-PYPI-009, R-PYPI-010). The file of an upload takes the package row lock,
// checks its name's row again under it (another upload may have taken the name meanwhile), joins the version of its canonical form or
// creates it (claiming the project for its first version), sets the file's properties, records the file's row and package.published.
// A wheel's core metadata and a file's provenance are the file's companions and change no row. A file a remote stored is recorded by commitFill (R-PYPI-013).
// Anything else is refused: a distribution enters a local PyPI repository through its upload, the deploy through /files/ included
// (R-PYPI-011), and a file that reached it any other way would be one no page lists.
func (f *Format) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	switch p := c.Payload.(type) {
	case *upload:
		return f.commitFile(ctx, tx, c, p)
	case *companion:
		return nil
	}
	if c.Origin == formats.OriginFill && c.Repo.Class == formats.Remote {
		return f.commitFill(ctx, tx, c)
	}
	return errs.E(errs.Conflict, errs.CodeConflict,
		"A distribution file reaches a PyPI repository through its upload API or a deploy through /files/; a copy, a move or a write of a "+
			"generated file is not accepted.")
}

func (f *Format) commitFile(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	in := p.in
	// The package row lock first: the name's row is read after it, so an upload racing another of the same name, or a delete of it,
	// sees the other's row, never neither.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.project(), in.meta.Name)
	if err != nil {
		return err
	}
	if _, err := nameTaken(ctx, st, tx, c.Repo.ID, in); err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	claim, ownFirst, err := f.joinVersion(ctx, tx, c, p, pkg, live)
	if err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, properties(in.meta)); err != nil {
		return err
	}
	sum := sum32(c.Digests.SHA256)
	row := rows.File{
		RepoID: c.Repo.ID, Project: in.project(), Filename: in.filename, Version: in.version(), Kind: rows.KindSdist,
		SHA256: sum, Size: c.Size, RequiresPython: in.meta.RequiresPython, State: rows.StateLive,
	}
	if in.file.Kind == dist.Wheel {
		meta := sha256.Sum256(in.meta.Raw)
		row.Kind, row.CoreMetadata = rows.KindWheel, &meta
	}
	if in.provenance != nil {
		prov := sha256.Sum256(in.provenance)
		row.Provenance = &prov
	}
	if err := st.PutFile(ctx, tx, row); err != nil {
		return err
	}
	pub := rows.Published{
		RepoKey: p.repoKey, Project: in.project(), Version: in.version(), Path: c.Path.Path, SHA256: sum, Size: c.Size, Actor: c.Actor,
	}
	if ownFirst {
		pub.Claim, pub.ShadowUndetermined, pub.Shadowed = claim, p.shadowing.undetermined, p.shadowing.shadowed
	}
	return st.RecordPublished(ctx, tx, pub)
}

// joinVersion links the file to the live version of its canonical form, or creates the version with the file as its lead: a version is
// open for files (R-PYPI-010), to who may write the project (R-AUTHZ-018). The version's first file names it as the client spelled it
// (DisplayVersion) and gives it its facts, with the rows of the runtime and the dependencies it declares (R-PYPI-021, R-PYPI-023); for
// the project's first own version, a file that joins a copy of an upstream's release included, the namespace auto claim runs (R-REPO-023).
func (f *Format) joinVersion(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *upload, pkg formats.PackageRef, live []formats.VersionRow) (claim string, ownFirst bool, err error) {
	in := p.in
	first := len(live) == 0
	ownFirst = formats.OwnVersions(live) == 0
	if ownFirst && p.shadowSkipped {
		// The last own version went away between the shadowing check and this commit: the upload gives the repository its first version of
		// the project, and R-REPO-048 has not been asked. The client retries, and the check then runs.
		return "", false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			in.project()+" lost its last version while this upload ran; try again.", errs.WithRetryAfter(time.Second))
	}
	target := formats.Target{Package: in.project(), Version: in.version(), Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return "", false, err
	}
	if ownFirst {
		res, err := c.Packages.AutoClaim(ctx, in.project())
		if err != nil {
			return "", false, err
		}
		claim = res.String()
	}
	for _, v := range live {
		if v.Version == in.version() {
			return claim, ownFirst, c.Packages.LinkItem(ctx, c.Item, v.ID, v.LeadItem == 0)
		}
	}
	facts := attributesOf(in.meta)
	attrs, err := json.Marshal(facts)
	if err != nil {
		return "", false, err
	}
	id, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.version(), DisplayVersion: in.file.Version.String(), LeadItem: &c.Item, Attributes: attrs, CreatedBy: c.Actor,
	})
	if err != nil {
		return "", false, err
	}
	// The runtime and the dependencies the version declares, from the same facts the task describe reads again (R-PYPI-023).
	st, err := portOf(c.Data)
	if err != nil {
		return "", false, err
	}
	return claim, ownFirst, st.PutVersionFacts(ctx, tx, int64(id), facts.RequiresPython, facts.RequiresDist)
}

// removedFile is a distribution file among the items of a removal or a restore.
type removedFile struct {
	project, filename string
	wheel             bool
	version           formats.VersionID
}

// filesOf picks the distribution files of an event's items, by project; a file's companions and any other item are not files.
func filesOf(items []formats.RemovedItem) map[string][]removedFile {
	out := map[string][]removedFile{}
	for _, it := range items {
		d, ok := fileOf(it.Item.Path)
		if !ok {
			continue
		}
		out[d.Project] = append(out[d.Project], removedFile{
			project: d.Project, filename: pathBase(it.Item.Path), wheel: d.Kind == dist.Wheel, version: it.Version,
		})
	}
	return out
}

func sortedProjects(m map[string][]removedFile) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// OnItemsRemoved runs in the transaction that removed files of a repository (R-PYPI-010, R-PYPI-012): the delete of a file, a version or
// a project through the items API or /files/, a move out of the repository, the purge of the trash. A removed file's row becomes the
// tombstone of its name (or goes to the trash with it), a wheel takes its core metadata with it, and a version that keeps no file goes
// with its last one. The package's revision is raised so the pages stop naming the file. A file's companions go with it into the same
// removal, whatever its reason (storage.md Q-STOR-744: a trashed file's are trashed and restored with it), and one removed while its
// file stays is refused: the page would announce a core metadata or a provenance that answers 404 (R-PYPI-008, R-PYPI-027). A
// remote's removal is its cache's (an eviction, a delete of a cached file): the rows follow its files, and a wheel's core metadata,
// cached on its own, neither holds nor follows its wheel.
func (f *Format) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local && e.Repo.Class != formats.Remote {
		return nil
	}
	local := e.Repo.Class == formats.Local
	groups := filesOf(e.Items)
	var orphans []orphan
	if local {
		orphans = companionsOf(e.Items, groups)
	}
	if len(groups) == 0 && len(orphans) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	if err := keepsItsFile(ctx, st, tx, e.Repo.ID, orphans); err != nil {
		return err
	}
	held, err := stillHeld(ctx, e, groups)
	if err != nil {
		return err
	}
	var companions []string
	took := map[formats.VersionID]bool{}
	for _, project := range sortedProjects(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, project, project)
		if err != nil {
			return err
		}
		for _, r := range groups[project] {
			if local {
				// A path that holds nothing (an sdist's core metadata, a file without provenance) is skipped by the cascade.
				companions = append(companions, MetadataPath(r.project, r.filename), ProvenancePath(r.project, r.filename))
			}
			state := rows.StateDeleted
			switch other := held[FilePath(r.project, r.filename)]; {
			case other && e.Reason == "purge":
				continue // the row is the file's that was uploaded again, live or deleted since
			case other || e.Reason == "trash":
				state = rows.StateTrashed // an earlier deletion of the same file can still be restored
			}
			version, found, err := st.RemoveFile(ctx, tx, e.Repo.ID, r.project, r.filename, state)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			if err := f.dropEmptyVersion(ctx, tx, st, e, r, version, took); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	if len(companions) == 0 {
		return nil
	}
	return e.Cascade(ctx, companions...)
}

// stillHeld are the paths of an event's files that another file of the same name holds once this removal is done, live or in the trash can:
// the name takes the same bytes again after a deletion (R-PYPI-012), and its one row then serves the file that is left (storage.md
// Q-STOR-857). A deletion into the trash can asks nothing: its own file keeps the row.
func stillHeld(ctx context.Context, e formats.ItemsEvent, groups map[string][]removedFile) (map[string]bool, error) {
	if e.Reason == "trash" {
		return nil, nil
	}
	var paths []string
	for _, files := range groups {
		for _, r := range files {
			paths = append(paths, FilePath(r.project, r.filename))
		}
	}
	return e.Held(ctx, paths...)
}

// orphan is a companion among an event's items whose file is not among its files.
type orphan struct {
	removedFile
	path string
}

// companionsOf picks the companions among an event's items whose file is not among its files.
func companionsOf(items []formats.RemovedItem, files map[string][]removedFile) []orphan {
	var out []orphan
	for _, it := range items {
		file, d, ok := companionOf(it.Item.Path)
		if !ok {
			continue
		}
		name := pathBase(file)
		if !slices.ContainsFunc(files[d.Project], func(r removedFile) bool { return r.filename == name }) {
			out = append(out, orphan{removedFile: removedFile{project: d.Project, filename: name, wheel: d.Kind == dist.Wheel}, path: it.Item.Path})
		}
	}
	return out
}

// keepsItsFile refuses the removal of a companion whose file is still live; one whose file went before it (the cascade of the file's
// removal) passes.
func keepsItsFile(ctx context.Context, st Store, tx formats.Tx, repoID int64, orphans []orphan) error {
	for _, o := range orphans {
		row, found, err := st.File(ctx, tx, repoID, o.project, o.filename)
		if err != nil {
			return err
		}
		if !found || row.State != rows.StateLive {
			continue
		}
		what := "The core metadata of "
		if strings.HasSuffix(o.path, suffixProvenance) {
			what = "The provenance of "
		}
		return errs.E(errs.Conflict, errs.CodeConflict, what+o.filename+" goes with its file; delete the file, and it goes with it.")
	}
	return nil
}

// dropEmptyVersion removes the version of a removed file when it keeps no live file, once per event: took holds the versions this event
// removed already. The purge of a version's files meets every one of them without a live file, and the first takes the version.
func (f *Format) dropEmptyVersion(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, r removedFile, version string, took map[formats.VersionID]bool) error {
	if r.version == 0 || took[r.version] {
		return nil
	}
	n, err := st.LiveFiles(ctx, tx, e.Repo.ID, r.project, version)
	if err != nil || n > 0 {
		return err
	}
	took[r.version] = true
	purge, err := e.ForGood(ctx, r.version)
	if err != nil {
		return err
	}
	return e.Packages.TrashOrDeleteVersion(ctx, r.version, purge)
}

// OnItemsRestored runs in the transaction that restored items from the trash (R-PYPI-012, storage.md R-STOR-022): a restored file's
// row is live again, so the pages name it; a remote's restored file is listed by its project list again.
func (f *Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local && e.Repo.Class != formats.Remote {
		return nil
	}
	groups := filesOf(e.Items)
	if len(groups) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	for _, project := range sortedProjects(groups) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, project, project)
		if err != nil {
			return err
		}
		for _, r := range groups[project] {
			if _, _, err := st.RestoreFile(ctx, tx, e.Repo.ID, r.project, r.filename); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}

func pathBase(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}
