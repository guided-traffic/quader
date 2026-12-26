package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
)

// TestR_VULN_009_RPMIsScannedInTheEcosystemOfEachRemotesUpstream (ADR-714, formats/rpm.md R-RPM-027): the registry's RPM names Rocky Linux,
// AlmaLinux and openSUSE, the evaluation matches each with its keys in the remotes of its host, the sync imports each with RPM's adapter, and the
// catalog gives a local RPM repository none.
func TestR_VULN_009_RPMIsScannedInTheEcosystemOfEachRemotesUpstream(t *testing.T) {
	by := map[string]evaluate.Ecosystem{}
	for _, e := range vulnEcosystems() {
		by[e.Name] = e
	}
	for _, c := range []struct {
		name, host string
		keys       evaluate.Keys
	}{
		{"Rocky Linux", "https://dl.rockylinux.org/pub/rocky/", evaluate.RPMKeys},
		{"AlmaLinux", "https://repo.almalinux.org/almalinux/", evaluate.RPMKeys},
		{"openSUSE", "https://downloadcontentcdn.opensuse.org/", evaluate.OpenSUSEKeys},
	} {
		name, host := c.name, c.host
		e, ok := by[name]
		if !ok || len(e.Formats) != 1 || e.Formats[0] != "rpm" || e.Keys != c.keys || e.Repositories == nil {
			t.Fatalf("%s: %+v", name, e)
		}
		if !e.Repositories(repository.Remote, host) || e.Repositories(repository.Local, "") {
			t.Errorf("%s matches the wrong repositories", name)
		}
		if vulnAdapters()[name] == nil {
			t.Errorf("the sync has no adapter of %s", name)
		}
	}
	if e := by["Debian"]; e.Keys != evaluate.DebianKeys || e.Repositories != nil {
		t.Errorf("Debian: %+v", e)
	}
	info, _ := catalog.Default().Lookup("rpm")
	if got := info.EcosystemOf(catalog.Local, ""); got != "" {
		t.Errorf("a local RPM repository is matched in %q", got)
	}
	if got := info.EcosystemOf(catalog.Remote, "https://repo.almalinux.org/almalinux/"); got != "AlmaLinux" {
		t.Errorf("an AlmaLinux remote is matched in %q", got)
	}
	if npm, _ := catalog.Default().Lookup("npm"); npm.EcosystemOf(catalog.Remote, "https://mirror.internal/") != "npm" || npm.EcosystemOf(catalog.Virtual, "") != "" {
		t.Error("a format of one ecosystem matches every repository that stores packages in it")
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
		!e.Repositories(repository.Local, "") || !e.Repositories(repository.Remote, "https://cdn.alpinelinux.org/") ||
		e.Repositories(repository.Remote, "https://downloads.openwrt.org/") || vulnAdapters()["Alpine"] == nil {
		t.Errorf("Alpine: %+v", e)
	}
	if apk, _ := catalog.Default().Lookup("apk"); apk.EcosystemOf(catalog.Remote, "https://downloads.openwrt.org/") != "" ||
		apk.EcosystemOf(catalog.Local, "") != "Alpine" {
		t.Error("an OpenWrt remote is matched, or a local apk repository is not")
	}
}
