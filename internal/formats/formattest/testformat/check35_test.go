package testformat_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// majorRange is an exposure adapter whose range is ">=N" over a version's major number, so that the test format narrows versions.
type majorRange struct{}

func (majorRange) bound(expr string) (int, bool) {
	rest, ok := strings.CutPrefix(expr, ">=")
	n, err := strconv.Atoi(rest)
	return n, ok && err == nil
}

func (m majorRange) ValidateRange(expr string) error {
	if _, ok := m.bound(expr); !ok {
		return errors.New("not >=N")
	}
	return nil
}

func (m majorRange) InRange(v, expr string) bool {
	major, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(major)
	lo, ok := m.bound(expr)
	return err == nil && ok && n >= lo
}

func (majorRange) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true}
}

// exposed is the test format with an exposure adapter that narrows versions and the package view such a format needs (Register).
type exposed struct{ testformat.Searcher }

func (exposed) Exposure() formats.ExposureAdapter { return majorRange{} }

// exposedFixture is the shared fixture with check 35's local documents: left-pad at 1.0.0 and 2.0.0, the package document with 2.0.0
// hidden. The remote half reads the Delivery fixture, whose rule refuses 2.0.0, and the virtual half the Merge fixture's case, whose
// merge lists 1.0.0 to 4.0.0, with 4.0.0 hidden.
func exposedFixture() formattest.Fixture {
	fx := sharedFixture()
	both := func(h *formattest.Host) error {
		for _, v := range []string{"1.0.0", "2.0.0"} {
			if err := testformat.Publish(context.Background(), h, "left-pad", v); err != nil {
				return err
			}
		}
		return nil
	}
	fx.View = &formattest.ViewFixture{Versions: []string{"1.0.0", "2.0.0"}, Package: "left-pad", RunsNothing: "the test format's packages have no code", Seed: both}
	fx.Exposure = &formattest.ExposureFixture{
		Ranges:    []formattest.ExposureRange{{Range: ">=2", In: []string{"2.0.0"}, Out: []string{"1.0.0"}}},
		Refused:   []string{"", "2", "<=2"},
		Documents: []string{"left-pad"},
		Hidden:    "2.0.0",
		// check 35's own remote case: three versions, the middle one hidden.
		Remote: &formattest.ExposedRemote{
			Remote: fx.Delivery.Remote, Package: "left-pad", Versions: []string{"1.0.0", "2.0.0", "3.0.0"}, Hidden: "2.0.0",
			Documents: []string{"left-pad"},
			Seed: func(h *formattest.Host) error {
				for _, v := range []string{"1.0.0", "2.0.0", "3.0.0"} {
					if err := testformat.Publish(context.Background(), h, "left-pad", v); err != nil {
						return err
					}
				}
				return nil
			},
		},
	}
	m := *fx.Merge
	m.Cases = slices.Clone(m.Cases)
	m.Cases[0].Hidden = "4.0.0"
	fx.Merge = &m
	return fx
}

