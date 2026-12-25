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
	d, err := check(strings.NewReader(`{"name":"p",`+two+`}}`), "p", 2, maxEntries)
	if err != nil || len(d.Versions) != 2 {
		t.Fatalf("at the bound: %+v, %v", d, err)
	}
	_, err = check(strings.NewReader(`{"name":"p",`+two+`,"1.2.0":broken`), "p", 2, maxEntries)
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeNPMInvalidUpstreamDocument {
		t.Fatalf("above the bound: %v", err)
	}
	if b, ok := errs.BoundOf(err); !ok || b != (errs.Bound{Key: errs.BoundUpstreamListEntries, Limit: 2, Value: 3}) {
		t.Errorf("the bound of the refusal: %+v, %v", b, ok)
	}
	if _, err := check(strings.NewReader(`{"name":"p",`+two+`,"no version":{}}}`), "p", 2, maxEntries); err == nil {
		t.Error("an entry that is read past does not count")
	}
	if _, err := check(strings.NewReader(`{"name":"p",`+two+`},"versions":{}}`), "p", 2, maxEntries); err == nil {
		t.Error("a document with two versions members was read")
	}
}

// TestR_NPM_024_TheListsBesideTheVersionsAreCounted: an entry of time, dist-tags, maintainers or keywords, or a top-level member, above
// the bound refuses the document with the bound's key; a member of another shape is none, as before. Unit, a few hundred bytes.
func TestR_NPM_024_TheListsBesideTheVersionsAreCounted(t *testing.T) {
	read := func(members string) error {
		_, err := check(strings.NewReader(`{"name":"p",`+members+`}`), "p", MaxVersions, 3)
		return err
	}
	for member, list := range map[string][2]string{
		"time":        {`{"modified":"2026-12-25T00:00:00Z","a":"b","c":"d"}`, `{"modified":1,"a":1,"b":1,"c":1}`},
		"dist-tags":   {`{"latest":"1.0.0","a":"1.0.0","b":"1.0.0"}`, `{"a":"1","b":"1","c":"1","d":"1"}`},
		"maintainers": {`["a",{"name":"b"},3]`, `["a","b","c","d"]`},
		"keywords":    {`["a",[1,2,3,4],"b"]`, `["a","b","c","d"]`},
	} {
		if err := read(`"` + member + `":` + list[0]); err != nil {
			t.Errorf("%s at the bound: %v", member, err)
		}
		if err := read(`"` + member + `": "text"`); err != nil {
			t.Errorf("%s of another shape: %v", member, err)
		}
		err := read(`"` + member + `": ` + list[1])
		b, ok := errs.BoundOf(err)
		if e, _ := errs.As(err); err == nil || e.Code != errs.CodeNPMInvalidUpstreamDocument || !ok ||
			b != (errs.Bound{Key: errs.BoundUpstreamListEntries, Limit: 3, Value: 4}) {
			t.Errorf("%s above the bound: %v (bound %+v, %v)", member, err, b, ok)
		}
	}
	if b, ok := errs.BoundOf(read(`"a":1,"b":1,"c":1`)); !ok || b.Limit != 3 {
		t.Errorf("a top-level member above the bound: %+v, %v", b, ok)
	}
}
