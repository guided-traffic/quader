//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// valkeyCLI runs valkey-cli as the default user inside a Valkey pod, over TLS (port 16379). The password
// is read in the pod from the environment the Valkey operator sets from the Secret.
func valkeyCLI(t testing.TB, podName string, args ...string) string {
	t.Helper()
	cmd := append([]string{
		"-n", cfg.namespace, "exec", podName, "-c", "valkey", "--", "sh", "-c",
		`exec valkey-cli --tls --cacert /tls/ca.crt -h 127.0.0.1 -p 16379 --no-auth-warning -a "$VALKEY_PASSWORD" "$@"`, "sh",
	}, args...)
	out, err := kubectl(cmd...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func valkeyPrimaryPod(t testing.TB) string {
	t.Helper()
	for _, p := range []string{"quader-valkey-0", "quader-valkey-1"} {
		if strings.HasPrefix(valkeyCLI(t, p, "role"), "master") {
			return p
		}
	}
	t.Fatal("no Valkey pod reports role master")
	return ""
}

// clonedReplica starts a pod from the packages Deployment's template with a mutation applied: a
// replica that joins the release, for the start-up cases of E0.12. The pod keeps the readiness
// probe, so its Ready condition is the answer of /readyz. Its component label is e2e-replica, which the
// profile's Valkey policy admits (deploy/dev/valkey.yaml); mutate may change the labels too.
func clonedReplica(t *testing.T, name string, mutate func(spec, labels map[string]any)) {
	t.Helper()
	raw := kn(t, "get", "deployment", "quader-packages", "-o", "json")
	var d map[string]any
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	tmpl := d["spec"].(map[string]any)["template"].(map[string]any)
	spec := tmpl["spec"].(map[string]any)
	delete(spec, "topologySpreadConstraints")
	spec["terminationGracePeriodSeconds"] = 20
	labels := tmpl["metadata"].(map[string]any)["labels"].(map[string]any)
	labels["app.kubernetes.io/component"] = "e2e-replica" // not selected by the Services or the PodDisruptionBudgets
	mutate(spec, labels)
	p := map[string]any{"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": name, "namespace": cfg.namespace, "labels": labels}, "spec": spec}
	b, _ := json.Marshal(p)
	f := filepath.Join(cfg.out, name+".json")
	if err := os.WriteFile(f, b, 0o600); err != nil {
		t.Fatal(err)
	}
	kn(t, "apply", "-f", f)
	// The pod ends the way a replica does (SIGTERM, the clean shutdown deletes its row) and the test waits until the
	// registry no longer lists it. A row of a serving role that lingers counts towards n, the replicas the fallback share of
	// every rate limit divides by (R-ARCH-034, Q-ARCH-45): the rows of this file, left to go stale, made n 4 instead of 2
	// for the test that followed (the transfer loop of E0.14 was refused at q=12 instead of 25 when its drain took the
	// Valkey primary).
	t.Cleanup(func() {
		_, _ = kubectl("-n", cfg.namespace, "delete", "pod", name, "--wait=true", "--timeout=2m")
		took := waitFor(t, "the registry to drop "+name, 2*time.Minute, 2*time.Second, func() bool {
			rs, err := replicas(adminToken(t))
			if err != nil {
				return false
			}
			for _, r := range rs {
				if r.Name == name {
					return false
				}
			}
			return true
		})
		t.Logf("%s is gone from the registry %s after its pod was deleted", name, took.Round(time.Second))
	})
}

func addEnv(spec map[string]any, name, value string) {
	c := spec["containers"].([]any)[0].(map[string]any)
	env, _ := c["env"].([]any)
	c["env"] = append(env, map[string]any{"name": name, "value": value})
}

// checkClientList is the connection check of E0.12: CLIENT LIST on the Valkey primary shows connections
// named quader:<pod>:<class> from every api, packages and worker pod, over TLS only, at most six per replica.
func checkClientList(t *testing.T) {
	t.Helper()
	primary := valkeyPrimaryPod(t)
	if got := valkeyCLI(t, primary, "config", "get", "port"); !strings.Contains(got, "\n0") {
		t.Errorf("the plaintext port of %s is not 0: %q", primary, got)
	}
	tlsPort := valkeyCLI(t, primary, "config", "get", "tls-port")
	t.Logf("%s: tls-port %s", primary, strings.ReplaceAll(strings.TrimSpace(tlsPort), "\n", " "))
	want := map[string]bool{}
	for _, p := range livePods(t, selQuader) {
		want[p.Name] = true
	}
	names := regexp.MustCompile(`name=quader:([^: ]+):(\S+)`)
	per := map[string]map[string]int{}
	for _, line := range strings.Split(valkeyCLI(t, primary, "client", "list"), "\n") {
		if m := names.FindStringSubmatch(line); m != nil {
			if per[m[1]] == nil {
				per[m[1]] = map[string]int{}
			}
			per[m[1]][m[2]]++
		}
	}
	t.Logf("connections per replica and class: %v", per)
	for pod := range want {
		n := 0
		for _, c := range per[pod] {
			n += c
		}
		if n == 0 {
			t.Errorf("no connection named quader:%s:… on %s", pod, primary)
		}
		if n > 6 {
			t.Errorf("%s holds %d connections, at most 6 allowed (R-ARCH-031)", pod, n)
		}
	}
	// A plaintext connection never gets an answer: the server has no plaintext port (port 0), and the TLS port
	// refuses a client that does not speak TLS.
	out, _ := kubectl("-n", cfg.namespace, "exec", primary, "-c", "valkey", "--", "sh", "-c", "valkey-cli -h 127.0.0.1 -p 16379 ping 2>&1 | head -1")
	if strings.TrimSpace(out) == "PONG" {
		t.Errorf("plaintext PING was answered on the TLS port 16379")
	}
}

func TestE12Valkey(t *testing.T) {
	t.Run("R-ARCH-031 R-ARCH-019 E0.12 CLIENT LIST on the primary shows quader:<pod>:… from every pod, TLS only, at most six per replica", checkClientList)

	t.Run("R-HA-056 R-HA-008 E0.12 a new replica with a wrong primary_name stays not ready and logs the cause", func(t *testing.T) {
		expectStuckWithCause(t, "quader-e2e-wrong-primary", func(t *testing.T, name string) {
			clonedReplica(t, name, func(spec, _ map[string]any) { addEnv(spec, "QUADER_VALKEY_SENTINEL_PRIMARY_NAME", "wrong-primary") })
		})
	})

	t.Run("R-HA-056 R-HA-008 E0.12 a new replica with a wrong password stays not ready and logs the cause", func(t *testing.T) {
		kn(t, "delete", "secret", "quader-e2e-valkey-wrong", "--ignore-not-found")
		kn(t, "create", "secret", "generic", "quader-e2e-valkey-wrong", "--from-literal=password=not-the-password")
		t.Cleanup(func() { _, _ = kubectl("-n", cfg.namespace, "delete", "secret", "quader-e2e-valkey-wrong") })
		expectStuckWithCause(t, "quader-e2e-wrong-password", func(t *testing.T, name string) {
			clonedReplica(t, name, func(spec, _ map[string]any) {
				for _, v := range spec["volumes"].([]any) {
					vol := v.(map[string]any)
					if vol["name"] == "secret-valkey" {
						vol["secret"].(map[string]any)["secretName"] = "quader-e2e-valkey-wrong"
					}
				}
			})
		})
	})

	t.Run("R-HA-056 R-HA-008 E0.12 with every Sentinel unreachable at its first start a new replica becomes ready after valkey.startup_answer_timeout, degraded valkey", func(t *testing.T) {
		// The replica holds its first readiness for the bound and then becomes ready degraded. The bound is set to 5 s
		// here instead of the default 30 s: what the case shows does not depend on its length, and the leg keeps its time.
		// The Sentinels are unreachable because the replica carries the component label vuln-scanner-grype, which the profile's
		// Valkey policy does not admit (Q-HA-344), so the case also shows that a scanner pod cannot reach a Sentinel. The
		// release's instance label is removed so that neither the scanner's Services, its PodDisruptionBudget nor the
		// chart's policy for the scanner select the replica; the Valkey policy reads name, serve and component only.
		clonedReplica(t, "quader-e2e-no-sentinel", func(spec, labels map[string]any) {
			labels["app.kubernetes.io/component"] = "vuln-scanner-grype"
			delete(labels, "app.kubernetes.io/instance")
			addEnv(spec, "QUADER_VALKEY_STARTUP_ANSWER_TIMEOUT", "5s")
		})
		var body string
		took := waitFor(t, "the replica to become ready", 3*time.Minute, 2*time.Second, func() bool {
			code, b := ops("quader-e2e-no-sentinel", "/readyz?verbose=1")
			body = b
			return code == 200
		})
		var r struct {
			Status   string   `json:"status"`
			Degraded []string `json:"degraded"`
		}
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatalf("readyz body %q: %v", body, err)
		}
		if len(r.Degraded) != 1 || r.Degraded[0] != "valkey" {
			t.Errorf(`readyz degraded = %v, want ["valkey"] (a pod with the scanner's component label must not reach Valkey); body %s`, r.Degraded, strings.TrimSpace(body))
		}
		t.Logf("ready after %s: %s", took.Round(time.Second), strings.TrimSpace(body))
	})
}

