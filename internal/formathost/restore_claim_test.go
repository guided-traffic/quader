package formathost

import (
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_STOR_023_ARestoredUnitClaimsItsNameForTheCaller: the storage hook makes the claim a restored unit carries once, with the unit's
// origin, the basis of its check and the restore's caller, in a format without a restore hook of its own too, tells the restore whether it
// made one, and hands on what the claim refuses; a unit that carries none and a backup's replay claim nothing, and a host without the seam refuses (R-REPO-023). Unit,
// microseconds, no data.
func TestR_STOR_023_ARestoredUnitClaimsItsNameForTheCaller(t *testing.T) {
	repo := items.RepoRef{ID: 7, Name: qr("npm-release"), Class: "local", Format: "named"}
	target := repository.Repository{ID: "7", Name: repo.Name, Class: repository.Local, Format: "named"}
	lead := audit.Actor{Kind: "user", Name: "lead"}
	event := func(origin repository.NameOrigin) items.RestoredEvent {
		return items.RestoredEvent{
			Repo: repo, By: lead, Source: audit.Source{ClientAddr: "192.0.2.7"}, Endpoint: "default",
			Claim: &items.RestoreClaim{Repo: target, Package: "@acme/ui", Origin: origin},
		}
	}
	hooks := func(a AutoClaimer) *Hooks {
		return NewHooks(Deps{Formats: func(string) (formats.Format, bool) { return namedFormat{}, true }, AutoClaim: a})
	}
	for _, origin := range []repository.NameOrigin{repository.OwnName, repository.FetchedName} {
		auto, e := &fakeAutoClaim{creates: origin == repository.OwnName}, event(origin)
		if err := hooks(auto).OnItemsRestored(t.Context(), nil, e); err != nil {
			t.Fatal(err)
		}
		if e.Claim.Created != auto.creates {
			t.Errorf("origin %d: the restore is told %t of a claim made %t", origin, e.Claim.Created, auto.creates)
		}
		if auto.asked != 1 || auto.repo.ID != "7" || auto.name != "@acme/ui" || auto.origin != origin || auto.by.Actor != lead ||
			auto.by.Source.ClientAddr != "192.0.2.7" || auto.by.Endpoint != "default" {
			t.Errorf("origin %d: the claim was made %d times: %+v", origin, auto.asked, auto)
		}
	}
	replay, none := event(repository.OwnName), event(repository.OwnName)
	replay.Replay, none.Claim = true, nil
	auto := &fakeAutoClaim{}
	for name, e := range map[string]items.RestoredEvent{"a replay": replay, "a unit without a claim": none} {
		if err := hooks(auto).OnItemsRestored(t.Context(), nil, e); err != nil || auto.asked != 0 {
			t.Errorf("%s: %d claims, %v", name, auto.asked, err)
		}
	}
	refusal := errs.E(errs.Invalid, errs.CodeInvalid, "no claim holds the name")
	if err := hooks(&fakeAutoClaim{err: refusal}).OnItemsRestored(t.Context(), nil, event(repository.OwnName)); !errors.Is(err, refusal) {
		t.Errorf("a refused claim answers %v", err)
	}
	if err := hooks(nil).OnItemsRestored(t.Context(), nil, event(repository.OwnName)); errs.KindOf(err) != errs.Internal {
		t.Errorf("a host without the seam answers %v", err)
	}
}
