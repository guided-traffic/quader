package remote

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestR_NPM_037_CheckReadsWhatTheSearchFindsADocumentBy: the top-level description, keywords and maintainers, the version latest
// names with its time and publisher; a member of another shape is none, never an invalid document.
func TestR_NPM_037_CheckReadsWhatTheSearchFindsADocumentBy(t *testing.T) {
	doc := `{"name":"@acme/ui","description":"Acme UI kit","keywords":["ui","kit"],"maintainers":[{"name":"alice"},"bob"],` +
		`"versions":{"1.0.0":{"name":"@acme/ui","version":"1.0.0","dist":{"tarball":"https://r.example/a.tgz"},"_npmUser":{"name":"carol"}},` +
		`"1.2.0":{"name":"@acme/ui","version":"1.2.0","dist":{"tarball":"https://r.example/b.tgz"},"_npmUser":{"name":"alice","Name":"mallory"}}},` +
		`"dist-tags":{"latest":"1.2.0"},"time":{"1.2.0":"2026-10-28T09:12:44.512Z"}}`
	d, err := Check(strings.NewReader(doc), "@acme/ui")
	if err != nil {
		t.Fatal(err)
	}
	s := d.Search
	if s.Latest != "1.2.0" || s.Description != "Acme UI kit" || !reflect.DeepEqual(s.Keywords, []string{"ui", "kit"}) ||
		s.Publisher != "alice" || !reflect.DeepEqual(s.Maintainers, []string{"alice", "bob"}) ||
		!s.Date.Equal(time.Date(2026, 10, 28, 9, 12, 44, 512_000_000, time.UTC)) {
		t.Fatalf("%+v", s)
	}
	twice := strings.Replace(doc, `"Name":"mallory"`, `"name":"mallory"`, 1)
	if d, err = Check(strings.NewReader(twice), "@acme/ui"); err != nil || d.Search.Publisher != "" {
		t.Fatalf("a publisher named twice: %q, %v; want none", d.Search.Publisher, err)
	}
	odd := `{"name":"x","description":7,"keywords":"a, b c","maintainers":{"x":1},"dist-tags":[],"versions":{}}`
	d, err = Check(strings.NewReader(odd), "x")
	if err != nil {
		t.Fatal(err)
	}
	if s := d.Search; s.Latest != "" || s.Description != "" || !reflect.DeepEqual(s.Keywords, []string{"a", "b", "c"}) || len(s.Maintainers) != 0 {
		t.Fatalf("%+v", s)
	}
}
