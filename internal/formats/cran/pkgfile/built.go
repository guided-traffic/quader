package pkgfile

import (
	"fmt"
	"strings"
	"time"
)

// Built is a binary's Built field as R 4.6.2 writes it (.install_package_description of src/library/tools/R/admin.R) and reads it
// (.split_description, utils:::.builtDate): "R <x.y.z>; <platform>; <date>; <OS type>", the platform empty for a package without
// compiled code (formats/cran.md Q-CRAN-14).
type Built struct {
	// R is R's version as written: "4.6.2".
	R string
	// Platform is R.version$platform of the build, "aarch64-apple-darwin20", and "" for a package without compiled code.
	Platform string
	// Date is the build's time in UTC, zero where R would not read it either (utils:::.builtDate gives NA); DateText is it as written.
	Date     time.Time
	DateText string
	// OSType is .Platform$OS.type of the build: "unix" or "windows".
	OSType string
}

// The bounds of Built: R's own field is one line of a few dozen bytes.
const (
	maxBuiltBytes    = 512
	maxPlatformBytes = 128
)

// ParseBuilt reads a Built field. It refuses what R would call corrupted (not four parts split by "; ") and what Q-CRAN-14 cannot hold
// to a directory: an R version that is not two or three numbers, a platform with other bytes than a triplet's, an OS type other than
// unix and windows, a field of more than one line. A date R would not read is kept as text with a zero [Built.Date], as R passes it
// over. The refusal is an [*Error] of [RuleBuilt].
func ParseBuilt(s string) (Built, error) {
	if len(s) > maxBuiltBytes || strings.ContainsAny(s, "\n\r") {
		return Built{}, builtError("Built is longer than one line of %d bytes", maxBuiltBytes)
	}
	parts := strings.Split(s, "; ")
	if len(parts) != 4 {
		return Built{}, builtError("Built (%q) is not \"R <version>; <platform>; <date>; <OS type>\"", cut(s))
	}
	r, ok := strings.CutPrefix(parts[0], "R ")
	if !ok || !rVersion(r) {
		return Built{}, builtError("Built names R's version as %q, not as \"R <x.y.z>\"", cut(parts[0]))
	}
	if !platform(parts[1]) {
		return Built{}, builtError("Built names the platform %q, which is not a platform triplet", cut(parts[1]))
	}
	if parts[3] != "unix" && parts[3] != "windows" {
		return Built{}, builtError("Built names the OS type %q, not unix or windows", cut(parts[3]))
	}
	return Built{R: r, Platform: parts[1], Date: builtDate(parts[2]), DateText: parts[2], OSType: parts[3]}, nil
}

// Minor is R's major and minor version, the directory of a binary tree: "4.6".
func (b Built) Minor() string {
	major, rest, _ := strings.Cut(b.R, ".")
	minor, _, _ := strings.Cut(rest, ".")
	return major + "." + minor
}

// String is the field as R writes it.
func (b Built) String() string {
	return "R " + b.R + "; " + b.Platform + "; " + b.DateText + "; " + b.OSType
}

// rVersion reports two or three numbers of one to four digits joined by dots, R.version's major and minor: "4.6.2", "4.7.0".
func rVersion(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 4 || strings.Trim(p, "0123456789") != "" {
			return false
		}
	}
	return true
}

// platform reports R.version$platform's bytes, a triplet of letters, digits, '.', '_', '+' and '-', or "".
func platform(s string) bool {
	if len(s) > maxPlatformBytes {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !alnum(c) && c != '.' && c != '_' && c != '+' && c != '-' {
			return false
		}
	}
	return true
}

func alnum(c byte) bool { return c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z' }

// builtLayouts are the formats as.POSIXct tries in its order (tryFormats); like strptime it reads a leading part and passes over the
// rest (" UTC", the zone R writes).
var builtLayouts = [...]string{
	"2006-01-02 15:04:05", "2006/01/02 15:04:05", "2006-01-02 15:04", "2006/01/02 15:04", "2006-01-02", "2006/01/02",
}

// builtDate reads the date as utils:::.builtDate does, in UTC; zero where it gives NA.
func builtDate(s string) time.Time {
	for _, layout := range builtLayouts {
		if len(s) < len(layout) {
			continue
		}
		if t, err := time.ParseInLocation(layout, s[:len(layout)], time.UTC); err == nil {
			return t
		}
	}
	return time.Time{}
}

func builtError(format string, a ...any) *Error {
	return &Error{Rule: RuleBuilt, Reason: fmt.Sprintf(format, a...)}
}
