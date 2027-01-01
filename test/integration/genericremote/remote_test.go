//go:build integration

package genericremote

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Integration, area genericremote: two files of 64 bytes and a PUT.
func TestR_GENERIC_009_AFileIsFetchedOnceAndServedFromTheStore(t *testing.T) {
	e := newEnv(t)
	e.repo("gr", nil, nil)
	e.start()
	tool, spaced := bytesOf("tool ", 64), bytesOf("spaced ", 64)
	e.stub.file("v1.2/tool.tar.gz", "application/gzip", tool)
	e.stub.file("a%20b/c.bin", "application/octet-stream", spaced)

	served(t, "the first GET", e.get("gr", "v1.2/tool.tar.gz?x=1"), tool)
	served(t, "the second GET", e.get("gr", "v1.2/tool.tar.gz"), tool)
	if n := e.stub.requests(http.MethodGet, "v1.2/tool.tar.gz"); n != 1 {
		t.Errorf("the stub was asked %d times, want once", n)
	}
	for _, en := range e.stub.counts.Snapshot().Entries {
		if en.Query != "" {
			t.Errorf("the stub saw the query %q of %s", en.Query, en.Path)
		}
	}
	served(t, "a path with an escaped segment", e.get("gr", "a%20b/c.bin"), spaced)
	if n := e.stub.requests(http.MethodGet, "a%20b/c.bin"); n != 1 {
		t.Errorf("the stub was asked for /releases/a%%20b/c.bin %d times, want once", n)
	}
	if a := e.do(http.MethodPut, "gr", "v1.2/new.bin", []byte("x")); a.Status != http.StatusMethodNotAllowed {
		t.Errorf("a PUT answered %d, want 405", a.Status)
	}
}

// Integration, area genericremote: files of 64 bytes and an error page of a few bytes, over two remotes.
func TestR_GENERIC_021_AStoredFileIsKeptWithinThePeriodAndAMissingOneIsRemembered(t *testing.T) {
	e := newEnv(t)
	e.repo("gr", nil, nil)
	e.repo("gr-html", nil, map[string]any{
		"integrity": map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{"text/html"}},
	})
	e.start()
	first, second := bytesOf("first ", 64), bytesOf("second ", 64)

	e.stub.file("t.bin", "application/octet-stream", first)
	served(t, "the first GET", e.get("gr", "t.bin"), first)
	e.stub.file("t.bin", "application/octet-stream", second)
	served(t, "a GET after the upstream changed the file", e.get("gr", "t.bin"), first)
	if n := e.stub.requests(http.MethodGet, "t.bin"); n != 1 {
		t.Errorf("the stub was asked %d times, want once", n)
	}
	if a := e.do(http.MethodDelete, "gr", "t.bin", nil); a.Status != http.StatusNoContent {
		t.Fatalf("the DELETE of the cached file: %d %s", a.Status, a.Body)
	}
	served(t, "a GET after the DELETE", e.get("gr", "t.bin"), second)
	if n := e.stub.requests(http.MethodGet, "t.bin"); n != 2 {
		t.Errorf("the stub was asked %d times, want twice", n)
	}

	for range 2 {
		if a := e.get("gr", "missing.bin"); a.Status != http.StatusNotFound {
			t.Errorf("a missing file answered %d, want 404", a.Status)
		}
	}
	if n := e.stub.requests(http.MethodGet, "missing.bin"); n != 1 {
		t.Errorf("the stub was asked for the missing file %d times, want once", n)
	}

	e.stub.file("page.bin", "text/html", []byte("<html>an error page</html>"))
	if a := e.get("gr", "page.bin"); a.Status != http.StatusBadGateway || a.Code(t) != "upstream_content_type_blocked" {
		t.Errorf("an HTML answer: %d %s, want 502 upstream_content_type_blocked", a.Status, a.Body)
	}
	if n := e.stored("gr", "page.bin"); n != 0 {
		t.Errorf("the HTML answer was stored (%d)", n)
	}
	a := e.get("gr-html", "page.bin")
	if a.Status != http.StatusOK || !strings.HasPrefix(a.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("an allowed HTML answer: %d, Content-Disposition %q", a.Status, a.Header.Get("Content-Disposition"))
	}

	e.stub.file("t.tar", "application/x-tar", first)
	if a := e.get("gr", "t.tar"); a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/x-tar" {
		t.Errorf("a tar answer: %d %q, want application/x-tar", a.Status, a.Header.Get("Content-Type"))
	}
}