// inconclusiveValkey are the reasons a replica reports for a Valkey it could not reach. A rejected credential or an unknown
// primary name is only seen when a Sentinel or Valkey answers, and a replica holds its first readiness for that answer for
// valkey.startup_answer_timeout (30 s, R-HA-008). A replica whose attempts ran into their deadline for longer than that on a
// starved node (F-119; Test and Release 42885398204, before the wait existed: reason "timeout", ready after 29 s) is therefore
// ready by the specification, and the replica says nothing about the misconfiguration it was started with.
var inconclusiveValkey = []string{"timeout", "connecting", "no_sentinel"}

// expectStuckWithCause starts the replica (start) and shows that it does not become ready for 45 s while /readyz names valkey
// as failing, and finds the cause in its log. A replica that becomes ready with the Valkey check unreachable for one of the
// inconclusiveValkey reasons has not been able to see its misconfiguration: it is deleted and the case is run again with a new
// replica, up to three times, and fails if none of them could. A replica that becomes ready with any other state fails the test.
func expectStuckWithCause(t *testing.T, name string, start func(t *testing.T, name string)) {
	t.Helper()
	const attempts = 3
	var seen []string
	for i := 1; i <= attempts; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s-%d", name, i)
		}
		inconclusive := ""
		t.Run(fmt.Sprintf("attempt %d", i), func(t *testing.T) {
			start(t, n)
			inconclusive = stuckWithCause(t, n)
		})
		if inconclusive == "" {
			return
		}
		seen = append(seen, inconclusive)
		t.Logf("attempt %d: %s became ready with the Valkey check %q, which cannot tell the misconfiguration; trying with a new replica", i, n, inconclusive)
	}
	t.Fatalf("%d replicas became ready with the Valkey check unreachable (%v): none of them could see its misconfiguration", attempts, seen)
}

