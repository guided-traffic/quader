package packages

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_STOR_019_ARefusedUnitsRaiseIsForgotten: a package a copy's refused unit raised was rolled back with its savepoint
// (Q-STOR-763); the transaction's record forgets that raise (Q-STOR-776), so the next unit of the package raises its revision again,
// while a raise from before the unit stays recorded.
func TestR_STOR_019_ARefusedUnitsRaiseIsForgotten(t *testing.T) {
	tx := &meta.TxState{}
	bumpsOf(tx).rev[1] = 5 // an accepted unit raised package 1
	mark := tx.Mark()
	b := bumpsOf(tx)
	b.rev[2], b.refs[2] = 9, Ref{ID: 2, Name: "lib"} // the refused unit raised package 2
	tx.Discard(mark)
	if _, ok := bumpsOf(tx).rev[2]; ok {
		t.Fatal("the refused unit's raise of package 2 is still recorded: a later unit would not raise it")
	}
	if _, ok := bumpsOf(tx).refs[2]; ok {
		t.Fatal("the refused unit's ref of package 2 is still recorded")
	}
	if bumpsOf(tx).rev[1] != 5 {
		t.Fatalf("the accepted unit's raise: %v", bumpsOf(tx).rev)
	}
}

// TestR_VULN_011_ATransactionHoldsThePackagesItsWritersLocked: a transaction holds a package its writers locked or raised, until a savepoint
// that took the lock is rolled back; one whose writers touched no package holds none.
func TestR_VULN_011_ATransactionHoldsThePackagesItsWritersLocked(t *testing.T) {
	tx := &meta.TxState{}
	if Holds(tx, 1) {
		t.Error("a transaction without a writer holds the package 1")
	}
	(&Writer{tx: tx}).known(Ref{ID: 1})
	mark := tx.Mark()
	bumpsOf(tx).rev[2] = 7
	if !Holds(tx, 1) || !Holds(tx, 2) || Holds(tx, 3) {
		t.Errorf("the packages 1, 2 and 3 are held: %t, %t, %t; want the locked and the raised one", Holds(tx, 1), Holds(tx, 2), Holds(tx, 3))
	}
	tx.Discard(mark)
	if !Holds(tx, 1) || Holds(tx, 2) {
		t.Errorf("after the rollback the packages 1 and 2 are held: %t, %t; want the first alone", Holds(tx, 1), Holds(tx, 2))
	}
}

// TestR_VULN_011_AMarkedVersionIsTakenOnce: a version marked as holding fetched files is handed out once, and one marked inside a savepoint
// that is rolled back not at all.
func TestR_VULN_011_AMarkedVersionIsTakenOnce(t *testing.T) {
	tx := &meta.TxState{}
	if got := TakeMarkedFetched(tx); got != nil {
		t.Errorf("a transaction without a writer marked %v", got)
	}
	bumpsOf(tx).marked = []int64{4}
	mark := tx.Mark()
	bumpsOf(tx).marked = append(bumpsOf(tx).marked, 5)
	tx.Discard(mark)
	if got, again := TakeMarkedFetched(tx), TakeMarkedFetched(tx); !slices.Equal(got, []int64{4}) || again != nil {
		t.Errorf("taken are %v, then %v; want the version 4 once", got, again)
	}
}

// TestR_ARCH_028_VersionFactsAndPropertiesAreCleaned: attributes and properties read out of a package reach their statements without what
// jsonb refuses, U+0000, bytes that are no UTF-8 and half a surrogate pair; attributes with nothing to clean stay byte for byte. A table
// of bytes, microseconds.
func TestR_ARCH_028_VersionFactsAndPropertiesAreCleaned(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"nothing to clean", `{"summary":"a\nb","n":1.50}`, `{"summary":"a\nb","n":1.50}`},
		{"U+0000", `{"summary":"a\u0000b"}`, `{"summary":"a\ufffdb"}`},
		{"half a surrogate pair", `{"summary":"a\ud83d"}`, `{"summary":"a\ufffd"}`},
		{"bytes that are no UTF-8", "{\"author\":\"Caf\xe9\"}", "{\"author\":\"Caf\uFFFD\"}"},
		{"none", ``, `{}`},
	} {
		if got, err := attributes(json.RawMessage(tc.in)); err != nil || got != tc.want {
			t.Errorf("%s: attributes(%q) = %q, %v, want %q", tc.name, tc.in, got, err, tc.want)
		}
	}
	doc, err := properties(map[string]string{"pypi.author": "Caf\xe9", "pypi.summary": "a\x00b"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(doc), &got); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"pypi.author": "Caf\uFFFD", "pypi.summary": "a\uFFFDb"}; !maps.Equal(got, want) {
		t.Errorf("properties = %q, want %q", got, want)
	}
}

// TestR_API_029_APackageNameHoldsNoControlCharacter: the one call that writes a package row refuses a name with a control character,
// U+001F among them, before it asks the database (there is none here), since the view's keys join a row's parts by it; the names formats
// store pass, letters outside ASCII and a scope among them. Bytes, microseconds.
func TestR_API_029_APackageNameHoldsNoControlCharacter(t *testing.T) {
	for _, name := range []string{"lib\x1f1.0.0", "lib\n", "lib\x7f", "lib\u0085"} {
		_, err := Insert(t.Context(), nil, 1, name, "lib")
		e, ok := errs.As(err)
		if !ok || len(e.Fields) != 1 || e.Fields[0].Pointer != "name" || e.Fields[0].Reason != errs.ReasonPlainText {
			t.Errorf("%q: %v, want the name refused", name, err)
		}
	}
	for _, name := range []string{"@acme/sdk", "Größe.Übung", "git.example.com/acme/lib", "role/17"} {
		if err := checkName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// TestR_STOR_020_AFormatsPropertyIsCutAtTheLongestValue: a property of 2,401 characters, some of several bytes and one the database refuses,
// is written as its first 2,400; one of 2,400 stays whole. A few kilobytes, microseconds.
func TestR_STOR_020_AFormatsPropertyIsCutAtTheLongestValue(t *testing.T) {
	whole := "\U0001F4E6\x00" + strings.Repeat("\u00fc", 2398)
	doc, err := properties(map[string]string{"npm.whole": whole, "npm.long": whole + "x", "npm.short": ""})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(doc), &got); err != nil {
		t.Fatal(err)
	}
	want := "\U0001F4E6\uFFFD" + strings.Repeat("\u00fc", 2398)
	if !maps.Equal(got, map[string]string{"npm.whole": want, "npm.long": want, "npm.short": ""}) {
		t.Errorf("the lengths are %d and %d characters, want 2,400 both", len([]rune(got["npm.whole"])), len([]rune(got["npm.long"])))
	}
}
