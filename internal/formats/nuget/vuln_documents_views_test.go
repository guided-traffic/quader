package nuget

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// TestR_VULN_018_TheResourceIsNeitherListedNorServedOnAHiddenView (Q-VULN-71): the page names the packages of the installation's
// data minus its internal names, which on the cache view of a remote repository and on an endpoint with exposure rules would
// tell a caller which names a hidden package or a claim stands for; as the npm audit is not answered there (Q-VULN-19), the
// resource is not listed and its documents answer 404.
func TestR_VULN_018_TheResourceIsNeitherListedNorServedOnAHiddenView(t *testing.T) {
	data := newScanning()
	data.state = advisory.DataState{Complete: true, SyncedAt: time.Now(), Epoch: 1}
	h := vulnHost(t, formats.Remote, `{}`, data)
	serve := func(path string, cache, rules bool) int {
		t.Helper()
		h.UseEndpoint(t, formats.EndpointFacts{})
		if rules {
			h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{Name: "all", Enabled: true, Prereleases: true})
		}
		rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		rq.CacheView = cache
		return h.ServeRequest(rq, false).Code
	}
	for _, c := range []struct {
		name         string
		cache, rules bool
	}{
		{"the cache view", true, false},
		{"an endpoint with exposure rules", false, true},
	} {
		for _, path := range []string{"v3/vulnerabilities/index.json", "v3/vulnerabilities/quader.json"} {
			if got := serve(path, c.cache, c.rules); got != http.StatusNotFound {
				t.Errorf("%s: %s answers %d, want 404", c.name, path, got)
			}
		}
	}
	// the default view still serves both.
	for _, path := range []string{"v3/vulnerabilities/index.json", "v3/vulnerabilities/quader.json"} {
		if got := serve(path, false, false); got != http.StatusOK {
			t.Errorf("the default view: %s answers %d", path, got)
		}
	}
}
