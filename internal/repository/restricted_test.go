package repository

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// restrictedFields validates two remote sections of the npmlike format, the stored one
// ("" for none) and the next, and returns the field codes the rules of a project
// administrator add to next (Q-REPO-127, Q-REPO-128).
func restrictedFields(t *testing.T, stored, next string) map[string]string {
	t.Helper()
	var cur *Document
	if stored != "" {
		d, v := validateRemoteDoc(t, stored)
		if err := v.err(); err != nil {
			t.Fatalf("stored: %v", err)
		}
		cur = &d
	}
	nd, v := validateRemoteDoc(t, next)
	if err := v.err(); err != nil {
		t.Fatalf("next: %v", err)
	}
	remoteWriteRules(v, Caller{Restricted: true}, cur, &nd)
	out := map[string]string{}
	for _, f := range v.fields {
		out[f.Pointer] = f.Code
	}
	return out
}

func TestR_AUTHZ_026_RestrictedRemoteRules(t *testing.T) {
	const (
		sealed  = `{"url":"https://partner.example.test/","authMode":"bearer","password":{"set":true}}`
		ref     = `{"url":"https://partner.example.test/","authMode":"bearer","password":{"secretRef":{"file":"example.test/partner"}}}`
		routed  = `{"url":"https://partner.example.test/","sourceNetwork":"10.99.0.0/24","outboundProxy":{"mode":"direct"},"extraHosts":[{"pattern":"cdn.example.test"}]}`
		elsewhr = `"url":"https://evil.example.test/"`
	)
	cases := []struct {
		name, stored, next string
		want               map[string]string
	}{
		{"R-REPO-033 a value of its own is always allowed", "", `{"url":"https://evil.example.test/","authMode":"bearer","password":{"value":"mine"}}`, nil},
		{"R-REPO-033 a create names no reference", "", ref, map[string]string{"/remote/password/secretRef": "secret_value_required"}},
		{"R-REPO-033 the stored reference sent back is kept", ref, ref, nil},
		{
			"R-REPO-033 another reference is refused", ref, `{"url":"https://partner.example.test/","authMode":"bearer","password":{"secretRef":{"file":"example.test/other"}}}`,
			map[string]string{"/remote/password/secretRef": "secret_value_required"},
		},
		{"R-REPO-033 a kept value with another url", sealed, `{` + elsewhr + `,"authMode":"bearer","password":{"set":true}}`, map[string]string{"/remote/password": "secret_value_required"}},
		{"R-REPO-033 the kept reference with another url", ref, `{` + elsewhr + `,"authMode":"bearer","password":{"secretRef":{"file":"example.test/partner"}}}`, map[string]string{"/remote/password": "secret_value_required"}},
		{"R-REPO-033 a kept value whatever the auth mode says", sealed, `{` + elsewhr + `,"authMode":"none","password":{"set":true}}`, map[string]string{"/remote/password": "secret_value_required"}},
		{"R-REPO-033 a new value with another url", sealed, `{` + elsewhr + `,"authMode":"bearer","password":{"value":"new"}}`, nil},
		{"R-REPO-033 no credential with another url", sealed, `{` + elsewhr + `}`, nil},
		{
			"R-REPO-033 a new host that receives credentials", sealed,
			`{"url":"https://partner.example.test/","authMode":"bearer","password":{"set":true},"extraHosts":[{"pattern":"*.example.test","sendCredentials":true}]}`,
			map[string]string{"/remote/password": "secret_value_required"},
		},
		{
			"R-REPO-033 a new host without credentials", sealed,
			`{"url":"https://partner.example.test/","authMode":"bearer","password":{"set":true},"extraHosts":[{"pattern":"*.example.test"}]}`, nil,
		},
		{
			"R-REPO-033 forwarding on redirects", sealed, `{"url":"https://partner.example.test/","authMode":"bearer","password":{"set":true},"forwardAuthOnRedirect":true}`,
			map[string]string{"/remote/password": "secret_value_required"},
		},
		{
			"R-REPO-024 R-REPO-037 a create chooses no outbound path", "", routed,
			map[string]string{"/remote/sourceNetwork": "outbound_path_restricted", "/remote/outboundProxy/mode": "outbound_path_restricted"},
		},
		{"R-REPO-024 R-REPO-037 the stored path stays with url and hosts", routed, routed, nil},
		{
			"R-REPO-024 R-REPO-037 the stored path does not follow a new url", routed,
			`{` + elsewhr + `,"sourceNetwork":"10.99.0.0/24","outboundProxy":{"mode":"direct"},"extraHosts":[{"pattern":"cdn.example.test"}]}`,
			map[string]string{"/remote/sourceNetwork": "outbound_path_restricted", "/remote/outboundProxy/mode": "outbound_path_restricted"},
		},
		{
			"R-REPO-024 R-REPO-037 nor a new extra host", routed,
			`{"url":"https://partner.example.test/","sourceNetwork":"10.99.0.0/24","outboundProxy":{"mode":"direct"},"extraHosts":[{"pattern":"cdn.example.test"},{"pattern":"*"}]}`,
			map[string]string{"/remote/sourceNetwork": "outbound_path_restricted", "/remote/outboundProxy/mode": "outbound_path_restricted"},
		},
		{
			"R-REPO-024 R-REPO-037 another source network", routed,
			`{"url":"https://partner.example.test/","sourceNetwork":"10.98.0.0/24","outboundProxy":{"mode":"direct"},"extraHosts":[{"pattern":"cdn.example.test"}]}`,
			map[string]string{"/remote/sourceNetwork": "outbound_path_restricted"},
		},
		{
			"R-REPO-037 nor a named proxy, which stays an administrator's choice", "", `{` + elsewhr + `,"outboundProxy":{"mode":"named","name":"corp"}}`,
			map[string]string{"/remote/outboundProxy/mode": "outbound_path_restricted"},
		},
		{
			"R-REPO-037 the named proxy an administrator set stays with url and hosts",
			`{"url":"https://partner.example.test/","outboundProxy":{"mode":"named","name":"corp"}}`,
			`{"url":"https://partner.example.test/","outboundProxy":{"mode":"named","name":"corp"}}`, nil,
		},
		{
			"R-REPO-037 but is not exchanged for another proxy",
			`{"url":"https://partner.example.test/","outboundProxy":{"mode":"named","name":"corp"}}`,
			`{"url":"https://partner.example.test/","outboundProxy":{"mode":"named","name":"partner"}}`,
			map[string]string{"/remote/outboundProxy/mode": "outbound_path_restricted"},
		},
		{"R-REPO-024 R-REPO-037 the defaults are always allowed", routed, `{` + elsewhr + `,"sourceNetwork":null,"outboundProxy":{"mode":"default"}}`, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := restrictedFields(t, c.stored, c.next)
			if len(got) != len(c.want) {
				t.Fatalf("fields = %v, want %v", got, c.want)
			}
			for p, code := range c.want {
				if got[p] != code {
					t.Errorf("%s = %q, want %q (all: %v)", p, got[p], code, got)
				}
			}
		})
	}
	t.Run("R-REPO-033 a holder of repositories:write-config is not bound by the rules", func(t *testing.T) {
		nd, v := validateRemoteDoc(t, ref)
		remoteWriteRules(v, Caller{}, nil, &nd)
		if err := v.err(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-REPO-033 the rule's code answers at the top", func(t *testing.T) {
		nd, v := validateRemoteDoc(t, ref)
		remoteWriteRules(v, Caller{Restricted: true}, nil, &nd)
		e, ok := errs.As(v.err())
		if !ok || e.Code != errs.CodeSecretValueRequired || e.Status() != 422 {
			t.Fatalf("%v", v.err())
		}
	})
}

