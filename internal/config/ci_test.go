package config

import (
	"strings"
	"testing"
	"time"
)

func loadCI(t *testing.T, file string, env ...string) (*Loaded, error) {
	t.Helper()
	return Load(Options{File: "/c.yaml", ReadFile: fakeFS(map[string]string{"/c.yaml": file}), Environ: minimalEnv(env...), Command: CommandMigrate})
}

// Contract of R-CI-001 (phase 5); the requirement's evidence comes from the tests of its work package.
func TestTheCISectionDefaults(t *testing.T) {
	l, err := loadCI(t, "")
	if err != nil {
		t.Fatal(err)
	}
	c := l.Config.CI
	t.Run("signing key settings", func(t *testing.T) { // R-CI-003
		sk := c.SigningKeys
		if sk.DefaultRefreshInterval != time.Hour || sk.MinRefreshInterval != 5*time.Minute || sk.MaxRefreshInterval != 24*time.Hour ||
			sk.UnknownKIDRefreshInterval != time.Minute || sk.MaxStale != 24*time.Hour || sk.FetchTimeout != 5*time.Second ||
			sk.MaxResponseBytes != 1048576 || sk.CacheSafetyTTL != 10*time.Minute {
			t.Fatalf("%+v", sk)
		}
	})
	t.Run("exchange settings", func(t *testing.T) { // R-CI-007 R-CI-021
		e := c.Exchange
		rl := e.RateLimit
		if !e.Enabled || !e.ExposeReason || e.MaxBodyBytes != 65536 || e.MaxSubjectTokenBytes != 16384 ||
			rl.PerClientIPPerMinute != 600 || rl.PerClientIPBurst != 100 || rl.PerSubjectPerMinute != 300 || rl.PerSubjectBurst != 100 || len(rl.ExemptCIDRs) != 0 {
			t.Fatalf("%+v", e)
		}
	})
	t.Run("the rest", func(t *testing.T) { // R-CI-009 R-CI-016 R-CI-018 R-CI-020
		if c.Mappings.MaxPerIssuer != 1000 || c.Mappings.CacheSafetyTTL != 10*time.Minute ||
			c.Token.DefaultTTL != 15*time.Minute || c.Token.MaxTTL != time.Hour || c.Token.MinTTL != 30*time.Second ||
			c.Replay.RetentionAfterExpiry != 15*time.Minute || c.Replay.WarnAfterExchanges != 10 ||
			c.Issuances.Retention != 8760*time.Hour || len(c.Issuers) != 0 {
			t.Fatalf("%+v", c)
		}
	})
}

