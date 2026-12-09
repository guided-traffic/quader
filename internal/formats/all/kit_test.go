package all

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_ARCH_010_EveryFormatRunsTheKitAndItsFuzzTarget: the tests of a registered format's package run the conformance kit and the
// kit's fuzz target of Match (step 6 of How to add a format), so no format is registered without them.
func TestR_ARCH_010_EveryFormatRunsTheKitAndItsFuzzTarget(t *testing.T) {
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		files, err := filepath.Glob(filepath.Join("..", id, "*_test.go"))
		if err != nil {
			t.Fatal(err)
		}
		var kit, fuzz bool
		for _, name := range files {
			b, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			kit = kit || bytes.Contains(b, []byte("formattest.Run(t, "))
			fuzz = fuzz || bytes.Contains(b, []byte("formattest.FuzzMatch(f, "))
		}
		if !kit {
			t.Errorf("no test of internal/formats/%s calls formattest.Run", id)
		}
		if !fuzz {
			t.Errorf("no fuzz target of internal/formats/%s calls formattest.FuzzMatch", id)
		}
	}
}
