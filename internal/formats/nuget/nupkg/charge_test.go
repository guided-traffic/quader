package nupkg

import (
	"archive/zip"
	"bytes"
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// manyNames is a valid package with 1,000 empty entries more, whose names together are names bytes long.
func manyNames(t *testing.T) (pkg []byte, names int64) {
	bd := good()
	for i := range 1000 {
		n := fmt.Sprintf("content/%092d", i)
		names += int64(len(n))
		bd = bd.with(ent{name: n, stored: true})
	}
	return mustBytes(t, bd), names
}

// TestR_NUGET_005_TheReaderChargesWhatItKeepsOfTheEntries: what the archive keeps of its entries stays charged with it, what only its
// opening needs is given back, and a package that is refused leaves nothing charged. A guard without room ends the read with its own
// refusal. 1,000 empty entries, about 250 KB, milliseconds.
func TestR_NUGET_005_TheReaderChargesWhatItKeepsOfTheEntries(t *testing.T) {
	data, names := manyNames(t)
	var l formattest.WorkLedger
	if _, err := Inspect(l.In(t.Context()), bytes.NewReader(data), int64(len(data)), Limits{}); err != nil {
		t.Fatal(err)
	}
	if want := names + 1000*keptEntryBytes; l.Held < want || l.Charged < l.Held+names+1000*scanEntryBytes {
		t.Errorf("%d bytes charged and %d of them held, want at least %d held and the scan's beside them", l.Charged, l.Held, want)
	}
	for granted := range l.Asked {
		full := formattest.WorkLedger{Refuse: true, Grants: granted}
		if _, err := Inspect(full.In(t.Context()), bytes.NewReader(data), int64(len(data)), Limits{}); !untrusted.NoRoom(err) || full.Held != 0 {
			t.Errorf("without room for charge %d: %v with %d bytes held, want the guard's refusal and none", granted+1, err, full.Held)
		}
	}
	for name, bd := range map[string]build{
		"no .nuspec":              good().without("Acme.Widgets.nuspec"),
		"a .nuspec without an ID": good().without("Acme.Widgets.nuspec").with(ent{name: "a.nuspec", body: []byte("<package/>")}),
	} {
		var l formattest.WorkLedger
		b := mustBytes(t, bd)
		if _, err := Inspect(l.In(t.Context()), bytes.NewReader(b), int64(len(b)), Limits{}); !IsRefusal(err) || l.Charged == 0 || l.Held != 0 {
			t.Errorf("%s: %v, %d bytes charged and %d held, want a refusal that holds none", name, err, l.Charged, l.Held)
		}
	}
}

// TestR_NUGET_005_AnEntryKeepsNeitherExtraFieldNorComment: the reader keeps no byte of the two, which it does not read after the
// archive is open, and charges them while it opens. One package below 1 KB, microseconds.
func TestR_NUGET_005_AnEntryKeepsNeitherExtraFieldNorComment(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "Acme.Widgets.nuspec", Extra: []byte{0x34, 0x12, 2, 0, 'a', 'b'}, Comment: "a comment"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(nuspecXML)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	res, err := inspect(t, buf.Bytes(), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if f := res.Archive.zr.File[0]; f.Extra != nil || f.Comment != "" || res.Metadata.ID != "Acme.Widgets" {
		t.Errorf("extra field %x, comment %q, ID %q", f.Extra, f.Comment, res.Metadata.ID)
	}
}
