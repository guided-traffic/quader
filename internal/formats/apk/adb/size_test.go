package adb

import (
	"bytes"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
)

// TestR_APK_009_AnEntrysSizeHoldsWhereverItStands: what EntrySize says an entry takes is what the writer writes of it at an aligned start,
// no less than it writes at any other, and what its decode spends; the entries of an index add up to no less than the index. Every width
// of a value is among them. Unit tier, 200 KB in memory.
func TestR_APK_009_AnEntrysSizeHoldsWhereverItStands(t *testing.T) {
	dep := func(s string) version.Dependency {
		d, err := version.ParseDependency(s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	bare := apkfile.Info{Name: "a", Version: "1-r0", Arch: "noarch", Hash: bytes.Repeat([]byte{7}, 32)}
	wide := bare
	wide.Name, wide.Description, wide.URL = "wide", strings.Repeat("d", 0xffff+1), strings.Repeat("u", 0xff+1)
	wide.InstalledSize, wide.FileSize, wide.BuildTime, wide.ProviderPriority = 1<<40, 1<<30, 1765960800, 5
	lists := bare
	lists.Name, lists.License, lists.Commit = "lists", strings.Repeat("l", 0xff), strings.Repeat("0a", 20)
	lists.Depends = []version.Dependency{dep("b"), dep("c>=1.2-r3"), dep("!d")}
	lists.Provides, lists.InstallIf, lists.Replaces = []version.Dependency{dep("so:a.so.1=1.0")}, []version.Dependency{dep("e=2")}, []version.Dependency{dep("g")}
	pkgs := []apkfile.Info{bare, wide, lists}

	var size, decoded int64
	for _, p := range pkgs {
		takes, spends, err := EntrySize(p)
		if err != nil {
			t.Fatal(err)
		}
		for start := range 8 {
			e := &encoder{p: make([]byte, 16-payloadInFile+start)}
			before := len(e.p)
			if _, err := e.info(p); err != nil {
				t.Fatal(err)
			}
			wrote := int64(len(e.p)-before) + slotBytes
			if wrote > takes || start == 0 && wrote != takes-7 {
				t.Errorf("%s at %d: %d bytes are written, %d counted", p.Name, start, wrote, takes)
			}
		}
		size, decoded = size+takes, decoded+spends
	}

	write := func(pkgs []apkfile.Info) (payload, spent int64) {
		var b bytes.Buffer
		if err := WriteIndex(&b, IndexDoc{Description: "p/r", PkgnameSpec: "noarch/${name}-${version}.apk", Packages: pkgs}, nil); err != nil {
			t.Fatal(err)
		}
		x, err := OpenOwnIndex(&b, limits, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := x.Decode(apkfile.NewBudget(1<<20, func(n int64) error { spent += n; return nil })); err != nil {
			t.Fatal(err)
		}
		return int64(len(x.f.adb)), spent - int64(len(x.f.adb))
	}
	emptySize, emptySpent := write(nil)
	fullSize, fullSpent := write(pkgs)
	if fullSize > emptySize+size+slotBytes || fullSpent != emptySpent+decoded+slotBytes { // and the list's own first slot
		t.Errorf("an index of %d bytes that spends %d: %d and %d beside the entries' %d and %d", fullSize, fullSpent, emptySize, emptySpent, size, decoded)
	}
}
