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
