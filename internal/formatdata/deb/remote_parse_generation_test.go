package deb

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/jobs"
)

// memGenerations keeps the generations of one index path in memory: what a reader sees is live, what a parse writes is pending until
// its swap. It records each call, so a test sees the transactions a parse would have run.
type memGenerations struct {
	live     []string // the paths of the live generation's rows
	liveGen  int64
	next     int64
	pending  map[int64][]string
	retired  map[int64]bool
	calls    []string
	cursors  []parseCursor
	seenLive [][]string // what a reader saw after each batch
	// supersedeAt retires the parse's generation before its batch of that number (1-based), as a newer parse's claim does.
	supersedeAt int
	// states are what the next claims find, claimed once they are used up; newer is what the swap says of the release.
	states []claimState
	newer  bool
}

func newMemGenerations(live ...string) *memGenerations {
	return &memGenerations{live: live, liveGen: 1, next: 1, pending: map[int64][]string{}, retired: map[int64]bool{}}
}

func (m *memGenerations) claim(context.Context, ParseArgs, rows.IndexRef, string) (int64, claimState, error) {
	m.calls = append(m.calls, "claim")
	if len(m.states) > 0 {
		state := m.states[0]
		m.states = m.states[1:]
		return 0, state, nil
	}
	m.next++
	m.pending[m.next] = nil
	return m.next, claimed, nil
}

func (m *memGenerations) later(context.Context, ParseArgs) error {
	m.calls = append(m.calls, "later")
	return nil
}

func (m *memGenerations) batch(_ context.Context, _ ParseArgs, gen int64, b *batch, _, _ []string, c parseCursor) (bool, error) {
	m.calls = append(m.calls, "batch")
	if m.supersedeAt > 0 && len(m.cursors)+1 == m.supersedeAt {
		m.retired[gen] = true
	}
	if m.retired[gen] {
		return false, nil
	}
	if b.arg.Generation != gen {
		return false, fmt.Errorf("a batch of generation %d carries %d", gen, b.arg.Generation)
	}
	m.pending[gen] = append(m.pending[gen], b.arg.Paths...)
	m.cursors = append(m.cursors, c)
	m.seenLive = append(m.seenLive, append([]string(nil), m.live...))
	return true, nil
}

func (m *memGenerations) swap(_ context.Context, _ ParseArgs, _ rows.IndexRef, gen int64, _ parseCursor) (bool, bool, error) {
	m.calls = append(m.calls, "swap")
	if m.retired[gen] {
		return false, false, nil
	}
	m.retired[m.liveGen] = true
	m.live, m.liveGen = m.pending[gen], gen
	delete(m.pending, gen)
	return true, m.newer, nil
}

func (m *memGenerations) retire(_ context.Context, _ ParseArgs, gen int64) error {
	m.calls = append(m.calls, "retire")
	m.retired[gen] = true
	return nil
}

func (m *memGenerations) drop(context.Context, ParseArgs) error {
	m.calls = append(m.calls, "drop")
	for gen := range m.retired {
		delete(m.pending, gen)
	}
	return nil
}

// packagesIndex is a Packages index of n paragraphs; the paragraph bad (1-based) does not read when it is above 0.
func packagesIndex(n, bad int) []byte {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if i == bad {
			b.WriteString(" a continuation line without a field\n\n")
			continue
		}
		fmt.Fprintf(&b, "Package: p%d\nVersion: 1.0-1\nArchitecture: amd64\nFilename: pool/main/p/p%d_1.0-1_amd64.deb\nSize: 10\nSHA256: %s\n\n", i, i, sha)
	}
	return []byte(b.String())
}

// parseOf writes a generation of the index as the job (its ID) or, with job "", as a parse outside it.
func parseOf(ctx context.Context, m *memGenerations, body []byte, limit int, job string) (parsed, again bool, err error) {
	j := &RemoteJobs{gens: m, BatchRows: 2, MaxParagraphs: limit}
	a := ParseArgs{RepoID: 1, Dir: "dists/stable", Path: "main/binary-amd64/Packages"}
	return j.writeGeneration(ctx, a, rows.IndexRef{Path: a.Path, File: a.Path, SHA256: sha256.Sum256(body)}, body, job)
}

