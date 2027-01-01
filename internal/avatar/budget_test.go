package avatar

import (
	"bytes"
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

// refinementPlan is one DC scan and n AC refinement scans over the components in turn.
func refinementPlan(components, n int) []eobScan {
	all := make([]int, components)
	for c := range all {
		all[c] = c
	}
	plan := []eobScan{{comps: all}}
	for i := range n {
		plan = append(plan, eobScan{comps: []int{i % components}, refine: true})
	}
	return plan
}

// dcPlan is n interleaved DC scans over all the components.
func dcPlan(components, n int) []eobScan {
	all := make([]int, components)
	for c := range all {
		all[c] = c
	}
	plan := make([]eobScan, n)
	for i := range plan {
		plan[i] = eobScan{comps: all}
	}
	return plan
}

func TestR_API_055_RefusesAJPEGWhoseScansAddUpToTooMuchWork(t *testing.T) {
	rgb, cmyk := largestProgressiveSide(t, 3), largestProgressiveSide(t, 4)
	cases := []struct {
		name string
		data []byte
	}{
		{"gray 1024, 1 DC scan and 63 AC refinement scans of a few bytes each", eobJPEG(t, 1024, 1, refinementPlan(1, 63))},
		{"gray 1024, 64 DC scans", eobJPEG(t, 1024, 1, dcPlan(1, 64))},
		{"3 components of the largest accepted size, 64 interleaved DC scans", eobJPEG(t, rgb, 3, dcPlan(3, 64))},
		{"4 components of the largest accepted size, 64 interleaved DC scans", eobJPEG(t, cmyk, 4, dcPlan(4, 64))},
	}
	for _, c := range cases {
		t.Run("R-API-055 "+c.name, func(t *testing.T) {
			if len(c.data) > MaxUpload {
				t.Fatalf("%d bytes: the upload limit refuses it, not the walk", len(c.data))
			}
			// The decoding slot is taken: a request that reached it would wait for BusyWait and answer ErrBusy, so ErrComplex is
			// the refusal by the header, before a slot and before a decode.
			p := newProcessor(1, time.Minute)
			p.slots <- struct{}{}
			start := cpuTime()
			if _, err := p.Process(context.Background(), "image/jpeg", c.data, CentreCut()); !errors.Is(err, ErrComplex) {
				t.Fatalf("err = %v, want ErrComplex", err)
			}
			if took := cpuTime() - start; took > time.Second {
				t.Fatalf("the refusal took %s of CPU time", took)
			}
		})
	}
	t.Run("R-API-055 the plans that spend the whole allowance are inside it, one more scan is not", func(t *testing.T) {
		for _, c := range []struct {
			components int
			refine     bool
		}{{1, true}, {1, false}, {3, false}, {3, true}, {4, false}} {
			side := 1024
			if c.components > 1 {
				side = largestProgressiveSide(t, c.components)
			}
			plan := eobPlan(side, c.components, c.refine)
			sh, err := walkJPEG(eobJPEG(t, side, c.components, plan))
			if err != nil || sh.scans != len(plan) || sh.visits > MaxBlockVisits {
				t.Fatalf("components %d refine %v: %d scans, %d visits, err %v", c.components, c.refine, sh.scans, sh.visits, err)
			}
			if len(plan) < MaxScans {
				more := eobPlan(side, c.components, c.refine)
				more = append(more, more[len(more)-1])
				if _, err := walkJPEG(eobJPEG(t, side, c.components, more)); !errors.Is(err, ErrComplex) {
					t.Errorf("components %d refine %v: %d scans: %v, want ErrComplex", c.components, c.refine, len(more), err)
				}
			}
		}
	})
	t.Run("R-API-055 a progressive photo of ten scans costs a quarter of the allowance or less", func(t *testing.T) {
		sh, err := walkJPEG(jpegFrame(0xC2, 1024, 1024, 3, 10))
		if err != nil || sh.visits*4 > MaxBlockVisits {
			t.Fatalf("%d visits, err %v", sh.visits, err)
		}
	})
}

// endingContext is over after n questions: a deadline that falls at a read and not at a time. It counts the questions.
type endingContext struct {
	context.Context
	n, asked int
}

func (c *endingContext) Err() error {
	if c.asked++; c.asked > c.n {
		return context.DeadlineExceeded
	}
	return nil
}

// TestR_API_055_StopsAScanHeavyDecodeAtItsDeadline: a JPEG that carries its scans in a few bytes fits one fill of the decoder's 4 KiB
// buffer. The reads of the decoder's input are short, so the decode asks its deadline all along the scans, and one whose deadline has
// passed ends with ErrBusy and reads no more. The deadline is a count of questions: how far a decode comes in a time depends on the load.
func TestR_API_055_StopsAScanHeavyDecodeAtItsDeadline(t *testing.T) {
	data := eobJPEG(t, 1024, 1, eobPlan(1024, 1, true))
	decode := func(n int) (int, error) {
		ctx := &endingContext{Context: context.Background(), n: n}
		p := proc()
		p.bound = func(context.Context) (context.Context, context.CancelFunc) { return ctx, func() {} }
		_, err := p.Process(context.Background(), "image/jpeg", data, CentreCut())
		return ctx.asked, err
	}
	reads, err := decode(math.MaxInt)
	if err != nil || len(data) > 4<<10 || reads < 128 {
		t.Fatalf("%d bytes in %d reads, err %v, want at most 4 KiB in 128 reads or more", len(data), reads, err)
	}
	for _, n := range []int{2, 8, reads / 2, reads - 8} {
		// The read that met the end and the decode's own question after it; one more means that the decode read on.
		asked, err := decode(n - 1)
		if !errors.Is(err, ErrBusy) || errors.Is(err, ErrComplex) || asked != n+1 {
			t.Errorf("the end at read %d of %d: err = %v after %d questions, want ErrBusy after %d", n, reads, err, asked, n+1)
		}
	}
}

func TestR_API_055_ReadsTheInputInShortPieces(t *testing.T) {
	r := &ctxReader{ctx: context.Background(), r: bytes.NewReader(make([]byte, 1000))}
	if n, err := r.Read(make([]byte, 4096)); err != nil || n != readChunk {
		t.Fatalf("read %d bytes, err %v, want %d", n, err, readChunk)
	}
}
