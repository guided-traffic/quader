package huggingface

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The former names of the cases: the current ones are the fixture's testModel and testDataset.
const (
	formerModel   = "tiny-legacy"
	formerDataset = datasetPrefix + "old/tickets"
)

// redirected is the request of an answer the upstream gave after redirects through the paths, the first one the remote's own; a path that
// begins with https:// is another origin's.
func redirected(paths ...string) *http.Request {
	var last *http.Request
	for _, p := range paths {
		if !strings.HasPrefix(p, "https://") {
			p = hubURL + strings.TrimPrefix(p, "/")
		}
		u, err := url.Parse(p)
		if err != nil {
			panic(err)
		}
		r := &http.Request{URL: u}
		if last != nil {
			r.Response = &http.Response{Request: last}
		}
		last = r
	}
	return last
}

// TestR_HF_002_WhichRedirectOfTheUpstreamMovesAName: a redirect to the same route under another ID moves the name, on every kind of
// document and on a file, whatever hops come after it; a hop to api/resolve-cache, to the CDN or to another origin moves none, and an ID
// that is no name of a model is 502. The question of a name becomes the current ID, the asked one where nothing moved, without a
// validator. Unit tier, microseconds, no data.
func TestR_HF_002_WhichRedirectOfTheUpstreamMovesAName(t *testing.T) {
	const c = refusedCommit
	cdn := "https://cdn.example/blob?sig=x"
	cache := "/api/resolve-cache/models/acme/tiny/" + c + "/a%20b.json"
	for _, tc := range []struct {
		name, path string
		chain      []string
		want       string // the current package name, "" for no move
		broken     bool
	}{
		{"no redirect", InfoPath(formerModel), []string{"/api/models/tiny-legacy"}, "", false},
		{"the info", InfoPath(formerModel), []string{"/api/models/tiny-legacy", "/api/models/acme/tiny"}, testModel, false},
		{"another case", InfoPath("ACME/Tiny"), []string{"/api/models/ACME/Tiny", "/api/models/acme/tiny"}, testModel, false},
		{"moved twice", InfoPath(formerModel), []string{"/api/models/tiny-legacy", "/api/models/mid/tiny", "/api/models/acme/tiny"}, testModel, false},
		{"back to the asked name", InfoPath(testModel), []string{"/api/models/acme/tiny", "/api/models/mid/tiny", "/api/models/acme/tiny"}, "", false},
		{"a revision", RevisionInfoPath(formerDataset, "refs/pr/1"), []string{"/api/datasets/old/tickets/revision/refs%2Fpr%2F1", "/" + InfoPath(testDataset) + "/revision/refs%2Fpr%2F1"}, testDataset, false},
		{"a listing", ListingPath(formerDataset, c), []string{"/api/datasets/old/tickets/tree/" + c + "?recursive=true", "/" + InfoPath(testDataset) + "/tree/" + c + "?recursive=true"}, testDataset, false},
		{"the refs", RefsPath(formerModel), []string{"/api/models/tiny-legacy/refs", "/api/models/acme/tiny/refs"}, testModel, false},
		{"a file, then the CDN", FilePath(formerModel, c, "a b.json"), []string{"/tiny-legacy/resolve/" + c + "/a%20b.json", "/acme/tiny/resolve/" + c + "/a%20b.json", cdn}, testModel, false},
		{"a file, then the cache", FilePath(formerModel, c, "a b.json"), []string{"/tiny-legacy/resolve/" + c + "/a%20b.json", "/acme/tiny/resolve/" + c + "/a%20b.json", cache}, testModel, false},
		{"the cache alone", FilePath(testModel, c, "a b.json"), []string{"/acme/tiny/resolve/" + c + "/a%20b.json", cache}, "", false},
		{"the CDN alone", FilePath(testModel, c, "a b.json"), []string{"/acme/tiny/resolve/" + c + "/a%20b.json", cdn}, "", false},
		{"another origin", InfoPath(formerModel), []string{"/api/models/tiny-legacy", "https://mirror.example/api/models/acme/tiny"}, "", false},
		{"another route", InfoPath(formerModel), []string{"/api/models/tiny-legacy", "/login"}, "", false},
		{"no name of a model", InfoPath(formerModel), []string{"/api/models/tiny-legacy", "/api/models/acme/ti--ny"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{Header: http.Header{"Etag": {`"x"`}}, Request: redirected(tc.chain...), Body: http.NoBody}
			s, ok := parseStored(tc.path)
			if !ok {
				t.Fatalf("%s is no stored path", tc.path)
			}
			got, err := moveOf(s, resp.Request)
			if got != tc.want || (err != nil) != tc.broken {
				t.Fatalf("moved to %q, %v; want %q, broken %v", got, err, tc.want, tc.broken)
			}
			if s.kind == kindListing && tc.want == "" {
				return // a page of a listing is read as it arrives, which this body is not
			}
			err = remoteAdapter{}.AcceptResponse(formats.Path{Path: tc.path}, resp)
			m := moveIn(err)
			if (tc.want != "") != errors.Is(err, errs.ErrUpstreamMoved) || m != nil && m.pkg != tc.want || (err != nil) != (tc.broken || tc.want != "") {
				t.Errorf("AcceptResponse: %v, want a move to %q", err, tc.want)
			}
		})
	}

	for current, chain := range map[string][]string{
		formerModel: {"/api/models/tiny-legacy"},
		testModel:   {"/api/models/tiny-legacy", "/api/models/acme/tiny"},
	} {
		resp := &http.Response{Header: http.Header{"Etag": {`"x"`}, "Last-Modified": {"x"}}, Request: redirected(chain...), Body: http.NoBody}
		if err := (remoteAdapter{}).AcceptResponse(formats.Path{Path: NamePath(formerModel)}, resp); err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 64)
		n, _ := resp.Body.Read(b)
		if string(b[:n]) != current || resp.ContentLength != int64(n) || resp.Header.Get("Etag")+resp.Header.Get("Last-Modified") != "" || resp.Body.Close() != nil {
			t.Errorf("the name's answer after %v: %q of %d bytes, %v", chain, b[:n], resp.ContentLength, resp.Header)
		}
	}
}

