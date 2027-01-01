package dirindex

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_APK_009_ADirectoryWithinItsBoundsIsRead: the indexes of a directory whose entries take a bound to the byte are read by readers
// that take that bound and the room for what stands beside the entries, and one byte less is refused with the directory, the list and the
// limit. Unit tier, 30 packages of about 200 bytes.
func TestR_APK_009_ADirectoryWithinItsBoundsIsRead(t *testing.T) {
	var pkgs []rows.Package
	var has rows.Entries
	for i := range 30 {
		p := row(fmt.Sprintf("pkg-%d", i), "1.0-r0", rows.FormatV2, "x86_64", byte(i))
		p.Description, p.Provides = p.Description[:i%8], []string{"cmd:" + p.Name}
		info, err := Info(p)
		if err != nil {
			t.Fatal(err)
		}
		e, err := Entry(p.Format, "x86_64", p.Size, info)
		if err != nil {
			t.Fatal(err)
		}
		pkgs, has = append(pkgs, p), has.Add(e)
	}
	ix, err := Render("p/r main", "main/x86_64", pkgs, []Signer{{KeyName: "a.rsa.pub", Key: key(t)}, {KeyName: "b.rsa.pub", Key: key(t)}})
	if err != nil {
		t.Fatal(err)
	}
	at := Bounds{Index: max(has.V2Bytes, has.V3Bytes), Decoded: max(has.V2Decoded+4*has.V2Bytes, has.V3Bytes+has.V3Decoded)}
	if err := at.Full("main/x86_64", has); err != nil {
		t.Errorf("at the bounds: %v", err)
	}
	lim := untrusted.Limits{UncompressedBytes: at.Index + frameBytes}
	v2, err := apkindex.Open(ix.V2, lim)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := v2.Decode(apkfile.NewBudget(at.Decoded+frameBytes, nil)); err != nil || len(x.Packages) != len(pkgs) {
		t.Errorf("the v2 index: %v", err)
	}
	v3, err := adb.OpenIndex(bytes.NewReader(ix.V3), lim, nil)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := v3.Decode(apkfile.NewBudget(at.Decoded+frameBytes, nil)); err != nil || len(x.Packages) != len(pkgs) {
		t.Errorf("the v3 index: %v", err)
	}

	wide := Bounds{Index: 1 << 20, Decoded: 1 << 20}
	for _, c := range []struct {
		list string
		b    Bounds
	}{
		{ListV2, Bounds{Index: has.V2Bytes - 1, Decoded: wide.Decoded}},
		{ListV3, Bounds{Index: has.V3Bytes - 1, Decoded: wide.Decoded}},
		{ListDecoded, Bounds{Index: wide.Index, Decoded: has.V3Bytes + has.V3Decoded - 1}},
	} {
		sums := has
		if c.list != ListV2 {
			sums.V2Bytes, sums.V2Decoded = 0, 0 // a directory of v3 packages
		}
		e, ok := errs.As(c.b.Full("main/x86_64", sums))
		if !ok || e.Status() != http.StatusConflict || e.Code != errs.CodeAPKDirectoryFull || e.Extensions["list"] != c.list ||
			e.Extensions["directory"] != "main/x86_64" || e.Extensions["limit"] == nil {
			t.Errorf("past the bound of %s: %+v", c.list, e)
		}
	}
}

// TestR_APK_013_AnEntryAboveTheBoundIsRefused: a package whose entry in either index is above the bound of one package is 413 and names the
// index. Unit tier, no data.
func TestR_APK_013_AnEntryAboveTheBoundIsRefused(t *testing.T) {
	for file, e := range map[string]rows.Entries{FileV2: {V2Bytes: 11}, FileV3: {V3Bytes: 11}} {
		if err := EntryFits(e, 11); err != nil {
			t.Errorf("%s at the bound: %v", file, err)
		}
		if err := EntryFits(e, 10); !untrusted.IsTooLarge(err) || !bytes.Contains([]byte(err.Error()), []byte(file)) {
			t.Errorf("%s above the bound: %v", file, err)
		}
	}
}

// TestR_APK_013_ALongLineIsQuadersBound: the refusal of a v2 package whose field needs a longer line than Quader writes names the field and
// says whose bound it is; a v3 package has no such line (Q-APK-4660). Unit tier, a text of 127 KiB.
func TestR_APK_013_ALongLineIsQuadersBound(t *testing.T) {
	i := apkfile.Info{Name: "a", Version: "1", Arch: "x86_64", Hash: []byte{1}, License: strings.Repeat("x", apkindex.MaxLineBytes-len("L:\n"))}
	if err := LinesFit(rows.FormatV2, i); err != nil {
		t.Errorf("the longest line: %v", err)
	}
	i.License += "x"
	if err := LinesFit(rows.FormatV3, i); err != nil {
		t.Errorf("a v3 package: %v", err)
	}
	const want = "the package's license would be a line of 130049 bytes in the directory's index APKINDEX.tar.gz, more than the 130048 Quader writes, " +
		"the longest line apk was seen to read"
	if err := LinesFit(rows.FormatV2, i); !untrusted.IsTooLarge(err) || !strings.Contains(err.Error(), want) {
		t.Errorf("a longer line: %v, want %q", err, want)
	}
}
