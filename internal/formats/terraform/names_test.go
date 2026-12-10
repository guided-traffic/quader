package terraform

import (
	"regexp"
	"strings"
	"testing"
)

// The module grammars of terraform-registry-address v0.5.0 (module_package.go and module.go): the namespace and the name share one
// pattern, the target system another. The table below is held against them, so that a difference from the clients' parser shows here.
var (
	registryModulePart   = regexp.MustCompile(`^[0-9A-Za-z](?:[0-9A-Za-z-_]{0,62}[0-9A-Za-z])?$`)
	registryModuleSystem = regexp.MustCompile(`^[0-9a-z]{1,64}$`)
)

// TestR_TF_003_TheModuleAddressGrammar: every row of R-TF-003's module parts, against the grammars of terraform-registry-address v0.5.0.
func TestR_TF_003_TheModuleAddressGrammar(t *testing.T) {
	long := strings.Repeat("a", 64)
	for _, c := range []struct {
		part string
		ok   bool
	}{
		{"acme", true},
		{"Acme", true},
		{"a", true},
		{"9", true},
		{"terraform-aws-modules", true},
		{"a_b", true},
		{long, true},
		{long + "a", false},
		{"", false},
		{"-acme", false},
		{"acme-", false},
		{"_acme", false},
		{"acme_", false},
		{"ac.me", false},
		{"ac me", false},
		{"äcme", false},
		{"ac/me", false},
		{"ac%2Fme", false},
	} {
		if got := ValidModulePart(c.part); got != c.ok || got != registryModulePart.MatchString(c.part) {
			t.Errorf("ValidModulePart(%q) = %v, want %v (terraform-registry-address: %v)", c.part, got, c.ok, registryModulePart.MatchString(c.part))
		}
	}
	for _, c := range []struct {
		system string
		ok     bool
	}{
		{"aws", true}, {"azurerm", true}, {"k8s", true}, {long, true}, {long + "a", false}, {"", false}, {"AWS", false}, {"a-b", false}, {"a_b", false},
	} {
		if got := ValidSystem(c.system); got != c.ok || got != registryModuleSystem.MatchString(c.system) {
			t.Errorf("ValidSystem(%q) = %v, want %v (terraform-registry-address: %v)", c.system, got, c.ok, registryModuleSystem.MatchString(c.system))
		}
	}
}

// TestR_TF_003_APackageNameIsTheAddressInLowerCase: the namespace and the name fold to lower case, the system does not fold, and a
// pattern folds without a check of the grammar (R-TF-003, R-AUTHZ-005).
func TestR_TF_003_APackageNameIsTheAddressInLowerCase(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"acme/network/aws", "acme/network/aws", true},
		{"Acme/Network/aws", "acme/network/aws", true},
		{"acme/network/AWS", "", false},
		{"acme/network", "acme/network", true},
		{"Acme/Inventory", "acme/inventory", true},
		{"acme/inv_entory", "", false},
		{"acme/inv--entory", "", false},
		{"acme/network/aws/x", "", false},
		{"acme/net.work/aws", "", false},
		{"Acme/*", "acme/*", true},
		{"acme/{network,storage}/aws", "acme/{network,storage}/aws", true},
	} {
		got, ok := names{}.Normalize(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("Normalize(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
		if ok {
			if again, _ := (names{}).Normalize(got); again != got {
				t.Errorf("Normalize is not idempotent on %q: %q", got, again)
			}
		}
	}
}
