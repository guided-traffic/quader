package account

import (
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/config"
)

// A provider kind is the ID of the CI system's profile at the same provider (R-CI-037, R-CI-001): the connection and the issuer
// name one system by one word, and where the kind has a public host, the profile lists that host by the same name.
func TestR_CI_037_ProviderKindsAreProfileIDs(t *testing.T) {
	for k := range kindTable() {
		p, ok := profile.ByID(k)
		if !ok {
			t.Errorf("provider kind %q is not the ID of a CI system's profile", k)
			continue
		}
		web := config.CIProvider{Kind: k}.EffectiveWebURL()
		if web == "" {
			continue
		}
		u, err := url.Parse(web)
		if err != nil {
			t.Fatalf("kind %q: default web address %q: %v", k, web, err)
		}
		found := false
		for _, h := range p.Hosts {
			found = found || h.ID == u.Host
		}
		if !found {
			t.Errorf("kind %q: the profile %q lists no host %q", k, p.ID, u.Host)
		}
	}
}
