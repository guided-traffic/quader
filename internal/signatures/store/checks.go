package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// The reads and writes of the job signature-verify (R-SIG-011).

// npmKeysPath is the path of an npm remote's stored keys document (R-SIG-028): another package's endpoint stores it there.
const npmKeysPath = "-/npm/v1/keys"

// vsxKeyPrefix is the path below which a VS Code extension remote stores Open VSX's keys by their ID (formats/vsx.md R-VSX-015): the
// format's path api/-/public-key/<id>.
const vsxKeyPrefix = "api/-/public-key/"

// maxKeysDocument bounds an npm remote's stored keys document as the store reads it.
const maxKeysDocument = 256 << 10

// Check is a due signature with what its check needs (R-SIG-011): the row, its object, and what the blobs table knows of its subject and
// its object.
type Check struct {
	Signature signatures.Signature
	Object    signatures.Object
	// ObjectStored is false when the object has no bytes of its own and no blob has its item blob: a format named it by its digest before
	// it stored it (a manifest a referrers tag lists, a chart's provenance layer, Q-SIG-496). A blob that has a row and whose content is
	// gone is stored.
	ObjectStored bool
	// SubjectStored is false when no blob has the subject's digest: an npm registry signature, whose subject is the digest of its
	// message (Q-SIG-50), or a subject not stored yet.
	SubjectStored    bool
	SubjectSHA512    []byte
	SubjectSize      int64
	SubjectCreatedAt time.Time
	// Arrivals is the count of the committed blobs the row waited for (BlobArrived) as the read found it; the check's deferral hands it
	// back (Deferral.Arrivals, Q-SIG-494).
	Arrivals int64
}

// DueChecks reads at most limit due signatures whose time has come, by priority and then not_before, without those in inFlight, in a
// transaction of its own. Nothing is locked across the check: one job runs at a time (coalesce).
func (s *Store) DueChecks(ctx context.Context, limit int, inFlight []int64) ([]Check, error) {
	if inFlight == nil {
		inFlight = []int64{}
	}
	var out []Check
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		rows, err := qs.SignatureDueRows(ctx, q.SignatureDueRowsParams{InFlight: inFlight, RowLimit: int32(min(max(limit, 1), 10000))}) //nolint:gosec // bounded
		if err != nil {
			return err
		}
		out = make([]Check, 0, len(rows))
		for _, r := range rows {
			out = append(out, Check{
				Signature: signatures.Signature{
					ID: r.ID, Object: digest(r.ObjectSha256), Part: int(r.Part), Subject: digest(r.SubjectSha256), SubjectName: r.SubjectName,
					Role: r.Role, ContentBlob: digest(r.ContentSha256), ContentLocator: r.ContentLocator, State: signatures.State(r.State),
					SignedDigest: r.SignedDigest, DigestAlg: r.DigestAlg, Due: true, Priority: int(r.Priority), Attempts: int(r.Attempts),
					NotBefore: timeOf(r.NotBefore.Valid, r.NotBefore.Time), Publisher: publisherOf(r.Publisher),
				},
				Object: signatures.Object{
					SHA256: digest(r.ObjectSha256), Scheme: r.Scheme, MediaType: r.MediaType, Raw: r.Raw, ItemBlob: digest(r.ItemBlob),
					Locator: r.Locator, Size: r.Size, FirstSeenAt: timeOf(r.FirstSeenAt.Valid, r.FirstSeenAt.Time),
				},
				ObjectStored: r.ObjectStored, SubjectStored: r.SubjectStored, SubjectSHA512: r.SubjectSha512, SubjectSize: r.SubjectSize,
				SubjectCreatedAt: timeOf(r.SubjectCreatedAt.Valid, r.SubjectCreatedAt.Time), Arrivals: r.Arrivals,
			})
		}
		return nil
	})
	return out, err
}

