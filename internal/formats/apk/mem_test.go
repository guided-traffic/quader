package apk

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// twin is the in-memory twin of the data port: the rows of apk_packages by item in the order of their uploads, and the published
// events.
type twin struct {
	formattest.Stamps
	mu        sync.Mutex
	rows      map[int64]rows.Package
	order     []int64
	published []rows.Published
	// changed are the directories the hooks marked, in their order; keys the key files the repository serves.
	changed []string
	keys    []rows.KeyFile
	// indexes and entries are the remote's records of stored upstream indexes and their rows, by the index's path.
	indexes map[string]rows.RemoteIndex
	entries map[string][]rows.RemoteEntry
	// onSign, when set, runs at every call of Signers: a test counts the cuts and holds one while another request comes.
	onSign func()
	// left are the directories a removal named as left; held the directories whose indexes are withheld after a restore.
	left []string
	held map[string]bool
	// host, when set, is the host whose versions and scripts the screens' reads are answered from.
	host *formattest.Host
}

var _ Store = (*twin)(nil)

func newTwin() *twin {
	return &twin{rows: map[int64]rows.Package{}, keys: []rows.KeyFile{testKeyFile()}}
}

// testKeyName is the key file the twin serves: the public key of the v3 index fixture, named as R-APK-011 names a key.
const testKeyName = "alpine-local-a5356d6c.rsa.pub"

func testKeyFile() rows.KeyFile {
	pub, err := os.ReadFile("adb/testdata/test-rsa.pub")
	if err != nil {
		panic(err)
	}
	return rows.KeyFile{Name: testKeyName, Public: string(pub)}
}

func (t *twin) Package(_ context.Context, _ formats.Tx, repoID int64, path string) (rows.Package, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.rows {
		if p.RepoID == repoID && p.Path == path {
			return p, true, nil
		}
	}
	return rows.Package{}, false, nil
}

func (t *twin) PutPackage(_ context.Context, _ formats.Tx, p rows.Package) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if p.PackageArch != p.Arch && p.PackageArch != noarch {
		return fmt.Errorf("twin: %s is built for %s, its row names %s", p.Path, p.PackageArch, p.Arch) // apk_packages' CHECK
	}
	for id, o := range t.rows {
		if o.RepoID == p.RepoID && o.Path == p.Path && id != p.ItemID {
			return fmt.Errorf("twin: %s holds a row", p.Path)
		}
	}
	if _, again := t.rows[p.ItemID]; !again {
		t.order = append(t.order, p.ItemID)
	}
	t.rows[p.ItemID] = p
	return nil
}

func (t *twin) setState(repoID, itemID int64, state string) (rows.Entries, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.rows[itemID]
	if !ok || p.RepoID != repoID {
		return rows.Entries{}, false, nil
	}
	p.State = state
	t.rows[itemID] = p
	return p.Takes, true, nil
}

func (t *twin) TrashPackage(_ context.Context, _ formats.Tx, repoID, itemID int64) (bool, error) {
	_, found, err := t.setState(repoID, itemID, rows.StateTrashed)
	return found, err
}

func (t *twin) RestorePackage(_ context.Context, _ formats.Tx, repoID, itemID int64) (rows.Entries, bool, error) {
	return t.setState(repoID, itemID, rows.StateLive)
}

func (t *twin) RemovePackages(_ context.Context, _ formats.Tx, repoID int64, itemIDs []int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range itemIDs {
		if p, ok := t.rows[id]; ok && p.RepoID == repoID {
			delete(t.rows, id)
		}
	}
	return nil
}

