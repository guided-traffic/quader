package formattest_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// declaresNoCopy is the test format without its copier that says why.
type declaresNoCopy struct{ formats.Format }

func (f declaresNoCopy) Descriptor() formats.Descriptor {
	d := f.Format.Descriptor()
	d.NoCopy = "its copies are not built yet"
	return d
}

// copiesNothing is the test format whose copier writes no rows.
type copiesNothing struct{ formats.Format }

func (copiesNothing) OnItemsCopied(context.Context, formats.Tx, formats.CopyEvent) error { return nil }

// claimsNoCopy is the test format whose copier claims the package under another name than the target's.
type claimsNoCopy struct{ formats.Format }

type renamedClaim struct{ formats.PackageWriter }

func (w renamedClaim) Claim(ctx context.Context, t formats.Target, ow formats.OwnershipWrite) error {
	t.Package = "Other"
	return w.PackageWriter.Claim(ctx, t, ow)
}

func (f claimsNoCopy) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	e.Packages = renamedClaim{e.Packages}
	return f.Format.(formats.ItemsCopier).OnItemsCopied(ctx, tx, e)
}

// refusesCopies is the test format whose copier refuses every copy.
type refusesCopies struct{ formats.Format }

func (refusesCopies) OnItemsCopied(context.Context, formats.Tx, formats.CopyEvent) error {
	return errs.E(errs.Conflict, errs.CodeConflict, "no copy")
}

// locksPackages is the test format with a PackagesLocker that locks what lock makes of the names of the paths, sorted and each once.
type locksPackages struct {
	testformat.Format
	lock func(names []string) []string
}

func (f locksPackages) LockPackages(ctx context.Context, _ formats.Tx, w formats.PackageWriter, repo formats.RepoRef, paths []string) error {
	var names []string
	for _, p := range paths {
		names = append(names, f.Classify(formats.Path{Path: p}).Package)
	}
	slices.Sort(names)
	for _, n := range f.lock(slices.Compact(names)) {
		if _, _, err := w.EnsureLocked(ctx, repo, n, n); err != nil {
			return err
		}
	}
	return nil
}

// TestR_STOR_019_TheKitHoldsALockPassToTheCopier: check 31 passes a format whose PackagesLocker locks the packages of an act of several in
// name order and nothing for one package; it fails one that locks for one package, one that leaves a package out and one that locks in
// another order. Milliseconds, two tarballs of a few bytes.
func TestR_STOR_019_TheKitHoldsALockPassToTheCopier(t *testing.T) {
	several := func(names []string) []string {
		if len(names) < 2 {
			return nil
		}
		return names
	}
	for _, c := range []struct {
		name, want string
		lock       func(names []string) []string
	}{
		{name: "the packages of the act", lock: several},
		{name: "one package too", want: "for the paths of one package", lock: func(names []string) []string { return names }},
		{name: "a package less", want: "for the paths of two packages", lock: func(names []string) []string { return several(names)[:len(several(names))/2] }},
		{name: "the other order", want: "for the paths of two packages", lock: func(names []string) []string {
			out := slices.Clone(several(names))
			slices.Reverse(out)
			return out
		}},
	} {
		res := formattest.EvaluateChecks(locksPackages{testformat.New(), c.lock}, sharedFixture(), formattest.CheckCopy).Result(formattest.CheckCopy)
		if got := strings.Join(res.Failures, " "); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("a lock pass of %s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestR_STOR_019_TheKitCopiesAVersionIntoASecondRepository: check 31 passes the test format's copier, which writes the target's version
// from the source's; it fails a copier that writes no rows, one that refuses a copy into an empty repository and one that claims no first version for the
// target's package (R-AUTHZ-018); and it skips with the
// format's NoCopy. A format with package names and the class local that has neither a copier nor a reason is check 1's to fail
// (formats.Validate). Milliseconds, one tarball of a few bytes.
func TestR_STOR_019_TheKitCopiesAVersionIntoASecondRepository(t *testing.T) {
	fx := sharedFixture()
	result := func(f formats.Format) formattest.Result {
		return formattest.EvaluateChecks(f, fx, formattest.CheckCopy).Result(formattest.CheckCopy)
	}
	if res := result(testformat.New()); !res.Passed() {
		t.Errorf("the test format's copier: %+v", res)
	}
	if res := result(declaresNoCopy{testformat.New()}); res.Skipped != "its copies are not built yet" || len(res.Failures) > 0 {
		t.Errorf("a format that declares NoCopy is skipped with its reason: %+v", res)
	}
	for name, f := range map[string]formats.Format{
		"a copier that writes no rows": copiesNothing{testformat.New()}, "a copier that refuses": refusesCopies{testformat.New()},
		"a copier that claims another name": claimsNoCopy{testformat.New()},
	} {
		res := result(f)
		if len(res.Failures) == 0 || !strings.Contains(strings.Join(res.Failures, " "), "check 31") {
			t.Errorf("%s: check 31 passes it: %+v", name, res)
		}
	}
}

// indexedBeside is the test format whose remotes keep their indexes beside the packages: it names one for a path that ends with suffix.
type indexedBeside struct {
	testformat.Format
	suffix string
}

func (f indexedBeside) Remote() formats.RemoteAdapter {
	return indexedRemote{RemoteAdapter: f.Format.Remote(), suffix: f.suffix}
}

type indexedRemote struct {
	formats.RemoteAdapter
	suffix string
}

func (r indexedRemote) NameIndexes(_ context.Context, _ formats.Host, q formats.NameQuery) ([]formats.IndexSet, error) {
	if !strings.HasSuffix(q.Path, r.suffix) {
		return nil, nil
	}
	return []formats.IndexSet{{Paths: []formats.Path{{Path: "index"}}}}, nil
}

// TestR_STOR_019_TheKitHoldsACopysPathToTheNameIndexer: check 31 passes a format whose NameIndexer names an index for the first path of a
// copied unit, and fails one that names none for it. Milliseconds, one tarball of a few bytes.
func TestR_STOR_019_TheKitHoldsACopysPathToTheNameIndexer(t *testing.T) {
	for suffix, want := range map[string]string{"": "", ".other": "names no index"} {
		res := formattest.EvaluateChecks(indexedBeside{testformat.New(), suffix}, sharedFixture(), formattest.CheckCopy).Result(formattest.CheckCopy)
		if got := strings.Join(res.Failures, " "); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("an index for paths that end with %q: %q, want %q", suffix, got, want)
		}
	}
}
