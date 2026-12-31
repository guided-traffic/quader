package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
)

// A remote's yank is its upstream's (formats/pypi.md R-PYPI-012, Q-PYPI-63): the remote records it on the versions it holds, in the row a
// local repository's yank takes (pypi_yanks), so that every screen marks it as it marks a local one (R-API-085). The page the remote
// serves needs no row: it carries the upstream's data-yanked as stored.
//
//	page fill (OnFill)     ──▶ every version the remote holds: yanked when a held file of it is listed yanked, else unyanked
//	file fill (commitFill) ──▶ a version the file creates: the yank the stored page lists for the file, which InspectFill read
//
// The rule is the copy's (Q-PYPI-61): a version is yanked when a file of it the remote holds is listed yanked, with the first reason
// such a file names in the page's order. No event is recorded: no one in Quader changed anything.

// pageFill is what PrepareFill hands OnFill of a project's page: the project and the files the page lists, each with its yank.
type pageFill struct {
	project string
	files   []index.File
}

// fileCost is what a page's file costs beside its texts.
const fileCost = 256

// cost is what a page's files weigh, which its fill holds until its commit (Q-ARCH-1566).
func (f pageFill) cost() int64 {
	n := fileCost * len(f.files)
	for i := range f.files {
		e := &f.files[i]
		n += len(e.Filename) + len(e.URL) + len(e.SHA256) + len(e.RequiresPython) + len(e.YankReason) + len(e.CoreMetadata) + len(e.Provenance)
	}
	return int64(n)
}

// heldYanks is the yank a page's files give each version of the held files, which held maps from file name to version: the reason of
// each yanked version, "" for none; a version that is not yanked is absent.
func heldYanks(files []index.File, held map[string]string) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		v, ok := held[f.Filename]
		if !ok || !f.Yanked {
			continue
		}
		if r, yanked := out[v]; !yanked || r == "" {
			out[v] = f.YankReason
		}
	}
	return out
}

// recordPageYanks records a fetched page's yanks on the versions of the project the remote holds, in the page's fill transaction under
// the package's lock: a file fill that creates a version meanwhile compares the stored page after this
// one commits. A project the remote holds no file of has no row to mark, and its package row is not created. A change raises the package's
// revision, as a yank does.
func recordPageYanks(ctx context.Context, tx formats.Tx, st Store, pw formats.PackageWriter, repo formats.RepoRef, pf pageFill) error {
	if held, err := st.ProjectFiles(ctx, tx, repo.ID, pf.project); err != nil || len(held) == 0 {
		return err
	}
	pkg, _, err := pw.EnsureLocked(ctx, repo, pf.project, pf.project)
	if err != nil {
		return err
	}
	held, err := st.ProjectFiles(ctx, tx, repo.ID, pf.project) // again under the lock: a version committed meanwhile is held now
	if err != nil {
		return err
	}
	live, err := pw.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	byFile := make(map[string]string, len(held))
	for _, f := range held {
		byFile[f.Filename] = f.Version
	}
	want := heldYanks(pf.files, byFile)
	yanked := map[int64]string{}
	var unyanked []int64
	for _, v := range live {
		if r, ok := want[v.Version]; ok {
			yanked[int64(v.ID)] = r
		} else {
			unyanked = append(unyanked, int64(v.ID))
		}
	}
	changed, err := st.SetRemoteYanks(ctx, tx, yanked, unyanked)
	if err != nil || !changed {
		return err
	}
	_, _, err = pw.BumpRevision(ctx, pkg)
	return err
}

// pageYank is the yank a stored page lists for a version: whether it is yanked, with the reason.
type pageYank struct {
	reason string
	yanked bool
}

// readYank reads the yank the page a remote stores of project gives the version of the files, for a transaction that compares the page's
// digest (formats.DocumentRead). A page that is not stored or does not read yanks nothing.
func readYank(ctx context.Context, st Store, repoID int64, project string, files ...string) (read formats.DocumentRead[pageYank]) {
	doc, sum, found, err := st.StoredPage(ctx, repoID, pagePath(project).Path, MaxDocumentBytes)
	read.SHA256, read.Err = sum, err
	if err != nil || !found {
		return read
	}
	pg, _, err := index.Parse(doc)
	if err != nil {
		return read // a stored page was read when it was stored; one that no longer reads yanks nothing
	}
	held := make(map[string]string, len(files))
	for _, f := range files {
		held[f] = ""
	}
	read.Value.reason, read.Value.yanked = heldYanks(pg.Files, held)[""]
	return read
}

// storedYank is readYank for a file a remote fetched.
func storedYank(ctx context.Context, rc formats.RemoteContext, project, filename string) formats.DocumentRead[pageYank] {
	if rc.PassesThrough {
		return formats.DocumentRead[pageYank]{}
	}
	st, err := portOf(rc.Data)
	if err != nil {
		return formats.DocumentRead[pageYank]{Err: err}
	}
	return readYank(ctx, st, rc.Repo.NumericID(), project, filename)
}

// recordFileYank yanks the version a remote's file fill created when the stored page lists the file yanked: the page's fill found no
// version to mark. The fill read the page before the transaction (remote_fill.go); page is the digest of the one stored now, which the
// transaction holds.
func recordFileYank(ctx context.Context, tx formats.Tx, st Store, c formats.CommitEvent, page [32]byte, id formats.VersionID) error {
	var read formats.DocumentRead[pageYank]
	if c.Inspection != nil {
		if ff, ok := c.Inspection.Payload.(*filledFile); ok {
			read = ff.yank
		}
	}
	y, err := read.Of(page, nil)
	if err != nil || !y.yanked {
		return err
	}
	_, err = st.SetRemoteYanks(ctx, tx, map[int64]string{int64(id): y.reason}, nil)
	return err
}
