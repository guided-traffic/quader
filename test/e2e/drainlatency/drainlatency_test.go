package drainlatency

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testdata/nightly-1216-drain-b-packages.log is the log of the packages replica that e2e (drain-load-b) evicted in the nightly of 2026-12-16,
// from 03:42:09 to 03:42:10.6 (its readiness flip at 03:42:10.225), a request line keeping only time, level, msg,
// replica, role, log, listener, handler, status and duration_ms: nine client requests (five before the flip), an object-store
// request of the replica's own ("log":"upstream") and the lines of the flip.

const ms = time.Millisecond

var t0 = time.Date(2026, 12, 16, 3, 42, 9, 0, time.UTC)

func readTestdata(t *testing.T) []Sample {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "nightly-1216-drain-b-packages.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := ReadPod(f)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestR_HA_059_AReplicasRequestsAreReadFromItsLog: every client request of the log is a sample that starts at its stamp less its
// duration, under the replica the line names; the replica's own object-store request, the lines of the flip and a request of the ops
// listener are not.
func TestR_HA_059_AReplicasRequestsAreReadFromItsLog(t *testing.T) {
	s := readTestdata(t)
	if len(s) != 9 {
		t.Fatalf("%d samples, want the 9 client requests: %+v", len(s), s)
	}
	first := s[0]
	if first.Replica != "quader-packages-7757758b95-xh4nc" || first.Took != 10027*time.Microsecond ||
		!first.At.Equal(t0.Add(time.Millisecond).Add(-10027*time.Microsecond)) {
		t.Errorf("the first request: %+v, want quader-packages-7757758b95-xh4nc from 03:42:08.990973 for 10.027ms", first)
	}
	ops := `{"time":"2026-12-16T03:42:09.500Z","msg":"request completed","replica":"quader-packages-x","log":"request","listener":"ops","duration_ms":1}` + "\n"
	if got, err := ReadPod(strings.NewReader(ops)); err != nil || len(got) != 0 {
		t.Errorf("a request of the ops listener: %+v %v, want none", got, err)
	}
}

// TestR_HA_059_TheTableOfADrainHoldsEachSecondOfEachReplicaInBothViews: k6's view and the replica's view of one second and replica
// share a row; a second where only one view has requests leaves the other's cells empty; the row "*" counts every replica; a request
// belongs to the second it started in, and those outside [from, to) are left out.
func TestR_HA_059_TheTableOfADrainHoldsEachSecondOfEachReplicaInBothViews(t *testing.T) {
	pod := readTestdata(t)
	k6 := []Sample{
		{At: t0.Add(100 * ms), Replica: "quader-packages-7757758b95-xh4nc", Took: 40 * ms},
		{At: t0.Add(900 * ms), Replica: "quader-packages-7757758b95-xh4nc", Took: 4500 * ms},
		{At: t0.Add(500 * ms), Replica: "quader-packages-7757758b95-6gx9m", Took: 30 * ms},
		{At: t0.Add(2 * time.Second), Replica: "quader-packages-7757758b95-6gx9m", Took: 20 * ms}, // outside [from, to)
	}
	rows := Table(k6, pod, t0.Add(-time.Second), t0.Add(2*time.Second))
	type cell struct {
		second  int
		replica string
	}
	got := map[cell]Row{}
	for _, r := range rows {
		got[cell{int(r.Second.Sub(t0) / time.Second), r.Replica}] = r
	}
	xh, gx := "quader-packages-7757758b95-xh4nc", "quader-packages-7757758b95-6gx9m"
	us := time.Microsecond
	for _, c := range []struct {
		cell
		k6, pod Stats
	}{
		// 03:42:08: the replica's first two requests started 9 and 2 ms before 03:42:09; k6 has none
		{cell{-1, xh}, Stats{}, Stats{N: 2, P50: 3972 * us, P99: 10027 * us, Max: 10027 * us}},
		{cell{-1, All}, Stats{}, Stats{N: 2, P50: 3972 * us, P99: 10027 * us, Max: 10027 * us}},
		// 03:42:09: k6's two requests to xh4nc (40 ms and 4.5 s), the replica's three of that second
		{cell{0, xh}, Stats{N: 2, P50: 40 * ms, P99: 4500 * ms, Max: 4500 * ms}, Stats{N: 3, P50: 142 * us, P99: 4177 * us, Max: 4177 * us}},
		{cell{0, gx}, Stats{N: 1, P50: 30 * ms, P99: 30 * ms, Max: 30 * ms}, Stats{}},
		{cell{0, All}, Stats{N: 3, P50: 40 * ms, P99: 4500 * ms, Max: 4500 * ms}, Stats{N: 3, P50: 142 * us, P99: 4177 * us, Max: 4177 * us}},
		// 03:42:10: the four requests the edge still sent after the flip
		{cell{1, xh}, Stats{}, Stats{N: 4, P50: 14883 * us, P99: 18109 * us, Max: 18109 * us}},
		{cell{1, All}, Stats{}, Stats{N: 4, P50: 14883 * us, P99: 18109 * us, Max: 18109 * us}},
	} {
		r, ok := got[c.cell]
		if !ok {
			t.Errorf("no row for %+v", c.cell)
			continue
		}
		if r.K6 != c.k6 || r.Pod != c.pod {
			t.Errorf("%+v: k6 %+v pod %+v, want %+v %+v", c.cell, r.K6, r.Pod, c.k6, c.pod)
		}
	}
	if len(rows) != 7 {
		t.Errorf("%d rows, want 7: 03:42:08 xh4nc and *, 03:42:09 xh4nc, 6gx9m and *, 03:42:10 xh4nc and * (6gx9m's request at 03:42:11 is outside): %+v", len(rows), rows)
	}
	for i := 1; i < len(rows); i++ {
		if rows[i].Second.Before(rows[i-1].Second) || rows[i].Second.Equal(rows[i-1].Second) && rows[i].Replica < rows[i-1].Replica {
			t.Errorf("rows %d and %d are out of order: %+v %+v", i-1, i, rows[i-1], rows[i])
		}
	}
}

// TestR_HA_059_TheTableIsWrittenAsCSV: the header names the views' columns, a view without a request in a second has a count of 0
// and empty cells, durations are whole milliseconds.
func TestR_HA_059_TheTableIsWrittenAsCSV(t *testing.T) {
	var b strings.Builder
	rows := []Row{
		{Second: t0, Replica: All, K6: Stats{N: 3, P50: 40 * ms, P99: 4500 * ms, Max: 4500 * ms}, Pod: Stats{N: 4, P50: 3972 * time.Microsecond, P99: 4177 * time.Microsecond, Max: 4177 * time.Microsecond}},
		{Second: t0, Replica: "quader-packages-7757758b95-6gx9m", K6: Stats{N: 1, P50: 30 * ms, P99: 30 * ms, Max: 30 * ms}},
	}
	if err := WriteCSV(&b, rows); err != nil {
		t.Fatal(err)
	}
	want := "unix_s,utc,replica,k6_n,k6_p50_ms,k6_p99_ms,k6_max_ms,pod_n,pod_p50_ms,pod_p99_ms,pod_max_ms\n" +
		"1797392529,03:42:09,*,3,40,4500,4500,4,3,4,4\n" +
		"1797392529,03:42:09,quader-packages-7757758b95-6gx9m,1,30,30,30,0,,,\n"
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

// TestR_HA_059_TheP99OfAWindowOfSamples: the p99 of the samples that started in [from, to), and their number.
func TestR_HA_059_TheP99OfAWindowOfSamples(t *testing.T) {
	var s []Sample
	for i := range 200 {
		took := 10 * ms
		if i >= 198 {
			took = 900 * ms
		}
		s = append(s, Sample{At: t0.Add(time.Duration(i) * 10 * ms), Took: took})
	}
	if p, n := P99(s, t0, t0.Add(2*time.Second)); p != 10*ms || n != 200 {
		t.Errorf("p99 %s of %d, want 10ms of 200", p, n)
	}
	if p, n := P99(s, t0.Add(time.Second), t0.Add(2*time.Second)); p != 900*ms || n != 100 {
		t.Errorf("p99 %s of %d, want 900ms of 100", p, n)
	}
	if p, n := P99(s, t0.Add(time.Hour), t0.Add(2*time.Hour)); p != 0 || n != 0 {
		t.Errorf("an empty window: %s of %d", p, n)
	}
}