// Contract of R-CI-016 (phase 5); the requirement's evidence comes from the tests of its work package.
func TestTheLifetimeCeilingIsOne(t *testing.T) {
	t.Run("ci.token.max_ttl above auth.tokens.cit.max_ttl names both keys", func(t *testing.T) { // R-CI-016
		_, err := loadCI(t, "", "QUADER_CI_TOKEN_MAX_TTL=6h", "QUADER_AUTH_TOKENS_CIT_MAX_TTL=2h")
		if err == nil || !strings.Contains(err.Error(), "ci.token.max_ttl") || !strings.Contains(err.Error(), "auth.tokens.cit.max_ttl") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("the environment override of the specification", func(t *testing.T) { // R-CI-016
		l, err := loadCI(t, "", "QUADER_CI_TOKEN_MAX_TTL=30m")
		if err != nil || l.Config.CI.Token.MaxTTL != 30*time.Minute {
			t.Fatalf("%v %v", l, err)
		}
	})
	t.Run("a default ttl above the maximum is refused", func(t *testing.T) { // R-CI-016
		_, err := loadCI(t, "ci:\n  token:\n    default_ttl: 2h\n")
		if err == nil || !strings.Contains(err.Error(), "ci.token.default_ttl") {
			t.Fatalf("err = %v", err)
		}
	})
}

// R-CI-018, Q-CI-51: a recorded jti is kept at least a minute past the subject token's exp and the issuer's skew, so a
// replica whose clock lags the database's by less than that never accepts a single-use token whose row the cleanup
// already deleted.
func TestR_CI_018_TheReplayRetentionHasAFloor(t *testing.T) {
	for _, v := range []string{"0s", "59s"} {
		if _, err := loadCI(t, "ci:\n  replay:\n    retention_after_expiry: "+v+"\n"); err == nil || !strings.Contains(err.Error(), "ci.replay.retention_after_expiry") {
			t.Errorf("%s: err = %v", v, err)
		}
	}
	if l, err := loadCI(t, "ci:\n  replay:\n    retention_after_expiry: 1m\n"); err != nil || l.Config.CI.Replay.RetentionAfterExpiry != time.Minute {
		t.Errorf("1m: %v", err)
	}
}

// R-CI-009, Q-CI-49: a project's tier holds at most ci.mappings.max_per_project mappings of one issuer, at most
// ci.mappings.max_per_issuer.
func TestR_CI_009_TheMappingQuotaOfAProject(t *testing.T) {
	l, err := loadCI(t, "")
	if err != nil || l.Config.CI.Mappings.MaxPerProject != 100 {
		t.Fatalf("default %v, %v", l, err)
	}
	if _, err := loadCI(t, "ci:\n  mappings:\n    max_per_issuer: 50\n    max_per_project: 60\n"); err == nil || !strings.Contains(err.Error(), "ci.mappings.max_per_project") {
		t.Fatalf("a project quota above the issuer's limit: err = %v", err)
	}
}

// Contract of R-CI-021 (phase 5); the requirement's evidence comes from the tests of its work package.
func TestThePerIssuerBucketIsRetired(t *testing.T) {
	t.Run("the key in the file names its replacement", func(t *testing.T) { // R-CI-021
		_, err := loadCI(t, "ci:\n  exchange:\n    rate_limit:\n      per_issuer_per_second: 5\n")
		if err == nil || !strings.Contains(err.Error(), "ci.exchange.rate_limit.per_issuer_per_second") || !strings.Contains(err.Error(), "per_client_ip_per_minute") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("the environment variable names its replacement", func(t *testing.T) { // R-CI-021
		_, err := loadCI(t, "", "QUADER_CI_EXCHANGE_RATE_LIMIT_PER_ISSUER_PER_SECOND=5")
		if err == nil || !strings.Contains(err.Error(), "per_subject_per_minute") {
			t.Fatalf("err = %v", err)
		}
	})
}

// R-CI-022 is withdrawn (Q-CI-71): its key is gone, so a configuration that still sets it is refused as an unknown key.
func TestTheWithdrawnJobTokenFallbackKeyIsRefused(t *testing.T) {
	_, err := loadCI(t, "ci:\n  job_token_fallback:\n    enabled: true\n")
	if err == nil || !strings.Contains(err.Error(), "job_token_fallback") {
		t.Fatalf("err = %v", err)
	}
}

// Contract of R-CI-001 (phase 5); the requirement's evidence comes from the tests of its work package.
func TestIssuersFromTheConfiguration(t *testing.T) {
	t.Run("R-CI-001 the owner's declaration loads and keeps the keys left out unset", func(t *testing.T) {
		l, err := loadCI(t, `ci:
  issuers:
    - name: gitlab-main
      kind: gitlab
      issuer: https://gitlab.example.com
      public_issuer: false
      allowed_audiences: ["https://packages.example.com"]
      ca_bundle_ref: file:/var/run/secrets/gitlab-ca/ca.crt
`)
		if err != nil {
			t.Fatal(err)
		}
		got := l.Config.CI.Issuers
		if len(got) != 1 || got[0].Name != "gitlab-main" || got[0].PublicIssuer == nil || *got[0].PublicIssuer ||
			got[0].ExclusiveAudience != nil || got[0].CABundleRef == nil || len(got[0].AllowedAudiences) != 1 {
			t.Fatalf("%+v", got)
		}
	})
	refusals := []struct{ name, entry, want string }{
		{"a name that breaks the rule", "{name: GitLab, kind: gitlab, issuer: https://g.example.com}", "ci.issuers[0].name"},
		{"an http issuer", "{name: gl, kind: gitlab, issuer: http://g.example.com}", "ci.issuers[0].issuer"},
		{"an unknown kind", "{name: jk, kind: jenkins, issuer: https://jenkins.example.com/oidc}", "ci.issuers[0].kind"},
		// R-CI-031: a named kind's profile fixes its role claims.
		{"a recipe on a named kind", "{name: gh, kind: github, issuer: https://token.actions.githubusercontent.com, recipe: jenkins}", "ci.issuers[0].recipe"},
		{"an HMAC algorithm", "{name: gl, kind: gitlab, issuer: https://g.example.com, allowed_algorithms: [HS256]}", "ci.issuers[0].allowed_algorithms"},
		{"a clock skew above 300", "{name: gl, kind: gitlab, issuer: https://g.example.com, clock_skew_seconds: 301}", "ci.issuers[0].clock_skew_seconds"},
		{"an empty audience list", "{name: gl, kind: gitlab, issuer: https://g.example.com, allowed_audiences: []}", "ci.issuers[0].allowed_audiences"},
		// R-CI-016, Q-CI-47: a bound below ci.token.min_ttl (30 s) would refuse every exchange of the issuer.
		{"a max TTL below ci.token.min_ttl", "{name: gl, kind: gitlab, issuer: https://g.example.com, max_ttl_seconds: 29}", "ci.issuers[0].max_ttl_seconds"},
	}
	for _, tc := range refusals {
		t.Run(tc.name+" is refused and names the key", func(t *testing.T) { // R-CI-001
			_, err := loadCI(t, "ci:\n  issuers:\n    - "+tc.entry+"\n")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	t.Run("an issuer declared twice names both", func(t *testing.T) { // R-CI-001
		_, err := loadCI(t, "ci:\n  issuers:\n    - {name: a1, kind: gitlab, issuer: https://g.example.com}\n    - {name: a2, kind: gitlab, issuer: https://g.example.com}\n")
		if err == nil || !strings.Contains(err.Error(), "ci.issuers[1].issuer") || !strings.Contains(err.Error(), "ci.issuers[0]") {
			t.Fatalf("err = %v", err)
		}
	})
}

// Every address of a declared issuer is an https URL without user information, and the refusal prints no password.
func TestR_CI_001_TheAddressesOfADeclaredIssuerCarryNoCredential(t *testing.T) {
	const password = "s3cretpw"
	address := func(scheme, info string) string { return scheme + "://" + info + "g.example.com/x" }
	for _, key := range []string{"issuer", "discovery_url", "jwks_uri"} {
		for _, c := range []struct{ name, address, want string }{
			{"with a password", address("https", "reader:"+password+"@"), "user information"},
			{"over http with a password", address("http", "reader:"+password+"@"), "https"},
			{"without a host", "https:///x", "https"},
			{"with a slash in the password", "https://reader:pa/" + password + "@g.example.com/x", "https"},
			{"without a scheme", "//reader:" + password + "@g.example.com/x", "https"},
		} {
			t.Run(key+" "+c.name, func(t *testing.T) {
				entry := map[string]string{"issuer": "https://g.example.com"}
				entry[key] = c.address
				file := "ci:\n  issuers:\n    - name: gl\n      kind: gitlab\n"
				for k, v := range entry {
					file += "      " + k + ": " + v + "\n"
				}
				_, err := loadCI(t, file)
				if err == nil || !strings.Contains(err.Error(), "ci.issuers[0]."+key) || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("err = %v, want a refusal of %s that names %q", err, key, c.want)
				}
				if strings.Contains(err.Error(), password) {
					t.Error("the refusal prints the password")
				}
			})
		}
	}
	if _, err := loadCI(t, "ci:\n  issuers:\n    - {name: gl, kind: gitlab, issuer: https://g.example.com, jwks_uri: \"https://g.example.com/k?p=main\"}\n"); err != nil {
		t.Errorf("a key set address with a query: %v", err)
	}
}

// R-AUTH-026, R-AUTH-041: the ceilings of the personal and service-account token lifetimes stop at 100 years, the largest
// maximum the replay of settings.auth.changed reads, so the runtime maximum the settings API stores is one the journal replays.
func TestR_AUTH_026_TheTokenLifetimeCeilingsStopAtOneHundredYears(t *testing.T) {
	for _, kind := range []string{"PAT", "SAT"} {
		key := "auth.tokens." + strings.ToLower(kind) + ".max_ttl"
		if l, err := loadCI(t, "", "QUADER_AUTH_TOKENS_"+kind+"_MAX_TTL=876000h"); err != nil {
			t.Errorf("%s: 876000h refused: %v (%v)", key, err, l)
		}
		_, err := loadCI(t, "", "QUADER_AUTH_TOKENS_"+kind+"_MAX_TTL=876001h")
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: 876001h: err = %v, want a refusal naming the key", key, err)
		}
	}
}

// TestR_CI_037_ProviderConnectionsFromTheConfiguration: ci.providers loads with the defaults per kind, and every rule refuses by the
// key it breaks (R-CI-037).
func TestR_CI_037_ProviderConnectionsFromTheConfiguration(t *testing.T) {
	l, err := loadCI(t, `ci:
  providers:
    - {name: gh, kind: github, client_id: Iv1.abc, client_secret_file: /run/s}
    - {name: ghe, kind: github, web_url: https://ghe.example.com}
    - {name: gl, kind: gitlab, web_url: https://gitlab.example.com/}
    - {name: forge, kind: forgejo, web_url: https://code.example.com}
`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		"gh":    {"https://github.com", "https://api.github.com"},
		"ghe":   {"https://ghe.example.com", "https://ghe.example.com/api/v3"},
		"gl":    {"https://gitlab.example.com", "https://gitlab.example.com/api/v4"},
		"forge": {"https://code.example.com", "https://code.example.com/api/v1"},
	}
	for _, p := range l.Config.CI.Providers {
		if got := [2]string{p.EffectiveWebURL(), p.EffectiveAPIURL()}; got != want[p.Name] {
			t.Errorf("%s: %v, want %v", p.Name, got, want[p.Name])
		}
	}
	for name, tc := range map[string]struct{ entry, want string }{
		"an unknown kind":                  {"{name: az, kind: azure}", "ci.providers[0].kind"},
		"a forgejo connection with an app": {"{name: f, kind: forgejo, web_url: https://c.example.com, client_id: x, client_secret_file: /s}", "ci.providers[0].client_id"},
		"a forgejo connection without web": {"{name: f1, kind: forgejo}", "ci.providers[0].web_url"},
		"a client ID without its secret":   {"{name: gh, kind: github, client_id: x}", "ci.providers[0].client_secret_file"},
		"an http address":                  {"{name: gl, kind: gitlab, web_url: http://g.example.com}", "ci.providers[0].web_url"},
		"an env CA bundle":                 {"{name: gl, kind: gitlab, ca_bundle_ref: env:X}", "ci.providers[0].ca_bundle_ref"},
		"a name that breaks the rule":      {"{name: GH, kind: github}", "ci.providers[0].name"},
	} {
		if _, err := loadCI(t, "ci:\n  providers:\n    - "+tc.entry+"\n"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %s", name, err, tc.want)
		}
	}
	if _, err := loadCI(t, "ci:\n  providers:\n    - {name: gh, kind: github}\n    - {name: gh, kind: gitlab}\n"); err == nil ||
		!strings.Contains(err.Error(), "ci.providers[1].name") {
		t.Errorf("a duplicate name: %v", err)
	}
}

// R-CI-038: an issuer's browse_provider names a connection of ci.providers of the issuer's own CI system; another name, a connection
// of another CI system and a CI system without a picker are refused at load.
func TestR_CI_038_AnIssuersBrowseProviderIsADeclaredConnection(t *testing.T) {
	issuer := "ci:\n  providers:\n    - name: github\n      kind: github\n      client_id: app\n      client_secret_file: /run/secret\n" +
		"  issuers:\n    - name: gh\n      kind: github\n      issuer: https://token.actions.githubusercontent.com\n      browse_provider: "
	if l, err := loadCI(t, issuer+"github\n"); err != nil || *l.Config.CI.Issuers[0].BrowseProvider != "github" {
		t.Fatalf("a declared connection: %v", err)
	}
	if _, err := loadCI(t, issuer+"gitlab-corp\n"); err == nil || !strings.Contains(err.Error(), "ci.issuers[0].browse_provider") {
		t.Fatalf("an undeclared connection: %v", err)
	}
	gitlab := "ci:\n  providers:\n    - name: github\n      kind: github\n      client_id: app\n      client_secret_file: /run/secret\n" +
		"  issuers:\n    - name: gl\n      kind: gitlab\n      issuer: https://gitlab.example.com\n      browse_provider: github\n"
	if _, err := loadCI(t, gitlab); err == nil || !strings.Contains(err.Error(), "is a github connection; an issuer of kind gitlab browses a gitlab connection") {
		t.Fatalf("a GitLab issuer naming a GitHub connection: %v", err)
	}
	jenkins := "ci:\n  providers:\n    - name: github\n      kind: github\n      client_id: app\n      client_secret_file: /run/secret\n" +
		"  issuers:\n    - name: j\n      kind: generic\n      recipe: jenkins\n      issuer: https://jenkins.example.com/oidc\n      browse_provider: github\n"
	if _, err := loadCI(t, jenkins); err == nil || !strings.Contains(err.Error(), "has no pipeline picker") {
		t.Fatalf("a Jenkins issuer with a picker: %v", err)
	}
}