// WriteCheck writes the verdict of a check in tx (R-SIG-005, R-SIG-006, R-SIG-007): the result with its evidence, and the receipt the
// check used when it is earlier than the row's. scheme is the object's scheme the check read. It answers the state the row had before;
// ok is false when the row went meanwhile (the orphan removal) or its object was renamed since the check read it (Q-SIG-497), and
// nothing is written then. The row is locked first, so the write's own statement sees a rename that committed before it.
func (s *Store) WriteCheck(ctx context.Context, tx meta.Tx, id int64, scheme string, r signatures.Result, receivedAt time.Time) (before signatures.State, ok bool, err error) {
	qs, err := queries(tx)
	if err != nil {
		return "", false, err
	}
	states, err := qs.SignatureLockState(ctx, id)
	if err != nil || len(states) == 0 {
		return "", false, err
	}
	if written, err := s.SetResult(ctx, tx, id, scheme, r); err != nil || !written {
		return "", false, err
	}
	if !receivedAt.IsZero() {
		if err := qs.SignatureSetReceived(ctx, q.SignatureSetReceivedParams{ID: id, ReceivedAt: rfc3339(receivedAt)}); err != nil {
			return "", false, err
		}
	}
	return signatures.State(states[0]), true, nil
}

// AddParts makes the rows of parts 1 to parts-1 of the object of a part-0 row, against the same subject and subject name, due at the
// part-0 row's priority, with copies of its attachments (R-SIG-003): the parts a detector could not name. A part there that no key
// decided is due again when a copy is its first attachment in a remote whose upstream keys its check reads (Q-SIG-81550); a checked part
// whose copy is its first attachment in a repository loses its installation row and the trust job is woken while a project's anchor is in
// force, as Record does (R-SIG-008).
// parts is bounded by signatures.max_per_subject. It answers the rows made.
func (s *Store) AddParts(ctx context.Context, tx meta.Tx, id int64, parts int) (int64, error) {
	parts = min(parts, s.o.MaxPerSubject)
	if parts < 2 {
		return 0, nil
	}
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	n, err := qs.SignatureAddParts(ctx, q.SignatureAddPartsParams{ID: id, Parts: int32(parts)}) //nolint:gosec // bounded above
	if err != nil {
		return 0, err
	}
	// A checked part a copy attaches in a repository that held none of it may reach a project it did not reach before (R-SIG-008).
	held, err := qs.SignatureHoldParts(ctx, q.SignatureHoldPartsParams{ID: id, Parts: int32(parts)}) //nolint:gosec // bounded above
	if err != nil {
		return 0, err
	}
	var forgot int64
	if len(held) > 0 {
		if forgot, err = qs.SignatureTrustForgetHeld(ctx, held); err != nil {
			return 0, err
		}
	}
	if _, err := qs.SignatureCopyPartAttachments(ctx, q.SignatureCopyPartAttachmentsParams{ID: id, Parts: int32(parts)}); err != nil { //nolint:gosec // bounded above
		return 0, err
	}
	if forgot > 0 && s.o.WakeTrust != nil {
		if err := s.o.WakeTrust(ctx, tx); err != nil {
			return 0, err
		}
	}
	return n, nil
}

// RecheckVSXKey makes due again, in tx, the no_key signatures of openvsx-ed25519 that a VS Code extension remote attaches to a .vsix
// whose version names the key the remote has just stored (formats/vsx.md R-VSX-015, Q-VSX-70), and wakes the job signature-verify in it
// when it made any due: pure Ed25519 keeps no digest for the trust step, so only a check with the content decides such a signature again.
// It answers how many it made due.
func (s *Store) RecheckVSXKey(ctx context.Context, tx meta.Tx, repoID int64, keyID string) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	return s.recheckVSXKey(ctx, qs, tx, repoID, keyID)
}

// vsxKeyRechecker is the statement recheckVSXKey runs; *q.Queries implements it.
type vsxKeyRechecker interface {
	SignatureRecheckVSXKey(ctx context.Context, arg q.SignatureRecheckVSXKeyParams) (int64, error)
}

