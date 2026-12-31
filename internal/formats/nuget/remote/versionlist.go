package remote

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// VersionListBounded reads the version list of the flat container, {"versions": [...]}, and returns the version strings as the
// upstream wrote them; normalizing them is the caller's (R-NUGET-003). It is the one reader of an upstream's list: the coding of the
// stored bytes is undone within max bytes, and a list of more than maxEntries versions is refused at the entry after them, before it is
// decoded (R-ARCH-028, Q-NUGET-107).
func VersionListBounded(doc []byte, max int64, maxEntries int, m *workmem.Meter) ([]string, error) {
	const what = `The upstream's version list is not the document {"versions": [...]}`
	plain, err := decode(doc, max, m)
	if err != nil {
		return nil, err
	}
	r, err := newReader(plain, m)
	if err != nil {
		return nil, refused(err, what, invalid)
	}
	var list []string
	found := false
	err = r.object(func(key string) error {
		if !member(key, "versions") {
			return nil
		}
		list, found = []string{}, true
		err := r.list(maxEntries, func() error {
			var s string
			err := r.value(&s)
			list = append(list, s)
			return err
		})
		if _, over := errs.BoundIs(err, errs.BoundUpstreamListEntries); over && untrusted.IsTooLarge(err) {
			return invalid("The upstream's version list has more than "+strconv.Itoa(maxEntries)+" versions; Quader reads at most that many of one ID.",
				errs.WithCause(err))
		}
		return err
	})
	if err == nil {
		err = r.end()
	}
	if err != nil {
		return nil, refused(err, what, invalid)
	}
	if !found {
		return nil, invalid("The upstream's version list has no \"versions\" member.")
	}
	return list, nil
}
