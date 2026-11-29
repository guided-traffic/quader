package handover_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/common/expfmt"

	"github.com/guided-traffic/quader/internal/bastion/handover"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
)

// TestR_BAS_075_TheStoresAnswersCountUnderTheHandoversPurpose: the link client and the client of the main installation share the
// outbound families registered once on the replica's registry, and the link client's requests count under bastion_handover by the
// store's code, so a store that refuses the links shows as 403 beside the fallback. Data: two objects of 1 KiB.
func TestR_BAS_075_TheStoresAnswersCountUnderTheHandoversPurpose(t *testing.T) {
	m := observability.NewMetrics("bastion")
	out := outbound.NewMetrics(m)
	// A second factory on the same registry, as the client of the main installation builds one: nothing is registered twice.
	_ = outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}}, outbound.WithMetrics(out))
	store := maintest.NewStore(t)
	c, err := handover.New(handover.Options{
		Release: "test", CAFile: store.CAFile(t.TempDir()), ConnectTimeout: 2 * time.Second, ResponseHeaderTimeout: 2 * time.Second,
		RefusedHosts: []string{"https://packages.example.com"}, Metrics: out,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	r := &rig{store: store, client: c}
	body := payload(1 << 10)
	rd, err := c.Open(t.Context(), r.plain("/b/sha256/"+hexSum(body), body))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readAll(rd); err != nil {
		t.Fatal(err)
	}
	refused := r.plain("/b/sha256/refused", body)
	store.SetStatus("/b/sha256/refused", http.StatusForbidden)
	if _, err := c.Open(t.Context(), refused); err == nil {
		t.Fatal("a 403 of the store opened")
	}
	fams, err := m.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range fams {
		_, _ = expfmt.MetricFamilyToText(&b, f)
	}
	for _, want := range []string{
		`quader_outbound_requests_total{code="200",kind="bastion_handover"} 1`,
		`quader_outbound_requests_total{code="403",kind="bastion_handover"} 1`,
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("%s missing in\n%s", want, b.String())
		}
	}
}
