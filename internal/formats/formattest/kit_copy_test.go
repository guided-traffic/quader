package formattest_test

import (
	"context"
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
