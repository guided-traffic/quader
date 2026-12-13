package files

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// copySeam answers the copy facts by format: "generic" is served at /files/, "copier" has package names and a copier, "nocopy" has
// package names and a reason, "claims" has a copier and claims.
type copySeam struct{ packageSeam }

func (*copySeam) CopyFacts(repo repository.Repository) CopyFacts {
	switch repo.Format {
	case "generic":
		return CopyFacts{Known: true, Files: true}
	case "copier":
		return CopyFacts{Known: true, PackageNames: true, Copier: true}
	case "claims":
		return CopyFacts{Known: true, PackageNames: true, Copier: true, Claims: true}
	}
	return CopyFacts{Known: true, PackageNames: true, NoCopy: "its copier is not built"}
}

// TestR_STOR_019_TheTargetsFormatDecidesHowACopyIsTaken: a repository served at /files/ takes files one by one, below the source path
// only in another repository; a repository of another format refuses (422 not_a_package); one of the same format takes versions at
// their own paths through its copier (a format with claims after the shadowing check), refuses another target path (422
// target_path_fixed), and without a copier answers 422 copy_not_supported with its reason. Microseconds, no data.
func TestR_STOR_019_TheTargetsFormatDecidesHowACopyIsTaken(t *testing.T) {
	s := &Service{formats: &copySeam{}}
	repo := func(id, format string) repository.Repository {
		return repository.Repository{ID: id, Format: format, Class: repository.Local}
	}
	for _, tc := range []struct {
		name     string
		src, tgt repository.Repository
		from, to string
		code     string
		versions bool
	}{
		{"generic into generic", repo("1", "generic"), repo("2", "generic"), "a/b", "c/d", "", false},
		{"a format's files into generic", repo("1", "copier"), repo("2", "generic"), "a/b", "c", "", false},
		{"generic into a format", repo("1", "generic"), repo("2", "copier"), "a/b", "a/b", errs.CodeNotAPackage, false},
		{"another format", repo("1", "nocopy"), repo("2", "copier"), "a/b", "a/b", errs.CodeNotAPackage, false},
		{"the same format with a copier", repo("1", "copier"), repo("2", "copier"), "a/b", "a/b", "", true},
		{"another target path", repo("1", "copier"), repo("2", "copier"), "a/b", "x/b", errs.CodeTargetPathFixed, false},
		{"no copier", repo("1", "nocopy"), repo("2", "nocopy"), "a/b", "a/b", errs.CodeCopyNotSupported, false},
		{"a format with claims", repo("1", "claims"), repo("2", "claims"), "a/b", "a/b", "", true},
		{"a version into its own repository", repo("1", "copier"), repo("1", "copier"), "a/b", "a/b", errs.CodeInvalidPath, false},
		{"generic below the source in one repository", repo("1", "generic"), repo("1", "generic"), "a", "a/b", errs.CodeInvalidPath, false},
		{"generic beside the source in one repository", repo("1", "generic"), repo("1", "generic"), "a", "ab", "", false},
	} {
		op := copyOp{req: CopyRequest{SourcePath: tc.from, TargetPath: tc.to}, source: tc.src, target: tc.tgt}
		err := s.copyMode(&op)
		got := ""
		if e, ok := errs.As(err); ok {
			got = e.Code
		}
		if got != tc.code || op.versions != tc.versions || op.claims != (tc.versions && tc.tgt.Format == "claims") {
			t.Errorf("%s: code %q versions %v, want %q %v (%v)", tc.name, got, op.versions, tc.code, tc.versions, err)
		}
	}
}

// TestR_STOR_019_ARefusedItemRefusesItsWholeUnit: one item a unit may not take refuses the unit, reported for every file of it; the
// first refused unit ends the rest under stopOnError. Microseconds, no data.
func TestR_STOR_019_ARefusedItemRefusesItsWholeUnit(t *testing.T) {
	s := &Service{}
	op := copyOp{target: repository.Repository{Format: "generic"}}
	u := items.CopyUnit{Key: "v1", Files: []items.CopyFile{{Source: "p/1/a", Target: "p/1/a"}, {Source: "p/1/b", Target: "p/1/b"}}}
	msgs := s.refuseUnit(t.Context(), op, u, []bool{true, false}, []bool{true, true}, 0)
	if len(msgs) != 2 || msgs[0].Path != "p/1/b" || msgs[0].Code != errs.CodeForbidden || msgs[1].Path != "p/1/a" || msgs[1].Code != errs.CodeForbidden {
		t.Fatalf("a unit with one refused source: %+v", msgs)
	}
	if msgs := s.refuseUnit(t.Context(), op, u, []bool{true, true}, []bool{true, false}, 0); len(msgs) != 2 || msgs[0].Path != "p/1/b" {
		t.Fatalf("a unit with one refused target: %+v", msgs)
	}
	if msgs := s.refuseUnit(t.Context(), op, u, []bool{true, true}, []bool{true, true}, 0); msgs != nil {
		t.Fatalf("an allowed unit: %+v", msgs)
	}
}