// TestR_HF_002_AStoredNameIsOneNameOfTheFormat: a name is asked with a HEAD of the package's info, and what is stored is one ID within the
// format's bounds, never a dataset's package name or an ID over its length. Unit tier, microseconds, no data.
func TestR_HF_002_AStoredNameIsOneNameOfTheFormat(t *testing.T) {
	base, _ := url.Parse(hubURL)
	for pkg, want := range map[string]string{formerModel: "api/models/tiny-legacy", formerDataset: "api/datasets/old/tickets"} {
		req, err := remoteAdapter{}.UpstreamRequest(context.Background(), formats.RemoteContext{Upstream: base}, formats.Path{Path: NamePath(pkg)}, "")
		if err != nil || req.Method != http.MethodHead || req.URL.String() != hubURL+want {
			t.Errorf("the question of %s: %v %v", pkg, req, err)
		}
	}
	for doc, ok := range map[string]bool{
		"acme/tiny": true, "gpt2": true, "": false, testDataset: false, "acme/tiny\n": false, "a/b/c": false, strings.Repeat("a", MaxIDBytes+1): false,
	} {
		_, err := remoteAdapter{}.PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: NamePath(formerDataset)}, "", strings.NewReader(doc), int64(len(doc)))
		if (err == nil) != ok {
			t.Errorf("the name %q: %v, want it taken %v", doc, err, ok)
		}
	}
}

// movingHub is the fixture's Hub that has packages under other names, as the engine shows it to the format: every document of a former
// name is refused as moved, and the question of its name, asked past the cache view, is answered with the current one and stored.
type movingHub struct {
	*formattest.MemRemote
	moved map[string]string
	// stored are the names the cache holds, by the former one; the engine stores what it answers.
	stored map[string]string
	fail   error
	// refusal is the answer to every document but a name, whatever its name; nil for none.
	refusal error
}

