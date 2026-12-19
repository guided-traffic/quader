package composer

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

// What a remote records of an archive it stores (R-COMPOSER-014, R-COMPOSER-016): the version with the archive as its lead file, its
// properties, the PHP and the packages its entry requires (R-COMPOSER-026), and the version's row with the upstream's entry as it came
// and the stored archive's digests, so that the screens, the
// cleanup rules and the held entries see a remote's versions as a local's, and its documents state the stored archive's SHA-1. A later
// archive of the same dev version (a branch that moved) joins the version and updates the row. No event is recorded and nothing is
// claimed: no one in Quader published anything.
//
//	archive fill (OnCommit) ─▶ the stored document's entry of the token ─▶ the package, the version, the properties, the facts, the row

// commitFill records an archive a remote stored. The entry is the one the stored document lists, which BeforeArtifact read the shasum
// from; a document that no longer lists the archive (the upstream dropped the version between the two) refuses the fill with 502, and the
// next request reads the document again.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	name, dev, token, typ, ok := parseDistPath(c.Path.Path)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict, "A Composer remote stores the archives its documents name only.")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	doc, found, err := st.StoredDocument(ctx, tx, c.Repo.ID, documentPath(name, dev), MaxDocumentBytes)
	if err != nil {
		return err
	}
	var e remoteEntry
	if found {
		e, found = f.entryIn(doc, name, dev, token, typ)
	}
	if !found {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's document of "+name+" no longer lists the archive "+c.Path.Path+".")
	}
	// The package row lock first, in every hook: no two transactions wait on each other in a circle.
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	var held *formats.VersionRow
	for i := range live {
		if normalizedOf(live[i].Version) == e.normalized {
			held = &live[i]
			break
		}
	}
	raw := e.entry.AppendJSON(nil)
	var id formats.VersionID
	if held != nil {
		id = held.ID
		err = c.Packages.LinkItem(ctx, c.Item, held.ID, held.LeadItem == 0)
		if err == nil {
			// A dev version's later archive brings the entry of the branch's new commit.
			err = c.Packages.SetVersionAttributes(ctx, held.ID, versionAttributes(raw))
		}
	} else {
		id, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
			Version: e.version, DisplayVersion: e.version, LeadItem: &c.Item, Attributes: versionAttributes(raw), CreatedBy: c.Actor,
		})
	}
	if err != nil {
		return err
	}
	if err := st.PutVersionFacts(ctx, tx, int64(id), raw); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, map[string]string{
		"composer.name": name, "composer.version": e.version, "composer.versionNormalized": e.normalized,
	}); err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Name: name, Normalized: e.normalized, Version: e.version, SortKey: semver.Key(e.version),
		Entry: raw, State: rows.StateLive, PublishedAt: publishedOf(e),
	}
	copy(row.SHA1[:], c.Digests.SHA1)
	copy(row.SHA256[:], c.Digests.SHA256)
	return st.PutRemoteVersion(ctx, tx, row)
}

// publishedOf is when the upstream published a version: its entry's time, the zero time when it names none Quader reads (the row then
// takes the time it was stored).
func publishedOf(e remoteEntry) time.Time {
	for _, key := range []string{"time", "published-time"} {
		if s, ok := stringMember(e.entry, key); ok {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t.UTC()
			}
		}
	}
	return time.Time{}
}