func (s *Store) recheckVSXKey(ctx context.Context, qs vsxKeyRechecker, tx meta.Tx, repoID int64, keyID string) (int64, error) {
	n, err := qs.SignatureRecheckVSXKey(ctx, q.SignatureRecheckVSXKeyParams{RepoID: repoID, KeyID: keyID})
	if err != nil {
		return 0, fmt.Errorf("make the signatures of a stored key due: %w", err)
	}
	return n, s.wakeFor(ctx, tx, n)
}

// RecheckUpstreamKeys makes due again, in tx, the signatures a remote attaches that a change of its upstream keys may decide otherwise
// (R-SIG-006, Q-SIG-80720), and wakes the job signature-verify in it when it made any due; emptied says that the change left no key. It
// answers how many it made due.
func (s *Store) RecheckUpstreamKeys(ctx context.Context, tx meta.Tx, repoID int64, emptied bool) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	return s.recheckUpstreamKeys(ctx, qs, tx, repoID, emptied)
}

// upstreamKeysRechecker is the statement recheckUpstreamKeys runs; *q.Queries implements it.
type upstreamKeysRechecker interface {
	SignatureRecheckUpstreamKeys(ctx context.Context, arg q.SignatureRecheckUpstreamKeysParams) (int64, error)
}

func (s *Store) recheckUpstreamKeys(ctx context.Context, qs upstreamKeysRechecker, tx meta.Tx, repoID int64, emptied bool) (int64, error) {
	n, err := qs.SignatureRecheckUpstreamKeys(ctx, q.SignatureRecheckUpstreamKeysParams{RepoID: repoID, Emptied: emptied})
	if err != nil {
		return 0, fmt.Errorf("make the signatures of changed upstream keys due: %w", err)
	}
	return n, s.wakeFor(ctx, tx, n)
}

// RecheckStoredKeys makes due again, in the transaction of the fill that stores the keys a remote's upstream announces, the signatures the
// remote attaches that those keys may decide otherwise (R-SIG-006, Q-SIG-80730), and wakes the job signature-verify in it when it made any
// due. folder holds them to what is attached below it, a provider version's folder of a Terraform remote; "" is the whole remote, as an
// npm registry's keys are. It answers how many it made due.
func (s *Store) RecheckStoredKeys(ctx context.Context, tx meta.Tx, repoID int64, folder string) (int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	n, err := qs.SignatureRecheckStoredKeys(ctx, q.SignatureRecheckStoredKeysParams{RepoID: repoID, Folder: folder})
	if err != nil {
		return 0, fmt.Errorf("make the signatures of stored upstream keys due: %w", err)
	}
	return n, s.wakeFor(ctx, tx, n)
}

// wakeFor wakes the job signature-verify in tx when a statement made n signatures due, and not for none.
func (s *Store) wakeFor(ctx context.Context, tx meta.Tx, n int64) error {
	if n == 0 || s.o.Wake == nil {
		return nil
	}
	return s.o.Wake(ctx, tx)
}

// RecordInvalid records signature.invalid for a signature a check or an anchor's key made invalid (R-SIG-006, R-SIG-039), in tx, with
// actor system:signatures: the object, the subject, the scheme, the role, the reason, the signer and the repositories that hold an
// attachment (at most 100) with their count.
func (s *Store) RecordInvalid(ctx context.Context, tx meta.Tx, id int64) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	r, err := qs.SignatureInvalidDetails(ctx, q.SignatureInvalidDetailsParams{ID: id, MaxRows: maxHolderNames})
	if err != nil {
		return fmt.Errorf("read what signature.invalid names: %w", err)
	}
	det := map[string]any{
		"object": hexOf(r.ObjectSha256), "subject": hexOf(r.SubjectSha256), "scheme": r.Scheme, "role": r.Role, "reason": r.Reason,
		"repositories": r.Repositories, "repositoryCount": r.RepositoryCount,
	}
	if r.Repositories == nil {
		det["repositories"] = []string{}
	}
	if r.SubjectName != "" {
		det["subjectName"] = r.SubjectName
	}
	if len(r.Signer) > 0 && string(r.Signer) != "null" {
		det["signer"] = r.Signer
	}
	return s.o.Audit.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventSignatureInvalid, Actor: SystemActor(), Outcome: audit.Success,
		Subject: audit.Subject{Kind: "signature", ID: idText(id)}, Details: details(det),
	})
}