func (m *movingHub) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	s, _ := parseStored(p.Path)
	name, known := m.stored[s.id]
	if s.kind == kindName && !rq.CacheView {
		if m.fail != nil {
			return nil, m.fail
		}
		if name, known = m.moved[s.id]; !known {
			name = s.id
		}
		known, m.stored[s.id] = true, name
	}
	if s.kind == kindName && known {
		return (&formattest.MemRemote{Docs: map[string][]byte{p.Path: []byte(nameOf(name).id)}}).Metadata(ctx, rq, p, variant)
	}
	if m.refusal != nil && s.kind != kindName && !rq.CacheView {
		return nil, m.refusal
	}
	if to, ok := m.moved[s.id]; ok && s.kind != kindName {
		if rq.CacheView {
			return nil, errs.UpstreamMissing()
		}
		return nil, movedAway(s.id, to, false)
	}
	return m.MemRemote.Metadata(ctx, rq, p, variant)
}

func newMovingHub(moved map[string]string) *movingHub {
	return &movingHub{MemRemote: upstream(), moved: moved, stored: map[string]string{}}
}

func (m *movingHub) host() *formattest.Host {
	return formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Remote, RemoteURL: hubURL, Remote: m, Data: &memStore{}, XetTokens: fixedXetTokens{}})
}

// TestR_HF_002_EveryReadRouteRedirectsAFormerName: each example of every route that reads a package by its name answers a former name
// with 307 to the same path under the current one at the address the client used, the escaped path and the query as they came, for no
// cache to keep; a HEAD of a file and the cache view do as well, and a virtual repository names itself. The routes left out read below a
// token issued for the current name, or serve a local repository's page. Unit tier, milliseconds; names of a few bytes.
func TestR_HF_002_EveryReadRouteRedirectsAFormerName(t *testing.T) {
	const query = "?recursive=true&cursor=a%2Bb"
	names := func(former string) map[string][]byte {
		return map[string][]byte{NamePath(former): []byte("new-owner/new-name")}
	}
	redirects := func(t *testing.T, resp *formattest.Response, want string) {
		t.Helper()
		if resp.Code != http.StatusTemporaryRedirect || resp.Header().Get("Location") != want || resp.Header().Get("Cache-Control") != "no-store" || resp.Body.Len() != 0 {
			t.Errorf("%d %v, want 307 to %s", resp.Code, resp.Header(), want)
		}
	}
	tested := map[string]bool{}
	for _, r := range (Format{}).Routes() {
		if r.Action != formats.ActionRead || r.PackageParam == "" || r.XetToken || r.Kind == formats.Computed {
			continue
		}
		for _, example := range r.Examples {
			t.Run(r.Name+" "+example, func(t *testing.T) {
				tested[r.Name] = true
				hub := &formattest.MemRemote{}
				h := remoteHost(hub, formattest.HostOptions{XetTokens: fixedXetTokens{}})
				rq, err := h.NewRequest(context.Background(), r.Method, example+query, strings.NewReader(""))
				if err != nil {
					t.Fatal(err)
				}
				former := rq.Params.Get(paramModel)
				hub.Docs = names(former)
				path := strings.Replace(example, nameOf(former).id, "new-owner/new-name", 1) + query
				own := qname.ProtocolBase((Format{}).Descriptor().ProtocolBasePath, h.Repo().Name)
				redirects(t, h.ServeRequest(rq, false), own+path)
				if asked := slices.Compact(hub.Asked()); !slices.Equal(asked, []string{"metadata " + NamePath(former)}) {
					t.Errorf("the redirect read %v, want the name alone", asked)
				}
				if r.Method == http.MethodGet {
					redirects(t, get(t, h, http.MethodHead, example), strings.TrimSuffix(own+path, query))
				}
				rq, err = h.NewRequest(context.Background(), r.Method, example, strings.NewReader(""))
				if err != nil {
					t.Fatal(err)
				}
				rq.CacheView = true
				redirects(t, h.ServeRequest(rq, false), strings.TrimSuffix(own, "/")+qname.CacheSuffix+"/"+strings.TrimSuffix(path, query))

				v, member := virtualHost(t, virtualResolver{})
				member.Docs = names(former)
				resp, err := v.Serve(context.Background(), r.Method, example+query, strings.NewReader(""), false)
				if err != nil {
					t.Fatal(err)
				}
				redirects(t, resp, qname.ProtocolBase((Format{}).Descriptor().ProtocolBasePath, v.Repo().Name)+path)
			})
		}
	}
	if len(tested) != 2*7 {
		t.Errorf("%d read routes, want the seven of a model and their twins of a dataset", len(tested))
	}
}

