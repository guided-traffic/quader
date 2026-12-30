package restore

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// R-ARCH-028, R-BAK-021: a panic in the copy of a blob fails step 3 as an error of the copy does, so the load does not begin. Unit tier,
// 0.01 s, two blobs of five bytes.
func TestR_ARCH_028_APanicInABlobsCopyFailsTheStep(t *testing.T) {
	e := newEnv(t)
	e.sinkConn = &Connection{ID: "default", Bucket: "blobs", Prefix: "quader", Store: panickingPut{e.blobs}}
	err := e.restorer().stepBlobs(t.Context(), &state{id: e.id, m: e.m}, &postgres.RestoreMarker{Phase: postgres.PhaseBlobs})
	if err == nil || !strings.Contains(err.Error(), "panic in ") {
		t.Fatalf("err = %v, want the contained panic", err)
	}
}

// panickingPut panics where a blob is written.
type panickingPut struct{ *fakeBlobs }

func (panickingPut) Put(context.Context, format.Digest, int64, io.Reader) error {
	panic("a defect of the write")
}
