package huggingface

import (
	"cmp"
	"context"
	"crypto/sha1" //nolint:gosec // the git blob digest of the fixture's files
	"crypto/sha256"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// The twin of the port's rows of a local repository (internal/formatdata/huggingface/local.go): a commit lives while the kit host's
// version row of it is live, as the database's statements join package_versions.

// memLocal are the twin's rows of a local repository.
type memLocal struct {
	commits map[int64]*memCommit // by version row
	refs    map[string]rows.LocalRef
	// published are the commits RecordPublished recorded, in order.
	published []rows.Published
}

type memCommit struct {
	model string
	c     rows.NewLocalCommit
	at    time.Time
}

func refKey(repoID int64, model, name string) string {
	return model + "\x00" + name + "\x00" + strconv.FormatInt(repoID, 10)
}

func (m *memStore) local() *memLocal {
	if m.loc == nil {
		m.loc = &memLocal{commits: map[int64]*memCommit{}, refs: map[string]rows.LocalRef{}}
	}
	return m.loc
}

// liveCommit reports whether the commit of a version row is live: the kit host holds its version row live.
func (m *memStore) liveCommit(v int64) (*memCommit, bool) {
	c, ok := m.local().commits[v]
	if !ok {
		return nil, false
	}
	if m.h == nil {
		return c, true
	}
	_, row, found := m.h.VersionRows(c.model, c.c.Commit)
	return c, found && int64(row.ID) == v
}

func (m *memStore) PutLocalCommit(_ context.Context, _ formats.Tx, c rows.NewLocalCommit) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for v, old := range m.local().commits {
		// The table's unique (repo_id, package, commit_id): a commit in the trash can holds its ID.
		if old.model == c.Package && old.c.Commit == c.Commit && m.h != nil && m.h.HoldsVersion(formats.VersionID(v)) && v != c.VersionID {
			return errs.E(errs.Conflict, errs.CodeConflict, "The commit exists.")
		}
	}
	m.local().commits[c.VersionID] = &memCommit{model: c.Package, c: c, at: time.Now()}
	return nil
}

func (m *memStore) SetLocalRef(_ context.Context, _ formats.Tx, repoID int64, model string, r rows.LocalRef) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := refKey(repoID, model, r.Name)
	if old, ok := m.local().refs[k]; ok && old.Kind != r.Kind {
		return nil
	}
	r.CreatedAt = time.Now()
	m.local().refs[k] = r
	return nil
}

func (m *memStore) DeleteLocalRef(_ context.Context, _ formats.Tx, repoID int64, model, name string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := refKey(repoID, model, name)
	_, ok := m.local().refs[k]
	delete(m.local().refs, k)
	return ok, nil
}

func (m *memStore) LocalCommit(_ context.Context, _ int64, model, commit string) (rows.LocalCommit, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var first time.Time
	var out rows.LocalCommit
	found := false
	for v := range m.local().commits {
		c, live := m.liveCommit(v)
		if !live || c.model != model {
			continue
		}
		if first.IsZero() || c.at.Before(first) {
			first = c.at
		}
		if c.c.Commit == commit {
			out = rows.LocalCommit{VersionID: v, Commit: commit, Parent: c.c.Parent, Summary: c.c.Summary, Description: c.c.Description, CreatedAt: c.at}
			found = true
		}
	}
	out.PackageCreatedAt = first
	return out, found, nil
}

func (m *memStore) LocalFiles(_ context.Context, versionID int64, max int) ([]rows.LocalFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listed++
	c, ok := m.local().commits[versionID]
	if !ok {
		return nil, nil
	}
	out := slices.Clone(c.c.Files)
	slices.SortFunc(out, func(a, b rows.LocalFile) int { return strings.Compare(a.Path, b.Path) })
	return out[:min(len(out), max)], nil
}

// liveRefs are the names of a model whose commit is live, by kind and name.
func (m *memStore) liveRefs(model string) []rows.LocalRef {
	var out []rows.LocalRef
	for k, r := range m.local().refs {
		if !strings.HasPrefix(k, model+"\x00") {
			continue
		}
		c, live := m.liveCommit(r.VersionID)
		if !live {
			continue
		}
		r.Commit = c.c.Commit
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b rows.LocalRef) int { return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name)) })
	return out
}

func (m *memStore) LocalRef(_ context.Context, _ int64, model, name string) (rows.LocalRef, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.liveRefs(model) {
		if r.Name == name {
			return r, true, nil
		}
	}
	return rows.LocalRef{}, false, nil
}

