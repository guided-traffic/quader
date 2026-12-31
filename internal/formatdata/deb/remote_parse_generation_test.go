package deb

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/errs"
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
	// left is the generation a cut parse released, 0 for none; the next claim continues it at reached.
	left    int64
	reached int64
	// supersedeAt retires the parse's generation before its batch of that number (1-based), as a newer parse's claim does.
	supersedeAt int
	// failAt fails the batch of that number (1-based) as a database that went away does.
	failAt int
	// states are what the next claims find, claimed once they are used up; newer is what the swap says of the release.
	states []claimState
	newer  bool
}

func newMemGenerations(live ...string) *memGenerations {
	return &memGenerations{live: live, liveGen: 1, next: 1, pending: map[int64][]string{}, retired: map[int64]bool{}}
}

func (m *memGenerations) claim(context.Context, ParseArgs, rows.IndexRef, parseKind) (claim, claimState, error) {
	m.calls = append(m.calls, "claim")
	if len(m.states) > 0 {
		state := m.states[0]
		m.states = m.states[1:]
		return claim{}, state, nil
	}
	if m.left != 0 {
		c := claim{gen: m.left, from: m.reached}
		m.left = 0
		return c, claimed, nil
	}
	m.next++
	m.pending[m.next] = nil
	return claim{gen: m.next}, claimed, nil
}

func (m *memGenerations) later(context.Context, ParseArgs) error {
	m.calls = append(m.calls, "later")
	return nil
}

func (m *memGenerations) batch(ctx context.Context, _ ParseArgs, cl claim, b *batch, _, _ []string, c parseCursor) (bool, error) {
	m.calls = append(m.calls, "batch")
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if m.failAt > 0 && len(m.cursors)+1 == m.failAt {
		m.failAt = 0
		return false, errors.New("the connection is gone")
	}
	if m.supersedeAt > 0 && len(m.cursors)+1 == m.supersedeAt {
		m.retired[cl.gen] = true
	}
	if m.retired[cl.gen] {
		return false, nil
	}
	if b.arg.Generation != cl.gen {
		return false, fmt.Errorf("a batch of generation %d carries %d", cl.gen, b.arg.Generation)
	}
	m.pending[cl.gen] = append(m.pending[cl.gen], b.arg.Paths...)
	m.reached = c.Paragraphs
	m.cursors = append(m.cursors, c)
	m.seenLive = append(m.seenLive, append([]string(nil), m.live...))
	return true, nil
}

func (m *memGenerations) swap(_ context.Context, _ ParseArgs, _ rows.IndexRef, cl claim, _ parseCursor) (bool, bool, error) {
	m.calls = append(m.calls, "swap")
	if m.retired[cl.gen] {
		return false, false, nil
	}
	m.retired[m.liveGen] = true
	m.live, m.liveGen = m.pending[cl.gen], cl.gen
	delete(m.pending, cl.gen)
	return true, m.newer, nil
}

func (m *memGenerations) release(_ context.Context, _ ParseArgs, cl claim) error {
	m.calls = append(m.calls, "release")
	m.left = cl.gen
	return nil
}

