package oci

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/workmem"
)

// charger stands in for the request's ticket of the memory guard: it records what is charged and refuses when told to.
type charger struct {
	asked    []int64
	refuse   bool
	released int
}

func (c *charger) ChargeWork(_ context.Context, n int64) (func(), error) {
	c.asked = append(c.asked, n)
	if c.refuse {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.",
			errs.WithRetryAfter(time.Second))
	}
	return func() { c.released++ }, nil
}

func (c *charger) into(r *http.Request) { *r = *r.WithContext(workmem.With(r.Context(), c)) }

func TestR_OCI_013_APushChargesTheParseOfItsManifestToTheMemoryGuard(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	m := imageManifestBytes(fx.blob("app", []byte("{}")), fx.blob("app", []byte("layer")))

	t.Run("the parse is charged 25 times the body before it starts, and given back", func(t *testing.T) {
		c := &charger{}
		fx.wantStatus(fx.put("app/manifests/1", m, ctImage, c.into), http.StatusCreated, "")
		if len(c.asked) != 1 || c.asked[0] != 25*int64(len(m)) || c.released != 1 {
			t.Fatalf("charged %v, released %d times; want [%d] once", c.asked, c.released, 25*len(m))
		}
	})

	t.Run("a refused charge answers 503 UNAVAILABLE with Retry-After and stores nothing", func(t *testing.T) {
		c := &charger{refuse: true}
		resp := fx.put("app/manifests/2", m, ctImage, c.into)
		fx.wantStatus(resp, http.StatusServiceUnavailable, "UNAVAILABLE")
		if got := resp.Header().Get("Retry-After"); got != "1" {
			t.Fatalf("Retry-After %q, want 1", got)
		}
		if _, ok, _ := fx.h.Items().Stat(context.Background(), fx.h.Ref(), formats.Path{Path: TagPath("app", "2")}); ok {
			t.Fatal("a refused push left a tag")
		}
	})

	t.Run("the charge is bounded by the most a parse within the limits allocates", func(t *testing.T) {
		if got := manifestParseCost(MaxManifestBytes); got != 32<<20 {
			t.Fatalf("a manifest of 4 MiB is charged %d bytes, want 32 MiB", got)
		}
	})
}
