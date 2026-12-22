package ciworkflows

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// nightlyMinutes are the minutes of each lane job of performance.yml, from its first leg's start to its last leg's end, rounded up.
// The seven formats' jobs (format-terraform, -huggingface, -ollama, -helm, -maven, -pypi, -go) are measured in the nightly 49350391071
// (2026-12-14); the rest are the longer of the nightlies 47638922542 (2026-12-06) and 48069772257 (2026-12-08). A new lane job writes
// its own here from a nightly or a dispatch of its sets (Q-ARCH-545). docs-search-index is an estimate until its first nightly: the
// index build took 3.6 to 5.5 minutes in Docker on an M1 Ultra (docs/developer/docs-search.md), plus the model's download and the
// builds of the indexer and the check. format-rpm's 11 are format-deb's, the leg of the same shape (a fresh cluster, a stub, a client pod
// per official image, a set of a minute or two), format-apk's 10 are format-pypi's 9 and a minute for its three client images,
// format-conda's 10 are format-pypi's 9 and a minute for loading its one client image of 669 MB, format-cargo's 9 are format-pypi's, a
// set of one client image of about the same size, format-composer's 8 are format-cargo's with a client image a quarter of its size,
// format-rubygems' 8 and format-conan's 8 are format-composer's and format-pub's 9 are format-cargo's, each a client image of about the
// same size, until a nightly writes their own. format-cran's 10 are derived from its set measured on a local kind cluster
// (docs/developer/test-cost.md section 122) until a nightly writes its own, and format-vsx's 9 from its set measured the same way
// (section 127), and format-hex's 9 the same way (section 146). format-maven's 15
// are the 14 measured and a minute for sbt's case (SBT-5, docs/developer/test-cost.md section 58) until a nightly writes its own.
var nightlyMinutes = map[string]int{
	"docs-search-index": 12,
	"e2e-npm":           150, "e2e-nuget": 110,
	"e2e": 38, "npm-ha-soak": 40, "e2e-edge": 28, "e2e-drain-pooler": 24,
	"e2e-vuln": 34, "e2e-backup": 28, "e2e-oci": 19, "format-oci": 20, "format-deb": 11, "format-ansible": 15, "format-npm": 24,
	"format-terraform": 10, "format-huggingface": 8, "format-ollama": 8, "format-pypi": 9,
	"format-helm": 9, "format-go": 6, "format-maven": 15, "format-rpm": 11, "format-apk": 10,
	"format-conda": 10, "format-rubygems": 8, "format-conan": 8,
	"format-cargo": 9, "format-composer": 8, "format-pub": 9, "format-cran": 10, "format-vsx": 9,
	"format-hex": 9,
}

// perfJobs run after the lanes, alone on the large class (Q-ARCH-325).
var perfJobs = []string{"latency", "vuln-perf"}

// hasALargeLeg: the job runs on the large class, or one row of its matrix does.
func hasALargeLeg(j job) bool {
	if j.RunsOn == "large" {
		return true
	}
	if !strings.Contains(j.RunsOn, "matrix.runner") {
		return false
	}
	var walk func(n *yaml.Node) bool
	walk = func(n *yaml.Node) bool {
		for i := 0; i+1 < len(n.Content); i++ {
			if n.Kind == yaml.MappingNode && i%2 == 0 && n.Content[i].Value == "runner" && n.Content[i+1].Value == "large" {
				return true
			}
		}
		return slices.ContainsFunc(n.Content, walk)
	}
	return walk(&j.Strategy)
}

