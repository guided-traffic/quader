package repository

import "testing"

// The folder of a reference binds its value to a domain (Q-REPO-493): the domain and the hosts below it on a label boundary.
func TestR_REPO_033_SecretRefBinding(t *testing.T) {
	t.Run("R-REPO-033 a host equal to the folder or below it on a label boundary", func(t *testing.T) {
		ref := SecretRef{File: "partner.example/token"}
		for host, want := range map[string]bool{
			"partner.example":            true,
			"registry.partner.example":   true,
			"a.b.partner.example":        true,
			"Registry.Partner.Example":   true,
			"registry.partner.example.":  true,
			"evilpartner.example":        false,
			"partner.example.evil.test":  false,
			"example":                    false,
			"partner.examples":           false,
			"":                           false,
			"registry-partner.example":   false,
			"registry.partner.example.x": false,
		} {
			if got := ref.BindsHost(host); got != want {
				t.Errorf("%q: %v, want %v", host, got, want)
			}
		}
	})
	t.Run("R-REPO-033 a folder that is an address binds that address only", func(t *testing.T) {
		v4, v6 := SecretRef{File: "10.0.0.5/token"}, SecretRef{File: "2001:db8::1/token"}
		for _, c := range []struct {
			ref  SecretRef
			host string
			want bool
		}{
			{v4, "10.0.0.5", true},
			{v4, "x.10.0.0.5", false},
			{v4, "10.0.0.50", false},
			{v6, "2001:db8::1", true},
			{v6, "[2001:db8::1]", true},
			{v6, "2001:db8::2", false},
		} {
			if got := c.ref.BindsHost(c.host); got != c.want {
				t.Errorf("%s %q: %v, want %v", c.ref.File, c.host, got, c.want)
			}
		}
		if v4.BindsPattern("*.10.0.0.5") {
			t.Error("an address folder binds a pattern")
		}
	})
	t.Run("R-REPO-033 an extra host's pattern is bound only when every host it matches is", func(t *testing.T) {
		ref := SecretRef{File: "partner.example/token"}
		for pattern, want := range map[string]bool{
			"cdn.partner.example":    true,
			"*.partner.example":      true,
			"cdn-?.partner.example":  true,
			"a*.cdn.partner.example": true,
			"*partner.example":       false,
			"*.example":              false,
			"*":                      false,
			"partner.example*":       false,
			"cdn.other.example":      false,
		} {
			if got := ref.BindsPattern(pattern); got != want {
				t.Errorf("%q: %v, want %v", pattern, got, want)
			}
		}
	})
	t.Run("R-REPO-033 a reference is a domain folder and a plain file in it", func(t *testing.T) {
		for file, valid := range map[string]bool{
			"partner.example/token":       true,
			"registry/token":              true,
			"10.0.0.5/token.v2":           true,
			"partner.example/a_b-c.d":     true,
			"token":                       false,
			"partner.example/":            false,
			"/token":                      false,
			"partner.example/a/b":         false,
			"../token":                    false,
			"partner.example/..":          false,
			"partner.example/.hidden":     false,
			"Partner.Example/token":       false,
			"-partner.example/token":      false,
			"partner..example/token":      false,
			".partner.example/token":      false,
			"partner.example./token":      false,
			"010.000.000.005/token":       true, // a host name of digits, not the address 10.0.0.5
			"fe80::1%eth0/token":          false,
			"partner.example/" + "x\x00y": false,
		} {
			if got := (SecretRef{File: file}).Valid() == ""; got != valid {
				t.Errorf("%q: valid %v, want %v", file, got, valid)
			}
		}
		if (SecretRef{File: "token"}).BindsHost("token") {
			t.Error("an invalid reference binds a host")
		}
	})
}
