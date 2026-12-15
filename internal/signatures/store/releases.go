package store

import (
	"context"
	"encoding/hex"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/gate"
)

// The releases of a repository's gate, the reads of a preview and of an impact count, and the list of refused downloads (stage 3,
// package 2: signatures.md R-SIG-070 to R-SIG-073; queries/signature_releases.sql).

// ReleaseWithdrawnEntry is the journal entry of signature.release.withdrawn (R-SIG-076): the repository by id and name and the artifact
// whose release went. The replay withdraws it again by the id; the name is for the record.
type ReleaseWithdrawnEntry struct {
	RepoID     int64  `json:"repoId"`
	Repository string `json:"repository"`
	SHA256     string `json:"sha256"`
}

// GateReleased implements [gate.Store].
func (s *Store) GateReleased(ctx context.Context, repoID int64, subjects [][32]byte) (map[[32]byte]bool, error) {
	out := map[[32]byte]bool{}
	if repoID <= 0 || len(subjects) == 0 {
		return out, nil
	}
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureGateReleased(ctx, q.SignatureGateReleasedParams{RepoID: repoID, Subjects: digestsOf(subjects)})
		if err != nil {
			return err
		}
		clear(out)
		for _, d := range rs {
			if len(d) == 32 {
				out[[32]byte(d)] = true
			}
		}
		return nil
	})
	return out, err
}

// GateItems implements [gate.Store].
func (s *Store) GateItems(ctx context.Context, repoIDs []int64, after gate.ItemCursor, limit int) ([]gate.StoredItem, error) {
	var out []gate.StoredItem
	if len(repoIDs) == 0 || limit <= 0 {
		return out, nil
	}
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureGateItems(ctx, q.SignatureGateItemsParams{
			RepoIds: repoIDs, AfterRepo: after.RepoID, AfterPath: after.Path, MaxRows: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rs {
			if len(r.BlobSha256) == 32 {
				out = append(out, gate.StoredItem{ID: r.ID, RepoID: r.RepoID, Path: r.Path, Blob: [32]byte(r.BlobSha256)})
			}
		}
		return nil
	})
	return out, err
}

// GateImpact implements [gate.Store].
func (s *Store) GateImpact(ctx context.Context, iq gate.ImpactQuery, repoIDs []int64, limit int) ([]gate.Candidate, error) {
	var out []gate.Candidate
	if len(repoIDs) == 0 || limit <= 0 {
		return out, nil
	}
	maxRows := int32(min(limit, 1<<24)) //nolint:gosec // bounded above
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		out = out[:0]
		add := func(repo int64, subject []byte, identity, issuer string) {
			if len(subject) == 32 {
				out = append(out, gate.Candidate{RepoID: repo, Subject: [32]byte(subject), Identity: identity, OIDCIssuer: issuer})
			}
		}
		switch {
		case len(iq.AnchorIDs) > 0:
			rs, err := qs.SignatureImpactByAnchors(ctx, q.SignatureImpactByAnchorsParams{AnchorIds: iq.AnchorIDs, RepoIds: repoIDs, MaxRows: maxRows})
			for _, r := range rs {
				add(r.RepoID, r.SubjectSha256, "", "")
			}
			return err
		case len(iq.KeyIDs) > 0:
			rs, err := qs.SignatureImpactByKeys(ctx, q.SignatureImpactByKeysParams{KeyIds: iq.KeyIDs, RepoIds: repoIDs, MaxRows: maxRows})
			for _, r := range rs {
				add(r.RepoID, r.SubjectSha256, "", "")
			}
			return err
		case iq.Identity:
			rs, err := qs.SignatureImpactByIdentity(ctx, q.SignatureImpactByIdentityParams{RepoIds: repoIDs, MaxRows: maxRows})
			for _, r := range rs {
				add(r.RepoID, r.SubjectSha256, r.Identity, r.OidcIssuer)
			}
			return err
		}
		return nil
	})
	return out, err
}

// Releases answers the releases of the repositories, newest first, at most limit; subjects narrow to those artifacts (none: every one).
func (s *Store) Releases(ctx context.Context, repoIDs []int64, subjects [][32]byte, limit int) ([]signatures.GateRelease, error) {
	var out []signatures.GateRelease
	if len(repoIDs) == 0 || limit <= 0 {
		return out, nil
	}
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureReleases(ctx, q.SignatureReleasesParams{
			RepoIds: repoIDs, Subjects: digestsOf(subjects), MaxRows: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rs {
			out = append(out, signatures.GateRelease{
				RepoID: r.RepoID, Subject: digest(r.SubjectSha256), Reason: r.Reason, RefusedReason: r.RefusedReason,
				ReleasedBy: r.ReleasedBy, ReleasedByName: r.ReleasedByName, ReleasedAt: r.ReleasedAt.Time.UTC(),
			})
		}
		return nil
	})
	return out, err
}

