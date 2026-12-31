package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_REPO_048_KitCheck42: a format with a formats.NameServer passes check 42 when its answers name the stored documents they rest on, and
// fails it when they name none, one that is not stored, or one of an offline remote, and without a fixture; a fixture of a format without the
// interface fails, and such a format is skipped. Unit, in process, no data, below a millisecond.
func TestR_REPO_048_KitCheck42(t *testing.T) {
	remote := func(stored string) formattest.Fixture {
		fx := sharedFixture()
		fx.NameAnswers = &formattest.NamesFixture{
			Seed: func(*formattest.Host) error { return nil }, Query: formats.NameQuery{Name: "mine"}, Stored: []string{stored},
		}
		return fx
	}
	check := func(f formats.Format, fx formattest.Fixture) formattest.Result {
		return formattest.EvaluateChecks(f, fx, formattest.CheckNameAnswers).Result(formattest.CheckNameAnswers)
	}
	naming := func(ds ...testformat.Defect) formats.Format {
		return testformat.With(append(ds, testformat.ClaimsNoDocument)...)
	}
	if res := check(testformat.With[testformat.Option](), sharedFixture()); len(res.Failures) != 0 || !strings.Contains(res.Skipped, "asks no formats.NameServer") {
		t.Errorf("a format without the interface: %+v, want it skipped", res)
	}
	if res := check(naming(), remote(testformat.StoredIndex)); !res.Passed() {
		t.Errorf("a format whose answers name what they rest on: %+v, want it judged and passed", res)
	}
	for _, c := range []struct {
		name string
		f    formats.Format
		fx   formattest.Fixture
		want string
	}{
		{"no fixture", naming(), sharedFixture(), "its fixture has no NameAnswers"},
		{"a fixture without the interface", testformat.With[testformat.Option](), remote(testformat.StoredIndex), "does not implement formats.NameServer"},
		{"no document named", naming(testformat.RestsOnNothing), remote(testformat.StoredIndex), "names no stored document"},
		{"a document the remote does not store", naming(), remote("another.json"), "which the remote does not store"},
		{"a document of an offline remote", naming(testformat.RenewsOffline), remote(testformat.StoredIndex), "the answer of an offline remote rests on"},
	} {
		if got := strings.Join(check(c.f, c.fx).Failures, "\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want a failure that says %q", c.name, got, c.want)
		}
	}
}
