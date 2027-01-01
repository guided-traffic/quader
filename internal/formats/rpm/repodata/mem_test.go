package repodata_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
)

// TestR_RPM_005_AnEntryIsNeverHeldUncompressed (SR-015, Q-RPM-1750): 160 files below a bin/ directory that share a path of 64 KiB make an
// entry of 10 MiB in primary and one in filelists, and 100,000 suggestions of one letter a list of 3 MiB. Render allocates less than one
// of the entries altogether, so it never holds one, nor a list of the suggestions; the frames hold every file and suggestion.
// RelocatePrimary allocates less than the entry it moves. 4 MiB of input; 0.1 s, 5 s in the instrumented build.
func TestR_RPM_005_AnEntryIsNeverHeldUncompressed(t *testing.T) {
	const files, suggests = 160, 100_000
	p := &rpmfile.Package{
		Name: "x", Version: "1", Release: "1", Arch: "noarch",
		Files: make([]rpmfile.File, files), Suggests: make([]rpmfile.Dependency, suggests),
	}
	name := strings.Repeat("a", 64<<10-len("/bin/&"))
	path := "/bin/&" + name
	for i := range p.Files {
		p.Files[i].Path = path
	}
	for i := range p.Suggests {
		p.Suggests[i].Name = "a"
	}
	var e repodata.Entries
	var moved []byte
	for _, c := range []struct {
		what string
		run  func() error
	}{
		{"Render", func() (err error) {
			e, err = repodata.Render(p, repodata.Facts{PkgID: strings.Repeat("0", 64), Href: "x.rpm"})
			return err
		}},
		{"RelocatePrimary", func() (err error) {
			moved, _, err = repodata.RelocatePrimary(t.Context(), e.Primary, "a/x.rpm")
			return err
		}},
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if err := c.run(); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		if grew := after.TotalAlloc - before.TotalAlloc; grew > 10<<20 {
			t.Errorf("%s allocated %d bytes for entries of 10 MiB", c.what, grew)
		}
	}
	primary := plain(t, e.Primary)
	if plain(t, moved) != strings.Replace(primary, `href="x.rpm"`, `href="a/x.rpm"`, 1) {
		t.Error("the moved entry differs from the rendered one in more than its location")
	}
	if got := strings.Count(primary, `<rpm:entry name="a"/>`); got != suggests {
		t.Errorf("primary lists %d of %d suggestions", got, suggests)
	}
	for _, entry := range []string{primary, plain(t, e.Filelists)} {
		if got := strings.Count(entry, "<file>/bin/&amp;"+name+"</file>\n"); got != files {
			t.Errorf("an entry lists %d of %d files", got, files)
		}
	}
}
