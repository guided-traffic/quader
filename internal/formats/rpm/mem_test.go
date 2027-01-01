package rpm

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// twin is the in-memory twin of the data port: the rows of rpm_packages by item in the order of their uploads, the change_seq of every
// root, the attached documents, the published events, the repository's public key block and its folder depth as HoldDepth reads it.
type twin struct {
	mu        sync.Mutex
	rows      map[int64]rows.Package
	order     []int64
	changes   map[string]int64
	docs      map[string]rows.Document
	published []rows.Published
	keys      []byte
	// scripts are the names of the scripts of each version whose every file is read. itemScripts are those of a file as the kit's host keeps
	// them (Host.ItemScripts): with it the names and the files are answered from the host's rows, as the port answers them.
	scripts     map[int64][]string
	itemScripts func(itemID int64) (state string, list []scripttext.Script)
	// frames are the reads of frames the port was asked for.
	frames []string
	depth  int
	// remote is the remote class's part (remote_mem_test.go).
	remote remoteTwin
	// exposed is the part an endpoint with exposure rules reads (exposed_mem_test.go).
	exposed exposedTwin
	// left are the files a removal named as left; held the roots whose metadata are withheld after a restore.
	left []string
	held map[string]bool
	// full are the roots that take no package more, each with the refusal of the port.
	full map[string]error
}

var (
	_ Store        = (*twin)(nil)
	_ KeyStore     = (*twin)(nil)
	_ RemoteStore  = (*twin)(nil)
	_ ExposedStore = (*twin)(nil)
)

func newTwin() *twin {
	return &twin{rows: map[int64]rows.Package{}, changes: map[string]int64{}, docs: map[string]rows.Document{}, keys: []byte(testKeyBlock)}
}

// testKeyBlock stands for the armoured block of the custody; the handler serves what the port hands it.
const testKeyBlock = "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nxjMEZ\n-----END PGP PUBLIC KEY BLOCK-----\n"

func rootKey(repoID int64, root string) string { return fmt.Sprintf("%d/%s", repoID, root) }

func (t *twin) changed(repoID int64, root string) { t.changes[rootKey(repoID, root)]++ }

func (t *twin) Package(_ context.Context, _ formats.Tx, repoID int64, path string) (rows.Package, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.rows {
		if p.RepoID == repoID && p.Path == path {
			p.Primary, p.Filelists, p.Other = nil, nil, nil
			return p, true, nil
		}
	}
	return rows.Package{}, false, nil
}

func (t *twin) PathVersions(_ context.Context, repoID int64, paths []string) ([]rows.PathVersion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.exposed.pages = append(t.exposed.pages, len(paths))
	var out []rows.PathVersion
	for _, p := range t.rows {
		if p.RepoID == repoID && slices.Contains(paths, p.Path) {
			out = append(out, rows.PathVersion{Path: p.Path, Name: p.Name, EVR: p.EVR})
		}
	}
	for _, p := range t.remote.pkgs {
		if slices.Contains(paths, p.Path) {
			out = append(out, rows.PathVersion{Path: p.Path, Name: p.Name, EVR: p.EVR})
		}
	}
	for _, v := range t.remote.storedVersions {
		named := func(r rows.PathVersion) bool { return r.Path == v.Path }
		if slices.Contains(paths, v.Path) && !slices.ContainsFunc(out, named) {
			out = append(out, v)
		}
	}
	return out, nil
}

func (t *twin) NEVRAPath(_ context.Context, _ formats.Tx, repoID int64, root, nevra string) (string, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.rows {
		if p.RepoID == repoID && p.Root == root && p.NEVRA == nevra && p.State == rows.StateLive {
			return p.Path, true, nil
		}
	}
	return "", false, nil
}

func (t *twin) RootTakes(_ context.Context, _ int64, root string, _ repodata.RootSums) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.full[root]
}

