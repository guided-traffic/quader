package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// An event is n things that happened at one moment: a request, a growth of a counter between two samples.
type event struct {
	t time.Time
	n float64
}

// busiestWindow is the highest sum of the events inside any window of the width, its start included and its end not.
func busiestWindow(evs []event, width time.Duration) float64 {
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].t.Before(evs[j].t) })
	top, sum, lo := 0.0, 0.0, 0
	for _, e := range evs {
		sum += e.n
		for e.t.Sub(evs[lo].t) >= width {
			sum -= evs[lo].n
			lo++
		}
		top = max(top, sum)
	}
	return top
}

// busiestMean is the highest mean, over any window of the width, of the records in progress at each whole second. A log shorter
// than the width is averaged over the whole width, so a short burst never counts as a long one.
func busiestMean(rs []rec, width time.Duration) float64 {
	perSecond := map[int64]float64{}
	for _, r := range rs {
		first := r.start().Unix()
		if r.start().Nanosecond() > 0 {
			first++ // the first whole second the record saw
		}
		for s := first; time.Unix(s, 0).Before(r.Time); s++ {
			perSecond[s]++
		}
	}
	evs := make([]event, 0, len(perSecond))
	for s, n := range perSecond {
		evs = append(evs, event{time.Unix(s, 0), n})
	}
	return busiestWindow(evs, width) / width.Seconds()
}

// mostNames is the highest number of different names inside any window of the width.
func mostNames(rs []rec, name func(rec) string, width time.Duration) int {
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].Time.Before(rs[j].Time) })
	in := map[string]int{}
	top, lo := 0, 0
	for _, r := range rs {
		in[name(r)]++
		for r.Time.Sub(rs[lo].Time) >= width {
			n := name(rs[lo])
			if in[n]--; in[n] == 0 {
				delete(in, n)
			}
			lo++
		}
		top = max(top, len(in))
	}
	return top
}

// repoOf is the repository a request's path names, as project/repository, or "" for a path of none.
func repoOf(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	seg := strings.Split(strings.TrimPrefix(path, "/"), "/")
	switch {
	case len(seg) >= 3 && (seg[0] == "v2" || seg[0] == "files"):
		seg = seg[1:]
	case len(seg) >= 4 && seg[0] == "api" && seg[1] != "v1":
		seg = seg[2:]
	default:
		return ""
	}
	return seg[0] + "/" + seg[1]
}

// samples are the growths of the counters hack/bastion-measure/healthy.sh samples, by series. A line of the file is
// round<TAB>unix seconds<TAB>pod<TAB>series<TAB>value. Round 0 is the state before the run; a pod or a series that first shows in
// a later round started at 0 in the run. What a pod counted after its last sample is lost, at most one interval of it.
type samples map[string][]event

func readSamples(file string) (samples, error) {
	f, err := os.Open(file) //nolint:gosec // the samples of the measurement, named by the caller
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	out, last := samples{}, map[string]float64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		if len(p) != 5 {
			continue
		}
		at, err1 := strconv.ParseFloat(p[1], 64)
		v, err2 := strconv.ParseFloat(p[4], 64)
		if err1 != nil || err2 != nil {
			return nil, errors.New("not a sample: " + sc.Text())
		}
		key := p[2] + "\t" + p[3]
		grown := v - last[key]
		if grown < 0 {
			grown = v // the container started again
		}
		last[key] = v
		if p[0] != "0" && grown != 0 {
			out[p[3]] = append(out[p[3]], event{time.UnixMilli(int64(at * 1000)), grown})
		}
	}
	return out, sc.Err()
}

// of are the growths of every series of a metric that carries all the labels, each written label="value".
func (s samples) of(metric string, labels ...string) []event {
	var out []event
next:
	for series, evs := range s {
		if !strings.HasPrefix(series, metric+"{") {
			continue
		}
		for _, l := range labels {
			if !strings.Contains(series, "{"+l) && !strings.Contains(series, ","+l) {
				continue next
			}
		}
		out = append(out, evs...)
	}
	return out
}

func total(evs []event) float64 {
	t := 0.0
	for _, e := range evs {
		t += e.n
	}
	return t
}

// refusedCheckBytes is the length of a check's answer for a credential that cannot be used: the subject alone. No other answer has
// it, and nothing else of the main installation tells one from another: token.rejected is written once a token and hour.
func refusedCheckBytes() (int64, error) {
	b, err := iface.Marshal(iface.CheckAnswer{Subject: iface.Subject{Kind: iface.SubjectInvalid}})
	return int64(len(b)) + 1, err // and the line's end
}

// refusedCredential reports whether a forward carried a credential the main installation refused: its record names no caller and
// no method, as an anonymous one's does, and only the reason tells.
func refusedCredential(r rec) bool { return r.Status == 401 && r.DenyReason == "invalid_token" }

