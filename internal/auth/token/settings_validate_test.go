package token

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_040_ALifetimeOutsideItsBoundsNamesTheBoundsAtItsMember: a lifetime below a minute or above its ceiling is refused with
// its top-level code and, at the member, the bounds a screen says in its own words (R-API-009).
func TestR_AUTH_040_ALifetimeOutsideItsBoundsNamesTheBoundsAtItsMember(t *testing.T) {
	s := &SettingsStore{o: SettingsOptions{Tokens: config.AuthTokens{PAT: config.AuthTokenPAT{DefaultTTL: 24 * time.Hour, MaxTTL: 72 * time.Hour}}}}
	for _, c := range []struct {
		name string
		v    time.Duration
		code string
	}{
		{"below a minute", time.Second, errs.CodeInvalidTTL},
		{"above the ceiling", 73 * time.Hour, errs.CodeExceedsCeiling},
		{"above the longest lifetime", config.MaxTokenLifetime + time.Second, errs.CodeExceedsCeiling},
	} {
		v := c.v
		e, ok := errs.As(s.validate(Settings{}, SettingsPatch{PATMaxTTL: &v}))
		if !ok || e.Code != c.code || len(e.Fields) != 1 {
			t.Fatalf("%s: %+v", c.name, e)
		}
		f := e.Fields[0]
		if f.Pointer != "/tokens/pat/maxTTLSeconds" || f.Code != errs.FieldOutOfRange || f.Unit != errs.UnitSeconds || *f.Min != 60 || *f.Max != 72*3600 {
			t.Errorf("%s: field = %+v", c.name, f)
		}
	}
	if e, ok := errs.As(checkOverlap(RotateRequest{OverlapSeconds: 18446744074})); !ok || len(e.Fields) != 1 || *e.Fields[0].Max != 86400 {
		t.Errorf("an overlap whose product with a second wraps to 0.29 s: %+v", e)
	}
	def := 20 * time.Hour
	maxTTL := 10 * time.Hour
	e, ok := errs.As(s.validate(Settings{PATDefaultTTL: &def, PATMaxTTL: &maxTTL}, SettingsPatch{PATDefaultTTL: &def}))
	if !ok || e.Code != errs.CodeDefaultAboveMaximum || len(e.Fields) != 1 {
		t.Fatalf("a default above the maximum: %+v", e)
	}
	if f := e.Fields[0]; f.Pointer != "/tokens/pat/defaultTTLSeconds" || f.Code != errs.FieldOutOfRange || *f.Max != 10*3600 {
		t.Errorf("a default above the maximum: field = %+v", f)
	}
}