// writeFields validates two remote sections of the npmlike format, the stored one and the next, gives each the member
// ansible.authUrl named ("" for none), and returns the field codes the rules of a write by c add to next.
func writeFields(t *testing.T, c Caller, stored, next, storedAuthURL, nextAuthURL string) map[string]string {
	t.Helper()
	cur, v := validateRemoteDoc(t, stored)
	if err := v.err(); err != nil {
		t.Fatalf("stored: %v", err)
	}
	nd, v := validateRemoteDoc(t, next)
	if err := v.err(); err != nil {
		t.Fatalf("next: %v", err)
	}
	for d, u := range map[*Document]string{&cur: storedAuthURL, &nd: nextAuthURL} {
		if u != "" {
			d.Ansible = json.RawMessage(`{"authUrl":"` + u + `"}`)
		}
	}
	remoteWriteRules(v, c, &cur, &nd)
	out := map[string]string{}
	for _, f := range v.fields {
		out[f.Pointer] = f.Code
	}
	return out
}

// R-REPO-033 (Q-REPO-503, Q-REPO-504): whoever writes, a kept sealed credential does not follow a change of where it goes.
func TestR_REPO_033_EveryWriterGivesTheSecretAgainWhereItWouldGoSomewhereNew(t *testing.T) {
	const (
		kept   = `"authMode":"bearer","password":{"set":true}`
		stored = `{"url":"https://partner.example.test/npm/",` + kept + `}`
		realm  = "https://partner.example.test/realm/token"
	)
	refused := map[string]string{"/remote/password": "secret_value_required"}
	admin, owner := Caller{}, Caller{Restricted: true}
	cases := []struct {
		name                 string
		c                    Caller
		next, storedA, nextA string
		want                 map[string]string
	}{
		{"an unchanged url keeps the value", admin, stored, "", "", nil},
		{"another path on the same origin", admin, `{"url":"https://partner.example.test/other/",` + kept + `}`, "", "", refused},
		{"another host", admin, `{"url":"https://evil.example.test/npm/",` + kept + `}`, "", "", refused},
		{"plain http on the same host", admin, `{"url":"http://partner.example.test/npm/",` + kept + `}`, "", "", refused},
		{
			"a new host that receives credentials", admin,
			`{"url":"https://partner.example.test/npm/",` + kept + `,"extraHosts":[{"pattern":"*.example.test","sendCredentials":true}]}`, "", "", refused,
		},
		{"forwarding on redirects", admin, `{"url":"https://partner.example.test/npm/",` + kept + `,"forwardAuthOnRedirect":true}`, "", "", refused},
		{"a new realm", admin, stored, "", realm, refused},
		{"another path of the realm", admin, stored, realm, "https://partner.example.test/realm/other", refused},
		{"no realm any more", admin, stored, realm, "", refused},
		{"the same realm", admin, stored, realm, realm, nil},
		{"a new value with another url", admin, `{"url":"https://evil.example.test/","authMode":"bearer","password":{"value":"new"}}`, "", "", nil},
		{"no credential with another url", admin, `{"url":"https://evil.example.test/"}`, "", "", nil},
		{
			"a mounted reference stays bound to its domain", admin,
			`{"url":"https://other.example.test/","authMode":"bearer","password":{"secretRef":{"file":"example.test/partner"}}}`, "", "", nil,
		},
		{"an Owner's new realm", owner, stored, realm, "https://evil.example.test/token", refused},
		{
			"the product's write in the project upstream keeps its own rule of the hosts",
			Caller{product: productWrite{on: true}},
			`{"url":"https://partner.example.test/other/",` + kept + `}`, "", "", nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := writeFields(t, c.c, stored, c.next, c.storedA, c.nextA)
			if len(got) != len(c.want) {
				t.Fatalf("fields = %v, want %v", got, c.want)
			}
			for p, code := range c.want {
				if got[p] != code {
					t.Errorf("%s = %q, want %q (all: %v)", p, got[p], code, got)
				}
			}
		})
	}
}
