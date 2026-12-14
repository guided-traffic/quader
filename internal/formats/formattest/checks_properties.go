package formattest

import (
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// CheckFileProperties is check 33 (storage.md R-STOR-020, api-and-ui.md Q-UI-2065), for a format that declares the keys that describe
// one file of a version and not the version (Descriptor.FileProperties): each is a key below the format's property namespace, none is
// declared twice, and the catalog entry the properties read names its fileKeys from carries them as declared. The writer of package rows
// refuses a key outside the namespace, so a file key outside it would never be stored and the version's properties would show what it
// describes. A format that declares no file keys is skipped with that reason. In process, no data, microseconds.
const CheckFileProperties Check = 33

// fileProperties is check 33.
func (r *run) fileProperties() {
	keys := r.d.FileProperties
	if len(keys) == 0 {
		r.res.Skipped = "the format declares no file properties (Descriptor.FileProperties): a version's properties are its lead file's"
		return
	}
	prefix := r.d.PropertyPrefix
	for i, k := range keys {
		switch {
		case prefix == "" || !strings.HasPrefix(k, prefix) || k == prefix:
			r.failf("%s: the file property %q is no key below the format's property namespace %q", CheckFileProperties, k, prefix)
		case slices.Contains(keys[:i], k):
			r.failf("%s: the file property %q is declared twice", CheckFileProperties, k)
		}
	}
	if got := formats.CatalogEntry(r.f).FileProperties; !slices.Equal(got, keys) {
		r.failf("%s: the catalog entry carries the file properties %q, the descriptor declares %q", CheckFileProperties, got, keys)
	}
}