func (m *memStore) LocalRefIn(ctx context.Context, _ formats.Tx, repoID int64, model, name string) (rows.LocalRef, bool, error) {
	return m.LocalRef(ctx, repoID, model, name)
}

// LocalFilesBySHA256 takes, as the statement does, a file of a live commit whose item at the prefix is a live file in the kit host, the
// newest commit's of several, and counts the calls: a batch asks once (R-HF-027).
func (m *memStore) LocalFilesBySHA256(ctx context.Context, _ int64, model, itemPrefix string, sums [][32]byte) (map[[32]byte]rows.StoredFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bySHA256++
	out := map[[32]byte]rows.StoredFile{}
	newest := map[[32]byte]int64{}
	for v, c := range m.local().commits {
		if _, live := m.liveCommit(v); !live || c.model != model {
			continue
		}
		for _, f := range c.c.Files {
			if !slices.Contains(sums, f.SHA256) || newest[f.SHA256] > v {
				continue
			}
			size := f.Size
			if m.h != nil {
				it, found, err := m.h.Items().Stat(ctx, m.h.Ref(), formats.Path{Path: itemPrefix + c.c.Commit + "/" + f.Path})
				if err != nil {
					return nil, err
				}
				if !found || it.Folder {
					continue
				}
				size = it.Size
			}
			newest[f.SHA256] = v
			out[f.SHA256] = rows.StoredFile{Commit: c.c.Commit, Path: f.Path, Size: size}
		}
	}
	return out, nil
}

func (m *memStore) LocalRefs(_ context.Context, _ int64, model string) ([]rows.LocalRef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.liveRefs(model), nil
}

func (m *memStore) CountLocalRefs(_ context.Context, _ formats.Tx, _ int64, model string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.names > 0 {
		return m.names, nil
	}
	return len(m.liveRefs(model)), nil
}

func (m *memStore) LocalPackageExists(_ context.Context, _ int64, model string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for v, c := range m.local().commits {
		if _, live := m.liveCommit(v); live && c.model == model {
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) LocalNames(_ context.Context, _ formats.Tx, versionIDs []int64) (map[int64][]rows.LocalRef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int64][]rows.LocalRef{}
	for _, r := range m.local().refs {
		if slices.Contains(versionIDs, r.VersionID) {
			out[r.VersionID] = append(out[r.VersionID], r)
		}
	}
	return out, nil
}

func (m *memStore) LocalCommitViews(_ context.Context, versionIDs []int64) (map[int64]rows.LocalView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int64]rows.LocalView{}
	for _, v := range versionIDs {
		if c, ok := m.local().commits[v]; ok {
			out[v] = rows.LocalView{Summary: c.c.Summary}
		}
	}
	for _, r := range m.local().refs {
		if lv, ok := out[r.VersionID]; ok {
			lv.Names = append(lv.Names, rows.LocalRef{Name: r.Name, Kind: r.Kind})
			out[r.VersionID] = lv
		}
	}
	for v, lv := range out {
		slices.SortFunc(lv.Names, func(a, b rows.LocalRef) int { return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name)) })
		out[v] = lv
	}
	return out, nil
}

func (m *memStore) LocalCommitSizes(_ context.Context, versionIDs []int64) (map[int64]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int64]int64{}
	for _, v := range versionIDs {
		for _, f := range m.local().commits[v].c.Files {
			out[v] += f.Size
		}
	}
	return out, nil
}

func (m *memStore) LocalPackageNames(ctx context.Context, repoID int64, models []string) (map[string][]rows.LocalRef, error) {
	out := map[string][]rows.LocalRef{}
	for _, model := range models {
		refs, err := m.LocalRefs(ctx, repoID, model)
		if err != nil {
			return nil, err
		}
		if len(refs) > 0 {
			out[model] = refs
		}
	}
	return out, nil
}

