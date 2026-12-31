package oci

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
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

	t.Run("the parse is charged by its values before it starts, and given back", func(t *testing.T) {
		c := &charger{}
		fx.wantStatus(fx.put("app/manifests/1", m, ctImage, c.into), http.StatusCreated, "")
		if len(c.asked) != 1 || c.asked[0] != workmem.JSONCost(m) || c.released != 1 {
			t.Fatalf("charged %v, released %d times; want [%d] once", c.asked, c.released, workmem.JSONCost(m))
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

	t.Run("a member the reader ignores costs what its values do", func(t *testing.T) {
		const zeros = 40_000
		doc := bytes.Replace(m, []byte("{"), []byte(`{"unknown":[`+strings.Repeat("0,", zeros-1)+`0],`), 1)
		c := &charger{}
		if _, err := fx.f.parseCharged(workmem.With(t.Context(), c), doc, ctImage); err != nil || len(c.asked) != 1 || c.asked[0] < 300*zeros {
			t.Fatalf("charged %v, %v; want at least %d", c.asked, err, 300*zeros)
		}
	})
}

// TestR_OCI_022_AFetchedManifestIsParsedUnderItsCharge: a manifest a remote fetches, by tag and by digest, is charged and given back; a
// replica without room answers its own 503, which is no fault of the upstream's, and a mirror's plan does not leave the tag out for it.
// Unit, microseconds; a manifest of some hundred bytes.
func TestR_OCI_022_AFetchedManifestIsParsedUnderItsCharge(t *testing.T) {
	f := New()
	a := f.Remote().(remoteAdapter)
	body := imageManifestBytes(sha([]byte("{}")), sha([]byte("layer")))
	for what, read := range map[string]func(ctx context.Context) error{
		"by tag": func(ctx context.Context) error {
			_, err := a.PrepareFill(ctx, rctx(t, "https://r.example.com/"), formats.Path{Path: TagPath("app", "1")}, ctImage, bytes.NewReader(body), int64(len(body)))
			return err
		},
		"by digest": func(ctx context.Context) error {
			_, err := a.InspectFill(ctx, rctx(t, "https://r.example.com/"), formats.Path{Path: ManifestPath("app", sha(body))}, spooled(body))
			return err
		},
	} {
		c := &charger{}
		if err := read(workmem.With(t.Context(), c)); err != nil || !slices.Equal(c.asked, []int64{workmem.JSONCost(body)}) || c.released != 1 {
			t.Errorf("%s: charged %v, released %d times, %v", what, c.asked, c.released, err)
		}
		if err := read(workmem.With(t.Context(), &charger{refuse: true})); !untrusted.NoRoom(err) {
			t.Errorf("%s without room: %v, want the guard's refusal", what, err)
		}
	}
}
