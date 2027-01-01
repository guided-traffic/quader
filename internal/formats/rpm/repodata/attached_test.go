package repodata_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

// TestR_RPM_011_CheckAttached: a group file is XML whose one root element is comps, an advisory file XML whose one root element is updates,
// with nothing but white space, comments and declarations around it, module metadata YAML documents of a module kind; anything else is
// refused as ErrInvalid. Documents of a few dozen bytes.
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
		{repodata.NameComps, "\ufeff<?xml version=\"1.0\"?>\n<!DOCTYPE comps>\n<!-- c -->\n<comps>\n</comps>\n<!-- c -->\n", true},
		{repodata.NameComps, "", false},
		{repodata.NameComps, "a text of no element\n", false},
		{repodata.NameComps, `<?xml version="1.0"?>`, false},
		{repodata.NameComps, "a text<comps/>", false},
		{repodata.NameComps, "<comps/>a text", false},
		{repodata.NameComps, "<comps/><![CDATA[a text]]>", false},
		{repodata.NameComps, `<comps/><comps/>`, false},
		{repodata.NameUpdateinfo, `<updates><update type="security"><id>A-1</id></update></updates>`, true},
		{repodata.NameUpdateinfo, `<comps/>`, false},
		{repodata.NameModules, "---\ndocument: modulemd\nversion: 2\n---\ndocument: modulemd-defaults\nversion: 1\n", true},
		{repodata.NameModules, "---\ndocument: modulemd-obsoletes\nversion: 1\n---\ndocument: modulemd-translations\nversion: 1\n", true},
		{repodata.NameModules, "---\ndocument: something-else\nversion: 2\n", false},
		{repodata.NameModules, "", false},
		{"other.xml", `<comps/>`, false},
	} {
		err := repodata.CheckAttached(t.Context(), c.name, strings.NewReader(c.doc), lim)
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
	moved, size, err := repodata.RelocatePrimary(t.Context(), from.Primary, "el10/x86_64/a&b-1.0-1.noarch.rpm")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := plain(t, moved), plain(t, want.Primary); got != want {
		t.Fatalf("relocated entry:\n%s\nwant:\n%s", got, want)
	}
	if size != want.Size.Primary || size != int64(len(plain(t, moved))) {
		t.Errorf("the relocated entry counts %d bytes, Render's %d, and it holds %d", size, want.Size.Primary, len(plain(t, moved)))
	}
	if !bytes.Equal(moved, want.Primary) {
		t.Error("the relocated entry's frame is not the one Render writes")
	}
	const line = "  <location href=\"x.rpm\"/>\n"
	for _, entry := range []string{"<package/>", "<package>\n" + line + line + "</package>\n", "<package>\n" + strings.TrimSuffix(line, "/>\n")} {
		if _, _, err := repodata.RelocatePrimary(t.Context(), repodata.Frame([]byte(entry)), "x.rpm"); !errors.Is(err, repodata.ErrInvalid) {
			t.Errorf("an entry without one location: %v; want ErrInvalid: %s", err, entry)
		}
	}
}
