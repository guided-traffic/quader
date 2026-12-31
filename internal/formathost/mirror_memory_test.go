package formathost

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_ARCH_005_APlanOfManyDocumentsHoldsOnesCharge (step 4, Q-ARCH-179560): what the reading of a document or the fill of an item
// charges and leaves open ends with that document or item, so a job that reads three holds one at a time; the charge of the job's own
// work beside them stays. Unit tier, milliseconds; a charge is a number.
func TestR_ARCH_005_APlanOfManyDocumentsHoldsOnesCharge(t *testing.T) {
	charging := func(ctx context.Context) error { _, err := workmem.Charge(ctx, 10); return err }
	e := &chargingEngine{refreshEngine: refreshEngine{read: func(ctx context.Context) (*proxy.Document, error) {
		return nil, errors.Join(errs.E(errs.NotFound, errs.CodeNotFound, "none", errs.WithAbsent()), charging(ctx))
	}}, charge: charging}
	repo := backgroundTestRepo(t, "16", "4")
	h := backgroundTestHost(t, e, byIDReader{repo: repo})
	h.o.Formats = func(string) (formats.Format, bool) { return testformat.New(), true }
	m, err := NewMirrorHost(h, e)
	if err != nil {
		t.Fatal(err)
	}
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		t.Fatal(err)
	}
	u, err := m.newPassUpstream(repo, rem, mirror.Pass{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	job := &formattest.JobLedger{}
	ctx := job.In(t.Context())
	if err := charging(ctx); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a", "b", "c"} {
		if _, _, err := u.Document(ctx, p, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Fill(ctx, repo, mirror.Pass{}, discover.Item{Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	if job.Charged != 70 || job.Most != 20 || job.Held != 10 {
		t.Errorf("three documents and three items charged %d, at most %d at once, and left %d; want 70, 20 and the job's own 10", job.Charged, job.Most, job.Held)
	}
}

// addressed is a format whose fetched document names two addresses.
type addressed struct{ formats.RemoteAdapter }

func (addressed) PrepareFill(context.Context, formats.RemoteContext, formats.Path, string, io.ReaderAt, int64) (formats.Prepared, error) {
	m := formats.URLMapping{Path: formats.Path{Path: "a"}, Upstream: "https://upstream.example/a"}
	return formats.Prepared{Mappings: []formats.URLMapping{m, m}}, nil
}

// TestR_ARCH_005_TheAddressesOfAFillAreHeldUntilItEnds (step 4, Q-ARCH-192340): what a fill records in the URL map is charged by the host,
// whichever format names it, and stays charged when the document was read. Unit tier, microseconds.
func TestR_ARCH_005_TheAddressesOfAFillAreHeldUntilItEnds(t *testing.T) {
	var l formattest.WorkLedger
	a := &adapter{ra: addressed{}, repo: &repository.Repository{}}
	p, err := a.PrepareFill(l.In(t.Context()), "doc", "", nil, 0)
	if err != nil || len(p.Mappings) != 2 || l.Held < 2*mappingCost {
		t.Errorf("%d addresses and %d bytes held, %v", len(p.Mappings), l.Held, err)
	}
}

// chargingEngine charges each fill as a format's reading of it does.
type chargingEngine struct {
	refreshEngine
	charge func(context.Context) error
}

func (e *chargingEngine) Cached(ctx context.Context, _ proxy.Request) (items.Item, bool, error) {
	return items.Item{}, true, e.charge(ctx)
}
