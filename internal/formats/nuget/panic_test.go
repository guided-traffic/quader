package nuget

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// panickingRemote stands for the engine's read of a stored page whose code panics on what an upstream sent.
type panickingRemote struct{ formattest.MemRemote }

func (*panickingRemote) Metadata(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, error) {
	panic("a format's code panicked on an upstream's page")
}

// R-ARCH-028: the member searches of a virtual repository and the reads of an index's registration pages run on goroutines of their
// own, outside the recovery of the format route. A panic there is the request's internal error (500), never the end of the replica.
// Unit tier, milliseconds, no data: a member whose search panics, a page whose read panics.
func TestR_ARCH_028_APanicInANuGetFanOutIsTheRequestsFailure(t *testing.T) {
	t.Run("R-ARCH-028 a panic in a member search of a virtual repository answers 500", func(t *testing.T) {
		members := []formats.PlannedMember{memberAt(11, "local", formats.TierLocal, 0)}
		boom := &searchFake{Store: nugettest.New(), n: 1, at: func(int) rows.SearchHit { panic("a member's search panicked") }}
		st := &perRepoSearch{Store: nugettest.New(), repos: map[int64]*searchFake{11: boom}}
		res := &mergeResolver{scope: scopeFake{shape: formats.ReadRows}, plan: &formats.VirtualPlan{Admitted: true, Members: members}}
		h := virtualHost(t, res, st)
		withCacheOnlyRemote(h, members)
		if r := doSearch(t, h, "q=p&take=1"); r.Code != http.StatusInternalServerError {
			t.Fatalf("the search answered %d %s, want 500", r.Code, r.Body.String())
		}
	})
	t.Run("R-ARCH-028 a panic in the read of a registration page fails the index with the internal error", func(t *testing.T) {
		h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Remote: &panickingRemote{}, Data: nugettest.New()})
		_, err := storedPages(t.Context(), &formats.Request{Host: h}, "acme.widgets", []pageBound{{"1.0.0", "1.9.0"}, {"2.0.0", "2.9.0"}}, false)
		if e, ok := errs.As(err); !ok || e.Kind != errs.Internal || e.Code != errs.CodeInternal {
			t.Fatalf("err = %v, want the internal error a handler's panic answers", err)
		}
	})
}
