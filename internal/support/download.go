package support

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// The download (R-OPS-027): one uncompressed tar of MANIFEST.json, cluster.tar.gz and replica/<name>.tar.gz per collected part, read
// from the blob store, so any replica that serves the management API serves it (INV-18). The manifest lists every file of every part
// with its state, so an operator can review the contents before handing them on.

// ManifestFile is the name of the manifest in the download.
const ManifestFile = "MANIFEST.json"

// NeverIncluded is what no bundle holds (R-OPS-027), written into every manifest.
func NeverIncluded() []string {
	return []string{"audit events", "user and group lists", "token records", "package content", "request bodies"}
}

// Download is a bundle ready to be written as a tar.
type Download struct {
	bundle       Bundle
	installation string
	blobs        Blobs
}

// Filename is the name a browser saves the download under.
func (d *Download) Filename() string { return "support-bundle-" + d.bundle.ID + ".tar" }

// errCollecting answers a download of a bundle that still collects.
func errCollecting(id string) error {
	return errs.E(errs.Conflict, errs.CodeSupportBundleCollecting,
		"Support bundle "+id+" is still collecting its parts; download it once its state is ready, partial or failed.")
}

// OpenDownload reads the bundle and records system.support_bundle_downloaded before the first byte is sent; a bundle that still
// collects answers 409 support_bundle_collecting, an unknown ID ErrNotFound.
func (s *Store) OpenDownload(ctx context.Context, c Caller, id string) (*Download, error) {
	if s.o.Blobs == nil {
		return nil, errors.New("support: the store has no blob store to read the parts from")
	}
	b, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if b.State == StateCollecting {
		return nil, errCollecting(id)
	}
	if err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		return s.record(ctx, tx, audit.EventSupportBundleDownloaded, c, b.ID, b.Name, b.Include)
	}); err != nil {
		return nil, fmt.Errorf("record the download of the support bundle: %w", err)
	}
	d := &Download{bundle: b, blobs: s.o.Blobs}
	if s.o.Installation != nil {
		d.installation = s.o.Installation(ctx)
	}
	return d, nil
}

// manifest is MANIFEST.json.
type manifest struct {
	Format int            `json:"format"`
	Bundle manifestBundle `json:"bundle"`
	Parts  []manifestPart `json:"parts"`
	Never  []string       `json:"neverIncluded"`
}

type manifestBundle struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	State          string     `json:"state"`
	InstallationID string     `json:"installationId,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	CreatedBy      string     `json:"createdBy"`
	CompletedAt    *time.Time `json:"completedAt"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	Include        Include    `json:"include"`
}

type manifestPart struct {
	Name        string     `json:"name"`
	File        string     `json:"file,omitempty"`
	State       string     `json:"state"`
	SizeBytes   int64      `json:"sizeBytes,omitempty"`
	SHA256      string     `json:"sha256,omitempty"`
	CollectedAt *time.Time `json:"collectedAt,omitempty"`
	Items       []Item     `json:"items,omitempty"`
}

// PartFile is the file a part has in the download.
func PartFile(part string) string { return part + ".tar.gz" }

func (d *Download) manifest() manifest {
	b := d.bundle
	m := manifest{Format: 1, Never: NeverIncluded(), Bundle: manifestBundle{
		ID: b.ID, Name: b.Name, Description: b.Description, State: b.State, InstallationID: d.installation,
		CreatedAt: b.CreatedAt, CreatedBy: b.CreatedBy, CompletedAt: b.CompletedAt, ExpiresAt: b.ExpiresAt, Include: b.Include,
	}}
	for _, p := range b.Parts {
		mp := manifestPart{Name: p.Name, State: p.State}
		if p.State == PartCollected {
			mp.File, mp.SizeBytes, mp.SHA256, mp.CollectedAt, mp.Items = PartFile(p.Name), p.SizeBytes, fmt.Sprintf("%x", p.SHA256), p.CollectedAt, p.Items
		}
		m.Parts = append(m.Parts, mp)
	}
	return m
}

// WriteTo writes the tar: the manifest first, then every collected part as its blob holds it. A part whose blob cannot be read ends
// the stream with the error; the client sees a cut tar.
func (d *Download) WriteTo(ctx context.Context, w io.Writer) error {
	tw := tar.NewWriter(w)
	now := time.Now().UTC()
	raw, err := json.MarshalIndent(d.manifest(), "", "  ")
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: ManifestFile, Mode: 0o644, Size: int64(len(raw)), ModTime: now, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err := tw.Write(raw); err != nil {
		return err
	}
	for _, p := range d.bundle.Parts {
		if p.State != PartCollected {
			continue
		}
		if err := d.writePart(ctx, tw, p, now); err != nil {
			return err
		}
	}
	return tw.Close()
}

func (d *Download) writePart(ctx context.Context, tw *tar.Writer, p Part, now time.Time) error {
	var dg blob.Digest
	if len(p.SHA256) != len(dg) {
		return fmt.Errorf("part %s: the row names no digest", p.Name)
	}
	copy(dg[:], p.SHA256)
	body, err := d.blobs.Open(ctx, dg, p.SizeBytes, blob.OpenOptions{})
	if err != nil {
		return fmt.Errorf("part %s: %w", p.Name, err)
	}
	defer func() { _ = body.Close() }()
	mt := now
	if p.CollectedAt != nil {
		mt = *p.CollectedAt
	}
	if err := tw.WriteHeader(&tar.Header{Name: PartFile(p.Name), Mode: 0o644, Size: p.SizeBytes, ModTime: mt, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	n, err := io.Copy(tw, io.LimitReader(body, p.SizeBytes))
	if err == nil && n != p.SizeBytes {
		err = errors.New("the blob is shorter than its row")
	}
	if err != nil {
		return fmt.Errorf("part %s: %w", p.Name, err)
	}
	return nil
}