// UpstreamKeys are the keys the upstreams of the remotes that attach a signature announce, and what they were read from.
type UpstreamKeys struct {
	Keys   scheme.Keys
	Source KeysSource
}

// KeysSource names what the upstream keys of a signature were read from: the remotes that attach it, the key setting of each and the
// stored documents that name keys, by their digests. Two reads of the same have the same one; the zero value is a signature no remote
// with such keys attaches.
type KeysSource [32]byte

func keysSource(rows []q.SignatureUpstreamKeysRow) KeysSource {
	if len(rows) == 0 {
		return KeysSource{}
	}
	sums := make([][]byte, 0, len(rows))
	for _, r := range rows {
		sum := sha256.Sum256(fmt.Appendf(nil, "%d %q %q %x %x %x %q", r.RepoID, r.OpenpgpKeys, r.PemKeys, r.NpmKeysBlob, r.TerraformAnswerBlob,
			r.VsxKeyBlob, r.VsxKeyID))
		sums = append(sums, sum[:])
	}
	slices.SortFunc(sums, bytes.Compare) // the statement orders by the repository alone
	return sha256.Sum256(bytes.Join(sums, nil))
}

// KeysInForce reports, in the transaction that writes a check's verdict and before WriteCheck, whether the upstream keys of the signature
// are still those the check read (source, UpstreamKeys): a verdict is written under the keys in force (R-SIG-006, Q-SIG-80720). It shares
// the settings' locks of the remotes that attach the signature and then the keys of their rows, so a save of their upstream keys, or a
// restore's replay, which takes the row alone, committed before and is read here, or finds the verdict and makes it due again; then it
// locks the signature's row, which a record of a further remote's attachment holds.
func (s *Store) KeysInForce(ctx context.Context, tx meta.Tx, id int64, source KeysSource) (bool, error) {
	qs, err := queries(tx)
	if err != nil {
		return false, err
	}
	remotes, err := qs.SignatureKeyRemotes(ctx, id)
	if err != nil {
		return false, err
	}
	const busy = "The settings of a repository that holds the signature are being changed"
	if err := cluster.LockSettings(ctx, tx, remotes, false, busy); err != nil {
		return false, err
	}
	if _, err := postgres.TakeRows(ctx, postgres.RepositoryWait(busy), func() ([]int64, error) { return qs.SignatureHoldKeyRemotes(ctx, remotes) }); err != nil {
		return false, err
	}
	if _, err := qs.SignatureLockState(ctx, id); err != nil {
		return false, err
	}
	rows, err := upstreamKeyRows(ctx, qs, []int64{id})
	if err != nil {
		return false, err
	}
	return keysSource(rows) == source, nil
}

// upstreamKeyRows reads where the upstream keys of the signatures are.
func upstreamKeyRows(ctx context.Context, qs *q.Queries, signatureIDs []int64) ([]q.SignatureUpstreamKeysRow, error) {
	return qs.SignatureUpstreamKeys(ctx, q.SignatureUpstreamKeysParams{SignatureIds: signatureIDs, KeysPath: npmKeysPath, VsxKeyPrefix: vsxKeyPrefix})
}

