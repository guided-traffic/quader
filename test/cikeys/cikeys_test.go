package cikeys

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

const ks = "quader:aa4aa4501adb:"

func sum(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func idToken(claims string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"RS256"}`)) + "." + enc([]byte(claims)) + "." + enc(sum("signature of "+claims))
}

func handled(t *testing.T, id, ci string) *Handled {
	t.Helper()
	var h Handled
	if err := h.IDToken(id); err != nil {
		t.Fatal(err)
	}
	if err := h.CIToken(ci); err != nil {
		t.Fatal(err)
	}
	return &h
}

// testdata/keys.txt is a listing of a cluster after 250 single-use exchanges and 500 package requests, with the throttle markers and the
// counters of the download limits beside the exchange's own. The hash of one budget spells "ci_".
func TestR_CI_029_TheKeysOfAClusterAreAccepted(t *testing.T) {
	raw, err := os.ReadFile("testdata/keys.txt")
	if err != nil {
		t.Fatal(err)
	}
	keys := strings.Fields(string(raw))
	h := handled(t, idToken(`{"jti":"0d9c1f0e-5a35-4c0e-9d0e-1f5b0c0a7a11"}`), "qdr_cit_example")
	for _, r := range h.Refused(keys) {
		t.Error(r)
	}
	seen, spelled := map[string]int{}, 0
	for _, k := range keys {
		seen[Limiter(k)]++
		if Limiter(k) == "" && strings.Contains(k, "ci_") {
			spelled++
		}
	}
	if seen[Limiters[0]] == 0 || seen[Limiters[1]] == 0 || spelled == 0 {
		t.Errorf("the listing shows nothing: %v, %d hashes that spell ci_", seen, spelled)
	}
}

func TestR_CI_029_AKeyOfTheExchangeIsRefused(t *testing.T) {
	const jti, ci = "0d9c1f0e-5a35-4c0e-9d0e-1f5b0c0a7a11", "qdr_cit_Zm9vYmFyYmF6"
	id := idToken(`{"jti":"` + jti + `"}`)
	h := handled(t, id, ci)
	b64 := base64.RawURLEncoding.EncodeToString
	const bucket = "rvjB3H52TmnWci_KLk3EnuCn6_A4KgIq7oH3b5m6fq4"
	for what, k := range map[string]string{
		"the jti":                             ks + "seen:v1:" + jti,
		"the jti's hash in hex":               ks + "seen:v1:" + hex.EncodeToString(sum(jti)),
		"the jti's hash in base64url":         ks + "lim:v1:bd:" + b64(sum(jti)) + ":20820",
		"half of the jti's hash":              ks + "seen:v1:" + hex.EncodeToString(sum(jti)[:16]),
		"the ID token's hash":                 ks + "seen:v1:" + hex.EncodeToString(sum(id)),
		"the ID token's signature":            ks + "seen:v1:" + strings.Split(id, ".")[2],
		"the CI token":                        ks + "seen:v1:" + ci,
		"the CI token's stored hash":          ks + "tokseen:v1:" + hex.EncodeToString(sum(ci)),
		"the jti in a counter of the limiter": ks + "rl:v1:ci_exchange_subject:" + jti + ":89944925",
		"another limiter of the exchange":     ks + "rl:v1:ci_exchange_mapping:" + bucket + ":89944925",
		"a limiter whose name goes on":        ks + "rl:v1:ci_exchange_subject_burst:" + bucket + ":89944925",
		"a family of the CI federation":       ks + "ci_replay:v1:" + bucket,
		"a CI family of two words":            ks + "lock:ci_keys:v1:" + bucket,
		"a CI figure of the download limits":  ks + "lim:v1:ci:" + bucket + ":20820",
		"a limiter's name in another family":  ks + "block:v1:ci_exchange_subject:" + bucket,
		"a CI key outside the keyspace":       "quader:ci_replay:v1:" + bucket,
	} {
		if len(h.Refused([]string{k})) != 1 {
			t.Errorf("%s is accepted: %s", what, k)
		}
	}
}

func TestR_CI_029_AKeyOfAnotherMechanismIsAccepted(t *testing.T) {
	const ci = "qdr_cit_Zm9vYmFyYmF6"
	h := handled(t, idToken(`{"jti":"0d9c1f0e-5a35-4c0e-9d0e-1f5b0c0a7a11"}`), ci)
	for what, k := range map[string]string{
		"a budget whose hash spells ci_": ks + "lim:v1:bd:rvjB3H52TmnWci_KLk3EnuCn6_A4KgIq7oH3b5m6fq4:20820",
		"a hash with the word ci":        ks + "lim:v1:rh:rvjB3H52TmnW_ci_KLk3EnuCn6_A4KgIq7oH3b5m6fq:499694",
		"a limit nobody knows yet":       ks + "lim:v1:zz-3600:rvjB3H52TmnWci_KLk3EnuCn6_A4KgIq7oH3b5m6fq4:1",
		"a family nobody knows yet":      ks + "circuit:v1:rvjB3H52TmnWci_KLk3EnuCn6_A4KgIq7oH3b5m6fq4",
		"another limiter":                ks + "rl:v1:api_read:rvjB3H52TmnWci_KLk3EnuCn6_A4KgIq7oH3b5m6fq4:1",
		"a probe":                        ks + "probe:v1:quader-worker-vuln-8656997fb8-b2sx9",
		"the installation mark":          "quader:installation:v1",
		"the CI token's throttle marker": ks + "tokseen:v1:" + hex.EncodeToString(sum(string(sum(ci)))),
	} {
		if r := h.Refused([]string{k}); len(r) != 0 {
			t.Errorf("%s is refused: %v", what, r)
		}
	}
}

func TestMechanismAndLimiter(t *testing.T) {
	for k, want := range map[string][2]string{
		ks + "rl:v1:ci_exchange_address:abc:1": {"rl:v1", "ci_exchange_address"},
		ks + "rl:v1:ci_exchange_address":       {"rl:v1", ""},
		ks + "rl:v1:api_read:abc:1":            {"rl:v1", ""},
		ks + "lock:fetch:v1:abc":               {"lock:fetch:v1", ""},
		"quader:installation:v1":               {"quader:installation:v1", ""},
	} {
		if got := [2]string{Mechanism(k), Limiter(k)}; got != want {
			t.Errorf("%s: %q, want %q", k, got, want)
		}
	}
}

func TestATokenThatCannotBeWatchedIsAnError(t *testing.T) {
	var h Handled
	for _, raw := range []string{"", "a.b", "a.!.c", idToken(`[]`), idToken(`{}`)} {
		if h.IDToken(raw) == nil {
			t.Errorf("%q is taken as an ID token with a jti", raw)
		}
	}
	if h.CIToken("") == nil {
		t.Error("an empty CI token is taken")
	}
	if len(h.forms) != 0 {
		t.Errorf("%d forms are watched", len(h.forms))
	}
}
