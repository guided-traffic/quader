package audit

import (
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// R-OPS-017: the address filter takes an address or a network of either family, as typed, and names itself in its refusal.
func TestR_OPS_017_TheAddressFilterReadsAnAddressOrANetwork(t *testing.T) {
	for in, want := range map[string]string{
		"10.40.0.12":           "10.40.0.12/32",
		" 10.40.0.12 ":         "10.40.0.12/32",
		"10.40.0.0/24":         "10.40.0.0/24",
		"10.40.0.12/24":        "10.40.0.0/24",
		"2001:db8::7":          "2001:db8::7/128",
		"2001:db8::/48":        "2001:db8::/48",
		"2001:db8:1:2::9/48":   "2001:db8:1::/48",
		"::ffff:10.40.0.12":    "10.40.0.12/32",
		"::ffff:10.40.0.0/120": "10.40.0.0/24",
		"0.0.0.0/0":            "0.0.0.0/0",
	} {
		got, ok := ParseAddress(in)
		if !ok || got.String() != want {
			t.Errorf("ParseAddress(%q) = %v %v, want %s", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "10.40.0", "10.40.0.0/33", "10.40.0.0/", "2001:db8::/129", "fe80::1%eth0", "example.com", "10.40.0.0/24/8"} {
		if got, ok := ParseAddress(in); ok {
			t.Errorf("ParseAddress(%q) = %v, want refused", in, got)
		}
	}
	for _, f := range []Filter{{Address: "10.40.0.0/33"}, {Token: "not-a-uuid"}} {
		_, _, err := tokenAndAddress(f)
		var e *errs.Error
		if !errors.As(err, &e) || len(e.Fields) != 1 {
			t.Fatalf("%+v: %v, want a 400 naming its parameter", f, err)
		}
		if want := map[bool]string{true: "address", false: "token"}[f.Address != ""]; e.Fields[0].Pointer != want {
			t.Errorf("%+v: pointer %q, want %q", f, e.Fields[0].Pointer, want)
		}
	}
	token, address, err := tokenAndAddress(Filter{Token: "C41D7A3E-2B8F-4C1A-9E0D-7F6B5A4C3D21", Address: "10.40.0.12"})
	if err != nil || token != "c41d7a3e-2b8f-4c1a-9e0d-7f6b5a4c3d21" || address != "10.40.0.12/32" {
		t.Fatalf("got %q %q %v", token, address, err)
	}
	if token, address, err := tokenAndAddress(Filter{}); err != nil || token != nilUUID || address != "" {
		t.Fatalf("no filter: %q %q %v", token, address, err)
	}
}

// R-UI-037: the strip's cells are the storage page's for its horizons and stay at most 52 for any range the API takes.
func TestR_UI_037_TheStripCutsARangeIntoAtMost52Cells(t *testing.T) {
	day := 24 * time.Hour
	for span, want := range map[time.Duration]struct {
		cell  time.Duration
		cells int
	}{
		24 * time.Hour:   {time.Hour, 24},
		7 * day:          {6 * time.Hour, 28},
		30 * day:         {day, 30},
		90 * day:         {3 * day, 30},
		364 * day:        {7 * day, 52},
		time.Hour:        {5 * time.Minute, 12},
		10 * time.Minute: {time.Minute, 10},
		400 * day:        {30 * day, 14},
	} {
		cell := CellFor(span)
		if cell != want.cell || cellsOf(span, cell) != want.cells {
			t.Errorf("%v: %v × %d, want %v × %d", span, cell, cellsOf(span, cell), want.cell, want.cells)
		}
	}
	for span := time.Minute; span <= MaxTimelineRange; span += 7 * time.Hour {
		if n := cellsOf(span, CellFor(span)); n > MaxTimelineCells {
			t.Fatalf("%v: %d cells", span, n)
		}
	}
}
