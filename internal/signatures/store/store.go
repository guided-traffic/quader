// Package store is the PostgreSQL store of signatures on artifacts (signatures.md R-SIG-003, R-SIG-004, R-SIG-008, R-SIG-010 to
// R-SIG-021, R-SIG-034, R-SIG-038, R-SIG-039, R-SIG-041): the one door to signature_objects, signatures, signature_attachments,
// artifact_origins, signature_settings, signature_anchors, signature_blocks, signature_trust and signature_trust_roots.
//
//   - The commit hook of the item store and the fill of a remote's document record through it in their own transaction (Record,
//     BlobArrived, RecordOrigin).
//   - The jobs of R-SIG-011, R-SIG-012 and R-SIG-017 read the due rows and write what the read and the check found, the trust rows and
//     the public Sigstore root (job.go, trust.go, roots.go).
//   - The API's operations (v1.SignatureStore) read and write the settings, the anchors, the blocks, the findings and what a reader sees
//     of a subject (settings.go, anchors.go, blocks.go, findings.go, views.go).
//   - quader migrate applies the shipped anchors and the anchors of the Helm values (declared.go).
//
// Every write of an anchor, a block, the switch and a stored public root records its audit event (with its journal entry where it
// narrows trust, Q-SIG-42) in its transaction, raises the anchor epoch, notifies the change area signature_anchors and wakes the trust
// job (R-SIG-012, R-SIG-039); a new title or note and an anchor created switched off are recorded alone. The replay of the journal's entries is journal_replay.go.
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// Options configure [New].
type Options struct {
	// Runner runs the reads that take no transaction of the caller.
	Runner meta.Runner
	// MaxObjectSize is signatures.max_object_size: an object larger is recorded as malformed (limits_exceeded) and read never; 0 is
	// the default (R-SIG-013, Q-SIG-49).
	MaxObjectSize int64
	// MaxPerSubject is signatures.max_per_subject: the signatures one batch records per subject; 0 is the default.
	MaxPerSubject int
	// Wake, when set, wakes the job signature-verify in the transaction of a batch that recorded a candidate (R-SIG-011). The job's
	// package sets it.
	Wake func(ctx context.Context, tx meta.Tx) error
	// WakeTrust, when set, wakes the job signature-trust in the transaction of a write that raised the anchor epoch (R-SIG-012).
	WakeTrust func(ctx context.Context, tx meta.Tx) error
	// WakeTrustReach, when set, queues, in the transaction of a write that lets a project reach further signatures, the run of
	// signature-trust that computes their rows of that project; refuted has it ask again about the signatures a named key refuted too
	// (R-SIG-012).
	WakeTrustReach func(ctx context.Context, tx meta.Tx, project string, refuted bool) error
	// Audit records the events of R-SIG-039; nil records nothing.
	Audit audit.Recorder
	// Changes announces the change area signature_anchors in the transaction of a write (R-SIG-041); nil announces nothing.
	Changes Notifier
	// Blobs reads stored blobs: the original of a signature object a stored file keeps (ObjectBytes) and an npm remote's stored keys
	// document (UpstreamKeys). Nil answers those reads with an error.
	Blobs scheme.Blobs
	// Now is the clock of the checks on save; nil is the wall clock.
	Now func() time.Time
	// Log takes one line per signature Record leaves out; nil logs nothing.
	Log *slog.Logger
}

// Notifier announces a change area in a transaction; *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// Store is the store.
type Store struct{ o Options }

// New creates the store.
func New(o Options) *Store {
	if o.MaxObjectSize <= 0 {
		o.MaxObjectSize = signatures.DefaultMaxObjectSize
	}
	if o.MaxPerSubject <= 0 {
		o.MaxPerSubject = signatures.DefaultMaxPerSubject
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Store{o: o}
}

var errForeignTx = errors.New("signatures: not a PostgreSQL transaction")

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// in runs fn in a transaction of the store's runner.
func (s *Store) in(ctx context.Context, fn func(qs *q.Queries, tx meta.Tx) error) error {
	if s.o.Runner == nil {
		return errors.New("signatures: the store has no runner")
	}
	return s.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return fn(qs, tx)
	})
}

