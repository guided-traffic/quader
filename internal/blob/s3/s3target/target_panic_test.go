package s3target_test

import (
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/blob/s3/s3target"
	"github.com/guided-traffic/quader/internal/panics"
)

// R-ARCH-028, R-BAK-006: a panic in the progress a copy reports while its request is outstanding ends the copy with that error, for nothing
// keeps the run's lease alive any more. Unit tier, 0.2 s, no data.
func TestR_ARCH_028_APanicInTheProgressOfACopyEndsTheCopy(t *testing.T) {
	cs := &copyServer{delay: 200 * time.Millisecond}
	e := newTargetEnv(t, "none", s3target.WithProgressInterval(5*time.Millisecond))
	e.fake.fail = cs.handle
	err := e.t.Copy(t.Context(), target.ObjectRef{Bucket: "src", Key: "k", Size: 1000, Progress: func(int64) { panic("a defect of the progress") }}, "pool/x")
	var p *panics.Error
	if !errors.As(err, &p) {
		t.Fatalf("err = %v, want the contained panic", err)
	}
}
