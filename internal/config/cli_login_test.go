package config

import (
	"testing"
)

// TestR_AUTH_034_ThePollBindingsStartUpChecks: an equivalent range must be a CIDR no wider than /16 (IPv4) or /32 (IPv6), an
// IPv4-mapped one read as its IPv4 prefix, and the prefixes stay in their bounds; the refusal names the entry.
func TestR_AUTH_034_ThePollBindingsStartUpChecks(t *testing.T) {
	load := func(file string) error {
		_, err := Load(Options{File: "/c.yaml", ReadFile: fakeFS(map[string]string{"/c.yaml": file}), Environ: minimalEnv(), Command: CommandAdmin})
		return err
	}
	binding := func(body string) string { return "auth:\n  cli_login:\n    poll_binding:\n" + body }
	mustLoad(t, Options{File: "/c.yaml", ReadFile: fakeFS(map[string]string{"/c.yaml": binding(
		"      equivalent_ranges: [\"198.51.100.0/27\", \"10.0.0.0/16\", \"2001:db8::/32\"]\n")}), Environ: minimalEnv(), Command: CommandAdmin})
	for _, c := range []struct{ body, names string }{
		{"      equivalent_ranges: [\"10.0.0.0/8\"]\n", "10.0.0.0/8"},
		{"      equivalent_ranges: [\"2001:db8::/31\"]\n", "2001:db8::/31"},
		{"      equivalent_ranges: [\"::ffff:10.0.0.0/104\"]\n", "::ffff:10.0.0.0/104"},
		{"      equivalent_ranges: [\"not-a-cidr\"]\n", "not-a-cidr"},
		{"      ipv4_prefix: 15\n", "ipv4_prefix"},
		{"      ipv6_prefix: 129\n", "ipv6_prefix"},
		{"      mode: loose\n", "mode"},
	} {
		containsAll(t, issuesOf(t, load(binding(c.body))), "auth.cli_login.poll_binding", c.names)
	}
}
