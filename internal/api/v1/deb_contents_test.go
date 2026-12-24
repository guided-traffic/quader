package v1

import (
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_DEB_039_TheFilterIsBoundedInCharacters: the filter of a version's contents holds 256 characters however many bytes they take,
// counted after the control characters and the spaces around it are gone, and one more is refused in characters.
func TestR_DEB_039_TheFilterIsBoundedInCharacters(t *testing.T) {
	query := func(q string) (string, error) {
		needle, _, _, err := contentsQuery(gen.GetPackageVersionContentsParams{Q: &q})
		return needle, err
	}
	full := strings.Repeat("ü", contentsMaxQuery)
	if got, err := query(" \x00" + full + " "); err != nil || got != full {
		t.Errorf("256 umlauts: %d bytes, %v", len(got), err)
	}
	_, err := query(full + "ü")
	var e *errs.Error
	if !errors.As(err, &e) || len(e.Fields) != 1 || e.Fields[0].Pointer != "q" || !strings.Contains(e.Fields[0].Detail, "256 characters") {
		t.Errorf("257 umlauts: %v", err)
	}
}
