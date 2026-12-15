package npm

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

const externalRegistry = "https://quader.example.com/api/npm/acme/npm-all/"

// TestR_NPM_034_TheRewriteTakesOnlyTheFilesANamedRemoteFetchesAsWritten covers the rule of the rewrite (Q-NPM-113): a tarball URL a
// named remote fetches byte for byte becomes the virtual repository's external route, the longest upstream path winning; anything
// else stays.
func TestR_NPM_034_TheRewriteTakesOnlyTheFilesANamedRemoteFetchesAsWritten(t *testing.T) {
	remotes := []externalRemote{
		{Key: "ext-tarballs", Upstream: mustURL(t, "https://downloads.example.org/")},
		{Key: "ext-releases", Upstream: mustURL(t, "https://downloads.example.org/releases")},
		{Key: "ext-plain", Upstream: mustURL(t, "http://plain.example.org:8080/pkgs/")},
	}
	cases := []struct {
		spec, want string
	}{
		{"https://downloads.example.org/widget-1.0.0.tgz", externalRegistry + "-/external/ext-tarballs/widget-1.0.0.tgz"},
		{"https://DOWNLOADS.example.org:443/a/b/widget.tgz", externalRegistry + "-/external/ext-tarballs/a/b/widget.tgz"},
		// The longest upstream path serves.
		{"https://downloads.example.org/releases/v1/widget.tgz", externalRegistry + "-/external/ext-releases/v1/widget.tgz"},
		// A path that only shares a prefix of a segment is not below the upstream's folder.
		{"https://downloads.example.org/releasesX/widget.tgz", externalRegistry + "-/external/ext-tarballs/releasesX/widget.tgz"},
		{"http://plain.example.org:8080/pkgs/w%20x-1.0.0.tgz", externalRegistry + "-/external/ext-plain/w%20x-1.0.0.tgz"},
		// What stays: another host, another scheme, another port, a query, a fragment, user information, the folder itself, a
		// path the remote would fetch differently, a dot segment, a git URL and a registry range.
		{"https://other.example.org/widget-1.0.0.tgz", ""},
		{"http://downloads.example.org/widget-1.0.0.tgz", ""},
		{"http://plain.example.org/pkgs/w-1.0.0.tgz", ""},
		{"https://downloads.example.org/widget.tgz?sig=1", ""},
		{"https://downloads.example.org/widget.tgz#sha1", ""},
		{"https://u:p@downloads.example.org/widget.tgz", ""},
		{"https://downloads.example.org/", ""},
		{"https://downloads.example.org/a%2Fb.tgz", ""},
		{"https://downloads.example.org/a/../b.tgz", ""},
		{"git+https://downloads.example.org/widget.git", ""},
		{"^1.2.0", ""},
	}
	for _, c := range cases {
		got, ok := externalURL(c.spec, externalRegistry, remotes)
		if c.want == "" {
			if ok {
				t.Errorf("%s: rewritten to %s, want it unchanged", c.spec, got)
			}
			continue
		}
		if !ok || got != c.want {
			t.Errorf("%s: got %q (%t), want %q", c.spec, got, ok, c.want)
		}
	}
}

// TestR_NPM_034_TheRewriteCoversTheInstalledMembersOfEveryVersion: dependencies, optionalDependencies and peerDependencies are
// rewritten in every version entry; devDependencies and every other member pass unchanged.
func TestR_NPM_034_TheRewriteCoversTheInstalledMembersOfEveryVersion(t *testing.T) {
	const tgz = "https://downloads.example.org/widget-1.0.0.tgz"
	doc := `{"name":"app","versions":{` +
		`"1.0.0":{"name":"app","version":"1.0.0","dependencies":{"widget":"` + tgz + `","lodash":"^4"},` +
		`"optionalDependencies":{"o":"` + tgz + `"},"peerDependencies":{"p":"` + tgz + `"},"devDependencies":{"d":"` + tgz + `"},"homepage":"` + tgz + `"},` +
		`"2.0.0":{"name":"app","version":"2.0.0","dependencies":{"other":"https://other.example.org/x.tgz"}}}}`
	p, err := remote.Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	before := string(p.Versions["2.0.0"])
	rewriteExternal(p, externalRegistry, []externalRemote{{Key: "ext-tarballs", Upstream: mustURL(t, "https://downloads.example.org/")}})
	var v struct {
		Dependencies, OptionalDependencies, PeerDependencies, DevDependencies map[string]string
		Homepage                                                              string
	}
	if err := json.Unmarshal(p.Versions["1.0.0"], &v); err != nil {
		t.Fatal(err)
	}
	want := externalRegistry + "-/external/ext-tarballs/widget-1.0.0.tgz"
	if v.Dependencies["widget"] != want || v.OptionalDependencies["o"] != want || v.PeerDependencies["p"] != want {
		t.Errorf("installed members: %+v", v)
	}
	if v.Dependencies["lodash"] != "^4" || v.DevDependencies["d"] != tgz || v.Homepage != tgz {
		t.Errorf("members that stay: %+v", v)
	}
	if string(p.Versions["2.0.0"]) != before {
		t.Errorf("an entry with nothing to rewrite changed: %s", p.Versions["2.0.0"])
	}
}

