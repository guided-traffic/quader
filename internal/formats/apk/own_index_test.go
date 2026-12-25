package apk

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_APK_018_QuadersOwnIndexIsReadByItsSizeAlone: under a lowered ratio an index of a local member is read and a remote member's of the
// same bytes refused; an own index that does not read is Quader's failure and never the upstream's, and the end of a request or a refusal
// of the memory guard stays what it is. Unit tier, 4,000 small entries in memory.
func TestR_APK_018_QuadersOwnIndexIsReadByItsSizeAlone(t *testing.T) {
	product := indexLimits
	t.Cleanup(func() { indexLimits = product })
	indexLimits.Ratio = 1
	local := &vmember{pm: formats.PlannedMember{Tier: formats.TierLocal}}
	remote := &vmember{pm: formats.PlannedMember{Tier: formats.TierRemote}}
	pkgs := make([]rows.Package, 4000)
	for i := range pkgs {
		pkgs[i] = rows.Package{
			Name: "lib" + strconv.Itoa(i), Version: "1.0-r0", Format: rows.FormatV2, PackageArch: "x86_64", Identity: make([]byte, 20),
			Description: "The library " + strconv.Itoa(i),
		}
	}
	ix, err := dirindex.Render("p/r", "x86_64", pkgs, virtualSigner())
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range [][]byte{ix.V2, ix.V3} {
		v3 := &doc[0] == &ix.V3[0]
		if f, err := readMember(t.Context(), local, vfile{}, doc, v3, nil); err != nil || len(f.entries()) != len(pkgs) {
			t.Errorf("a local member's index, v3 %t: %v", v3, err)
		}
		if _, err := readMember(t.Context(), remote, vfile{}, doc, v3, nil); errs.KindOf(err) != errs.UpstreamFailed {
			t.Errorf("a remote member's index, v3 %t: %v, want it refused", v3, err)
		}
		_, err := readOwn(doc[:len(doc)-1], v3, nil)
		e, _ := errs.As(err)
		if e == nil || e.Status() != http.StatusInternalServerError || !strings.Contains(e.Detail, "Quader built") || errs.IsMemberFailure(err) {
			t.Errorf("Quader's own index cut short, v3 %t: %v", v3, err)
		}
		full := errs.E(errs.Unavailable, errs.CodeUnavailable, "no room")
		for _, stop := range []error{full, context.Canceled} {
			if _, err := readOwn(doc, v3, func(int64) error { return stop }); !errors.Is(err, stop) {
				t.Errorf("read while %v, v3 %t: %v", stop, v3, err)
			}
		}
	}
}

// TestR_APK_013_APackageNoIndexCanListIsRefused: an upload whose package has an entry above the bound of one package is 413, of either
// generation, and so is a v2 package whose description is longer than a line apk reads; the fill of a remote, whose indexes are its
// upstream's, takes it and counts nothing. Unit tier, 1 MB in memory.
func TestR_APK_013_APackageNoIndexCanListIsRefused(t *testing.T) {
	ap, _ := parsePath("main/x86_64/big-1.0-r0.apk")
	for _, format := range []string{rows.FormatV2, rows.FormatV3} {
		in := &incoming{format: format, info: apkfile.Info{Name: "big", Version: "1.0-r0", Arch: "x86_64", Hash: make([]byte, 20)}}
		if err := in.check(ap, 1); err != nil || in.takes.Packages != 1 || in.takes.V3Bytes == 0 || (in.takes.V2Bytes == 0) != (format == rows.FormatV3) {
			t.Errorf("a small %s package: %v, takes %+v", format, err, in.takes)
		}
		in.takes = rows.Entries{}
		in.info.Description = strings.Repeat("x", dirindex.MaxEntryBytes)
		if err := in.checkName(ap); err != nil || in.takes != (rows.Entries{}) {
			t.Errorf("a remote's %s package: %v, takes %+v", format, err, in.takes)
		}
		if err := in.check(ap, 1); !untrusted.IsTooLarge(err) {
			t.Errorf("a %s package above the bound: %v", format, err)
		}
		in.info.Description = strings.Repeat("x", apkindex.MaxLineBytes) // with its letter a line longer than apk reads
		if err := in.check(ap, 1); (err == nil) != (format == rows.FormatV3) || err != nil &&
			(!untrusted.IsTooLarge(err) || !strings.Contains(err.Error(), "the package's description")) {
			t.Errorf("a %s package whose description is longer than a line apk reads: %v", format, err)
		}
	}
}
