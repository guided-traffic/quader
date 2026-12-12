//go:build integration

package ollamalocal

import (
	"fmt"
	"os"
	"sync"
	"testing"
)

// shared is an installation the tests of the package share (CLAUDE.md, "Tests stay runnable"): the first test that asks starts it, and
// TestMain stops it after the last. Its testing.TB is the package's: what the stack and its replica register to run at the end runs in
// close, and a report while a test runs (a failed statement, a Fatalf of a helper) goes to that test. The tests of the package run one
// after another; none calls t.Parallel.
type shared struct {
	once sync.Once
	tb   packageTB
	e    *env
}

// get returns the installation, started on the first call; t receives the reports until it ends.
func (s *shared) get(t *testing.T, start func(testing.TB, *testing.T) *env) *env {
	t.Helper()
	s.tb.use(t)
	s.once.Do(func() { s.e = start(&s.tb, t) })
	if s.e == nil {
		t.Fatal("the shared installation did not start (see the first test's failure)")
	}
	return s.e
}

// close runs the installation's cleanups and reports whether they passed.
func (s *shared) close() bool { return s.tb.close() }

// packageTB is the testing.TB of the shared installation: Cleanup and TempDir last until close, everything else is the running test's.
type packageTB struct {
	testing.TB // the running test; nil between tests and in close

	mu       sync.Mutex
	cleanups []func()
	failed   bool
}

// use makes t the running test until it ends.
func (p *packageTB) use(t *testing.T) {
	p.mu.Lock()
	p.TB = t
	p.mu.Unlock()
	t.Cleanup(func() {
		p.mu.Lock()
		// A failed test makes close print the replica's log, as the cleanup of a stack of its own would.
		p.failed = p.failed || t.Failed()
		if p.TB == testing.TB(t) {
			p.TB = nil
		}
		p.mu.Unlock()
	})
}

func (p *packageTB) running() testing.TB {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.TB
}

func (p *packageTB) Cleanup(f func()) {
	p.mu.Lock()
	p.cleanups = append(p.cleanups, f)
	p.mu.Unlock()
}

func (p *packageTB) TempDir() string {
	dir, err := os.MkdirTemp("", "quader-it-ollamalocal-")
	if err != nil {
		p.Fatalf("TempDir: %v", err)
	}
	p.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func (p *packageTB) Helper() {
	if t := p.running(); t != nil {
		t.Helper()
	}
}

func (p *packageTB) Failed() bool {
	if t := p.running(); t != nil && t.Failed() {
		return true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.failed
}

func (p *packageTB) Log(args ...any) { p.Logf("%s", fmt.Sprint(args...)) }
func (p *packageTB) Logf(format string, args ...any) {
	if t := p.running(); t != nil {
		t.Logf(format, args...)
		return
	}
	fmt.Fprintf(os.Stderr, "ollamalocal: "+format+"\n", args...)
}

func (p *packageTB) Error(args ...any) { p.Errorf("%s", fmt.Sprint(args...)) }
func (p *packageTB) Errorf(format string, args ...any) {
	if t := p.running(); t != nil {
		t.Errorf(format, args...)
		return
	}
	p.mu.Lock()
	p.failed = true
	p.mu.Unlock()
	fmt.Fprintf(os.Stderr, "ollamalocal: "+format+"\n", args...)
}

func (p *packageTB) Fatal(args ...any) { p.Fatalf("%s", fmt.Sprint(args...)) }
func (p *packageTB) Fatalf(format string, args ...any) {
	if t := p.running(); t != nil {
		t.Fatalf(format, args...)
		return
	}
	panic(fmt.Sprintf("ollamalocal: "+format, args...))
}

// close runs the cleanups, the last registered first, and reports whether none failed.
func (p *packageTB) close() bool {
	p.mu.Lock()
	p.TB = nil
	fs := p.cleanups
	p.cleanups = nil
	p.mu.Unlock()
	for i := len(fs) - 1; i >= 0; i-- {
		fs[i]()
	}
	return !p.Failed()
}
