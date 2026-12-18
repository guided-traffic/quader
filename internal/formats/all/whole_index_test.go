package all_test

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all"
)

// TestR_AUTHZ_045_TheFormatsWhoseClientsNeedAWholeIndex: exactly Debian, RPM and apk say that their clients install nothing without a
// signed index of the whole repository (catalog.Facts.WholeIndex, authorization.md Q-AUTHZ-457), so the policy API warns of a package
// pattern over them; Helm, Conda, Cargo and Ansible filter their documents of many names by name (Q-AUTHZ-456) and are not warned. A
// format added later that sets the fact is a change of this list. Unit, the registered descriptors, milliseconds.
func TestR_AUTHZ_045_TheFormatsWhoseClientsNeedAWholeIndex(t *testing.T) {
	var got []string
	for _, f := range formats.List() {
		if d := f.Descriptor(); d.WholeIndex {
			got = append(got, string(d.ID))
		}
	}
	slices.Sort(got)
	if want := []string{"apk", "deb", "rpm"}; !slices.Equal(got, want) {
		t.Fatalf("formats with a whole index: %v, want %v", got, want)
	}
}