// UpstreamKeys answers, per signature, the keys the upstreams of the remote repositories that attach it announce, for the integrity
// check alone (R-SIG-006, Q-SIG-24): a Debian remote's deb.upstreamKeys and an RPM remote's rpm.upstreamKeys, an apk remote's
// apk.upstreamKeys (Q-SIG-515), an npm remote's stored keys document at -/npm/v1/keys converted with shipped.NPMKeys, the OpenPGP
// keys a Terraform remote's stored download answer of the signed version names (Q-SIG-499), and the Ed25519 key a VS Code extension
// remote stored for the version whose .vsix the signature covers, named by Open VSX's ID of it (formats/vsx.md Q-VSX-66), with those of
// its vsx.upstreamKeys, which verify where the upstream served no key (Q-VSX-9660). A
// repository's keys reach only the signatures it attaches. Keys that do not parse are left out; an error of the blob store is an error
// (the check spends an attempt).
func (s *Store) UpstreamKeys(ctx context.Context, signatureIDs []int64) (map[int64]UpstreamKeys, error) {
	out := map[int64]UpstreamKeys{}
	if len(signatureIDs) == 0 {
		return out, nil
	}
	var rows []q.SignatureUpstreamKeysRow
	if err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		rows, err = upstreamKeyRows(ctx, qs, signatureIDs)
		return err
	}); err != nil {
		return nil, err
	}
	from := map[int64][]q.SignatureUpstreamKeysRow{}
	for _, r := range rows {
		from[r.SignatureID] = append(from[r.SignatureID], r)
		k := out[r.SignatureID].Keys
		k.OpenPGP = append(k.OpenPGP, armoredKeys(r.OpenpgpKeys)...)
		if len(r.NpmKeysBlob) == 32 {
			keys, err := s.npmKeys(ctx, digest(r.NpmKeysBlob))
			if err != nil {
				return nil, err
			}
			k.Public = append(k.Public, keys...)
		}
		if len(r.TerraformAnswerBlob) == 32 {
			keys, err := s.terraformKeys(ctx, digest(r.TerraformAnswerBlob))
			if err != nil {
				return nil, err
			}
			k.OpenPGP = append(k.OpenPGP, keys...)
		}
		if len(r.VsxKeyBlob) == 32 {
			keys, err := s.vsxKey(ctx, digest(r.VsxKeyBlob), r.VsxKeyID)
			if err != nil {
				return nil, err
			}
			k.Public = append(k.Public, keys...)
		}
		// After the key a VS Code extension remote stored, which carries the ID the signature is named by.
		k.Public = append(k.Public, pemKeys(r.PemKeys)...)
		out[r.SignatureID] = UpstreamKeys{Keys: k}
	}
	for id, rows := range from {
		out[id] = UpstreamKeys{Keys: out[id].Keys, Source: keysSource(rows)}
	}
	return out, nil
}

// keysDocument reads a remote's stored document that names keys; nil for a document that is gone or above the bound, which names none.
func (s *Store) keysDocument(ctx context.Context, blob [32]byte, what string) ([]byte, error) {
	if s.o.Blobs == nil {
		return nil, nil
	}
	c, err := s.o.Blobs.Content(ctx, blob)
	if errors.Is(err, scheme.ErrBlobMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}
	doc, err := c.Bytes(maxKeysDocument)
	if err != nil {
		return nil, nil //nolint:nilerr // a document above the bound names no key
	}
	return doc, nil
}

// terraformKeys reads a Terraform remote's stored download answer and parses its keys; an answer that is gone names none.
func (s *Store) terraformKeys(ctx context.Context, blob [32]byte) ([]anchors.OpenPGPCertificate, error) {
	doc, err := s.keysDocument(ctx, blob, "a Terraform remote's download answer")
	if err != nil || doc == nil {
		return nil, err
	}
	return terraformAnswerKeys(doc), nil
}

// terraformAnswerKeys parses the armored keys of a download answer's signing_keys.gpg_public_keys; an answer that does not parse and a
// key that does not parse name none.
func terraformAnswerKeys(doc []byte) []anchors.OpenPGPCertificate {
	var answer struct {
		SigningKeys struct {
			GPGPublicKeys []struct {
				ASCIIArmor string `json:"ascii_armor"`
			} `json:"gpg_public_keys"`
		} `json:"signing_keys"`
	}
	if json.Unmarshal(doc, &answer) != nil {
		return nil
	}
	var out []anchors.OpenPGPCertificate
	for _, k := range answer.SigningKeys.GPGPublicKeys {
		if p, err := anchors.Parse(anchors.KindOpenPGP, anchors.Material{OpenPGP: &anchors.OpenPGPMaterial{Keys: k.ASCIIArmor}}); err == nil {
			out = append(out, p.OpenPGP...)
		}
	}
	return out
}