// Release grants a release of one artifact in one repository (R-SIG-070): Conflict already_released when one passes it. The caller has
// decided that the gate does not pass the artifact (409 nothing_to_release is the caller's). It records signature.release.granted, which
// widens and is not journaled.
func (s *Store) Release(ctx context.Context, actor audit.Actor, in signatures.GateReleaseInput) (signatures.GateRelease, error) {
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		n, err := qs.SignatureReleaseInsert(ctx, q.SignatureReleaseInsertParams{
			RepoID: in.RepoID, Subject: in.Subject[:], Reason: in.Reason, RefusedReason: in.RefusedReason, Actor: principalOf(actor),
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.E(errs.Conflict, errs.CodeAlreadyReleased,
				"A release already passes this artifact in this repository; withdraw it first to grant another.")
		}
		return s.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventSignatureReleaseGranted, Actor: actor, Outcome: audit.Success,
			Subject: audit.Subject{Kind: "blob", ID: hex.EncodeToString(in.Subject[:])}, Repository: in.Repository, Project: projectOf(in.Repository),
			Details: details(map[string]string{
				"repository": in.Repository, "sha256": hex.EncodeToString(in.Subject[:]), "refusedReason": in.RefusedReason, "reason": in.Reason,
			}),
		})
	})
	if err != nil {
		return signatures.GateRelease{}, err
	}
	got, err := s.Releases(ctx, []int64{in.RepoID}, [][32]byte{in.Subject}, 1)
	if err != nil || len(got) == 0 {
		return signatures.GateRelease{
			RepoID: in.RepoID, Subject: in.Subject, Reason: in.Reason, RefusedReason: in.RefusedReason,
			ReleasedAt: time.Now().UTC(),
		}, err
	}
	return got[0], nil
}

// Withdraw withdraws a release (R-SIG-070): NotFound when none passes the artifact in the repository. It records
// signature.release.withdrawn with its journal entry (R-SIG-076), so a restore keeps it withdrawn and the Bastions drop the repository's
// answers (R-SIG-075).
func (s *Store) Withdraw(ctx context.Context, actor audit.Actor, repoID int64, repository string, subject [32]byte) error {
	return s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		gone, err := s.withdraw(ctx, qs, tx, actor, signatures.ReleaseRef{RepoID: repoID, Repository: repository, Subject: subject}, nil)
		if err == nil && !gone {
			err = errs.E(errs.NotFound, errs.CodeNotFound, "No release passes this artifact in this repository.")
		}
		return err
	})
}

// withdraw deletes one release in the transaction and records signature.release.withdrawn, with cause naming what withdrew it beside the
// actor (a block, Q-SIG-424); gone is false when no release passed the artifact.
func (s *Store) withdraw(ctx context.Context, qs *q.Queries, tx meta.Tx, actor audit.Actor, ref signatures.ReleaseRef, cause map[string]string) (bool, error) {
	reasons, err := qs.SignatureReleaseDelete(ctx, q.SignatureReleaseDeleteParams{RepoID: ref.RepoID, Subject: ref.Subject[:]})
	if err != nil || len(reasons) == 0 {
		return false, err
	}
	sum := hex.EncodeToString(ref.Subject[:])
	det := map[string]string{"repository": ref.Repository, "sha256": sum, "reason": reasons[0]}
	maps.Copy(det, cause)
	return true, s.o.Audit.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventSignatureReleaseWithdrawn, Actor: actor, Outcome: audit.Success,
		Subject: audit.Subject{Kind: "blob", ID: sum}, Repository: ref.Repository, Project: projectOf(ref.Repository),
		Journal: details(ReleaseWithdrawnEntry{RepoID: ref.RepoID, Repository: ref.Repository, SHA256: sum}),
		Details: details(det),
	})
}

// ReleaseHolders answers the repositories with a release, whose readable ones scope the installation's list (Q-SIG-424).
func (s *Store) ReleaseHolders(ctx context.Context) ([]signatures.Holder, error) {
	var out []signatures.Holder
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureReleaseHolders(ctx)
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rs {
			out = append(out, signatures.Holder{RepoID: r.RepoID, ProjectKey: r.ProjectKey, RepoKey: r.RepoKey, Format: r.Format})
		}
		return nil
	})
	return out, err
}

// ReleasePage answers one page of the installation's releases (Limit+1 rows when more follow, Q-SIG-424).
func (s *Store) ReleasePage(ctx context.Context, rq signatures.ReleasesQuery) ([]signatures.ListedRelease, error) {
	var out []signatures.ListedRelease
	if len(rq.RepoIDs) == 0 || rq.Limit <= 0 {
		return out, nil
	}
	after := ""
	if !rq.AfterAt.IsZero() {
		after = rq.AfterAt.UTC().Format(time.RFC3339Nano)
	}
	pairs := []string{}
	for repo, subjects := range rq.Only {
		for sub := range subjects {
			pairs = append(pairs, strconv.FormatInt(repo, 10)+":"+hex.EncodeToString(sub[:]))
		}
	}
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureReleasePage(ctx, q.SignatureReleasePageParams{
			RepoIds: rq.RepoIDs, RepoID: rq.RepoID, OnlyPairs: rq.Only != nil, Pairs: pairs, AfterAt: after, AfterRepo: rq.AfterRepo,
			AfterSubject: rq.AfterSubject[:], MaxRows: int32(min(rq.Limit, 1<<20)), //nolint:gosec // bounded above
		})
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rs {
			out = append(out, signatures.ListedRelease{
				Holder: signatures.Holder{RepoID: r.RepoID, ProjectKey: r.ProjectKey, RepoKey: r.RepoKey, Format: r.Format},
				Release: signatures.GateRelease{
					RepoID: r.RepoID, Subject: digest(r.SubjectSha256), Reason: r.Reason, RefusedReason: r.RefusedReason,
					ReleasedByName: r.ReleasedByName, ReleasedAt: r.ReleasedAt.Time.UTC(),
				},
			})
		}
		return nil
	})
	return out, err
}

