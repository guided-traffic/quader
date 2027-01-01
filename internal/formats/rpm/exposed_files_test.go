package rpm

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/qname"
)

// helloBelow is the view of a rule that exposes quader-hello in a range of rpm's order.
type helloBelow string

func (helloBelow) Package(name string) bool { return name == "quader-hello" }
func (v helloBelow) Version(name, evr string) bool {
	return v.Package(name) && exposure{}.InRange(evr, string(v))
}

// TestR_RPM_029_AStoredPackageFileIsExposedByTheVersionOfItsRow: the raw files and the items operations of an endpoint with rules hold a
// package file whose row's <EVR>, its epoch included, the rules expose: of a local repository's packages, and of the rows of a remote read
// through a virtual repository, each of a path's rows. A package a remote stores and its lists name no longer is decided on the version it was
// stored with. A package file without a row and a version, a root's metadata, a key and a file beside a package are
// no files there; a remote addressed itself keeps them. One read answers a page (R-EP-014, Q-EP-78360). Milliseconds; two packages of a
// few hundred bytes.
func TestR_RPM_029_AStoredPackageFileIsExposedByTheVersionOfItsRow(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	held := rpmtest.Build(rpmtest.Spec{Name: "quader-hello", Version: "1.5", Release: "1", Arch: "noarch", Summary: "hello", Epoch: 1, HasEpoch: true})
	for p, body := range map[string][]byte{"quader-hello-1.0-1.noarch.rpm": pkg("quader-hello", "1.0", "1", "noarch"), "quader-hello-1.5-1.noarch.rpm": held} {
		if err := uploaded(p, body)(h); err != nil {
			t.Fatal(err)
		}
	}
	tw := twinOf(h)
	tw.remote.pkgs = []rows.RemotePackage{
		{Root: "9", Path: "9/quader-hello-1.1-1.noarch.rpm", Name: "quader-hello", EVR: "1.1-1"},
		{Root: "9", Path: "9/quader-hello-1.2-1.noarch.rpm", Name: "quader-hello", EVR: "1:1.2-1"},
		{Root: "9", Path: "9/quader-hello-1.3-1.noarch.rpm", Name: "quader-hello", EVR: "1.3-1"},
		{Root: "9/a", Path: "9/quader-hello-1.3-1.noarch.rpm", Name: "quader-hello", EVR: "1:1.3-1"},
		{Root: "9", Path: "9/quader-hello-1.4-1.noarch.rpm", Name: "quader-other", EVR: "1.4-1"},
	}
	tw.remote.storedVersions = []rows.PathVersion{
		{Path: "9/quader-hello-1.1-1.noarch.rpm", Name: "quader-hello", EVR: "1:1.1-1"}, // a row names the path
		{Path: "9/quader-hello-0.8-1.noarch.rpm", Name: "quader-hello", EVR: "0.8-1"},
		{Path: "9/quader-hello-0.9-1.noarch.rpm", Name: "quader-hello", EVR: "1:0.9-1"},
	}
	exposer := formats.CapabilitiesOf(New()).PathExposer
	if exposer == nil {
		t.Fatal("the format implements no formats.PathExposer")
	}
	virtual, err := qname.ParseRepo("web/all")
	if err != nil {
		t.Fatal(err)
	}
	local := h.Ref()
	remote := local
	remote.Class = formats.Remote
	for _, c := range []struct {
		name      string
		repo      formats.RepoRef
		addressed qname.Repo
		paths     []string
		hidden    []bool
		pages     []int
	}{
		{
			"a local repository", local, local.Name,
			[]string{
				"quader-hello-1.0-1.noarch.rpm", "quader-hello-1.5-1.noarch.rpm", "quader-hello-1.1-1.noarch.rpm", "quader-hello-1.0-1.noarch.rpm.asc",
				"repodata/repomd.xml", SigningKeyFile,
			},
			[]bool{false, true, true, true, true, true},
			[]int{3},
		},
		{
			"a remote member of a virtual repository", remote, virtual,
			[]string{
				"9/quader-hello-1.1-1.noarch.rpm", "9/quader-hello-1.2-1.noarch.rpm", "9/quader-hello-1.3-1.noarch.rpm", "9/quader-hello-1.4-1.noarch.rpm",
				"9/quader-hello-0.8-1.noarch.rpm", "9/quader-hello-0.9-1.noarch.rpm", "9/quader-hello-0.7-1.noarch.rpm", "9/repodata/repomd.xml",
			},
			[]bool{false, true, true, true, false, true, true, true},
			[]int{7},
		},
		{"a page without a package file", local, local.Name, []string{"repodata/repomd.xml"}, []bool{true}, nil},
		{"a remote itself", remote, remote.Name, []string{"9/quader-hello-1.2-1.noarch.rpm", "9/repodata/repomd.xml"}, []bool{false, false}, nil},
	} {
		tw.exposed.pages = nil
		got, err := exposer.Unexposed(context.Background(), h, formats.ExposureQuery{Repo: c.repo, Addressed: c.addressed, Endpoint: "customers", View: helloBelow("<2.0")}, c.paths)
		if err != nil || !slices.Equal(got, c.hidden) || !slices.Equal(tw.exposed.pages, c.pages) {
			t.Errorf("%s: hidden %v with the reads %v, %v; want %v with %v", c.name, got, tw.exposed.pages, err, c.hidden, c.pages)
		}
	}
}