// TestR_EP_018_KitCheck35: a format whose exposure adapter narrows versions serves its local, remote and virtual documents on an
// endpoint whose rule hides a version without naming it (endpoints.md R-EP-018, H-295). The test format, which filters its package
// document and a virtual repository's merged document by the endpoint's view, passes check 35; with IgnoresExposure, a handler that
// forgets the filter, it fails check 35 and no other check, on the three classes and on the fixture's own remote case. A fixture without
// documents, a remote case without a hidden version, with a hidden version that is no version of the View fixture or of the merge case
// or is part of another, a Merge fixture that names no hidden version, and a format without an adapter that is given documents or a
// merge case's hidden version fail it too. A client's reach (ExposureFixture.Reach) is what is judged: one that follows the document on
// the same endpoint passes, one whose text names the hidden version or that cannot follow the document fails; the Exposure fixture's
// Seed runs after the View fixture's, and its own virtual case needs a hidden version. That npm, NuGet, Maven, Go, OCI and RPM pass it is
// each format's conformance test. Unit, the kit's in-memory host, tarballs of a few hundred bytes; milliseconds.
func TestR_EP_018_KitCheck35(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	check := func(f formats.Format, fx formattest.Fixture) formattest.Result {
		return formattest.EvaluateChecks(f, fx, formattest.CheckExposedDocuments).Result(formattest.CheckExposedDocuments)
	}
	t.Run("R-EP-018 the test format passes check 35", func(t *testing.T) {
		if res := check(exposed{testformat.Searching(testformat.New())}, exposedFixture()); !res.Passed() {
			t.Fatalf("check 35 fails: %v", res.Failures)
		}
	})
	t.Run("R-EP-018 a client's reach that follows a document on the same endpoint passes check 35", func(t *testing.T) {
		fx := exposedFixture()
		x := *fx.Exposure
		x.Reach = func(path string, doc []byte, get func(string) (*formattest.Response, error)) (string, error) {
			again, err := get(path)
			if err != nil {
				return "", err
			}
			return string(doc) + again.Body.String(), nil
		}
		fx.Exposure = &x
		if res := check(exposed{testformat.Searching(testformat.New())}, fx); !res.Passed() {
			t.Fatalf("check 35 fails: %v", res.Failures)
		}
	})
	t.Run("R-EP-018 a document handler that forgets the exposure filter fails check 35 and no other check", func(t *testing.T) {
		// The wrapped search view stores and ranks nothing, so checks 11 and 23 fail for the sound format too (the view's own tests are
		// kit_view_test.go): the defect changes check 35 alone.
		sound := formattest.EvaluateChecks(exposed{testformat.Searching(testformat.New())}, exposedFixture(), notInspect...).Failed()
		rep := formattest.EvaluateChecks(exposed{testformat.Searching(testformat.With(testformat.IgnoresExposure))}, exposedFixture(), notInspect...)
		if failed := rep.Failed(); !slices.Equal(failed, append(sound, formattest.CheckExposedDocuments)) {
			t.Fatalf("failed checks = %v, want %v and 35:\n%v", failed, sound, rep)
		}
		got := strings.Join(rep.Result(formattest.CheckExposedDocuments).Failures, "\n")
		for _, want := range []string{
			"the local document left-pad names 2.0.0", "the remote document left-pad names 2.0.0", "the virtual document left-pad names 4.0.0",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("failures do not say %q:\n%s", want, got)
			}
		}
	})
	for _, c := range []struct {
		name string
		f    formats.Format
		edit func(fx *formattest.Fixture)
		says string
	}{
		{"no documents", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) { fx.Exposure.Documents = nil }, "names no Documents"},
		{"a hidden version the View fixture does not name", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) { fx.Exposure.Hidden = "3.0.0" }, "is no version"},
		{"a hidden version that is part of another", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) {
			fx.View.Versions, fx.Exposure.Hidden = []string{"1.0.0", "2.0.0", "12.0.0"}, "2.0.0"
		}, "is part of the version"},
		{"a remote case without a hidden version", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) {
			r := *fx.Exposure.Remote
			r.Hidden = ""
			fx.Exposure.Remote = &r
		}, "remote case names no Remote, Package, Documents or Hidden version"},
		{"a Merge fixture without a hidden version", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) {
			fx.Merge.Cases[0].Hidden = ""
		}, "no case of the Merge fixture names a Hidden version"},
		{"a merge case's hidden version its parts do not list", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) {
			fx.Merge.Cases[0].Hidden = "5.0.0"
		}, `merge case "a local and a remote member": the Hidden "5.0.0" is no version`},
		{"documents for a format whose adapter narrows no versions", testformat.New(), func(fx *formattest.Fixture) {
			fx.Merge.Cases[0].Hidden = ""
		}, "the Exposure fixture names documents and the format's exposure adapter narrows no versions"},
		{"a merge case's hidden version for a format whose adapter narrows no versions", testformat.New(), func(fx *formattest.Fixture) {
			fx.Exposure.Documents, fx.Exposure.Hidden = nil, ""
		}, "a case of the Merge fixture names a Hidden version"},
		// The parts a format whose documents link to their versions (RPM) gives the fixture: what a client reads is judged, the seed of
		// the generated index runs after the View fixture's, and an own virtual case stands in for the Merge fixture's.
		{"a text a client reads that names the hidden version", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) {
			fx.Exposure.Reach = func(string, []byte, func(string) (*formattest.Response, error)) (string, error) {
				return "left-pad 2.0.0", nil
			}
		}, "the local document left-pad names 2.0.0"},
		{"a document a client cannot follow", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) {
			fx.Exposure.Reach = func(string, []byte, func(string) (*formattest.Response, error)) (string, error) {
				return "", errors.New("no link")
			}
		}, "a client cannot read what it names (Reach): no link"},
		{"a seed of the generated index that fails", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) {
			fx.Exposure.Seed = func(*formattest.Host) error { return errors.New("no index") }
		}, "the seed of the local repository fails: no index"},
		{"an own virtual case without a hidden version", exposed{testformat.Searching(testformat.New())}, func(fx *formattest.Fixture) {
			fx.Exposure.Virtual = &formattest.ExposedVirtual{Seed: func(*formattest.Host) error { return nil }, Package: "left-pad", Documents: []string{"left-pad"}}
		}, "the Exposure fixture's virtual case names no Seed, Package, Documents or Hidden version"},
	} {
		t.Run("R-EP-018 "+c.name+" fails check 35", func(t *testing.T) {
			fx := exposedFixture()
			x, v, m := *fx.Exposure, *fx.View, *fx.Merge
			m.Cases = slices.Clone(m.Cases)
			fx.Exposure, fx.View, fx.Merge = &x, &v, &m
			c.edit(&fx)
			if res := check(c.f, fx); res.Passed() || !strings.Contains(strings.Join(res.Failures, "\n"), c.says) {
				t.Fatalf("passed %v, want a failure saying %q: %v", res.Passed(), c.says, res.Failures)
			}
		})
	}
}
