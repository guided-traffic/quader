package clilogin

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

func binding(mode string, ranges ...string) Binding {
	return NewBinding(config.CLIPollBinding{Mode: mode, IPv4Prefix: 24, IPv6Prefix: 56, EquivalentRanges: ranges})
}

func TestR_AUTH_034_ThePollBindingAdmitsTheNetworkThatStartedTheLogin(t *testing.T) {
	a := netip.MustParseAddr
	for _, c := range []struct {
		name          string
		b             Binding
		started, poll string
		want          bool
	}{
		{"the same address", binding("network"), "198.51.100.10", "198.51.100.10", true},
		{"the same /24 in mode network", binding("network"), "198.51.100.10", "198.51.100.77", true},
		{"another /24", binding("network"), "198.51.100.10", "203.0.113.7", false},
		{"the same /24 in mode exact", binding("exact"), "198.51.100.10", "198.51.100.77", false},
		{"an equivalent range in mode exact", binding("exact", "198.51.100.0/25"), "198.51.100.10", "198.51.100.77", true},
		{"outside the equivalent range", binding("exact", "198.51.100.0/25"), "198.51.100.10", "198.51.100.200", false},
		{"the same /56", binding("network"), "2001:db8:0:1::5", "2001:db8:0:2::9", true},
		{"another /56", binding("network"), "2001:db8:0:1::5", "2001:db8:1::9", false},
		{"an IPv4-mapped poll is unmapped", binding("network"), "198.51.100.10", "::ffff:198.51.100.20", true},
		{"two families never share a prefix", binding("network"), "198.51.100.10", "2001:db8::1", false},
		{"off admits every poll", binding("off"), "198.51.100.10", "203.0.113.7", true},
		{"a login without a known address in mode network", binding("network"), "", "198.51.100.10", false},
	} {
		t.Run("R-AUTH-034 "+c.name, func(t *testing.T) {
			var started netip.Addr
			if c.started != "" {
				started = a(c.started)
			}
			if got := c.b.Matches(started, a(c.poll)); got != c.want {
				t.Fatalf("Matches(%s, %s) = %v, want %v", c.started, c.poll, got, c.want)
			}
		})
	}
}

// TestR_AUTH_034_TheApprovalWarningComparesTheNetworkThePollIsBoundTo: the approval page warns of another address only where the
// browser's network differs as the poll binding judges it (Q-AUTH-692), never for an IPv4 and an IPv6 address, which one dual-stack
// machine has. Microseconds.
func TestR_AUTH_034_TheApprovalWarningComparesTheNetworkThePollIsBoundTo(t *testing.T) {
	a := netip.MustParseAddr
	for _, c := range []struct {
		name            string
		b               Binding
		started, viewer string
		want            bool
	}{
		{"the same address", binding("network"), "198.51.100.10", "198.51.100.10", false},
		{"two addresses of one /24", binding("network"), "198.51.100.10", "198.51.100.77", false},
		{"another /24", binding("network"), "198.51.100.10", "203.0.113.7", true},
		{"two addresses of one /56", binding("network"), "2001:db8:0:1::5", "2001:db8:0:2::9", false},
		{"another /56", binding("network"), "2001:db8:0:1::5", "2001:db8:1::9", true},
		{"npm over IPv4, the browser over IPv6", binding("network"), "198.51.100.10", "2001:db8::1", false},
		{"npm over IPv6, the browser over IPv4", binding("network"), "2001:db8::1", "198.51.100.10", false},
		{"an IPv4-mapped browser address is unmapped", binding("network"), "198.51.100.10", "::ffff:203.0.113.7", true},
		{"mode exact: another address of the /24", binding("exact"), "198.51.100.10", "198.51.100.77", true},
		{"mode exact: an equivalent range", binding("exact", "198.51.100.0/25"), "198.51.100.10", "198.51.100.77", false},
		{"mode off judges by the prefixes", binding("off"), "198.51.100.10", "198.51.100.77", false},
		{"mode off: another /24", binding("off"), "198.51.100.10", "203.0.113.7", true},
		{"no starting address", binding("network"), "", "198.51.100.10", false},
	} {
		t.Run("R-AUTH-034 "+c.name, func(t *testing.T) {
			var started netip.Addr
			if c.started != "" {
				started = a(c.started)
			}
			if got := c.b.Elsewhere(started, a(c.viewer)); got != c.want {
				t.Fatalf("Elsewhere(%s, %s) = %v, want %v", c.started, c.viewer, got, c.want)
			}
		})
	}
}

