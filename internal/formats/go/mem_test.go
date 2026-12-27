package gomod

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// twin is the in-memory twin of the data port: the rows of gomod_versions by repository, module and version, the published events, the
// records of the checksum database, its tree heads and its tiles. One twin may serve several repositories, as the data port does (check
// 31's copy).
type twin struct {
	mu        sync.Mutex
	versions  map[vkey]rows.Version
	order     []vkey
	published []rows.Published
	facts     map[int64]rows.Facts
	sums      map[vkey]rows.SumRecord
	heads     map[string][]byte
	tiles     memTiles
	// settings are what SumServed reads of the repository's row: Policy, Database and Private.
	settings rows.SumServed
}

var _ Store = (*twin)(nil)

// vkey is the key of a version's row: the repository, the module path and the version.
type vkey struct {
	repo            int64
	module, version string
}

// row finds the row of a module version in any repository, a live one first, for the reads of the facts that know a version by its id
// alone.
func (t *twin) row(module, version string) rows.Version {
	var out rows.Version
	for _, k := range t.order {
		if v := t.versions[k]; k.module == module && k.version == version && (out.State != rows.StateLive) {
			out = v
		}
	}
	return out
}

func newTwin() *twin {
	return &twin{versions: map[vkey]rows.Version{}, sums: map[vkey]rows.SumRecord{}, heads: map[string][]byte{}, tiles: memTiles{m: map[string][]byte{}}}
}

func (t *twin) SumRecord(_ context.Context, _ formats.Tx, repoID int64, module, version string) (rows.SumRecord, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.sums[vkey{repoID, module, version}]
	return r, ok, nil
}

func (t *twin) SumServed(_ context.Context, repoID int64, module, version string) (rows.SumServed, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{repoID, module, version}
	out := t.settings
	out.Record, out.ZipHash = t.sums[k], t.versions[k].ZipHash
	return out, nil
}

func (t *twin) PutSumRecord(_ context.Context, _ formats.Tx, repoID int64, module, version string, r rows.SumRecord) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	r.RecordedAt = time.Now()
	t.sums[vkey{repoID, module, version}] = r
	return nil
}

func (t *twin) AddSumRecord(_ context.Context, _ formats.Tx, repoID int64, module, version string, r rows.SumRecord) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.sums[vkey{repoID, module, version}]; !ok {
		r.RecordedAt = time.Now()
		t.sums[vkey{repoID, module, version}] = r
	}
	return nil
}

func (t *twin) HoldsUnverified(_ context.Context, repoID int64, module, database string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, v := range t.versions {
		if k.repo != repoID || k.module != module || v.State != rows.StateLive {
			continue
		}
		r, ok := t.sums[k]
		if !ok || r.State != rows.SumVerified || r.Database != database || r.ZipHash != v.ZipHash || r.ModHash != v.ModHash {
			return true, nil
		}
	}
	return false, nil
}

func (t *twin) SumHead(_ context.Context, key string) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return bytes.Clone(t.heads[key]), nil
}

func (t *twin) SwapSumHead(_ context.Context, key string, old, next []byte) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !bytes.Equal(t.heads[key], old) {
		return false, nil
	}
	t.heads[key] = bytes.Clone(next)
	return true, nil
}

func (t *twin) SumTiles() rows.TileCache { return &t.tiles }

// memTiles is the twin's cache of tiles, unbounded; gets counts its hits.
type memTiles struct {
	mu   sync.Mutex
	m    map[string][]byte
	gets int
}

func (c *memTiles) Get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.m[key]
	if ok {
		c.gets++
	}
	return b, ok
}

func (c *memTiles) Put(key string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[key] = bytes.Clone(data)
}

func (t *twin) Version(_ context.Context, _ formats.Tx, repoID int64, module, version string) (rows.Version, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.versions[vkey{repoID, module, version}]
	return v, ok, nil
}

func (t *twin) LockFolded(context.Context, formats.Tx, int64, string) error { return nil }

func (t *twin) Confused(_ context.Context, _ formats.Tx, repoID int64, module, folded string) (string, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, k := range t.order {
		v := t.versions[k]
		if k.repo == repoID && v.Folded == folded && v.Module != module && v.State == rows.StateLive {
			return v.Module, true, nil
		}
	}
	return "", false, nil
}

func (t *twin) PutVersion(_ context.Context, _ formats.Tx, v rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{v.RepoID, v.Module, v.Version}
	v.State, v.PublishedAt = rows.StateLive, time.Date(2026, 12, 1, 0, 0, len(t.order), 0, time.UTC)
	t.versions[k] = v
	t.order = append(t.order, k)
	return nil
}

func (t *twin) CopyVersion(_ context.Context, _ formats.Tx, fromRepoID, toRepoID int64, module, version string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.versions[vkey{fromRepoID, module, version}]
	if !ok || v.State != rows.StateLive {
		return false, nil
	}
	k := vkey{toRepoID, module, version}
	v.RepoID, v.PublishedAt = toRepoID, time.Date(2026, 12, 1, 0, 0, len(t.order), 0, time.UTC)
	t.versions[k] = v
	t.order = append(t.order, k)
	t.copySum(vkey{fromRepoID, module, version}, k)
	return true, nil
}

func (t *twin) CopySumRecord(_ context.Context, _ formats.Tx, fromRepoID, toRepoID int64, module, version string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.copySum(vkey{fromRepoID, module, version}, vkey{toRepoID, module, version})
	return nil
}

// copySum copies a verified record with the two hashes of the target's live version over the target's, as GomodCopySumRecord does.
func (t *twin) copySum(from, to vkey) {
	r, ok := t.sums[from]
	v, held := t.versions[to]
	if ok && held && v.State == rows.StateLive && r.State == rows.SumVerified && r.ZipHash == v.ZipHash && r.ModHash == v.ModHash {
		t.sums[to] = r
	}
}