// nightlyLanes are the chains of the nightly's lane jobs, each from its first job to its last (a lane job needs at most one other
// and at most one other needs it), and the lane jobs.
func nightlyLanes(t *testing.T, w workflow) (lanes [][]string, lane []string) {
	t.Helper()
	for name, j := range w.Jobs {
		if hasALargeLeg(j) && !slices.Contains(perfJobs, name) {
			lane = append(lane, name)
		}
	}
	slices.Sort(lane)
	prev := map[string]string{}
	next := map[string]string{}
	for _, name := range lane {
		for _, n := range needsOf(w.Jobs[name]) {
			if !slices.Contains(lane, n) {
				continue
			}
			if p, ok := prev[name]; ok {
				t.Errorf("%s needs the lane jobs %s and %s: a lane job waits for one predecessor", name, p, n)
			}
			if s, ok := next[n]; ok {
				t.Errorf("%s and %s both need %s: two lane jobs after one start a fourth lane", s, name, n)
			}
			prev[name], next[n] = n, name
		}
	}
	for _, name := range lane {
		if _, ok := prev[name]; ok {
			continue
		}
		var chain []string
		for c := name; c != ""; c = next[c] {
			chain = append(chain, c)
		}
		lanes = append(lanes, chain)
	}
	return lanes, lane
}

// The nightly runs its large legs in three lanes, one per node of the class (Q-ARCH-431), and every lane job has its minutes.
func TestTheNightlyRunsItsLargeLegsInThreeLanes(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)["performance.yml"]
	lanes, all := nightlyLanes(t, w)
	if len(lanes) != 3 {
		t.Errorf("the nightly runs %d lanes, want 3: %v", len(lanes), lanes)
	}
	for _, name := range all {
		if _, ok := nightlyMinutes[name]; !ok {
			t.Errorf("the lane job %s has no minutes in nightlyMinutes: write them from a nightly or a dispatch of its sets", name)
		}
	}
	for name := range nightlyMinutes {
		if !slices.Contains(all, name) {
			t.Errorf("nightlyMinutes names %s, which is no lane job of performance.yml", name)
		}
	}
}

// A format's set makes no night longer: a lane that runs one ends no later than the longest lane without one, so the next format's
// set goes into the lane that ends first; when none has room, the night needs a fourth lane, which is the owner's runners
// (Q-ARCH-545).
func TestAFormatsSetLengthensNoNight(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)["performance.yml"]
	type sum struct {
		jobs         []string
		minutes      int
		holdsAFormat bool
	}
	var sums []sum
	longestWithout := 0
	lanes, _ := nightlyLanes(t, w)
	for _, l := range lanes {
		s := sum{jobs: l}
		for _, name := range l {
			s.minutes += nightlyMinutes[name]
			if slices.ContainsFunc(setsOfJob(w.Jobs[name]), func(set string) bool { return slices.Contains(e2eFormats, set) }) {
				s.holdsAFormat = true
			}
		}
		if !s.holdsAFormat {
			longestWithout = max(longestWithout, s.minutes)
		}
		sums = append(sums, s)
	}
	if longestWithout == 0 {
		t.Fatal("every lane runs a format's set: the bound is the longest lane without one")
	}
	for _, s := range sums {
		if s.holdsAFormat && s.minutes > longestWithout {
			t.Errorf("the lane %v holds %d minutes, more than the %d of the longest lane without a format's set", s.jobs, s.minutes, longestWithout)
		}
	}
}

// The perf jobs start after every lane job has ended, vuln-perf after latency, so neither shares the class with a kind leg of the
// night or with the other (Q-ARCH-325). They wait for each lane's last job, which waits for the rest of its lane, so a new format's
// job joins no list of theirs.
func TestThePerfJobsStartAfterEveryLane(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)["performance.yml"]
	ancestors := func(name string) map[string]bool {
		seen := map[string]bool{}
		var walk func(string)
		walk = func(n string) {
			for _, p := range needsOf(w.Jobs[n]) {
				if !seen[p] {
					seen[p] = true
					walk(p)
				}
			}
		}
		walk(name)
		return seen
	}
	latency, vulnPerf := ancestors("latency"), ancestors("vuln-perf")
	if !vulnPerf["latency"] {
		t.Error("vuln-perf does not wait for latency")
	}
	_, all := nightlyLanes(t, w)
	for _, name := range all {
		if !latency[name] {
			t.Errorf("latency does not wait for the lane job %s", name)
		}
		if !vulnPerf[name] {
			t.Errorf("vuln-perf does not wait for the lane job %s", name)
		}
	}
}
