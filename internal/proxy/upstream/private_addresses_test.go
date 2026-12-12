package upstream

import (
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// The client a remote's fetch and its test build refuses the private ranges when the settings say so: a format without package
// names whose remote.privateAddresses is off (formats/generic.md R-GENERIC-033). The address is refused in the dialer's Control
// hook, so nothing connects.
func TestR_GENERIC_033_TheClientOfARemoteWithoutPrivateAddressesRefusesThem(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	s := settings("http://10.1.2.3:1/", repository.AuthNone)
	s.PrivateAddresses = new(false)

	t.Run("R-GENERIC-033 a fetch is egress_denied", func(t *testing.T) {
		cl, err := f.clients.Ephemeral("files-remote", s, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer cl.Close()
		if err := getErr(t, cl, "http://10.1.2.3:1/tools/x.bin"); !errors.Is(err, outbound.ErrEgressDenied) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-GENERIC-033 the unsaved test says why", func(t *testing.T) {
		res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "indexfmt", Settings: s})
		if res.Error == nil || res.Error.Code != CodeEgressDenied || !strings.Contains(res.Error.Message, "privateAddresses") {
			t.Fatalf("result = %+v", res)
		}
	})
}
