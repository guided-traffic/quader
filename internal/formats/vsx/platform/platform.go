// Package platform holds the target platforms of the VS Code extension format (formats/vsx.md R-VSX-003, Q-VSX-38): a version has one
// .vsix per target platform it was built for, and universal is the platform of a .vsix built for none.
//
// The list is Open VSX's TargetPlatform.TARGET_PLATFORM_NAMES (eclipse/openvsx at tag v1.5.0, commit a2dd0d02439d,
// server/src/main/java/org/eclipse/openvsx/util/TargetPlatform.java). VS Code 1.151.1 knows the same names but win32-ia32
// (toTargetPlatform of src/vs/platform/extensionManagement/common/extensionManagement.ts at tag 1.151.1, commit 5333c1dd6782) and
// takes a .vsix of a platform it does not know as one it cannot install; Open VSX still holds versions built for win32-ia32, so a
// remote serves them.
//
// It is a leaf: it imports errs and the standard library only.
package platform

import (
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
)

// Platform is a target platform's name as Open VSX and the editors write it.
type Platform string

// The target platforms.
const (
	Win32X64    Platform = "win32-x64"
	Win32IA32   Platform = "win32-ia32"
	Win32ARM64  Platform = "win32-arm64"
	LinuxX64    Platform = "linux-x64"
	LinuxARM64  Platform = "linux-arm64"
	LinuxARMHF  Platform = "linux-armhf"
	AlpineX64   Platform = "alpine-x64"
	AlpineARM64 Platform = "alpine-arm64"
	DarwinX64   Platform = "darwin-x64"
	DarwinARM64 Platform = "darwin-arm64"
	Web         Platform = "web"
	Universal   Platform = "universal"
)

// all is the list in Open VSX's order.
var all = [...]Platform{
	Win32X64, Win32IA32, Win32ARM64, LinuxX64, LinuxARM64, LinuxARMHF, AlpineX64, AlpineARM64, DarwinX64, DarwinARM64, Web, Universal,
}

// All returns the target platforms in Open VSX's order.
func All() []Platform { return slices.Clone(all[:]) }

// Known reports a name of the list, exactly as written: Open VSX matches the names with their case.
func Known(s string) bool { return slices.Contains(all[:], Platform(s)) }

// Parse reads a target platform's name. The error is 400 vsx_invalid_platform.
func Parse(s string) (Platform, error) {
	if !Known(s) {
		return "", errs.E(errs.Invalid, errs.CodeVSXInvalidPlatform, fmt.Sprintf("The target platform %q is not one Open VSX knows.", short(s)))
	}
	return Platform(s), nil
}

// ParseParam reads the query parameter targetPlatform: absent or empty is universal, as Open VSX's NAMES_PARAM_REGEX and the gallery's
// asset route take it (R-VSX-008); any other name as [Parse].
func ParseParam(s string) (Platform, error) {
	if s == "" {
		return Universal, nil
	}
	return Parse(s)
}

// String is the name.
func (p Platform) String() string { return string(p) }

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}
