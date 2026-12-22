package errs

import "testing"

// kindStatus is the one status of each code that names a kind of refusal (Q-ARCH-1518, Q-ARCH-1519).
var kindStatus = map[string]int{
	CodeInvalid:       400,
	CodeValidation:    422,
	CodeNotApplicable: 422,
	CodeInternal:      500,
	CodeUnavailable:   503,
}

// TestR_API_009_ARefusalHasTheStatusOfItsKind: every site that sends one of the codes of kindStatus sends it at that status, and
// validation_failed names what it refuses (WithFields), so that a client branches on the code alone and a screen shows the refusal at
// its field. A site whose status the walk cannot read (options handed on, Answering) is refused as one of another status is, and no
// site is excepted. A code a site computes is not followed (H-4699). Microseconds after the walk of the source.
func TestR_API_009_ARefusalHasTheStatusOfItsKind(t *testing.T) {
	src := readSource(t)
	sites := map[string]int{}
	for _, s := range src.sent {
		want, held := kindStatus[s.code]
		if !held {
			continue
		}
		sites[s.code]++
		switch {
		case s.status == 0:
			t.Errorf("R-API-009 %s sends %q at a status the walk cannot read: name the kind and the options at the site", s.at, s.code)
		case s.status != want:
			t.Errorf("R-API-009 %s sends %d %q, whose one status is %d", s.at, s.status, s.code, want)
		case s.code == CodeValidation && !s.fields:
			t.Errorf("R-API-009 %s sends %q without the entry that names the member, the parameter or the header refused: use RefusedField or WithFields", s.at, s.code)
		}
	}
	for code := range kindStatus {
		if sites[code] < 20 {
			t.Errorf("R-API-009 the walk found %d sites of %q: is it reading the code?", sites[code], code)
		}
	}
}
