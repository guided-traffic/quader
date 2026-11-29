package v1

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
)

// TestR_API_014_AnUndeclaredTokenIsNeverStored: the check before an idempotent answer is stored finds a Quader token of every type in
// any member of the JSON body, after other text that starts like one, and nothing in a body whose "qdr_" strings fail the length or
// the checksum. Data: bodies of a few hundred bytes.
func TestR_API_014_AnUndeclaredTokenIsNeverStored(t *testing.T) {
	for _, typ := range []token.Type{token.TypePAT, token.TypeSAT, token.TypeCIT} {
		raw, err := token.Generate(typ)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]any{"name": "w", "labels": map[string]string{"note": "qdr_ is a prefix", "x": raw}})
		if !holdsToken(string(b)) {
			t.Errorf("%s: a token in a nested member is not found in %s", typ, b)
		}
		if !holdsToken("qdr_" + raw) {
			t.Errorf("%s: a token after a false start is not found", typ)
		}
		last := "a"
		if strings.HasSuffix(raw, "a") {
			last = "b"
		}
		broken := raw[:len(raw)-1] + last
		if holdsToken(`{"token":"` + broken + `"}`) {
			t.Errorf("%s: a string with a wrong checksum is taken for a token", typ)
		}
		if holdsToken(`{"hint":"` + raw[:20] + `"}`) {
			t.Errorf("%s: a token's hint is taken for a token", typ)
		}
	}
	if holdsToken(`{"id":"qdr_pat_","note":"qdr_"}`) || holdsToken("") {
		t.Error("a body without a token")
	}
}