// Integration, area genericremote: files of 64 bytes behind redirects, over a remote with the period and two others.
func TestR_GENERIC_021_ARedirectWithinTheOriginIsANameThatMoves(t *testing.T) {
	e := newEnv(t)
	e.repo("gr", nil, nil)
	e.repo("gr-now", map[string]any{"metadataTtlSeconds": 0}, nil)
	e.repo("gr-chain", nil, map[string]any{"downloadOnProbe": false})
	e.start()
	a, b := bytesOf("release A ", 64), bytesOf("release B ", 64)
	moveTo := func(tag string, body []byte) {
		e.stub.set(filesHost, "/releases/latest/x", answer{status: http.StatusFound, location: e.stub.url(filesHost, "/releases/"+tag+"/x")})
		e.stub.set(filesHost, "/releases/"+tag+"/x", answer{status: http.StatusFound, location: e.stub.url(assetsHost, "/assets/"+tag)})
		e.stub.set(assetsHost, "/assets/"+tag, answer{status: http.StatusOK, ctype: "application/octet-stream", body: body})
	}
	moveTo("v1", a)

	served(t, "the first GET of the name", e.get("gr", "latest/x"), a)
	if n := e.stored("gr", "v1/x"); n != 1 {
		t.Errorf("the target v1/x is stored %d times, want once", n)
	}
	if n := e.stored("gr", "latest/x"); n != 0 {
		t.Errorf("the name latest/x is stored as a file")
	}
	before := e.stub.counts.Snapshot().Total()
	served(t, "the second GET of the name", e.get("gr", "latest/x"), a)
	served(t, "a GET of the target", e.get("gr", "v1/x"), a)
	if n := e.stub.counts.Snapshot().Total() - before; n != 0 {
		t.Errorf("the GETs within the period asked the upstream %d times, want never", n)
	}

	served(t, "the first GET of the name without a period", e.get("gr-now", "latest/x"), a)
	moveTo("v2", b)
	served(t, "the GET after the name moved", e.get("gr-now", "latest/x"), b)
	if h, g := e.asked("v1/x", func() { served(t, "the earlier target", e.get("gr-now", "v1/x"), a) }); h != 1 || g != 0 {
		t.Errorf("the earlier target, a file of its own, asked the upstream with %d HEADs and %d GETs, want one HEAD without a period", h, g)
	}
	// The question of a name names the last path within the origin (Q-ARCH-1176) and follows the redirect that leaves it once, with a
	// HEAD, for the digest the asset host states (Q-GENERIC-51): one HEAD there per question.
	snap := e.stub.counts.Snapshot()
	if n, asked := snap.Sum(func(en stubkit.Entry) bool {
		return en.Method == http.MethodHead && stubkit.HostName(en.Host) == assetsHost
	}), snap.Requests(http.MethodHead, "/releases/latest/x")+1; n != asked || asked == 0 {
		t.Errorf("the asset host received %d HEADs for %d questions, want one each", n, asked)
	}

	t.Run("an upstream that takes no HEAD is asked with a GET", func(t *testing.T) {
		e := e.at(t)
		noHead := func(tag string, body []byte) {
			e.stub.set(filesHost, "/releases/stable/y", answer{status: http.StatusFound, head: http.StatusMethodNotAllowed, location: e.stub.url(filesHost, "/releases/"+tag+"/y")})
			e.stub.set(filesHost, "/releases/"+tag+"/y", answer{status: http.StatusOK, head: http.StatusMethodNotAllowed, ctype: "application/octet-stream", body: body})
		}
		noHead("v1", a)
		served(t, "the first GET of the name", e.get("gr", "stable/y"), a)
		if v, name := e.stored("gr", "v1/y"), e.stored("gr", "stable/y"); v != 1 || name != 0 {
			t.Errorf("the target is stored %d times and the name %d times, want the target alone", v, name)
		}
		before := e.stub.counts.Snapshot().Total()
		served(t, "the second GET of the name", e.get("gr", "stable/y"), a)
		if n := e.stub.counts.Snapshot().Total() - before; n != 0 {
			t.Errorf("a GET within the period asked the upstream %d times, want never", n)
		}
		served(t, "the first GET of the name without a period", e.get("gr-now", "stable/y"), a)
		noHead("v2", b)
		if h, g := e.asked("stable/y", func() { served(t, "the GET after the name moved", e.get("gr-now", "stable/y"), b) }); h != 1 || g != 1 {
			t.Errorf("the question after the period took %d HEADs and %d GETs, want one of each", h, g)
		}
		noHead("v2", a[:60])
		served(t, "a file the upstream replaced", e.get("gr-now", "v2/y"), a[:60])

		// The redirect that leaves the origin is followed with a HEAD here too: the digest the asset host states tells of a file of the
		// same length that was replaced at its path.
		delivered := func(body []byte) {
			sum := sha256.Sum256(body)
			e.stub.set(filesHost, "/releases/stable/z", answer{status: http.StatusFound, head: http.StatusMethodNotAllowed, location: e.stub.url(filesHost, "/releases/v1/z")})
			e.stub.set(filesHost, "/releases/v1/z", answer{status: http.StatusFound, head: http.StatusMethodNotAllowed, location: e.stub.url(assetsHost, "/assets/z")})
			e.stub.set(assetsHost, "/assets/z", answer{
				status: http.StatusOK, ctype: "application/octet-stream", body: body,
				header: http.Header{"Repr-Digest": {"sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"}},
			})
		}
		delivered(a)
		served(t, "a file another host delivers", e.get("gr-now", "stable/z"), a)
		delivered(b)
		served(t, "the file replaced at the other host", e.get("gr-now", "stable/z"), b)

		// R-REPO-025: a client's HEAD of a file the remote does not hold is answered with the GET's head, and starts the probe's download.
		e.stub.set(filesHost, "/releases/v3/h", answer{status: http.StatusOK, head: http.StatusMethodNotAllowed, ctype: "application/octet-stream", body: a})
		if h := e.do(http.MethodHead, "gr", "v3/h", nil); h.Status != http.StatusOK || h.Header.Get("Content-Length") != strconv.Itoa(len(a)) || len(h.Body) != 0 {
			t.Errorf("the HEAD of a file not stored: %d, Content-Length %q, want 200 and %d", h.Status, h.Header.Get("Content-Length"), len(a))
		}
		testenv.WaitFor(t, "the background download the HEAD starts", 30*time.Second, func() bool { return e.stored("gr", "v3/h") == 1 })
	})

	t.Run("R-UI-299 a download the remote refuses itself is listed among its failed downloads", func(t *testing.T) {
		e := e.at(t)
		// Each path is asked for its name before the next one moves, so the remote keeps one name after the other.
		const names = 5
		link := func(i int) string { return "c" + strconv.Itoa(i) + "/z" }
		for i := range names {
			e.stub.file(link(i+1), "application/octet-stream", a)
			e.stub.set(filesHost, "/releases/"+link(i), answer{status: http.StatusFound, location: e.stub.url(filesHost, "/releases/"+link(i+1))})
			if a := e.do(http.MethodHead, "gr-chain", link(i), nil); a.Status != http.StatusOK {
				t.Fatalf("the HEAD of %s answered %d", link(i), a.Status)
			}
		}
		e.stub.set(filesHost, "/releases/turn/z", answer{status: http.StatusFound, head: http.StatusOK, location: e.stub.url(filesHost, "/releases/"+link(names))})
		for p, want := range map[string]struct{ code, class string }{
			link(0): {"upstream_error", "bound"}, "turn/z": {"upstream_moved", "upstream_unexpected"},
		} {
			if a := e.get("gr-chain", p); a.Status != http.StatusBadGateway || a.Code(t) != want.code {
				t.Errorf("%s: %d %s, want 502 %s", p, a.Status, a.Body, want.code)
			}
			const q = `SELECT coalesce(max(d.failure->>'class'), '') FROM remote_download d JOIN repositories r ON r.id = d.repo_id
				WHERE r.key = 'gr-chain' AND d.origin = 'client' AND d.failure->>'file' = $1`
			testenv.WaitFor(t, "the refused download of "+p+" is listed", 5*time.Second, func() bool { return e.st.Text(q, p) != "" })
			if got := e.st.Text(q, p); got != want.class {
				t.Errorf("%s is listed as %s, want %s", p, got, want.class)
			}
		}
	})
}

