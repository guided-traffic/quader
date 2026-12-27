package nuget

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/journal/held"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of package.metadata_changed (R-NUGET-033, Q-NUGET-20170): the unlist, the relist, the deprecation and its clearing of a version
// of a local repository. It acts only on a live version whose bytes the entry names, in the order of the acts, so the listing and the
// deprecation end as the last act on them left them. It decides no number: a version the database does not hold stays unknown, and the
// entries of replayPackage, whose end state no order may change, are not read here.

// maxMessage is the longest deprecation message, in characters (R-NUGET-036).
const maxMessage = 1024

// metadataEntry is the entry of one change: the version with its bytes, what the act did, and the deprecation it set.
type metadataEntry struct {
	packageEntry
	Change      string            `json:"change"`
	Deprecation *rows.Deprecation `json:"deprecation,omitempty"`
}

// metadataJournalEntry is the entry of a change of a live version, with the SHA-512 of its .nupkg.
func metadataJournalEntry(ctx context.Context, qs *q.Queries, repoID int64, lowerID, lowerVersion, change string, d *rows.Deprecation) ([]byte, error) {
	facts, err := qs.NuGetVersionFacts(ctx, q.NuGetVersionFactsParams{RepositoryID: repoID, LowerID: lowerID, LowerVersion: lowerVersion})
	if err != nil {
		return nil, err
	}
	if len(facts) == 0 {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The NuGet row of the version is missing.")
	}
	return json.Marshal(metadataEntry{
		packageEntry: packageEntry{Repository: repoID, ID: lowerID, Version: lowerVersion, SHA512: hex.EncodeToString(facts[0].Sha512)},
		Change:       change, Deprecation: d,
	})
}

// decodeMetadata parses an entry and its digest; the last result says why it is no entry the replay can act on, "" for a usable one.
func decodeMetadata(raw json.RawMessage) (metadataEntry, []byte, string) {
	var e metadataEntry
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, nil, "the entry is not a package entry"
	}
	sum, why := e.check()
	if why != "" {
		return e, nil, why
	}
	switch e.Change {
	case audit.ChangeUnlist, audit.ChangeRelist, audit.ChangeUndeprecate:
	case audit.ChangeDeprecate:
		if !deprecates(e.Deprecation) {
			return e, nil, "the entry holds no deprecation"
		}
	default:
		return e, nil, "the entry names no change"
	}
	return e, sum, ""
}

// deprecates reports whether d is a deprecation the management operation could have stored (R-NUGET-036).
func deprecates(d *rows.Deprecation) bool {
	if d == nil || len(d.Reasons) == 0 || len(d.Reasons) > len(rows.DeprecationReasons()) || utf8.RuneCountInString(d.Message) > maxMessage {
		return false
	}
	for _, r := range d.Reasons {
		if !slices.Contains(rows.DeprecationReasons(), r) {
			return false
		}
	}
	a := d.AlternatePackage
	if a == nil {
		return true
	}
	if id.ValidateUpstream(a.ID) != nil {
		return false
	}
	if a.Range == "*" {
		return true
	}
	_, err := version.ParseRange(a.Range)
	return err == nil
}

// replayMetadata applies one entry. A repeat of what the version is already changes nothing.
func replayMetadata(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	res := journal.Result{ID: o.ID, Event: o.Event}
	e, sum, why := decodeMetadata(o.Entry)
	if why != "" {
		return skipped(res, why), nil
	}
	qs, err := queries(tx)
	if err != nil {
		return res, err
	}
	res.Subject, res.Outcome = e.ID+" "+e.Version, journal.SubjectUnknown
	repos, err := qs.BackupNuGetReplayRepository(ctx, e.Repository)
	if err != nil || len(repos) == 0 {
		return res, err
	}
	res.Subject = repos[0].Ref + " " + res.Subject
	if in, err := held.Event(ctx, qs, o); err != nil || in {
		res.Outcome = journal.AlreadyInEffect // the version is as the acts after this one left it (Q-ARCH-1524)
		return res, err
	}
	pkgs, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: e.Repository, Name: e.ID})
	if err != nil || len(pkgs) == 0 {
		return res, err
	}
	facts, err := qs.NuGetVersionFacts(ctx, q.NuGetVersionFactsParams{RepositoryID: e.Repository, LowerID: e.ID, LowerVersion: e.Version})
	if err != nil || len(facts) == 0 || !bytes.Equal(facts[0].Sha512, sum) {
		return res, err
	}
	changed, err := e.apply(ctx, qs)
	if err != nil {
		return res, err
	}
	if changed == 0 {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	if _, err := qs.BumpPackageRevision(ctx, pkgs[0].ID); err != nil {
		return res, err
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]string{e.Change: e.ID + " " + e.Version})
	return res, err
}

// apply writes the change to the live version, 0 for one that is as the entry says.
func (e metadataEntry) apply(ctx context.Context, qs *q.Queries) (int64, error) {
	found, err := qs.NuGetFindVersion(ctx, q.NuGetFindVersionParams{RepositoryID: e.Repository, LowerID: e.ID, LowerVersion: e.Version})
	if err != nil || len(found) == 0 {
		return 0, err
	}
	switch e.Change {
	case audit.ChangeUnlist, audit.ChangeRelist:
		return qs.NuGetSetListed(ctx, q.NuGetSetListedParams{Listed: e.Change == audit.ChangeRelist, VersionID: found[0].VersionID})
	case audit.ChangeUndeprecate:
		return qs.NuGetSetDeprecation(ctx, q.NuGetSetDeprecationParams{VersionID: found[0].VersionID})
	}
	raw, err := json.Marshal(e.Deprecation)
	if err != nil {
		return 0, err
	}
	return qs.NuGetSetDeprecation(ctx, q.NuGetSetDeprecationParams{Deprecation: string(raw), VersionID: found[0].VersionID})
}
