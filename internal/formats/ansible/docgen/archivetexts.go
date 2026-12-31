package docgen

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// textsHeld is the most bytes of fragments' sources and literals and of roles' argument specs an ArchiveTextsReader keeps at once.
const textsHeld = 8 << 20

// ArchiveTextsReader is the tap of an archive a remote caches (collection.Tap): it reads the changelog (R-ANS-053), the documentation
// fragments (R-ANS-063) and the argument specs of the roles (R-ANS-052), since a remote's other documentation is the upstream's, which
// carries none of them.
type ArchiveTextsReader struct {
	changelog *ChangelogReader
	gen       *Generator
}

// NewArchiveTextsReader returns an empty reader that keeps at most ChangelogHeld bytes of changelogs and textsHeld of the rest, charged to
// the request ctx carries. The caller calls [ArchiveTextsReader.Release] when it is done.
func NewArchiveTextsReader(ctx context.Context) *ArchiveTextsReader {
	lim := DefaultLimits()
	lim.Held = textsHeld
	g := NewGenerator(ctx, lim)
	return &ArchiveTextsReader{changelog: newChangelogReader(g.room, ChangelogHeld), gen: g}
}

// Wants implements the tap.
func (r *ArchiveTextsReader) Wants(p string, size int64) (int64, bool) {
	if isFragmentSource(p) || isRoleSpecs(p) {
		return r.gen.Wants(p, size)
	}
	return r.changelog.Wants(p, size)
}

// Take implements the tap.
func (r *ArchiveTextsReader) Take(p string, body []byte) {
	if isFragmentSource(p) || isRoleSpecs(p) {
		r.gen.Take(p, body)
		return
	}
	r.changelog.Take(p, body)
}

func isFragmentSource(p string) bool {
	return strings.HasPrefix(p, "plugins/doc_fragments/") && strings.HasSuffix(p, ".py")
}

// isRoleSpecs reports whether p can hold the argument specs of a role the generator lists.
func isRoleSpecs(p string) bool {
	role, _, ok := roleMember(strings.Split(p, "/"))
	return ok && validName(role) && len(role) <= rows.MaxDocNameLength
}

// Texts builds what was read of the collection named collection ("<namespace>.<name>"). The error is the memory guard's refusal alone.
// What it returns stays charged to the request, which holds it until it is stored.
func (r *ArchiveTextsReader) Texts(collection string) (rows.ArchiveTexts, error) {
	defer r.Release()
	changelog, err := r.changelog.Changelog(collection)
	if err != nil {
		return rows.ArchiveTexts{}, err
	}
	texts := rows.ArchiveTexts{Changelog: changelog, Fragments: r.gen.Fragments(), Roles: r.gen.RoleSpecs()}
	if err := r.gen.room.result(textsSize(texts)); err != nil {
		return rows.ArchiveTexts{}, err
	}
	return texts, nil
}

// Release gives back what the reader is charged, as Texts does at its end.
func (r *ArchiveTextsReader) Release() { r.gen.Release() }
