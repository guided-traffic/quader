package generic

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// chain builds the requests of a redirect chain as net/http leaves them on the last answer: each later request carries the answer that
// led to it.
func chain(t *testing.T, method string, urls ...string) *http.Request {
	t.Helper()
	var prev *http.Request
	for _, u := range urls {
		r, err := http.NewRequest(method, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		if prev != nil {
			r.Response = &http.Response{StatusCode: http.StatusFound, Request: prev}
		}
		prev = r
	}
	return prev
}

func answer(req *http.Request, body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK, Request: req, Body: io.NopCloser(strings.NewReader(body)),
		Header: http.Header{"Etag": {`"upstream"`}, "Last-Modified": {"Sat, 12 Dec 2026 09:00:00 GMT"}, "Content-Type": {"application/octet-stream"}},
	}
}

const releases = "https://github.com/acme/tool/releases/"

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// TestR_GENERIC_021_ARedirectWithinTheOriginNamesTheFile: a file's answer that came through a redirect to another path of the
// upstream's origin below the remote's URL is refused as a move, so that nothing is stored under the moving path; a redirect that leaves
// the remote's URL or the origin, an escaped segment and a path that is not clean name nothing. The question of a name answers the last
// path within the origin, or the path itself when it does not move, and holds the upstream's validators as lines of the name, not as the
// name's own (Q-GENERIC-42, Q-GENERIC-3800). Unit tier, under a millisecond, no I/O.
func TestR_GENERIC_021_ARedirectWithinTheOriginNamesTheFile(t *testing.T) {
	ra := remoteAdapter{}
	cases := []struct {
		name, path string
		urls       []string
		target     string // "" for no move
	}{
		{"no redirect", "latest/download/x.tgz", []string{releases + "latest/download/x.tgz"}, ""},
		{
			"within the origin, then an asset host", "latest/download/x.tgz",
			[]string{releases + "latest/download/x.tgz", releases + "download/v1.2/x.tgz", "https://release-assets.example/abc?sig=1"},
			"download/v1.2/x.tgz",
		},
		{
			"two hops within the origin", "latest/download/x.tgz",
			[]string{releases + "latest/download/x.tgz", releases + "download/next/x.tgz", releases + "download/v1.3/x.tgz"},
			"download/v1.3/x.tgz",
		},
		{
			"an escaped segment", "latest/download/a b.tgz",
			[]string{releases + "latest/download/a%20b.tgz", releases + "download/v1/a%20b.tgz"},
			"download/v1/a%20b.tgz",
		},
		{
			"outside the remote's URL", "latest/download/x.tgz",
			[]string{releases + "latest/download/x.tgz", "https://github.com/other/x.tgz"},
			"",
		},
		{
			"straight to another origin", "latest/download/x.tgz",
			[]string{releases + "latest/download/x.tgz", "https://objects.example/acme/tool/releases/download/v1/x.tgz"},
			"",
		},
		{
			"another port", "latest/download/x.tgz",
			[]string{releases + "latest/download/x.tgz", "https://github.com:8443/acme/tool/releases/download/v1/x.tgz"},
			"",
		},
		{
			"a path that is not clean", "latest/download/x.tgz",
			[]string{releases + "latest/download/x.tgz", releases + "download/%2e%2e/x.tgz"},
			"",
		},
		{"a folder", "latest/download/x.tgz", []string{releases + "latest/download/x.tgz", releases + "download/v1/"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := answer(chain(t, http.MethodGet, c.urls...), "bytes")
			defer func() { _ = got.Body.Close() }()
			err := ra.AcceptResponse(formats.Path{Path: c.path}, got)
			if moved := isMoved(err); moved != (c.target != "") || (err != nil && !moved) {
				t.Fatalf("GET: AcceptResponse = %v, want a move %v", err, c.target != "")
			}
			if c.target != "" && errs.KindOf(err) != errs.UpstreamFailed {
				t.Fatalf("GET: the move is %v, want an upstream failure", errs.KindOf(err))
			}
			resp := answer(chain(t, http.MethodHead, c.urls...), "")
			defer func() { _ = resp.Body.Close() }()
			if err := ra.AcceptResponse(formats.Path{Path: c.path}, resp); err != nil {
				t.Fatalf("HEAD: AcceptResponse = %v", err)
			}
			b, _ := io.ReadAll(resp.Body)
			want := c.target
			if want == "" {
				want = strings.ReplaceAll(c.path, " ", "%20")
			}
			want += "\nETag: \"upstream\"\nLast-Modified: Sat, 12 Dec 2026 09:00:00 GMT"
			if string(b) != want || resp.ContentLength != int64(len(want)) || resp.Header.Get("Content-Length") == "" {
				t.Fatalf("HEAD: the name is %q (%d), want %q", b, resp.ContentLength, want)
			}
			if resp.Header.Get("ETag") != "" || resp.Header.Get("Last-Modified") != "" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") {
				t.Fatalf("HEAD: the name keeps the upstream's validators or type: %v", resp.Header)
			}
		})
	}
}

