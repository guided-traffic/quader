package iface_test

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_PUB_023_TheFormatTableTakesTheShapePub: a format table that names the sixth error shape pub is valid at a Bastion of
// interface version 31, and a shape the interface does not name is refused, so a Bastion never renders a shape it does not know
// (formats/pub.md R-PUB-023, bastion.md R-BAS-095). Microseconds.
func TestR_PUB_023_TheFormatTableTakesTheShapePub(t *testing.T) {
	if iface.InterfaceVersion < 31 {
		t.Fatalf("the shape pub is a member of interface version 31; InterfaceVersion is %d", iface.InterfaceVersion)
	}
	table := func(shape iface.ErrorShape) iface.HandshakeFormats {
		return iface.HandshakeFormats{{ID: "pub", RateLimitedStatus: http.StatusTooManyRequests, ErrorShape: shape, ReadWithBody: []iface.BodyRoute{}}}
	}
	if err := table(iface.ErrorShapePub).Validate(); err != nil {
		t.Fatalf("the shape pub: %v", err)
	}
	for _, s := range []iface.ErrorShape{"Pub", "pub2", ""} {
		if err := table(s).Validate(); err == nil {
			t.Errorf("the shape %q was taken", s)
		}
	}
}
