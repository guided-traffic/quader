package rubygems

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// A virtual repository over two local members, the second of which held a gem before the first did: which member serves the gem's files
// (R-GEMS-019, Q-GEMS-19941). In-memory host, rows alone, no gem's bytes. Milliseconds.

// secondMember is the second local member, after virtualMember in the resolution order.
var secondMember = repository.Repository{
	ID: "8", Name: qname.Repo{Project: "it", Key: "gems-second"}, Class: formats.Local, Format: string(ID), Lifecycle: repository.Active, Version: 1,
}

// twoPlan plans both local members for every path but the ones a test takes out: kept are names a setting keeps from a member, unread
// the members the caller may not read.
type twoPlan struct {
	memberPlan
	kept   map[string]int64
	unread map[int64]bool
}

func (p twoPlan) Plan(_ context.Context, _ *formats.Request, path formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	name := info.RoutingName
	if name == "" {
		name = strings.TrimPrefix(path.Path, "info/")
	}
	out := &formats.VirtualPlan{Admitted: true}
	for i, m := range []repository.Repository{virtualMember, secondMember} {
		id := m.NumericID()
		if p.unread[id] || p.kept[name] == id {
			continue
		}
		ref := formats.RepoRef{ID: id, Name: m.Name, Class: formats.Local, Format: ID}
		out.Members = append(out.Members, formats.PlannedMember{Member: ref, Tier: formats.TierLocal, Position: i})
	}
	return out, nil
}

func (p twoPlan) KeepsAway(_ context.Context, _ *formats.Request, m formats.RepoRef, name string) (bool, error) {
	return p.kept[name] == m.ID, nil
}

// listIn stores live files of a gem in a local member, as a push does; no version takes the gem's files away.
func listIn(t *testing.T, tw *twin, repoID int64, name string, versions ...string) {
	t.Helper()
	ctx, fold := context.Background(), names.Fold(name)
	if _, err := tw.LockGem(ctx, nil, repoID, fold, name); err != nil {
		t.Fatal(err)
	}
	if len(versions) == 0 {
		tw.mu.Lock()
		for i := range tw.files {
			if f := &tw.files[i]; f.RepoID == repoID && f.Fold == fold {
				f.State = rows.StateDeleted
			}
		}
		tw.mu.Unlock()
	}
	for _, v := range versions {
		f := rows.File{RepoID: repoID, Fold: fold, Name: name, Version: v, Platform: gemver.Ruby, Line: v + " |checksum:" + strings.Repeat("ab", 32)}
		if err := tw.PutFile(ctx, nil, f); err != nil {
			t.Fatal(err)
		}
	}
	if err := refreshInfo(ctx, tw, nil, repoID, fold); err != nil {
		t.Fatal(err)
	}
}

// TestR_GEMS_019_ANameIsServedFromTheMemberItsBuildChose: while a push to the first member waits for its build, info/<name> stays that of
// the member the served versions line was made from; the next build changes both together. A member that lost the name since is asked
// alone, one the caller may not read serves nothing, a setting that keeps the name from the member applies at once, and a name the build
// does not know yet comes from the members in their order.
func TestR_GEMS_019_ANameIsServedFromTheMemberItsBuildChose(t *testing.T) {
	plan := twoPlan{kept: map[string]int64{}, unread: map[int64]bool{}}
	o := hostOptions()
	o.Class, o.Members, o.Resolver = formats.Virtual, []repository.Repository{virtualMember, secondMember}, plan
	h := formattest.NewHost(New(), o)
	tw := h.FormatData(ID).(*twin)
	tw.buildsFor(h)
	listIn(t, tw, 8, "acme", "1.0.0")
	served(t, h, pathVersions)
	tw.mu.Lock()
	build := tw.onRequest
	tw.onRequest = nil // the builds below run where the test says so
	tw.mu.Unlock()

	info := func(name string, wantCode int, want string) {
		t.Helper()
		r, err := send(h, http.MethodGet, "info/"+name, nil)
		if err != nil || r.Code != wantCode || !strings.Contains(r.Body.String(), want) {
			t.Errorf("info/%s: %d %q %v, want %d with %q", name, r.Code, r.Body, err, wantCode, want)
		}
	}
	listIn(t, tw, 7, "acme", "9.0.0")
	info("acme", http.StatusOK, "\n1.0.0 ")
	listIn(t, tw, 7, "fresh", "3.0.0")
	info("fresh", http.StatusOK, "\n3.0.0 ")

	plan.kept["acme"] = 8
	info("acme", http.StatusOK, "\n9.0.0 ")
	delete(plan.kept, "acme")
	plan.unread[8] = true
	info("acme", http.StatusNotFound, "")
	delete(plan.unread, 8)

	if err := build(h.Ref().ID); err != nil {
		t.Fatal(err)
	}
	info("acme", http.StatusOK, "\n9.0.0 ")
	listIn(t, tw, 7, "acme")
	info("acme", http.StatusNotFound, "")
	if err := build(h.Ref().ID); err != nil {
		t.Fatal(err)
	}
	info("acme", http.StatusOK, "\n1.0.0 ")
}
