package cargo

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// runsStore is the store over one version's facts.
type runsStore struct {
	*twin
	facts string
}

func (s runsStore) ViewVersions(context.Context, []int64, bool, bool) ([]rows.ViewVersion, error) {
	return []rows.ViewVersion{{ID: 1, Facts: []byte(s.facts)}}, nil
}

// runCases are what a build of a project that depends on a crate runs of it (check 11, R-UI-221, R-CARGO-023): its build script and, for
// a procedural macro, the crate itself, of a local and of a cached version alike. A crate whose .crate was not read says nothing.
func runCases() []formattest.RunCase {
	of := func(name string, class formats.Class, facts string, want []formats.Run) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{twin: newTwin(), facts: facts}},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: class}, Package: "acme_core", Version: "1.0.0"}, Want: want,
		}
	}
	script, macro := formats.Run{Kind: formats.RunBuildScript, Names: []string{"build.rs"}}, formats.Run{Kind: formats.RunProcMacro}
	return []formattest.RunCase{
		of("a build script", formats.Local, `{"buildScripts":["build.rs"]}`, []formats.Run{script}),
		of("a procedural macro", formats.Local, `{"buildScripts":[],"procMacro":true}`, []formats.Run{macro}),
		of("both in a remote", formats.Remote, `{"buildScripts":["build.rs"],"procMacro":true}`, []formats.Run{script, macro}),
		of("neither", formats.Local, `{"buildScripts":[]}`, []formats.Run{}),
		of("a .crate that was not read", formats.Remote, `{"unread":true}`, nil),
	}
}

// TestR_CARGO_007_APublishKeepsWhatABuildRuns: the version of a publish keeps the build script and the procedural macro of its .crate, and
// one without either that it has none. In process, two .crates of a few hundred bytes, milliseconds.
func TestR_CARGO_007_APublishKeepsWhatABuildRuns(t *testing.T) {
	for want, s := range map[string]cargotest.Spec{
		`"buildScripts":["build.rs"],"procMacro":true}`: {Files: map[string]string{"build.rs": "fn main() {}\n"}, ProcMacro: true},
		`"buildScripts":[]}`:                            {},
	} {
		s.Name, s.Version = "acme_core", "1.0.0"
		h := formattest.NewHost(New(), hostOptions())
		if err := published(s)(h); err != nil {
			t.Fatal(err)
		}
		if facts := string(h.FormatData(ID).(*twin).versions[0].Facts); !strings.HasSuffix(facts, want) {
			t.Errorf("facts %s, want %s", facts, want)
		}
	}
}
