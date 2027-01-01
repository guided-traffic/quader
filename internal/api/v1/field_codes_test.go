package v1

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_API_009_TheFieldWordsOfTheAPIAreTheCodes: the API's enums of a field error's code, unit and reason and of a refused path's rule list every one the code
// may answer (repository.PathRules; errs.FieldCodes, errs.Units, errs.Reasons, which the census of internal/errs holds to every refusal) in its order and
// no other, so that the screen, whose words are typed over the enums, has words for each (Q-ARCH-1499). Microseconds on the shared
// parse.
func TestR_API_009_TheFieldWordsOfTheAPIAreTheCodes(t *testing.T) {
	var codes, units, reasons, rules []string
	for _, c := range errs.FieldCodes() {
		codes = append(codes, c.String())
	}
	for _, u := range errs.Units() {
		units = append(units, u.String())
	}
	for _, r := range errs.Reasons() {
		reasons = append(reasons, r.String())
	}
	for _, r := range repository.PathRules() {
		rules = append(rules, string(r))
	}
	for name, want := range map[string][]string{"FieldCode": codes, "FieldUnit": units, "FieldReason": reasons, "PathRule": rules} {
		s := specDocument(t).Components.Schemas[name]
		if s == nil {
			t.Fatalf("R-API-009 api/openapi.yaml has no %s", name)
		}
		var got []string
		for _, v := range s.Value.Enum {
			if k, ok := v.(string); ok {
				got = append(got, k)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("R-API-009 the API's %s is %v, the code's is %v", name, got, want)
		}
	}
}
