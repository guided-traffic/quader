package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// runsStore is the store over one version's files.
type runsStore struct {
	*twin
	files map[int64]rows.VersionFiles
}

func (s runsStore) VersionFiles(context.Context, []int64) (map[int64]rows.VersionFiles, error) {
	return s.files, nil
}

// runCases are what an install of a version runs (check 11, R-UI-221, R-PYPI-021): the build of its source distribution, always where a
// local repository holds no wheel of it and where no wheel fits otherwise. A remote that holds the source distribution alone cannot say
// that the upstream has no wheel. A version without a file says nothing.
func runCases() []formattest.RunCase {
	of := func(name string, class formats.Class, files map[int64]rows.VersionFiles, want []formats.Run) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{twin: newTwin(), files: files}},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: class}, Package: "six", Version: "1.0"}, Want: want,
		}
	}
	only, fallback := []formats.Run{{Kind: formats.RunSourceOnly}}, []formats.Run{{Kind: formats.RunSourceFallback}}
	return []formattest.RunCase{
		of("a source distribution alone", formats.Local, map[int64]rows.VersionFiles{1: {Sdist: true}}, only),
		of("a source distribution and a wheel", formats.Local, map[int64]rows.VersionFiles{1: {Sdist: true, Wheel: true}}, fallback),
		of("wheels alone", formats.Local, map[int64]rows.VersionFiles{1: {Wheel: true}}, []formats.Run{}),
		of("a remote's source distribution alone", formats.Remote, map[int64]rows.VersionFiles{1: {Sdist: true}}, fallback),
		of("a remote's wheel alone", formats.Remote, map[int64]rows.VersionFiles{1: {Wheel: true}}, []formats.Run{}),
		of("no file", formats.Remote, nil, nil),
	}
}
