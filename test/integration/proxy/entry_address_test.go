//go:build integration

package proxy

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// twoAddresses is a remote repository that moves from the address old/ of a stub to its address new/.
type twoAddresses struct {
	*env
	up  *proxytest.Upstream
	a   *replica
	key string
}

func (m twoAddresses) before(mutate ...func(*repository.RemoteSettings)) proxy.Remote {
	m.t.Helper()
	return m.remote(m.key, m.up, append(mutate, func(s *repository.RemoteSettings) { s.URL = m.up.URL + "/old/" })...)
}

// move is the update of the address alone, as a new version of the configuration. It writes no invalidation: the address is what tells the
// documents apart.
func (m twoAddresses) move() proxy.Remote {
	m.t.Helper()
	m.exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,url}', to_jsonb($2::text)), config_version = config_version + 1
		WHERE key = $1`, m.key, m.up.URL+"/new/")
	return m.lookup(m.key)
}

// expire ends the period of the stored document at path.
func (m twoAddresses) expire(path string) {
	m.t.Helper()
	m.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 minute' WHERE path = $1", path)
}

// read asks the first replica for the document and holds the answer to the body want.
func (m twoAddresses) read(what string, rem proxy.Remote, path, want string, mutate ...func(*proxy.Request)) {
	m.t.Helper()
	if s := m.a.metadata(rem, path, mutate...); s.status != http.StatusOK || string(s.body) != want {
		m.t.Errorf("%s: %d %q (%s), want %q", what, s.status, s.body, s.cacheStatus(), want)
	}
}

// held sets a route at the first address that says it was asked and answers once it is let go.
func (m twoAddresses) held(path string, answer http.HandlerFunc) (asked, letGo chan struct{}) {
	asked, letGo = make(chan struct{}), make(chan struct{})
	m.up.Set("/old/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
		close(asked)
		<-letGo
		w.Header().Set("Content-Type", "application/json")
		answer(w, r)
	}})
	return asked, letGo
}

// answer is what the engine says of a document: its bytes and how current it is.
type answer struct {
	body     string
	currency proxy.Currency
	err      error
}

// ask reads the document as a caller who wants to know how current it is.
func (m twoAddresses) ask(rem proxy.Remote, path string) (out answer) {
	ctx := context.Background()
	d, currency, err := m.a.engine.EnsureCurrent(ctx, m.a.request(rem, path, proxy.Metadata), time.Time{})
	if out.currency, out.err = currency, err; err != nil || d == nil || d.Bytes == nil {
		return out
	}
	b, err := d.Bytes(ctx)
	out.body, out.err = string(b), err
	return out
}

func document(body string) proxytest.Route {
	return proxytest.Route{Body: []byte(body), Type: "application/json", ETag: `"` + body + `"`, Modified: time.Now().Add(-time.Hour)}
}

// TestR_REPO_027_ADocumentBelongsToTheAddressItWasAskedAt (Q-REPO-206370): a stored document is a stale copy under another address. It is
// asked for whole there, without a validator or a tail, and serves while that address cannot be asked. An answer of the address before
// counts for that one alone: a document, a 304 and a 404. Where two addresses answer at once, the document of the address the repository
// has now is stored, and a request that finds another address's gets it as a stale copy. Integration, area proxy, about 3 s: documents of a
// few bytes.
func TestR_REPO_027_ADocumentBelongsToTheAddressItWasAskedAt(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	a, b := e.newReplica("a", replicaOpts{}), e.newReplica("b", replicaOpts{})
	run := func(key string, f func(t *testing.T, m twoAddresses)) {
		t.Run(key, func(t *testing.T) { f(t, twoAddresses{env: e.at(t), up: up, a: a.at(t), key: key}) })
	}
	stored := func(t *testing.T, m twoAddresses, path, body string, mutate ...func(*proxy.Request)) proxy.Remote {
		t.Helper()
		rem := m.before()
		up.Set("/old/"+path, document(body))
		m.read("the fill", rem, path, body, mutate...)
		return rem
	}
	// unchanged answers every conditional request with 304 and every other one with the body.
	unchanged := func(body string) proxytest.Route {
		return proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("If-None-Match") != "" || r.Header.Get("If-Modified-Since") != "" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}}
	}

	// gone answers a 404 of the address the repository has now, and holds that the document is marked by it.
	gone := func(m twoAddresses, rem proxy.Remote, path string) {
		m.t.Helper()
		up.Set("/new/"+path, proxytest.Route{Status: http.StatusNotFound})
		m.read("a document the other address lacks", rem, path, "old")
		if stored, current, err := a.engine.PageState(context.Background(), rem, path, ""); err != nil || !stored || !current {
			m.t.Errorf("a document the other address lacks: stored %t, current %t (%v), want both: nothing newer is to be had", stored, current, err)
		}
	}

	for key, adapter := range map[string]func() *proxytest.Adapter{
		"whole":  func() *proxytest.Adapter { return &proxytest.Adapter{} },
		"append": func() *proxytest.Adapter { return &proxytest.Adapter{AppendOnly: true} },
		"keeps":  func() *proxytest.Adapter { return &proxytest.Adapter{Keep: true} },
	} {
		run(key, func(t *testing.T, m twoAddresses) {
			path := key + "/index"
			with := func(rq *proxy.Request) { rq.Adapter = adapter() }
			stored(t, m, path, "old", with)
			m.expire(path) // as the invalidation of the update does
			rem := m.move()
			up.Set("/new/"+path, unchanged("new"))
			m.read("the first read of the other address", rem, path, "new", with)
			m.read("the next one", rem, path, "new", with)
			for _, s := range up.Seen() {
				if s.Path == "/new/"+path && (s.Conditional || s.Header.Get("Range") != "") {
					t.Errorf("the other address was asked with %v, want neither a validator nor a range", s.Header)
				}
			}
			if n := up.Count("", "/new/"+path); n != 1 {
				t.Errorf("%d requests to the other address, want 1", n)
			}
		})
	}

	run("digest", func(t *testing.T, m twoAddresses) {
		const path = "digest/index"
		with := func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{HeadRevalidation: true} }
		stored(t, m, path, "same", with)
		m.expire(path)
		rem := m.move()
		same := document("same")
		same.Header = map[string]string{proxytest.DigestHeader: fmt.Sprintf("%x", sha256.Sum256([]byte("same")))}
		up.Set("/new/"+path, same)
		m.read("a document the other address names by the same digest", rem, path, "same", with)
		m.read("the next read", rem, path, "same", with)
		if h, g := up.Count(http.MethodHead, "/new/"+path), up.Count(http.MethodGet, "/new/"+path); h != 1 || g != 0 {
			t.Errorf("%d HEAD and %d GET to the other address, want 1 and 0", h, g)
		}
	})

	run("late", func(t *testing.T, m twoAddresses) {
		const path = "late/index"
		asked, letGo := m.held(path, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("old")) })
		before, old, first, waiter := m.before(), make(chan served, 1), make(chan served, 1), make(chan served, 1)
		go func() { old <- a.metadata(before, path) }()
		<-asked
		rem := m.move()
		// The other address fails its first request, which another replica's request waits for, once the late document is stored.
		reached, fail := make(chan struct{}), make(chan struct{})
		up.Set("/new/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, _ *http.Request) {
			up.Set("/new/"+path, document("new"))
			close(reached)
			<-fail
			w.WriteHeader(http.StatusBadGateway)
		}})
		go func() { first <- a.metadata(rem, path) }()
		<-reached
		go func() { waiter <- b.metadata(rem, path) }()
		time.Sleep(200 * time.Millisecond) // the waiter's look at the entry; one that looks later finds the late document
		close(letGo)
		if s := <-old; s.status != http.StatusOK || string(s.body) != "old" {
			t.Errorf("the request of the address before: %d %q", s.status, s.body)
		}
		close(fail)
		<-first
		if s := <-waiter; s.status != http.StatusOK || string(s.body) != "new" {
			t.Errorf("the request that waited: %d %q, want the document of its address", s.status, s.body)
		}
		m.read("the next read", rem, path, "new")
	})

	run("late-document", func(t *testing.T, m twoAddresses) {
		const path = "late-document/index"
		asked, letGo := m.held(path, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("old")) })
		before, old := m.before(), make(chan served, 1)
		go func() { old <- a.metadata(before, path) }()
		<-asked
		rem := m.move()
		close(letGo)
		<-old
		up.Set("/new/"+path, document("new"))
		m.read("the read after a late document", rem, path, "new")
	})

	run("late-304", func(t *testing.T, m twoAddresses) {
		const path = "late-304/index"
		before := stored(t, m, path, "old")
		m.expire(path)
		asked, letGo := m.held(path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotModified) })
		old := make(chan served, 1)
		go func() { old <- a.metadata(before, path) }()
		<-asked
		rem := m.move()
		close(letGo)
		<-old
		up.Set("/new/"+path, document("new"))
		m.read("the read after a late 304", rem, path, "new")
	})

	run("late-304-replaced", func(t *testing.T, m twoAddresses) {
		const path = "late-304-replaced/index"
		before := stored(t, m, path, "old")
		m.expire(path)
		asked, letGo := m.held(path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotModified) })
		old := make(chan answer, 1)
		go func() { old <- m.ask(before, path) }()
		<-asked
		rem := m.move()
		up.Set("/new/"+path, document("new"))
		m.read("the document of the other address", rem, path, "new")
		m.expire(path)
		close(letGo)
		if s := <-old; s.err != nil || s.body != "new" || s.currency != proxy.Unknown {
			t.Errorf("the request whose 304 met another document: %+v, want that document as a stale copy", s)
		}
		if n := m.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1 AND expires_at > now()", path); n != 0 {
			t.Error("the 304 of the address before renewed the document of the other one")
		}
	})

	run("late-404", func(t *testing.T, m twoAddresses) {
		path, file := proxytest.Doc("late-404"), proxytest.File("late-404", "f-1.tgz")
		before := stored(t, m, path, "old")
		m.expire(path)
		asked, letGo := m.held(path, http.NotFound)
		old := make(chan served, 1)
		go func() { old <- a.metadata(before, path) }()
		<-asked
		rem := m.move()
		up.Set("/new/"+path, document("new"))
		m.read("the document of the other address", rem, path, "new")
		close(letGo)
		<-old
		if n := m.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1 AND upstream_gone_at IS NOT NULL", path); n != 0 {
			t.Error("the 404 of the address before marked the document of the other one")
		}
		up.Set("/new/"+file, proxytest.Route{Body: []byte("file"), Type: "application/octet-stream"})
		if s := a.artifact(rem, file); s.status != http.StatusOK {
			t.Errorf("a file of the package: %d, want it from the other address", s.status)
		}
	})

	// The two addresses answer at once, the former one last: its request gets what is stored as a stale copy, and the document of the
	// address the repository has now stays.
	run("late-fetched", func(t *testing.T, m twoAddresses) {
		const path = "late-fetched/index"
		asked, letGo := m.held(path, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("old")) })
		before, old := m.before(), make(chan answer, 1)
		go func() { old <- m.ask(before, path) }()
		<-asked
		rem := m.move()
		up.Set("/new/"+path, document("new"))
		m.read("the document of the other address", rem, path, "new")
		close(letGo)
		if s := <-old; s.err != nil || s.body != "new" || s.currency != proxy.Unknown {
			t.Errorf("the request of the address before: %+v, want the stored document as a stale copy", s)
		}
		m.read("the next read", rem, path, "new")
		if n := up.Count("", "/new/"+path); n != 1 {
			t.Errorf("%d requests to the other address, want 1: its document stands", n)
		}
	})

	// The other address answers first and its body arrives last, after the former address's document was stored.
	run("late-replaced", func(t *testing.T, m twoAddresses) {
		const path = "late-replaced/index"
		asked, letGo := m.held(path, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("old")) })
		before, old, now := m.before(), make(chan answer, 1), make(chan answer, 1)
		go func() { old <- m.ask(before, path) }()
		<-asked
		rem := m.move()
		begun, body := make(chan struct{}), make(chan struct{})
		up.Set("/new/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = http.NewResponseController(w).Flush()
			close(begun)
			<-body
			_, _ = w.Write([]byte("new"))
		}})
		go func() { now <- m.ask(rem, path) }()
		<-begun
		time.Sleep(200 * time.Millisecond) // the head reaches the engine, which dates the answer by it
		close(letGo)
		<-old
		close(body)
		if s := <-now; s.err != nil || s.body != "new" || s.currency != proxy.Revalidated {
			t.Errorf("the request of the other address: %+v, want its own document", s)
		}
		m.read("the next read", rem, path, "new")
		if n := up.Count("", "/new/"+path); n != 1 {
			t.Errorf("%d requests to the other address, want 1: its document stands", n)
		}
	})

	// The mark of the address the repository has now stands, whatever the former one answers late.
	for key, late := range map[string]int{"gone": http.StatusNotModified, "gone-twice": http.StatusNotFound} {
		run(key, func(t *testing.T, m twoAddresses) {
			path := key + "/index"
			before := stored(t, m, path, "old")
			m.expire(path)
			asked, letGo := m.held(path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(late) })
			old := make(chan served, 1)
			go func() { old <- a.metadata(before, path) }()
			<-asked
			rem := m.move()
			gone(m, rem, path)
			close(letGo)
			<-old
			if _, current, err := a.engine.PageState(context.Background(), rem, path, ""); err != nil || !current {
				t.Errorf("after a late %d of the address before: current %t (%v), want the mark of the other address to stand", late, current, err)
			}
			events := slices.DeleteFunc(a.rec.ofType(audit.EventProxyUpstreamGone), func(ev audit.Event) bool { return ev.Path != path })
			if len(events) != 1 {
				t.Errorf("%d proxy.upstream_gone events, want the one of the other address", len(events))
			}
		})
	}

	// The former address deleted the document: that says nothing of the other one, whose failure is bounded as any (cache.maxStaleSeconds)
	// and is the answer for a file of the package too.
	run("gone-before", func(t *testing.T, m twoAddresses) {
		path, file := proxytest.Doc("gone-before"), proxytest.File("gone-before", "f-1.tgz")
		before := stored(t, m, path, "old")
		m.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour' WHERE path = $1", path)
		up.Set("/old/"+path, proxytest.Route{Status: http.StatusNotFound})
		m.read("a document the address before deleted", before, path, "old")
		if s := a.artifact(before, file); s.status != http.StatusNotFound {
			t.Errorf("a file of the package at the address that deleted it: %d, want 404", s.status)
		}
		rem := m.move()
		rem.Settings.Cache.MaxStaleSeconds = 60
		up.Set("/new/"+path, proxytest.Route{Status: http.StatusServiceUnavailable})
		up.Set("/new/"+file, proxytest.Route{Status: http.StatusServiceUnavailable})
		if s := a.metadata(rem, path); s.status == http.StatusOK {
			t.Errorf("past the longest age of a stale copy: %d %q", s.status, s.body)
		}
		if s := a.artifact(rem, file); s.status < 500 {
			t.Errorf("a file of the package while the other address fails: %d, want that failure", s.status)
		}
	})

	run("down", func(t *testing.T, m twoAddresses) {
		const path = "down/index"
		stored(t, m, path, "old")
		m.exec("UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour' WHERE path = $1", path)
		rem := m.move()
		up.Set("/new/"+path, proxytest.Route{Status: http.StatusServiceUnavailable})
		m.read("while the other address is down", rem, path, "old")
		bounded := rem
		bounded.Settings.Cache.MaxStaleSeconds = 60
		if s := b.metadata(bounded, path); s.status == http.StatusOK {
			t.Errorf("past the longest age of a stale copy: %d %q", s.status, s.body)
		}
	})

	run("account", func(t *testing.T, m twoAddresses) {
		const path = "account/index"
		stored(t, m, path, "old")
		m.expire(path)
		m.exec("UPDATE repositories SET config_version = config_version + 1 WHERE key = $1", m.key)
		m.read("with another version of the configuration", m.lookup(m.key), path, "old")
		if n := up.Conditional("/old/" + path); n != 1 {
			t.Errorf("%d conditional requests, want 1: the address is the same", n)
		}
	})
}

// TestR_REPO_043_ARecordedAddressBelongsToTheAddressOfItsDocument (Q-REPO-206370): under another address of the repository a file that only
// a document names is asked for where that address's document says, which is read first, and where that cannot be read the answer is the
// upstream's failure and not a missing file. Any other file is asked for at the address the format derives. Integration, area proxy, about
// 0.5 s: documents and files of a few bytes.
func TestR_REPO_043_ARecordedAddressBelongsToTheAddressOfItsDocument(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	a := e.newReplica("a", replicaOpts{})
	ctx := context.Background()
	for name, c := range map[string]struct {
		named, down bool
	}{"named": {named: true}, "named-down": {named: true, down: true}, "derived": {}} {
		t.Run(name, func(t *testing.T) {
			m := twoAddresses{env: e.at(t), up: up, a: a.at(t), key: name}
			doc, file := proxytest.Doc(name), proxytest.File(name, "f-1.whl")
			by := func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{ByDocument: c.named} }
			names := func(at, where string) {
				up.Set("/"+at+"/"+doc, document("{}\nmap "+file+" "+up.URL+"/"+at+where+"\n"))
			}
			names("old", "/files/1")
			up.Set("/old/files/1", proxytest.Route{Body: []byte("old file"), Type: "application/octet-stream"})
			if _, err := a.engine.Metadata(ctx, a.request(m.before(), doc, proxy.Metadata, by)); err != nil {
				t.Fatal(err)
			}
			rem := m.move()
			names("new", "/files/2")
			up.Set("/new/files/2", proxytest.Route{Body: []byte("new file"), Type: "application/octet-stream"})
			up.Set("/new/"+file, proxytest.Route{Body: []byte("derived file"), Type: "application/octet-stream"})
			want := "new file"
			switch {
			case c.down:
				up.Set("/new/"+doc, proxytest.Route{Status: http.StatusServiceUnavailable})
				if s := a.artifact(rem, file, by); s.status < 500 {
					t.Errorf("the file while the document cannot be read: %d, want a failure of the upstream", s.status)
				}
				return
			case !c.named:
				want = "derived file"
			}
			if s := a.artifact(rem, file, by); s.status != http.StatusOK || string(s.body) != want {
				t.Errorf("the file: %d %q, want %q", s.status, s.body, want)
			}
			if n := up.Count("", "/old/files/1"); n != 0 {
				t.Errorf("the address the document before named was asked %d times", n)
			}
		})
	}
}

// mayNotAsk holds that a pass-through query whose request is built from the discovery document disc, a stale copy of another address,
// answers as any query of a repository that may not contact its upstream, and that the upstream's failure is the answer of one that may.
func mayNotAsk(t *testing.T, a *replica, rem proxy.Remote, disc string, by func(*proxy.Request)) {
	t.Helper()
	offline := rem
	offline.Settings.Availability.Mode = repository.AvailabilityOffline
	for name, c := range map[string]struct {
		rem      proxy.Remote
		mode     proxy.Mode
		populate proxy.Populate
		may      bool
	}{
		"the cache view":              {rem: rem, mode: proxy.CacheView, populate: proxytest.Allowed()},
		"an offline repository":       {rem: offline, populate: proxytest.Allowed()},
		"a caller who may not fill":   {rem: rem, populate: proxytest.Refused()},
		"a caller who may contact it": {rem: rem, populate: proxytest.Allowed(), may: true},
	} {
		_, err := a.query(c.rem, "search", nil, time.Minute, func(rq *proxy.QueryRequest) {
			rq.Mode, rq.Populate = c.mode, c.populate
			rq.Build = func(ctx context.Context, _ proxy.UpstreamBase) (*http.Request, error) {
				d, err := a.engine.Metadata(ctx, a.request(c.rem, disc, proxy.Metadata, by, func(rq *proxy.Request) { rq.Mode, rq.Populate = c.mode, c.populate }))
				if err != nil {
					return nil, err
				}
				if err := proxy.DiscoveryRefused(rem.Repo.Name.String(), d); err != nil {
					return nil, err
				}
				return nil, errors.New("the former document names an address")
			}
		})
		if c.may && codeOf(err) != errs.CodeUpstreamError || !c.may && !errors.Is(err, proxy.ErrOffline) {
			t.Errorf("a query of %s: %v", name, err)
		}
	}
}

// TestR_REPO_043_ADiscoveryDocumentBelongsToTheAddressItWasAskedAt (Q-REPO-206370): under another address of the repository a stored
// discovery document names no address. Where the document cannot be read there, or is missing, what is not stored fails as the upstream's
// failure, the shadowing check is undetermined, nothing is asked where the former document points, and what is stored is served; a query of
// a repository that may not contact its upstream is answered as such. Where it can be read, the first request goes where it points. Integration, area proxy, about 0.5 s: documents of a few bytes.
func TestR_REPO_043_ADiscoveryDocumentBelongsToTheAddressItWasAskedAt(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	a := e.newReplica("a", replicaOpts{})
	ctx := context.Background()
	for name, c := range map[string]struct{ status int }{
		"discovery-healthy": {}, "discovery-failing": {http.StatusServiceUnavailable}, "discovery-missing": {http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			m := twoAddresses{env: e.at(t), up: up, a: a.at(t), key: name}
			disc, doc, next := name+"/disc", proxytest.Doc(name), proxytest.Doc(name+"-next")
			adapter := &proxytest.Adapter{Discovery: disc}
			by := func(rq *proxy.Request) { rq.Adapter = adapter }
			up.Set("/old/"+disc, document("base a/"))
			up.Set("/old/a/"+doc, document("old"))
			m.read("the fill", m.before(), doc, "old", by)
			m.expire(disc)
			m.expire(doc)
			rem := m.move()
			if c.status == 0 {
				up.Set("/new/"+disc, document("base b/"))
				up.Set("/new/b/"+next, document("next"))
				up.Set("/new/b/"+doc, document("new"))
				m.read("the first request at the other address", rem, next, "next", by)
				m.read("a stored document", rem, doc, "new", by)
				if p, err := a.engine.Probe(ctx, rem, next, adapter); err != nil || p.Outcome != proxy.Served {
					t.Errorf("the probe: %+v, %v; want served", p, err)
				}
				return
			}
			up.Set("/new/"+disc, proxytest.Route{Status: c.status})
			up.Set("/new/a/"+next, document("where the former document points"))
			if s := a.metadata(rem, next, by); s.status != http.StatusBadGateway {
				t.Errorf("a document that is not stored: %d %q, want 502", s.status, s.body)
			}
			if n := m.number("SELECT count(*) FROM remote_cache_entries WHERE path = $1", next); n != 0 {
				t.Error("the document was stored")
			}
			if p, err := a.engine.Probe(ctx, rem, proxytest.Doc(name+"-absent"), adapter); err != nil || p.Outcome != proxy.Undetermined {
				t.Errorf("the probe: %+v, %v; want undetermined", p, err)
			}
			m.read("a stored document", rem, doc, "old", by)
			if c.status == http.StatusServiceUnavailable {
				mayNotAsk(t, a, rem, disc, by)
			}
			for _, s := range up.Seen() {
				if strings.HasPrefix(s.Path, "/new/a/") {
					t.Errorf("%s was asked, which only the former document names", s.Path)
				}
			}
		})
	}
}