// stuckWithCause is one attempt of expectStuckWithCause. It returns the inconclusive reason when the replica became ready for it.
func stuckWithCause(t *testing.T, name string) (inconclusive string) {
	t.Helper()
	waitFor(t, name+" to run", 2*time.Minute, 2*time.Second, func() bool {
		code, _ := ops(name, "/healthz")
		return code == 200
	})
	deadline := time.Now().Add(45 * time.Second)
	var body string
	for time.Now().Before(deadline) {
		code, b := ops(name, "/readyz?verbose=1")
		body = b
		if code == 200 {
			var r struct {
				Checks map[string]struct {
					Reason string `json:"reason"`
				} `json:"checks"`
			}
			if err := json.Unmarshal([]byte(b), &r); err == nil && slices.Contains(inconclusiveValkey, r.Checks["valkey"].Reason) {
				return r.Checks["valkey"].Reason
			}
			t.Fatalf("%s became ready although valkey is misconfigured: %s", name, b)
		}
		time.Sleep(3 * time.Second)
	}
	if !strings.Contains(body, "valkey") {
		t.Errorf("/readyz of %s does not name valkey: %s", name, strings.TrimSpace(body))
	}
	logs := kn(t, "logs", name)
	_ = os.WriteFile(filepath.Join(cfg.out, name+".log"), []byte(logs), 0o644)
	var cause []string
	for _, l := range strings.Split(logs, "\n") {
		low := strings.ToLower(l)
		if strings.Contains(low, "valkey") && (strings.Contains(low, `"level":"error"`) || strings.Contains(low, `"level":"warn"`)) {
			cause = append(cause, l)
		}
	}
	if len(cause) == 0 {
		t.Errorf("the log of %s names no valkey warning or error", name)
	} else {
		t.Logf("%s readyz: %s", name, strings.TrimSpace(body))
		t.Logf("%s cause in the log (%d lines), first: %s", name, len(cause), cause[0])
	}
	return ""
}
