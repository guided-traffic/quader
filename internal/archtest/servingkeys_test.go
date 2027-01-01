package archtest

import (
	"strings"
	"testing"
)

// R-ARCH-012: a format keys its renditions, its validators and its notes by serving_version, never by config_version, which a change of the
// repository's description raises as well. The check finds a read of the field under any variable and through an embedding; the kit and the
// code outside internal/formats are not checked. Seconds: it shares the typed load of the module with the other checks of the package.
func TestR_ARCH_012_AFormatKeysWhatItServesByTheServingVersion(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "servingkeys"))
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckServingKeys("example.test/fix", pkgs)
		var got []string
		for _, v := range vs {
			got = append(got, v.From)
		}
		const want = "internal/formats/bad/bad.go:13 internal/formats/bad/bad.go:18 internal/formats/bad/bad.go:9"
		if strings.Join(got, " ") != want {
			t.Errorf("the reads named are %v, want %s:\n%s", got, want, strings.Join(Strings(vs), "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckServingKeys(module, pkgs))
	})
}