// TestR_HF_002_AFormerNameIsLearnedKeptAndAskedAgain: the first request by a former name learns it from the upstream's answer and stores
// it, also where the question of the name fails; a stored move holds while the upstream does not answer and ends where the upstream gave
// the name to a new repository, which is then served under it. Unit tier, milliseconds; the fixture's documents.
func TestR_HF_002_AFormerNameIsLearnedKeptAndAskedAgain(t *testing.T) {
	path := "api/models/" + testModel
	at := func(resp *formattest.Response) string { return resp.Header().Get("Location") }
	hub := newMovingHub(map[string]string{testModel: "new-owner/tiny"})
	if resp := get(t, hub.host(), http.MethodGet, path); resp.Code != http.StatusTemporaryRedirect || !strings.HasSuffix(at(resp), "/api/models/new-owner/tiny") {
		t.Errorf("a name learned from the answer: %d %q", resp.Code, at(resp))
	}
	if hub.stored[testModel] != "new-owner/tiny" {
		t.Errorf("stored names %v", hub.stored)
	}
	hub.fail = errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "x")
	if resp := get(t, hub.host(), http.MethodGet, path); resp.Code != http.StatusTemporaryRedirect {
		t.Errorf("a stored move while the upstream does not answer: %d", resp.Code)
	}
	hub.stored = map[string]string{}
	if resp := get(t, hub.host(), http.MethodGet, path); resp.Code != http.StatusTemporaryRedirect {
		t.Errorf("a move whose name could not be asked: %d", resp.Code)
	}
	hub.fail, hub.moved, hub.stored = nil, nil, map[string]string{testModel: "new-owner/tiny"}
	if sha := shaOf(t, get(t, hub.host(), http.MethodGet, path)); sha != refusedCommit {
		t.Errorf("a name given to a new repository: the commit %s, want %s", sha, refusedCommit)
	}
}

// TestR_HF_004_AFormerNameOfAGatedModelIsRedirectedBeforeTheRefusal: where the upstream refuses the refs as gated, the package's name is
// asked before the refusal is answered: a former name is redirected to the current one, any other keeps the 403 GatedRepo, also while the
// question of the name fails. A delivery rule's refusal asks for no name and tells none. Unit tier, milliseconds; names of a few bytes.
func TestR_HF_004_AFormerNameOfAGatedModelIsRedirectedBeforeTheRefusal(t *testing.T) {
	path := RefsPath(testModel)
	unreachable := errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "x")
	gated, rule := gatedRepo(testModel), errs.E(errs.Forbidden, errs.CodeNotAllowedInRepository, "x")
	former := map[string]string{testModel: "new-owner/tiny"}
	for _, tc := range []struct {
		name          string
		moved         map[string]string
		refusal, fail error
		want          int
		asked         bool
	}{
		{"a former name", former, gated, nil, http.StatusTemporaryRedirect, true},
		{"the current name", nil, gated, nil, http.StatusForbidden, true},
		{"a name that cannot be asked", former, gated, unreachable, http.StatusForbidden, false},
		{"a former name a rule refuses", former, rule, nil, http.StatusForbidden, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hub := newMovingHub(tc.moved)
			hub.fail, hub.refusal = tc.fail, tc.refusal
			resp := get(t, hub.host(), http.MethodGet, path)
			if resp.Code != tc.want {
				t.Fatalf("%d %v, want %d", resp.Code, resp.Header(), tc.want)
			}
			if at := resp.Header().Get("Location"); tc.want == http.StatusTemporaryRedirect && !strings.HasSuffix(at, "/api/models/new-owner/tiny/refs") {
				t.Errorf("redirected to %q", at)
			}
			if code := resp.Header().Get(headerErrorCode); tc.want == http.StatusForbidden && (code == codeGatedRepo) != errors.Is(tc.refusal, gated) {
				t.Errorf("X-Error-Code %q", code)
			}
			if asked := len(hub.stored) > 0; asked != tc.asked {
				t.Errorf("asked for the name: %v, want %v", asked, tc.asked)
			}
		})
	}
}

