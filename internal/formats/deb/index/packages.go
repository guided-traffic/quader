// Package index renders the indexes of a Debian repository: the Packages files of a suite, component and architecture, written as streams
// into their compressed variants, the Release document that lists them, and the retention of the by-hash files of earlier generations
// (R-DEB-011, R-DEB-012). It is pure: it reads no clock, no database and no key, and equal inputs give equal bytes. It is a leaf.
package index

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/deb/version"
)

// Paragraph renders an entry as its index lists it: the normalized paragraph of the file followed by Filename, Size, MD5sum and SHA256
// (R-DEB-011). Whatever the paragraph held of these is dropped (R-DEB-007, R-DEB-034).
func Paragraph(e rows.IndexEntry) ([]byte, error) {
	p, err := control.Parse([]byte(e.Control))
	if err != nil {
		return nil, fmt.Errorf("index: the stored control data of %s %s is not a paragraph: %w", e.Package, e.Version, err)
	}
	b, err := p.Listed(e.Filename, e.Size, e.MD5, e.SHA256).Bytes()
	if err != nil {
		return nil, fmt.Errorf("index: the paragraph of %s %s: %w", e.Package, e.Version, err)
	}
	return b, nil
}

// Sort puts the keys of a suite in the order its indexes list them (R-DEB-011): by component, then by package name, version in dpkg order,
// architecture and path, so equal rows give equal bytes whatever order the database returned them in.
func Sort(keys []rows.IndexKey) {
	slices.SortFunc(keys, func(a, b rows.IndexKey) int {
		return cmp.Or(strings.Compare(a.Component, b.Component), strings.Compare(a.Package, b.Package), version.Compare(a.Version, b.Version),
			strings.Compare(a.Architecture, b.Architecture), strings.Compare(a.Filename, b.Filename))
	})
}

// Listed gives the keys the index of a component and architecture lists, in the order of keys: the files of the architecture and those of
// all, which every architecture lists; binary-all lists them alone.
func Listed(keys []rows.IndexKey, component, arch string) iter.Seq[rows.IndexKey] {
	return func(yield func(rows.IndexKey) bool) {
		for _, k := range keys {
			if k.Component == component && (k.Architecture == arch || k.Architecture == All) && !yield(k) {
				return
			}
		}
	}
}
