package sysstate

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

func TestR_OPS_024_RefusalCarriesTheMessageAndTheRetryHint(t *testing.T) {
	if err := Refusal(Maintenance{Mode: ModeNormal}); err != nil {
		t.Fatalf("normal mode refuses: %v", err)
	}
	err := Refusal(Maintenance{Mode: ModeReadOnly, Message: "Storage migration until 14:00 UTC", RetryAfterSeconds: 120})
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Unavailable || e.Code != errs.CodeUnavailable || e.Detail != "Storage migration until 14:00 UTC" || e.RetryAfter != 2*time.Minute {
		t.Fatalf("%#v", err)
	}
	e, _ = errs.As(Refusal(Maintenance{Mode: ModeReadOnly}))
	if e.Detail != DefaultRefusal || e.RetryAfter != DefaultRetryAfterSeconds*time.Second {
		t.Errorf("defaults: %#v", e)
	}
	var nilStore *Store
	if err := nilStore.RefuseWrite(t.Context()); err != nil {
		t.Errorf("a replica without the settings refuses: %v", err)
	}
}

// TestR_UI_251_TimeFormatValidation holds the installation's default form of a time: the factory default is one of the forms, the forms
// are the UI's in its order, and an unknown form is refused at its pointer before anything is read or written.
func TestR_UI_251_TimeFormatValidation(t *testing.T) {
	if !ValidTimeFormat(FactoryTimeFormat) || FactoryTimeFormat != TimeFormats()[0] {
		t.Fatalf("the factory default %q is not the first form", FactoryTimeFormat)
	}
	if want := "dmy-weekday dmy iso dmy-slash mdy locale"; strings.Join(TimeFormats(), " ") != want {
		t.Errorf("the forms are %v, want %s", TimeFormats(), want)
	}
	for _, bad := range []string{"", "DMY", "yyyy-MM-dd"} {
		if ValidTimeFormat(bad) {
			t.Errorf("%q is valid", bad)
		}
		_, err := (&Store{}).SetTimeFormat(t.Context(), Caller{}, bad)
		var e *errs.Error
		if !errors.As(err, &e) || len(e.Fields) != 1 || e.Fields[0].Pointer != "/timeFormat" {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// TestR_UI_294_TheInstallationsTheme holds the installation's theme: warm until set, the configuration's declaration wins over the
// stored one and refuses a write with 409 managed_by_config, and an unknown theme is refused at its pointer before anything is read.
func TestR_UI_294_TheInstallationsTheme(t *testing.T) {
	if FactoryTheme != "warm" || !ValidTheme(FactoryTheme) || strings.Join(Themes(), " ") != "cold warm" {
		t.Fatalf("factory %q, themes %v", FactoryTheme, Themes())
	}
	if got := (&Store{}).theme("cold"); got != (Theme{Theme: "cold"}) {
		t.Errorf("stored: %+v", got)
	}
	declared := &Store{o: Options{DeclaredTheme: "cold"}}
	if got := declared.theme("warm"); got != (Theme{Theme: "cold", Declared: true}) {
		t.Errorf("declared: %+v", got)
	}
	if _, err := declared.SetTheme(t.Context(), Caller{}, "warm"); err == nil {
		t.Error("a declared theme was written")
	} else if e, ok := errs.As(err); !ok || e.Kind != errs.Conflict || e.Code != errs.CodeManagedByConfig {
		t.Errorf("declared: %v", err)
	}
	for _, bad := range []string{"", "Warm", "dark"} {
		_, err := (&Store{}).SetTheme(t.Context(), Caller{}, bad)
		var e *errs.Error
		if !errors.As(err, &e) || len(e.Fields) != 1 || e.Fields[0].Pointer != "/theme" {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestR_OPS_1080_TheSwitchTheConfigurationDeclares(t *testing.T) {
	undeclared := &Store{}
	if on, declared := undeclared.releaseSwitch(true); !on || declared {
		t.Errorf("undeclared, stored on: %v %v", on, declared)
	}
	if on, declared := undeclared.releaseSwitch(false); on || declared {
		t.Errorf("undeclared, stored off: %v %v", on, declared)
	}
	for value, want := range map[string]bool{"daily": true, "never": false} {
		s := &Store{o: Options{DeclaredReleaseCheck: value}}
		if on, declared := s.releaseSwitch(!want); on != want || !declared {
			t.Errorf("%s: %v %v", value, on, declared)
		}
		_, err := s.SetReleaseCheck(t.Context(), Caller{}, !want)
		if e, ok := errs.As(err); !ok || e.Kind != errs.Conflict || e.Code != errs.CodeManagedByConfig {
			t.Errorf("%s: a declared switch was written: %v", value, err)
		}
	}
}

func TestR_OPS_025_BannerValidation(t *testing.T) {
	long := func(n int) string { return strings.Repeat("é", n) } // counted in characters, not bytes
	for name, tc := range map[string]struct {
		b       Banner
		pointer string
	}{
		"valid":             {Banner{Enabled: true, Severity: SeverityCritical, Title: long(120), Message: long(2000)}, ""},
		"disabled and bare": {Banner{Severity: SeverityInfo}, ""},
		"severity":          {Banner{Enabled: true, Severity: "loud", Message: "x"}, "/severity"},
		"title":             {Banner{Severity: SeverityInfo, Title: long(121)}, "/title"},
		"message":           {Banner{Severity: SeverityInfo, Message: long(2001)}, "/message"},
		"enabled, no text":  {Banner{Enabled: true, Severity: SeverityInfo}, "/message"},
	} {
		err := validateBanner(tc.b)
		if tc.pointer == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		var e *errs.Error
		if !errors.As(err, &e) || len(e.Fields) != 1 || e.Fields[0].Pointer != tc.pointer {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestR_OPS_024_MaintenanceValidation(t *testing.T) {
	ok := Maintenance{Mode: ModeReadOnly, RetryAfterSeconds: 300}
	if err := validateMaintenance(ok); err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]Maintenance{
		"mode":        {Mode: "paused", RetryAfterSeconds: 300},
		"message":     {Mode: ModeReadOnly, RetryAfterSeconds: 300, Message: strings.Repeat("m", 501)},
		"retry low":   {Mode: ModeReadOnly, RetryAfterSeconds: -1},
		"retry above": {Mode: ModeReadOnly, RetryAfterSeconds: MaxRetryAfterSeconds + 1},
	} {
		if err := validateMaintenance(m); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestR_OPS_025_BannerChangesNameTheMembers(t *testing.T) {
	a := Banner{Enabled: true, Severity: SeverityInfo, Title: "t", Message: "m"}
	if got := bannerChanges(a, a); len(got) != 0 || got == nil {
		t.Errorf("no change: %#v", got)
	}
	b := Banner{Enabled: false, Severity: SeverityWarning, Title: "t2", Message: "m2"}
	if got := strings.Join(bannerChanges(a, b), ","); got != "enabled,severity,title,message" {
		t.Errorf("%s", got)
	}
}

func TestR_OPS_024_SameMaintenanceComparesTheInstantNotTheRepresentation(t *testing.T) {
	now := time.Now()
	a := Maintenance{Mode: ModeReadOnly, CacheFill: true, Since: now.UTC(), By: "alice"}
	b := a
	b.Since = now.In(time.FixedZone("x", 3600))
	if !a.same(b) {
		t.Error("the same instant in another zone differs")
	}
	b.CacheFill = false
	if a.same(b) {
		t.Error("cacheFill is ignored")
	}
}