// Integration, area genericremote: 20 clients of one file of 4 KiB that the stub holds 300 ms.
func TestR_GENERIC_022_ManyClientsOfOneMissingFileCostOneFetch(t *testing.T) {
	e := newEnv(t)
	e.repo("gr", nil, nil)
	e.start()
	body := bytesOf("many ", 4096)
	e.stub.set(filesHost, "/releases/big.bin", answer{status: http.StatusOK, ctype: "application/octet-stream", body: body, hold: 300 * time.Millisecond})
	var wg sync.WaitGroup
	answers := make([]testenv.Answer, 20)
	for i := range answers {
		wg.Go(func() { answers[i] = e.get("gr", "big.bin") })
	}
	wg.Wait()
	for i, a := range answers {
		served(t, "client "+strconv.Itoa(i), a, body)
	}
	if n := e.stub.requests(http.MethodGet, "big.bin"); n != 1 {
		t.Errorf("the stub was asked %d times, want once", n)
	}
}

// Integration, area genericremote: one file of 4 KiB, downloaded by the background job.
func TestR_GENERIC_023_AHeadOfAFileDownloadsItInTheBackground(t *testing.T) {
	e := newEnv(t)
	e.repo("gr", nil, nil)
	e.repo("gd", nil, map[string]any{"downloadOnProbe": false})
	e.start()
	t.Run("R-GENERIC-013 a HEAD of a file not stored answers the SHA-256 the upstream states", e.statedDigest)
	e.stub.file("probe.bin", "application/octet-stream", bytesOf("probe ", 4096))
	a := e.do(http.MethodHead, "gr", "probe.bin", nil)
	if a.Status != http.StatusOK || a.Header.Get("Content-Length") != "4096" {
		t.Fatalf("the HEAD: %d, Content-Length %q, want 200 and 4096", a.Status, a.Header.Get("Content-Length"))
	}
	testenv.WaitFor(t, "the background download of the file", 30*time.Second, func() bool { return e.stored("gr", "probe.bin") == 1 })
	rows := func() int64 {
		return e.st.Number(`SELECT count(*) FROM remote_download WHERE origin = 'probe' AND name = 'probe.bin' AND version = ''`)
	}
	if n := rows(); n != 1 {
		t.Errorf("the HEAD queued %d rows of origin probe for probe.bin, want 1", n)
	}
	if a := e.do(http.MethodHead, "gr", "probe.bin", nil); a.Status != http.StatusOK {
		t.Fatalf("the second HEAD: %d", a.Status)
	}
	if n := rows(); n != 1 {
		t.Errorf("the second HEAD queued another row (%d)", n)
	}
	if n := e.stub.requests(http.MethodGet, "probe.bin"); n != 1 {
		t.Errorf("the stub served the file %d times, want once", n)
	}
}

