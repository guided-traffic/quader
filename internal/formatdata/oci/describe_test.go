package oci

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_OCI_040_TheDescriptionReadsOnlyWhatTheRepositoryHolds: the job oci-describe reads a configuration a reader reads that is not
// read and that the repository holds, and nothing else: no index, no configuration of an artifact, none the repository does not hold (it
// is read once a client pulls the image through the repository). The task describe selects the same rows (OCIUndescribedManifests).
func TestR_OCI_040_TheDescriptionReadsOnlyWhatTheRepositoryHolds(t *testing.T) {
	unread := q.OCIDescribeTargetRow{
		ConfigDigest: bytes.Repeat([]byte{1}, 32), FactsUnread: true, ConfigMediaType: manifest.MediaTypeImageConfig, ConfigSize: -1,
	}
	with := func(r q.OCIDescribeTargetRow, f func(*q.OCIDescribeTargetRow)) q.OCIDescribeTargetRow {
		f(&r)
		return r
	}
	for name, c := range map[string]struct {
		row  q.OCIDescribeTargetRow
		want bool
	}{
		"a stored configuration not read": {with(unread, func(r *q.OCIDescribeTargetRow) { r.ConfigSize = 900 }), true},
		"a stored chart's configuration": {with(unread, func(r *q.OCIDescribeTargetRow) {
			r.ConfigSize, r.ConfigMediaType = 90, manifest.MediaTypeHelmConfig
		}), true},
		"an index": {with(unread, func(r *q.OCIDescribeTargetRow) {
			r.ConfigDigest, r.ConfigMediaType, r.ConfigSize = nil, "", 900
		}), false},
		"a configuration the repository does not hold": {unread, false},
		"a configuration read already":                 {with(unread, func(r *q.OCIDescribeTargetRow) { r.ConfigSize, r.FactsUnread = 900, false }), false},
		"an artifact's configuration": {with(unread, func(r *q.OCIDescribeTargetRow) {
			r.ConfigSize, r.ConfigMediaType = 2, "application/vnd.dev.cosign.artifact.sig.v1+json"
		}), false},
	} {
		if got := readsConfig(c.row); got != c.want {
			t.Errorf("%s: reads %v, want %v", name, got, c.want)
		}
	}
}

// TestR_OCI_042_TheDescriptionReadsAStoredChartsContentLayer: the job oci-describe reads a chart's content layer whose README and values
// are not read and that the repository holds, and no other: none read already, none the repository does not hold (a remote's, read once a
// client pulls it), none of a manifest that is no chart (Q-OCI-348). Unit, microseconds.
func TestR_OCI_042_TheDescriptionReadsAStoredChartsContentLayer(t *testing.T) {
	stored := q.OCIDescribeTargetRow{ChartLayer: bytes.Repeat([]byte{2}, 32), ChartUnread: true, ChartSize: 700}
	for name, c := range map[string]struct {
		row  q.OCIDescribeTargetRow
		want bool
	}{
		"a stored layer not read":              {stored, true},
		"a layer read already":                 {q.OCIDescribeTargetRow{ChartLayer: stored.ChartLayer, ChartSize: 700}, false},
		"a layer the repository does not hold": {q.OCIDescribeTargetRow{ChartLayer: stored.ChartLayer, ChartUnread: true, ChartSize: -1}, false},
		"no chart":                             {q.OCIDescribeTargetRow{ChartUnread: true, ChartSize: -1}, false},
	} {
		if got := readsChart(c.row); got != c.want {
			t.Errorf("%s: reads %v, want %v", name, got, c.want)
		}
	}
}

// rangedBlobs answers a ranged open alone and notes what was asked for.
type rangedBlobs struct{ size, off, n int64 }

func (*rangedBlobs) Open(context.Context, [32]byte, int64) (io.ReadCloser, error) {
	return nil, errors.New("a whole blob was opened")
}

func (b *rangedBlobs) OpenRange(_ context.Context, _ [32]byte, size, off, n int64) (io.ReadCloser, error) {
	b.size, b.off, b.n = size, off, n
	return io.NopCloser(bytes.NewReader(make([]byte, n))), nil
}

// TestR_SIG_063_TheJobReadsTheFirstBytesOfALayer: the job oci-describe asks the store for a layer's first 512 bytes, for all of a shorter
// one, and for nothing of an empty one or one the repository lacks. Unit, microseconds.
func TestR_SIG_063_TheJobReadsTheFirstBytesOfALayer(t *testing.T) {
	for size, want := range map[int64]int64{1 << 30: manifest.LayerHeadBytes, 90: 90, 0: 0, -1: 0} {
		blobs := &rangedBlobs{}
		s := &Store{o: Options{Blobs: blobs}}
		b, held, err := s.layerHead(t.Context(), q.OCIWaitingLayersRow{Digest: "sha256:" + strings.Repeat("ab", 32), Size: size})
		if err != nil || held != (size >= 0) || int64(len(b)) != want {
			t.Errorf("a layer of %d bytes: %d read, held %v, %v; want %d", size, len(b), held, err, want)
		}
		if blobs.n != want || blobs.off != 0 || want > 0 && blobs.size != size {
			t.Errorf("a layer of %d bytes: asked for %d bytes from %d of %d, want the first %d", size, blobs.n, blobs.off, blobs.size, want)
		}
	}
}
