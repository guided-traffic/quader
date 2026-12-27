package composer

import (
	"context"
	"encoding/hex"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a remote records of an archive it stores (R-COMPOSER-014, R-COMPOSER-016): the version with the archive as its lead file, its
// properties, the PHP and the packages its entry requires (R-COMPOSER-026), and the version's row with the upstream's entry as it came,
// the README the fill read (remote_fill.go) and the stored archive's digests, so that the screens, the cleanup rules and the held entries see a remote's versions as a local's, and
// its documents state the stored archive's SHA-1. A later archive of the same dev version (a branch that moved) joins the version and
// updates the row. No event is recorded and nothing is claimed: no one in Quader published anything.
//
//	archive fill (OnCommit) ─▶ the stored document's entry of the version the address names, if it names what the fill was held to
//	                         ─▶ the package, the version, the properties, the facts, the row

// commitFill records an archive a remote stored, with the entry the stored document lists for its address: the entry of the version the
// address names, which the request was decided by, never another version's of the same upstream archive (Q-COMPOSER-55). Another request
// may have refreshed that document since the gate read the shasum (Q-COMPOSER-54): an entry is recorded only where it names what the
// engine held the archive to (namesHeld), and a document that no longer lists the archive, or lists it with another shasum than the one it
// was held to, refuses the fill with 502; nothing is stored, and the next request reads the document again.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	addr, ok := parseDistPath(c.Path.Path)
	if !ok {
		return errs.E(errs.Conflict, errs.CodeConflict, "A Composer remote stores the archives its documents name only.")
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	if c.Reread {
		return rereadFill(ctx, tx, st, c, addr)
	}
	name := addr.name
	doc, found, err := st.StoredDocument(ctx, tx, c.Repo.ID, documentPath(name, addr.dev), MaxDocumentBytes)
	if err != nil {
		return err
	}
	var e remoteEntry
	if found {
		// No charge here (H-4929): the wait for memory would hold the transaction's connection, which a reader that holds memory may need.
		if e, found, err = f.entryIn(workmem.With(ctx, nil), doc, addr); err != nil {
			return err
		}
	}
	switch {
	case !found:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's document of "+name+" no longer lists the archive "+c.Path.Path+".")
	case !namesHeld(c, e):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's document of "+name+" changed the shasum of the archive "+
			c.Path.Path+" after it was checked; it is fetched again.")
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
	fa := filled(c)
	if err := c.Packages.SetProperties(ctx, c.Item, fa.properties(name, e.version, e.normalized)); err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	row := rows.Version{
		RepoID: c.Repo.ID, Name: name, Normalized: e.normalized, Version: e.version, SortKey: semver.Key(e.version),
		Entry: raw, Readme: fa.readme, State: rows.StateLive, PublishedAt: publishedOf(e),
	}
	copy(row.SHA1[:], c.Digests.SHA1)
	copy(row.SHA256[:], c.Digests.SHA256)
	return st.PutRemoteVersion(ctx, tx, row)
}

// namesHeld says that an entry names what the engine held the fill to (CommitEvent.Verified, R-REPO-041, Q-COMPOSER-54): an archive held to
// a SHA-1, the shasum the gate read, takes only an entry with that shasum, never one the upstream rewrote for other bytes after the gate,
// whose requirements may be those bytes'. An archive held to no SHA-1 (an empty shasum, a policy that ignores it) is tied to no entry by
// its bytes and takes its address's, as without a refresh. Nothing the row records says the archive was checked: its digests are the
// stored ones (Q-COMPOSER-21).
func namesHeld(c formats.CommitEvent, e remoteEntry) bool {
	return len(c.Verified.SHA1) == 0 || e.shasum == hex.EncodeToString(c.Verified.SHA1)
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