func (t *twin) PutPackage(_ context.Context, _ formats.Tx, p rows.Package) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.full[p.Root]; err != nil {
		return err
	}
	if p.PrimaryBytes <= 0 || p.FilelistsBytes <= 0 || p.OtherBytes <= 0 || p.KeptBytes <= 0 {
		return fmt.Errorf("twin: the row of %s has no sizes", p.Path)
	}
	for id, o := range t.rows {
		if o.RepoID == p.RepoID && id != p.ItemID && (o.Path == p.Path || o.State == rows.StateLive && o.Root == p.Root && o.NEVRA == p.NEVRA) {
			return fmt.Errorf("twin: %s or %s in %q holds a row", p.Path, p.NEVRA, p.Root)
		}
	}
	if len(p.Primary) == 0 || len(p.Filelists) == 0 || len(p.Other) == 0 || p.VersionID == 0 {
		return fmt.Errorf("twin: the row of %s has no frames or no version", p.Path)
	}
	t.rows[p.ItemID] = p
	t.order = append(t.order, p.ItemID)
	t.changed(p.RepoID, p.Root)
	return nil
}

func (t *twin) Trash(_ context.Context, _ formats.Tx, repoID, itemID int64) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.rows[itemID]
	if !ok || p.RepoID != repoID {
		return false, nil
	}
	if p.State == rows.StateLive {
		t.changed(repoID, p.Root)
	}
	p.State = rows.StateTrashed
	t.rows[itemID] = p
	return true, nil
}

// Drop drops the rows as the items' foreign key does in PostgreSQL, a live row's root marked changed as the store's trigger marks it.
func (t *twin) Drop(_ context.Context, _ formats.Tx, repoID int64, itemIDs []int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range itemIDs {
		if p, ok := t.rows[id]; ok && p.RepoID == repoID {
			if p.State == rows.StateLive {
				t.changed(repoID, p.Root)
			}
			delete(t.rows, id)
		}
	}
	return nil
}

func (t *twin) Left(_ context.Context, _ formats.Tx, _ int64, paths []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.left = append(t.left, paths...)
	return nil
}

func (t *twin) IndexHold(_ context.Context, _ int64, root string) (bool, string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.held[root], "", nil
}

func (t *twin) Trashed(_ context.Context, _ formats.Tx, repoID, itemID int64) (rows.Package, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.rows[itemID]
	if !ok || p.RepoID != repoID || p.State != rows.StateTrashed {
		return rows.Package{}, false, nil
	}
	p.Primary, p.Filelists, p.Other = nil, nil, nil
	return p, true, nil
}

func (t *twin) Restore(_ context.Context, _ formats.Tx, repoID, itemID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.rows[itemID]
	if !ok || p.RepoID != repoID {
		return nil
	}
	if err := t.full[p.Root]; err != nil {
		return err
	}
	p.State = rows.StateLive
	t.rows[itemID] = p
	t.changed(repoID, p.Root)
	return nil
}

func (t *twin) VersionFiles(_ context.Context, _ formats.Tx, versionID int64) (live, trashed int, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.rows {
		if p.VersionID != versionID {
			continue
		}
		if p.State == rows.StateLive {
			live++
		} else {
			trashed++
		}
	}
	return live, trashed, nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		p, ok := t.rows[t.order[i]]
		if ok && p.RepoID == repoID && p.Name == name && p.State == rows.StateLive && !slices.Contains(out, p.EVR) {
			out = append(out, p.EVR)
		}
	}
	return out, nil
}

func (t *twin) Describe(_ context.Context, versionIDs []int64) ([]rows.Package, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Package
	for _, id := range t.order {
		if p, ok := t.rows[id]; ok && p.State == rows.StateLive && slices.Contains(versionIDs, p.VersionID) {
			p.ItemID, p.Primary, p.Filelists, p.Other = id, nil, nil, nil
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b rows.Package) int {
		return cmp.Or(cmp.Compare(a.VersionID, b.VersionID), cmp.Compare(a.Arch, b.Arch), cmp.Compare(a.Path, b.Path))
	})
	return out, nil
}

