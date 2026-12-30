package job

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signing"
	"github.com/guided-traffic/quader/internal/signing/store"
)

// R-ARCH-028, R-SIG-049: a panic in one row's signing spends an attempt of that row, and its slot is given back: with one operation at a
// time the next row still signs. A deferral that panics as well is the run's error. Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInASigningIsThatRowsAttempt(t *testing.T) {
	newRun := func(t *testing.T) (*fakeStore, *Job, *[]int64) {
		st := &fakeStore{deferred: map[string]deferral{}, reports: map[string]int{}}
		st.due = []store.Work{{Kind: signing.WorkNPM, ItemID: 1}, {Kind: signing.WorkNPM, ItemID: 2}}
		signed := &[]int64{}
		j, _ := newTestJob(t, st, []Kind{{Name: signing.WorkNPM, Sign: func(_ context.Context, _ meta.Tx, _ Session, w store.Work) error {
			if w.ItemID == 1 {
				panic("a defect of the signing")
			}
			*signed = append(*signed, w.ItemID)
			return nil
		}}}, held)
		return st, j, signed
	}
	t.Run("the row spends an attempt, the next one signs", func(t *testing.T) {
		st, j, signed := newRun(t)
		if err := j.RunSigning(t.Context(), &runResult{}); err != nil {
			t.Fatal(err)
		}
		d, ok := st.deferred["npm:1"]
		if !ok || d.failed || d.code != "error" || len(st.deferred) != 1 || len(*signed) != 1 || (*signed)[0] != 2 {
			t.Fatalf("deferred %+v, signed %v; want the first row put off and the second signed", st.deferred, *signed)
		}
	})
	t.Run("a deferral that panics as well is the run's error", func(t *testing.T) {
		st, j, _ := newRun(t)
		j.o.Store = panickingDefer{st}
		if err := j.RunSigning(t.Context(), &runResult{}); err == nil || !strings.Contains(err.Error(), "panic in ") {
			t.Fatalf("err = %v, want the contained panic of the deferral", err)
		}
	})
}

// panickingDefer panics where a row that could not be signed is put off.
type panickingDefer struct{ *fakeStore }

func (panickingDefer) DeferWork(context.Context, store.Work, time.Time, bool, string) error {
	panic("a defect of the deferral")
}
