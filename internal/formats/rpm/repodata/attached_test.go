package repodata_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

// TestR_RPM_011_CheckAttached: a group file is XML whose root element is comps, an advisory file XML whose root element is updates,
// module metadata YAML documents of a module kind; anything else is refused as ErrInvalid. Documents of a few dozen bytes.
// Microseconds.
func TestR_RPM_011_CheckAttached(t *testing.T) {
	lim := repodata.DefaultLimits()
	for _, c := range []struct {
		name, doc string
		ok        bool
	}{
		{repodata.NameComps, `<?xml version="1.0"?><comps><group><id>core</id></group></comps>`, true},
		{repodata.NameComps, `<updates/>`, false},
		{repodata.NameComps, `<comps><group>`, false},
		{repodata.NameUpdateinfo, `<updates><update type="security"><id>A-1</id></update></updates>`, true},
		{repodata.NameUpdateinfo, `<comps/>`, false},
		{repodata.NameModules, "---\ndocument: modulemd\nversion: 2\n---\ndocument: modulemd-defaults\nversion: 1\n", true},
		{repodata.NameModules, "---\ndocument: modulemd-obsoletes\nversion: 1\n---\ndocument: modulemd-translations\nversion: 1\n", true},
		{repodata.NameModules, "---\ndocument: something-else\nversion: 2\n", false},
		{repodata.NameModules, "", false},
		{"other.xml", `<comps/>`, false},
	} {
		err := repodata.CheckAttached(t.Context(), c.name, []byte(c.doc), lim)
		if c.ok != (err == nil) || (err != nil && !errors.Is(err, repodata.ErrInvalid)) {
			t.Errorf("CheckAttached(%s, %q) = %v; want ok %v", c.name, c.doc, err, c.ok)
		}
	}
}

// TestR_RPM_002_RelocatePrimary: a package's primary entry moved to another href is the entry Render writes with that href, so a change
// of the folder depth moves a stored entry without its file (Q-RPM-45). One test package of a few hundred bytes. Milliseconds.
func TestR_RPM_002_RelocatePrimary(t *testing.T) {
	data := rpmtest.Build(rpmtest.Spec{Name: "a&b", Version: "1.0", Release: "1", Arch: "noarch", Summary: "s"})
	p, err := rpmfile.Read(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	facts := func(href string) repodata.Facts {
		return repodata.Facts{PkgID: hex.EncodeToString(sum[:]), Size: int64(len(data)), FileTime: 1, Href: href}
	}
	from, err := repodata.Render(p, facts("x86_64/a&b-1.0-1.noarch.rpm"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := repodata.Render(p, facts("el10/x86_64/a&b-1.0-1.noarch.rpm"))
	if err != nil {
		t.Fatal(err)
	}
	moved, err := repodata.RelocatePrimary(from.Compress().Primary, "el10/x86_64/a&b-1.0-1.noarch.rpm")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zstd.NewReader(bytes.NewReader(moved))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Primary) {
		t.Fatalf("relocated entry:\n%s\nwant:\n%s", got, want.Primary)
	}
	if _, err := repodata.RelocatePrimary(repodata.Frame([]byte("<package/>")), "x.rpm"); !errors.Is(err, repodata.ErrInvalid) {
		t.Fatalf("an entry without location: %v; want ErrInvalid", err)
	}
}
