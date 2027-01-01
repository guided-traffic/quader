package principal

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_HA_054_TheAccountOfAnEntryIsReadStrictly: what the producers write reads back, an account without a login identity and a pending
// link included; a name no user has, an origin, a provider ID, a length or a text Quader never writes is refused before a statement runs.
func TestR_HA_054_TheAccountOfAnEntryIsReadStrictly(t *testing.T) {
	id := entryIdentity{ProviderID: "corp", Issuer: "https://idp.example.com", Subject: "s-1"}
	with := func(mut func(*entryIdentity)) []entryIdentity {
		c := id
		mut(&c)
		return []entryIdentity{c}
	}
	many := make([]entryIdentity, maxEntryList+1)
	for i := range many {
		many[i] = entryIdentity{ProviderID: fmt.Sprintf("p%d", i), Issuer: id.Issuer}
	}
	for _, c := range []struct {
		name, user, origin string
		identities         []entryIdentity
		want               bool
	}{
		{"a sign-in", "late", "jit", []entryIdentity{id}, true},
		{"no identity", "late", "admin", nil, true},
		{"a pending link", "late", "scim", with(func(i *entryIdentity) { i.Subject = "" }), true},
		{"the longest issuer and subject", "late", "jit", with(func(i *entryIdentity) {
			i.Issuer, i.Subject = strings.Repeat("i", config.MaxLoginIssuerBytes), strings.Repeat("s", maxSubjectBytes)
		}), true},
		{"no name", "", "jit", nil, false},
		{"a reserved name", "system", "jit", nil, false},
		{"a name with a capital", "Late", "jit", nil, false},
		{"another origin", "late", "system", nil, false},
		{"a provider ID of another syntax", "late", "jit", with(func(i *entryIdentity) { i.ProviderID = "Corp" }), false},
		{"no issuer", "late", "jit", with(func(i *entryIdentity) { i.Issuer = "" }), false},
		{"a long issuer", "late", "jit", with(func(i *entryIdentity) { i.Issuer = strings.Repeat("i", config.MaxLoginIssuerBytes+1) }), false},
		{"a long subject", "late", "jit", with(func(i *entryIdentity) { i.Subject = strings.Repeat("s", maxSubjectBytes+1) }), false},
		{"a subject PostgreSQL does not hold", "late", "jit", with(func(i *entryIdentity) { i.Subject = "s\x00" }), false},
		{"a provider twice", "late", "jit", []entryIdentity{id, id}, false},
		{"too many", "late", "jit", many, false},
	} {
		written, err := json.Marshal(userDisabledEntry{PrincipalID: gid, Username: c.user, Reason: "admin", accountEntry: accountEntry{Origin: c.origin, Identities: c.identities}})
		if err != nil {
			t.Fatal(err)
		}
		var e userDisabledEntry
		if !(journal.Object{Entry: written}).Into(&e) {
			t.Fatalf("%s: the entry does not read back", c.name)
		}
		if got := e.valid(e.Username); got != c.want {
			t.Errorf("%s: valid %v, want %v", c.name, got, c.want)
		}
		if c.want {
			continue
		}
		o := journal.Object{Event: audit.EventUserDisabled, Entry: written}
		r, err := createDisabledUser(context.Background(), nil, journal.Env{}, o, youngerUser{ID: gid, Name: e.Username, Account: e.accountEntry})
		if err != nil || r.Outcome != journal.Skipped {
			t.Errorf("%s: %+v, %v; want skipped", c.name, r, err)
		}
	}
}

// TestR_HA_054_TheNoteOfAnAccountSaysWhoEnablesIt: an administrator enables the account, whatever its origin; a sign-in that was left out is
// said without its subject.
func TestR_HA_054_TheNoteOfAnAccountSaysWhoEnablesIt(t *testing.T) {
	for _, origin := range []string{"jit", "admin", "scim"} {
		for _, linked := range []bool{true, false} {
			u := youngerUser{Name: "late", Account: accountEntry{Origin: origin, Identities: []entryIdentity{{ProviderID: "corp", Subject: "s-1"}}}}
			got := u.note(linked)
			if !strings.HasPrefix(got, "late: ") || !strings.Contains(got, "Enable it if") || strings.Contains(got, "was not linked") == linked || strings.Contains(got, "s-1") {
				t.Errorf("origin %s, linked %v: %q", origin, linked, got)
			}
		}
	}
}

// TestR_AUTH_007_TheReplayCreatesNoUserUnderTheLocalAdministratorsName: a server does not start while a user holds the name the
// configuration gives to its local administrator, so an entry of that name creates nobody, before any statement runs.
func TestR_AUTH_007_TheReplayCreatesNoUserUnderTheLocalAdministratorsName(t *testing.T) {
	u := youngerUser{ID: gid, Name: "root", Account: accountEntry{Origin: "jit"}}
	r, err := createDisabledUser(context.Background(), nil, journal.Env{LocalAdministrator: "root"}, journal.Object{Event: audit.EventUserDisabled}, u)
	if err != nil || r.Outcome != journal.SubjectUnknown || !strings.HasPrefix(r.Note, "root: the configuration gives this name to the local administrator") {
		t.Errorf("%+v, %v", r, err)
	}
}
