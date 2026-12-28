package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_REPO_033_ASecretKeepsTheVersionItsValueCameWith: the marker of a sealed value holds the version its writer sent with the value,
// a value the document keeps keeps its version, and a value that comes without one, in a whole document or in a patch, has none.
// Milliseconds, documents of a few hundred bytes.
func TestR_REPO_033_ASecretKeepsTheVersionItsValueCameWith(t *testing.T) {
	s := &Service{cat: remoteCatalog()}
	document := func(t *testing.T, remote string) Document {
		t.Helper()
		d, err := DecodeDocument([]byte(`{"key":"npm-remote","class":"remote","format":"npmlike","remote":` + remote + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	const url = `"url":"https://registry.example.org/","authMode":"bearer"`
	header := func(name, value string) string {
		return `{"name":"` + name + `","sensitive":true,"value":` + value + `}`
	}

	stored := document(t, `{`+url+`,"password":{"value":"first","version":3},"headers":[`+header("X-A", `{"value":"a","version":7}`)+`,`+header("X-B", `{"value":"b"}`)+`]}`)
	if _, v := validate(s.cat, &stored, true); v.err() != nil {
		t.Fatal(v.err())
	}
	versions := func(d Document) map[string]int64 { return secretVersions(d.Remote) }
	want := func(t *testing.T, d Document, password, a any) {
		t.Helper()
		got := versions(d)
		for field, w := range map[string]any{"/remote/password": password, "/remote/headers/x-a/value": a, "/remote/headers/x-b/value": nil} {
			n, held := got[field]
			if held != (w != nil) || (held && int(n) != w) {
				t.Errorf("%s: version %d (held %v), want %v, in %s", field, n, held, w, d.Remote)
			}
		}
	}
	t.Run("stored with the value and read back", func(t *testing.T) {
		want(t, stored, 3, 7)
		if !strings.Contains(string(stored.Remote), `"password":{"set":true,"version":3}`) || strings.Contains(string(stored.Remote), "first") {
			t.Fatalf("remote = %s", stored.Remote)
		}
	})
	update := func(t *testing.T, nd Document) Document {
		t.Helper()
		nd, v := s.checkUpdate(stored, nd)
		if err := v.err(); err != nil {
			t.Fatal(err)
		}
		return nd
	}
	keepA, keepB := header("X-A", `{"set":true}`), header("X-B", `{"set":true}`)
	t.Run("a kept value keeps its version, whatever the request says and wherever its header stands", func(t *testing.T) {
		want(t, update(t, document(t, `{`+url+`,"password":{"set":true},"headers":[`+keepB+`,`+keepA+`]}`)), 3, 7)
		want(t, update(t, document(t, `{`+url+`,"password":{"set":true,"version":9},"headers":[`+keepA+`,`+keepB+`]}`)), 3, 7)
	})
	t.Run("a value without a version clears it", func(t *testing.T) {
		want(t, update(t, document(t, `{`+url+`,"password":{"value":"second"},"headers":[`+keepA+`,`+keepB+`]}`)), nil, 7)
	})
	// patch replaces the password's members as RFC 7396 merges them: into the object the patch meets.
	patch := func(members map[string]any) Patcher {
		return func(cur []byte) ([]byte, error) {
			var d map[string]any
			if err := json.Unmarshal(cur, &d); err != nil {
				return nil, err
			}
			password := d["remote"].(map[string]any)["password"].(map[string]any)
			for k, v := range members {
				password[k] = v
			}
			return json.Marshal(d)
		}
	}
	for name, c := range map[string]struct {
		members map[string]any
		want    any
	}{
		"a patch with a value alone clears the version": {map[string]any{"value": "second"}, nil},
		"a patch with a value and its version":          {map[string]any{"value": "second", "version": 4}, 4},
		"a patch without a word of the password":        {nil, 3},
	} {
		t.Run(name, func(t *testing.T) {
			nd, err := patchedDocument(stored, patch(c.members))
			if err != nil {
				t.Fatal(err)
			}
			want(t, update(t, nd), c.want, 7)
		})
	}
	t.Run("a patch from a value to a reference meets no version", func(t *testing.T) {
		nd, err := patchedDocument(stored, patch(map[string]any{"secretRef": map[string]any{"file": "example.org/token"}}))
		if err != nil {
			t.Fatal(err)
		}
		want(t, update(t, nd), nil, 7)
	})
	for name, password := range map[string]string{
		"a version of a reference": `{"secretRef":{"file":"example.org/t"},"version":1}`,
		"a version below 0":        `{"value":"x","version":-1}`,
		"a version above 2^53-1":   `{"value":"x","version":9007199254740992}`,
	} {
		t.Run(name+" is refused", func(t *testing.T) {
			d := document(t, `{`+url+`,"password":`+password+`}`)
			_, v := validate(s.cat, &d, true)
			if got := fieldsOf(v.err())["/remote/password/version"]; got != errs.ReasonSecret.String() {
				t.Fatalf("fields = %v", fieldsOf(v.err()))
			}
		})
	}
	t.Run("R-REPO-069 the account of a well-known repository takes none", func(t *testing.T) {
		d := stored
		err := setAccount(&d, &UpstreamAccountInput{AuthMode: AuthBearer, Password: json.RawMessage(`{"value":"x","version":1}`)})
		if got := fieldsOf(err)["/remote/password/version"]; got != errs.ReasonNotForKind.String() {
			t.Fatalf("answered %v", err)
		}
	})
}
