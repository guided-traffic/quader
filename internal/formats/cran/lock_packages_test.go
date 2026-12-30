package cran

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// lockWriter notes the packages locked by name.
type lockWriter struct {
	formats.PackageWriter
	names []string
}

func (w *lockWriter) EnsureLocked(_ context.Context, _ formats.RepoRef, name, _ string) (formats.PackageRef, bool, error) {
	w.names = append(w.names, name)
	return formats.PackageRef{}, false, nil
}

// TestR_CRAN_014_AnActOfSeveralPackagesLocksThemInNameOrder: the lock pass takes each package of the paths once and in name order; the
// paths of one package lock nothing, and neither does a remote repository, whose fill holds its item's row first. Microseconds, no data.
func TestR_CRAN_014_AnActOfSeveralPackagesLocksThemInNameOrder(t *testing.T) {
	for _, c := range []struct {
		name  string
		class formats.Class
		paths []string
		want  []string
	}{
		{"several", formats.Local, []string{"src/contrib/bb_1.0.tar.gz", "bin/windows/contrib/4.6/aa_1.0.zip", "src/contrib/aa_1.0.tar.gz"}, []string{"aa", "bb"}},
		{"one", formats.Local, []string{"src/contrib/aa_1.0.tar.gz", "bin/windows/contrib/4.6/aa_1.0.zip", "src/contrib/PACKAGES"}, nil},
		{"a remote", formats.Remote, []string{"src/contrib/bb_1.0.tar.gz", "bin/windows/contrib/4.6/aa_1.0.zip", "src/contrib/aa_1.0.tar.gz"}, nil},
	} {
		w := &lockWriter{}
		err := New().LockPackages(t.Context(), nil, w, formats.RepoRef{ID: 1, Class: c.class}, c.paths)
		if err != nil || !slices.Equal(w.names, c.want) {
			t.Errorf("%s: locked %q, %v; want %q", c.name, w.names, err, c.want)
		}
	}
}
