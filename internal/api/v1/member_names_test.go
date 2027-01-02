package v1

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/guided-traffic/quader/internal/formats"
	ansrows "github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	debrows "github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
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

// memberSource is the decision point's snapshot of sigRepos with the virtual repository's members, and on the endpoint partners an enabled
// exposure rule for everything of each repository of ruled.
type memberSource struct {
	addressSource
	ruled []int64
}

func (m memberSource) Snapshot(ctx context.Context) (*authz.Snapshot, error) {
	s, err := m.addressSource.Snapshot(ctx)
	if err == nil {
		s.VirtualMembers = []q.AuthzBuildVirtualMembersRow{{VirtualID: 3, MemberProject: "web", MemberKey: "npm-local"}, {VirtualID: 3, MemberProject: "web", MemberKey: "npmjs"}}
	}
	for _, id := range m.ruled {
		s.Exposure = append(s.Exposure, q.EndpointsExposureBuildRow{
			ID: fmt.Sprintf("rule-%d", id), Endpoint: "partners", Name: fmt.Sprintf("rule-%d", id), RepoID: id, Enabled: true, Revision: 1,
			Packages: `{"include":["**"]}`, Paths: `{}`, Versions: `{}`, DistTags: `{}`, Prereleases: true,
		})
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
		ModifiedAt: sigT0(), UpstreamURL: "https://registry.npmjs.org/ui/-/ui-1.0.0.tgz", UpstreamPublic: true,
	}, true, nil
}

func (memberItems) Usable(_ context.Context, it items.Item) (items.Item, error) { return it, nil }

func (memberItems) Attestation(_ context.Context, repo int64, path string) ([]byte, bool, error) {
	return []byte(`{"names":"web/npm-local"}`), repo == 1 && path == memberFile, nil
}

// memberServer is a server over sigRepos with the real decision point, which knows the exposure rules of the endpoint partners when a
// repository has one (ruled).
func memberServer(t *testing.T, st SignatureStore, ruled ...int64) *Server {
	t.Helper()
	return itemServer(t, sigRepos(), files.Options{Items: memberItems{}}, st, ruled...)
}

