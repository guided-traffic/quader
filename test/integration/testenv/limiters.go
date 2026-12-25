package testenv

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The cluster limiters of R-ARCH-034 count in Valkey and, while it cannot be used, decide on a share of their budget per replica.
// On a stack without Valkey every refusal of one is a refusal of that fallback, so a test there that asserts a refusal proves the
// fallback where it means the cluster's count. The guard below fails such a test, and ExpectClusterLimiter makes a test on Valkey
// show that its refusal came from Valkey's count (Q-ARCH-1321).

// decisionsFamily is the family of the cluster limiters' decisions (kv.LimiterSet), limitsFamily the download limits' (R-LIM-019),
// whose engine counts in Valkey as well and on its share while Valkey cannot be used.
const (
	decisionsFamily = "quader_ratelimit_decisions_total"
	limitsFamily    = "quader_limits_decisions_total"
)

var metricLabel = regexp.MustCompile(`(\w+)="([^"]*)"`)

// series is one line of a metrics text: its family, labels and value.
type series struct {
	family string
	labels map[string]string
	value  float64
}

// parseSeries reads the lines of the families named from a metrics text.
func parseSeries(text string, families ...string) []series {
	var out []series
	for _, line := range strings.Split(text, "\n") {
		brace := strings.IndexByte(line, '{')
		end := strings.LastIndexByte(line, '}')
		if brace < 0 || end < brace {
			continue
		}
		family := line[:brace]
		found := false
		for _, f := range families {
			found = found || f == family
		}
		if !found {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(line[end+1:]), 64)
		if err != nil {
			continue
		}
		labels := map[string]string{}
		for _, m := range metricLabel.FindAllStringSubmatch(line[brace+1:end], -1) {
			labels[m[1]] = m[2]
		}
		out = append(out, series{family: family, labels: labels, value: v})
	}
	return out
}

// FallbackRefusals names what refused a request on a replica's share instead of Valkey's count in the metrics text of a replica of a
// stack without Valkey: each cluster limiter with a refusal of mode fallback, and each figure of the download limits that refused one,
// as limits.<figure> (their decisions carry no mode; without Valkey every one is the share's). The names are sorted and appear once.
func FallbackRefusals(text string) []string {
	seen := map[string]bool{}
	for _, s := range parseSeries(text, decisionsFamily, limitsFamily) {
		switch {
		case s.value <= 0:
		case s.family == decisionsFamily && s.labels["mode"] == "fallback" && s.labels["outcome"] == "refused":
			seen[s.labels["limiter"]] = true
		case s.family == limitsFamily && s.labels["outcome"] == "limited":
			seen["limits."+s.labels["figure"]] = true
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// fallbackRefused reads the replica's metrics once before it stops and returns what refused a request on its share, on a stack
// without Valkey that does not test the fallback (StackOptions.LimiterFallback); nil otherwise or when the metrics cannot be read.
func (r *Replica) fallbackRefused() []string {
	if r.stack.valkey || r.stack.limiterFallback {
		return nil
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, r.stack.Origin(r.OpsAddr())+"/metrics", nil)
	if err != nil {
		return nil
	}
	res, err := r.stack.client().Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		return nil
	}
	return FallbackRefusals(string(b))
}

// LimiterRefusals is the number of requests the cluster limiter refused in mode (cluster or fallback) on the stack's replicas that
// still run.
func (s *Stack) LimiterRefusals(tb testing.TB, limiter, mode string) float64 {
	tb.Helper()
	var n float64
	for _, r := range s.Replicas() {
		if r.stopped() {
			continue
		}
		for _, x := range parseSeries(r.Metrics(tb), decisionsFamily) {
			if x.labels["limiter"] == limiter && x.labels["mode"] == mode && x.labels["outcome"] == "refused" {
				n += x.value
			}
		}
	}
	return n
}

// ExpectClusterLimiter is called before a test sends what a cluster limiter is to refuse, and the function it returns after the
// refusal: that function fails tb unless the limiter refused at least one request from Valkey's count (mode cluster) in between, so
// a refusal that only the replica's share made (Valkey unused, a stack without it) does not pass (Q-ARCH-1321).
func (s *Stack) ExpectClusterLimiter(tb testing.TB, limiter string) func() {
	tb.Helper()
	before := s.LimiterRefusals(tb, limiter, "cluster")
	return func() {
		tb.Helper()
		if after := s.LimiterRefusals(tb, limiter, "cluster"); after <= before {
			tb.Errorf("the cluster limiter %s refused nothing from Valkey's count (%v refusals before, %v after, %v on the replicas' share): "+
				"the refusal the test saw was its fallback's", limiter, before, after, s.LimiterRefusals(tb, limiter, "fallback"))
		}
	}
}

// limitsRefusals is the number of requests the download limits refused (outcome limited) on the stack's replicas that still run, and
// whether one of them answers on its share (quader_ratelimit_fallback{limiter="limits"} 1).
func (s *Stack) limitsRefusals(tb testing.TB) (n float64, share bool) {
	tb.Helper()
	for _, r := range s.Replicas() {
		if r.stopped() {
			continue
		}
		text := r.Metrics(tb)
		for _, x := range parseSeries(text, limitsFamily) {
			if x.labels["outcome"] == "limited" {
				n += x.value
			}
		}
		share = share || MetricValue(text, `quader_ratelimit_fallback{limiter="limits"}`) == 1
	}
	return n, share
}

// ExpectClusterLimits is ExpectClusterLimiter for the download limits (R-LIM-019), whose decisions carry no mode: the function it
// returns fails tb unless they refused at least one request in between and no replica answers on its share afterwards.
func (s *Stack) ExpectClusterLimits(tb testing.TB) func() {
	tb.Helper()
	before, _ := s.limitsRefusals(tb)
	return func() {
		tb.Helper()
		after, share := s.limitsRefusals(tb)
		if after <= before || share {
			tb.Errorf("the download limits refused %v requests before and %v after, a replica on its share: %v: the refusal the test saw "+
				"was not decided on Valkey's count", before, after, share)
		}
	}
}

// AwaitLimits waits until every running replica of the stack decides with every change of the download limits made so far (a profile, a
// rule, a ceiling, the mode): its quader_limits_index_epoch reaches the epoch of the area limits in the database (Q-LIM-111). A replica
// that takes longer than a fixed sleep would still decide with the limits before the change.
func (s *Stack) AwaitLimits(tb testing.TB) {
	tb.Helper()
	want := s.Number(`SELECT epoch FROM cluster_epoch WHERE area = 'limits'`)
	for _, r := range s.Replicas() {
		if r.stopped() {
			continue
		}
		var got float64
		WaitForExplained(tb, r.Name+" to decide with the changed limits", 30*time.Second, func() bool {
			got = MetricValue(r.Metrics(tb), "quader_limits_index_epoch")
			return got >= float64(want)
		}, func() string {
			return "quader_limits_index_epoch is " + strconv.FormatFloat(got, 'f', -1, 64) + ", the area's epoch " + strconv.FormatInt(want, 10)
		})
	}
}