func (t *twin) Frames(_ context.Context, itemIDs []int64, other bool) (map[int64]rows.Frames, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.frames = append(t.frames, fmt.Sprintf("%d files, other %t", len(itemIDs), other))
	out := map[int64]rows.Frames{}
	for _, id := range itemIDs {
		if p, ok := t.rows[id]; ok && p.State == rows.StateLive {
			f := rows.Frames{Primary: p.Primary}
			if other {
				f.Other = p.Other
			}
			out[id] = f
		}
	}
	return out, nil
}

func (t *twin) ScriptNames(context.Context, []int64) (map[int64][]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.itemScripts == nil {
		return t.scripts, nil
	}
	files, unknown := map[int64][]string{}, map[int64]bool{}
	for id, p := range t.rows {
		state, list := t.itemScripts(id)
		unknown[p.VersionID] = unknown[p.VersionID] || state != scripttext.Read
		for _, s := range list {
			files[p.VersionID] = append(files[p.VersionID], s.Name)
		}
	}
	out := map[int64][]string{}
	for id, not := range unknown {
		if !not {
			out[id] = scripttext.Names(rpmfile.ScriptOrder(), files[id])
		}
	}
	return out, nil
}

func (t *twin) ScriptFiles(_ context.Context, repoID int64, name, version string) ([]rows.ScriptFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ScriptFile
	for _, p := range t.rows {
		if p.RepoID == repoID && p.Name == name && p.EVR == version && p.State == rows.StateLive {
			f := rows.ScriptFile{Path: p.Path, Arch: p.Arch, Source: p.Source}
			if t.itemScripts != nil {
				state, list := t.itemScripts(p.ItemID)
				f.NoScripts = state == scripttext.Read && len(list) == 0
			}
			out = append(out, f)
		}
	}
	return out, nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

func (t *twin) PublicKeys(context.Context, int64) ([]byte, [32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return bytes.Clone(t.keys), sha256.Sum256(t.keys), nil
}

func (t *twin) RootSeq(_ context.Context, _ formats.Tx, repoID int64, root string, got func(int64)) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	got(t.changes[rootKey(repoID, root)])
	return nil
}

func (t *twin) HoldDepth(context.Context, formats.Tx, int64) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.depth, nil
}

func (t *twin) Document(_ context.Context, repoID int64, root, name string) (rows.Document, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d, ok := t.docs[rootKey(repoID, root)+"\x00"+name]
	return d, ok, nil
}

func (t *twin) PutDocument(_ context.Context, _ formats.Tx, repoID int64, root, name string, body []byte) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := rootKey(repoID, root) + "\x00" + name
	_, had := t.docs[key]
	t.docs[key] = rows.Document{Body: bytes.Clone(body), SHA256: sha256.Sum256(body), UploadedAt: time.Now()}
	t.changed(repoID, root)
	return !had, nil
}

func (t *twin) DeleteDocument(_ context.Context, _ formats.Tx, repoID int64, root, name string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := rootKey(repoID, root) + "\x00" + name
	_, had := t.docs[key]
	if had {
		delete(t.docs, key)
		t.changed(repoID, root)
	}
	return had, nil
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every upload through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

func twinOf(h *formattest.Host) *twin { return h.FormatData(ID).(*twin) }

// put sends PUT of body to a path of the layout.
func put(h *formattest.Host, p string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPut, p, bytes.NewReader(body), false, func(r *http.Request) {
		r.ContentLength = int64(len(body))
	})
}

// pkg is a test package of a few hundred bytes.
func pkg(name, version, release, arch string) []byte {
	return rpmtest.Build(rpmtest.Spec{Name: name, Version: version, Release: release, Arch: arch, Summary: "a test package"})
}

// uploaded is a seed step: the PUT of a package that must store it.
func uploaded(p string, body []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := put(h, p, body)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("upload %s: %d %s", p, r.Code, r.Body.String())
		}
		return err
	}
}
