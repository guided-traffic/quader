package v1

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose presets decide
	"github.com/guided-traffic/quader/internal/formats/catalog"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// addressRepos are two remotes and a local repository of the project web: hub's upstream is OCI's preset of ghcr.io, private's is a path
// on that same host, which is no preset, and copies holds what a copy took from a remote.
func addressRepos(t *testing.T) packagesReader {
	t.Helper()
	out := packagesReader{repos: map[string]repository.Repository{}}
	for id, r := range []struct {
		key, config string
		class       repository.Class
	}{
		{"hub", `{"remote":{"url":"https://ghcr.io/"}}`, repository.Remote},
		{"private", `{"remote":{"url":"https://ghcr.io/acme-internal/"}}`, repository.Remote},
		{"copies", `{}`, repository.Local},
	} {
		repo, err := repository.Build(int64(id+1), 1, qname.Repo{Project: "web", Key: r.key}, r.class, "oci", []byte(r.config), catalog.Default())
		if err != nil {
			t.Fatal(err)
		}
		out.repos[r.key] = repo
	}
	return out
}

// countedRights answers whether the caller manages a repository and counts how often it was asked. A decision that would be audited
// (DecideOn) is not implemented and ends the test.
type countedRights struct {
	authz.Decider
	manage bool
	asked  *int
}

func (countedRights) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

func (countedRights) Know(_ context.Context, idx *authz.Index, _ authz.Subject, _ qname.Repo) (*authz.Index, error) {
	return idx, nil
}

func (d countedRights) CheckOn(_ *authz.Index, _ authz.Subject, in []authz.CheckItem) ([]bool, error) {
	*d.asked++
	return []bool{d.manage && len(in) == 1 && in[0].Action == authz.Manage}, nil
}

// TestR_STOR_016_TheUpstreamsAddressFollowsTheConfigurationsView: the address a file was fetched from is told in the file's description
// and in the origin of its signatures to every reader, the anonymous one a Bastion's pages are rendered as included, where it was public
// when the file was fetched, whatever repository holds the file now. Any other address is told in a remote repository alone, to who
// manages it or reads its configuration: to nobody at a copy in a local repository, and to no other reader of a remote whose upstream is
// a preset by now. What stays is that the file was fetched, and when. A file without an address asks nothing. Unit, milliseconds, no
// payload.
func TestR_STOR_016_TheUpstreamsAddressFollowsTheConfigurationsView(t *testing.T) {
	user := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01", Name: "mia"})
	for _, c := range []struct {
		name   string
		ctx    context.Context
		manage bool
		access projectCaller
		told   bool
	}{
		{"a manager", user, true, projectCaller{}, true},
		{"a reader of the configuration", user, false, projectCaller{caps: map[string]bool{capabilityReadConfig: true}}, true},
		{"an Owner of the project", user, false, projectCaller{owns: map[string]bool{"web": true}}, true},
		{"an Owner of another project", user, false, projectCaller{owns: map[string]bool{"api": true}}, false},
		{"a plain reader", user, false, projectCaller{}, false},
		{"an anonymous reader", context.Background(), false, projectCaller{anonymous: true}, false},
	} {
		asked := 0
		repos := addressRepos(t)
		s := New(Options{Access: c.access, Repositories: RepositoryServices{Authz: countedRights{manage: c.manage, asked: &asked}, Reader: repos}})
		for _, f := range []struct {
			repo   string
			public bool // the answer of the fetch, which lies with the file
			remote bool
		}{
			{"hub", true, true},
			{"hub", false, true},
			{"private", false, true},
			{"private", true, true},
			{"copies", true, false},
			{"copies", false, false},
			{"gone", false, false},
		} {
			repo := f.repo
			t.Run(fmt.Sprintf("R-STOR-016 %s, %s, public %v", c.name, repo, f.public), func(t *testing.T) {
				it := items.Item{
					ID: 7, Repository: qname.Repo{Project: "web", Key: repo}, Path: "app/_blobs/sha256:aa", Kind: items.KindFile, CreatedAt: sigT0(),
					UpstreamURL: "https://ghcr.io/v2/acme-internal/app/blobs/sha256:aa", UpstreamPublic: f.public,
				}
				var want any
				if f.public || f.remote && c.told {
					want = it.UpstreamURL
				}
				var described map[string]any
				raw, err := json.Marshal(s.describeItem(c.ctx, it, edge.Links{Base: "https://quader.example.com"}))
				if err != nil || json.Unmarshal(raw, &described) != nil {
					t.Fatal(err, string(raw))
				}
				if got, has := described["upstreamUrl"]; !has || got != want {
					t.Errorf("the description's upstreamUrl %v (present %v), want %v", got, has, want)
				}
				if repo == "gone" {
					return
				}
				rep, err := s.fileSignatureReport(c.ctx, SignatureServices{Store: newFakeSigStore(), Enabled: true, Repos: repos}, it.Repository, it)
				if err != nil {
					t.Fatal(err)
				}
				var origin map[string]any
				raw, _ = json.Marshal(rep.Origin)
				_ = json.Unmarshal(raw, &origin)
				if origin["upstreamUrl"] != want || origin["kind"] != "fetched" || origin["at"] == nil {
					t.Errorf("the origin %s, want fetched with its time from %v", raw, want)
				}
			})
		}
		asked = 0
		if v := s.describeItem(c.ctx, items.Item{Repository: qname.Repo{Project: "web", Key: "copies"}, Kind: items.KindFile}, edge.Links{}); v.UpstreamURL != nil || asked != 0 {
			t.Errorf("%s: a file without an address answers %v after %d questions", c.name, v.UpstreamURL, asked)
		}
	}
}

