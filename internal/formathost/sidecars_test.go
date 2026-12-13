package formathost

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // a checksum file's digest, as a client declares it
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// sidecarFormat is the test format with catalog.Facts.ChecksumSidecars declared.
type sidecarFormat struct{ formats.Format }

func (f sidecarFormat) Descriptor() formats.Descriptor {
	d := f.Format.Descriptor()
	d.ChecksumSidecars = true
	return d
}

// sidecarItems answers a declaration as the item store does: pending when no file lives at the path, taken when the file's digest is
// the declared one, 409 checksum_mismatch when it is another.
type sidecarItems struct {
	live map[string][]byte // a living file's SHA-1 by path
	got  items.SidecarSpec
}

func (s *sidecarItems) DeclareSidecar(ctx context.Context, spec items.SidecarSpec) (items.SidecarResult, error) {
	s.got = spec
	if err := spec.Extra(ctx, nil); err != nil {
		return items.SidecarResult{}, err
	}
	sum, ok := s.live[spec.File]
	switch {
	case !ok:
		return items.SidecarResult{Pending: true}, nil
	case !bytes.Equal(sum, spec.Digest):
		return items.SidecarResult{}, sidecar.Mismatch(spec.Algorithm, spec.File, spec.Digest, sum, false)
	}
	return items.SidecarResult{Item: items.Item{Path: spec.File}}, nil
}

func (s *sidecarItems) ApplyPendingSidecars(context.Context, meta.Tx, items.Ref, string, time.Duration, *items.Spooled) error {
	return nil
}

// TestR_STOR_010_AFormatsRouteDeclaresAChecksumFileAsFilesDoes: the host's DeclareChecksum parses the body, decides deploy on the file's
// path and answers the item store's three outcomes: pending before the file, taken beside a file of the same digest, 409
// checksum_mismatch beside a file of another. Unit over a fake item store, milliseconds; bodies of 40 bytes.
func TestR_STOR_010_AFormatsRouteDeclaresAChecksumFileAsFilesDoes(t *testing.T) {
	pk, err := packages.NewStore(nopRunner{})
	if err != nil {
		t.Fatal(err)
	}
	have := sha1.Sum([]byte("the JAR")) //nolint:gosec // as above
	other := sha1.Sum([]byte("another JAR"))
	si := &sidecarItems{live: map[string][]byte{"lib/held.jar": have[:]}}
	d := &fakeDecider{}
	h, err := New(Options{
		Runner: nopRunner{}, Decider: d, Items: (*items.Store)(nil), Packages: pk, Sidecars: si,
		Deps: Deps{Formats: func(string) (formats.Format, bool) { return sidecarFormat{testformat.New()}, true }},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, path string
		digest     [20]byte
		pending    bool
		code       string
	}{
		{"R-STOR-010 before its file it is pending", "lib/new.jar.sha1", have, true, ""},
		{"R-STOR-010 beside a file of its digest it is taken", "lib/held.jar.sha1", have, false, ""},
		{"R-STOR-010 beside a file of another digest it is 409", "lib/held.jar.sha1", other, false, errs.CodeChecksumMismatch},
	} {
		t.Run(c.name, func(t *testing.T) {
			rq := testRequest(formats.Upload)
			d.recorded = nil
			pending, err := h.Ingest().DeclareChecksum(context.Background(), rq, formats.Path{Path: c.path}, strings.NewReader(hex.EncodeToString(c.digest[:])))
			if c.code != "" {
				var e *errs.Error
				if !errors.As(err, &e) || e.Code != c.code || e.Kind != errs.Conflict {
					t.Fatalf("DeclareChecksum = %v, want 409 %s", err, c.code)
				}
				return
			}
			if err != nil || pending != c.pending {
				t.Fatalf("DeclareChecksum = %v %v, want pending %v", pending, err, c.pending)
			}
			file := strings.TrimSuffix(c.path, ".sha1")
			if si.got.File != file || si.got.Algorithm != sidecar.SHA1 || !bytes.Equal(si.got.Digest, c.digest[:]) {
				t.Fatalf("declared %s %s %x, want %s sha1 %x", si.got.File, si.got.Algorithm, si.got.Digest, file, c.digest)
			}
			if d.got.Path != file || len(d.recorded) != 1 {
				t.Fatalf("decided on %q and recorded %d writes, want deploy on %q recorded once", d.got.Path, len(d.recorded), file)
			}
		})
	}
}
