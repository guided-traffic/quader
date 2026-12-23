package listing

import (
	"context"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
)

// Lister implements [backup.Lister] over a target. It writes nothing (R-BAK-018).
type Lister struct {
	Store  target.Store
	Layout format.Layout
	// Trusted are the keys of backup.signing.trusted_keys (R-BAK-034).
	Trusted *format.TrustedKeys
}

var _ backup.Lister = (*Lister)(nil)

// List returns the complete backups and the ones refused by their signature, newest first, and with opts.All the incomplete
// directories as well. A refused backup is always listed: somebody but Quader wrote it, or the key it was signed with is not trusted.
func (l *Lister) List(ctx context.Context, opts backup.ListOptions) ([]backup.Listing, error) {
	all, err := Manifests{Store: l.Store, Layout: l.Layout, Trusted: l.Trusted}.Scan(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]backup.Listing, 0, len(all))
	for _, b := range all {
		switch {
		case b.Complete():
			d := Describe(b.Manifest)
			d.Signature, d.SignatureKeyID = b.Authenticity.State, b.Authenticity.KeyID
			out = append(out, d)
		case b.Refused != nil:
			out = append(out, backup.Listing{
				BackupID: b.ID, Signature: b.Authenticity.State, SignatureKeyID: b.Authenticity.KeyID, Refused: b.Refused.Error(),
			})
		case opts.All:
			out = append(out, backup.Listing{BackupID: b.ID})
		}
	}
	return out, nil
}

// Describe turns a manifest into the line of `quader backup list`.
func Describe(m *format.Manifest) backup.Listing {
	opts, enc := m.Options, m.Encryption
	return backup.Listing{
		BackupID:      m.BackupID,
		Complete:      true,
		SnapshotAt:    m.SnapshotAt,
		QuaderVersion: m.Quader.Version,
		SchemaStep:    m.Schema.Step,
		DatabaseBytes: DatabaseBytes(m),
		BlobCount:     m.Blobs.Referenced,
		BlobBytes:     m.Blobs.ReferencedBytes,
		BlobsCopied:   m.Blobs.Copied,
		Options:       &opts,
		KeyIDs:        append([]string(nil), m.Secrets.KeyIDs...),
		Incarnation:   m.Incarnation,
		Damaged:       len(m.Blobs.Damaged) > 0,
		Encryption:    &enc,
	}
}