func (t *twin) RemoveVersion(_ context.Context, _ formats.Tx, repoID int64, module, version, state string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{repoID, module, version}
	v, ok := t.versions[k]
	if !ok || v.State == rows.StateDeleted {
		return false, nil
	}
	v.State = state
	t.versions[k] = v
	return true, nil
}

func (t *twin) RestoreVersion(_ context.Context, _ formats.Tx, repoID int64, module, version string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{repoID, module, version}
	v, ok := t.versions[k]
	if !ok || v.State != rows.StateTrashed {
		return false, nil
	}
	v.State = rows.StateLive
	t.versions[k] = v
	return true, nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, module string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		k := t.order[i]
		if k.repo == repoID && k.module == module && t.versions[k].State == rows.StateLive && !slices.Contains(out, k.version) {
			out = append(out, k.version)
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

// The twin's part of the version's facts (Facts): the facts a commit wrote by the version's id, read back as the data port reads the
// version's attributes and its row.

func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, id int64, facts []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var fx rows.Facts
	if err := json.Unmarshal(facts, &fx); err != nil {
		return err
	}
	if t.facts == nil {
		t.facts = map[int64]rows.Facts{}
	}
	t.facts[id] = fx
	return nil
}

func (t *twin) ViewVersions(_ context.Context, ids []int64, readme bool) (map[int64]rows.ViewVersion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[int64]rows.ViewVersion{}
	for _, id := range ids {
		fx, ok := t.facts[id]
		if !ok {
			continue
		}
		raw, err := json.Marshal(fx)
		if err != nil {
			return nil, err
		}
		r := t.row(fx.Module, fx.Version).Readme
		if !readme {
			r.Text = nil
		}
		out[id] = rows.ViewVersion{VersionID: id, Facts: raw, Readme: r}
	}
	return out, nil
}

func (t *twin) ViewMarks(_ context.Context, ids []int64) ([]rows.Mark, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	modules := map[string]bool{}
	for _, id := range ids {
		if fx, ok := t.facts[id]; ok {
			modules[fx.Module] = true
		}
	}
	var out []rows.Mark
	packages := map[string]int64{}
	for id, fx := range t.facts {
		if modules[fx.Module] && t.row(fx.Module, fx.Version).State == rows.StateLive {
			if packages[fx.Module] == 0 {
				packages[fx.Module] = int64(len(packages) + 1)
			}
			out = append(out, rows.Mark{
				VersionID: id, PackageID: packages[fx.Module], Version: fx.Version, Retracts: fx.Retracts, Deprecated: fx.Deprecated,
			})
		}
	}
	return out, nil
}

func (t *twin) ViewDeprecated(context.Context, []string, int) ([]int64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []int64
	for id, fx := range t.facts {
		if fx.Deprecated != "" && t.row(fx.Module, fx.Version).State == rows.StateLive {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, nil
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every publish through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

func twinOf(h *formattest.Host) *twin { return h.FormatData(ID).(*twin) }

// zipEntry is one entry of a zip a test builds: a folder when its name ends in a slash.
type zipEntry struct {
	name, body string
	modified   time.Time
}

// zipOf builds a zip of the entries in their order, as `git archive --format=zip` writes one: a file deflated, a folder stored.
func zipOf(entries ...zipEntry) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: e.modified}
		if e.modified.IsZero() {
			h.Modified = time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC)
		}
		if e.name[len(e.name)-1] == '/' {
			h.Method = zip.Store
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			panic(err)
		}
		_, _ = w.Write([]byte(e.body))
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// readmeSample is the body of every module's README, the fixture's wiki sample (R-GO-005, R-AUTHZ-034): no answer of the module proxy
// holds it, the deflated zip included.
const readmeSample = "A module of the tests."

// moduleZip is the zip of a module of a few hundred bytes: its go.mod, a README and one Go file below `<module>@<version>/`; seed makes
// its files its own.
func moduleZip(module, version, seed string, extra map[string]string) []byte {
	return zipOfModule(module, version, seed, time.Time{}, extra)
}

// zipOfModule is moduleZip with every entry's time modified, the zero time for the tests' one.
func zipOfModule(module, version, seed string, modified time.Time, extra ...map[string]string) []byte {
	files := map[string]string{
		"go.mod":    "module " + module + "\n\ngo 1.24\n",
		"README.md": "# " + module + "\n\n" + readmeSample + "\n",
		"lib.go":    "package lib\n\n// Seed is " + seed + ".\nconst Seed = " + fmt.Sprintf("%q", seed) + "\n",
	}
	for _, x := range extra {
		for k, v := range x {
			files[k] = v
		}
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	entries := make([]zipEntry, len(names))
	for i, n := range names {
		entries[i] = zipEntry{name: module + "@" + version + "/" + n, body: files[n], modified: modified}
	}
	return zipOf(entries...)
}

// put sends PUT of a zip to its route.
func put(h *formattest.Host, module, version string, body []byte) (*formattest.Response, error) {
	p, ok := ZipPath(module, version)
	if !ok {
		return nil, fmt.Errorf("no path for %s %s", module, version)
	}
	return h.Serve(context.Background(), http.MethodPut, p, bytes.NewReader(body), false, func(r *http.Request) {
		r.Header.Set("Content-Type", "application/zip")
		r.ContentLength = int64(len(body))
	})
}

// publish is a seed step: the PUT of a module zip that must store the version.
func publish(module, version string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := put(h, module, version, moduleZip(module, version, version, nil))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("publish %s %s: %d %s", module, version, r.Code, r.Body.String())
		}
		return err
	}
}
