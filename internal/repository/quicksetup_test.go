package repository

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func TestR_REPO_015_QuickSetupRules(t *testing.T) {
	t.Run("R-REPO-015 a format forms a set only with local, remote and virtual repositories", func(t *testing.T) {
		s := &Service{cat: testCatalog()}
		if err := s.checkSetFormat("pkgfmt"); err != nil {
			t.Fatal(err)
		}
		for format, code := range map[string]string{"generic": errs.CodeUnsupportedClass, "nope": errs.ReasonUnknown.String()} {
			e, _ := errs.As(s.checkSetFormat(format))
			if e == nil || e.Status() != 422 || len(e.Fields) != 1 || e.Fields[0].Pointer != "/format" || e.Fields[0].Rule() != code {
				t.Errorf("%s: %v", format, e)
			}
		}
	})

	t.Run("R-REPO-015 a part takes its class and the set's format, and names no members of the virtual repository", func(t *testing.T) {
		d, err := setPart(BatchCreate{}, Remote, "pkgfmt")
		if err != nil || d.Class != Remote || d.Format != "pkgfmt" || d.Key != "" {
			t.Fatalf("empty part: %+v, %v", d, err)
		}
		d, err = setPart(BatchCreate{Body: []byte(`{"key":"web","class":"virtual","format":"pkgfmt"}`)}, Virtual, "pkgfmt")
		if err != nil || d.Key != "web" {
			t.Fatalf("a part that repeats its class: %+v, %v", d, err)
		}
		_, err = setPart(BatchCreate{Body: []byte(`{"class":"local","format":"other","virtual":{"members":["x"]}}`)}, Virtual, "pkgfmt")
		e, _ := errs.As(err)
		if e == nil || e.Status() != 422 || len(e.Fields) != 3 {
			t.Fatalf("a part that names what the set decides: %v", e)
		}
		if _, err := setPart(BatchCreate{Body: []byte(`{"unknown":1}`)}, Local, "pkgfmt"); err == nil {
			t.Fatal("an unknown member was taken")
		}
	})

	t.Run("R-REPO-015 R-API-023 a refused set points into each refused part and names it", func(t *testing.T) {
		f := batchFailure{total: 3, verb: "created", bases: []string{"/local", "/remote", "/virtual"}}
		_ = f.add(1, errs.E(errs.Invalid, errs.CodeValidation, "invalid", errs.WithFields(errs.InvalidValue("/remote/url", errs.ReasonURL, "invalid"))))
		_ = f.add(0, keyTaken(errs.E(errs.Conflict, errs.CodeAlreadyExists, "taken")))
		e, _ := errs.As(f.err())
		if e == nil || e.Status() != 409 || len(e.Fields) != 2 {
			t.Fatalf("answer %v", e)
		}
		if e.Fields[0].Pointer != "/local/key" || e.Fields[1].Pointer != "/remote/remote/url" {
			t.Fatalf("fields %+v", e.Fields)
		}
		if want := "Nothing was created: the local and the remote repository were refused. taken"; e.Detail != want {
			t.Fatalf("detail %q", e.Detail)
		}
	})
}
