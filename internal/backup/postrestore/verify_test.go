package postrestore

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestR_HA_025_StorageVerifyLine: step 4 prints the count of referenced blobs without their object (Q-HA-213), points to the repair when
// there are some, names a connection whose store was unreachable (R-STOR-058), and reports a check that could not run as a line.
func TestR_HA_025_StorageVerifyLine(t *testing.T) {
	run := func(c StorageCheck, err error) string {
		p := New(Options{VerifyStorage: func(context.Context) (StorageCheck, error) { return c, err }})
		var lines []string
		p.verifyStorage(context.Background(), func(s string) { lines = append(lines, s) })
		return strings.Join(lines, "\n")
	}
	if got := run(StorageCheck{Checked: 40}, nil); got != "storage verify: 40 blobs checked, 0 without object, 0 of another size, 0 not checked, 0 items affected" {
		t.Errorf("clean: %q", got)
	}
	if got := run(StorageCheck{Checked: 40, Missing: 2, ItemsAffected: 3}, nil); !strings.Contains(got, "2 without object") || !strings.Contains(got, "step 5") {
		t.Errorf("missing: %q", got)
	}
	if got := run(StorageCheck{Checked: 40, Unchecked: 40, Unreachable: []string{"dr"}}, nil); !strings.Contains(got, "40 not checked") ||
		!strings.Contains(got, "connection dr is unreachable") || !strings.Contains(got, "--connection dr") {
		t.Errorf("unreachable: %q", got)
	}
	if got := run(StorageCheck{}, errors.New("no store")); !strings.Contains(got, "storage verify failed: no store") {
		t.Errorf("error: %q", got)
	}
	if got := func() string {
		var n int
		New(Options{}).verifyStorage(context.Background(), func(string) { n++ })
		return string(rune('0' + n))
	}(); got != "0" {
		t.Errorf("a post-restore without the check printed a line")
	}
}

// TestR_HA_026_LinksGoOffUnlessEveryCopyWasFound: the delivery by signed links stays as it is only after a check that asked every copy and
// found its object; a missing copy of a blob another copy serves, a copy not checked and a check that could not run switch it off, and a
// failure to switch it off fails the run. No I/O.
func TestR_HA_026_LinksGoOffUnlessEveryCopyWasFound(t *testing.T) {
	broken := errors.New("no answer")
	for _, tc := range []struct {
		name  string
		check StorageCheck
		err   error
		on    bool
		calls int
		line  bool
	}{
		{"every copy found", StorageCheck{Checked: 9}, nil, true, 0, false},
		{"a lost blob", StorageCheck{Checked: 9, Missing: 1, DamagedCopies: 1}, nil, true, 1, true},
		{"a missing copy beside a sound one", StorageCheck{Checked: 9, DamagedCopies: 1}, nil, true, 1, true},
		{"a copy not checked", StorageCheck{Checked: 9, Unchecked: 1}, nil, true, 1, true},
		{"no check", StorageCheck{}, broken, true, 1, true},
		{"the links were off", StorageCheck{Checked: 9, Unchecked: 1}, nil, false, 1, false},
	} {
		calls := 0
		p := New(Options{
			VerifyStorage: func(context.Context) (StorageCheck, error) { return tc.check, tc.err },
			LinksOff:      func(context.Context) (bool, error) { calls++; return tc.on, nil },
		})
		var lines []string
		if err := p.checkStorage(context.Background(), func(s string) { lines = append(lines, s) }); err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if said := strings.Contains(strings.Join(lines, "\n"), "download links switched off"); calls != tc.calls || said != tc.line {
			t.Errorf("%s: asked %d times, said so %v, want %d and %v", tc.name, calls, said, tc.calls, tc.line)
		}
	}
	p := New(Options{
		VerifyStorage: func(context.Context) (StorageCheck, error) { return StorageCheck{}, broken },
		LinksOff:      func(context.Context) (bool, error) { return false, broken },
	})
	if err := p.checkStorage(context.Background(), func(string) {}); !errors.Is(err, broken) {
		t.Errorf("a switch that did not change: %v, want the run to fail", err)
	}
}