// ---- the commit hook's writes

// Resolve answers what the paths of a repository hold now: a live file or a remote's stored document. A path that holds nothing is
// absent. The hook resolves only paths of the repository of its event (Q-SIG-47).
func (s *Store) Resolve(ctx context.Context, tx meta.Tx, repoID int64, paths []string) (map[string]signatures.Stored, error) {
	out := map[string]signatures.Stored{}
	if len(paths) == 0 {
		return out, nil
	}
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.SignatureStoredPaths(ctx, q.SignatureStoredPathsParams{RepoID: repoID, Paths: paths})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if _, seen := out[r.Path]; seen {
			continue
		}
		out[r.Path] = signatures.Stored{Blob: digest(r.BlobSha256), Size: r.Size, ItemID: r.ItemID}
	}
	return out, nil
}

// Record stores a batch in tx (R-SIG-003, R-SIG-004): the objects and the signatures once (an existing row keeps what it has, but an
// object takes a more specific scheme the batch names, Q-SIG-497), and the attachments of the batch in place of those of the batch's
// sources its carrier and its locations had: an attachment another writer recorded under another source stays (Q-SIG-217). At most
// MaxPerSubject candidates per subject are recorded. An object larger than MaxObjectSize is recorded with a signature that is born
// malformed (limits_exceeded) and not due. A signature that no key decided and that a remote whose upstream keys its check reads attaches
// for the first time is due again (Q-SIG-81550), and so is a Sigstore bundle that a named key refuted and that the repository attaches for
// the first time (Q-SIG-95520).
func (s *Store) Record(ctx context.Context, tx meta.Tx, b signatures.Batch) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	cands := s.bounded(b.RepoID, b.Candidates)
	if err := s.insert(ctx, qs, cands, b.Priority); err != nil {
		return err
	}
	ids, err := s.ids(ctx, qs, cands)
	if err != nil {
		return err
	}
	at := q.SignatureUpsertAttachmentsParams{RepoID: b.RepoID}
	rp := q.SignatureReplaceAttachmentsParams{
		RepoID: b.RepoID, ItemID: b.CarrierItem, Document: b.Document, Sources: append([]string{}, b.Sources...), Locations: []string{},
		Objects: [][]byte{}, Subjects: [][]byte{}, KeepIds: []int64{}, KeepLocations: []string{},
	}
	for i, c := range cands {
		rp.Locations, rp.Objects, rp.Subjects = append(rp.Locations, c.Location), append(rp.Objects, c.Object.SHA256[:]), append(rp.Subjects, c.Subject[:])
		rp.KeepIds, rp.KeepLocations = append(rp.KeepIds, ids[i]), append(rp.KeepLocations, c.Location)
		at.Ids, at.Locations, at.ItemIds = append(at.Ids, ids[i]), append(at.Locations, c.Location), append(at.ItemIds, c.ItemID)
		at.Sources, at.Names = append(at.Sources, c.Source), append(at.Names, c.Name)
	}
	if len(cands) == 0 && (b.Fresh || (b.CarrierItem == 0 && b.Document == "")) {
		return nil // a new item carried nothing before, and the batch makes nothing: nothing to replace
	}
	if len(b.Sources) > 0 {
		if err := qs.SignatureReplaceAttachments(ctx, rp); err != nil {
			return err
		}
	}
	if len(cands) == 0 {
		return nil
	}
	// A checked signature attached in a repository that held none of it may reach a project it did not reach before: while a project's
	// anchor is in force its installation row goes, so that the trust step computes it again with the projects that reach it (R-SIG-008).
	forgot, err := qs.SignatureTrustForgetAttached(ctx, q.SignatureTrustForgetAttachedParams{SignatureIds: at.Ids, RepoID: b.RepoID})
	if err != nil {
		return err
	}
	// A remote whose upstream keys the check reads and that held none of a signature has it checked again where no key decided it
	// (R-SIG-006, Q-SIG-81550).
	if _, err := qs.SignatureRecheckAttached(ctx, q.SignatureRecheckAttachedParams{SignatureIds: at.Ids, RepoID: b.RepoID}); err != nil {
		return err
	}
	// A project that starts to reach a signature a named key refuted may hold the key that made it (R-SIG-012, Q-SIG-95520).
	if _, err := qs.SignatureRecheckMismatchAttached(ctx, q.SignatureRecheckMismatchAttachedParams{SignatureIds: at.Ids, RepoID: b.RepoID}); err != nil {
		return err
	}
	if err := qs.SignatureUpsertAttachments(ctx, at); err != nil {
		return err
	}
	if forgot > 0 && s.o.WakeTrust != nil {
		if err := s.o.WakeTrust(ctx, tx); err != nil {
			return err
		}
	}
	if s.o.Wake != nil {
		return s.o.Wake(ctx, tx)
	}
	return nil
}

