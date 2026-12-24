package remote

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_NPM_024_ADocumentOfTooManyVersionsIsRefused (Q-NPM-139): the version above the bound refuses the document before its entry is
// decoded, as an invalid document and with the bound's key, which a failed download names as Quader's own. Two versions members would
// each have a bound of their own, so they are refused. Unit, a few hundred bytes, microseconds.
func TestR_NPM_024_ADocumentOfTooManyVersionsIsRefused(t *testing.T) {
	entry := func(v string) string {
		return `"` + v + `":{"name":"p","version":"` + v + `","dist":{"tarball":"https://r.example/p-` + v + `.tgz"}}`
	}
	two := `"versions":{` + entry("1.0.0") + `,` + entry("1.1.0")
	d, err := check(strings.NewReader(`{"name":"p",`+two+`}}`), "p", 2)
	if err != nil || len(d.Versions) != 2 {
		t.Fatalf("at the bound: %+v, %v", d, err)
	}
	_, err = check(strings.NewReader(`{"name":"p",`+two+`,"1.2.0":broken`), "p", 2)
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeNPMInvalidUpstreamDocument {
		t.Fatalf("above the bound: %v", err)
	}
	if b, ok := errs.BoundOf(err); !ok || b != (errs.Bound{Key: errs.BoundUpstreamListEntries, Limit: 2, Value: 3}) {
		t.Errorf("the bound of the refusal: %+v, %v", b, ok)
	}
	if _, err := check(strings.NewReader(`{"name":"p",`+two+`,"no version":{}}}`), "p", 2); err == nil {
		t.Error("an entry that is read past does not count")
	}
	if _, err := check(strings.NewReader(`{"name":"p",`+two+`},"versions":{}}`), "p", 2); err == nil {
		t.Error("a document with two versions members was read")
	}
}
