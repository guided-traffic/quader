package v1

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose presets decide
	"github.com/guided-traffic/quader/internal/formats/catalog"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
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

// countedRights is rowRights that counts the decisions it was asked for.
type countedRights struct {
	rowRights
	asked *int
}

func (d countedRights) DecideOn(ctx context.Context, x *authz.Index, s authz.Subject, c authz.Coordinate) authz.Decision {
	*d.asked++
	return d.rowRights.DecideOn(ctx, x, s, c)
}

// TestR_STOR_016_TheUpstreamsAddressFollowsTheConfigurationsView: the address a file was fetched from is told in the file's description
// and in the origin of its signatures to who manages the repository the file lies in or reads its configuration; to every other reader,
// the anonymous one a Bastion's pages are rendered as included, only where the remote's upstream is a preset of its format, never for a
// path of its own on a preset's host. What stays is that the file was fetched, and when. A file without an address asks for no decision.
// Unit, milliseconds, no payload.
func TestR_STOR_016_TheUpstreamsAddressFollowsTheConfigurationsView(t *testing.T) {
	user := httpcaller.WithPrincipal(context.Background(), httpcaller.Principal{ID: "0190c3e2-7a1b-7c3d-8e4f-5a6b7c8d9e01", Name: "mia"})
	for _, c := range []struct {
		name   string
		ctx    context.Context
		manage bool
		access projectCaller
		always bool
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
		s := New(Options{Access: c.access, Repositories: RepositoryServices{Authz: countedRights{rowRights{manage: c.manage}, &asked}, Reader: repos}})
		for repo, public := range map[string]bool{"hub": true, "private": false, "copies": false, "gone": false} {
			t.Run("R-STOR-016 "+c.name+", "+repo, func(t *testing.T) {
				it := items.Item{
					ID: 7, Repository: qname.Repo{Project: "web", Key: repo}, Path: "app/_blobs/sha256:aa", Kind: items.KindFile, CreatedAt: sigT0(),
					UpstreamURL: "https://ghcr.io/v2/acme-internal/app/blobs/sha256:aa",
				}
				var want any
				if c.always || public {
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
			t.Errorf("%s: a file without an address answers %v after %d decisions", c.name, v.UpstreamURL, asked)
		}
	}
}
