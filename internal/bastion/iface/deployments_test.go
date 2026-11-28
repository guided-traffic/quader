package iface_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_138_TheConfigurationCarriesTheRegistrationsDeployments: the configuration's member deployments travels and reads back,
// and Validate holds it to 1 to MaxDeployments; a configuration without it (0) is refused. A few kilobytes, no I/O.
func TestR_BAS_138_TheConfigurationCarriesTheRegistrationsDeployments(t *testing.T) {
	c := configuration()
	b, err := iface.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"deployments":2`) {
		t.Fatalf("the configuration %s lacks its deployments", b)
	}
	var back iface.Configuration
	if err := iface.DecodeStrict(strings.NewReader(string(b)), &back); err != nil || back.Deployments != 2 || back.Validate() != nil {
		t.Fatalf("decoded %d: %v / %v", back.Deployments, err, back.Validate())
	}
	for n, ok := range map[int]bool{0: false, -1: false, 1: true, iface.MaxDeployments: true, iface.MaxDeployments + 1: false} {
		c.Deployments = n
		if err := c.Validate(); (err == nil) != ok {
			t.Errorf("deployments %d: Validate %v, want accepted %v", n, err, ok)
		}
	}
}
