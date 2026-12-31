//go:build chart

package chart_test

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The minimal Docker Compose setup, deploy/compose: what it shares with the chart and the pins. Its quader.yaml is loaded by
// TestTheComposeSetupsConfigurationLoads (internal/config/compose_test.go).

func composeConf(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "compose", name))
	if err != nil {
		t.Fatal(err)
	}
	return confLines(string(b))
}

// TestR_HA_068_TheComposeSetupRunsTheChartsClamdConf: malware-scanner-clamav-clamd of the Compose setup runs deploy/compose/clamd.conf, the
// chart's clamd.conf with the default values line for line. A change of the chart's clamd.conf fails here until the copy follows.
func TestR_HA_068_TheComposeSetupRunsTheChartsClamdConf(t *testing.T) {
	t.Parallel()
	_, docs := render(t, required())
	chart := confLines(str(find(docs, "ConfigMap", "quader-clamd"), "data", "clamd.conf"))
	if got := composeConf(t, "clamd.conf"); !slices.Equal(got, chart) {
		t.Fatalf("deploy/compose/clamd.conf is not the chart's clamd.conf:\ncompose: %q\nchart:   %q", got, chart)
	}
}

// TestR_HA_068_TheOtherSetupsGiveTheMalwareScannerTheChartsMemory: where no chart checks it, the malware scanner's own container runs with
// the limit the chart gives it by default, and is told the same number: in the Compose setup and in the UI profile.
func TestR_HA_068_TheOtherSetupsGiveTheMalwareScannerTheChartsMemory(t *testing.T) {
	t.Parallel()
	_, docs := render(t, required())
	limit := str(container(malwarePod(t, docs), "quader"), "resources", "limits", "memory")
	mib, err := strconv.Atoi(strings.TrimSuffix(limit, "Mi"))
	if err != nil {
		t.Fatalf("the chart's limit %q", limit)
	}
	var compose map[string]any
	b, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "compose", "compose.yaml"))
	if err == nil {
		err = yaml.Unmarshal(b, &compose)
	}
	if err != nil {
		t.Fatal(err)
	}
	svc := at(compose, "services", "malware-scanner-clamav")
	if got := []string{str(svc, "mem_limit"), str(svc, "environment", "QUADER_RUNTIME_MEMORY_LIMIT_BYTES")}; got[0] != fmt.Sprintf("%dm", mib) || got[1] != strconv.Itoa(mib<<20) {
		t.Errorf("deploy/compose/compose.yaml gives the malware scanner %v, the chart %s", got, limit)
	}
	b, err = os.ReadFile(filepath.Join(repoRoot, "deploy", "ui-dev", "malware.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{fmt.Sprintf(`"$scanner-quader" "${secure[@]}" --memory %dm `, mib), fmt.Sprintf("QUADER_RUNTIME_MEMORY_LIMIT_BYTES=%d ", mib<<20)} {
		if !strings.Contains(string(b), want) {
			t.Errorf("deploy/ui-dev/malware.sh lacks %q, the chart's %s", want, limit)
		}
	}
}

// TestR_HA_036_TheComposeServersMemoryHoldsWhatItMayUse: the server of the Compose setup serves and runs every job in one process, which no
// chart checks. The chart judges it here: its limit as a packages pod's with the caches of quader.yaml, and what it leaves beside the full
// caches as a worker's with the job slots of quader.yaml and one malware scanner.
func TestR_HA_036_TheComposeServersMemoryHoldsWhatItMayUse(t *testing.T) {
	t.Parallel()
	load := func(name string) (m map[string]any) {
		b, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "compose", name))
		if err == nil {
			err = yaml.Unmarshal(b, &m)
		}
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	svc, conf := at(load("compose.yaml"), "services", "quader"), load("quader.yaml")
	limit, err := strconv.Atoi(strings.TrimSuffix(str(svc, "mem_limit"), "m"))
	if err != nil {
		t.Fatalf("the server's mem_limit %q is not in MiB", str(svc, "mem_limit"))
	}
	if got := str(svc, "environment", "QUADER_RUNTIME_MEMORY_LIMIT_BYTES"); got != strconv.Itoa(limit<<20) {
		t.Errorf("the server is told a limit of %s bytes, its container has %d", got, limit<<20)
	}

	b, err := os.ReadFile(filepath.Join(chartDir, "templates", "_validate_roles.tpl"))
	if err != nil {
		t.Fatal(err)
	}
	fixed := regexp.MustCompile(`\$fixedCaches := ([0-9]+)`).FindStringSubmatch(string(b))
	if fixed == nil {
		t.Fatal("_validate_roles.tpl has no $fixedCaches")
	}
	bytes, err := strconv.Atoi(fixed[1])
	if err != nil {
		t.Fatal(err)
	}
	caches := bytes >> 20
	var serving, working []string
	for _, k := range []struct {
		section, key string
		mib          int // the default
	}{{"cache", "rendition_bytes", 256}, {"cache", "reading_bytes", 128}, {"proxy", "metadata_cache_bytes", 128}, {"proxy", "merged_metadata_cache_bytes", 256}, {"proxy", "query_cache_bytes", 8}} {
		if v := str(conf, k.section, k.key); v != "" {
			if k.mib, err = strconv.Atoi(strings.TrimSuffix(v, "MiB")); err != nil {
				t.Fatalf("%s.%s %q is not in MiB", k.section, k.key, v)
			}
			serving = append(serving, fmt.Sprintf("config.%s.%s=%s", k.section, k.key, v))
		}
		caches += k.mib
	}
	slots, _ := at(conf, "jobs", "workers").(map[string]any)
	for queue, n := range slots {
		working = append(working, fmt.Sprintf("worker.slots.%s=%v", queue, n))
	}
	working = append(working, "malwareScannerClamav.replicaCount=1", "highAvailability.enforce=false")

	pods := func(mib int) (packages, worker []string) {
		beside := mib - int(math.Ceil(float64(caches)/0.85)) // what the full caches leave of the container
		return append([]string{fmt.Sprintf("packages.resources.limits.memory=%dMi", mib)}, serving...),
			append([]string{fmt.Sprintf("worker.resources.limits.memory=%dMi", beside)}, working...)
	}
	packages, worker := pods(limit)
	render(t, required(), packages...)
	render(t, required(), worker...)
	packages, worker = pods(512)
	renderFails(t, required(), packages, "packages.resources.limits.memory (512Mi) admits")
	renderFails(t, required(), worker, "worker.resources.limits.memory", "the jobs of its queues need up to")
}