// addressSource is the decision point's snapshot of addressRepos, internal to every signed-in caller; lead is a Maintainer of the project.
type addressSource struct{ repos packagesReader }

func (a addressSource) Snapshot(context.Context) (*authz.Snapshot, error) {
	s := &authz.Snapshot{
		Started:  time.Now(),
		Projects: []q.AuthzBuildProjectsRow{{ID: "p1", Key: "web", Visibility: "private"}},
		ProjectMembers: []q.AuthzBuildProjectMembersRow{
			{ProjectID: "p1", PrincipalID: queueUsers["lead"], PrincipalKind: "user", PrincipalName: "lead", Role: "maintainer"},
		},
	}
	for key, r := range a.repos.repos {
		s.Repositories = append(s.Repositories, q.AuthzBuildRepositoriesRow{
			ID: r.NumericID(), Key: key, Class: string(r.Class), Format: r.Format, Config: json.RawMessage(`{}`), ProjectID: "p1", ProjectKey: "web",
			VisibilityArtifacts: "internal", VisibilityWiki: "internal",
		})
	}
	return s, nil
}

func (addressSource) Epochs(context.Context) (authz.Label, error) { return authz.Label{}, nil }

// decisionsCounted is the sum of quader_authz_decisions_total over its labels.
func decisionsCounted(t *testing.T, reg *prometheus.Registry) (n float64) {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() == "quader_authz_decisions_total" {
			for _, m := range f.GetMetric() {
				n += m.GetCounter().GetValue()
			}
		}
	}
	return n
}

// TestR_AUTHZ_029_WithholdingTheUpstreamsAddressRefusesNothing: whether a caller is told the address a file was fetched from is a question
// that chooses between two answers. A plain reader's read of a file's description, of its signatures and of its version's signatures
// withholds the address and leaves no authz.denied and no counted decision, nor does an anonymous caller's where anonymous denials are
// recorded; a manager is told the address. Asked of the real decision point. Unit, milliseconds, no payload.
func TestR_AUTHZ_029_WithholdingTheUpstreamsAddressRefusesNothing(t *testing.T) {
	const address = "https://ghcr.io/v2/acme-internal/app/manifests/1.0"
	digest, private := [32]byte{0xaa}, qname.Repo{Project: "web", Key: "private"}
	it := items.Item{ID: 7, Repository: private, Path: "app/_tags/1.0", Kind: items.KindFile, Digest: digest, CreatedAt: sigT0(), UpstreamURL: address}
	repos := addressRepos(t)
	all, _ := repos.List(t.Context())
	version := sigVersion{name: "app", topo: view.NewTopology(all), detail: view.VersionDetail{
		Format: "oci", Name: "app", Version: "1.0", Repo: private, Repositories: []view.RepositoryEntry{{Repo: private, Class: "remote"}},
		Files:    []view.File{{Path: it.Path, SHA256: hex.EncodeToString(digest[:]), Repo: private}},
		Metadata: map[string]any{"digest": "sha256:" + hex.EncodeToString(digest[:])},
	}}
	sv := SignatureServices{Store: newFakeSigStore(), Enabled: true, Repos: repos}
	surfaces := map[string]func(*Server, context.Context) (*string, error){
		"the description": func(s *Server, ctx context.Context) (*string, error) {
			return s.describeItem(ctx, it, edge.Links{}).UpstreamURL, nil
		},
		"the file's signatures": func(s *Server, ctx context.Context) (*string, error) {
			rep, err := s.fileSignatureReport(ctx, sv, private, it)
			if err != nil {
				return nil, err
			}
			return rep.Origin.UpstreamUrl, nil
		},
		"the version's signatures": func(s *Server, ctx context.Context) (*string, error) {
			rep, err := s.versionSignatureReport(ctx, sv, version, nil, sigReads{item: func(context.Context, qname.Repo, string) (items.Item, bool, error) { return it, true, nil }})
			if err != nil {
				return nil, err
			}
			return rep.Repositories[0].Origin.UpstreamUrl, nil
		},
	}
	for _, c := range []struct {
		name string
		ctx  context.Context
		told bool
	}{
		{"a plain reader", httpcaller.WithPrincipal(t.Context(), httpcaller.Principal{Kind: httpcaller.KindUser, ID: queueUsers["mia"], Name: "mia"}), false},
		{"an anonymous reader", t.Context(), false},
		{"a manager", httpcaller.WithPrincipal(t.Context(), httpcaller.Principal{Kind: httpcaller.KindUser, ID: queueUsers["lead"], Name: "lead"}), true},
	} {
		for surface, read := range surfaces {
			t.Run("R-AUTHZ-029 "+c.name+", "+surface, func(t *testing.T) {
				rec, reg := &captureRecorder{}, prometheus.NewRegistry()
				e, err := authz.New(authz.Options{
					Source: addressSource{repos}, Changes: noChanges{}, Formats: catalog.Default(), Recorder: rec, Metrics: reg,
					Config: config.Authz{Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
					Audit:  config.Audit{RecordAnonymousDenials: true},
				})
				if err != nil {
					t.Fatal(err)
				}
				if err := e.Refresh(t.Context()); err != nil {
					t.Fatal(err)
				}
				s := New(Options{Access: NewAccess(e), Repositories: RepositoryServices{Authz: e, Reader: repos}})
				got, err := read(s, c.ctx)
				if err != nil {
					t.Fatal(err)
				}
				if told := got != nil && *got == address; told != c.told || (got != nil) != c.told {
					t.Errorf("the address %v, want told %v", got, c.told)
				}
				if n := decisionsCounted(t, reg); len(rec.events) != 0 || n != 0 {
					t.Errorf("%d events (%+v) and %v counted decisions, want none", len(rec.events), rec.events, n)
				}
			})
		}
	}
}
