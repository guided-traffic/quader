//go:build integration

package huggingfaceremote

import (
	"bytes"
	"net/http"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HF_011_AFileOf49GB: the stub's large-F16.gguf is listed with 49,000,000,000 bytes and streams 128 KiB of them. On a remote with
// the default limit of 50 GB and a replica whose spool budget is 1 GiB, the fill is admitted, since a fill above one part is staged in the
// object store and the spool holds one part of it (storage.md R-STOR-118): the stub announces the length and stops after 128 KiB, the
// client receives them all, since only the file's last 64 KiB are withheld, and then its connection is cut, nothing is stored, and the
// spool budget is free again. The stub cuts once the client has them: what a client gets of a fetch that fails sooner is
// TestR_REPO_026_AnAnswerThatHasBegunReachesItsClientWhenTheFetchFails of internal/proxy.
// On a remote whose limit is 10 GiB a HEAD answers 502 upstream_item_too_large without a request for the file. Integration;
// 128 KiB streamed, one replica.
func TestR_HF_011_AFileOf49GB(t *testing.T) {
	e := newEnv(t, nil)
	const small = "hf-10g"
	e.repo(small, map[string]any{"limits": map[string]any{"maxArtifactBytes": 10 << 30, "maxMetadataBytes": nil, "maxConcurrentFetches": 16}})
	big := e.start("QUADER_STORAGE_SPOOL_MAX_BYTES=1GiB", "QUADER_STORAGE_UPLOAD_MAX_SIZE=1GiB")
	c := e.commit(hfstub.ModelLarge, "main")
	path := hfstub.ModelLarge + "/resolve/main/" + hfstub.LargeFile

	t.Run("admitted on a spool of 1 GiB", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		if a := e.do(big, http.MethodHead, repo, path); a.Status != http.StatusOK || a.Header.Get("X-Linked-Size") != strconv.Itoa(hfstub.LargeSize) {
			t.Fatalf("HEAD: %d %v %s", a.Status, a.Header, a.Body)
		}
		cut := e.stub.HoldCut()
		defer cut()
		got := e.streamThen(big, repo, path, hfstub.LargeStream, cut)
		if got.status != http.StatusOK || got.err == nil || !bytes.Equal(got.body, file(c, hfstub.LargeFile).Body) {
			t.Errorf("GET: %d, %d bytes, %v; want 200 cut after the %d bytes the stub sent: %.200s", got.status, len(got.body), got.err, hfstub.LargeStream, got.body)
		}
		if n := e.stub.Counts().OfKind(hfstub.KindCDN, http.MethodGet); n == 0 {
			t.Error("the stub's CDN was never asked for the file")
		}
		if n := e.stored(repo, hfstub.ModelLarge, c.SHA); n != 0 {
			t.Errorf("%d files stored after a cut body", n)
		}
		metrics := big.Metrics(t)
		for _, kind := range []string{"upload", "fetch", "window", "other"} {
			if v := testenv.MetricValue(metrics, `quader_spool_used_bytes{kind="`+kind+`"}`); v != 0 {
				t.Errorf("the spool holds %v bytes of the kind %s after the cut fill", v, kind)
			}
		}
	})

	t.Run("refused at the HEAD by a limit of 10 GiB", func(t *testing.T) {
		e := e.at(t)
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