// TestR_HA_069_TheComposeSetupRunsTheChartsFreshclamConf: malware-updater-freshclam-freshclam of the Compose setup runs
// deploy/compose/freshclam.conf, the chart's freshclam.conf with the default values line for line.
func TestR_HA_069_TheComposeSetupRunsTheChartsFreshclamConf(t *testing.T) {
	t.Parallel()
	_, docs := render(t, required())
	chart := confLines(str(find(docs, "ConfigMap", "quader-malware-updater-freshclam"), "data", "freshclam.conf"))
	if got := composeConf(t, "freshclam.conf"); !slices.Equal(got, chart) {
		t.Fatalf("deploy/compose/freshclam.conf is not the chart's freshclam.conf:\ncompose: %q\nchart:   %q", got, chart)
	}
}

// TestTheComposeSetupsSecretsAreLettersAndDigits: the function secret of deploy/compose/init.sh, run over random bytes that base64 writes
// with + and / alone, makes a secret of its full length whose characters are letters and digits, so that no program that is handed one
// reads it as an option. No other script of the setup maps base64 differently.
func TestTheComposeSetupsSecretsAreLettersAndDigits(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(repoRoot, "deploy", "compose")
	b, err := os.ReadFile(filepath.Join(dir, "init.sh"))
	if err != nil {
		t.Fatal(err)
	}
	function := regexp.MustCompile(`(?ms)^secret\(\) \{$.*?^\}$`).Find(b)
	if function == nil {
		t.Fatal("init.sh has no function secret")
	}
	bin, out := t.TempDir(), filepath.Join(t.TempDir(), "made", "secret")
	// head -c 15 /dev/urandom
	if err := os.WriteFile(filepath.Join(bin, "head"), []byte("#!/bin/sh\n[ \"$1 $2 $3\" = '-c 15 /dev/urandom' ] || exit 1\nfor i in 1 2 3 4 5; do printf '\\373\\377\\277'; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "-euc", string(function)+"\nsecret \"$OUT\" 15")
	cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "OUT=" + out}
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, said)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[A-Za-z0-9]{20}$`).Match(got) {
		t.Errorf("the secret is %q, want 20 letters and digits", got)
	}

	scripts, err := filepath.Glob(filepath.Join(dir, "*.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range scripts {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "'-_'") {
			t.Errorf("%s makes a secret that may begin with a dash", filepath.Base(f))
		}
	}
}

// TestTheComposeSetupPinsEachImageOnce: every image of deploy/compose/compose.yaml but Quader's own is a pin of tools/versions.env, tag
// and digest, so one version of each tool runs here and everywhere else; Quader's is the published image with a release as the default of
// QUADER_VERSION. The images the README gives to copy are pins as well.
func TestTheComposeSetupPinsEachImageOnce(t *testing.T) {
	t.Parallel()
	pins := map[string]string{}
	f, err := os.Open(filepath.Join(repoRoot, "tools", "versions.env"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok && strings.HasSuffix(k, "_IMAGE") {
			pins[v] = k
		}
	}
	b, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "compose", "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Services map[string]struct {
			Image string `yaml:"image"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	quader := regexp.MustCompile(`^docker\.io/guidedtraffic/quader:\$\{QUADER_VERSION:-v?[0-9]+\.[0-9]+\.[0-9]+@sha256:[a-f0-9]{64}\}$`)
	if len(c.Services) == 0 {
		t.Fatal("deploy/compose/compose.yaml names no service")
	}
	for name, s := range c.Services {
		switch {
		case quader.MatchString(s.Image):
		case pins[s.Image] != "":
		default:
			t.Errorf("service %s runs %q, which is neither Quader's image nor a pin of tools/versions.env", name, s.Image)
		}
	}
	// The README's services to copy (Trivy in place of Grype, R-VULN-057) name pins too, so that they move with them.
	readme, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "compose", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`(?m)^\s+image: (\S+)`).FindAllStringSubmatch(string(readme), -1) {
		if pins[m[1]] == "" {
			t.Errorf("deploy/compose/README.md names the image %q, which is not a pin of tools/versions.env", m[1])
		}
	}
}
