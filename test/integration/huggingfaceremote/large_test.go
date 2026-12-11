//go:build integration

package huggingfaceremote

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HF_011_AFileOf49GB: the stub's large-F16.gguf is listed with 49,000,000,000 bytes and streams 128 KiB of them. On a remote with
// the default limit of 50 GB and a replica whose spool budget is 64 GiB, the fill is admitted: the stub announces the length and stops
// after 128 KiB, the client receives the bytes before the withheld 64 KiB and its connection is cut, nothing is stored, and the spool
// budget is free again. On a replica whose spool budget
// is 1 GiB the file is refused at once with 502 upstream_item_too_large naming the spool; on a remote whose limit is 10 GiB a HEAD
// answers 502 upstream_item_too_large without a request for the file. Integration, shard c; 128 KiB streamed, two replicas.
func TestR_HF_011_AFileOf49GB(t *testing.T) {
	e := newEnv(t, nil)
	const small = "hf-10g"
	e.repo(small, map[string]any{"limits": map[string]any{"maxArtifactBytes": 10 << 30, "maxMetadataBytes": nil, "maxConcurrentFetches": 16}})
	big := e.start("QUADER_STORAGE_SPOOL_MAX_BYTES=64GiB")
	c := e.commit(hfstub.ModelLarge, "main")
	path := hfstub.ModelLarge + "/resolve/main/" + hfstub.LargeFile

	t.Run("admitted on a spool of 64 GiB", func(t *testing.T) {
		repo := e.fresh()
		if a := e.do(big, http.MethodHead, repo, path); a.Status != http.StatusOK || a.Header.Get("X-Linked-Size") != strconv.Itoa(hfstub.LargeSize) {
			t.Fatalf("HEAD: %d %v %s", a.Status, a.Header, a.Body)
		}
		got := e.stream(big, repo, path)
		if got.status != http.StatusOK || got.err == nil || len(got.body) == 0 || len(got.body) > hfstub.LargeStream {
			t.Errorf("GET: %d, %d bytes, %v; want 200 cut after 1 to %d bytes: %.200s", got.status, len(got.body), got.err, hfstub.LargeStream, got.body)
		}
		if n := e.stub.Counts().OfKind(hfstub.KindCDN, http.MethodGet); n == 0 {
			t.Error("the stub's CDN was never asked for the file")
		}
		if n := e.stored(repo, hfstub.ModelLarge, c.SHA); n != 0 {
			t.Errorf("%d files stored after a cut body", n)
		}
		if v := testenv.MetricValue(big.Metrics(t), "quader_spool_used_bytes"); v != 0 {
			t.Errorf("the spool holds %v bytes after the cut fill", v)
		}
	})

	t.Run("refused at once on a spool of 1 GiB", func(t *testing.T) {
		tight := e.start("QUADER_STORAGE_SPOOL_MAX_BYTES=1GiB", "QUADER_STORAGE_UPLOAD_MAX_SIZE=1GiB")
		a := e.get(tight, e.fresh(), path)
		if a.Status != http.StatusBadGateway || !strings.Contains(hubError(a.Body), "storage.spool.max_bytes") {
			t.Errorf("GET on a spool of 1 GiB: %d %v %s", a.Status, a.Header, a.Body)
		}
	})

	t.Run("refused at the HEAD by a limit of 10 GiB", func(t *testing.T) {
		before := e.stub.Counts()
		a := e.do(big, http.MethodHead, small, path)
		if a.Status != http.StatusBadGateway {
			t.Errorf("HEAD on a limit of 10 GiB: %d %v", a.Status, a.Header)
		}
		after := e.stub.Counts()
		if n := after.OfKind(hfstub.KindResolve, "") + after.OfKind(hfstub.KindCDN, "") -
			before.OfKind(hfstub.KindResolve, "") - before.OfKind(hfstub.KindCDN, ""); n != 0 {
			t.Errorf("%d requests for the file", n)
		}
	})
}
