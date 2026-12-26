package docgen

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// fragmentsHeld is the most bytes of fragments' sources and literals an ArchiveTextsReader keeps at once.
const fragmentsHeld = 8 << 20

// ArchiveTextsReader is the tap of an archive a remote caches (collection.Tap): it reads the changelog (R-ANS-053) and the documentation
// fragments (R-ANS-063), since a remote's other documentation is the upstream's, which carries neither.
type ArchiveTextsReader struct {
	changelog *ChangelogReader
	fragments *Generator
}

// NewArchiveTextsReader returns an empty reader that keeps at most ChangelogHeld bytes of changelogs and fragmentsHeld of fragments.
func NewArchiveTextsReader() *ArchiveTextsReader {
	lim := DefaultLimits()
	lim.Held = fragmentsHeld
	return &ArchiveTextsReader{changelog: NewChangelogReader(), fragments: NewGenerator(lim)}
}

// Wants implements the tap.
func (r *ArchiveTextsReader) Wants(p string, size int64) (int64, bool) {
	if isFragmentSource(p) {
		return r.fragments.Wants(p, size)
	}
	return r.changelog.Wants(p, size)
}

// Take implements the tap.
func (r *ArchiveTextsReader) Take(p string, body []byte) {
	if isFragmentSource(p) {
		r.fragments.Take(p, body)
		return
	}
	r.changelog.Take(p, body)
}

func isFragmentSource(p string) bool {
	return strings.HasPrefix(p, "plugins/doc_fragments/") && strings.HasSuffix(p, ".py")
}

// Texts builds what was read of the collection named collection ("<namespace>.<name>").
func (r *ArchiveTextsReader) Texts(collection string) rows.ArchiveTexts {
	return rows.ArchiveTexts{Changelog: r.changelog.Changelog(collection), Fragments: r.fragments.Fragments()}
}
