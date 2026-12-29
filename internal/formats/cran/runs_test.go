package cran

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// runsStore is the store over the files of one version, the first of which speaks for it.
type runsStore struct {
	Store
	files []rows.ViewFile
}

func (s runsStore) ViewLeads(context.Context, []int64) ([]rows.ViewFile, error) {
	return s.files[:1], nil
}

func (s runsStore) ViewFiles(context.Context, []int64) ([]rows.ViewFile, error) { return s.files, nil }

// runCases are what R runs of a version when it installs it (check 11, R-UI-221, R-CRAN-025): the source package's R code, and the
// compilation of its sources where the DESCRIPTION asks for one; a binary package was built elsewhere.
func runCases() []formattest.RunCase {
	file := func(dir, name, description string) rows.ViewFile {
		f := rows.ViewFile{VersionID: 1, File: rows.File{Dir: dir, File: name, Name: "acmeplot", Version: "1.0"}}
		f.Description = []byte(description)
		return f
	}
	of := func(name string, want []formats.Run, files ...rows.ViewFile) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{files: files}},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: formats.Local}, Package: "acmeplot", Version: "1.0"}, Want: want,
		}
	}
	const compiled, plain = `[["Package","acmeplot"],["NeedsCompilation","yes"]]`, `[["Package","acmeplot"],["NeedsCompilation","no"]]`
	binary := file("bin/windows/contrib/4.6", "acmeplot_1.0.zip", compiled)
	return []formattest.RunCase{
		of("sources to compile", []formats.Run{{Kind: formats.RunSourceInstall, Names: []string{formats.RunCompiledCode}}},
			file(dirSources, "acmeplot_1.0.tar.gz", compiled), binary),
		of("R code alone", []formats.Run{{Kind: formats.RunSourceInstall}}, file(dirSources, "acmeplot_1.0.tar.gz", plain)),
		of("a binary alone", []formats.Run{}, binary),
	}
}