// TestR_DEB_023_ANewGenerationIsWrittenInBatchesAndSwappedInOnce: the parse commits the rows of a new generation in batches of its own
// and swaps the generation in once at the end; until the swap a reader sees the earlier generation's rows, after it the new ones, and
// the earlier generation's rows are dropped. Each batch ends at a paragraph and names the paragraphs its batches cover, the cursor a
// resumed parse continues at (Q-DEB-175, H-742, H-746). Milliseconds, five paragraphs.
func TestR_DEB_023_ANewGenerationIsWrittenInBatchesAndSwappedInOnce(t *testing.T) {
	m := newMemGenerations("pool/old.deb")
	parsed, again, err := parseOf(context.Background(), m, packagesIndex(5, 0), 0, "job")
	if err != nil || !parsed || again {
		t.Fatalf("parsed %v, again %v, %v", parsed, again, err)
	}
	if got := strings.Join(m.calls, " "); got != "claim batch batch batch swap drop" {
		t.Errorf("the calls: %s", got)
	}
	for i, seen := range m.seenLive {
		if strings.Join(seen, " ") != "pool/old.deb" {
			t.Errorf("after batch %d a reader saw %v, want the earlier generation", i+1, seen)
		}
	}
	if len(m.live) != 5 || m.live[4] != "pool/main/p/p5_1.0-1_amd64.deb" || m.liveGen != 2 {
		t.Errorf("live after the swap: generation %d %v", m.liveGen, m.live)
	}
	if want := []int64{2, 4, 5}; len(m.cursors) != 3 || m.cursors[0].Paragraphs != want[0] || m.cursors[1].Paragraphs != want[1] ||
		m.cursors[2].Paragraphs != want[2] || m.cursors[2].Entries != 5 {
		t.Errorf("the cursors: %+v", m.cursors)
	}
	if !m.retired[1] {
		t.Error("the earlier generation is not retired")
	}
}

// TestR_DEB_023_AFailureMidParseLeavesTheEarlierGeneration: a paragraph that does not read, a crossed bound and a cancelled run each end
// the parse after some batches committed; the generation is retired and its rows dropped, nothing is swapped, and the earlier generation
// stays what a reader sees. A parse a newer one superseded stops at its next batch, swaps nothing and asks for another round (Q-DEB-176).
// Milliseconds, five paragraphs.
func TestR_DEB_023_AFailureMidParseLeavesTheEarlierGeneration(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      []byte
		limit     int
		supersede int
		cancel    bool
		calls     string
		want      error
	}{
		{name: "a paragraph that does not read", body: packagesIndex(5, 4), calls: "claim batch retire drop", want: errors.New("does not read")},
		{name: "a crossed bound", body: packagesIndex(5, 0), limit: 3, calls: "claim batch retire drop", want: errTooMany},
		{name: "a cancelled run", body: packagesIndex(5, 0), cancel: true, calls: "claim retire drop", want: context.Canceled},
		{name: "superseded by a newer parse", body: packagesIndex(5, 0), supersede: 2, calls: "claim batch batch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMemGenerations("pool/old.deb")
			m.supersedeAt = tc.supersede
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancel {
				cancel()
			}
			parsed, again, err := parseOf(ctx, m, tc.body, tc.limit, "job")
			if parsed || again != (tc.supersede > 0) {
				t.Errorf("the parse reports parsed %v, again %v", parsed, again)
			}
			switch {
			case tc.want == nil && err != nil:
				t.Errorf("err = %v, want none", err)
			case tc.want != nil && (err == nil || !strings.Contains(err.Error(), tc.want.Error())):
				t.Errorf("err = %v, want %v", err, tc.want)
			case tc.want != nil && !errors.Is(tc.want, context.Canceled) && !jobs.IsPermanent(err):
				t.Errorf("err = %v is not permanent", err)
			}
			if got := strings.Join(m.calls, " "); got != tc.calls {
				t.Errorf("the calls: %s, want %s", got, tc.calls)
			}
			if strings.Join(m.live, " ") != "pool/old.deb" || m.liveGen != 1 {
				t.Errorf("live: generation %d %v, want the earlier one", m.liveGen, m.live)
			}
			if len(m.pending) != 0 && tc.supersede == 0 {
				t.Errorf("the failed generation's rows stay: %v", m.pending)
			}
		})
	}
}

// TestR_DEB_023_ASecondParseOfAnIndexYieldsWaitsOrStartsOver: a run of the job that meets a parse of the same file outside the job writes
// nothing and leaves a job for later; a parse outside the job, whose caller reads the rows next, waits for the swap of the one it meets
// and parses nothing then. A release that was replaced before the claim or before the swap asks for another round, and the generation that
// was swapped stays (Q-DEB-176). About 0.3 s, one wait.
func TestR_DEB_023_ASecondParseOfAnIndexYieldsWaitsOrStartsOver(t *testing.T) {
	for _, tc := range []struct {
		name, job     string
		states        []claimState
		newer         bool
		calls         string
		parsed, again bool
	}{
		{name: "the job yields", job: "job", states: []claimState{claimBusy}, calls: "claim later"},
		{name: "a parse outside the job waits", states: []claimState{claimBusy, claimUpToDate}, calls: "claim claim"},
		{name: "a release replaced before the claim", job: "job", states: []claimState{claimOutdated}, calls: "claim", again: true},
		{name: "a release replaced before the swap", job: "job", newer: true, calls: "claim batch swap drop", parsed: true, again: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMemGenerations("pool/old.deb")
			m.states, m.newer = tc.states, tc.newer
			parsed, again, err := parseOf(context.Background(), m, packagesIndex(2, 0), 0, tc.job)
			if err != nil || parsed != tc.parsed || again != tc.again {
				t.Errorf("parsed %v, again %v, %v, want %v, %v", parsed, again, err, tc.parsed, tc.again)
			}
			if got := strings.Join(m.calls, " "); got != tc.calls {
				t.Errorf("the calls: %s, want %s", got, tc.calls)
			}
		})
	}
}
