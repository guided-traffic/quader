package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestServerTLS(t *testing.T) {
	load := func(file string, env ...string) (*Loaded, error) {
		return Load(Options{File: "/c.yaml", ReadFile: fakeFS(map[string]string{"/c.yaml": file}), Environ: minimalEnv(env...), Command: CommandAdmin})
	}
	pair := "      - cert_file: /tls/tls.crt\n        key_file: /tls/tls.key\n"

	t.Run("R-ARCH-035 without certificates both listeners are plain HTTP", func(t *testing.T) {
		l, err := load("")
		if err != nil {
			t.Fatal(err)
		}
		s := l.Config.Server
		if s.TLS.Enabled() || s.OpsListenerTLS().Enabled() || !s.OpsTLS.Inherit {
			t.Fatalf("defaults: %+v %+v", s.TLS, s.OpsTLS)
		}
		if s.TLS.ClientAuth != ClientAuthNone || s.TLS.MinVersion != "1.2" || s.TLS.ReloadInterval != 10*time.Second {
			t.Errorf("block defaults: %+v", s.TLS)
		}
	})

	t.Run("R-ARCH-035 certificates are a list of pairs, from the file and from the environment", func(t *testing.T) {
		l, err := load("server:\n  tls:\n    certificates:\n" + pair + "      - cert_file: /tls/wild.crt\n        key_file: /tls/wild.key\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := l.Config.Server.TLS.Certificates; len(got) != 2 || got[1].CertFile != "/tls/wild.crt" {
			t.Fatalf("certificates = %+v", got)
		}
		l, err = load("", `QUADER_SERVER_TLS_CERTIFICATES=[{"cert_file":"/e/tls.crt","key_file":"/e/tls.key"}]`, "QUADER_SERVER_TLS_RELOAD_INTERVAL=2s")
		if err != nil {
			t.Fatal(err)
		}
		if got := l.Config.Server.TLS; len(got.Certificates) != 1 || got.Certificates[0].KeyFile != "/e/tls.key" || got.ReloadInterval != 2*time.Second {
			t.Fatalf("from the environment: %+v", got)
		}
	})

	t.Run("R-ARCH-035 an unknown field in a certificate entry is refused", func(t *testing.T) {
		_, err := load("server:\n  tls:\n    certificates:\n      - cert_file: /a\n        key_file: /b\n        cert: /c\n")
		if err == nil || !strings.Contains(err.Error(), "server.tls.certificates") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-ARCH-035 a pair needs both files", func(t *testing.T) {
		_, err := load("server:\n  tls:\n    certificates:\n      - cert_file: /a\n")
		if err == nil || !strings.Contains(err.Error(), "server.tls.certificates entry 0 needs both cert_file and key_file") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-ARCH-035 client_auth other than none needs client_ca_file", func(t *testing.T) {
		_, err := load("server:\n  tls:\n    client_auth: require\n    certificates:\n" + pair)
		if err == nil || !strings.Contains(err.Error(), "server.tls.client_ca_file is required with client_auth require") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-ARCH-035 a client CA without client_auth is refused, not ignored", func(t *testing.T) {
		_, err := load("server:\n  tls:\n    client_ca_file: /ca.crt\n    certificates:\n" + pair)
		if err == nil || !strings.Contains(err.Error(), "server.tls.client_auth is none while client_ca_file is set") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-ARCH-035 client certificates need TLS on the listener", func(t *testing.T) {
		_, err := load("server:\n  tls:\n    client_ca_file: /ca.crt\n    client_auth: require\n")
		if err == nil || !strings.Contains(err.Error(), "server.tls.certificates is empty") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-ARCH-035 client_auth and min_version take only their listed values", func(t *testing.T) {
		_, err := load("server:\n  tls:\n    client_auth: optional\n    min_version: \"1.1\"\n")
		if err == nil || !strings.Contains(err.Error(), "server.tls.client_auth must be one of") || !strings.Contains(err.Error(), "server.tls.min_version must be one of") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-ARCH-035 ops_tls inherit serves server.tls's pairs without client certificates", func(t *testing.T) {
		l, err := load("server:\n  tls:\n    client_ca_file: /ca.crt\n    client_auth: require\n    min_version: \"1.3\"\n    certificates:\n" + pair)
		if err != nil {
			t.Fatal(err)
		}
		ops := l.Config.Server.OpsListenerTLS()
		if !reflect.DeepEqual(ops.Certificates, l.Config.Server.TLS.Certificates) || ops.MinVersion != "1.3" {
			t.Errorf("ops block %+v does not carry the client listener's pairs", ops)
		}
		if ops.ClientAuth != ClientAuthNone || ops.ClientCAFile != "" {
			t.Errorf("ops block inherits client certificates: %+v; probes cannot present one", ops)
		}
	})

	t.Run("R-ARCH-035 ops_tls with inherit false is its own block", func(t *testing.T) {
		l, err := load("server:\n  tls:\n    certificates:\n" + pair + "  ops_tls:\n    inherit: false\n    certificates:\n      - cert_file: /ops/tls.crt\n        key_file: /ops/tls.key\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := l.Config.Server.OpsListenerTLS().Certificates; len(got) != 1 || got[0].CertFile != "/ops/tls.crt" {
			t.Fatalf("ops certificates = %+v", got)
		}
	})

	t.Run("R-ARCH-035 ops_tls keys set while inherit is true are refused, not ignored", func(t *testing.T) {
		_, err := load("server:\n  ops_tls:\n    min_version: \"1.3\"\n")
		if err == nil || !strings.Contains(err.Error(), "server.ops_tls.inherit is true") || !strings.Contains(err.Error(), "min_version") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-ARCH-035 a plaintext ops listener beside a TLS client listener is refused", func(t *testing.T) {
		_, err := load("server:\n  tls:\n    certificates:\n" + pair + "  ops_tls:\n    inherit: false\n")
		if err == nil || !strings.Contains(err.Error(), "server.ops_tls.certificates is empty") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("R-ARCH-020 the TLS defaults in the tags equal the exported constants", func(t *testing.T) {
		for _, path := range []string{"server.tls.min_version", "server.ops_tls.min_version"} {
			if k, _ := MustDescribe().ByPath(path); k.Default != DefaultTLSMinVersion {
				t.Errorf("%s default %q, want %q", path, k.Default, DefaultTLSMinVersion)
			}
		}
		for _, path := range []string{"server.tls.reload_interval", "server.ops_tls.reload_interval"} {
			k, _ := MustDescribe().ByPath(path)
			if d, _ := time.ParseDuration(k.Default); d != DefaultTLSReloadInterval {
				t.Errorf("%s default %q, want %s", path, k.Default, DefaultTLSReloadInterval)
			}
		}
	})

	t.Run("R-ARCH-020 the effective view shows the pairs with their configuration names", func(t *testing.T) {
		l, err := load("server:\n  tls:\n    certificates:\n" + pair)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if err := l.WriteTable(&b); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), `[{"cert_file":"/tls/tls.crt","key_file":"/tls/tls.key"}]`) {
			t.Errorf("table:\n%s", b.String())
		}
	})
}

