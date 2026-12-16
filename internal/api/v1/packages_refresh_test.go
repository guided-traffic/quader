package v1

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// viewPopulate answers the populate check for the repositories it names, and notes the subjects it was asked for.
type viewPopulate struct {
	authz.Decider
	may  map[string]bool
	subs []authz.Subject
}

func (*viewPopulate) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

func (d *viewPopulate) MayPopulateOn(_ context.Context, _ *authz.Index, sub authz.Subject, c authz.Coordinate) authz.Decision {
	d.subs = append(d.subs, sub)
	if d.may[c.Repository.Key] && c.Package == "six" && c.Kind == authz.KindMetadata {
		return authz.Decision{Outcome: authz.Allow}
	}
	return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonPopulate}
}

// noteRefresh notes the repositories a screen's read renewed, and answers running for them.
type noteRefresh struct{ repos []string }

func (n *noteRefresh) RefreshView(_ context.Context, repo repository.Repository, pkg, version string) bool {
	n.repos = append(n.repos, repo.Name.Key+"/"+pkg+"@"+version)
	return true
}

// R-REPO-027, Q-REPO-625: a screen's read of a package renews the pages of the remote repositories that hold it, of its format, whose
// populate check the reader passes; the session cookie the screen's read comes with does not refuse it, and the refresh says whether one
// runs. A local holder, a remote of another format and a remote the reader may not make fill renew nothing. Unit, microseconds, no data.
func TestR_REPO_027_AScreensReadRenewsTheRemotesTheReaderMayMakeFill(t *testing.T) {
	build := func(id int64, key string, class repository.Class, format string) repository.Repository {
		doc := `{}`
		if class == repository.Remote {
			doc = `{"remote":{"url":"https://upstream.test/"}}`
		}
		r, err := repository.Build(id, 1, qname.Repo{Project: "p", Key: key}, class, format, []byte(doc), nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	repos := []repository.Repository{
		build(1, "pypi-local", repository.Local, "pypi"),
		build(2, "pypi-remote", repository.Remote, "pypi"),
		build(3, "pypi-mirror", repository.Remote, "pypi"),
		build(4, "npm-remote", repository.Remote, "npm"),
	}
	topo := view.NewTopology(repos)
	holders := []qname.Repo{repos[0].Name, repos[1].Name, repos[2].Name, repos[3].Name}
	d := &viewPopulate{may: map[string]bool{"pypi-remote": true, "npm-remote": true}}
	acc, err := edge.Begin(t.Context(), d, authz.Subject{Name: "mia", SessionID: "s1", AuthMethod: "session"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := edge.WithAccess(t.Context(), acc)
	n := &noteRefresh{}
	if !refreshUpstream(ctx, PackageServices{Refresh: n}, topo, "pypi", "six", "1.16.0", holders) {
		t.Error("a renewed page is not reported as running")
	}
	if want := []string{"pypi-remote/six@1.16.0"}; !slices.Equal(n.repos, want) {
		t.Errorf("renewed %v, want %v", n.repos, want)
	}
	for _, s := range d.subs {
		if s.SessionID != "" || s.AuthMethod != "" {
			t.Errorf("the populate check was asked with the session cookie's subject %+v: it would refuse every screen", s)
		}
	}
	if refreshUpstream(ctx, PackageServices{}, topo, "pypi", "six", "", holders) {
		t.Error("a replica without the refresh reports one running")
	}
}
