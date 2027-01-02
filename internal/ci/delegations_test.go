package ci

import (
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// R-CI-023 (Q-CI-22090): a delegation names a repository by every ID the exchange takes, at most claims.MaxIDBytes, and the refusal of a
// longer one counts bytes. 3 KB in memory, microseconds.
func TestR_CI_023_ADelegationNamesEveryRepositoryTheExchangeTakes(t *testing.T) {
	s := &MappingService{}
	fields := func(id string) (out []errs.FieldError) {
		for _, f := range s.delegationFields(DelegationInput{
			Delegate: "user:ada", AllowedRepositoryIDs: []string{id}, AllowedRepositories: []string{"web/npm-*"}, AllowedActions: []claims.Action{"read"},
		}) {
			if f.Pointer == "/allowedRepositoryIds/0" {
				out = append(out, f)
			}
		}
		return out
	}
	for name, id := range map[string]string{"ASCII": strings.Repeat("7", claims.MaxIDBytes), "two bytes a character": strings.Repeat("é", claims.MaxIDBytes/2)} {
		if fe := fields(id); len(fe) != 0 {
			t.Errorf("%s: the longest ID is refused: %v", name, fe)
		}
		fe := fields(id + "7")
		if len(fe) != 1 || fe[0].Rule() != errs.FieldOutOfRange.String() || fe[0].Max == nil || *fe[0].Max != claims.MaxIDBytes || fe[0].Unit != errs.UnitBytes {
			t.Errorf("%s: an ID of one byte more: %+v", name, fe)
		}
	}
}

// R-CI-023 (Q-CI-22310): the lists of a delegation are bounded together by what its audit event holds twice, the record before and after a
// change, as JSON writes it and as the scrubber leaves it; lists of the longest IDs of letters and digits pass. At most 2 MB in memory,
// under 0.1 s.
func TestR_CI_023_TheListsOfADelegationFitItsAuditEvent(t *testing.T) {
	ids := func(n, size int, text string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("%03d", i) + strings.Repeat(text, (size-3)/len(text))
		}
		return out
	}
	const full, long = maxDelegationIDs, claims.MaxIDBytes
	for name, tc := range map[string]struct {
		repositories, tenants []string
		refused               bool
	}{
		"both lists full of letters":                     {ids(full, long, "a"), ids(full, maxDelegationTenantID, "a"), false},
		"nearly as many escaped characters as fit":       {ids(84, long, "<"), nil, false},
		"one ID of them more":                            {ids(85, long, "<"), nil, true},
		"both lists full of escaped characters":          {ids(full, long, "<"), ids(full, maxDelegationTenantID, "<"), true},
		"IDs the scrubber of the event writes at length": {ids(full, long, ";sig=#"), nil, true},
	} {
		in := DelegationInput{
			Delegate: "group:" + strings.Repeat("g", 128), AllowedRepositoryIDs: tc.repositories, AllowedTenantIDs: tc.tenants,
			AllowedRepositories: []string{"web/npm-*"}, AllowedActions: []claims.Action{"read"}, Description: strings.Repeat("d", maxDescription),
		}
		fe := (&MappingService{}).delegationFields(in)
		if tc.refused {
			if len(fe) != 1 || fe[0].Pointer != "/allowedRepositoryIds" || fe[0].Detail != "The lists of a delegation are too long together." {
				t.Errorf("%s: %d refusals, want one of the lists together", name, len(fe))
			}
			continue
		}
		if len(fe) != 0 {
			t.Errorf("%s: refused: %v", name, fe)
			continue
		}
		d := Delegation{
			ID: "0198a000-0000-7000-8000-00000000000c", Issuer: strings.Repeat("i", 64), Delegate: in.Delegate, Version: 1 << 62,
			AllowedRepositoryIDs: in.AllowedRepositoryIDs, AllowedTenantIDs: in.AllowedTenantIDs, AllowedRepositories: in.AllowedRepositories,
			AllowedActions: in.AllowedActions, Description: in.Description,
		}
		details := delegationEvent(audit.EventCIDelegationUpdated, audit.Actor{}, &d, &d, 0).Details
		if kept, err := observability.ScrubJSON(details); err != nil || max(len(details), len(kept)) > audit.MaxDocument {
			t.Errorf("%s: an event of %d bytes, %d once scrubbed (%v), want at most %d", name, len(details), len(kept), err, audit.MaxDocument)
		}
	}
}
