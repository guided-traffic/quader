// Package drainlatency is the per-second latency table of a drain under load (R-HA-059, Q-HA-573): for each second and each
// packages replica, the requests k6 started in it as k6 timed them (from its own process, through the edge) and the client requests
// the replica's log stamps as arrived in it as the replica timed them (from its request log's middleware receiving the parsed request
// until the handler returned, internal/observability/requestlog.go). Read side by side, the two say where a slow second waited: in
// the replicas' handlers, or before and after them (the edge, the client, the wait for a CPU of a starved runner). It has no build
// tag so that the table is unit-tested without a cluster; the drain under load of test/e2e writes it into the artifacts.
package drainlatency

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"time"
)

// All is the replica of a row that counts every replica.
const All = "*"

var requestLine = []byte(`"log":"request"`)

// Sample is one request: when it started, the replica that answered it, and how long it took.
type Sample struct {
	At      time.Time
	Replica string
	Took    time.Duration
}

// ReadPod reads the client requests of one replica's log (the JSON lines of `kubectl logs`): every "log":"request" line of a
// listener other than ops (the kubelet's probes and the metrics). A request's start is its stamp, which the replica writes at the
// end, less its duration_ms; its replica is the line's own.
func ReadPod(r io.Reader) ([]Sample, error) {
	var out []Sample
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if !bytes.Contains(line, requestLine) {
			continue
		}
		var l struct {
			Time     time.Time `json:"time"`
			Replica  string    `json:"replica"`
			Listener string    `json:"listener"`
			Duration float64   `json:"duration_ms"`
		}
		if json.Unmarshal(line, &l) != nil || l.Listener == "ops" || l.Time.IsZero() {
			continue
		}
		took := time.Duration(math.Round(l.Duration * float64(time.Millisecond)))
		out = append(out, Sample{At: l.Time.Add(-took), Replica: l.Replica, Took: took})
	}
	return out, sc.Err()
}

// Stats are the requests of one view of one second and replica: their number and the 50th and 99th percentile and the longest
// of their durations.
type Stats struct {
	N             int
	P50, P99, Max time.Duration
}

// Row is one second (the requests that started in [Second, Second+1s)) of one replica, or of every replica (All).
type Row struct {
	Second  time.Time
	Replica string
	K6, Pod Stats
}

// Table is the rows of the requests that started in [from, to): one per second and replica that has a request in either view,
// and one per second for every replica together, by time and then replica.
func Table(k6, pod []Sample, from, to time.Time) []Row {
	type key struct {
		sec     int64
		replica string
	}
	views := [2]map[key][]time.Duration{{}, {}}
	for v, samples := range [2][]Sample{k6, pod} {
		for _, s := range samples {
			if s.At.Before(from) || !s.At.Before(to) {
				continue
			}
			sec := s.At.Unix()
			views[v][key{sec, s.Replica}] = append(views[v][key{sec, s.Replica}], s.Took)
			views[v][key{sec, All}] = append(views[v][key{sec, All}], s.Took)
		}
	}
	keys := map[key]bool{}
	for _, m := range views {
		for k := range m {
			keys[k] = true
		}
	}
	rows := make([]Row, 0, len(keys))
	for k := range keys {
		rows = append(rows, Row{Second: time.Unix(k.sec, 0).UTC(), Replica: k.replica, K6: stats(views[0][k]), Pod: stats(views[1][k])})
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].Second.Equal(rows[j].Second) {
			return rows[i].Second.Before(rows[j].Second)
		}
		return rows[i].Replica < rows[j].Replica
	})
	return rows
}

// P99 is the 99th percentile of the durations of the samples that started in [from, to), and their number.
func P99(samples []Sample, from, to time.Time) (time.Duration, int) {
	var d []time.Duration
	for _, s := range samples {
		if !s.At.Before(from) && s.At.Before(to) {
			d = append(d, s.Took)
		}
	}
	return percentile(d, 0.99), len(d)
}

// WriteCSV writes the rows with a header: the second as Unix seconds and its UTC time, the replica, then each view's count, p50,
// p99 and longest in milliseconds (empty for a view without a request in that second).
func WriteCSV(w io.Writer, rows []Row) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintln(bw, "unix_s,utc,replica,k6_n,k6_p50_ms,k6_p99_ms,k6_max_ms,pod_n,pod_p50_ms,pod_p99_ms,pod_max_ms")
	for _, r := range rows {
		fmt.Fprintf(bw, "%d,%s,%s,%s,%s\n", r.Second.Unix(), r.Second.Format("15:04:05"), r.Replica, cells(r.K6), cells(r.Pod))
	}
	return bw.Flush()
}

func cells(s Stats) string {
	if s.N == 0 {
		return "0,,,"
	}
	return fmt.Sprintf("%d,%d,%d,%d", s.N, s.P50.Milliseconds(), s.P99.Milliseconds(), s.Max.Milliseconds())
}

func stats(d []time.Duration) Stats {
	if len(d) == 0 {
		return Stats{}
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return Stats{N: len(d), P50: at(d, 0.5), P99: at(d, 0.99), Max: d[len(d)-1]}
}

// percentile is the e2e suite's: the sample at index (n-1)·p of the sorted samples, 0 for none. It sorts d.
func percentile(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return at(d, p)
}

// at is the sample at index (n-1)·p of sorted samples.
func at(sorted []time.Duration, p float64) time.Duration {
	return sorted[int(float64(len(sorted)-1)*p)]
}
