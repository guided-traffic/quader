package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
)

// matches reports whether the ecosystem takes a repository whose settings name nothing.
func matches(e evaluate.Ecosystem, class repository.Class, upstreamURL string) bool {
	matched, named := e.Repositories(class, upstreamURL, nil)
	return matched && !named
}

// TestR_VULN_009_RPMIsScannedInTheEcosystemOfEachRepository (ADR-714, formats/rpm.md R-RPM-027): the registry's RPM names Rocky Linux,
// AlmaLinux and openSUSE, the evaluation matches each with its keys in the remotes of its host and in the repositories whose settings name
// it, the sync imports each with RPM's adapter, and the catalog gives a local RPM repository without the setting none.
func TestR_VULN_009_RPMIsScannedInTheEcosystemOfEachRepository(t *testing.T) {
	by := map[string]evaluate.Ecosystem{}
	for _, e := range vulnEcosystems() {
		by[e.Name] = e
	}
	for _, c := range []struct {
		name, host, setting string
		keys                evaluate.Keys
	}{
		{"Rocky Linux", "https://dl.rockylinux.org/pub/rocky/", "rocky", evaluate.RPMKeys},
		{"AlmaLinux", "https://repo.almalinux.org/almalinux/", "alma", evaluate.RPMKeys},
		{"openSUSE", "https://downloadcontentcdn.opensuse.org/", "opensuse", evaluate.OpenSUSEKeys},
	} {
		name, host := c.name, c.host
		e, ok := by[name]
		if !ok || len(e.Formats) != 1 || e.Formats[0] != "rpm" || e.Keys != c.keys || e.Repositories == nil {
			t.Fatalf("%s: %+v", name, e)
		}
		if !matches(e, repository.Remote, host) || matches(e, repository.Local, "") {
			t.Errorf("%s matches the wrong repositories", name)
		}
		document := []byte(`{"rpm":{"distribution":"` + c.setting + `"}}`)
		if matched, named := e.Repositories(repository.Local, "", document); !matched || !named {
			t.Errorf("%s does not match a local repository that names it", name)
		}
		if vulnAdapters()[name] == nil {
			t.Errorf("the sync has no adapter of %s", name)
		}
	}
	// Each is compared in the order of its own records (formats/rpm.md Q-RPM-100050).
	for name, want := range map[string]int{"Rocky Linux": -1, "AlmaLinux": 1, "openSUSE": 1} {
		if got, err := by[name].Adapter.CompareVersions("32:1.0-1.el8", "2:1.0-2.el8"); err != nil || got != want {
			t.Errorf("%s: a one-digit epoch against one of two digits = %d, %v; want %d", name, got, err, want)
		}
	}
	if e := by["Debian"]; e.Keys != evaluate.DebianKeys || e.Repositories != nil {
		t.Errorf("Debian: %+v", e)
	}
	info, _ := catalog.Default().Lookup("rpm")
	if got, _ := info.EcosystemOf(catalog.Local, "", nil); got != "" {
		t.Errorf("a local RPM repository is matched in %q", got)
	}
	if got, _ := info.EcosystemOf(catalog.Remote, "https://repo.almalinux.org/almalinux/", nil); got != "AlmaLinux" {
		t.Errorf("an AlmaLinux remote is matched in %q", got)
	}
	npm, _ := catalog.Default().Lookup("npm")
	setting := []byte(`{"rpm":{"distribution":"rocky"}}`)
	if got, named := npm.EcosystemOf(catalog.Remote, "https://mirror.internal/", setting); got != "npm" || named {
		t.Errorf("a format of one ecosystem matches every repository that stores packages in it and reads no other format's setting: %q, %v", got, named)
	}
	if got, _ := npm.EcosystemOf(catalog.Virtual, "", nil); got != "" {
		t.Errorf("a virtual repository is matched in %q", got)
	}
}

// TestR_VULN_009_ApkIsScannedInAlpineButARemoteOfOpenWrt (formats/alpine.md R-APK-023, Q-APK-65): apk names one ecosystem, Alpine, matched
// with Alpine's keys in every repository but a remote of OpenWrt, and the sync imports it with apk's adapter.
func TestR_VULN_009_ApkIsScannedInAlpineButARemoteOfOpenWrt(t *testing.T) {
	by := map[string]evaluate.Ecosystem{}
	for _, e := range vulnEcosystems() {
		by[e.Name] = e
	}
	if e := by["Alpine"]; len(e.Formats) != 1 || e.Formats[0] != "apk" || e.Keys != evaluate.AlpineKeys || e.Repositories == nil ||
		!matches(e, repository.Local, "") || !matches(e, repository.Remote, "https://cdn.alpinelinux.org/") ||
		matches(e, repository.Remote, "https://downloads.openwrt.org/") || vulnAdapters()["Alpine"] == nil {
		t.Errorf("Alpine: %+v", e)
	}
	apk, _ := catalog.Default().Lookup("apk")
	openwrt, _ := apk.EcosystemOf(catalog.Remote, "https://downloads.openwrt.org/", nil)
	if local, _ := apk.EcosystemOf(catalog.Local, "", nil); openwrt != "" || local != "Alpine" {
		t.Error("an OpenWrt remote is matched, or a local apk repository is not")
	}
}
