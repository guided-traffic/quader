// Package listing reads the backups of a target (R-BAK-018): the scan that tells complete backups from refused ones and from
// incomplete directories, and the Lister behind `quader backup list`. Every command reads a manifest through [Manifests], so every
// operation agrees on what a backup is: a directory whose manifest exists (R-BAK-002) and, once a key is trusted, whose manifest is
// signed with one (R-BAK-034).
package listing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
)

// Backup is one directory below backups/. Manifest is nil for an incomplete directory and for a refused backup.
type Backup struct {
	ID       format.ID
	Manifest *format.Manifest
	// Authenticity is the manifest's signature, judged with the trusted keys; zero for an incomplete directory.
	Authenticity format.Authenticity
	// Refused is set when the directory has a manifest that no trusted key signed (R-BAK-034). Such a backup is not complete and not
	// incomplete: nothing of its manifest was read, so it counts for nothing and nothing deletes it but the operator.
	Refused *format.AuthenticityError
}

// Complete reports whether the directory holds a backup: a manifest, signed with a trusted key where one is trusted.
func (b Backup) Complete() bool { return b.Manifest != nil }

// Incomplete reports a directory without a manifest, the rest of a run that did not finish.
func (b Backup) Incomplete() bool { return b.Manifest == nil && b.Refused == nil }

// Manifests reads the manifests of a target. It is the one place that fetches a manifest and its signature, for every command.
type Manifests struct {
	Store  target.Store
	Layout format.Layout
	// Trusted are the keys of backup.signing.trusted_keys; empty trusts none, and every backup is read as it is.
	Trusted *format.TrustedKeys
}

// Scan lists backups/ once and reads the manifest of every directory that has one. The result is newest first. A key
// below backups/ that is not <id>/<name> is ignored: only quader writes there, and a stray key must not stop an operation
// that never touches it.
//
// A manifest refused by its signature is in the result as Refused. Any other manifest that cannot be read, or that names another
// backup ID than its directory, fails the scan: retention could not tell what to keep, and the sweep could not build the keep set. A
// manifest of a higher format yields a [*format.UnknownFormatError] (exit 6).
func (ms Manifests) Scan(ctx context.Context) ([]Backup, error) { return ms.ScanTicking(ctx, nil) }

// PageSize is how many keys a listing page holds; a listing reports progress once per page (R-BAK-013).
const PageSize = 1000

// ScanTicking is [Manifests.Scan] for a run that must report progress: tick is called once per page of keys and after every manifest.
func (ms Manifests) ScanTicking(ctx context.Context, tick func()) ([]Backup, error) {
	dirs, err := DirsTicking(ctx, ms.Store, ms.Layout, tick)
	if err != nil {
		return nil, err
	}
	out := make([]Backup, 0, len(dirs))
	for _, d := range dirs {
		b := Backup{ID: d.ID}
		if d.HasManifest {
			if b, err = ms.Read(ctx, d.ID); err != nil {
				return nil, err
			}
			if tick != nil {
				tick()
			}
		}
		out = append(out, b)
	}
	return out, nil
}

// Dir is a directory below backups/ and whether it holds a manifest.
type Dir struct {
	ID          format.ID
	HasManifest bool
}

// Dirs lists backups/ once without reading any manifest, newest first.
func Dirs(ctx context.Context, store target.Store, l format.Layout) ([]Dir, error) {
	return DirsTicking(ctx, store, l, nil)
}

// DirsTicking is [Dirs] for a run that must report progress: tick is called once per [PageSize] keys.
func DirsTicking(ctx context.Context, store target.Store, l format.Layout, tick func()) ([]Dir, error) {
	hasManifest := map[format.ID]bool{}
	n := 0
	err := store.List(ctx, l.BackupsPrefix(), func(o target.Object) error {
		if n++; tick != nil && n%PageSize == 0 {
			tick()
		}
		id, inner, ok := l.ParseBackupKey(o.Key)
		if !ok {
			return nil
		}
		hasManifest[id] = hasManifest[id] || inner == format.ManifestName
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("listing the backups of the target: %w", err)
	}
	out := make([]Dir, 0, len(hasManifest))
	for id, has := range hasManifest {
		out = append(out, Dir{ID: id, HasManifest: has})
	}
	slices.SortFunc(out, func(a, b Dir) int { return strings.Compare(string(b.ID), string(a.ID)) })
	return out, nil
}

// Read reads the manifest of a directory that has one, as list, verify, retention and create take it: a backup refused by its
// signature comes back with Refused, not as an error. The error of a missing manifest wraps target.ErrNotFound; with the error of a
// manifest that does not decode comes what its signature said.
func (ms Manifests) Read(ctx context.Context, id format.ID) (Backup, error) {
	m, a, err := ms.Open(ctx, id, format.RequireVerifiedIfTrusting)
	var refused *format.AuthenticityError
	if errors.As(err, &refused) {
		return Backup{ID: id, Authenticity: a, Refused: refused}, nil
	}
	return Backup{ID: id, Manifest: m, Authenticity: a}, err
}

// maxManifest bounds a manifest: the size of the table list and the damaged blobs, far below it.
const maxManifest = 64 << 20

// Open reads the manifest of a backup and its signature, and hands out the manifest only when the requirement holds
// ([format.OpenManifest]); a refusal is a [*format.AuthenticityError]. The signature is read first: it is written before the manifest
// and deleted after it, so a manifest that is there has its signature unless somebody took it away.
func (ms Manifests) Open(ctx context.Context, id format.ID, req format.Requirement) (*format.Manifest, format.Authenticity, error) {
	sig, err := readBounded(ctx, ms.Store, ms.Layout.ManifestSignature(id), format.MaxSignature)
	if err != nil && !errors.Is(err, target.ErrNotFound) {
		return nil, format.Authenticity{}, fmt.Errorf("signature of backup %s: %w", id, err)
	}
	raw, err := readBounded(ctx, ms.Store, ms.Layout.Manifest(id), maxManifest)
	if err != nil {
		return nil, format.Authenticity{}, fmt.Errorf("manifest of backup %s: %w", id, err)
	}
	return format.OpenManifest(id, raw, sig, ms.Trusted, req)
}

// readBounded reads a small object, at most one byte more than limit: the reader of the bytes refuses what is longer.
func readBounded(ctx context.Context, store target.Store, key string, limit int64) ([]byte, error) {
	rc, _, err := store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit+1))
}

// Complete returns the complete backups of a scan, in the order of the scan.
func Complete(all []Backup) []Backup {
	out := make([]Backup, 0, len(all))
	for _, b := range all {
		if b.Complete() {
			out = append(out, b)
		}
	}
	return out
}

// Refused returns the refused backups of a scan, in the order of the scan.
func Refused(all []Backup) []Backup {
	var out []Backup
	for _, b := range all {
		if b.Refused != nil {
			out = append(out, b)
		}
	}
	return out
}

// DatabaseBytes is the size of the database part of a backup on the target: the compressed table files. The result of a
// create run and the listing use this one definition.
func DatabaseBytes(m *format.Manifest) int64 {
	var n int64
	for _, t := range m.Tables {
		n += t.CompressedBytes
	}
	return n
}