// fakeHandover is the host's hand-over over a fixed set of remotes it serves, by key and upstream URL; it records what it serves.
type fakeHandover struct {
	remotes map[string]string
	served  []string
}

func (h *fakeHandover) Remote(_ context.Context, _ *formats.Request, key string) (*url.URL, error) {
	if u, ok := h.remotes[key]; ok {
		return url.Parse(u)
	}
	return nil, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "none")
}

func (h *fakeHandover) ServeFile(w http.ResponseWriter, _ *formats.Request, key, rest string) error {
	h.served = append(h.served, key+"/"+rest)
	w.WriteHeader(http.StatusOK)
	return nil
}

func builtRepo(t *testing.T, key string, class repository.Class, format, config string) repository.Repository {
	t.Helper()
	r, err := repository.Build(int64(len(key)), 1, qname.Repo{Project: "acme", Key: key}, class, format, []byte(config), nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestR_NPM_034_TheAllowListKeepsTheRemotesTheHostServes covers Q-NPM-112: the setting is read against the repositories as they are,
// a key the host's hand-over does not serve (no generic remote, gone) contributes nothing, the external route answers 404 for it, and
// the fingerprint follows the list and the upstream URLs. Which repositories the hand-over serves is the dispatcher's test.
func TestR_NPM_034_TheAllowListKeepsTheRemotesTheHostServes(t *testing.T) {
	ho := &fakeHandover{remotes: map[string]string{"ext-tarballs": "https://downloads.example.org/"}}
	virtual := func(list ...string) *formats.Request {
		cfg, _ := json.Marshal(map[string]any{"npm": map[string]any{"externalDependencies": list}})
		r := builtRepo(t, "npm-all", repository.Virtual, "npm", string(cfg))
		h := formattest.NewHost(New(), formattest.HostOptions{Data: newRepo(t).st, Files: ho})
		return &formats.Request{Request: &http.Request{Method: http.MethodGet}, Repo: &r, Host: h}
	}
	rq := virtual("missing", "npm-remote", "generic-loc", "ext-tarballs")
	got, err := New().externalRemotes(context.Background(), rq)
	if err != nil || len(got) != 1 || got[0].Key != "ext-tarballs" {
		t.Fatalf("remotes: %+v, %v", got, err)
	}
	fp := externalFingerprint(got)
	if fp == "" || externalFingerprint(nil) != "" {
		t.Fatalf("fingerprint %q", fp)
	}
	moved := []externalRemote{{Key: "ext-tarballs", Upstream: mustURL(t, "https://mirror.example.org/")}}
	if externalFingerprint(moved) == fp {
		t.Error("the fingerprint does not follow the upstream URL")
	}

	for _, c := range []struct {
		key  string
		want int
	}{{"ext-tarballs", http.StatusOK}, {"npm-remote", http.StatusNotFound}, {"missing", http.StatusNotFound}} {
		rq.Params = formats.Params{"remote": c.key, "path": "widget-1.0.0.tgz"}
		rec := &statusRecorder{header: http.Header{}}
		err := New().handleExternal(context.Background(), rq, rec)
		status := rec.status
		if err != nil {
			status = errs.Wrap(err, "").Status()
		}
		if status != c.want {
			t.Errorf("%s: status %d, want %d", c.key, status, c.want)
		}
	}
	if len(ho.served) != 1 || ho.served[0] != "ext-tarballs/widget-1.0.0.tgz" {
		t.Errorf("served %v", ho.served)
	}
	// A local repository has no external route.
	loc := builtRepo(t, "npm-local", repository.Local, "npm", `{}`)
	rq.Repo = &loc
	rq.Params = formats.Params{"remote": "ext-tarballs", "path": "widget-1.0.0.tgz"}
	if err := New().handleExternal(context.Background(), rq, &statusRecorder{header: http.Header{}}); errs.KindOf(err) != errs.NotFound {
		t.Errorf("local repository: %v", err)
	}
}

// TestR_NPM_034_AKeyWhoseRemoteWentAwayIsLoggedOnce covers Q-NPM-122: a key whose remote the host no longer serves (deleted after the
// write that the repository service checked) is skipped, so the document still serves with the other remotes, and is logged once per
// process and key at warning level; a read that finds it served again forgets it, so a second loss is logged again. Unit tier,
// microseconds, a few bytes of configuration.
func TestR_NPM_034_AKeyWhoseRemoteWentAwayIsLoggedOnce(t *testing.T) {
	ho := &fakeHandover{remotes: map[string]string{"ext-tarballs": "https://downloads.example.org/"}}
	cfg, _ := json.Marshal(map[string]any{"npm": map[string]any{"externalDependencies": []string{"ext-tarballs", "ext-gone"}}})
	r := builtRepo(t, "npm-all", repository.Virtual, "npm", string(cfg))
	var logged bytes.Buffer
	rq := &formats.Request{
		Request: &http.Request{Method: http.MethodGet}, Repo: &r,
		Host: formattest.NewHost(New(), formattest.HostOptions{Data: newRepo(t).st, Files: ho}),
		Log:  slog.New(slog.NewJSONHandler(&logged, &slog.HandlerOptions{Level: slog.LevelWarn})),
	}
	f := New()
	read := func(lines int) {
		t.Helper()
		got, err := f.externalRemotes(context.Background(), rq)
		if err != nil || len(got) != 1 || got[0].Key != "ext-tarballs" {
			t.Fatalf("remotes: %+v, %v", got, err)
		}
		if n := strings.Count(logged.String(), "\n"); n != lines {
			t.Fatalf("%d log lines, want %d: %s", n, lines, logged.String())
		}
	}
	read(1)
	read(1)
	var line struct{ Level, Component, Repo, Remote string }
	if err := json.Unmarshal([]byte(strings.SplitN(logged.String(), "\n", 2)[0]), &line); err != nil {
		t.Fatal(err)
	}
	if line.Level != "WARN" || line.Component != "npm-external" || line.Repo != "acme/npm-all" || line.Remote != "ext-gone" {
		t.Errorf("the log line: %+v", line)
	}

	ho.remotes["ext-gone"] = "https://other.example.org/"
	if got, err := f.externalRemotes(context.Background(), rq); err != nil || len(got) != 2 {
		t.Fatalf("remotes with the key served again: %+v, %v", got, err)
	}
	delete(ho.remotes, "ext-gone")
	read(2)
}

type statusRecorder struct {
	header http.Header
	status int
}

func (r *statusRecorder) Header() http.Header         { return r.header }
func (r *statusRecorder) Write(b []byte) (int, error) { return len(b), nil }
func (r *statusRecorder) WriteHeader(code int)        { r.status = code }

// TestR_NPM_034_TheExternalRouteMatchesAKeyAndAPath pins the route's match: a key and at least one path segment, kept escaped.
func TestR_NPM_034_TheExternalRouteMatchesAKeyAndAPath(t *testing.T) {
	p, ok := matchExternal("-/external/ext-tarballs/a/w%20x.tgz")
	if !ok || p["remote"] != "ext-tarballs" || p["path"] != "a/w%20x.tgz" {
		t.Fatalf("match: %v %t", p, ok)
	}
	for _, s := range []string{"-/external/ext-tarballs", "-/external/ext-tarballs/", "-/external//x.tgz", "-/external/a%2Fb/x.tgz", "-/externals/a/x"} {
		if _, ok := matchExternal(s); ok {
			t.Errorf("%s matched", s)
		}
	}
	if _, ok := deferredBut(matchExternal)("-/external/ext-tarballs/x.tgz"); ok {
		t.Error("the deferred GET route still matches the external route")
	}
}