// windowed is what a run's records and samples say, one field per measure of docs/developer/bastion.md.
type windowed struct {
	Label        string             `json:"label"`
	Seconds      float64            `json:"seconds"`
	Peers        map[string]int     `json:"forwardsByPeer"`
	Forwards     map[string]int     `json:"forwardsByStatus"`
	Anonymous5m  float64            `json:"anonymousForwards5m"`
	Anonymous1h  float64            `json:"anonymousForwards1h"`
	Checks5m     float64            `json:"checks5m"`
	Checks1h     float64            `json:"checks1h"`
	Both5m       float64            `json:"anonymousAndChecks5m"`
	Both1h       float64            `json:"anonymousAndChecks1h"`
	Checks5mByM  float64            `json:"checks5mByMetric"`
	OfCeiling5m  float64            `json:"anonymousAndChecks5mOfCeiling"`
	OfCeiling1h  float64            `json:"anonymousAndChecks1hOfCeiling"`
	Bytes        float64            `json:"bytesByMetric"`
	BytesRecords float64            `json:"bytesByRecords"`
	Bytes10m     float64            `json:"bytes10m"`
	OfThroughput float64            `json:"bytes10mOfThroughput"`
	InFlight5m   float64            `json:"inFlight5mMean"`
	OfSlots      float64            `json:"inFlight5mOfSlots"`
	InFlightPeak int                `json:"inFlightPeak"`
	Invalid10m   float64            `json:"invalidChecks10m"`
	InvalidShare float64            `json:"invalidChecksShare"`
	Invalid      int                `json:"invalidChecks"`
	Names10m     int                `json:"undistributedNames10m"`
	Names10mPod  int                `json:"undistributedNames10mOneReplica"`
	Refused10m   float64            `json:"credentialRefusals10m"`
	Unlisted     float64            `json:"unlisted"`
	Refusals     map[string]float64 `json:"refusalsByReason"`
	Filled       float64            `json:"bytesIntoFills"`
	Streamed     float64            `json:"bytesServedFromMain"`
	EdgeAtLeast  float64            `json:"bytesTheBastionDidNotReadAtLeast"`
	EdgeAtMost   float64            `json:"bytesTheBastionDidNotReadAtMost"`
	Large        int                `json:"forwardsAbove1MiB"`
	PerLarge     float64            `json:"bytesNotReadPerLargeForwardAtMost"`
	Largest      int64              `json:"largestForwardBytes"`
}

type figuresOf struct {
	rate, burst, hour, slots, throughput float64
}

