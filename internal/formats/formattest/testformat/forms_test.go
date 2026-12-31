package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_BAS_013_ADocumentNamesTheHeaderItChoosesItsFormBy: check 12 asks for a document again with other values of the request headers a
// Bastion forwards. A format that chooses the form by one and does not name it in Vary, on every form, fails with the header and the value;
// one that names it passes. A value only the format's clients send is asked once the fixture names it. Unit, in process, bytes.
func TestR_BAS_013_ADocumentNamesTheHeaderItChoosesItsFormBy(t *testing.T) {
	own := map[string][]string{"Accept": {testformat.ShortType}}
	for _, c := range []struct {
		name  string
		f     testformat.Format
		forms map[string][]string
		want  []string // parts of the one failure; none: the check passes
	}{
		{"both forms name the header", testformat.With(testformat.ServesForms), own, nil},
		{"no form names it", testformat.With(testformat.VariesByAccept), nil, []string{"the document differs", "Accept: text/html", "the answer without it does not name Accept in Vary"}},
		{"one form names it", testformat.With(testformat.NamesAcceptOnOneForm), nil, []string{"the document differs", "Accept: text/html", "the answer to it does not name Accept in Vary"}},
		{"a type of the format's own, unnamed in the fixture", testformat.With(testformat.VariesByOwnType), nil, nil},
		{"a type of the format's own", testformat.With(testformat.VariesByOwnType), own, []string{"the document differs", testformat.ShortType}},
		{"a header no Bastion forwards", testformat.New(), map[string][]string{"User-Agent": {"tf"}}, []string{"Forms names User-Agent, which a Bastion does not forward"}},
		{"a header without a value", testformat.New(), map[string][]string{"accept": nil}, []string{"Forms names accept without a value"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := sharedFixture()
			fx.Forms = c.forms
			res := formattest.EvaluateChecks(c.f, fx, formattest.CheckShared).Result(formattest.CheckShared)
			got := strings.Join(res.Failures, "\n")
			if len(c.want) == 0 {
				if !res.Passed() {
					t.Errorf("check 12 fails: %s", got)
				}
				return
			}
			if res.Passed() {
				t.Fatal("check 12 passes")
			}
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("the failure does not say %q:\n%s", w, got)
				}
			}
		})
	}
}

// TestR_BAS_086_TheKitJudgesEveryFormOfADocument: the checks that judge what a document says run once more per form of the fixture. A
// format whose short form alone lists the packages of others fails check 21, with the form in the failure; with the forms unnamed it
// passes, one that serves its forms by the same rules passes every one of these checks, and a failure every form has alike is reported once.
// Unit, in process, bytes.
func TestR_BAS_086_TheKitJudgesEveryFormOfADocument(t *testing.T) {
	own := map[string][]string{"Accept": {testformat.ShortType}}
	judging := []formattest.Check{
		formattest.CheckPackageShape, formattest.CheckExposedDocuments, formattest.CheckDelivery, formattest.CheckHidden,
		formattest.CheckCaller, formattest.CheckLinks, formattest.CheckBastion,
	}
	const lists, late = "the body differs between a reader of the repository and a reader of ", "came after the status line"
	for _, c := range []struct {
		name  string
		f     testformat.Format
		forms map[string][]string
		want  string // part of each failure of check 21; empty: every check passes
		form  bool   // each failure names the form
	}{
		{"both forms keep the rules", testformat.With(testformat.ServesForms), own, "", false},
		{"the short form lists another package", testformat.New(string(testformat.ServesForms), string(testformat.ShortListsAnotherPackage)), own, lists, true},
		{"the short form lists another package, unnamed in the fixture", testformat.New(string(testformat.ServesForms), string(testformat.ShortListsAnotherPackage)), nil, "", false},
		{"a value the format answers as the default", testformat.With(testformat.ShortListsAnotherPackage), map[string][]string{"Accept": {"application/json"}}, "", false},
		{"a defect of both forms", testformat.New(string(testformat.ServesForms), string(testformat.DecidesAfterItsStatusLine)), own, late, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := sharedFixture()
			fx.Forms = c.forms
			rep := formattest.EvaluateChecks(c.f, fx, judging...)
			if c.want == "" {
				if failed := rep.Failed(); len(failed) > 0 {
					t.Fatalf("failed checks = %v:\n%v", failed, rep)
				}
				return
			}
			if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckPackageShape}) {
				t.Fatalf("failed checks = %v, want check 21 alone:\n%v", failed, rep)
			}
			for _, msg := range rep.Result(formattest.CheckPackageShape).Failures {
				if !strings.Contains(msg, c.want) || strings.HasPrefix(msg, "asked with Accept: "+testformat.ShortType+": ") != c.form {
					t.Errorf("the failure: %s", msg)
				}
			}
		})
	}
}
