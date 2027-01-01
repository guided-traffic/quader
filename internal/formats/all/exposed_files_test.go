package all

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// hiding is the view of an endpoint whose rules expose every package and every version but one.
type hiding string

func (hiding) Package(string) bool              { return true }
func (h hiding) Version(_, version string) bool { return version != string(h) }

// stored is a path of a repository's stored files: the version its format reads in it, and whether an endpoint whose rules cut versions
// hides the file although the decision point admitted the path.
type stored struct {
	class   repository.Class
	path    string
	version string
	hidden  bool
}

// TestR_EP_014_AStoredDocumentWithoutAVersionIsNotExposed: on an endpoint with rules a stored file whose path names no version is a path
// that holds nothing, for every registered format whose rules cut versions; a file of a version is the decision point's, by the version in
// the form the rules name it. A class exposed whole keeps its documents, unless a virtual repository is addressed, whose rules cut them, and
// so does an answer for the repository as a whole. A format without a row fails (R-EP-014, Q-EP-119, Q-EP-78360). Milliseconds, paths only.
func TestR_EP_014_AStoredDocumentWithoutAVersionIsNotExposed(t *testing.T) {
	const local, remote = repository.Local, repository.Remote
	const sum = "0123456789abcdef0123456789abcdef01234567"
	rows := map[formats.ID][]stored{
		"npm": {
			{remote, "@acme/sdk", "", true},
			{remote, "left-pad", "", true},
			{remote, "@acme/sdk/-/sdk-2.1.0.tgz", "2.1.0", false},
		},
		"nuget": {
			{remote, "acme.widgets/index.json", "", true},
			{remote, "acme.widgets/.registration/index.json", "", true},
			{remote, "acme.widgets/1.0.0/acme.widgets.1.0.0.nupkg", "1.0.0", false},
		},
		"cargo": {
			{remote, "ac/me/acme-sdk", "", true},
			{remote, "config.json", "", true},
			{remote, "crates/acme-sdk/acme-sdk-1.0.0.crate", "1.0.0", false},
		},
		"composer": {
			{remote, "p2/acme/hello.json", "", true},
			{remote, "p2/acme/hello~dev.json", "", true},
			{remote, "dist/acme/hello/1.2.0/" + sum + ".zip", "1.2.0", false},
			{remote, "dist/acme/hello/v2.1.0/" + sum + ".zip", "2.1.0", false},
			{remote, "dist/acme/hello~dev/dev-main/" + sum + ".zip", "dev-main", false},
			{remote, "dist/acme/hello~dev/h-" + sum + "/" + sum + ".zip", "", true}, // a version the address does not name
			{local, "acme/hello/1.0.0.zip", "1.0.0", false},
		},
		"maven": {
			{remote, "org/acme/lib/maven-metadata.xml", "", true},
			{remote, "org/acme/lib/maven-metadata.xml.sha1", "", true},
			{remote, "org/acme/lib/1.0/lib-1.0.jar", "1.0", false},
		},
		"go": {
			{remote, "example.com/acme/lib/@v/list", "", true},
			{remote, "example.com/acme/lib/@latest", "", true},
			{remote, "example.com/acme/lib/@v/main.info", "", true},
			{remote, "example.com/acme/lib/@v/v1.0.0.zip", "v1.0.0", false},
			{remote, "sumdb/sum.golang.org/latest", "", false},
		},
		"pub": {
			{remote, "api/packages/acme", "", true}, {remote, "packages/acme/versions/1.0.0.tar.gz", "1.0.0", false},
		},
		"hex": {
			{remote, "packages/acme", "", true},
			{remote, "names", "", true},
			{remote, "versions", "", true},
			{remote, "tarballs/acme-1.0.0.tar", "1.0.0", false},
		},
		"conan": {
			{remote, "v2/conans/search/acme", "", true},
			{remote, "v2/conans/search", "", true},
			{remote, "acme/1.0.0/_/_/0123456789abcdef0123456789abcdef/export/conanfile.py", "1.0.0", false},
		},
		"rubygems": {
			{remote, "info/acme", "", true},
			{remote, "names", "", true},
			{remote, "versions", "", true},
			{remote, "specs.4.8.gz", "", true},
			{remote, "gems/acme-1.0.0.gem", "1.0.0", false},
		},
		"cran": {
			{remote, "src/contrib/PACKAGES", "", true},
			{remote, "src/contrib/PACKAGES.gz", "", true},
			{remote, "src/contrib/acme_1.0-1.tar.gz", "1.0-1", false},
		},
		"rpm": {
			{remote, "repodata/repomd.xml", "", false},
			{local, "repodata/repomd.xml", "", true},
			{local, "acme-1.0-1.x86_64.rpm", "1.0-1", false},
		},
		"apk": {
			{remote, "v3.20/main/x86_64/APKINDEX.tar.gz", "", false},
			{local, "v3.20/main/x86_64/APKINDEX.tar.gz", "", true},
			{local, "v3.20/main/x86_64/acme-1.0.0-r0.apk", "1.0.0-r0", false},
		},
	}
	seam := formathost.NewFilesSeam(nil, formathost.Deps{Formats: formats.Lookup})
	parsed := func(s string) qname.Repo {
		r, err := qname.ParseRepo(s)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	name, virtual := parsed("web/repo"), parsed("web/all")
	ask := func(t *testing.T, id formats.ID, s stored, addressed qname.Repo, v files.ExposureView) bool {
		t.Helper()
		out, err := seam.Unexposed(context.Background(), repository.Repository{Name: name, Format: string(id), Class: s.class},
			files.Exposure{Endpoint: "customers", Addressed: addressed, View: v}, []string{s.path})
		if err != nil {
			t.Fatal(err)
		}
		return len(out) == 1 && out[0]
	}
	for _, f := range formats.List() {
		id := f.Descriptor().ID
		x := f.Exposure()
		if x == nil || !x.Dimensions().Versions {
			if _, listed := rows[id]; listed {
				t.Errorf("%s cuts no versions: take it out of this table", id)
			}
			continue
		}
		if formats.CapabilitiesOf(f).PathExposer != nil {
			continue // it decides its stored paths itself, by its own tests
		}
		if len(rows[id]) == 0 {
			t.Errorf("%s cuts versions and has no row: name its stored documents and one file of a version", id)
		}
		for _, s := range rows[id] {
			c := seam.Classify(repository.Repository{Format: string(id)}, repository.Cleaned{Path: s.path})
			if c.Version != s.version {
				t.Errorf("%s %s names the version %q, want %q", id, s.path, c.Version, s.version)
			}
			if got := ask(t, id, s, name, hiding("")); got != s.hidden {
				t.Errorf("%s %s of a %s repository: hidden %v, want %v", id, s.path, s.class, got, s.hidden)
			}
			if got, want := ask(t, id, s, virtual, hiding("")), s.version == "" && !strings.HasPrefix(s.path, "sumdb/"); got != want {
				t.Errorf("%s %s through a virtual repository: hidden %v, want %v", id, s.path, got, want)
			}
		}
	}

	t.Run("a version in another spelling than the rules' is asked in theirs", func(t *testing.T) {
		s := stored{local, "acme/hello/v2.1.0.zip", "v2.1.0", true}
		if !ask(t, "composer", s, name, hiding("2.1.0")) || ask(t, "composer", s, name, hiding("2.2.0")) {
			t.Error("the archive of a hidden version is exposed under the spelling it was uploaded in, or one of an exposed version is hidden")
		}
	})
	t.Run("an endpoint without rules and a format whose paths the rules decide hide nothing", func(t *testing.T) {
		if ask(t, "npm", stored{remote, "left-pad", "", false}, name, nil) || ask(t, "generic", stored{local, "a/b.bin", "", false}, name, hiding("")) {
			t.Error("a path is hidden that nothing hides")
		}
	})
	t.Run("a page is answered path by path", func(t *testing.T) {
		got, err := seam.Unexposed(context.Background(), repository.Repository{Name: name, Format: "npm", Class: remote},
			files.Exposure{Addressed: name, View: hiding("")}, []string{"left-pad", "left-pad/-/left-pad-1.0.0.tgz", "@acme/sdk"})
		if err != nil || !slices.Equal(got, []bool{true, false, true}) {
			t.Errorf("%v, %v", got, err)
		}
	})
}
