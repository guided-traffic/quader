package conda

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// newHost is a Host over the twin; the format reads the twin's clock, so a test that sets it depends on no calendar day.
func newHost(t *testing.T) (*formattest.Host, *twin) {
	t.Helper()
	f := New()
	h := formattest.NewHost(f, hostOptions())
	tw := twinOf(h)
	f.now = tw.clock
	return h, tw
}

func must(t *testing.T, r *formattest.Response, err error, want int) *formattest.Response {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != want {
		t.Fatalf("got %d %s, want %d", r.Code, r.Body.String(), want)
	}
	return r
}

// shardIndex reads a subdir's shard index through the route.
func shardIndex(t *testing.T, h *formattest.Host, subdir string) repodata.ShardIndex {
	t.Helper()
	r, err := get(h, subdir+"/"+FileShardIndex)
	must(t, r, err, http.StatusOK)
	ix, err := repodata.ReadShardIndex(t.Context(), r.Body.Bytes(), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

// TestR_CONDA_006_R_CONDA_010_TheIndexesOfALocalRepository: a name's shard is written at the commit, named by the SHA-256 of its bytes,
// with a .tar.bz2 file's record in packages and a .conda file's in packages.conda; the shard index's created_at is the revision's
// time; the classic index lists every .tar.bz2 record first and leaves run_exports out; a second publish revalidates the index with a
// new ETag. Unit, milliseconds; conda-package-handling's .tar.bz2 of acme-hello (fixture of condapkg) and a built .conda.
func TestR_CONDA_006_R_CONDA_010_TheIndexesOfALocalRepository(t *testing.T) {
	h, tw := newHost(t)
	at := time.Date(2026, 12, 17, 9, 30, 15, 0, time.UTC)
	tw.now = func() time.Time { return at }
	bz2, err := os.ReadFile("condapkg/testdata/acme-hello-1.0.0-py_0.tar.bz2")
	if err != nil {
		t.Fatal(err)
	}
	r, err := put(h, "noarch/acme-hello-1.0.0-py_0.tar.bz2", bz2)
	must(t, r, err, http.StatusCreated)
	first, err := get(h, "noarch/"+FileRepodata)
	must(t, first, err, http.StatusOK)
	hello2 := condatest.Spec{Name: "acme-hello", Version: "1.1.0", Build: "py_0", Noarch: "python"}
	if err := uploaded(hello2)(h); err != nil {
		t.Fatal(err)
	}

	ix := shardIndex(t, h, noarch)
	if !ix.Info.CreatedAt.Equal(at) || len(ix.Shards) != 1 {
		t.Fatalf("the shard index: %+v", ix)
	}
	sum := ix.Shards["acme-hello"]
	sr, err := get(h, "noarch/"+hex.EncodeToString(sum[:])+shardExt)
	must(t, sr, err, http.StatusOK)
	if got := sha256.Sum256(sr.Body.Bytes()); got != sum {
		t.Fatalf("the shard's bytes hash to %x, its name is %x", got, sum)
	}
	sh, err := repodata.ReadShard(t.Context(), sr.Body.Bytes(), untrusted.DefaultLimits())
	if err != nil || len(sh.Packages) != 1 || len(sh.Conda) != 1 || sh.Packages[0].File != "acme-hello-1.0.0-py_0.tar.bz2" {
		t.Fatalf("the shard: %v %+v", err, sh)
	}

	cr, err := get(h, "noarch/"+FileRepodata, func(r *http.Request) { r.Header.Set("If-None-Match", first.Header().Get("ETag")) })
	must(t, cr, err, http.StatusOK)
	var doc struct {
		Packages map[string]map[string]json.RawMessage
		Conda    map[string]map[string]json.RawMessage `json:"packages.conda"`
	}
	if err := json.Unmarshal(cr.Body.Bytes(), &doc); err != nil || len(doc.Packages) != 1 || len(doc.Conda) != 1 {
		t.Fatalf("the classic index: %v %s", err, cr.Body.Bytes())
	}
	if _, ok := doc.Conda[condatest.FileName(hello2)]["run_exports"]; ok {
		t.Fatal("the classic index lists run_exports")
	}
	again, err := get(h, "noarch/"+FileRepodata, func(r *http.Request) { r.Header.Set("If-None-Match", cr.Header().Get("ETag")) })
	must(t, again, err, http.StatusNotModified)
	// R-ARCH-012: the index is keyed by serving_version.
	h.Repo().Serving++
	moved, err := get(h, "noarch/"+FileRepodata, func(r *http.Request) { r.Header.Set("If-None-Match", cr.Header().Get("ETag")) })
	must(t, moved, err, http.StatusOK)
}

// TestR_CONDA_009_R_CONDA_010_AFileOnceAndTheOldShards: the same bytes again answer 200, a file in the trash 409 conda_file_exists; a
// name's replaced shard is served by its hash for seven days and removed by the first commit after them (Q-CONDA-36). Unit,
// milliseconds; built .conda files of about 700 bytes.
func TestR_CONDA_009_R_CONDA_010_AFileOnceAndTheOldShards(t *testing.T) {
	h, tw := newHost(t)
	at := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	tw.now = func() time.Time { return at }
	hello := condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}
	if err := uploaded(hello)(h); err != nil {
		t.Fatal(err)
	}
	r, err := put(h, "noarch/"+condatest.FileName(hello), condatest.Build(hello))
	must(t, r, err, http.StatusOK)
	old := shardIndex(t, h, noarch).Shards["acme-hello"]
	oldPath := "noarch/" + hex.EncodeToString(old[:]) + shardExt

	at = at.Add(time.Hour)
	if err := uploaded(condatest.Spec{Name: "acme-hello", Version: "1.1.0", Build: "py_0", Noarch: "python"})(h); err != nil {
		t.Fatal(err)
	}
	r, err = get(h, oldPath)
	must(t, r, err, http.StatusOK)

	rq, err := h.NewRequest(context.Background(), http.MethodGet, "noarch/"+condatest.FileName(hello), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(context.Background(), rq, "trash", "noarch/"+condatest.FileName(hello)); err != nil {
		t.Fatal(err)
	}
	r, err = put(h, "noarch/"+condatest.FileName(hello), condatest.Build(hello))
	must(t, r, err, http.StatusConflict)

	at = at.Add(shardKeep + time.Hour)
	if err := uploaded(condatest.Spec{Name: "acme-other", Version: "1.0", Build: "h0_0", Subdir: "linux-64"})(h); err != nil {
		t.Fatal(err)
	}
	r, err = get(h, oldPath)
	must(t, r, err, http.StatusNotFound)
}
