package v1

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
)

// allocated returns the bytes the heap handed out while f ran.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestR_API_017_BodyNesting(t *testing.T) {
	nested := func(depth int) string {
		return strings.Repeat("[", depth) + strings.Repeat("]", depth)
	}
	t.Run("R-API-017 a body nested 64 levels deep is accepted", func(t *testing.T) {
		var v any
		if err := StrictUnmarshal([]byte(nested(maxBodyDepth)), &v); err != nil {
			t.Fatal(err)
		}
		obj := strings.Repeat(`{"a":`, maxBodyDepth-1) + `{}` + strings.Repeat("}", maxBodyDepth-1)
		if err := StrictUnmarshal([]byte(obj), &v); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-API-017 one level more answers 400 with the pointer of the container", func(t *testing.T) {
		var v any
		st, code, f := problemOf(t, StrictUnmarshal([]byte(nested(maxBodyDepth+1)), &v))
		want := strings.Repeat("/0", maxBodyDepth)
		if st != 400 || code != "malformed_request" || len(f) != 1 || f[0].Rule() != errs.ReasonSyntax.String() || f[0].Pointer != want {
			t.Fatalf("%d %s %+v", st, code, f)
		}
		obj := `{"x":[` + strings.Repeat(`{"a":`, maxBodyDepth) + `1` + strings.Repeat("}", maxBodyDepth) + `]}`
		_, _, f = problemOf(t, StrictUnmarshal([]byte(obj), &v))
		want = "/x/0" + strings.Repeat("/a", maxBodyDepth-2)
		if len(f) != 1 || f[0].Rule() != errs.ReasonSyntax.String() || f[0].Pointer != want {
			t.Fatalf("%+v, want pointer %s", f, want)
		}
	})
	t.Run("R-API-017 a merge patch and a repository document are bounded the same way", func(t *testing.T) {
		deep := `{"a":` + nested(maxBodyDepth) + `}`
		if _, err := stripReadOnly([]byte(deep)); err == nil {
			t.Fatal("deep document accepted")
		}
		if err := checkSyntax([]byte(deep)); err == nil {
			t.Fatal("deep patch accepted")
		}
	})
	t.Run("R-API-017 a body of 1 MiB of '[' is refused in bounded memory", func(t *testing.T) {
		body := []byte(strings.Repeat("[", 1<<20))
		var err error
		n := allocated(func() {
			var v any
			err = StrictUnmarshal(body, &v)
		})
		if _, _, f := problemOf(t, err); len(f) != 1 || f[0].Rule() != errs.ReasonSyntax.String() {
			t.Fatalf("%+v", f)
		}
		if n > 1<<20 {
			t.Fatalf("the refusal allocated %d bytes", n)
		}
	})
	t.Run("R-API-017 a wide array under a long member name builds no pointer per element", func(t *testing.T) {
		key := strings.Repeat("k", 64<<10)
		body := []byte(`{"` + key + `":[` + strings.TrimSuffix(strings.Repeat(`"v",`, 8192), ",") + `]}`)
		var err error
		n := allocated(func() {
			var m map[string][]string
			err = StrictUnmarshal(body, &m)
		})
		if err != nil {
			t.Fatal(err)
		}
		// The body is 96 KiB; one pointer string per element would be 512 MiB.
		if n > 32<<20 {
			t.Fatalf("decoding allocated %d bytes", n)
		}
	})
	t.Run("R-API-003 pointers of errors inside arrays and objects stay exact", func(t *testing.T) {
		var w widget
		_, _, f := problemOf(t, StrictUnmarshal([]byte(`{"tags":["a","b"],"labels":{"x":"1","x":"2"}}`), &w))
		if len(f) != 1 || f[0].Rule() != "duplicate" || f[0].Pointer != "/labels/x" {
			t.Fatalf("%+v", f)
		}
		var list []widget
		_, _, f = problemOf(t, StrictUnmarshal([]byte(`[{"name":"a"},{"name":"b","remote":{"u~/x":1}}]`), &list))
		if len(f) != 1 || f[0].Rule() != errs.ReasonUnknownMember.String() || f[0].Pointer != "/1/remote/u~0~1x" {
			t.Fatalf("%+v", f)
		}
		_, _, f = problemOf(t, StrictUnmarshal([]byte(`{"tags":["a",}`), &w))
		if len(f) != 1 || f[0].Rule() != "syntax" || f[0].Pointer != "/tags/1" {
			t.Fatalf("%+v", f)
		}
	})
}

// TestR_API_003_NoStringOfABodyHoldsANUL: U+0000 in a value or a member's name, at any depth, answers 400 at its place, in every way a
// body is read, a Bastion's report among them; the database takes it in no text, so it was an internal error. Every other character
// passes: a tab, a line feed, an emoji and the half of one that a browser sends when it cuts a text.
func TestR_API_003_NoStringOfABodyHoldsANUL(t *testing.T) {
	asAny := func(b string) error { var v any; return StrictUnmarshal([]byte(b), &v) }
	asReport := func(b string) error { var v iface.DownloadsRequest; return StrictUnmarshal([]byte(b), &v) }
	asPatch := func(b string) error { _, err := MergePatch([]byte(`{}`), []byte(b)); return err }
	asPatchBody := func(b string) error {
		r := httptest.NewRequest(http.MethodPatch, "/api/v1/projects/web", strings.NewReader(b))
		r.Header.Set("Content-Type", MediaMergePatch)
		_, err := ReadMergePatch(httptest.NewRecorder(), r, 1<<10)
		return err
	}
	for _, tc := range []struct {
		name, body, pointer string
		read                func(string) error
	}{
		{"a member", `{"description":"a\u0000b"}`, "/description", asAny},
		{"a nested member", `{"remote":{"url":"\u0000"}}`, "/remote/url", asAny},
		{"an element", `{"owners":["a","b\u0000"]}`, "/owners/1", asAny},
		{"a member's name", `{"labels":{"a\u0000":1}}`, "/labels", asAny},
		{"the document itself", `"\u0000"`, "", asAny},
		{"a merge patch", `{"description":"\u0000"}`, "/description", asPatch},
		{"the body of a PATCH", `{"description":"\u0000"}`, "/description", asPatchBody},
		{"a served row's repository", `{"served":{"rows":[{"repository":"web/\u0000"}]}}`, "/served/rows/0/repository", asReport},
		{"a handover's reason", `{"status":{"handovers":[{"failure":{"reason":"\u0000"}}]}}`, "/status/handovers/0/failure/reason", asReport},
		{"a block's reason", `{"status":{"blocks":[{"reason":"\u0000"}]}}`, "/status/blocks/0/reason", asReport},
	} {
		st, code, f := problemOf(t, tc.read(tc.body))
		if st != 400 || code != "malformed_request" || len(f) != 1 || f[0].Pointer != tc.pointer || f[0].Rule() != errs.ReasonPlainText.String() {
			t.Errorf("%s: %d %s %+v", tc.name, st, code, f)
		}
	}
	if err := asAny(`{"a\tb":"tab\t line\n escape\u001b emoji \ud83d\ude00 half \ud83d"}`); err != nil {
		t.Errorf("other characters: %v", err)
	}
}