// bounded keeps the candidates that can be stored, at most MaxPerSubject per subject, each once. One whose names or places the columns do
// not take is left out with a line in the log: the artifact is stored without it (Q-SIG-68640).
func (s *Store) bounded(repoID int64, in []signatures.Candidate) []signatures.Candidate {
	per := map[[32]byte]int{}
	seen := map[string]bool{}
	out := make([]signatures.Candidate, 0, len(in))
	for _, c := range in {
		if what := unstorable(c); what != "" {
			s.o.Log.Warn("signatures: a signature is not recorded, the database cannot store its "+what, "repository_id", repoID,
				"location", storedtext.Cut(c.Location, 256), "source", c.Source)
			continue
		}
		c.Object.MediaType = storedtext.Cut(c.Object.MediaType, signatures.MaxMediaType) // it describes the object; cut or cleaned, it equals no media type a scheme reads by
		key := fmt.Sprintf("%x|%d|%x|%s|%s|%s", c.Object.SHA256, c.Part, c.Subject, c.SubjectName, c.Publisher, c.Location)
		switch {
		case seen[key], per[c.Subject] >= s.o.MaxPerSubject, c.Object.Size < 1, len(c.Object.Raw) > signatures.MaxRaw,
			(c.Object.Raw == nil) == (c.Object.ItemBlob == [32]byte{}):
			continue
		}
		seen[key] = true
		per[c.Subject]++
		out = append(out, c)
	}
	return out
}

// unstorable names what of a candidate the columns do not take as it stands, "" when they take it all.
func unstorable(c signatures.Candidate) string {
	for _, f := range []struct {
		what, text string
		chars      int
	}{
		{"locator", c.Object.Locator, signatures.MaxLocator},
		{"content locator", c.ContentLocator, signatures.MaxLocator},
		{"subject name", c.SubjectName, signatures.MaxSubjectName},
		{"package name", c.Name, signatures.MaxName},
		{"digest algorithm", c.DigestAlg, signatures.MaxDigestAlg},
	} {
		if !storedtext.Text(f.text) || utf8.RuneCountInString(f.text) > f.chars {
			return f.what
		}
	}
	switch {
	case c.Location == "" || len(c.Location) > signatures.MaxLocation || !storedtext.Text(c.Location):
		return "location"
	case len(c.Publisher) > 0 && !statementHeld(c.Publisher):
		return "publisher statement"
	}
	return ""
}

// statementHeld reports whether the row holds a publisher statement: jsonb takes it, and it holds no number with an exponent, which jsonb
// writes out digit by digit, past the column's bound.
func statementHeld(doc []byte) bool {
	if !storedtext.Storable(doc) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	for {
		tok, err := dec.Token()
		if err != nil {
			return errors.Is(err, io.EOF)
		}
		if n, ok := tok.(json.Number); ok && strings.ContainsAny(n.String(), "eE") {
			return false
		}
	}
}

