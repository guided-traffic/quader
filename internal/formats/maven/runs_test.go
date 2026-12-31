package maven

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

// runsStore is the store over one version's facts and files.
type runsStore struct {
	*twin
	facts string
	files []rows.ViewFile
}

func (s runsStore) ViewVersions(context.Context, []rows.VersionRef, bool) (map[int64]rows.ViewVersion, error) {
	return map[int64]rows.ViewVersion{1: {Attributes: []byte(s.facts), Files: s.files}}, nil
}

// runCases are what the build of a project that has a version's main JAR on its class path runs of it (check 11, R-UI-221, R-MVN-023): the
// annotation processors the JAR names, while the version holds it.
func runCases() []formattest.RunCase {
	const processors = `{"packaging":"jar","java":"17","processors":["org.acme.A","org.acme.B"]}`
	of := func(name string, class formats.Class, facts, extension string, want []formats.Run) formattest.RunCase {
		file := rows.ViewFile{Path: folderOf("org.acme", "lib", "1.0") + "/lib-1.0." + extension, Extension: extension}
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{twin: newTwin(), facts: facts, files: []rows.ViewFile{file}}},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: class}, Package: "org.acme:lib", Version: "1.0"}, Want: want,
		}
	}
	run := []formats.Run{{Kind: formats.RunAnnotationProcessor, Names: []string{"org.acme.A", "org.acme.B"}}}
	return []formattest.RunCase{
		of("two processors", formats.Local, processors, "jar", run),
		of("two in a remote", formats.Remote, processors, "jar", run),
		of("none", formats.Local, `{"packaging":"jar","java":"17"}`, "jar", nil),
		of("a main JAR that is gone", formats.Local, processors, "pom", nil),
	}
}
