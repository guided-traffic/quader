package ansible

import (
	"context"
	"encoding/hex"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// CopySignatures implements ansible.CopyStore: the signatures of a copied version, in the copy's transaction, after the version row they
// belong to (R-ANS-012). The posted signatures of the source's row are copied with their poster; their attachments in the signature store
// go with the archive's item, which the platform copies. The signatures a remote source's version document names for the archive become
// the target's own, as if posted (Q-ANS-160): a row each, attached with the source upload at the target's archive, from the bytes the
// signature store holds. No byte of an object is read.
func (s localStore) CopySignatures(ctx context.Context, tx meta.Tx, in rows.SignatureCopy) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if _, err := qs.AnsibleCopyVersionSignatures(ctx, q.AnsibleCopyVersionSignaturesParams{
		ToRepo: in.ToRepo, FromRepo: in.FromRepo, Name: in.Name, Version: in.Version,
	}); err != nil {
		return err
	}
	docs, err := qs.AnsibleDocumentSignatures(ctx, q.AnsibleDocumentSignaturesParams{
		RepoID: in.FromRepo, Name: in.Name, Subject: in.SHA256[:], MaxRows: MaxVersionSignatures,
	})
	if err != nil {
		return err
	}
	for _, d := range docs {
		fp, ok := documentFingerprint(d.Raw)
		if !ok {
			continue
		}
		n, err := qs.AnsibleInsertCopiedSignature(ctx, q.AnsibleInsertCopiedSignatureParams{
			RepoID: in.ToRepo, Name: in.Name, Version: in.Version, Fingerprint: fp, Signature: string(d.Raw), PostedBy: in.By,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			continue // the version holds a signature of the key already
		}
		if err := s.attachUpload(ctx, tx, uploadAttachment{
			repoID: in.ToRepo, name: in.Name, itemID: in.ItemID, location: signatureLocation(in.Path, fp), subject: in.SHA256, raw: d.Raw, role: d.Role,
		}); err != nil {
			return err
		}
	}
	return nil
}

// documentFingerprint is the key's fingerprint of a signature a version document names, when the target can hold it as a posted one:
// one armored OpenPGP signature packet that names its issuer's fingerprint (R-SIG-031). Another block (several packets, no fingerprint,
// bytes that are no signature) stays the source's: its check in the source tells what it is.
func documentFingerprint(raw []byte) (string, bool) {
	if len(raw) == 0 || len(raw) > maxPostedSignature || !untrusted.OpenPGPArmored(raw) {
		return "", false
	}
	facts, err := untrusted.OpenPGPSignatureFacts(raw)
	if err != nil || len(facts) != 1 || facts[0].Fingerprint == nil {
		return "", false
	}
	return hex.EncodeToString(facts[0].Fingerprint), true
}

// QueueReindex implements ansible.CopyStore: the repository's narrowed reindex in tx (Q-ANS-159), which generates the documentation of a
// copied version whose source holds none generated from the archive (Q-ANS-157) and reads no archive that has its row and its
// documentation; the request generates it itself within its bound once the copy committed (Q-ANS-166). It coalesces on the key of
// R-REPO-016 with every other reindex.
func (s localStore) QueueReindex(ctx context.Context, tx meta.Tx, repoID int64, name, version, by string) error {
	if s.o.Jobs == nil {
		return errNotBuilt("the reindex queue")
	}
	return s.queueMissing(ctx, tx, repoID, name, version, by)
}