func (t *twin) Files(_ context.Context, _ formats.Tx, repoID int64, name, version string) (live, trashed int, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.rows {
		if p.RepoID != repoID || p.Name != name || p.Version != version {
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
		if ok && p.RepoID == repoID && p.Name == name && p.State == rows.StateLive && !slices.Contains(out, p.Version) {
			out = append(out, p.Version)
		}
	}
	return out, nil
}

func (t *twin) DirsLeft(_ context.Context, _ formats.Tx, _ int64, dirs []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.left = append(t.left, dirs...)
	return nil
}

func (t *twin) IndexHold(_ context.Context, _ int64, dir string) (bool, string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.held[dir], "", nil
}

func (t *twin) DirTakes(_ context.Context, _ formats.Tx, repoID int64, dir string, added rows.Entries) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.rows {
		if p.RepoID == repoID && p.Dir == dir && p.State == rows.StateLive {
			added = added.Add(p.Takes)
		}
	}
	return dirindex.DefaultBounds().Full(dir, added)
}

func (t *twin) DirGains(_ context.Context, _ formats.Tx, _ int64, dir string, _ rows.Entries, raised func(int64)) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.changed = append(t.changed, dir)
	if raised != nil {
		raised(int64(slices.Index(t.changed, dir) + 1))
	}
	return nil
}

func (t *twin) DirsLose(_ context.Context, _ formats.Tx, _ int64, dirs []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.changed = append(t.changed, dirs...)
	return nil
}

func (t *twin) Keys(context.Context, int64) ([]rows.KeyFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.keys), nil
}

// Signers are the key the virtual class signs with in the unit tests: otherKey, under its file name.
func (t *twin) Signers(context.Context, int64) ([]dirindex.Signer, error) {
	t.mu.Lock()
	onSign := t.onSign
	t.mu.Unlock()
	if onSign != nil {
		onSign()
	}
	return []dirindex.Signer{{KeyName: "apk-virtual-00000000.rsa.pub", Key: otherKey()}}, nil
}

func (t *twin) DirIdentities(_ context.Context, repoID int64, dir string) ([]rows.Identity, error) {
	var out []rows.Identity
	for _, p := range t.dirPackages(repoID, dir) {
		out = append(out, rows.Identity{Name: p.Name, Version: p.Version, Identity: p.Identity})
	}
	return out, nil
}

// dirPackages are the live rows of a directory: what the job apk-index builds from.
func (t *twin) dirPackages(repoID int64, dir string) (out []rows.Package) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range t.order {
		if p := t.rows[id]; p.RepoID == repoID && p.Dir == dir && p.State == rows.StateLive {
			out = append(out, p)
		}
	}
	return out
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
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

// get sends GET of a path of the layout.
func get(h *formattest.Host, p string) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodGet, p, nil, false)
}

// uploaded is a seed step: the PUT of a package that must store it.
func uploaded(dir, name, v, arch string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		p := dir + "/" + FileName(name, v)
		r, err := put(h, p, apktest.Package(name, v, arch))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("upload %s: %d %s", p, r.Code, r.Body.String())
		}
		return err
	}
}

// ViewRows are the rows of the versions' live files as the host has them, none without a host: the twin keeps no version of a row; the
// port's read is held by apklocal (R-APK-022).
func (t *twin) ViewRows(_ context.Context, ids []int64) (map[int64][]rows.Package, error) {
	out := map[int64][]rows.Package{}
	if t.host == nil {
		return out, nil
	}
	for _, id := range ids {
		paths := t.host.LiveVersionFiles(formats.VersionID(id))
		t.mu.Lock()
		for _, p := range t.rows {
			if slices.Contains(paths, p.Path) {
				out[id] = append(out[id], p)
			}
		}
		t.mu.Unlock()
	}
	return out, nil
}

func (t *twin) ScriptNames(_ context.Context, ids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if t.host == nil {
		return out, nil
	}
	for _, id := range ids {
		if names, known := t.host.VersionScriptNames(formats.VersionID(id), apkfile.ScriptOrder()); known {
			out[id] = names
		}
	}
	return out, nil
}

func (t *twin) FindVersions(context.Context, []string, string, string, int) ([]int64, error) {
	return nil, nil
}
