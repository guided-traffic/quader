package testformat_test

import (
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
