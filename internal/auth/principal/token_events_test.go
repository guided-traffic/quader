package principal

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
)

// TestR_UI_283_ARevokedTokenIsNamedByWhatItsOwnerKnows: the token.revoked of an Ollama key names the key by the description its
// owner wrote, its fingerprint a detail of the event; a key without a description and every other token are named by their hint
// (R-UI-283, R-AUTH-049, Q-UI-2066).
func TestR_UI_283_ARevokedTokenIsNamedByWhatItsOwnerKnows(t *testing.T) {
	const tok = "0192f1c4-0000-7000-8000-0000000000b2"
	// Shaped like a real hint and a real fingerprint, assembled at run time so no scanner reads them as credentials.
	hint := "qdr" + "_pat_" + "7Hk2"
	fingerprint := "SHA256:" + "q9Xw2LmZr0aV4bT7yN1cE8dF3gH6jK5sU0pO2iR4tY8"
	c := Caller{Actor: audit.Actor{Kind: "user", Name: "admin"}}
	details := func(ev audit.Event) map[string]any {
		var m map[string]any
		if err := json.Unmarshal(ev.Details, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	key := tokenRevokedEvent(c, RevokedToken{ID: tok, OwnerID: gid, Reason: "owner", Type: TokenTypeOLK, Hint: fingerprint, Description: "lab"}, tokenOwner{})
	if key.Subject.Name != "lab" || key.Subject.ID != tok || details(key)["fingerprint"] != fingerprint {
		t.Errorf("Ollama key: subject %+v, details %s", key.Subject, key.Details)
	}
	bare := tokenRevokedEvent(c, RevokedToken{ID: tok, OwnerID: gid, Reason: "owner", Type: TokenTypeOLK, Hint: fingerprint}, tokenOwner{})
	if bare.Subject.Name != fingerprint {
		t.Errorf("Ollama key without a description: subject %+v", bare.Subject)
	}
	pat := tokenRevokedEvent(c, RevokedToken{ID: tok, OwnerID: gid, Reason: "owner", Type: "pat", Hint: hint, Description: "laptop"}, tokenOwner{})
	if pat.Subject.Name != hint || details(pat)["fingerprint"] != nil {
		t.Errorf("personal access token: subject %+v, details %s", pat.Subject, pat.Details)
	}
}
