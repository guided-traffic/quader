//go:build integration

package limits

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

// TestR_LIM_006_TheLeaderIsChargedWhatCameFromUpstreamAndEveryOtherCallerTheCachedBytes: three users ask for the same uncached tarball
// of a remote repository at once. The one whose request went upstream is charged its upstream request and the tarball as uncached
// bytes; the other two are charged the tarball as cached bytes and no upstream request, whether they waited for the flight or came
// after it. A range of an uncached tarball is charged the whole tarball as uncached bytes and the range
// as cached bytes (R-LIM-006). One replica, the counting npm upstream of test/npmstub, two tarballs of the corpus of about 1 KiB.
func TestR_LIM_006_TheLeaderIsChargedWhatCameFromUpstreamAndEveryOtherCallerTheCachedBytes(t *testing.T) {
	stub, err := npmstub.New(npmstub.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ss, err := npmstub.NewSelfSigned("localhost", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	run, err := stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := filepath.Join(t.TempDir(), "stub-ca.pem")
	if err := os.WriteFile(ca, ss.CAPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	const remote = "npm-remote"
	tokens := map[string]string{}
	e := newEnvWith(t, envOptions{valkey: true, env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(ca) + "]", `QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
	}, readable: []string{remote}, seed: func(st *testenv.Stack) {
		st.Repository(remote, "remote", "npm", fmt.Sprintf(`{"remote":{"url":%q,"outboundProxy":{"mode":"direct"},"cache":{"metadataTtlSeconds":3600}}}`, run.URL+"/"))
		var others []testenv.Person
		for _, name := range []string{"second", "third"} {
			p := st.User(name)
			others = append(others, p)
			tokens[p.ID] = st.Token(p, scope.Default())
		}
		st.Policy("other-readers", []string{"read"}, []string{remote}, others...)
	}})
	tokens[e.readerPrincipl] = e.reader
	// The package documents are fetched first, by the administrator: a tarball's miss then is the one exchange with the upstream,
	// and no reader leads the fetch of a document (whose bytes count as uncached too).
	var tarballs []string
	for _, p := range corpus.Default().Packages {
		if !strings.HasPrefix(p.Name, "@") && len(p.Versions) > 0 && len(tarballs) < 2 {
			doc := "/api/npm/" + testenv.DefaultProject + "/" + remote + "/" + p.Name
			if a := e.st.Do(e.r, "GET", doc, e.admin, nil); a.Status != 200 {
				t.Fatalf("the document of %s: %d %s", p.Name, a.Status, a.Body)
			}
			tarballs = append(tarballs, doc+"/-/"+corpus.TarballFile(p.Name, p.Versions[0].Version))
		}
	}
	type charged struct{ requests, cached, uncached, upstream int64 }
	of := func(subject string) charged {
		var c charged
		row := `SELECT COALESCE(sum(%s), 0) FROM usage_bucket WHERE granularity = '5m' AND subject_kind = 'user' AND subject_ref = $1`
		c.requests = e.st.Number(fmt.Sprintf(row, "requests"), subject)
		c.cached = e.st.Number(fmt.Sprintf(row, "cached_bytes"), subject)
		c.uncached = e.st.Number(fmt.Sprintf(row, "uncached_bytes"), subject)
		c.upstream = e.st.Number(fmt.Sprintf(row, "upstream_requests"), subject)
		return c
	}
	settled := func(what string, n int64) {
		t.Helper()
		testenv.WaitFor(t, what, 10*time.Second, func() bool {
			var sum int64
			for subject := range tokens {
				sum += of(subject).requests
			}
			return sum >= n
		})
	}

	var size int64
	t.Run("R-LIM-006 the leader of the fill is charged its upstream request and the uncached bytes, the others the cached bytes", func(t *testing.T) {
		e := e.at(t)
		var wg sync.WaitGroup
		var mu sync.Mutex
		for subject, tok := range tokens {
			wg.Go(func() {
				a := e.st.Do(e.r, "GET", tarballs[0], tok, nil)
				mu.Lock()
				defer mu.Unlock()
				if a.Status != 200 {
					t.Errorf("%s: %d %s", subject, a.Status, a.Body)
				}
				size = int64(len(a.Body))
			})
		}
		wg.Wait()
		settled("the three downloads in the usage store", 3)
		leaders := 0
		for subject := range tokens {
			switch c := of(subject); {
			case c.upstream > 0:
				leaders++
				// npm reads a tarball before it is served (the fill is held), so the leader's client, too, gets the stored item:
				// those bytes are cached bytes. A format whose fill streams to the leader would charge them once, as uncached.
				if c.upstream != 1 || c.uncached != size || c.cached != size {
					t.Errorf("the leader %s: %+v, want 1 upstream request, %d uncached bytes and the stored item's %d cached bytes", subject, c, size, size)
				}
			case c.cached != size || c.uncached != 0:
				t.Errorf("a follower %s: %+v, want %d cached bytes and nothing uncached", subject, c, size)
			}
		}
		if leaders != 1 || stub.Counts().Total() == 0 {
			t.Fatalf("%d callers were charged an upstream request, want 1", leaders)
		}
	})
	t.Run("R-LIM-006 a range of an uncached tarball is charged the whole tarball uncached and the range cached", func(t *testing.T) {
		e := e.at(t)
		before := of(e.readerPrincipl)
		a := e.st.Do(e.r, "GET", tarballs[1], e.reader, nil, "Range", "bytes=0-99")
		if a.Status != 206 || len(a.Body) != 100 {
			t.Fatalf("%d, %d bytes", a.Status, len(a.Body))
		}
		whole := e.st.Do(e.r, "HEAD", tarballs[1], e.reader, nil).Header.Get("Content-Length")
		total, _ := strconv.ParseInt(whole, 10, 64)
		testenv.WaitFor(t, "the range in the usage store", 10*time.Second, func() bool { return of(e.readerPrincipl).requests >= before.requests+2 })
		after := of(e.readerPrincipl)
		if total <= 100 || after.uncached-before.uncached != total || after.cached-before.cached != 100 {
			t.Fatalf("the range: %d uncached and %d cached bytes, want %d and 100", after.uncached-before.uncached, after.cached-before.cached, total)
		}
	})
}
