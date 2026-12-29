package oci

import (
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_OCI_018_ADeclaredRetentionWinsAndIsReadOnly: a retention oci.untagged_manifest_retention declares is the one in force, marked
// declared, and a change through the API answers 409 managed_by_config before the database is asked (the values file rules what it
// declares). No database: the store has none.
func TestR_OCI_018_ADeclaredRetentionWinsAndIsReadOnly(t *testing.T) {
	s := &Store{o: Options{DeclaredUntaggedRetention: 14 * 24 * time.Hour}}
	got, err := s.UntaggedRetention(t.Context())
	if err != nil || got.Days != 14 || !got.Declared || got.Window() != 14*24*time.Hour {
		t.Fatalf("%+v (%v)", got, err)
	}
	_, err = s.SetUntaggedRetention(t.Context(), audit.Actor{}, audit.Source{}, 30)
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != errs.CodeManagedByConfig {
		t.Fatalf("a change of a declared retention: %v", err)
	}
	s = &Store{}
	for _, days := range []int{0, MaxUntaggedRetentionDays + 1} {
		if _, err := s.SetUntaggedRetention(t.Context(), audit.Actor{}, audit.Source{}, days); !errors.As(err, &e) || e.Code != errs.CodeValidation {
			t.Errorf("%d days: %v", days, err)
		}
	}
}

// TestR_OCI_018_AChangedRetentionIsNotTheRuns: a removal goes on only where the window the run chose for the repository still counts, from the
// repository's own value or, without one, from the installation's. Unit, microseconds.
func TestR_OCI_018_AChangedRetentionIsNotTheRuns(t *testing.T) {
	const day = 24 * time.Hour
	for name, c := range map[string]struct {
		stored   []int32
		instance int
		want     bool
	}{
		"the same own value": {[]int32{30}, 90, true}, "its own is longer": {[]int32{60}, 90, false}, "its own is shorter": {[]int32{7}, 90, false},
		"its own was taken back": {[]int32{0}, 90, false}, "the installation's is the same": {[]int32{0}, 30, true},
		"the installation's counts for a value that is none": {[]int32{3651}, 30, true}, "the repository is gone": {nil, 30, false},
	} {
		if got := sameWindow(c.stored, UntaggedRetention{Days: c.instance}, 30*day); got != c.want {
			t.Errorf("%s: %t, want %t", name, got, c.want)
		}
	}
}