// TestR_GENERIC_021_ANameIsAFileOfTheRepository: a stored name is held to a clean path of a file before it is stored, and only the
// name's variant is read. Unit tier, no I/O.
func TestR_GENERIC_021_ANameIsAFileOfTheRepository(t *testing.T) {
	ra := remoteAdapter{}
	prep := func(variant, doc string) error {
		_, err := ra.PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: "latest/x"}, variant, bytes.NewReader([]byte(doc)), int64(len(doc)))
		return err
	}
	if maxNameBytes != 3*repository.MaxPathBytes+1536 {
		t.Errorf("a name has at most %d bytes, a path %d", maxNameBytes, repository.MaxPathBytes)
	}
	for _, ok := range []string{"download/v1/x", "download/v1/a%20b", "download/v1/x\nETag: \"1\"\nContent-Length: 4"} {
		if err := prep(nameVariant, ok); err != nil {
			t.Errorf("name %q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "download/v1/", "../x", "a/%2e%2e/x", "a/x%00", "a/x\nanything", "a/x\nContent-Length: four", strings.Repeat("a/", 3*repository.MaxPathBytes/2) + "bc"} {
		if err := prep(nameVariant, bad); err == nil {
			t.Errorf("name %q was accepted", bad)
		}
	}
	if err := prep("", "anything, a file's bytes"); err != nil {
		t.Errorf("a file's fill was read as a name: %v", err)
	}
	// R-CUR-034: a name longer than a path, and a chain of names past maxNameHops, are Quader's bounds.
	if b, ok := errs.BoundOf(prep(nameVariant, strings.Repeat("a", maxNameBytes+1))); !ok || b.Limit != maxNameBytes || b.Value != maxNameBytes+1 {
		t.Errorf("a name of %d bytes: the bound %+v (%t)", maxNameBytes+1, b, ok)
	}
	if b, ok := errs.BoundOf(tooManyNames()); !ok || b.Limit != maxNameHops || b.Value != maxNameHops+1 {
		t.Errorf("a chain of names past %d: the bound %+v (%t)", maxNameHops, b, ok)
	}
	if !ra.NamesByRedirect(formats.Path{Path: "x"}, nameVariant) || ra.NamesByRedirect(formats.Path{Path: "x"}, "") {
		t.Error("NamesByRedirect does not name the variant of a name alone")
	}
	req, err := ra.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: mustURL(t, releases)}, formats.Path{Path: "latest/a b"}, nameVariant)
	if err != nil || req.Method != http.MethodHead || req.URL.EscapedPath() != "/acme/tool/releases/latest/a%20b" || req.URL.RawQuery != "" {
		t.Fatalf("the question of a name is %v %v (%v)", req.Method, req.URL, err)
	}
}

// movingRemote is an upstream whose path latest/x answers with a redirect to v1/x, as the engine reports it: the file's fetch is
// refused as a move, and the name's question answers the target. stored are the paths the cache holds.
type movingRemote struct {
	*formattest.MemRemote
	target string
	stored map[string]formats.Item
}

func (m *movingRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	if p.Path == "latest/x" {
		return movedAnswer()
	}
	return m.MemRemote.Artifact(ctx, rq, p, d, w)
}

func (m *movingRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if variant != nameVariant {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "only names")
	}
	if p.Path == "latest/x" {
		m.Docs[p.Path] = []byte(m.target)
	} else if _, ok := m.Artifacts[p.Path]; ok {
		m.Docs[p.Path] = []byte(p.Path)
	}
	return m.MemRemote.Metadata(ctx, rq, p, variant)
}

func (m *movingRemote) Cached(_ context.Context, _ *formats.Request, p formats.Path) (formats.Item, bool, error) {
	it, ok := m.stored[p.Path]
	return it, ok, nil
}

func newMoving() *movingRemote {
	return &movingRemote{
		MemRemote: &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{"v1/x": []byte("bytes of v1")}},
		target:    "v1/x", stored: map[string]formats.Item{},
	}
}

func serveOn(t *testing.T, up formats.RemoteFetcher, method, path string) (*formattest.Response, *formattest.Host) {
	t.Helper()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Remote, RemoteURL: releases, Remote: up})
	rq, err := h.NewRequest(context.Background(), method, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return h.ServeRequest(rq, false), h
}

