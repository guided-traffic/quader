package rubygems

import (
	"context"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// runsStore is the store over one version's files.
type runsStore struct {
	*twin
	files []rows.ViewFile
}

func (s runsStore) ViewFiles(context.Context, []int64, bool) ([]rows.ViewFile, error) {
	return s.files, nil
}

// runCases are what an install of a version runs (check 11, R-UI-221, R-GEMS-024): the build of the extensions its specifications list,
// always where every file of a local repository lists some, else where no file without one fits. A version none of whose files lists any
// says nothing where a file was not read.
func runCases() []formattest.RunCase {
	file := func(platform, spec string) rows.ViewFile {
		return rows.ViewFile{VersionID: 1, Platform: platform, Spec: []byte(spec)}
	}
	unread := rows.ViewFile{VersionID: 1, Platform: "x86-mingw32", Spec: []byte(rows.NoSpec), Unread: true}
	linux, darwin := file("x86_64-linux", `{"extensions":[]}`), file("arm64-darwin", `{"extensions":["ext/b/Rakefile","ext/a/extconf.rb"]}`)
	pure, plain := file(rows.Ruby, `{"extensions":["ext/a/extconf.rb"]}`), file(rows.Ruby, `{"extensions":[]}`)
	of := func(name string, class formats.Class, files []rows.ViewFile, want []formats.Run) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{twin: newTwin(), files: files}},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: class}, Package: "Acme_Tools", Version: "1.0"}, Want: want,
		}
	}
	runs := func(k formats.RunKind, paths ...string) []formats.Run { return []formats.Run{{Kind: k, Names: paths}} }
	return []formattest.RunCase{
		of("an extension", formats.Local, []rows.ViewFile{pure}, runs(formats.RunExtensions, "ext/a/extconf.rb")),
		of("one in every file, the pure gem's first", formats.Local, []rows.ViewFile{darwin, pure},
			runs(formats.RunExtensions, "ext/a/extconf.rb", "ext/b/Rakefile")),
		of("a platform's gem without one", formats.Local, []rows.ViewFile{pure, linux}, runs(formats.RunExtensionsFallback, "ext/a/extconf.rb")),
		of("a file that was not read beside one", formats.Local, []rows.ViewFile{pure, unread}, runs(formats.RunExtensionsFallback, "ext/a/extconf.rb")),
		of("a remote's extension", formats.Remote, []rows.ViewFile{pure}, runs(formats.RunExtensionsFallback, "ext/a/extconf.rb")),
		of("none", formats.Local, []rows.ViewFile{plain, linux}, []formats.Run{}),
		of("none in a remote", formats.Remote, []rows.ViewFile{plain}, []formats.Run{}),
		of("none beside a file that was not read", formats.Remote, []rows.ViewFile{plain, unread}, nil),
	}
}

// TestR_GEMS_024_AStoredGemSaysWhatItsInstallationRuns: the extensions of a pushed and of a fetched .gem reach the version's page. In
// process, two gems of about 4 KB, milliseconds.
func TestR_GEMS_024_AStoredGemSaysWhatItsInstallationRuns(t *testing.T) {
	s := gemtest.Spec{Name: kitGem, Version: kitKept, Extensions: []string{"ext/kit/extconf.rb"}}
	local, remote := formattest.NewHost(New(), hostOptions()), remoteHost(kitRemote(kitKept))
	if err := pushed(s)(local); err != nil {
		t.Fatal(err)
	}
	fillAt(t, remote, gemtest.Path(s), gemtest.Gem(s), formats.Digests{})
	for want, h := range map[formats.RunKind]*formattest.Host{formats.RunExtensions: local, formats.RunExtensionsFallback: remote} {
		var vs []formats.ViewVersion
		for id := range h.FormatData(ID).(*twin).versions {
			vs = append(vs, formats.ViewVersion{ID: formats.VersionID(id), Repo: h.Ref()})
		}
		out, err := viewAdapter{}.Describe(context.Background(), h, vs, formats.ViewDetails, nil)
		if err != nil || len(vs) != 1 {
			t.Fatalf("%d versions, %v", len(vs), err)
		}
		if got := out[vs[0].ID].Runs; !reflect.DeepEqual(got, []formats.Run{{Kind: want, Names: s.Extensions}}) {
			t.Errorf("runs %+v, want %s", got, want)
		}
	}
}