// LocalCommitNames names the live commits of the twin by their refs, as the port's statement does.
func (m *memStore) LocalCommitNames(ctx context.Context, repoID int64, of []rows.Commit, main string, maxRefs int) (map[rows.Commit]rows.CommitName, error) {
	out := map[rows.Commit]rows.CommitName{}
	for _, c := range of {
		lc, ok, err := m.LocalCommit(ctx, repoID, c.Package, c.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		refs, err := m.LocalRefs(ctx, repoID, c.Package)
		if err != nil {
			return nil, err
		}
		refs = slices.DeleteFunc(refs, func(r rows.LocalRef) bool { return r.Commit != c.ID })
		slices.SortStableFunc(refs, func(a, b rows.LocalRef) int {
			rank := func(r rows.LocalRef) int {
				if r.Name == main && r.Kind == refBranch {
					return 0
				}
				return 1
			}
			return rank(a) - rank(b)
		})
		out[c] = rows.CommitName{Refs: refs[:min(len(refs), maxRefs)], At: lc.CreatedAt}
	}
	return out, nil
}

func (m *memStore) LiveVersionFiles(_ context.Context, _ formats.Tx, versionID int64, max int) ([]string, error) {
	if m.h == nil {
		return nil, nil
	}
	out := m.h.LiveVersionFiles(formats.VersionID(versionID))
	return out[:min(len(out), max)], nil
}

// TrashedHistories names none: the kit host keeps no trashed version row the twin could find, so delete_repo deletes a model's empty
// commits for good here. The integration case of R-HF-036 holds the trash's way (Q-HF-126).
func (m *memStore) TrashedHistories(context.Context, formats.Tx, int64, string) ([]string, error) {
	return nil, nil
}

// RestoreEmptyCommits restores none, as TrashedHistories trashes none.
func (m *memStore) RestoreEmptyCommits(context.Context, formats.Tx, int64, string, []string) ([]int64, error) {
	return nil, nil
}

// EmptyCommitsWithoutHistory finds none, as TrashedHistories trashes none.
func (m *memStore) EmptyCommitsWithoutHistory(context.Context, formats.Tx, int64, string) ([]int64, error) {
	return nil, nil
}

func (m *memStore) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.local().published = append(m.local().published, p)
	return nil
}

// localFiles are the files of a local commit of the fixture: config.json and README.md regular, model.gguf in LFS.
func localFiles(commit string) []rows.LocalFile {
	var out []rows.LocalFile
	for _, f := range commitFiles(commit) {
		lf := rows.LocalFile{Path: f.path, Size: int64(len(f.data)), SHA256: sha256.Sum256(f.data)}
		if !f.lfs {
			h := sha1.New() //nolint:gosec // see the import
			h.Write([]byte("blob " + strconv.Itoa(len(f.data)) + "\x00"))
			h.Write(f.data)
			g := [20]byte(h.Sum(nil))
			lf.GitSHA1 = &g
		}
		out = append(out, lf)
	}
	return out
}

// commitLocal writes a commit of the fixture's files through the ingest commit, as the commit route will (R-HF-025): the first file
// carries the commit, the rest are its companions, and the commit moves branch.
func commitLocal(ctx context.Context, h *formattest.Host, id, commit, parent, branch string) error {
	bind(h)
	files := commitFiles(commit)
	lead := files[0]
	c := formats.Commit{
		Path: formats.Path{Path: FilePath(id, commit, lead.path)},
		Payload: &LocalCommit{
			Commit: commit, Parent: parent, Summary: "Upload " + commit[:8], Branch: branch, Files: localFiles(commit),
		},
	}
	for _, f := range files[1:] {
		c.Companions = append(c.Companions, formats.Companion{Spooled: formattest.Spool(f.data), Path: formats.Path{Path: FilePath(id, commit, f.path)}})
	}
	rq, err := h.NewRequest(ctx, http.MethodPost, InfoPath(id)+"/"+opCommit+"/"+branch, nil)
	if err != nil {
		return err
	}
	rq.Route = &formats.Route{Name: "fixture"} // the decision is the fixture's, not the commit route's (check 13)
	if err := h.Authorize(ctx, rq, formats.Target{Package: id, Path: InfoPath(id), Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
		return err
	}
	_, err = h.Ingest().Commit(ctx, rq, formattest.Spool(lead.data), c)
	return err
}

// seedLocal seeds a local model of commits in order, each on main.
func seedLocal(id string, commits ...string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		parent := ""
		for _, c := range commits {
			if err := commitLocal(ctxBackground(), h, id, c, parent, defaultRevision); err != nil {
				return err
			}
			parent = c
		}
		return nil
	}
}

// tagged seeds testModel with the commits and names the first one v1.0.
func tagged(commits ...string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		if err := seedLocal(testModel, commits...)(h); err != nil {
			return err
		}
		tagLocal(h, testModel, "v1.0", commits[0])
		return nil
	}
}

// tagLocal points the tag name at a commit of the twin's rows, as the tag route will (R-HF-026).
func tagLocal(h *formattest.Host, id, name, commit string) {
	m := h.FormatData(ID).(*memStore)
	m.mu.Lock()
	defer m.mu.Unlock()
	for v := range m.local().commits {
		if c, live := m.liveCommit(v); live && c.model == id && c.c.Commit == commit {
			m.local().refs[refKey(h.Ref().ID, id, name)] = rows.LocalRef{Name: name, Kind: rows.KindTag, VersionID: v, CreatedAt: time.Now()}
		}
	}
}