// Integration, area genericremote: two files of 64 bytes and the upstream's checksum file of one.
func TestR_GENERIC_025_AChecksumFileIsTheUpstreamsElseQuaders(t *testing.T) {
	e := newEnv(t)
	e.repo("gr", nil, nil)
	e.start()
	tb, ub := bytesOf("t ", 64), bytesOf("u ", 64)
	tsum := sha256.Sum256(tb)
	theirs := []byte(hex.EncodeToString(tsum[:]) + "  t.bin\n")
	e.stub.file("t.bin", "application/octet-stream", tb)
	e.stub.file("t.bin.sha256", "text/plain", theirs)
	e.stub.file("u.bin", "application/octet-stream", ub)

	served(t, "the upstream's checksum file", e.get("gr", "t.bin.sha256"), theirs)
	if a := e.get("gr", "u.bin.sha256"); a.Status != http.StatusNotFound {
		t.Errorf("the checksum file of a file not stored answered %d, want 404", a.Status)
	}
	served(t, "u.bin", e.get("gr", "u.bin"), ub)
	usum := sha256.Sum256(ub)
	if a := e.get("gr", "u.bin.sha256"); a.Status != http.StatusOK || !strings.HasPrefix(string(a.Body), hex.EncodeToString(usum[:])) {
		t.Errorf("Quader's checksum of the stored u.bin: %d %q", a.Status, a.Body)
	}
}

// Integration, area genericremote: one file of 64 bytes, downloaded twice from a remote that passes artifacts through, its checksum
// file the upstream does not have, and a HEAD.
func TestR_REPO_044_ARemoteThatPassesThroughStreamsEachDownloadAndStoresNothing(t *testing.T) {
	e := newEnv(t)
	e.repo("gr-pass", map[string]any{"storeArtifacts": false}, nil)
	e.start()
	tool := bytesOf("pass ", 64)
	e.stub.file("v1/tool.bin", "application/octet-stream", tool)

	for _, what := range []string{"the first GET", "the second GET"} {
		a := e.get("gr-pass", "v1/tool.bin")
		served(t, what, a, tool)
		if got := a.Header.Get("Cache-Status"); !strings.Contains(got, "detail=pass-through") {
			t.Errorf("%s: Cache-Status %q, want the detail pass-through", what, got)
		}
	}
	if n := e.stub.requests(http.MethodGet, "v1/tool.bin"); n != 2 {
		t.Errorf("the stub was asked %d times, want once per download", n)
	}
	if n := e.stored("gr-pass", "v1/tool.bin"); n != 0 {
		t.Errorf("%d items of the file are stored, want none", n)
	}
	if a := e.get("gr-pass", "v1/tool.bin.sha256"); a.Status != http.StatusNotFound {
		t.Errorf("Quader's own checksum file of a file it does not store: %d, want 404", a.Status)
	}
	if a := e.do(http.MethodHead, "gr-pass", "v1/tool.bin", nil); a.Status != http.StatusOK {
		t.Fatalf("the HEAD: %d, want 200", a.Status)
	}
	if n := e.st.Number(`SELECT count(*) FROM remote_download WHERE name = 'v1/tool.bin'`); n != 0 {
		t.Errorf("the HEAD queued %d background downloads, want none", n)
	}
}