// windows sums one run of hack/bastion-measure/healthy.sh: every main/*.log below the directory and its samples.tsv.
func windows(args []string) error {
	fs := flag.NewFlagSet("windows", flag.ContinueOnError)
	dir := fs.String("dir", "", "the run's directory: main/<pod>.log and samples.tsv")
	label := fs.String("label", "", "the run's name")
	reg := fs.String("registration", "", "the registration the run drove")
	distributed := fs.String("distributed", "", "comma-separated project/repository the registration distributes")
	var fig figuresOf
	fs.Float64Var(&fig.rate, "rate", 100, "the anonymous ceiling a second")
	fs.Float64Var(&fig.burst, "burst", 2000, "the anonymous ceiling's burst")
	fs.Float64Var(&fig.hour, "hour", 36000, "the anonymous ceiling an hour")
	fs.Float64Var(&fig.slots, "slots", 64, "the slots")
	fs.Float64Var(&fig.throughput, "throughput", 200_000_000, "the throughput in bytes a second")
	if err := fs.Parse(args); err != nil {
		return err
	}
	logs, err := filepath.Glob(filepath.Join(*dir, "main", "*.log"))
	if err != nil {
		return err
	}
	if len(logs) == 0 {
		return errors.New("no main/*.log in " + *dir)
	}
	byPod := map[string][]rec{}
	for _, l := range logs {
		rs, err := readRecs(l, time.Time{}, time.Now().Add(24*time.Hour), "")
		if err != nil {
			return err
		}
		byPod[filepath.Base(l)] = ofBastion(rs)
	}
	sm, err := readSamples(filepath.Join(*dir, "samples.tsv"))
	if err != nil {
		return err
	}
	refusedCheck, err := refusedCheckBytes()
	if err != nil {
		return err
	}
	w := sum(byPod, refusedCheck, sm, *reg, strings.Split(*distributed, ","), fig)
	w.Label = *label
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

// ofBastion are a Bastion's requests among the records, each once: a log that is followed again after a break repeats its lines.
func ofBastion(rs []rec) []rec {
	seen := map[string]bool{}
	var out []rec
	for _, r := range rs {
		key := r.TraceID + r.Time.String() + r.Path
		if !strings.HasPrefix(r.UserAgent, "quader-bastion/") || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}

func sum(byPod map[string][]rec, refusedCheck int64, sm samples, reg string, distributed []string, fig figuresOf) windowed {
	w := windowed{Peers: map[string]int{}, Forwards: map[string]int{}, Refusals: map[string]float64{}}
	known := map[string]bool{"": true}
	for _, d := range distributed {
		known[d] = true
	}
	var (
		anonymous, checks, refused, invalid []event
		served, unknown                     []rec
		first, last                         time.Time
	)
	for _, rs := range byPod {
		var here []rec
		for _, r := range rs {
			if first.IsZero() || r.start().Before(first) {
				first = r.start()
			}
			if r.Time.After(last) {
				last = r.Time
			}
			one := event{r.start(), 1}
			if strings.HasPrefix(r.Path, "/api/v1/bastion/") {
				if mainKind(r) == "check" {
					checks = append(checks, one)
					if r.Status == 200 && r.ResponseBytes == refusedCheck {
						invalid = append(invalid, one)
					}
				}
				continue
			}
			served = append(served, r)
			w.Peers[r.PeerAddr]++
			w.Forwards[strconv.Itoa(r.Status)]++
			w.BytesRecords += float64(r.ResponseBytes)
			w.Largest = max(w.Largest, r.ResponseBytes)
			if r.ResponseBytes > 1<<20 {
				w.Large++
			}
			bare := r.PrincipalType == "anonymous" && !refusedCredential(r)
			if bare && mainKind(r) != "token" {
				anonymous = append(anonymous, one)
			}
			if refusedCredential(r) {
				refused = append(refused, one)
			}
			if (r.Status == 404 || r.Status == 401 && bare) && !known[repoOf(r.Path)] {
				here = append(here, r)
			}
		}
		w.Names10mPod = max(w.Names10mPod, mostNames(here, func(r rec) string { return repoOf(r.Path) }, 10*time.Minute))
		unknown = append(unknown, here...)
	}
	w.Seconds = math.Round(last.Sub(first).Seconds())
	both := append(append([]event{}, anonymous...), checks...)
	w.Anonymous5m, w.Anonymous1h = busiestWindow(anonymous, 5*time.Minute), busiestWindow(anonymous, time.Hour)
	w.Checks5m, w.Checks1h = busiestWindow(checks, 5*time.Minute), busiestWindow(checks, time.Hour)
	w.Both5m, w.Both1h = busiestWindow(both, 5*time.Minute), busiestWindow(both, time.Hour)
	w.OfCeiling5m, w.OfCeiling1h = round3(w.Both5m/(fig.rate*300+fig.burst)), round3(w.Both1h/fig.hour)

	b := `bastion="` + reg + `"`
	w.Checks5mByM = busiestWindow(sm.of("quader_bastion_interface_requests_total", b, `operation="check"`), 5*time.Minute)
	bytes := sm.of("quader_bastion_forwarded_bytes_total", b)
	w.Bytes, w.Bytes10m = total(bytes), busiestWindow(bytes, 10*time.Minute)
	w.OfThroughput = round3(w.Bytes10m / (fig.throughput * 600))
	w.InFlight5m, w.InFlightPeak = round3(busiestMean(served, 5*time.Minute)), peak(served)
	w.OfSlots = round3(w.InFlight5m / fig.slots)

	w.Invalid, w.Invalid10m = len(invalid), busiestWindow(invalid, 10*time.Minute)
	if len(checks) > 0 {
		w.InvalidShare = round3(float64(len(invalid)) / float64(len(checks)))
	}
	w.Names10m = mostNames(unknown, func(r rec) string { return repoOf(r.Path) }, 10*time.Minute)
	w.Refused10m = busiestWindow(refused, 10*time.Minute)
	w.Unlisted = total(sm.of("quader_bastion_forwarded_requests_total", b, `egress="unlisted"`))
	for series, evs := range sm {
		if strings.HasPrefix(series, "quader_bastion_refused_requests_total{") && strings.Contains(series, b) {
			w.Refusals[labelOf(series, "reason")] += total(evs)
		}
	}
	// What the Bastion read from the main installation: into its cache, and past it to a caller. A fill that streams to its caller
	// counts in both, so what it read lies between the larger of the two and their sum.
	w.Filled = total(sm.of("quader_bastion_fill_bytes_total", `source="main"`))
	w.Streamed = total(sm.of("quader_bastion_bytes_served_total", `source="main"`))
	w.EdgeAtLeast, w.EdgeAtMost = max(0, w.Bytes-w.Filled-w.Streamed), max(0, w.Bytes-max(w.Filled, w.Streamed))
	if w.Large > 0 {
		w.PerLarge = math.Round(w.EdgeAtMost / float64(w.Large))
	}
	return w
}

func labelOf(series, name string) string {
	_, rest, _ := strings.Cut(series, name+`="`)
	v, _, _ := strings.Cut(rest, `"`)
	return v
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
