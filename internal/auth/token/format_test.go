package token

import (
	"encoding/hex"
	"regexp"
	"testing"

	"github.com/guided-traffic/quader/internal/observability"
)

var scannerPattern = regexp.MustCompile(`\bqdr_(?:pat|sat|cit|bst|lnk)_[0-9A-Za-z]{49}\b`)

// TestR_STOR_112_TheLinkTokenTestVector: a link's secret is a token of the type lnk in the format of R-AUTH-022, with the vector
// the spec names, so a Bastion and a secret scanner check its form without a request.
func TestR_STOR_112_TheLinkTokenTestVector(t *testing.T) {
	var zero [32]byte
	got := FromRandom(TypeLNK, zero)
	if want := "qdr_lnk_000000000000000000000000000000000000000000005aUGf"; got != want {
		t.Fatalf("test vector: got %s, want %s", got, want)
	}
	if h := Hash(got); hex.EncodeToString(h[:]) != "4a6d5eed980749a1ed6cc8df2079e6095f1d40b081bcd5b16387d3640516c0bf" {
		t.Fatalf("SHA-256 of the test vector: %x", h)
	}
	if typ, err := Check(got); err != nil || typ != TypeLNK || !scannerPattern.MatchString(got) || Hint(got) != "qdr_lnk_0000" {
		t.Fatalf("Check(test vector) = %q, %v; scanner %v; hint %q", typ, err, scannerPattern.MatchString(got), Hint(got))
	}
}

func TestR_AUTH_022_TestVector(t *testing.T) {
	var zero [32]byte
	got := FromRandom(TypePAT, zero)
	if want := "qdr_pat_00000000000000000000000000000000000000000003INAaE"; got != want {
		t.Fatalf("test vector: got %s, want %s", got, want)
	}
	if h := Hash(got); hex.EncodeToString(h[:]) != "82637bd67e995888ff39b1321d6c947df93e78ef76198102b341083b046ddb37" {
		t.Fatalf("SHA-256 of the test vector: %x", h)
	}
	if typ, err := Check(got); err != nil || typ != TypePAT {
		t.Fatalf("Check(test vector) = %q, %v", typ, err)
	}
}

func TestR_AUTH_022_GeneratedTokens(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 20000; i++ {
		for _, typ := range []Type{TypePAT, TypeSAT, TypeCIT} {
			s, err := Generate(typ)
			if err != nil {
				t.Fatal(err)
			}
			if len(s) != 57 || !scannerPattern.MatchString(s) || seen[s] {
				t.Fatalf("token %q: length %d, scanner match %v, duplicate %v", s, len(s), scannerPattern.MatchString(s), seen[s])
			}
			seen[s] = true
			if got, err := Check(s); err != nil || got != typ {
				t.Fatalf("Check(%q) = %q, %v", s, got, err)
			}
		}
	}
}

// TestR_OPS_013_TheLogScrubberHidesEveryTokenType holds the scrubber's list of types to this package's: whichever three letters have a
// [Prefix], a token of that type is hidden in both spellings. Unit, milliseconds, no data.
func TestR_OPS_013_TheLogScrubberHidesEveryTokenType(t *testing.T) {
	types := 0
	for i := range 26 * 26 * 26 {
		typ := Type([]byte{'a' + byte(i/676), 'a' + byte(i/26%26), 'a' + byte(i%26)})
		if Prefix(typ) == "" {
			continue
		}
		types++
		tok, err := Generate(typ)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := observability.Scrub(tok), Prefix(typ)+observability.RedactedValue; got != want {
			t.Errorf("a token of the type %s reads %q, want %q", typ, got, want)
		}
		if got, want := observability.Scrub("hf_qdr"+string(typ)+tok[prefixLength:]), "hf_qdr"+string(typ)+observability.RedactedValue; got != want {
			t.Errorf("a token of the type %s in the Hub spelling reads %q, want %q", typ, got, want)
		}
	}
	if types < 5 {
		t.Fatalf("%d types have a prefix", types)
	}
}

func TestR_AUTH_022_FlippedCharacterFailsChecksum(t *testing.T) {
	s, _ := Generate(TypePAT)
	for i := 0; i < len(s); i++ {
		for _, repl := range []byte{'0', 'A', 'z', '_', ' '} {
			if s[i] == repl {
				continue
			}
			b := []byte(s)
			b[i] = repl
			if _, err := Check(string(b)); err == nil {
				t.Fatalf("flipping position %d to %q was accepted: %s", i, repl, b)
			}
		}
	}
}

func TestR_AUTH_022_CheckRejectsForeignValues(t *testing.T) {
	for _, v := range []string{
		"", "qdr_pat_", "eyJhbGciOiJSUzI1NiJ9.e30.sig", "qdr_xyz_00000000000000000000000000000000000000000003INAaE",
		"qdr_pat_00000000000000000000000000000000000000000003INAaE0", "hunter2",
	} {
		if _, err := Check(v); err == nil {
			t.Errorf("Check(%q) accepted", v)
		}
	}
}

func TestR_AUTH_022_Hint(t *testing.T) {
	s := "qdr_pat_3kQ9" + "000000000000000000000000000000000000000000"
	if got := Hint(s); got != "qdr_pat_3kQ9" {
		t.Fatalf("Hint = %q", got)
	}
}
