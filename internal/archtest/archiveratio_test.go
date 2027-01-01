package archtest

import "testing"

// R-ARCH-028 (architecture.md Q-ARCH-219290): the ratio of an archive as a whole holds for every walk but those of the packages listed with
// what was measured, conda's alone. Source parse with types, shared; the fixture module of the checks on untrusted content.
func TestR_ARCH_028_OnlyCondaLeavesOutTheRatioOfAnArchive(t *testing.T) {
	t.Run("R-ARCH-028 the fixture: a package that takes the option is named, the listed one is not, and a stale entry is", func(t *testing.T) {
		allowed := map[string]string{"internal/formats/f": "measured", "internal/gone": "takes it no more"}
		wantNamed(t, CheckArchiveRatio("example.test/fix", untrustedFixture(t), allowed), "internal/gone", "internal/index WithoutArchiveRatio")
	})
	t.Run("R-ARCH-028 the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckArchiveRatio(module, pkgs, ArchiveRatioAllowed))
	})
}
