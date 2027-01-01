package ci

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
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
