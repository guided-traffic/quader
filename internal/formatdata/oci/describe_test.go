package oci

import (
	"bytes"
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
