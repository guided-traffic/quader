package platform

import (
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// R-VSX-003: the target platforms are Open VSX's twelve, matched as written; an absent parameter is universal.
func TestR_VSX_003_TheTargetPlatformsAreOpenVSXs(t *testing.T) {
	want := []Platform{
		"win32-x64", "win32-ia32", "win32-arm64", "linux-x64", "linux-arm64", "linux-armhf", "alpine-x64", "alpine-arm64",
		"darwin-x64", "darwin-arm64", "web", "universal",
	}
	if got := All(); !slices.Equal(got, want) {
		t.Errorf("All() = %v", got)
	}
	got := All()
	got[0] = "changed"
	if All()[0] != Win32X64 {
		t.Error("All hands out its own list")
	}
	for _, p := range want {
		if q, err := Parse(string(p)); err != nil || q != p {
			t.Errorf("Parse(%q) = %q, %v", p, q, err)
		}
	}
	for _, s := range []string{"", "Linux-x64", "linux-x86", "win32", "darwin-universal", "unknown", "undefined", " web"} {
		_, err := Parse(s)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != errs.CodeVSXInvalidPlatform {
			t.Errorf("Parse(%q) = %v, want vsx_invalid_platform", s, err)
		}
	}
	if p, err := ParseParam(""); err != nil || p != Universal {
		t.Errorf(`ParseParam("") = %q, %v, want universal`, p, err)
	}
	if p, err := ParseParam("alpine-arm64"); err != nil || p != AlpineARM64 {
		t.Errorf(`ParseParam("alpine-arm64") = %q, %v`, p, err)
	}
	if _, err := ParseParam("solaris-x64"); err == nil {
		t.Error("ParseParam takes an unknown platform")
	}
}
