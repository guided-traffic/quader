package repository

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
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

// countedReads is a database that counts its statements and holds one credential, written at the second microsecond; its clock says 3.
type countedReads struct {
	q.DBTX
	statements []string
}

type (
	countedRows struct {
		pgx.Rows
		read bool
	}
	countedRow struct{}
)

func (d *countedReads) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.statements = append(d.statements, sql)
	return &countedRows{}, nil
}

func (d *countedReads) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	d.statements = append(d.statements, sql)
	return countedRow{}
}

func (r *countedRows) Next() bool { first := !r.read; r.read = true; return first }
func (r *countedRows) Scan(dest ...any) error {
	*dest[0].(*string), *dest[1].(*int64) = fieldRemotePassword, 2
	return nil
}
func (*countedRows) Err() error { return nil }
func (*countedRows) Close()     {}

func (countedRow) Scan(dest ...any) error { *dest[0].(*int64) = 3; return nil }

// TestR_REPO_061_AWriteWithACredentialReadsTheSameRowsWhateverItIs: a change that carries a value for a credential runs the same
// statements for the stored value and for another one, and names only a replaced credential; one that carries none reads nothing.
// Microseconds, a database that counts.
func TestR_REPO_061_AWriteWithACredentialReadsTheSameRowsWhateverItIs(t *testing.T) {
	value := []pendingSecret{{field: fieldRemotePassword, op: secretSeal, value: "sent"}}
	read := func(fields []string, pending []pendingSecret) ([]string, map[string]time.Time) {
		db := &countedReads{}
		times, err := credentialTimes(t.Context(), q.New(db), 1, fields, pending)
		if err != nil {
			t.Fatal(err)
		}
		return db.statements, times
	}
	another, replaced := read([]string{fieldRemotePassword}, value)
	equal, none := read(nil, value)
	if len(another) == 0 || !slices.Equal(equal, another) {
		t.Errorf("the stored value ran %d statements, another one %d: want the same", len(equal), len(another))
	}
	if len(none) != 0 || len(replaced) != 1 || !replaced[fieldRemotePassword].Equal(time.UnixMicro(2)) {
		t.Errorf("replaced %v for the stored value and %v for another one: want none and the row's time", none, replaced)
	}
	if kept, times := read(nil, []pendingSecret{{field: fieldRemotePassword, op: secretKeep}}); len(kept) != 0 || len(times) != 0 {
		t.Errorf("a change without a value ran %q and named %v", kept, times)
	}
}