// insert writes the objects and the signatures of a batch, each once. An object the batch names with a more specific scheme than it
// holds (a known one over unknown, notation-cose over notation-jws) takes it, and its signatures are checked anew: pending and due at
// once at the batch's priority, an arrival counted, their trust rows gone; those the batch names take its role (Q-SIG-497).
func (s *Store) insert(ctx context.Context, qs *q.Queries, cands []signatures.Candidate, priority int) error {
	if len(cands) == 0 {
		return nil
	}
	op := q.SignatureInsertObjectsParams{}
	rp := q.SignatureInsertRowsParams{}
	for _, c := range cands {
		o := c.Object
		scheme := o.Scheme
		if scheme == "" {
			scheme = "unknown"
		}
		op.Sha256s, op.Schemes, op.MediaTypes = append(op.Sha256s, o.SHA256[:]), append(op.Schemes, scheme), append(op.MediaTypes, o.MediaType)
		op.Raws, op.ItemBlobs = append(op.Raws, o.Raw), append(op.ItemBlobs, optional(o.ItemBlob))
		op.Locators, op.Sizes = append(op.Locators, o.Locator), append(op.Sizes, o.Size)
		rp.Objects, rp.Parts = append(rp.Objects, o.SHA256[:]), append(rp.Parts, int16(min(c.Part, 32767))) //nolint:gosec // bounded above
		rp.Subjects, rp.SubjectNames = append(rp.Subjects, c.Subject[:]), append(rp.SubjectNames, c.SubjectName)
		rp.Roles, rp.ContentSha256s = append(rp.Roles, c.Role), append(rp.ContentSha256s, optional(c.ContentBlob))
		rp.ContentLocators, rp.SignedDigests = append(rp.ContentLocators, c.ContentLocator), append(rp.SignedDigests, c.SignedDigest)
		rp.DigestAlgs, rp.TooLarge = append(rp.DigestAlgs, c.DigestAlg), append(rp.TooLarge, o.Size > s.o.MaxObjectSize)
		rp.Priorities = append(rp.Priorities, int16(priority)) //nolint:gosec // 0 to 3
		rp.Publishers = append(rp.Publishers, string(c.Publisher))
	}
	renamed, err := qs.SignatureInsertObjects(ctx, op)
	if err != nil {
		return err
	}
	if len(renamed) > 0 {
		// An object the statement inserted has no signature yet, so the rows reset are the renamed objects'. Their trust rows go in a
		// statement of its own, whose snapshot sees those a check committed while the reset waited for its row.
		ids, err := qs.SignatureRecheckRenamed(ctx, q.SignatureRecheckRenamedParams{Priority: int16(priority), Objects: renamed}) //nolint:gosec // 0 to 3
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if _, err := qs.SignatureTrustDelete(ctx, ids); err != nil {
				return err
			}
		}
	}
	rp.Renamed = renamed
	return qs.SignatureInsertRows(ctx, rp)
}

// ids reads the ids of the signatures of a batch, in its order.
func (s *Store) ids(ctx context.Context, qs *q.Queries, cands []signatures.Candidate) ([]int64, error) {
	if len(cands) == 0 {
		return nil, nil
	}
	p := q.SignatureIDsParams{}
	for _, c := range cands {
		p.Objects, p.Parts = append(p.Objects, c.Object.SHA256[:]), append(p.Parts, int16(min(c.Part, 32767))) //nolint:gosec // bounded
		p.Subjects, p.SubjectNames = append(p.Subjects, c.Subject[:]), append(p.SubjectNames, c.SubjectName)
		p.Publishers = append(p.Publishers, string(c.Publisher))
	}
	rows, err := qs.SignatureIDs(ctx, p)
	if err != nil {
		return nil, err
	}
	if len(rows) != len(cands) {
		return nil, fmt.Errorf("signatures: %d ids for %d signatures", len(rows), len(cands))
	}
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out, nil
}