// shadowSeam answers the shadowing check by name: "lodash" is served by a remote (refused), "@acme/ui" is served and the caller holds
// manage (proceeds, shadowing), any other name is clear. It counts the checks.
type shadowSeam struct {
	copySeam
	asked map[string]int
}

func (s *shadowSeam) CopyShadowCheck(_ context.Context, _ repository.Repository, _ *authz.Index, _ authz.Subject, name string) (ShadowResult, error) {
	s.asked[name]++
	switch name {
	case "lodash":
		return ShadowResult{Refusal: errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, "shadows")}, nil
	case "@acme/ui":
		return ShadowResult{Proceed: true, Shadowed: []items.ShadowPair{{Virtual: "it/npm-all", Remote: "it/npm-remote"}}}, nil
	}
	return ShadowResult{Proceed: true}, nil
}

// TestR_STOR_019_TheShadowingCheckRunsOncePerNameAndRefusesItsUnits: a copy into a format with claims asks the shadowing check once
// per package name of the operation; a name it refuses refuses every unit of the name, per item with the check's code, and a unit that
// passes carries what the copy records; a file that is no version is not asked about. Microseconds, no data.
func TestR_STOR_019_TheShadowingCheckRunsOncePerNameAndRefusesItsUnits(t *testing.T) {
	seam := &shadowSeam{asked: map[string]int{}}
	s := &Service{formats: seam}
	unit := func(pkg, version string, files ...string) items.CopyUnit {
		u := items.CopyUnit{Version: &items.CopyVersion{Package: pkg, Version: version, TargetPackage: pkg, TargetVersion: version}}
		for _, f := range files {
			u.Files = append(u.Files, items.CopyFile{Source: f, Target: f})
		}
		return u
	}
	units := []items.CopyUnit{
		unit("lodash", "4.17.21", "lodash/-/lodash-4.17.21.tgz"),
		unit("@acme/ui", "1.4.0", "@acme/ui/-/ui-1.4.0.tgz", "@acme/ui/-/ui-1.4.0.sigstore"),
		unit("lodash", "4.17.20", "lodash/-/lodash-4.17.20.tgz"),
		unit("@acme/ui", "1.5.0", "@acme/ui/-/ui-1.5.0.tgz"),
		{Files: []items.CopyFile{{Source: "README", Target: "README"}}},
	}
	b := &CopyBinding{}
	c := Caller{Access: &access{allow: true}}
	allowed, msgs, err := s.shadowUnits(t.Context(), c, copyOp{}, units, b)
	if err != nil {
		t.Fatal(err)
	}
	if seam.asked["lodash"] != 1 || seam.asked["@acme/ui"] != 1 || len(seam.asked) != 2 {
		t.Errorf("checks asked: %v", seam.asked)
	}
	if len(msgs) != 2 || msgs[0].Code != errs.CodeShadowsRemotePackage || msgs[1].Path != "lodash/-/lodash-4.17.20.tgz" {
		t.Errorf("messages: %+v", msgs)
	}
	if len(allowed) != 3 || allowed[0].Shadow.Package != "@acme/ui" || len(allowed[0].Shadow.Shadowed) != 1 || allowed[2].Version != nil {
		t.Errorf("allowed: %+v", allowed)
	}
	if _, ok := b.Bases["@acme/ui"]; !ok || len(b.Bases) != 2 {
		t.Errorf("the binding's bases: %v", b.Bases)
	}
	// Under stopOnError the units after the first refused one are not run.
	allowed, _, err = s.shadowUnits(t.Context(), c, copyOp{req: CopyRequest{StopOnError: true}}, units, &CopyBinding{})
	if err != nil || len(allowed) != 0 {
		t.Errorf("stopOnError: %d units, %v", len(allowed), err)
	}
	// A seam without the check refuses the copy.
	if _, _, err := (&Service{formats: &copySeam{}}).shadowUnits(t.Context(), c, copyOp{}, units, &CopyBinding{}); errs.KindOf(err) != errs.Internal {
		t.Errorf("no check wired: %v", err)
	}
}
