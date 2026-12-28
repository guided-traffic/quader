package evaluate

import (
	"context"
	"testing"
)

// TestR_VULN_010_OnlyAnEcosystemWithKeysAnswersForAClaim: an ecosystem whose advisories name the stored package is not keyed and reads
// nothing, so a change of a claim queues the advisories of the claimed names as they are; one with keys is keyed, and a transaction it
// cannot read is an error, never an answer without names. Milliseconds, no data.
func TestR_VULN_010_OnlyAnEcosystemWithKeysAnswersForAClaim(t *testing.T) {
	port := NewClaimKeys([]Ecosystem{{Name: "npm", Formats: []string{"npm"}}, {Name: "Debian", Formats: []string{"deb"}, Keys: DebianKeys}})
	for _, eco := range []string{"npm", "unknown"} {
		if names, keyed, err := port.KeyNames(context.Background(), txFake{}, eco, []string{"left-pad"}, nil); keyed || err != nil || names != nil {
			t.Errorf("%s: %v, keyed %t, %v; want not keyed", eco, names, keyed, err)
		}
	}
	if _, keyed, err := port.KeyNames(context.Background(), txFake{}, "Debian", []string{"libc6"}, nil); !keyed || err == nil {
		t.Errorf("Debian without a transaction of the store: keyed %t, %v; want keyed and an error", keyed, err)
	}
}
