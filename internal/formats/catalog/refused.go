package catalog

import (
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/qname"
)

// RefusesKey reports whether a repository of the format cannot carry key, and why ([Facts.RefusedKeys], R-REPO-002).
func (f Facts) RefusesKey(key string) (reason string, refused bool) {
	if slices.Contains(f.RefusedKeys, key) {
		return f.RefusedKeysReason, true
	}
	return "", false
}

// checkRefusedKeys applies the registration rules of [Facts.RefusedKeys]: each entry is a repository key, none twice, the keys and
// their reason come together, and no upstream preset's id, the key of a repository of the project upstream (R-REPO-066), is one.
func checkRefusedKeys(f Facts) error {
	if (len(f.RefusedKeys) == 0) != (f.RefusedKeysReason == "") {
		return fmt.Errorf("%q refuses keys without a reason or names a reason without keys (R-REPO-002)", f.ID)
	}
	for i, k := range f.RefusedKeys {
		switch {
		case !qname.ValidKey(k):
			return fmt.Errorf("%q refuses %q, which is no repository key (R-REPO-002)", f.ID, k)
		case slices.Contains(f.RefusedKeys[:i], k):
			return fmt.Errorf("%q refuses the key %q twice", f.ID, k)
		}
	}
	for _, p := range f.UpstreamPresets {
		if slices.Contains(f.RefusedKeys, p.ID) {
			return fmt.Errorf("%q has the upstream preset %q, a key the format refuses (R-REPO-066)", f.ID, p.ID)
		}
	}
	return nil
}