// TestR_UI_004_TheApprovalPageNamesALoginStartedOverTheOtherAddressFamily: an IPv4 start read over IPv6, or the reverse, is the
// pair the page names (Q-UI-2188), an IPv4-mapped address counted as IPv4; one family, or an unknown address, is none. Microseconds.
func TestR_UI_004_TheApprovalPageNamesALoginStartedOverTheOtherAddressFamily(t *testing.T) {
	a := netip.MustParseAddr
	for _, c := range []struct {
		name            string
		started, viewer string
		want            bool
	}{
		{"an IPv4 start read over IPv6", "198.51.100.10", "2001:db8::1", true},
		{"an IPv6 start read over IPv4", "2001:db8::1", "198.51.100.10", true},
		{"two IPv4 addresses", "198.51.100.10", "203.0.113.7", false},
		{"two IPv6 addresses", "2001:db8::1", "2001:db8:1::9", false},
		{"an IPv4-mapped viewer is IPv4", "198.51.100.10", "::ffff:203.0.113.7", false},
		{"an IPv4-mapped start beside IPv6", "::ffff:198.51.100.10", "2001:db8::1", true},
		{"no starting address", "", "2001:db8::1", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var started netip.Addr
			if c.started != "" {
				started = a(c.started)
			}
			if got := OtherFamily(started, a(c.viewer)); got != c.want {
				t.Fatalf("OtherFamily(%s, %s) = %v, want %v", c.started, c.viewer, got, c.want)
			}
		})
	}
}

func TestR_AUTH_036_TheUserCode(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c := newUserCode()
		if len(c) != userCodeLength || strings.Trim(c, userCodeAlphabet) != "" {
			t.Fatalf("user code %q is not 8 characters of %s", c, userCodeAlphabet)
		}
		seen[c] = true
	}
	if len(seen) < 199 {
		t.Fatalf("200 user codes gave %d distinct ones", len(seen))
	}
	if got := FormatUserCode("WDJBMJHT"); got != "WDJB-MJHT" {
		t.Fatalf("FormatUserCode = %q", got)
	}
	for typed, want := range map[string]string{
		"WDJB-MJHT": "WDJBMJHT", "wdjb-mjht": "WDJBMJHT", " wdjb mjht ": "WDJBMJHT", "WDJBMJHT": "WDJBMJHT",
	} {
		if got, ok := NormalizeUserCode(typed); !ok || got != want {
			t.Errorf("NormalizeUserCode(%q) = %q %v, want %q", typed, got, ok, want)
		}
	}
	for _, typed := range []string{"", "WDJB-MJH", "WDJB-MJHTX", "WDJA-MJHT", "WDJB_MJHT"} {
		if _, ok := NormalizeUserCode(typed); ok {
			t.Errorf("NormalizeUserCode(%q) accepted a text that cannot be a user code", typed)
		}
	}
}

func TestR_AUTH_036_ThePaceOfThePolls(t *testing.T) {
	for since, want := range map[int64]bool{-1: false, 0: true, 1000: true, 4999: true, 5000: false, 60000: false} {
		if got := SlowDown(since); got != want {
			t.Errorf("SlowDown(%d ms) = %v, want %v", since, got, want)
		}
	}
	for _, c := range []struct {
		row  q.CLILoginDevicePollRow
		want string
	}{
		{q.CLILoginDevicePollRow{Status: StatusPending, SinceMs: -1}, ErrAuthorizationPending},
		{q.CLILoginDevicePollRow{Status: StatusPending, SinceMs: 1000}, ErrSlowDown},
		{q.CLILoginDevicePollRow{Status: StatusPending, SinceMs: 6000}, ErrAuthorizationPending},
		{q.CLILoginDevicePollRow{Status: StatusDenied}, ErrAccessDenied},
		{q.CLILoginDevicePollRow{Status: StatusConsumed}, ErrInvalidGrant},
		{q.CLILoginDevicePollRow{Status: StatusPending, Expired: true}, ErrExpiredToken},
		{q.CLILoginDevicePollRow{Status: StatusApproved, Expired: true}, ErrExpiredToken},
	} {
		if got, refused := deviceRefusal(c.row); !refused || got.Code != c.want {
			t.Errorf("%+v: %v, want %s", c.row, got, c.want)
		}
	}
	if got, refused := deviceRefusal(q.CLILoginDevicePollRow{Status: StatusApproved, SinceMs: 10}); refused {
		t.Errorf("an approved login is refused with %v: its token is handed out even to a fast poll", got)
	}
}

func TestR_AUTH_034_TheApproverChoosesAShorterLifetimeOnly(t *testing.T) {
	offered := 720 * time.Hour
	v := func(n int64) *int64 { return &n }
	if got, err := chosenTTL(offered, nil); err != nil || got != int64(offered/time.Second) {
		t.Fatalf("no choice: %d %v", got, err)
	}
	if got, err := chosenTTL(offered, v(3600)); err != nil || got != 3600 {
		t.Fatalf("an hour: %d %v", got, err)
	}
	for _, bad := range []int64{59, 0, -1, int64(offered/time.Second) + 1} {
		if _, err := chosenTTL(offered, v(bad)); err == nil {
			t.Errorf("ttlSeconds %d was accepted", bad)
		} else if e, ok := errs.As(err); !ok || e.Kind != errs.Unprocessable {
			t.Errorf("ttlSeconds %d: %v, want a 422", bad, err)
		}
	}
}