// Detach removes the attachments at locations of a repository in tx, and reports how many: a signature a client posted through the
// management API and removed again (R-SIG-031). The job removes a signature that has no attachment left (R-SIG-011).
func (s *Store) Detach(ctx context.Context, tx meta.Tx, repoID int64, locations []string) (int64, error) {
	if len(locations) == 0 {
		return 0, nil
	}
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	return qs.SignatureDetach(ctx, q.SignatureDetachParams{RepoID: repoID, Locations: locations})
}

// BlobArrived makes the signatures due that a committed blob lets the job check (R-SIG-011): those that wait for it as their subject,
// and those that could not be checked without it whose object it is (an OCI chart's provenance layer, formats/oci.md R-OCI-060) or is
// one of carriers, the objects the format reads with it (an OCI signature manifest whose layer it is). It reports how many.
func (s *Store) BlobArrived(ctx context.Context, tx meta.Tx, blob [32]byte, carriers [][32]byte) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	objects := make([][]byte, 0, 1+len(carriers))
	objects = append(objects, blob[:])
	for i := range carriers {
		objects = append(objects, carriers[i][:])
	}
	n, err := qs.SignatureBlobArrived(ctx, q.SignatureBlobArrivedParams{Blob: blob[:], Objects: objects})
	if err == nil && n > 0 && s.o.Wake != nil {
		err = s.o.Wake(ctx, tx)
	}
	return n, err
}

// tokenID is the form of a credential's ID the origin keeps; anything else is kept as none.
var tokenID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// RecordOrigin stores the origin of an uploaded item in tx (R-SIG-010), with the claims of a CI job's issuance record as they are now.
func (s *Store) RecordOrigin(ctx context.Context, tx meta.Tx, o signatures.Origin) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	tok := o.TokenID
	if !tokenID.MatchString(tok) {
		tok = ""
	}
	kind := o.PrincipalKind
	if kind == "" {
		kind = "anonymous"
	}
	return qs.SignatureUpsertOrigin(ctx, q.SignatureUpsertOriginParams{
		ItemID: o.ItemID, PrincipalKind: truncate(kind, 32), PrincipalName: truncate(o.PrincipalName, 255), TokenID: tok,
	})
}

// ---- reads

// Origin returns the origin of an item; ok is false for an item no upload recorded one of (a remote's fill).
func (s *Store) Origin(ctx context.Context, itemID int64) (o signatures.StoredOrigin, ok bool, err error) {
	err = s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignatureOrigin(ctx, itemID)
		if err != nil || len(rows) == 0 {
			return err
		}
		r := rows[0]
		o, ok = signatures.StoredOrigin{
			PrincipalKind: r.PrincipalKind, PrincipalName: r.PrincipalName, TokenID: r.TokenID, CI: r.Ci,
			UploadedAt: timeOf(r.UploadedAt.Valid, r.UploadedAt.Time),
		}, true
		return nil
	})
	return o, ok, err
}

// Object returns a signature object; ok is false when there is none.
func (s *Store) Object(ctx context.Context, sha256 [32]byte) (o signatures.Object, ok bool, err error) {
	err = s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignatureObject(ctx, sha256[:])
		if err != nil || len(rows) == 0 {
			return err
		}
		r := rows[0]
		o, ok = signatures.Object{
			SHA256: digest(r.Sha256), Scheme: r.Scheme, MediaType: r.MediaType, Raw: r.Raw, ItemBlob: digest(r.ItemBlob),
			Locator: r.Locator, Size: r.Size, FirstSeenAt: timeOf(r.FirstSeenAt.Valid, r.FirstSeenAt.Time),
		}, true
		return nil
	})
	return o, ok, err
}

// Signature returns one signature; ok is false when there is none.
func (s *Store) Signature(ctx context.Context, id int64) (sig signatures.Signature, ok bool, err error) {
	err = s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignatureByID(ctx, id)
		if err != nil || len(rows) == 0 {
			return err
		}
		sig, ok = signatureOf(q.SignaturesDueRow(rows[0])), true
		return nil
	})
	return sig, ok, err
}