// TestR_GENERIC_021_AMovingNameServesItsTarget: a GET of a path the upstream moves asks the name once its fetch is refused as a move
// and serves the target's file; a name whose fetch moves while its question does not is the upstream's error, not a loop. Unit tier, the
// kit's in-memory host, bytes of a dozen.
func TestR_GENERIC_021_AMovingNameServesItsTarget(t *testing.T) {
	up := newMoving()
	resp, _ := serveOn(t, up, http.MethodGet, "latest/x")
	if resp.Code != http.StatusOK || resp.Body.String() != "bytes of v1" {
		t.Fatalf("GET latest/x = %d %q", resp.Code, resp.Body.String())
	}
	if want := []string{"metadata latest/x", "artifact v1/x"}; !slices.Equal(up.Asked(), want) {
		t.Fatalf("the upstream was asked %v, want %v", up.Asked(), want)
	}

	up = newMoving()
	up.target = "latest/x"
	if resp, _ = serveOn(t, up, http.MethodGet, "latest/x"); resp.Code != http.StatusBadGateway {
		t.Fatalf("a name of itself whose fetch moves answered %d, want 502", resp.Code)
	}
}

// chainRemote is a remote that keeps the names n0 to n5, each of the next one's path, and none of their files.
type chainRemote struct{ *movingRemote }

func (chainRemote) EntryState(_ context.Context, _ *formats.Request, p formats.Path) (formats.EntryState, error) {
	return formats.EntryState{Stored: strings.HasPrefix(p.Path, "n")}, nil
}

func (r chainRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	r.Docs[p.Path] = []byte("n" + string(p.Path[1]+1))
	return r.MemRemote.Metadata(ctx, rq, p, variant)
}

// TestR_UI_299_ADownloadTheHandlerRefusesIsToldToTheHost: both refusals the handler gives itself after the upstream answered are told
// with the path the client asked for; a served file and a missing one are not. Unit tier, the kit's in-memory host, bytes of a dozen.
func TestR_UI_299_ADownloadTheHandlerRefusesIsToldToTheHost(t *testing.T) {
	moving, itself, chain := newMoving(), newMoving(), chainRemote{newMoving()}
	itself.target = "latest/x"
	for _, c := range []struct {
		what, path string
		up         formats.RemoteFetcher
		mem        *formattest.MemRemote
		code       int
		told       string
	}{
		{"a served file", "latest/x", moving, moving.MemRemote, http.StatusOK, ""},
		{"a missing file", "v9/x", moving, moving.MemRemote, http.StatusNotFound, ""},
		{"a file that moves while its name does not", "latest/x", itself, itself.MemRemote, http.StatusBadGateway, errs.CodeUpstreamMoved},
		{"a chain of names beyond the bound", "n0", chain, chain.MemRemote, http.StatusBadGateway, errs.CodeUpstreamError},
	} {
		if resp, _ := serveOn(t, c.up, http.MethodGet, c.path); resp.Code != c.code {
			t.Errorf("%s answered %d, want %d", c.what, resp.Code, c.code)
		}
		told := c.mem.RefusalsSeen()
		if c.told == "" {
			if len(told) != 0 {
				t.Errorf("%s: the host was told %+v", c.what, told)
			}
			continue
		}
		if len(told) != 1 || told[0].Path != c.path {
			t.Errorf("%s: the host was told %+v, want once of %s", c.what, told, c.path)
		} else if e, ok := errs.As(told[0].Err); !ok || e.Code != c.told {
			t.Errorf("%s: the host was told of %v", c.what, told[0].Err)
		}
	}
}

// TestR_GENERIC_025_QuadersDigestWhereTheUpstreamHasNoChecksumFile: a checksum file the upstream does not have is answered from the
// stored file's digest, as text with its own content address, on a HEAD without the body; with neither stored, the upstream's 404
// stands (Q-GENERIC-28). Unit tier, the kit's in-memory host.
func TestR_GENERIC_025_QuadersDigestWhereTheUpstreamHasNoChecksumFile(t *testing.T) {
	sum := sha256.Sum256([]byte("bytes of v1"))
	up := newMoving()
	up.stored["v1/x"] = formats.Item{Size: 11, Digests: formats.Digests{SHA256: sum[:]}}
	resp, _ := serveOn(t, up, http.MethodGet, "v1/x.sha256")
	want := hex.EncodeToString(sum[:])
	if resp.Code != http.StatusOK || !strings.HasPrefix(resp.Body.String(), want) || !strings.HasPrefix(resp.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("v1/x.sha256 = %d %q %v", resp.Code, resp.Body.String(), resp.Header())
	}
	body := sha256.Sum256(resp.Body.Bytes())
	if resp.Header().Get("ETag") != `"`+hex.EncodeToString(body[:])+`"` {
		t.Fatalf("the checksum file's ETag %q is not its content address", resp.Header().Get("ETag"))
	}
	if resp, _ = serveOn(t, up, http.MethodHead, "v1/x.sha256"); resp.Code != http.StatusOK || resp.Body.Len() != 0 {
		t.Fatalf("HEAD v1/x.sha256 = %d with %d bytes", resp.Code, resp.Body.Len())
	}
	if resp, _ = serveOn(t, newMoving(), http.MethodGet, "v1/x.sha256"); resp.Code != http.StatusNotFound {
		t.Fatalf("a checksum file of a file the remote does not hold answered %d, want 404", resp.Code)
	}
}