func TestR_AUTH_034_OnlyThisRegistryIsReadAndDeployOnTheRepository(t *testing.T) {
	sc, err := scope.ParseStored(RegistryScope("web/npm-all"))
	if err != nil {
		t.Fatal(err)
	}
	if sc.Inherit || sc.Admin || len(sc.Repositories) != 1 || sc.Repositories[0].Repositories[0] != "web/npm-all" ||
		strings.Join(sc.Repositories[0].Actions, ",") != "read,deploy" {
		t.Fatalf("scope %+v", sc)
	}
}

func TestR_AUTH_034_TheURLsOfTheStartAreHTTPS(t *testing.T) {
	if _, err := httpsBase("http://quader.test"); err == nil {
		t.Fatal("an http base URL started a login")
	}
	if got, err := httpsBase("https://quader.test/"); err != nil || got != "https://quader.test" {
		t.Fatalf("httpsBase = %q %v", got, err)
	}
}

// TestR_AUTH_036_ADevicesToolNameIsText: a client_id that is empty, too long, no UTF-8 or holds a control character is refused with
// invalid_request before anything is stored; another name goes on to the next check (here the origin of the approval page, which is
// missing). Unit: no I/O.
func TestR_AUTH_036_ADevicesToolNameIsText(t *testing.T) {
	for name, refused := range map[string]bool{
		"release-script":         false,
		"Prüfwerkzeug 7":         false,
		"":                       true,
		strings.Repeat("a", 257): true,
		"a\nb":                   true,
		"tool\xff":               true, // no UTF-8: a text column takes none
	} {
		_, err := (&Service{}).AuthorizeDevice(context.Background(), DeviceStart{ClientID: name})
		var oe *OAuthError
		if got := errors.As(err, &oe) && oe.Code == ErrInvalidRequest; got != refused {
			t.Errorf("client_id %q: %v, refused %v, want %v", name, err, got, refused)
		}
	}
}

// logoutTokens records the values a logout hands to the token service.
type logoutTokens struct {
	Tokens
	revoked []string
}

func (l *logoutTokens) RevokeAtLogout(_ context.Context, _ principal.Caller, raw string) error {
	l.revoked = append(l.revoked, raw)
	return nil
}

// budget admits as many calls per bucket as it holds.
type budget map[string]int

func (b budget) Allow(_ context.Context, bucket string) (bool, time.Duration) {
	b[bucket]--
	return b[bucket] >= 0, time.Minute
}

// TestR_AUTH_035_TheLogoutRevokesByValueOutOfTheRevocationsBudget: whoever sends it, the token in the path is revoked, one call of
// auth.token_revocations each, an IPv6 address as its /64; beyond the budget and with npm_logout_revokes off nothing is.
func TestR_AUTH_035_TheLogoutRevokesByValueOutOfTheRevocationsBudget(t *testing.T) {
	toks := &logoutTokens{}
	s := &Service{o: Options{Tokens: toks, Clients: config.AuthClients{NpmLogoutRevokes: true}, Revocations: budget{"2001:db8::/64": 1}}}
	logout := func(addr, tok string) error {
		return s.Logout(context.Background(), principal.Caller{}, netip.MustParseAddr(addr), tok)
	}
	if err := logout("2001:db8::1", "first"); err != nil {
		t.Fatal(err)
	}
	if err := logout("2001:db8::2", "second"); err == nil {
		t.Fatal("a logout beyond the budget reports nothing for the log")
	}
	s.o.Revocations, s.o.Clients.NpmLogoutRevokes = nil, false
	if err := logout("2001:db8::1", "third"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(toks.revoked, []string{"first"}) {
		t.Fatalf("revoked %v, want the first alone", toks.revoked)
	}
}

// TestR_AUTH_034_AnAddressWithoutARegistryIsNotApproved: npm's login at an address that names no npm repository the approver can see is
// refused with its own code, a failure of the question is no answer about the address, and a login that names no registry is not asked.
func TestR_AUTH_034_AnAddressWithoutARegistryIsNotApproved(t *testing.T) {
	npm := Record{Kind: KindNpm, Registry: "it/npm-all"}
	down := errs.E(errs.Unavailable, errs.CodeUnavailable, "down")
	finds := func(found bool, err error) func(context.Context, string) (bool, error) {
		return func(_ context.Context, registry string) (bool, error) { return found && registry == "it/npm-all", err }
	}
	for name, c := range map[string]struct {
		rec   Record
		finds func(context.Context, string) (bool, error)
		want  string
	}{
		"found":                     {npm, finds(true, nil), ""},
		"not found":                 {npm, finds(false, nil), errs.CodeLoginRegistryNotFound},
		"no reader":                 {npm, nil, errs.CodeLoginRegistryNotFound},
		"the question fails":        {npm, finds(false, down), errs.CodeUnavailable},
		"a device names none":       {Record{Kind: KindDevice}, nil, ""},
		"a Terraform login as well": {Record{Kind: KindTerraform}, nil, ""},
	} {
		got := ""
		if e, ok := errs.As(registryKnown(context.Background(), Approver{Finds: c.finds}, c.rec)); ok {
			got = e.Code
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
