package formattest

import (
	"context"
	"maps"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// CheckCleanupProtector is the kit's case of a formats.CleanupProtector (storage.md R-STOR-038, Q-STOR-829), which a format's unit test
// calls with its data port seeded: the answer for the packages pkgs asked together is the union of the answers for each asked alone, a
// package the repository does not hold and an empty list answer nothing, and no package or version is named without a protection. pkgs
// must name at least two packages, at least one of them protected, so that the page is a page. It returns the answer for pkgs together
// for the test's own assertions.
func CheckCleanupProtector(t testing.TB, p formats.CleanupProtector, ports formats.DataPorts, repo formats.RepoRef, pkgs []string) map[string]map[string][]formats.Protection {
	t.Helper()
	ctx := context.Background()
	if len(pkgs) < 2 {
		t.Fatalf("CheckCleanupProtector needs at least two packages, got %v", pkgs)
	}
	const absent = "quader-kit-absent-package"
	all, err := p.CleanupProtected(ctx, ports, repo, append(append([]string{}, pkgs...), absent))
	if err != nil {
		t.Fatalf("the packages together: %v", err)
	}
	if len(all) == 0 {
		t.Errorf("none of %v is protected: the case needs a protected package", pkgs)
	}
	if got, ok := all[absent]; ok {
		t.Errorf("a package the repository does not hold is named: %v", got)
	}
	alone := map[string]map[string][]formats.Protection{}
	for _, pkg := range pkgs {
		one, err := p.CleanupProtected(ctx, ports, repo, []string{pkg})
		if err != nil {
			t.Fatalf("%s alone: %v", pkg, err)
		}
		for name := range one {
			if name != pkg {
				t.Errorf("%s alone names the package %s", pkg, name)
			}
		}
		maps.Copy(alone, one)
	}
	for name, versions := range all {
		if len(versions) == 0 {
			t.Errorf("%s is named without a protected version", name)
		}
		for v, ps := range versions {
			if len(ps) == 0 {
				t.Errorf("%s %s is named without a protection", name, v)
			}
		}
	}
	if !reflect.DeepEqual(all, alone) {
		t.Errorf("the packages together answer %v, each alone %v", all, alone)
	}
	if none, err := p.CleanupProtected(ctx, ports, repo, nil); err != nil || len(none) != 0 {
		t.Errorf("no package: %v, %v", none, err)
	}
	return all
}
