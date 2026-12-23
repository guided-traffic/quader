package archtest

import "testing"

// R-ARCH-028: an xz, LZMA or Zstandard stream is opened through internal/formats/untrusted alone, whose readers bound the dictionary or
// window its header declares (Q-ARCH-1560). The check names every other file of the binary that opens one of the modules' decoders,
// called or handed on. Source parse with types, shared; the fixture module of the checks on untrusted content.
func TestR_ARCH_028_DecodersAreOpenedThroughUntrustedAlone(t *testing.T) {
	t.Run("R-ARCH-028 the fixture: a constructor, a method of a configuration and a function handed on are named, untrusted, a writer, the "+
		"allowed file and a test double are not, and a stale allowance is", func(t *testing.T) {
		allowed := map[string]string{"internal/backup/list.go": "bounded", "internal/gone/gone.go": "opens nothing any more"}
		standIns := []string{"example.test/fix/modules/xz", "example.test/fix/modules/xz/lzma", "example.test/fix/modules/zstd"}
		wantNamed(t, CheckDecoders("example.test/fix", untrustedFixture(t), standIns, allowed),
			"internal/gone/gone.go",
			"internal/index/index.go example.test/fix/modules/xz.NewReader",
			"internal/index/index.go example.test/fix/modules/xz/lzma.NewReader2",
			"internal/index/index.go example.test/fix/modules/zstd.NewReader",
		)
	})
	t.Run("R-ARCH-028 the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckDecoders(module, pkgs, DecoderPackages, DecodersAllowed))
	})
}
