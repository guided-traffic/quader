package terraform

import (
	"slices"
	"testing"
)

// TestR_TF_018_ThePresetsListTheHostsOfTheRegistriesAnswers: a preset's remote may fetch from the hosts the registry's own answers name,
// as read on 2026-12-27, from GitHub's archive host for a module and, for OpenTofu's documentation, from its API, and from no other; none
// of them receives the credential of the remote. Unit tier, microseconds.
func TestR_TF_018_ThePresetsListTheHostsOfTheRegistriesAnswers(t *testing.T) {
	want := map[string][]string{
		// download_url, shasums_url and shasums_signature_url of hashicorp/random and of integrations/github.
		PresetTerraformRegistry: {"releases.hashicorp.com", "github.com", codeloadHost},
		// The same three fields of hashicorp/random name github.com alone.
		PresetOpenTofuRegistry: {"api.opentofu.org", "github.com", codeloadHost},
	}
	for _, p := range (Format{}).Descriptor().UpstreamPresets {
		var got []string
		for _, h := range p.ExtraHosts {
			got = append(got, h.Pattern)
			if h.SendCredentials {
				t.Errorf("%s: %s receives the credential", p.ID, h.Pattern)
			}
		}
		if !slices.Equal(got, want[p.ID]) {
			t.Errorf("%s: %v, want %v", p.ID, got, want[p.ID])
		}
	}
}