func (m *memGenerations) retire(_ context.Context, _ ParseArgs, cl claim) error {
	m.calls = append(m.calls, "retire")
	m.retired[cl.gen] = true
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

// streamOf is an index file of body, whose stream fails with err after its first cutAt bytes when cutAt is above 0.
func streamOf(body []byte, cutAt int, err error) indexFile {
	return func(context.Context) (io.ReadCloser, error) {
		if cutAt == 0 {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
		return io.NopCloser(io.MultiReader(bytes.NewReader(body[:cutAt]), iotest.ErrReader(err))), nil
	}
}

// parseOf writes a generation of the index as a parse of the kind.
func parseOf(ctx context.Context, m *memGenerations, body []byte, tuning ParseTuning, kind parseKind) (parsed, again bool, err error) {
	return parseFile(ctx, m, body, streamOf(body, 0, nil), tuning, kind)
}

func parseFile(ctx context.Context, m *memGenerations, body []byte, file indexFile, tuning ParseTuning, kind parseKind) (parsed, again bool, err error) {
	tuning.BatchRows = 2
	j := &RemoteJobs{gens: m, Tuning: tuning}
	a := ParseArgs{RepoID: 1, Dir: "dists/stable", Path: "main/binary-amd64/Packages"}
	return j.writeGeneration(ctx, a, rows.IndexRef{Path: a.Path, File: a.Path, SHA256: sha256.Sum256(body)}, file, kind, 1)
}

// TestR_DEB_023_ANewGenerationIsWrittenInBatchesAndSwappedInOnce: the parse commits the rows of a new generation in batches of its own
// and swaps the generation in once at the end; until the swap a reader sees the earlier generation's rows, after it the new ones, and
// the earlier generation's rows are dropped. Each batch ends at a paragraph and names the paragraphs its batches cover, the cursor a
// resumed parse continues at (Q-DEB-175, H-742). Milliseconds, five paragraphs.
func TestR_DEB_023_ANewGenerationIsWrittenInBatchesAndSwappedInOnce(t *testing.T) {
	m := newMemGenerations("pool/old.deb")
	parsed, again, err := parseOf(context.Background(), m, packagesIndex(5, 0), ParseTuning{}, parseInJob)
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

// TestR_DEB_023_AFailureMidParseLeavesTheEarlierGeneration: a paragraph that does not read, a crossed bound and a damaged stored copy
// each end the parse after some batches committed; the generation is retired and its rows dropped, nothing is swapped, and the earlier generation
// stays what a reader sees. A parse a newer one superseded stops at its next batch, swaps nothing and asks for another round (Q-DEB-176).
// Milliseconds, five paragraphs.
func TestR_DEB_023_AFailureMidParseLeavesTheEarlierGeneration(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      []byte
		limit     int
		supersede int
		damaged   bool
		calls     string
		want      error
	}{
		{name: "a paragraph that does not read", body: packagesIndex(5, 4), calls: "claim batch retire drop", want: errors.New("does not read")},
		{name: "a crossed bound", body: packagesIndex(5, 0), limit: 3, calls: "claim batch retire drop", want: errTooMany},
		{name: "a damaged stored copy", body: packagesIndex(5, 0), damaged: true, calls: "claim batch retire drop", want: errDamagedIndex},
		{name: "superseded by a newer parse", body: packagesIndex(5, 0), supersede: 2, calls: "claim batch batch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMemGenerations("pool/old.deb")
			m.supersedeAt = tc.supersede
			file := streamOf(tc.body, 0, nil)
			if tc.damaged {
				file = streamOf(tc.body, len(tc.body)*7/10, errs.E(errs.Unavailable, errs.CodeBlobUnreadable, "damaged"))
			}
			parsed, again, err := parseFile(context.Background(), m, tc.body, file, ParseTuning{MaxParagraphs: tc.limit}, parseInJob)
			if parsed || again != (tc.supersede > 0) {
				t.Errorf("the parse reports parsed %v, again %v", parsed, again)
			}
			switch {
			case tc.want == nil && err != nil:
				t.Errorf("err = %v, want none", err)
			case tc.want != nil && (err == nil || !strings.Contains(err.Error(), tc.want.Error())):
				t.Errorf("err = %v, want %v", err, tc.want)
			case tc.want != nil && !tc.damaged && !jobs.IsPermanent(err):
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
		name          string
		kind          parseKind
		states        []claimState
		newer         bool
		calls         string
		parsed, again bool
	}{
		{name: "the job yields", kind: parseInJob, states: []claimState{claimBusy}, calls: "claim later"},
		{name: "a parse outside the job waits", kind: parseInPass, states: []claimState{claimBusy, claimUpToDate}, calls: "claim claim"},
		{name: "a release replaced before the claim", kind: parseInJob, states: []claimState{claimOutdated}, calls: "claim", again: true},
		{name: "a release replaced before the swap", kind: parseInJob, newer: true, calls: "claim batch swap drop", parsed: true, again: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMemGenerations("pool/old.deb")
			m.states, m.newer = tc.states, tc.newer
			parsed, again, err := parseOf(context.Background(), m, packagesIndex(2, 0), ParseTuning{}, tc.kind)
			if err != nil || parsed != tc.parsed || again != tc.again {
				t.Errorf("parsed %v, again %v, %v, want %v, %v", parsed, again, err, tc.parsed, tc.again)
			}
			if got := strings.Join(m.calls, " "); got != tc.calls {
				t.Errorf("the calls: %s, want %s", got, tc.calls)
			}
		})
	}
}

// TestR_DEB_023_ACutParseIsContinuedAtItsCursor: a run that is cancelled, a stream of the store that breaks and a database that goes away
// leave the generation with what it read, and the next parse of the file writes only the paragraphs after the cursor into the same
// generation; the swapped rows and counts are those of a parse that was never cut. Milliseconds, seven paragraphs.
func TestR_DEB_023_ACutParseIsContinuedAtItsCursor(t *testing.T) {
	body := packagesIndex(7, 0)
	third := bytes.Index(body, []byte("Package: p4\n"))
	for _, tc := range []struct {
		name string
		file indexFile
		// cancelAt cancels the run after the batch that reaches that paragraph; failAt fails the batch of that number.
		cancelAt int64
		failAt   int
		first    string
		// from is the cursor the first run leaves; second is what the next run writes.
		from   int64
		second string
	}{
		{name: "a drain between two batches", cancelAt: 4, first: "claim batch batch release", from: 4, second: "claim batch batch swap drop"},
		{
			name: "a stream that breaks keeps the rows since the last batch", file: streamOf(body, third+5, errors.New("connection reset")),
			first: "claim batch batch release", from: 3, second: "claim batch batch swap drop",
		},
		{name: "a database that goes away", failAt: 2, first: "claim batch batch release", from: 2, second: "claim batch batch batch swap drop"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMemGenerations("pool/old.deb")
			m.failAt = tc.failAt
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			file := tc.file
			if file == nil {
				file = streamOf(body, 0, nil)
			}
			parsed, again, err := parseFile(ctx, m, body, file, ParseTuning{AfterBatch: func(_ context.Context, _ string, n int64) {
				if n == tc.cancelAt {
					cancel()
				}
			}}, parseInPass)
			if err == nil || parsed || again || jobs.IsPermanent(err) {
				t.Fatalf("the cut run: parsed %v, again %v, %v", parsed, again, err)
			}
			if got := strings.Join(m.calls, " "); got != tc.first || m.reached != tc.from || m.liveGen != 1 {
				t.Fatalf("the cut run's calls: %s with the cursor at %d, want %s at %d", got, m.reached, tc.first, tc.from)
			}
			m.calls = nil
			parsed, _, err = parseOf(context.Background(), m, body, ParseTuning{}, parseInPass)
			if err != nil || !parsed {
				t.Fatalf("the next run: parsed %v, %v", parsed, err)
			}
			if got := strings.Join(m.calls, " "); got != tc.second {
				t.Errorf("the next run's calls: %s, want %s", got, tc.second)
			}
			if last := m.cursors[len(m.cursors)-1]; len(m.live) != 7 || m.live[0] != "pool/main/p/p1_1.0-1_amd64.deb" || m.live[6] != "pool/main/p/p7_1.0-1_amd64.deb" ||
				last.Paragraphs != 7 || last.Entries != 7 || m.liveGen != 2 {
				t.Errorf("live: generation %d %v, the cursor %+v", m.liveGen, m.live, last)
			}
		})
	}
}

// TestR_DEB_023_WhoContinuesAPendingGeneration: a parse takes a pending generation of its file over when its writer let it go, when no
// batch of it committed for a minute, and, for the job and a mirror's pass, when the last writer was of the same kind, since two of a
// kind never run at once; it waits for any other writer and gives up a generation of another file. No I/O.
func TestR_DEB_023_WhoContinuesAPendingGeneration(t *testing.T) {
	for _, tc := range []struct {
		name     string
		sameFile bool
		writer   string
		alive    bool
		kind     parseKind
		want     pendingState
	}{
		{"released", true, "", true, parseInPass, pendingContinued},
		{"a killed pass, met by the next one at once", true, "pass:01", true, parseInPass, pendingContinued},
		{"a killed job, met by the next one at once", true, "job:01", true, parseInJob, pendingContinued},
		{"written by the job now", true, "job:01", true, parseInPass, pendingBusy},
		{"written by a pass now", true, "pass:01", true, parseInJob, pendingBusy},
		{"two reads of two people", true, "read:01", true, parseInRead, pendingBusy},
		{"stopped a minute ago", true, "job:01", false, parseInPass, pendingContinued},
		{"another file, released", false, "", false, parseInPass, pendingSuperseded},
		{"another file, still written", false, "job:01", true, parseInPass, pendingSuperseded},
	} {
		if got := pendingFor(tc.sameFile, tc.writer, tc.alive, tc.kind); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestR_ARCH_028_AnIndexIsReadAsLongAsTheRunLasts: a run that ended inside a paragraph does not read the paragraph to its end.
func TestR_ARCH_028_AnIndexIsReadAsLongAsTheRunLasts(t *testing.T) {
	body := []byte("Package: p1\nDescription: d\n" + strings.Repeat(" "+strings.Repeat("x", 99)+"\n", 4000))
	ctx, end := context.WithCancel(t.Context())
	defer end()
	read := 0
	_, _, err := parseFile(ctx, newMemGenerations(), body, func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(iotest.OneByteReader(readerFunc(func(p []byte) (int, error) {
			end()
			n := copy(p, body[read:])
			read += n
			if n == 0 {
				return 0, io.EOF
			}
			return n, nil
		}))), nil
	}, ParseTuning{}, parseInJob)
	if !errors.Is(err, context.Canceled) || read > 1 {
		t.Fatalf("read %d of %d bytes: %v", read, len(body), err)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }
