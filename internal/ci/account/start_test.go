package account

import (
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/session"
)

// TestR_AUTH_047_AStartsKeyIsOfOneSessionAndOneConnection: the address of a start carries a key that fits its own session and
// connection alone, holds nothing of the cookie, and is not given without a session's cookie. Unit, milliseconds.
func TestR_AUTH_047_AStartsKeyIsOfOneSessionAndOneConnection(t *testing.T) {
	alice, bob := session.NewSecret(), session.NewSecret()
	u, err := url.Parse(StartPath("gh", alice))
	if err != nil || u.Path != "/auth/connect/gh/start" {
		t.Fatalf("the address is %v, %v", u, err)
	}
	key := u.Query().Get(StartKeyParam)
	if len(key) != 22 || strings.Contains(alice, key) || StartPath("gh", alice) != u.String() {
		t.Errorf("the key is %q", key)
	}
	if !StartKeyFits("gh", alice, key) {
		t.Error("the key does not fit its own session and connection")
	}
	for name, fits := range map[string]bool{
		"another session":    StartKeyFits("gh", bob, key),
		"another connection": StartKeyFits("gl", alice, key),
		"no key":             StartKeyFits("gh", alice, ""),
		"a part of the key":  StartKeyFits("gh", alice, key[:21]),
		"no session":         StartKeyFits("gh", "", ""),
	} {
		if fits {
			t.Errorf("%s: the key fits", name)
		}
	}
	if got := StartPath("gh", "") + StartPath("gh", "short"); got != "" {
		t.Errorf("without a session's cookie the address is %q", got)
	}
}