// vsxKey reads a VS Code extension remote's stored key, a PEM SubjectPublicKeyInfo, and names it by Open VSX's ID; a key that is gone or
// does not parse names none.
func (s *Store) vsxKey(ctx context.Context, blob [32]byte, id string) ([]anchors.ParsedKey, error) {
	doc, err := s.keysDocument(ctx, blob, "a VS Code extension remote's key")
	if err != nil || doc == nil {
		return nil, err
	}
	keys := pemKeys(string(doc))
	for i := range keys {
		keys[i].KeyID = id
	}
	return keys, nil
}

// npmKeys reads a stored keys document and parses its keys; a document that is gone or does not parse names none.
func (s *Store) npmKeys(ctx context.Context, blob [32]byte) ([]anchors.ParsedKey, error) {
	doc, err := s.keysDocument(ctx, blob, "an npm remote's keys document")
	if err != nil || doc == nil {
		return nil, err
	}
	m, err := shipped.NPMKeys(doc)
	if err != nil {
		return nil, nil //nolint:nilerr // a document that does not parse names no key
	}
	p, err := anchors.Parse(anchors.KindPublicKey, anchors.Material{PublicKey: m})
	if err != nil {
		return nil, nil //nolint:nilerr // keys that do not parse name no key
	}
	return p.Public, nil
}

// Discovery answers discovery's cursor over items in id order and when its pass started (R-SIG-011).
func (s *Store) Discovery(ctx context.Context) (after int64, passStarted time.Time, err error) {
	err = s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		r, err := qs.SignatureDiscovery(ctx)
		after, passStarted = r.DiscoveryAfter, timeOf(r.DiscoveryPassAt.Valid, r.DiscoveryPassAt.Time)
		return err
	})
	return after, passStarted, err
}

// SetDiscovery advances discovery's cursor; restart begins a new pass from the first item (after is then 0).
func (s *Store) SetDiscovery(ctx context.Context, after int64, restart bool) error {
	return s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		return qs.SignatureSetDiscovery(ctx, q.SignatureSetDiscoveryParams{After: after, Restart: restart})
	})
}

// RetryFailed makes the failed signatures due again at the priority of discovery with their attempts anew, at most once a day for the
// installation (R-SIG-011), and answers how many.
func (s *Store) RetryFailed(ctx context.Context) (int64, error) {
	var n int64
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) (err error) {
		n, err = qs.SignatureRetryFailed(ctx)
		return err
	})
	return n, err
}

// Stats is what the worker's gauges show after a run (R-SIG-039).
type Stats struct {
	// Due are the due rows by priority 0 to 3.
	Due [4]int64
	// OldestPending is the age in seconds of the oldest due row's receipt.
	OldestPending float64
	// Invalid are the invalid signatures with an attachment; Stale the trust rows under an older epoch.
	Invalid int64
	Stale   int64
	// RootFetchedAt is the fetch of the public root the task stored, or the build of the release's snapshot quader migrate recorded;
	// zero when none is stored. RootCheckedAt is the task's last success, a newer root or not (Q-SIG-536); zero before its first.
	RootFetchedAt time.Time
	RootCheckedAt time.Time
}

// Stats reads the gauges' values.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var out Stats
	err := s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		r, err := qs.SignatureStats(ctx)
		if err != nil {
			return err
		}
		out = Stats{
			Due: [4]int64{r.Due0, r.Due1, r.Due2, r.Due3}, OldestPending: r.OldestPending, Invalid: r.Invalid, Stale: r.Stale,
			RootFetchedAt: timeOf(r.RootFetchedAt.Valid, r.RootFetchedAt.Time),
			RootCheckedAt: timeOf(r.RootCheckedAt.Valid, r.RootCheckedAt.Time),
		}
		return nil
	})
	return out, err
}
