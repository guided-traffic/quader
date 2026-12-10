package terraform

import (
	"strings"
	"testing"
)

// TestR_TF_003_TheProviderAddressGrammar holds the provider rows of R-TF-003: a namespace of letters, digits, "-" and "_", a type of
// letters, digits and "-", 1 to 64 each, neither starting or ending with "-" or "_", no "--"; and the stored paths a canonical path of
// a provider names. Microseconds.
func TestR_TF_003_TheProviderAddressGrammar(t *testing.T) {
	long := strings.Repeat("a", 64)
	for _, c := range []struct {
		ns, typ string
		ok      bool
	}{
		{"acme", "inventory", true},
		{"Acme_Corp", "Inventory-2", true},
		{long, long, true},
		{long + "a", "x", false},
		{"acme", long + "a", false},
		{"", "x", false},
		{"_acme", "x", false},
		{"acme-", "x", false},
		{"ac--me", "x", false},
		{"acme", "inv_entory", false},
		{"acme", "-inventory", false},
		{"acme", "inv--entory", false},
		{"acme", "inv.entory", false},
	} {
		if _, ok := ParseProvider(c.ns, c.typ); ok != c.ok {
			t.Errorf("ParseProvider(%q, %q) = %v, want %v", c.ns, c.typ, ok, c.ok)
		}
	}

	const v = "providers/acme/inventory/0.3.0/"
	for path, want := range map[string]ProviderStored{
		"providers/acme/inventory/versions": {Package: "acme/inventory", Document: fileVersions},
		v + "download/linux/amd64":          {Package: "acme/inventory", Version: "0.3.0", Document: fileDownload, OS: "linux", Arch: "amd64"},
		v + "terraform-provider-inventory_0.3.0_linux_amd64.zip": {
			Package: "acme/inventory", Version: "0.3.0", File: "terraform-provider-inventory_0.3.0_linux_amd64.zip", Kind: providerFileZip, OS: "linux", Arch: "amd64",
		},
		v + "terraform-provider-inventory_0.3.0_SHA256SUMS.sig": {
			Package: "acme/inventory", Version: "0.3.0", File: "terraform-provider-inventory_0.3.0_SHA256SUMS.sig", Kind: providerFileSumsSig,
		},
		v + "publisher/terraform-provider-inventory_0.3.0_manifest.json": {
			Package: "acme/inventory", Version: "0.3.0", File: "publisher/terraform-provider-inventory_0.3.0_manifest.json", Kind: providerFileManifest, Publisher: true,
		},
	} {
		if got, ok := ParseProviderPath(path); !ok || got != want {
			t.Errorf("ParseProviderPath(%q) = %+v, %v; want %+v", path, got, ok, want)
		}
	}
	for _, path := range []string{
		"providers/Acme/inventory/versions",
		v + "terraform-provider-Inventory_0.3.0_linux_amd64.zip",
		v + "terraform-provider-inventory_0.3.0_manifest.json",
		v + "publisher/terraform-provider-inventory_0.3.0_linux_amd64.zip",
		v + "terraform-provider-inventory_0.4.0_SHA256SUMS",
		v + "download/linux",
		"providers/acme/inventory/1.0/terraform-provider-inventory_1.0_SHA256SUMS",
	} {
		if got, ok := ParseProviderPath(path); ok {
			t.Errorf("ParseProviderPath(%q) = %+v, want none", path, got)
		}
	}
}
