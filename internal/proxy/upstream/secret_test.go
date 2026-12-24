package upstream

import (
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_033_AMountedSecretTravelsOnlyOverHTTPS: the hop policy refuses a hop to the reference's own domain that is plain http and
// not to a loopback address, for the password and for a sensitive header (Q-REPO-810). Unit tier, no network.
func TestR_REPO_033_AMountedSecretTravelsOnlyOverHTTPS(t *testing.T) {
	bound := func(folder string) map[string]*credential {
		ref := &secretValue{ref: &repository.SecretRef{File: folder + "/token"}}
		return map[string]*credential{
			"password": {mode: repository.AuthBearer, secret: ref},
			"header":   {mode: repository.AuthNone, custom: []customHeader{{name: "X-Api-Key", secret: ref}}},
		}
	}
	for _, c := range []struct {
		folder, hop string
		refused     bool
	}{
		{"partner.example", "http://registry.partner.example/x", true},
		{"10.0.0.5", "http://10.0.0.5:5000/x", true},
		{"partner.example", "https://registry.partner.example:8443/x", false},
		{"127.0.0.1", "http://127.0.0.1:5000/x", false},
		{"::1", "http://[::1]:5000/x", false},
		{"localhost", "http://localhost:5000/x", false},
	} {
		u, err := url.Parse(c.hop)
		if err != nil {
			t.Fatal(err)
		}
		for what, cred := range bound(c.folder) {
			err := cred.binding("npm-partner")(u)
			if !c.refused {
				if err != nil {
					t.Errorf("%s to %s: %v", what, c.hop, err)
				}
				continue
			}
			e, ok := errs.As(err)
			if !ok || e.Code != errs.CodeUpstreamSecretUnavailable || !strings.Contains(e.Detail, u.Hostname()) || !strings.Contains(e.Detail, "https") {
				t.Errorf("%s to %s: %v, want %s naming the host and https", what, c.hop, err, errs.CodeUpstreamSecretUnavailable)
			} else if strings.Contains(e.Detail, "/token") {
				t.Errorf("the detail names the reference: %s", e.Detail)
			}
		}
	}
}
