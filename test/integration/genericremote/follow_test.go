//go:build integration

package genericremote

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
)

// version sets a file of the remote's folder with the validators its version has: an ETag and the hour it was modified.
func (s *stub) version(p string, body []byte, hour int) {
	s.set(filesHost, "/releases/"+p, answer{status: http.StatusOK, ctype: "application/octet-stream", body: body, header: http.Header{
		"Etag":          {`"` + p + "-" + time.Duration(hour).String() + `"`},
		"Last-Modified": {time.Date(2026, 12, 1, hour, 0, 0, 0, time.UTC).Format(http.TimeFormat)},
	}})
}

// asked is how many HEADs and GETs of a path the stub received since the snapshot before.
func (e *tenv) asked(p string, run func()) (heads, gets int) {
	h, g := e.stub.requests(http.MethodHead, p), e.stub.requests(http.MethodGet, p)
	run()
	return e.stub.requests(http.MethodHead, p) - h, e.stub.requests(http.MethodGet, p) - g
}

// replacedEvents counts the events of a stored file the upstream replaced.
func (e *tenv) replacedEvents(repo, p string) int64 {
	return e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'proxy.upstream_replaced' AND details->>'path' = $2
		AND repository = $1`, project+"/"+repo, p)
}

// Integration, area genericremote: files of 64 bytes over four remotes, their period 0 or an hour; about two seconds.
func TestR_GENERIC_021_AStoredFileTheUpstreamReplacedIsTakenAfterThePeriod(t *testing.T) {
	e := newEnv(t)
	now := map[string]any{"metadataTtlSeconds": 0}
	e.repo("gr-now", now, nil)
	e.repo("gr-hour", nil, nil)
	e.repo("gr-off", now, nil, map[string]any{"followChanges": false})
	e.repo("gr-fill", now, map[string]any{"cacheFillAction": "deploy"})
	reader := e.st.User("reader")
	e.st.Policy("reader-reads", []string{"read"}, []string{"gr-fill"}, reader)
	e.start()
	first, second := bytesOf("first ", 64), bytesOf("second ", 64)

	t.Run("another file is taken, within the period none is asked for", func(t *testing.T) {
		e := e.at(t)
		e.stub.version("nightly.bin", first, 1)
		for _, repo := range []string{"gr-now", "gr-hour", "gr-off"} {
			served(t, "the first GET of "+repo, e.get(repo, "nightly.bin"), first)
		}
		if h, g := e.asked("nightly.bin", func() { served(t, "an unchanged file", e.get("gr-now", "nightly.bin"), first) }); h != 1 || g != 0 {
			t.Errorf("an unchanged file asked the upstream with %d HEADs and %d GETs, want one HEAD", h, g)
		}
		old := e.st.Number(`SELECT i.id FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'gr-now' AND i.path = 'nightly.bin'`)
		e.stub.version("nightly.bin", second, 2)
		if h, g := e.asked("nightly.bin", func() { served(t, "a replaced file", e.get("gr-now", "nightly.bin"), second) }); h != 1 || g != 1 {
			t.Errorf("a replaced file asked the upstream with %d HEADs and %d GETs, want one of each", h, g)
		}
		if n := e.st.Number(`SELECT count(*) FROM items WHERE id = $1`, old); n != 0 {
			t.Errorf("the item of the old file is kept")
		}
		if n := e.replacedEvents("gr-now", "nightly.bin"); n != 1 {
			t.Errorf("%d events proxy.upstream_replaced, want 1", n)
		}
		for _, repo := range []string{"gr-hour", "gr-off"} {
			if h, g := e.asked("nightly.bin", func() { served(t, "a GET of "+repo, e.get(repo, "nightly.bin"), first) }); h+g != 0 {
				t.Errorf("%s asked the upstream %d times, want never", repo, h+g)
			}
		}
	})

	t.Run("what was stated about the old file goes with it", func(t *testing.T) {
		e := e.at(t)
		names := []string{"tool.bin", "tool.bin.sha256", "tool.bin.asc"}
		for _, p := range names {
			e.stub.version(p, bytesOf("old "+p, 64), 1)
			served(t, "the first GET of "+p, e.get("gr-now", p), bytesOf("old "+p, 64))
		}
		for _, p := range names {
			e.stub.version(p, bytesOf("new "+p, 64), 2)
		}
		served(t, "the checksum file, read first", e.get("gr-now", "tool.bin.sha256"), bytesOf("new tool.bin.sha256", 64))
		for _, p := range []string{"tool.bin", "tool.bin.asc"} {
			if n := e.stored("gr-now", p); n != 0 {
				t.Errorf("%s of the old file is still stored", p)
			}
			served(t, p, e.get("gr-now", p), bytesOf("new "+p, 64))
		}
	})

	t.Run("a question without an answer serves the stored file and is asked once", func(t *testing.T) {
		e := e.at(t)
		for p, status := range map[string]int{"refused.bin": http.StatusForbidden, "broken.bin": http.StatusInternalServerError, "gone.bin": http.StatusNotFound} {
			e.stub.version(p, first, 1)
			served(t, "the first GET of "+p, e.get("gr-now", p), first)
			e.stub.set(filesHost, "/releases/"+p, answer{status: status, head: status})
			h, g := e.asked(p, func() {
				for range 10 {
					served(t, p, e.get("gr-now", p), first)
				}
			})
			if h != 1 || g != 0 {
				t.Errorf("%s: ten reads asked the upstream with %d HEADs and %d GETs, want one HEAD", p, h, g)
			}
		}
	})

	t.Run("an upstream that states nothing the stored file has too", func(t *testing.T) {
		e := e.at(t)
		e.stub.file("plain.bin", "application/octet-stream", first)
		served(t, "the first GET", e.get("gr-now", "plain.bin"), first)
		e.stub.file("plain.bin", "application/octet-stream", second)
		served(t, "a GET after the upstream changed the bytes, not their number", e.get("gr-now", "plain.bin"), first)
		e.stub.file("plain.bin", "application/octet-stream", second[:60])
		served(t, "a GET after the length changed", e.get("gr-now", "plain.bin"), second[:60])
	})

	t.Run("a caller who may not fill the remote is served the stored file and asks nothing", func(t *testing.T) {
		e := e.at(t)
		e.stub.version("rights.bin", first, 1)
		served(t, "the first GET", e.get("gr-fill", "rights.bin"), first)
		e.stub.version("rights.bin", second, 2)
		token := e.st.Token(reader, scope.Default())
		h, g := e.asked("rights.bin", func() {
			served(t, "the reader's GET", e.st.Do(e.r, http.MethodGet, "/files/"+project+"/gr-fill/rights.bin", token, nil), first)
		})
		if h+g != 0 {
			t.Errorf("the reader's GET asked the upstream %d times, want never", h+g)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE outcome = 'denied' AND path = 'rights.bin'`); n != 0 {
			t.Errorf("%d denials of a read that was served", n)
		}
		served(t, "a GET of who may fill it", e.get("gr-fill", "rights.bin"), second)
	})

	t.Run("Quader's own digest is the present file's", func(t *testing.T) {
		e := e.at(t)
		e.stub.version("own.bin", first, 1)
		served(t, "the first GET", e.get("gr-now", "own.bin"), first)
		if a := e.get("gr-now", "own.bin.sha256"); a.Status != http.StatusOK {
			t.Fatalf("the digest of the stored file: %d %s", a.Status, a.Body)
		}
		e.stub.version("own.bin", second, 2)
		if a := e.get("gr-now", "own.bin.sha256"); a.Status != http.StatusNotFound {
			t.Errorf("the digest of a file the upstream replaced: %d %q, want 404 until the new file is stored", a.Status, a.Body)
		}
		served(t, "the new file", e.get("gr-now", "own.bin"), second)
	})
}
