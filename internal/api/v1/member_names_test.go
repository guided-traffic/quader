package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/signatures"
)

// The operations on content through a virtual repository (R-EP-018): web/npm-all over web/npm-local, which holds one file, asked by one
// member of the project through the default endpoint and through one with exposure rules.

const memberFile = "ui/-/ui-1.0.0.tgz"

// onEndpoint runs ask as a handler behind the chain of an endpoint, as a member of the project web.
func onEndpoint(t *testing.T, rules bool, ask http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	srv := config.Server{
		Listen: ":8080", OpsListen: ":8081", BaseURL: "https://quader.example.com", MaxInFlight: 16,
		Endpoints: map[string]config.Endpoint{"partners": {Listen: ":8444", BaseURL: "https://partners.example.com"}},
	}
	name, host := "default", "quader.example.com"
	if rules {
		name, host = "partners", "partners.example.com"
	}
	for _, r := range srv.ResolveEndpoints() {
		if r.Name != name {
			continue
		}
		ep, err := httpserver.NewEndpoint(r, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := httpserver.NewResolver(ep.TrustedProxies(), ep.BaseURL(), nil, httpserver.ForEndpoint(ep))
		if err != nil {
			t.Fatal(err)
		}
		router := httpserver.NewEndpointRouter(ep)
		router.HandleFunc("GET /api/npm/{rest...}", ask)
		req, w := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/npm/x", nil), httptest.NewRecorder()
		req.Host = host
		httpserver.Chain{Router: router, Endpoint: ep, Resolver: res, MaxInFlight: 16, Authenticate: httpcaller.Stage(func(*http.Request) (httpcaller.Principal, error) {
			return httpcaller.Principal{Kind: httpcaller.KindUser, ID: queueUsers["lead"], Name: "lead"}, nil
		})}.Handler().ServeHTTP(w, req)
		return w
	}
	t.Fatal("no endpoint " + name)
	return nil
}

// memberSource is the decision point's snapshot of sigRepos with the virtual repository's members.
type memberSource struct{ addressSource }

func (m memberSource) Snapshot(ctx context.Context) (*authz.Snapshot, error) {
	s, err := m.addressSource.Snapshot(ctx)
	if err == nil {
		s.VirtualMembers = []q.AuthzBuildVirtualMembersRow{{VirtualID: 3, MemberProject: "web", MemberKey: "npm-local"}, {VirtualID: 3, MemberProject: "web", MemberKey: "npmjs"}}
	}
	return s, err
}

// memberItems holds memberFile in web/npm-local and nothing else, and the bundle Quader attested it with.
type memberItems struct{ files.Items }

func (memberItems) Live(_ context.Context, ref items.RepoRef, path string) (items.Item, bool, error) {
	if ref.ID != 1 || path != memberFile {
		return items.Item{}, false, nil
	}
	return items.Item{
		ID: 71, RepoID: 1, Repository: qname.Repo{Project: "web", Key: "npm-local"}, Path: path, Kind: items.KindFile, Digest: [32]byte{0xaa}, CreatedAt: sigT0(),
		ModifiedAt: sigT0(), UpstreamURL: "https://registry.npmjs.org/ui/-/ui-1.0.0.tgz",
	}, true, nil
}

func (memberItems) Usable(_ context.Context, it items.Item) (items.Item, error) { return it, nil }

func (memberItems) Attestation(_ context.Context, repo int64, path string) ([]byte, bool, error) {
	return []byte(`{"names":"web/npm-local"}`), repo == 1 && path == memberFile, nil
}

// memberServer is a server over sigRepos with the real decision point.
func memberServer(t *testing.T, st SignatureStore) *Server {
	t.Helper()
	repos := sigRepos()
	local := repos.repos["npm-local"]
	local.Lifecycle = repository.Active // only an active member answers a read
	repos.repos["npm-all"] = repository.Assemble(repos.repos["npm-all"], []repository.Repository{local, repos.repos["npmjs"]}, nil, 0)
	e, err := authz.New(authz.Options{
		Source: memberSource{addressSource{repos}}, Changes: noChanges{}, Formats: catalog.Default(), Recorder: &captureRecorder{},
		Config: config.Authz{Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
	})
	if err == nil {
		err = e.Refresh(t.Context())
	}
	if err != nil {
		t.Fatal(err)
	}
	svc, err := files.New(files.Options{Items: memberItems{}, Repos: repos, Formats: registeredSeam{}})
	if err != nil {
		t.Fatal(err)
	}
	return New(Options{
		Files: svc, FilesDecider: e, Access: NewAccess(e), Repositories: RepositoryServices{Authz: e, Reader: repos},
		Signatures: SignatureServices{Store: st, Enabled: true, Repos: repos}, Signing: SigningServices{Attestations: memberItems{}},
	})
}

// TestR_EP_018_AnAnswerOnAFileNamesTheAddressedRepository: the description of a member's file read through the virtual repository and the
// report of its signatures name the member on the default endpoint, and the virtual repository on one with exposure rules, to a
// Maintainer of the project too; there neither tells the address the file came from, and the attestation, which names the member in
// what it signs, answers as that of a file Quader has not attested, in the report as well. Unit, milliseconds, no payload.
func TestR_EP_018_AnAnswerOnAFileNamesTheAddressedRepository(t *testing.T) {
	st := newFakeSigStore()
	receipt := sigViewFor(5, [32]byte{0xaa}, signatures.RoleAttestation, signatures.StateValid, nil, 1)
	receipt.IssuedBy = &signatures.IssuedBy{Identity: 3}
	st.views = []signatures.View{sigViewFor(1, [32]byte{0xaa}, signatures.RolePublisher, signatures.StateValid, nil, 1), receipt}
	s := memberServer(t, st)
	for _, rules := range []bool{false, true} {
		read := func(what string, ask http.HandlerFunc) (doc map[string]any) {
			t.Helper()
			w := onEndpoint(t, rules, ask)
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &doc) != nil {
				t.Fatalf("rules %v, %s: %d %s", rules, what, w.Code, w.Body)
			}
			if named := strings.Contains(w.Body.String(), "npm-local") || strings.Contains(w.Body.String(), "npmjs"); named == rules {
				t.Errorf("rules %v, %s names a member: %v: %s", rules, what, named, w.Body)
			}
			return doc
		}
		it := read("the item", func(w http.ResponseWriter, r *http.Request) {
			s.GetItem(w, r, "web", "npm-all", gen.GetItemParams{Path: ptr(memberFile)})
		})
		if itemURL, _ := it["itemUrl"].(string); strings.Contains(itemURL, "/npm-all/") != rules || (it["resolvedFrom"] != nil) == rules || (it["upstreamUrl"] != nil) == rules {
			t.Errorf("rules %v: the item %v", rules, it)
		}
		rep := read("the signatures", func(w http.ResponseWriter, r *http.Request) {
			s.GetFileSignatures(w, r, "web", "npm-all", gen.GetFileSignaturesParams{Path: memberFile})
		})
		if sigs, atts := rep["signatures"].([]any), rep["attestations"].([]any); len(sigs) != 1 || (len(atts) == 0) != rules {
			t.Errorf("rules %v: %d signatures and %d attestations", rules, len(sigs), len(atts))
		}
		for repo, want := range map[string]int{"npm-local": http.StatusOK, "npm-all": map[bool]int{false: http.StatusOK, true: http.StatusNotFound}[rules]} {
			w := onEndpoint(t, rules, func(w http.ResponseWriter, r *http.Request) {
				s.GetAttestation(w, r, "web", repo, gen.GetAttestationParams{Path: memberFile})
			})
			if w.Code != want {
				t.Errorf("rules %v: the attestation through %s: %d %s, want %d", rules, repo, w.Code, w.Body, want)
			}
		}
	}
}

// TestR_EP_018_AVersionsSignaturesNameNoMember: the entry of a virtual repository in a version's signatures names its members on the
// default endpoint; on one with exposure rules it lists none, names itself at every signature and covering document and leaves the
// receipts out, while a member's own entry stays as it is. Unit, milliseconds, no payload.
func TestR_EP_018_AVersionsSignaturesNameNoMember(t *testing.T) {
	st, in, tgz := sigFixture()
	receipt := sigViewFor(5, tgz, signatures.RoleAttestation, signatures.StateValid, nil, 2)
	receipt.IssuedBy = &signatures.IssuedBy{Identity: 3}
	st.views = append(st.views, receipt)
	sv := SignatureServices{Store: st, Enabled: true, Repos: sigRepos(), Coverage: func(context.Context, int64, qname.Repo, string, string, string, [32]byte) ([]SignatureCoveringDocument, error) {
		return []SignatureCoveringDocument{{Path: "dists/bookworm/InRelease", SHA256: tgz, Name: "bookworm"}}, nil
	}}
	for _, rules := range []bool{false, true} {
		onEndpoint(t, rules, func(_ http.ResponseWriter, r *http.Request) {
			out, err := (&Server{}).versionSignatureReport(r.Context(), sv, in, nil, sigReads{})
			if err != nil || len(out.Repositories) != 3 {
				t.Fatalf("%v %+v", err, out)
			}
			own, front := out.Repositories[0], out.Repositories[2]
			if own.Repository != "web/npm-local" || len(own.Signatures) != 1 || own.Signatures[0].Repository != "web/npm-local" {
				t.Errorf("rules %v: the member's own entry %+v", rules, own)
			}
			b, _ := json.Marshal(front)
			named := strings.Contains(string(b), "npm-local") || strings.Contains(string(b), "npmjs")
			if named == rules || (len(front.Members) == 0) != rules || len(front.Signatures) != 3 || len(front.Attestations) != map[bool]int{false: 2, true: 1}[rules] {
				t.Errorf("rules %v: the virtual repository's entry %s", rules, b)
			}
		})
	}
}

// TestR_EP_018_AFileSearchShowsTheAddressedRepository: a hit read through a virtual repository is shown, linked and filtered as the
// member's on an endpoint that exposes everything, and as the virtual repository's on one with exposure rules; one read directly is the
// same on both. Unit, microseconds, no payload.
func TestR_EP_018_AFileSearchShowsTheAddressedRepository(t *testing.T) {
	topo, svc := sigTopology(), memberServer(t, newFakeSigStore()).o.Files
	front, own := qname.Repo{Project: "web", Key: "npm-all"}, qname.Repo{Project: "upstream", Key: "npmjs"}
	for _, c := range []struct {
		addressed    qname.Repo
		rules        bool
		want         qname.Repo
		web, isLocal bool // what the filters project=web and class=remote keep
	}{
		{front, false, own, false, true}, {front, true, front, true, false}, {qname.Repo{}, false, own, false, true}, {qname.Repo{}, true, own, false, true},
	} {
		onEndpoint(t, c.rules, func(_ http.ResponseWriter, r *http.Request) {
			hit := items.Hit{ID: 7, RepoID: 2, Addressed: c.addressed, Path: memberFile, Name: "ui-1.0.0.tgz"}
			out, err := New(Options{}).fileHits(r.Context(), svc, searchScope{topo: topo}, []items.Hit{hit}, edge.Links{Base: "https://quader.example.com"})
			if err != nil {
				t.Fatal(err)
			}
			h := out[0]
			if h.Project != c.want.Project || h.Repository != c.want.Key || h.ContentUrl != edge.ContentPath(c.want, memberFile) ||
				!strings.Contains(h.DownloadUrl, "/"+url.PathEscape(c.want.Key)+"/") {
				t.Errorf("rules %v through %q: %+v, want %s", c.rules, c.addressed, h, c.want)
			}
			shown := topo.ID(SubjectFrom(r.Context()).Shown(c.addressed, own))
			if (fileSearch{project: "web"}).keeps(topo, 2, shown) != c.web || (fileSearch{classes: []string{"remote"}}).keeps(topo, 2, shown) != c.isLocal {
				t.Errorf("rules %v through %q: a filter keeps what the row does not show", c.rules, c.addressed)
			}
		})
	}
}
