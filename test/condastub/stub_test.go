package condastub

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/test/stubkit"
)

// TestR_CONDA_012_TheCountingStubServesAChannel: a channel's shard index names its bases on the CDN host, where its shards and files are
// served and nowhere else; a document answers 304 to its ETag; a channel without a .zst answers it 404; a tampered file differs from the
// bytes its record names; every request is counted by kind. Milliseconds; packages of a few hundred bytes.
func TestR_CONDA_012_TheCountingStubServesAChannel(t *testing.T) {
	ss, err := stubkit.NewSelfSigned("condastub", LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	spec := condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}
	file := "noarch/" + condatest.FileName(spec)
	s.SetChannel("cdn", Options{CDN: true, Tampered: []string{file}, Terms: []byte(`{}`)}, spec)
	s.SetChannel("plain", Options{NoZst: true}, spec)
	run, err := s.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, run.Addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr}
	get := func(url, etag string) (int, http.Header, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, b
	}

	code, h, body := get(run.URL("cdn")+"noarch/repodata_shards.msgpack.zst", "")
	if code != http.StatusOK {
		t.Fatalf("the shard index: %d", code)
	}
	ix, err := repodata.ReadShardIndex(t.Context(), body, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	cdn := "https://" + run.HostPort(CDNHost) + "/cdn/"
	if ix.Info.ShardsBaseURL != cdn+"shards/noarch/" || ix.Info.BaseURL != cdn+"pkgs/noarch/" {
		t.Fatalf("the bases are %q and %q", ix.Info.BaseURL, ix.Info.ShardsBaseURL)
	}
	if code, _, _ := get(run.URL("cdn")+"noarch/repodata_shards.msgpack.zst", h.Get("ETag")); code != http.StatusNotModified {
		t.Errorf("a revalidation: %d, want 304", code)
	}
	shard := s.Channel("cdn").ShardPath("noarch", "acme-hello")
	if code, _, _ := get(cdn+"shards/"+shard, ""); code != http.StatusOK {
		t.Errorf("the shard on the CDN host: %d", code)
	}
	if code, _, _ := get(run.URL("cdn")+shard, ""); code != http.StatusNotFound {
		t.Errorf("the shard on the channel's host: %d, want 404", code)
	}
	code, _, got := get(cdn+"pkgs/"+file, "")
	if want := s.Channel("cdn").Files[file]; code != http.StatusOK || len(got) != len(want) || bytes.Equal(got, want) {
		t.Errorf("the tampered file: %d, %d bytes, equal to its record's bytes: %v", code, len(got), bytes.Equal(got, want))
	}
	if code, _, _ := get(run.URL("plain")+"noarch/repodata.json.zst", ""); code != http.StatusNotFound {
		t.Errorf("the .zst of a channel without one: %d, want 404", code)
	}
	if code, _, _ := get(run.URL("plain")+"noarch/repodata.json", ""); code != http.StatusOK {
		t.Errorf("the plain classic index: %d", code)
	}
	if n := s.Counts().OfKind(KindShardIndex, http.MethodGet); n != 2 {
		t.Errorf("%d requests of the shard index counted, want 2", n)
	}
}

// TestAfterHoldsAnIndexUntilTheOtherSubdirIsAskedFor: an index of a subdir named in Options.After is answered only once an index of the
// other subdir was asked for, and at once from then on. Milliseconds, no package.
func TestAfterHoldsAnIndexUntilTheOtherSubdirIsAskedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New()
		s.SetChannel("plain", Options{Forbidden: []string{"osx-arm64"}, After: map[string]string{"osx-arm64": "freebsd-64"}})
		get := func(subdir string) int {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+Host+"/plain/"+subdir+"/repodata.json", nil))
			return w.Code
		}
		held := make(chan int, 1)
		go func() { held <- get("osx-arm64") }()
		synctest.Wait()
		if code := get("noarch"); code != http.StatusNotFound || len(held) != 0 {
			t.Errorf("noarch: %d, %d answers for osx-arm64 before freebsd-64 was asked for, want 404 and none", code, len(held))
		}
		if code := get("freebsd-64"); code != http.StatusNotFound {
			t.Errorf("freebsd-64: %d, want 404", code)
		}
		if first, again := <-held, get("osx-arm64"); first != http.StatusForbidden || again != http.StatusForbidden {
			t.Errorf("osx-arm64: %d, then %d, want 403 twice", first, again)
		}
	})
}
