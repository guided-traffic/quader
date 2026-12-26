package rpm

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

// R-RPM-016 (Q-RPM-59): a cached package is the version the row of its path names, also where the file's name gives none; the name alone
// says nothing then, which is what the check before the fetch has (H-5101). Unit, microseconds, one row.
func TestR_RPM_016_ACachedPackageIsTheVersionItsRowNames(t *testing.T) {
	const file = "Packages/quader-test-rpm.rpm"
	f, tw, p := New(), newTwin(), formats.Path{Path: file}
	if info := f.Classify(p); info.Kind != formats.Content || info.Package != "" || info.Version != "" {
		t.Errorf("the path says %+v; want a package file of no version", info)
	}
	identity := func() [2]string {
		name, version := f.fillIdentity(context.Background(), nil, formats.CommitEvent{Path: p, Data: tw})
		return [2]string{name, version}
	}
	if got := identity(); got != [2]string{} {
		t.Errorf("without a row the file is stored as %q; want no version", got)
	}
	tw.remote.pkgs = []rows.RemotePackage{{Path: file, Name: "quader-test-rpm", EVR: "1:1.0-1.el9"}}
	if got := identity(); got != [2]string{"quader-test-rpm", "1:1.0-1.el9"} {
		t.Errorf("with a row the file is stored as %q; want the row's version", got)
	}
}
