package apkfile

import (
	"bytes"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_CUR_034_EveryBoundOfAPackageIsMarked: the refusal of a v2 package at any bound of its own reader names the bound, which no setting
// raises, and the member where one is known. Unit, packages of a few kilobytes, milliseconds.
func TestR_CUR_034_EveryBoundOfAPackageIsMarked(t *testing.T) {
	with := func(change func(*untrusted.Limits)) untrusted.Limits {
		l := limits
		change(&l)
		return l
	}
	big := strings.Repeat("x", MaxSignatureBytes+1)
	script := []entry{{".a", "x"}, {".b", "x"}, {".c", "x"}}
	for _, c := range []struct {
		name  string
		file  []byte
		lim   untrusted.Limits
		key   errs.BoundKey
		limit int64 // 0: a limit of the reader's own that the case does not know
		entry string
	}{
		{"a signature", build(t, []entry{{".SIGN.RSA256.k.rsa.pub", big}}, info(""), nil), limits, errs.BoundArchiveEntryBytes, MaxSignatureBytes, ".SIGN.RSA256.k.rsa.pub"},
		{"the control member's entries", build(t, nil, info(""), script), with(func(l *untrusted.Limits) { l.Entries = 2 }), errs.BoundArchiveEntries, 2, ""},
		{".PKGINFO", build(t, nil, info(""), nil), with(func(l *untrusted.Limits) { l.ManifestEntryBytes = 20 }), errs.BoundArchiveEntryBytes, 20, ".PKGINFO"},
		{"a member's bytes", build(t, nil, info(""), []entry{{".z", strings.Repeat("ab", 40<<10)}}), with(func(l *untrusted.Limits) { l.UncompressedBytes = 8 << 10 }), errs.BoundArchiveEntryBytes, 0, ""},
		{"a member's ratio", build(t, nil, info(""), []entry{{".z", strings.Repeat("\x00", 400<<10)}}), limits, errs.BoundArchiveRatio, 100, ""},
	} {
		_, err := Read(bytes.NewReader(c.file), c.lim)
		b, ok := errs.BoundOf(err)
		if !ok || b.Key != c.key || c.limit != 0 && b.Limit != c.limit || b.Value <= b.Limit || b.Entry != c.entry {
			t.Errorf("%s: %v, bound %+v, want %s at %d, entry %q", c.name, err, b, c.key, c.limit, c.entry)
		}
		if b.Raised().By != errs.RaisedByNobody {
			t.Errorf("%s: raised by %+v, want nobody", c.name, b.Raised())
		}
	}
}