// TestR_HF_035_AFormerNameThroughAVirtualRepository: a name the remote member's upstream moved is answered with the redirect to the virtual
// repository's own address, learned from the upstream; a package the local member has under that name goes first, and a name kept to the
// local member asks no upstream (R-HF-035, R-REPO-023). Unit tier, milliseconds; a commit without a file.
func TestR_HF_035_AFormerNameThroughAVirtualRepository(t *testing.T) {
	host := func(hub *movingHub, res virtualResolver) *formattest.Host {
		res.shadow.Proceed = true
		h := formattest.NewHost(Format{}, formattest.HostOptions{
			Class: formats.Virtual, RepoKey: "hf", RepoID: 9, Members: []repository.Repository{vLocal(), vRemote()}, Remote: hub, Data: &memStore{}, Resolver: res,
		})
		bind(h)
		return h
	}
	path := "api/models/" + testModel
	h := host(newMovingHub(map[string]string{testModel: "new-owner/tiny"}), virtualResolver{})
	resp := get(t, h, http.MethodGet, path+"/revision/main")
	if want := "/api/huggingface/it/hf/api/models/new-owner/tiny/revision/main"; resp.Code != http.StatusTemporaryRedirect || resp.Header().Get("Location") != want ||
		resp.Header().Get(resolvedFromHeader) != "hf-hub" {
		t.Errorf("through the virtual repository: %d %v, want 307 to %s", resp.Code, resp.Header(), want)
	}
	local := createThrough(t, h, testModel)
	if resp := get(t, h, http.MethodGet, path); shaOf(t, resp) != local.CommitOID || resp.Header().Get(resolvedFromHeader) != "hf-local" {
		t.Errorf("the local member's package of that name: %v", resp.Header())
	}
	hub := newMovingHub(map[string]string{testModel: "new-owner/tiny"})
	if resp := get(t, host(hub, virtualResolver{pins: map[string]string{testModel: "hf-local"}}), http.MethodGet, path); resp.Code != http.StatusNotFound || len(hub.stored) != 0 {
		t.Errorf("a name kept to the local member: %d, stored %v", resp.Code, hub.stored)
	}
}

// movedCatalogue is a catalogue's upstream that has testModel, asked by a former name: it follows the redirect, as the lookup's does, or
// refuses it as moved, as the engine does.
type movedCatalogue struct {
	cardUpstream
	refuses bool
}

func (u *movedCatalogue) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	switch {
	case path == InfoPath(formerModel) && u.refuses:
		return nil, false, movedAway(formerModel, testModel, false)
	case path == InfoPath(formerModel):
		return modelInfoDoc(testModel, refusedCommit), true, nil
	case path == RefsPath(testModel):
		return refsDocOf(refusedCommit, keptCommit), true, nil
	}
	return u.cardUpstream.Document(ctx, path, variant)
}

// TestR_CUR_029_AFormerNameIsLookedUpUnderTheCurrentOne: a package looked up by a former name is the package under its current name with its
// versions, whether the lookup follows the redirect or is refused as moved (R-HF-002). Unit tier, microseconds; the fixture's documents.
func TestR_CUR_029_AFormerNameIsLookedUpUnderTheCurrentOne(t *testing.T) {
	for _, refuses := range []bool{false, true} {
		got, err := remoteAdapter{}.Package(context.Background(), &movedCatalogue{refuses: refuses}, formerModel, discover.VersionsRequest{})
		if err != nil || got.Name != testModel || len(got.Versions) != 2 {
			t.Errorf("refused as moved %v: %+v, %v; want %s with two versions", refuses, got, err, testModel)
		}
	}
}
