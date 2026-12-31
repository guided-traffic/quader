package pub

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// runsStore is the store over one version whose attributes name the build hooks.
type runsStore struct {
	*twin
	hooks []string
}

func (s runsStore) ViewVersions(context.Context, []rows.VersionKey, bool) ([]rows.ViewVersion, error) {
	return []rows.ViewVersion{{ID: 1, Version: "1.0.0", Pubspec: []byte(pubtest.JSON(pubtest.Spec{Name: "acme_core", Version: "1.0.0"})), Hooks: s.hooks}}, nil
}

// runCases are what the build of a project that depends on a package runs of it (check 11, R-UI-221, R-PUB-026): its build hooks, of a local
// and of a cached version alike. A version whose attributes name none says nothing: its archive has none, or Quader did not read it.
func runCases() []formattest.RunCase {
	of := func(name string, class formats.Class, hooks ...string) formattest.RunCase {
		c := formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{twin: newTwin(), hooks: hooks}},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: class}, Package: "acme_core", Version: "1.0.0"},
		}
		if len(hooks) > 0 {
			c.Want = []formats.Run{{Kind: formats.RunBuildHook, Names: hooks}}
		}
		return c
	}
	return []formattest.RunCase{
		of("a build hook", formats.Local, "hook/build.dart"), of("both in a remote", formats.Remote, "hook/build.dart", "hook/link.dart"),
		of("none", formats.Local),
	}
}

// TestR_PUB_004_AVersionKeepsTheBuildHooksOfItsArchive: the attributes of a published and of a fetched version name the archive's build
// hooks, and another archive the upstream has at the path gives the version its own. In-memory hosts, archives of a few hundred bytes.
func TestR_PUB_004_AVersionKeepsTheBuildHooksOfItsArchive(t *testing.T) {
	const both = `{"description":"The package kit_core of the tests.","hooks":["hook/build.dart","hook/link.dart"]}`
	s := kitSpec(kitKept)
	s.Extra = map[string]string{"hook/build.dart": "void main() {}\n", "hook/link.dart": "void main() {}\n"}
	attributes := func(h *formattest.Host, want string) {
		t.Helper()
		if _, v, ok := h.VersionRows(kitPackage, kitKept); !ok || string(v.Attributes) != want {
			t.Errorf("the attributes %s, want %s", v.Attributes, want)
		}
	}
	local := formattest.NewHost(New(), hostOptions())
	if err := published(s)(local); err != nil {
		t.Fatal(err)
	}
	attributes(local, both)

	h, p := remoteHost(kitRemote(kitKept)), formats.Path{Path: archivePath(kitPackage, kitKept)}
	for _, c := range []struct {
		archive []byte
		want    string
	}{{pubtest.Archive(s), both}, {kitArchive(kitKept), `{"description":"The package kit_core of the tests."}`}, {pubtest.Archive(s), both}} {
		ins, err := remoteAdapter{f: New()}.InspectFill(context.Background(), h.FillContext(), p, formattest.Spool(c.archive))
		if err == nil {
			_, err = h.Fill(context.Background(), p, mediaArchive, c.archive, ins)
		}
		if err != nil {
			t.Fatal(err)
		}
		attributes(h, c.want)
	}
}