// itemServer is memberServer over the repositories and the files service of the options.
func itemServer(t *testing.T, repos packagesReader, o files.Options, st SignatureStore, ruled ...int64) *Server {
	t.Helper()
	local := repos.repos["npm-local"]
	local.Lifecycle = repository.Active // only an active member answers a read
	repos.repos["npm-all"] = repository.Assemble(repos.repos["npm-all"], []repository.Repository{local, repos.repos["npmjs"]}, nil, 0)
	var ceiling authz.Ceiling
	if len(ruled) > 0 {
		ceiling = authz.NewExposureCeiling(map[string]string{"default": authz.ExposureModeAll, "partners": authz.ExposureModeRules}, catalog.Default())
	}
	e, err := authz.New(authz.Options{
		Source: memberSource{addressSource{repos}, ruled}, Ceiling: ceiling, Changes: noChanges{}, Formats: catalog.Default(), Recorder: &captureRecorder{},
		Config: config.Authz{Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
	})
	if err == nil {
		err = e.Refresh(t.Context())
	}
	if err != nil {
		t.Fatal(err)
	}
	o.Repos, o.Formats = repos, registeredSeam{}
	svc, err := files.New(o)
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

// claimedRemote holds memberFile in the remote npmjs, whose router refuses the name of refused as a global claim of another repository does.
type claimedRemote struct {
	memberItems
	refused string
}

func (c claimedRemote) Live(ctx context.Context, ref items.RepoRef, path string) (items.Item, bool, error) {
	if ref.ID != 2 {
		return items.Item{}, false, nil
	}
	it, found, err := c.memberItems.Live(ctx, items.RepoRef{ID: 1}, path)
	it.RepoID, it.Repository.Key = 2, "npmjs"
	return it, found, err
}

func (claimedRemote) Route(_ context.Context, v repository.Repository, _ repository.RouteRequest) (repository.Route, error) {
	return repository.Route{Admitted: true, Members: v.Members()}, nil
}

func (c claimedRemote) RemoteRefused(_ context.Context, _ repository.Repository, name string, _ *repository.Repository) (bool, error) {
	return name == c.refused, nil
}

func (c claimedRemote) RefusesSome(context.Context, repository.Repository) (bool, error) {
	return c.refused != "", nil
}

// TestR_REPO_023_TheReadOfAFileSaysThatAClaimKeepsIt: a Maintainer's read of a stored file of a remote has notServed `claimed` where a
// global claim covers the name, and no member notServed where the claim covers another name or there is none. Unit, no payload.
func TestR_REPO_023_TheReadOfAFileSaysThatAClaimKeepsIt(t *testing.T) {
	for refused, want := range map[string]any{"ui": "claimed", "left-pad": nil, "": nil} {
		t.Run("R-REPO-023 a claim of "+cmp.Or(refused, "no name"), func(t *testing.T) {
			repos, held := sigRepos(), claimedRemote{refused: refused}
			remote := repos.repos["npmjs"]
			remote.Name.Project = "web"
			repos.repos["npmjs"] = remote
			s := itemServer(t, repos, files.Options{Items: held, Router: held}, newFakeSigStore())
			w := onEndpoint(t, false, func(w http.ResponseWriter, r *http.Request) {
				s.GetItem(w, r, "web", "npmjs", gen.GetItemParams{Path: ptr(memberFile)})
			})
			var doc map[string]any
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &doc) != nil {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			if got, present := doc["notServed"]; got != want || present != (want != nil) {
				t.Errorf("notServed = %v (present: %v), want %v", got, present, want)
			}
		})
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

// TestR_EP_018_AMembersReceiptIsServedWhereARuleIsOnTheMember: on an endpoint with rules Quader's receipt of a member's file is served
// through the virtual repository, by its own operation and in the reports of the file and of the version, where a rule of the endpoint is on
// the member that holds the file, and a member without one keeps its own to itself; the reports name the virtual repository all the same.
// Whether a receipt is still queued is said of the same members. Unit, milliseconds, no payload.
func TestR_EP_018_AMembersReceiptIsServedWhereARuleIsOnTheMember(t *testing.T) {
	const front, holder = 3, 1
	for _, c := range []struct {
		name  string
		ruled []int64
		told  bool
	}{{"the virtual repository alone", []int64{front}, false}, {"the holder too", []int64{front, holder}, true}} {
		st, in, tgz := sigFixture()
		for id, repo := range map[int64]int64{5: holder, 6: 2} {
			receipt := sigViewFor(id, tgz, signatures.RoleAttestation, signatures.StateValid, nil, repo)
			receipt.IssuedBy = &signatures.IssuedBy{Identity: 3}
			st.views = append(st.views, receipt)
		}
		st.receiptPending = map[int64]bool{71: true}
		s := memberServer(t, st, c.ruled...)
		w := onEndpoint(t, true, func(w http.ResponseWriter, r *http.Request) {
			s.GetAttestation(w, r, "web", "npm-all", gen.GetAttestationParams{Path: memberFile})
		})
		if want := map[bool]int{false: http.StatusNotFound, true: http.StatusOK}[c.told]; w.Code != want {
			t.Errorf("%s: the attestation: %d %s, want %d", c.name, w.Code, w.Body, want)
		}
		var file gen.SignatureFileReport
		w = onEndpoint(t, true, func(w http.ResponseWriter, r *http.Request) {
			s.GetFileSignatures(w, r, "web", "npm-all", gen.GetFileSignaturesParams{Path: memberFile})
		})
		if err := json.Unmarshal(w.Body.Bytes(), &file); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%s: the file's report: %d %s", c.name, w.Code, w.Body)
		}
		receipts := func(where, body string, got []gen.SignatureEntry, pending bool) {
			t.Helper()
			ids := map[int64]bool{}
			for _, a := range got {
				ids[a.Id] = true
			}
			if ids[5] != c.told || ids[6] || !ids[3] || pending != c.told || strings.Contains(body, "npm-local") || strings.Contains(body, "npmjs") {
				t.Errorf("%s: %s: attestations %v, one queued: %v: %s", c.name, where, ids, pending, body)
			}
		}
		receipts("the file's report", w.Body.String(), file.Attestations, file.ReceiptPending)
		onEndpoint(t, true, func(_ http.ResponseWriter, r *http.Request) {
			lookup := func(_ context.Context, repo qname.Repo, path string) (items.Item, bool, error) {
				return items.Item{ID: 71, Repository: repo, Path: path, Digest: tgz, CreatedAt: sigT0()}, repo.Key == "npm-local", nil
			}
			out, err := s.versionSignatureReport(r.Context(), s.o.Signatures, in, &qname.Repo{Project: "web", Key: "npm-all"}, sigReads{item: lookup})
			if err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(out)
			receipts("the version's report", string(b), out.Repositories[0].Attestations, out.Repositories[0].ReceiptPending)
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
			out, err := New(Options{}).fileHits(r.Context(), svc, files.Caller{}, searchScope{topo: topo}, []items.Hit{hit}, edge.Links{Base: "https://quader.example.com"})
			if err != nil {
				t.Fatal(err)
			}
			h := out[0]
			if h.Project != c.want.Project || h.Repository != c.want.Key || h.ContentUrl != edge.ContentPath(c.want, memberFile) ||
				!strings.Contains(derefStr(h.DownloadUrl), "/"+url.PathEscape(c.want.Key)+"/") {
				t.Errorf("rules %v through %q: %+v, want %s", c.rules, c.addressed, h, c.want)
			}
			shown := topo.ID(SubjectFrom(r.Context()).Shown(c.addressed, own))
			if (fileSearch{project: "web"}).keeps(topo, 2, shown) != c.web || (fileSearch{classes: []string{"remote"}}).keeps(topo, 2, shown) != c.isLocal {
				t.Errorf("rules %v through %q: a filter keeps what the row does not show", c.rules, c.addressed)
			}
		})
	}
}

// scriptFiles answers one package file without a script in every repository.
type scriptFiles struct{ PackageScriptReader }

func (scriptFiles) Scripts(context.Context, formats.RepoRef, string, string, string) (formats.ScriptFile, []formats.ScriptFile, []scripttext.Script, bool, error) {
	f := formats.ScriptFile{Path: "a.deb"}
	return f, []formats.ScriptFile{f}, nil, true, nil
}

// changelogs is a documentation store whose versions have no documentation and a changelog.
type changelogs struct{ AnsibleStore }

func (changelogs) ChangelogHead(context.Context, int64, string, string) (ansrows.DocChangelog, bool, error) {
	return ansrows.DocChangelog{Source: "file", Format: "markdown"}, true, nil
}

// TestR_EP_018_AVersionsScriptsNameTheAddressedRepository: the scripts, the contents, the documentation with its changelog and the provider
// documentation of a version read through a virtual repository name the member that holds them on the default endpoint and the virtual
// repository on one with exposure rules; asked of no repository or of the member itself they name the member on both. Unit, microseconds, no
// payload.
func TestR_EP_018_AVersionsScriptsNameTheAddressedRepository(t *testing.T) {
	holder := repository.Repository{ID: "1", Name: qname.Repo{Project: "web", Key: "npm-local"}, Class: repository.Local}
	cands, name, version := []repository.Repository{holder}, "ui", "1.0.0"
	for _, c := range []struct {
		asked *gen.DocRepository
		rules bool
		want  string
	}{
		{ptr("web/npm-all"), false, "web/npm-local"},
		{ptr("web/npm-all"), true, "web/npm-all"},
		{ptr("web/npm-local"), true, "web/npm-local"},
		{nil, true, "web/npm-local"},
	} {
		onEndpoint(t, c.rules, func(_ http.ResponseWriter, r *http.Request) {
			ctx, got := r.Context(), map[string]string{}
			scripts, err := firstScripts(ctx, scriptFiles{}, "deb", cands, c.asked, name, version, "")
			if err != nil {
				t.Fatal(err)
			}
			got["the scripts"] = scripts.Repository
			contents, err := (&Server{}).contentsOf(ctx, nil, holder, []debrows.ContentsHead{{State: debrows.ContentsPending}},
				gen.GetPackageVersionContentsParams{Repository: c.asked}, false, "", 0, 1)
			if err != nil {
				t.Fatal(err)
			}
			got["the contents"] = contents.Repository
			docs, err := (&docsRead{st: changelogs{}, ctx: ctx, name: name, ver: version, repo: holder, asked: c.asked}).tree(nil)
			if err != nil {
				t.Fatal(err)
			}
			got["the documentation"], got["the changelog"] = docs.Repository, docs.Changelog.Repository
			provider, err := firstProviderDocs(ctx, nil, cands, c.asked, name, version, func(repository.Repository) bool { return true },
				func(context.Context, TerraformDocStore, int64, string) (bool, error) { return true, nil })
			if err != nil {
				t.Fatal(err)
			}
			got["the provider documentation"] = provider.shown
			for what, repo := range got {
				if repo != c.want {
					t.Errorf("rules %v, want %s: %s: %s", c.rules, c.want, what, repo)
				}
			}
		})
	}
}