// ReleaseItems answers the item paths of the live stored files that hold each artifact in the repositories, at most 16 per artifact in the
// order of repository and path: what names a release as its pages name the artifact (Q-SIG-424).
func (s *Store) ReleaseItems(ctx context.Context, repoIDs []int64, subjects [][32]byte) (map[int64]map[[32]byte][]string, error) {
	out := map[int64]map[[32]byte][]string{}
	if len(repoIDs) == 0 || len(subjects) == 0 {
		return out, nil
	}
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureReleaseItems(ctx, q.SignatureReleaseItemsParams{Blobs: digestsOf(subjects), RepoIds: repoIDs})
		if err != nil {
			return err
		}
		clear(out)
		for _, r := range rs {
			if len(r.BlobSha256) != 32 {
				continue
			}
			if out[r.RepoID] == nil {
				out[r.RepoID] = map[[32]byte][]string{}
			}
			d := [32]byte(r.BlobSha256)
			out[r.RepoID][d] = append(out[r.RepoID][d], r.Path)
		}
		return nil
	})
	return out, err
}

// RefusalHolders answers the repositories with a refused download, whose readable ones scope the list (R-SIG-073).
func (s *Store) RefusalHolders(ctx context.Context) ([]signatures.Holder, error) {
	var out []signatures.Holder
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureRefusalHolders(ctx)
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rs {
			out = append(out, signatures.Holder{RepoID: r.RepoID, ProjectKey: r.ProjectKey, RepoKey: r.RepoKey, Format: r.Format})
		}
		return nil
	})
	return out, err
}

// Refusals answers one page of refused downloads (Limit+1 rows when more follow).
func (s *Store) Refusals(ctx context.Context, rq signatures.RefusalsQuery) ([]signatures.Refusal, error) {
	var out []signatures.Refusal
	if len(rq.RepoIDs) == 0 {
		return out, nil
	}
	after := ""
	if !rq.AfterAt.IsZero() {
		after = rq.AfterAt.UTC().Format(time.RFC3339Nano)
	}
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureRefusals(ctx, q.SignatureRefusalsParams{
			RepoIds: rq.RepoIDs, RepoID: rq.RepoID, Reason: rq.Reason, AfterAt: after, AfterRepo: rq.AfterRepo,
			AfterSubject: rq.AfterSubject[:], MaxRows: int32(min(rq.Limit, 1<<20)), //nolint:gosec // bounded above
		})
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rs {
			f := signatures.Refusal{
				Holder:  signatures.Holder{RepoID: r.RepoID, ProjectKey: r.ProjectKey, RepoKey: r.RepoKey, Format: r.Format, Path: r.Path},
				Subject: digest(r.SubjectSha256), Reason: r.Reason, FirstAt: r.FirstAt.Time.UTC(), LastAt: r.LastAt.Time.UTC(), Count: r.Count,
			}
			if r.Released {
				f.Release = &signatures.GateRelease{
					RepoID: r.RepoID, Subject: f.Subject, Reason: r.ReleaseReason, ReleasedByName: r.ReleasedByName, ReleasedAt: r.ReleasedAt.Time.UTC(),
				}
			}
			out = append(out, f)
		}
		return nil
	})
	return out, err
}

// projectOf is the project key of a qualified repository name.
func projectOf(repository string) string {
	if project, _, ok := strings.Cut(repository, "/"); ok {
		return project
	}
	return ""
}

// BlobItems answers the live stored files of the repositories with the blob, at most limit, in the order of repository and path: the
// items a release names (R-SIG-070), of which the API judges those the caller reads (Q-SIG-503).
func (s *Store) BlobItems(ctx context.Context, repoIDs []int64, blob [32]byte, limit int) ([]gate.StoredItem, error) {
	var out []gate.StoredItem
	if len(repoIDs) == 0 || limit <= 0 {
		return out, nil
	}
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rs, err := qs.SignatureGateBlobItems(ctx, q.SignatureGateBlobItemsParams{
			Blob: blob[:], RepoIds: repoIDs, MaxRows: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		out = out[:0]
		for _, r := range rs {
			out = append(out, gate.StoredItem{ID: r.ID, RepoID: r.RepoID, Path: r.Path, Blob: blob})
		}
		return err
	})
	return out, err
}
