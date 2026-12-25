package outboundproxies

import (
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// codesOf returns the field pointers and codes of a validation error, "pointer code" each.
func codesOf(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var e *errs.Error
	if !errors.As(err, &e) {
		t.Fatalf("not a validation error: %v", err)
	}
	var out []string
	for _, f := range e.Fields {
		out = append(out, f.Pointer+" "+f.Rule())
	}
	return out
}

// TestR_REPO_037_AProxyURLIsTheSchemeHostAndPort is the unit test of the proxy URL's rules: http or https, a host and an explicit
// port, nothing a client would have to guess or strip.
func TestR_REPO_037_AProxyURLIsTheSchemeHostAndPort(t *testing.T) {
	good := map[string]string{
		"http://egress.corp.example:3128":   "http://egress.corp.example:3128",
		"HTTPS://Egress.Corp.Example:8443/": "https://egress.corp.example:8443",
		"http://10.0.0.1:8080":              "http://10.0.0.1:8080",
		"http://[2001:db8::1]:3128":         "http://[2001:db8::1]:3128",
	}
	for in, want := range good {
		u, why := ParseURL(in)
		if why != "" || u.String() != want {
			t.Errorf("%q: got %v %q, want %q", in, u, why, want)
		}
	}
	for _, in := range []string{
		"", "egress.corp.example:3128", "socks5://egress.corp.example:1080", "http://egress.corp.example",
		"http://user:pw@egress.corp.example:3128", "http://egress.corp.example:3128/path", "http://egress.corp.example:3128?q=1",
		"http://egress.corp.example:0", "http://egress.corp.example:70000", "http://:3128",
	} {
		if _, why := ParseURL(in); why == "" {
			t.Errorf("%q was accepted", in)
		}
	}
}

// TestR_REPO_037_ADefinitionIsValidatedBeforeItIsStored is the unit test of the rest of a write's rules: the username, the password's
// value or reference bound to the proxy host, a kept password whose address changes, the bypass patterns and the scopes.
func TestR_REPO_037_ADefinitionIsValidatedBeforeItIsStored(t *testing.T) {
	const url = "http://egress.corp.example:3128"
	secret := func(v string) passwordWrite { s := observability.Secret(v); return passwordWrite{value: &s} }
	ref := func(file string) passwordWrite { return passwordWrite{ref: &repository.SecretRef{File: file}} }

	t.Run("R-REPO-037 a full definition passes in canonical form", func(t *testing.T) {
		d, err := resolve("corp", url, "quader", secret("pw"), []string{"*.Internal.Example", "*.internal.example", "10.*"},
			[]string{"system", "repositories"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(d.bypass, []string{"*.internal.example", "10.*"}) || !slices.Equal(d.defaults, []string{"repositories", "system"}) {
			t.Errorf("bypass %v, defaults %v", d.bypass, d.defaults)
		}
	})

	cases := []struct {
		name     string
		url      string
		user     string
		pw       passwordWrite
		bypass   []string
		defaults []string
		cur      *Proxy
		want     string
	}{
		{"a colon in the username", url, "a:b", passwordWrite{}, nil, nil, nil, "/username header_value"},
		{"an empty password", url, "", secret(""), nil, nil, nil, "/password/value required"},
		{"a line break in the password", url, "", secret("a\nb"), nil, nil, nil, "/password/value header_value"},
		{"a reference outside the proxy's domain", url, "", ref("other.example/pw"), nil, nil, nil, "/password/secretRef credential_host"},
		{"a malformed bypass pattern", url, "", passwordWrite{}, []string{"[bad"}, nil, nil, "/bypassHosts/0 host"},
		{"an unknown scope", url, "", passwordWrite{}, nil, []string{"everything"}, nil, "/defaultScopes/0 not_one_of"},
		{
			"a kept sealed password with another host", "http://other.corp.example:3128", "",
			passwordWrite{keep: true},
			nil, nil,
			&Proxy{URL: url, Password: Password{Set: true}}, "/password value_needed",
		},
		{
			"a kept sealed password with another scheme", "https://egress.corp.example:3128", "",
			passwordWrite{keep: true},
			nil, nil,
			&Proxy{URL: url, Password: Password{Set: true}}, "/password value_needed",
		},
		{
			"a kept sealed password with another port", "http://egress.corp.example:8080", "",
			passwordWrite{keep: true},
			nil, nil,
			&Proxy{URL: url, Password: Password{Set: true}}, "/password value_needed",
		},
		{
			"a kept reference that does not bind the new host", "http://egress.elsewhere.example:3128", "",
			passwordWrite{keep: true},
			nil,
			nil, &Proxy{URL: url, Password: Password{Ref: &repository.SecretRef{File: "corp.example/pw"}}}, "/password/secretRef credential_host",
		},
	}
	for _, c := range cases {
		t.Run("R-REPO-037 "+c.name+" is refused", func(t *testing.T) {
			_, err := resolve("corp", c.url, c.user, c.pw, c.bypass, c.defaults, c.cur)
			if got := codesOf(t, err); !slices.Contains(got, c.want) {
				t.Errorf("got %v, want %q among them", got, c.want)
			}
		})
	}

	t.Run("R-REPO-037 a reference in the proxy's domain and a kept password with an unchanged address pass", func(t *testing.T) {
		if _, err := resolve("corp", url, "", ref("corp.example/pw"), nil, nil, nil); err != nil {
			t.Error(err)
		}
		cur := &Proxy{URL: url, Password: Password{Set: true}}
		if _, err := resolve("corp", "http://Egress.Corp.example:3128", "", passwordWrite{keep: true}, nil, nil, cur); err != nil {
			t.Error(err)
		}
	})
}

// TestR_REPO_037_AScopeHasOneDefault is the unit test of the check a write runs under the table lock: the scopes another definition
// is already the default for are refused with its name.
func TestR_REPO_037_AScopeHasOneDefault(t *testing.T) {
	others := map[string][]string{"corp": {"repositories"}, "sys": {"system"}, "spare": {}}
	if got := takenScopes([]string{"repositories"}, others); len(got) != 1 || got["repositories"] != "corp" {
		t.Errorf("repositories: %v", got)
	}
	if got := takenScopes([]string{"repositories", "system"}, others); len(got) != 2 || got["system"] != "sys" {
		t.Errorf("both: %v", got)
	}
	if got := takenScopes(nil, others); len(got) != 0 {
		t.Errorf("none: %v", got)
	}
}