// BySubject returns the signatures of a subject in the whole installation, in id order. What a reader may see of them is the
// attachments in the repositories it reads (R-SIG-004): the caller joins them.
func (s *Store) BySubject(ctx context.Context, subject [32]byte) ([]signatures.Signature, error) {
	var out []signatures.Signature
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignaturesBySubject(ctx, subject[:])
		if err != nil {
			return err
		}
		out = make([]signatures.Signature, len(rows))
		for i, r := range rows {
			out[i] = signatureOf(q.SignaturesDueRow(r))
		}
		return nil
	})
	return out, err
}

// Attachments returns where a signature is attached, by repository and location.
func (s *Store) Attachments(ctx context.Context, signatureID int64) ([]signatures.Attachment, error) {
	var out []signatures.Attachment
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignatureAttachments(ctx, signatureID)
		if err != nil {
			return err
		}
		out = make([]signatures.Attachment, len(rows))
		for i, r := range rows {
			out[i] = signatures.Attachment{
				RepoID: r.RepoID, SignatureID: r.SignatureID, Location: r.Location, ItemID: r.ItemID,
				Source: r.Source, Name: r.Name, CreatedAt: timeOf(r.CreatedAt.Valid, r.CreatedAt.Time),
			}
		}
		return nil
	})
	return out, err
}

// AttachmentsUnder returns the attachments of a repository under a package or image name, with their signatures' subjects.
func (s *Store) AttachmentsUnder(ctx context.Context, repoID int64, name string) ([]signatures.Attachment, error) {
	var out []signatures.Attachment
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignatureAttachmentsUnder(ctx, q.SignatureAttachmentsUnderParams{RepoID: repoID, Name: name})
		if err != nil {
			return err
		}
		out = make([]signatures.Attachment, len(rows))
		for i, r := range rows {
			out[i] = signatures.Attachment{
				RepoID: r.RepoID, SignatureID: r.SignatureID, Location: r.Location, ItemID: r.ItemID,
				Source: r.Source, Name: r.Name, CreatedAt: timeOf(r.CreatedAt.Valid, r.CreatedAt.Time), Subject: digest(r.SubjectSha256),
			}
		}
		return nil
	})
	return out, err
}

// ---- the job's reads and writes

// Due locks and returns at most limit due signatures whose time has come, by priority and time (R-SIG-011); another transaction skips
// them while tx holds them.
func (s *Store) Due(ctx context.Context, tx meta.Tx, limit int) ([]signatures.Signature, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	rows, err := qs.SignaturesDue(ctx, int32(min(limit, 10000))) //nolint:gosec // bounded
	if err != nil {
		return nil, err
	}
	out := make([]signatures.Signature, len(rows))
	for i, r := range rows {
		out[i] = signatureOf(r)
	}
	return out, nil
}

// SetResult writes what the read and the integrity check of a signature under scheme found, with its evidence (Q-SIG-109); the row is
// no longer due. It reports whether it wrote: not when the row's object holds another scheme now, which a batch named while the check
// ran and which left the row due for a check of its own (Q-SIG-497), nor when the row went.
func (s *Store) SetResult(ctx context.Context, tx meta.Tx, id int64, scheme string, r signatures.Result) (bool, error) {
	if !r.State.Valid() || r.State == signatures.StatePending {
		return false, fmt.Errorf("signatures: %q is no result of a check", r.State)
	}
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	keys := r.KeyIDs
	if keys == nil {
		keys = []string{}
	}
	n, err := qs.SignatureSetResult(ctx, q.SignatureSetResultParams{
		ID: id, Scheme: scheme, State: string(r.State), Evidence: r.Evidence, Reason: r.Reason, Role: r.Role, PredicateType: r.PredicateType,
		Signer: r.Signer, KeyIds: keys, SignedDigest: r.SignedDigest, DigestAlg: r.DigestAlg, ClaimedAt: rfc3339(r.ClaimedAt),
		ProvenAt: rfc3339(r.ProvenAt), TimeProof: r.TimeProof,
	})
	return n > 0, err
}