func TestStructLists(t *testing.T) {
	t.Run("R-ARCH-020 a list element with a nested type is refused by Describe", func(t *testing.T) {
		type elem struct {
			Name  string            `yaml:"name"`
			Inner map[string]string `yaml:"inner"`
		}
		type root struct {
			Items []elem `yaml:"items" default:"[]"`
		}
		if _, errs := Describe(reflect.TypeOf(root{})); len(errs) == 0 || !strings.Contains(errs[0].Error(), "list elements hold") {
			t.Fatalf("errs = %v", errs)
		}
	})
	t.Run("a list element may hold pointers to scalars and lists of strings", func(t *testing.T) { // R-CI-001
		type elem struct {
			Name  string   `yaml:"name"`
			On    *bool    `yaml:"on"`
			Skew  *int     `yaml:"skew"`
			Names []string `yaml:"names"`
		}
		type root struct {
			Items []elem `yaml:"items" default:"[]"`
		}
		if _, errs := Describe(reflect.TypeOf(root{})); len(errs) != 0 {
			t.Fatalf("errs = %v", errs)
		}
	})
}

// TestR_ARCH_035_WhatNarrowsAClientCA: client_dns_names and client_crl_file belong beside a client_ca_file of the same block, on every
// listener's block; each violation names its key. Milliseconds, a few lines of YAML each.
func TestR_ARCH_035_WhatNarrowsAClientCA(t *testing.T) {
	const (
		pair     = "certificates: [{cert_file: /t.crt, key_file: /t.key}]"
		clientCA = pair + ", client_ca_file: /ca.crt, client_auth: require"
		further  = "server:\n  endpoints:\n    clamav:\n      listen: \":8443\"\n      base_url: https://clamav.example.com\n      tls: {" + pair
	)
	load := func(file string) (*Server, error) {
		l, err := Load(Options{File: "/c.yaml", ReadFile: fakeFS(map[string]string{"/c.yaml": file}), Environ: minimalEnv(), Command: CommandAdmin})
		if err != nil {
			return nil, err
		}
		return &l.Config.Server, nil
	}

	s, err := load("server:\n  tls: {" + clientCA + ", client_dns_names: ['*.edge.example'], client_crl_file: /edge.crl}\n  endpoints:\n" +
		"    clamav:\n      listen: \":8443\"\n      base_url: https://clamav.example.com\n      tls: {client_ca_file: /ca.crt, client_dns_names: [scan-1.example], client_crl_file: /ca.crl}\n" +
		"    plain:\n      listen: \":8444\"\n      base_url: https://plain.example.com\n")
	if err != nil {
		t.Fatal(err)
	}
	if s.TLS.ClientCRLFile != "/edge.crl" || !slices.Equal(s.TLS.ClientDNSNames, []string{"*.edge.example"}) {
		t.Errorf("server.tls = %+v", s.TLS)
	}
	if ops := s.OpsListenerTLS(); ops.ClientCRLFile != "" || len(ops.ClientDNSNames) > 0 {
		t.Errorf("the ops listener inherits %+v", ops)
	}
	for _, e := range s.ResolveEndpoints() {
		switch b := e.TLS; e.Name {
		case "clamav":
			if b.ClientCRLFile != "/ca.crl" || !slices.Equal(b.ClientDNSNames, []string{"scan-1.example"}) {
				t.Errorf("clamav = %+v", b)
			}
		case "plain":
			if b.ClientCRLFile != "" || len(b.ClientDNSNames) > 0 {
				t.Errorf("an endpoint without a client CA inherits %+v", b)
			}
		}
	}
	s, err = load("server:\n  ops_tls: {inherit: false, " + clientCA + ", client_dns_names: [prometheus.example], client_crl_file: /ops.crl}\n")
	if err != nil {
		t.Fatal(err)
	}
	if ops := s.OpsListenerTLS(); ops.ClientCRLFile != "/ops.crl" || len(ops.ClientDNSNames) != 1 {
		t.Errorf("the ops listener's own block = %+v", ops)
	}

	many := "[a" + strings.Repeat(", a", MaxClientDNSNames) + "]"
	for name, c := range map[string]struct {
		yaml string
		want []string
	}{
		"no client CA": {
			"server:\n  tls: {" + pair + ", client_dns_names: [a.example], client_crl_file: /ca.crl}\n",
			[]string{"server.tls.client_dns_names is set without client_ca_file", "server.tls.client_crl_file is set without client_ca_file"},
		},
		"a further endpoint without a client CA of its own": {
			further + ", client_dns_names: [a.example], client_crl_file: /ca.crl}\n",
			[]string{"server.endpoints.clamav.tls.client_dns_names is set without", "server.endpoints.clamav.tls.client_crl_file is set without"},
		},
		"what is no host pattern": {
			"server:\n  tls: {" + clientCA + ", client_dns_names: ['CN=web', 'https://a.example']}\n",
			[]string{`server.tls.client_dns_names "CN=web" must be a host name pattern`, `"https://a.example" must be`},
		},
		"too many patterns": {"server:\n  tls: {" + clientCA + ", client_dns_names: " + many + "}\n", []string{"server.tls.client_dns_names has 21 patterns; at most 20"}},
		"the default endpoint": {
			"server:\n  endpoints:\n    default:\n      tls: {client_crl_file: /ca.crl}\n",
			[]string{"server.endpoints.default.tls is not allowed on the default endpoint; it is owned by server.tls"},
		},
		"the default endpoint, names alone": {
			"server:\n  endpoints:\n    default:\n      tls: {client_dns_names: [a.example]}\n",
			[]string{"server.endpoints.default.tls is not allowed on the default endpoint"},
		},
		"an ops block that is ignored": {
			"server:\n  ops_tls: {client_dns_names: [a.example], client_crl_file: /ca.crl}\n",
			[]string{"server.ops_tls.inherit is true", "client_dns_names client_crl_file"},
		},
	} {
		_, err := load(c.yaml)
		for _, want := range c.want {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: err = %v, want %q", name, err, want)
			}
		}
	}
}
