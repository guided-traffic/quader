package tarball

import (
	"archive/tar"
	"bytes"
	"fmt"
	"testing"
	"unsafe"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_NPM_007_TheWalkChargesWhatItKeepsOfTheEntries: the list of the files stays charged with the result that holds it, what the walk
// compares by is given back at its end, and a tarball that is refused leaves nothing charged. A guard without room ends the pass with its
// own refusal. 1,000 empty files, 500 folders and 500 links, 30 KB compressed, milliseconds.
func TestR_NPM_007_TheWalkChargesWhatItKeepsOfTheEntries(t *testing.T) {
	const first = "package/"
	ents, files, others := goodEntries(), int64(0), int64(0)
	for i := range 1000 {
		n := fmt.Sprintf("%092d", i)
		files += int64(len(n))
		ents = append(ents, ent{name: first + n})
	}
	for i := range 500 {
		dir, link := fmt.Sprintf("d%05d", i), fmt.Sprintf("l%05d", i)
		others += int64(len(dir) + len(link) + len("index.js"))
		ents = append(ents, ent{name: first + dir, typ: tar.TypeDir}, ent{name: first + link, typ: tar.TypeSymlink, link: "index.js"})
	}
	data := build(t, ents...)
	var l formattest.WorkLedger
	if _, err := Validate(l.In(t.Context()), bytes.NewReader(data), Limits{}); err != nil {
		t.Fatal(err)
	}
	held, walk := files+1000*fileBytes, others+2000*kindBytes+1000*sumBytes+500*linkBytes
	if l.Held < held || l.Charged < l.Held+walk {
		t.Errorf("%d bytes charged and %d of them held, want at least %d held and %d beside them", l.Charged, l.Held, held, walk)
	}
	for granted := range l.Asked {
		full := formattest.WorkLedger{Refuse: true, Grants: granted}
		if _, err := Validate(full.In(t.Context()), bytes.NewReader(data), Limits{}); !untrusted.NoRoom(err) || full.Held != 0 {
			t.Errorf("without room for charge %d: %v with %d bytes held, want the guard's refusal and none", granted+1, err, full.Held)
		}
	}
	var refused formattest.WorkLedger
	_, err := Validate(refused.In(t.Context()), bytes.NewReader(build(t, goodEntries()[1:]...)), Limits{})
	if e, ok := errs.As(err); !ok || e.Kind != errs.Invalid || refused.Charged == 0 || refused.Held != 0 {
		t.Errorf("without a package.json: %v, %d bytes charged and %d held, want a refusal that holds none", err, refused.Charged, refused.Held)
	}
}

// TestR_NPM_007_AKeptPathIsAStringOfItsOwn: the install path is no part of the name it is taken from, so that the pass keeps what it
// charges.
func TestR_NPM_007_AKeptPathIsAStringOfItsOwn(t *testing.T) {
	for _, name := range []string{"package/index.js", "package/lib/index.js"} {
		_, install, err := splitName(name, false, 1024)
		if err != nil {
			t.Fatal(err)
		}
		from, at := uintptr(unsafe.Pointer(unsafe.StringData(name))), uintptr(unsafe.Pointer(unsafe.StringData(install)))
		if at >= from && at < from+uintptr(len(name)) {
			t.Errorf("%q: the path %q is a part of the name", name, install)
		}
	}
}
