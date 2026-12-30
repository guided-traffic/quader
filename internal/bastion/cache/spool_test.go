package cache

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

func spoolBytes(t *testing.T, r *rig) int64 {
	t.Helper()
	var n int64
	_ = filepath.WalkDir(r.dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Base(filepath.Dir(p)) == "tmp" {
			if fi, e := d.Info(); e == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// The fills in progress together hold at most the spool budget: the write that would pass it is refused, the
// fill's bytes are given back at once, and the other fills go on (Q-BAS-131, R-BAS-021).
func TestR_BAS_021_R_BAS_030_TheFillsInProgressNeverHoldMoreThanTheSpoolBudget(t *testing.T) {
	r := newRig(t, func(c *config.BastionCache) { c.SpoolMaxBytes = 500; c.MaxObjectBytes = 500; c.MaxBytes = 1200 })
	a, err := r.NewFill(EntryArtifact, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Abort()
	b, err := r.NewFill(EntryArtifact, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Abort()
	if _, err := a.Write(bytes.Repeat([]byte{1}, 300)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write(bytes.Repeat([]byte{2}, 150)); err != nil {
		t.Fatal(err)
	}
	if got := r.spool.Held(); got != 450 {
		t.Fatalf("held = %d, want 450", got)
	}
	// 300 + 150 + 100 would pass 500: the third write is refused, counted, and the fill gives its 300 back.
	if _, err := a.Write(bytes.Repeat([]byte{1}, 100)); !errors.Is(err, ErrSpoolFull) {
		t.Fatalf("write past the budget = %v, want ErrSpoolFull", err)
	}
	if got := r.spool.Held(); got != 150 {
		t.Fatalf("held = %d after the refused fill gave its bytes back, want 150", got)
	}
	if got := val(t, r.m.CacheErrors.WithLabelValues("spool")); got != 1 {
		t.Fatalf("quader_bastion_cache_errors_total{op=spool} = %v, want 1", got)
	}
	if n := spoolBytes(t, r); n > 500 {
		t.Fatalf("%d bytes on disk in the spool, the budget is 500", n)
	}
	// The refused fill stays refused and cannot be committed; the other one can.
	if _, err := a.Write([]byte("x")); !errors.Is(err, ErrSpoolFull) {
		t.Fatalf("write after the refusal = %v", err)
	}
	if err := a.Commit(context.Background(), digest(nil)); !errors.Is(err, ErrSpoolFull) {
		t.Fatalf("commit of a refused fill = %v", err)
	}
	if _, err := b.Write(bytes.Repeat([]byte{2}, 300)); err != nil {
		t.Fatalf("a fill that still fits was held back: %v", err)
	}
	data := append(bytes.Repeat([]byte{2}, 150), bytes.Repeat([]byte{2}, 300)...)
	if err := b.Commit(context.Background(), digest(data)); err != nil {
		t.Fatal(err)
	}
	if got := r.spool.Held(); got != 0 {
		t.Fatalf("held = %d after the commit, want 0", got)
	}
}

// TestR_BAS_030_AFillTakesItsAnnouncedSizeAtItsStart: a fill holds its announced size before its first byte and until its file is
// removed, one whose size does not fit or is past the limit of its kind is refused, leaves no file and holds nothing, and only bytes
// beyond the announced size are judged by the budget again. Unit tier, a few hundred bytes.
func TestR_BAS_030_AFillTakesItsAnnouncedSizeAtItsStart(t *testing.T) {
	r := newRig(t, func(c *config.BastionCache) { c.SpoolMaxBytes = 500; c.MaxObjectBytes = 600; c.MaxBytes = 1200 })
	start := func(size int64) *Fill {
		t.Helper()
		f, err := r.NewFill(EntryArtifact, size)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	held := func(what string, want int64) {
		t.Helper()
		if got := r.spool.Held(); got != want {
			t.Fatalf("held = %d %s, want %d", got, what, want)
		}
	}
	refused := func(size int64, want error, counted float64) {
		t.Helper()
		before := val(t, r.m.CacheErrors.WithLabelValues("spool"))
		if f, err := r.NewFill(EntryArtifact, size); !errors.Is(err, want) || f != nil {
			t.Fatalf("a fill of %d = %v, want %v", size, err, want)
		}
		if got := val(t, r.m.CacheErrors.WithLabelValues("spool")) - before; got != counted {
			t.Fatalf("a refused fill of %d counted %v in quader_bastion_cache_errors_total{op=spool}, want %v", size, got, counted)
		}
	}
	data := payload(1, 300)

	a := start(300)
	held("at the start of a fill of 300", 300)
	refused(300, ErrSpoolFull, 1)
	refused(601, ErrTooLarge, 0)
	if left, _ := os.ReadDir(r.back.s.tmpDir()); len(left) != 1 {
		t.Fatalf("%d spool files, want the first fill's alone", len(left))
	}
	if _, err := a.Write(data); err != nil {
		t.Fatal(err)
	}
	held("after the announced bytes", 300)
	if err := a.Commit(context.Background(), digest(data)); err != nil {
		t.Fatal(err)
	}
	held("after the commit", 0)

	b := start(300)
	b.Abort()
	held("after an abort before the first byte", 0)

	k := start(300)
	k.Keep()
	if _, err := k.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := k.Commit(context.Background(), digest(data)); err != nil {
		t.Fatal(err)
	}
	held("by a kept fill after its commit", 300)
	k.Abort()
	held("after a kept fill's abort", 0)

	over := start(300)
	for _, w := range []struct {
		n    int
		held int64
		err  error
	}{{250, 300, nil}, {150, 400, nil}, {150, 0, ErrSpoolFull}} {
		if _, err := over.Write(make([]byte, w.n)); !errors.Is(err, w.err) {
			t.Fatalf("a write of %d = %v, want %v", w.n, err, w.err)
		}
		held("after a write beyond the announced size", w.held)
	}
	over.Abort()
	held("after the abort of a refused fill", 0)

	if err := os.RemoveAll(r.back.s.tmpDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewFill(EntryArtifact, 300); err == nil || errors.Is(err, ErrSpoolFull) {
		t.Fatalf("a fill whose file cannot be created = %v", err)
	}
	held("after a file that could not be created", 0)
}

// A fill that ends, committed or aborted, gives its bytes back, also when it was kept.
func TestR_BAS_021_AFillGivesItsSpoolBytesBackWhenItEnds(t *testing.T) {
	r := newRig(t, func(c *config.BastionCache) { c.SpoolMaxBytes = 1000 })
	for _, keep := range []bool{false, true} {
		data := bytes.Repeat([]byte{7}, 100)
		f, err := r.NewFill(EntryArtifact, -1)
		if err != nil {
			t.Fatal(err)
		}
		if keep {
			f.Keep()
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := f.Commit(context.Background(), digest(data)); err != nil {
			t.Fatal(err)
		}
		if keep && r.spool.Held() != 100 {
			t.Fatalf("a kept fill holds %d after its commit, want 100", r.spool.Held())
		}
		f.Abort()
		if got := r.spool.Held(); got != 0 {
			t.Fatalf("keep=%v: held = %d after the fill ended, want 0", keep, got)
		}
	}
	g, _ := r.NewFill(EntryArtifact, -1)
	_, _ = g.Write(bytes.Repeat([]byte{1}, 50))
	g.Abort()
	if got := r.spool.Held(); got != 0 {
		t.Fatalf("held = %d after an abort", got)
	}
}

// No budget configured (zero) is no bound: the tests and the configuration of a volume that bounds itself.
func TestR_BAS_021_ASpoolBudgetOfZeroIsNoBound(t *testing.T) {
	r := newRig(t)
	f, err := r.NewFill(EntryArtifact, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Abort()
	if _, err := f.Write(bytes.Repeat([]byte{1}, 500)); err != nil {
		t.Fatal(err)
	}
}

// TestR_BAS_021_AKeptFillCanStillAnswerAfterTheCommitWasRefused: Keep leaves the spooled bytes readable after
// Commit, so that a caller whose backend refused the write can still answer (R-BAS-030); Abort releases the file.
func TestR_BAS_021_AKeptFillCanStillAnswerAfterTheCommitWasRefused(t *testing.T) {
	r := newRig(t)
	fl := &Fault{}
	r.back.s = &faultStore{store: r.back.s, f: fl}
	data := payload(12, 300)

	f, err := r.NewFill(EntryArtifact, -1)
	if err != nil {
		t.Fatal(err)
	}
	f.Keep()
	if _, err := f.Write(data); err != nil {
		t.Fatal(err)
	}
	fl.SetFailPut(true)
	if err := f.Commit(context.Background(), digest(data)); err == nil {
		t.Fatal("the commit succeeded on a backend that refuses writes")
	}
	b, err := io.ReadAll(f.Reader())
	if err != nil || !bytes.Equal(b, data) {
		t.Fatalf("the kept bytes: %d bytes, %v", len(b), err)
	}
	f.Abort()
	if left, _ := os.ReadDir(r.back.s.tmpDir()); len(left) != 0 {
		t.Fatalf("%d spool files left after Abort", len(left))
	}

	// Without Keep a commit removes the spool file, as before.
	fl.SetFailPut(false)
	g, err := r.NewFill(EntryArtifact, -1)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = g.Write(data)
	if err := g.Commit(context.Background(), digest(data)); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(r.back.s.tmpDir()); len(left) != 0 {
		t.Fatalf("%d spool files left after Commit", len(left))
	}
}
