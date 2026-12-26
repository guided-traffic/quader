package app

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// TestR_VULN_024_VulnerabilityDataFacts: the block of the system information lists every configured source, an empty one
// for a source without a row (the state a restore leaves), and marks stale data.
func TestR_VULN_024_VulnerabilityDataFacts(t *testing.T) {
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	var v config.Vulnerabilities
	v.Enabled, v.Enforcement, v.StaleAfter = true, "enforce", 24*time.Hour
	v.Sources.OSV.Mode, v.Sources.KEV.Mode, v.Sources.EOL.Mode = "online", "repository", "online"
	old, fresh := now.Add(-48*time.Hour), now
	rows := []store.SourceRow{
		{Source: "osv", Ecosystem: "npm", State: "complete", SyncedAt: &old, Failures: 3},
		{Source: "osv", Ecosystem: "Hackage", State: "complete", SyncedAt: &fresh},
	}
	got := vulnFactsFrom(v, rows, now)
	if got.Enforcement != gen.VulnerabilityDataFactsEnforcement("enforce") {
		t.Errorf("enforcement = %q", got.Enforcement)
	}
	by := map[string]vulnFactSource{}
	for _, s := range got.Sources {
		by[string(s.Source)+"/"+s.Ecosystem] = s
	}
	if len(by) != 21 {
		t.Fatalf("sources = %d, want npm, NuGet, Debian, PyPI, Go, Maven, crates.io, Rocky Linux, AlmaLinux, openSUSE, Alpine, Packagist, RubyGems, Pub, CRAN, VSCode, Hex, Hackage, kev, eol, epss: %+v", len(by), got.Sources)
	}
	if s := by["epss/"]; s.Mode != gen.VulnerabilityDataFactsSourcesModeOff {
		t.Errorf("epss (R-VULN-030) = %+v", s)
	}
	if s := by["eol/"]; s.Mode != gen.VulnerabilityDataFactsSourcesModeOnline || s.State != "empty" {
		t.Errorf("eol (R-VULN-056) = %+v", s)
	}
	if s := by["osv/npm"]; !s.Stale || s.State != "complete" || s.Failures != 3 || s.SyncedAt == nil || s.Mode != gen.VulnerabilityDataFactsSourcesModeOnline {
		t.Errorf("npm = %+v", s)
	}
	if s := by["osv/NuGet"]; s.State != "empty" || s.Stale || s.SyncedAt != nil {
		t.Errorf("NuGet without a row = %+v", s)
	}
	if s := by["osv/Hackage"]; s.Mode != gen.VulnerabilityDataFactsSourcesModeOff {
		t.Errorf("a stored ecosystem the configuration does not name has mode %q, want off", s.Mode)
	}
	if s := by["kev/"]; s.Mode != gen.VulnerabilityDataFactsSourcesModeRepository {
		t.Errorf("kev = %+v", s)
	}
	// R-VULN-045: with the image scanning on, its database is a source of the block, read from its repository.
	v.Images.Enabled = true
	found := false
	for _, s := range vulnFactsFrom(v, rows, now).Sources {
		if string(s.Source) == "grype" {
			found = s.Ecosystem == "OCI" && s.Mode == gen.VulnerabilityDataFactsSourcesModeRepository && s.State == "empty"
		}
	}
	if !found {
		t.Error("the image scanning's database is not a source of the block, or not grype/OCI in the mode repository")
	}
	v.Images.Enabled = false
	v.Enabled = false
	for _, s := range vulnFactsFrom(v, rows, now).Sources {
		if s.Mode != gen.VulnerabilityDataFactsSourcesModeOff {
			t.Errorf("scanning disabled, %s/%s has mode %q", s.Source, s.Ecosystem, s.Mode)
		}
	}
}