// Refused reports whether err is the database's refusal of a write for its data (postgres.IsDataError): the same write fails the same
// way again, and another row's does not. A run sets such a row aside and goes on (R-SIG-011, Q-SIG-541).
func Refused(err error) bool { return postgres.IsDataError(err) }

// Deferral is what a check that did not end in a result writes (R-SIG-011): Spend attempts and be due again at NotBefore, or wait (Due
// false) in State with Reason, as a signature whose subject is not stored waits for it (pending, subject_missing) and one whose
// attempts ran out is failed. Arrivals is Check.Arrivals of the read the check ran on.
type Deferral struct {
	ID        int64
	Arrivals  int64
	Spend     int
	NotBefore time.Time
	Due       bool
	State     signatures.State
	Reason    string
}

// Defer writes d unless a blob the row waits for committed since the check read it (Q-SIG-494): that arrival changed the row's count
// and left the row due at once, which the deferral would undo. It reports whether it wrote; false also when the row went meanwhile (the
// orphan removal).
func (s *Store) Defer(ctx context.Context, tx meta.Tx, d Deferral) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	n, err := qs.SignatureDefer(ctx, q.SignatureDeferParams{
		ID: d.ID, Arrivals: d.Arrivals, Spend: int32(d.Spend), NotBefore: rfc3339(d.NotBefore), Due: d.Due, State: string(d.State), //nolint:gosec // small
		Reason: d.Reason,
	})
	return n > 0, err
}

// RemoveOrphans removes at most limit signatures without an attachment and then at most limit objects without a signature, and
// reports both counts (R-SIG-003, R-SIG-011).
func (s *Store) RemoveOrphans(ctx context.Context, tx meta.Tx, limit int) (sigs, objects int64, err error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, 0, err
	}
	n := int32(min(limit, 10000)) //nolint:gosec // bounded
	if sigs, err = qs.SignatureRemoveOrphans(ctx, n); err != nil {
		return 0, 0, err
	}
	objects, err = qs.SignatureRemoveOrphanObjects(ctx, n)
	return sigs, objects, err
}

// ---- helpers

func signatureOf(r q.SignaturesDueRow) signatures.Signature {
	return signatures.Signature{
		ID: r.ID, Object: digest(r.ObjectSha256), Part: int(r.Part), Subject: digest(r.SubjectSha256), SubjectName: r.SubjectName,
		Role: r.Role, PredicateType: r.PredicateType, ContentBlob: digest(r.ContentSha256), ContentLocator: r.ContentLocator,
		State: signatures.State(r.State), Reason: r.Reason, Signer: r.Signer, KeyIDs: r.KeyIds, SignedDigest: r.SignedDigest,
		DigestAlg: r.DigestAlg, ClaimedAt: timeOf(r.ClaimedAt.Valid, r.ClaimedAt.Time), ProvenAt: timeOf(r.ProvenAt.Valid, r.ProvenAt.Time), TimeProof: r.TimeProof,
		ReceivedAt: timeOf(r.ReceivedAt.Valid, r.ReceivedAt.Time), CheckedAt: timeOf(r.CheckedAt.Valid, r.CheckedAt.Time), Due: r.Due, Priority: int(r.Priority), Attempts: int(r.Attempts),
		NotBefore: timeOf(r.NotBefore.Valid, r.NotBefore.Time),
	}
}

// publisherOf is a publisher statement as the row's text answers it: nil for none (R-SIG-080).
func publisherOf(text string) []byte {
	if text == "" {
		return nil
	}
	return []byte(text)
}

func digest(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}

// optional is a digest as a nullable column takes it: nil for the zero digest.
func optional(d [32]byte) []byte {
	if d == [32]byte{} {
		return nil
	}
	return d[:]
}

// timeOf reads a nullable time column by its Valid and its Time, so that the driver's type is not named here (R-ARCH-002): the zero
// time for NULL.
func timeOf(valid bool, t time.Time) time.Time {
	if !valid {
		return time.Time{}
	}
	return t.UTC()
}

// rfc3339 renders a time for a text parameter; the zero time is "", which the statements read as NULL.
func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
