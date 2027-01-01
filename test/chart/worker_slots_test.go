//go:build chart

package chart_test

import (
	"fmt"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The slots of the workers' long queues (architecture.md R-ARCH-016, Q-HA-584): worker.slots is what the pods read as
// jobs.workers.<queue>, and a maximum the memory limit of a worker cannot hold, beside the malware checks of the scanner's fleet
// (Q-HA-8270) and the builder of the Bastions' catalogues (Q-BAS-166520), is refused at render time.
func TestR_ARCH_016_WorkerSlots(t *testing.T) {
	t.Parallel()
	workers := func(t *testing.T, sets ...string) map[string]any {
		t.Helper()
		_, docs := render(t, required(), sets...)
		var cfg map[string]any
		for _, d := range ofKind(docs, "ConfigMap") {
			for _, v := range at(d, "data").(map[string]any) {
				var c map[string]any
				if s, ok := v.(string); ok && yaml.Unmarshal([]byte(s), &c) == nil && at(c, "jobs", "workers") != nil {
					cfg = c
				}
			}
		}
		w, _ := at(cfg, "jobs", "workers").(map[string]any)
		return w
	}
	t.Run("the values are jobs.workers of the long queues, the other queues stay with config", func(t *testing.T) {
		t.Parallel()
		if got := fmt.Sprint(workers(t)); got != "map[contents:4 downloads:4 index:2 mirror:2]" {
			t.Errorf("the defaults: %s", got)
		}
		if got := fmt.Sprint(workers(t, "worker.slots.downloads=6", "worker.slots.contents=2", "config.jobs.workers.default=3")); got != "map[contents:2 default:3 downloads:6 index:2 mirror:2]" {
			t.Errorf("set: %s", got)
		}
	})
	t.Run("a second place for the same number and a number below one are refused", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"config.jobs.workers.downloads=6"}, "config.jobs.workers.downloads is managed by the chart", "worker.slots")
		renderFails(t, required(), []string{"worker.slots.mirror=0"}, "minimum")
	})
	t.Run("more slots than the memory limit holds are refused", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"worker.slots.downloads=9"},
			"worker.resources.limits.memory (1792Mi) holds 1523 MiB", "need up to 1662 MiB", "downloads 9 × 46", "malware 10 × 30 + 2 × 160", "default 4 × 32",
			"raise the limit to at least 1956Mi, lower worker.slots or the malware scanner's replicas, or switch this check off with worker.slotsMemoryCheck: false")
		render(t, required(), "worker.slots.downloads=9", "worker.resources.limits.memory=1956Mi")
		renderFails(t, required(), []string{"worker.resources.limits.memory=1Gi"}, "holds 870 MiB", "need up to 1432 MiB", "at least 1685Mi")
		render(t, required(), "worker.resources.limits.memory=1685Mi")
	})
	t.Run("the malware checks count with the scanner's fleet, the scanner a rollout runs beside it included, where they run", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"worker.resources.limits.memory=1Gi", "malwareScannerClamav.strategy.type=Recreate"}, "need up to 1312 MiB", "malware 6 × 30 + 2 × 160")
		renderFails(t, required(), []string{"malwareScannerClamav.replicaCount=6"}, "need up to 1912 MiB", "malware 26 × 30 + 2 × 160", "at least 2250Mi")
		render(t, required(), "malwareScannerClamav.replicaCount=6", "worker.resources.limits.memory=2250Mi")
		fleet := []string{"malwareScannerClamav.autoscaling.enabled=true", "malwareScannerClamav.autoscaling.maxReplicas=3", "config.malware.scanner.slots=1"}
		renderFails(t, required(), append(fleet, "worker.slots.contents=8"), "need up to 1592 MiB", "malware 6 × 30 + 2 × 160")
		render(t, required(), "malwareScannerClamav.replicaCount=6", "config.malware.controller.max_in_flight=4") // 8 checks at most
		render(t, required(), "worker.slots.contents=8", "config.malware.enabled=false")
		pool := []string{"worker.pools[0].name=scans", "worker.pools[0].queues={malware}"}
		renderFails(t, required(), append(pool, "worker.pools[0].resources.limits.memory=804Mi"), "worker.pools[scans].resources.limits.memory", "need up to 684 MiB", "malware 10 × 30 + 2 × 160", "at least 805Mi")
		renderFails(t, required(), append(pool, "malwareScannerClamav.replicaCount=24"), "worker.pools[scans].resources.limits.memory", "need up to 3324 MiB", "malware 98 × 30 + 2 × 160")
	})
	t.Run("a Deployment counts the queues it claims, and the slots its pool sets", func(t *testing.T) {
		t.Parallel()
		pool := []string{"worker.pools[0].name=load", "worker.pools[0].queues={downloads}", "worker.pools[0].extraEnv[0].name=QUADER_JOBS_WORKERS_DOWNLOADS"}
		render(t, required(), append(pool, "worker.pools[0].extraEnv[0].value=16", "worker.slots.contents=6")...)
		renderFails(t, required(), append(pool, "worker.pools[0].extraEnv[0].value=33"), "worker.pools[load].resources.limits.memory", "downloads 33 × 46")
	})
	t.Run("the builder of the Bastions' catalogues counts where its queue is claimed", func(t *testing.T) {
		t.Parallel()
		pool := []string{"worker.pools[0].name=rest", "worker.pools[0].queues={default}", "worker.resources.limits.memory=1535Mi"}
		render(t, required(), pool...)
		renderFails(t, required(), append(pool, "worker.pools[0].resources.limits.memory=225Mi"),
			"worker.pools[rest].resources.limits.memory", "need up to 192 MiB", "default 4 × 32", "at least 226Mi")
	})
	t.Run("the check switched off renders, and the notes name each worker its limit is too small for", func(t *testing.T) {
		t.Parallel()
		const warning = "the memory check of these workers is off"
		small := []string{"worker.slots.downloads=9", "worker.slotsMemoryCheck=false"}
		render(t, required(), small...)
		has := func(notes string, want ...string) {
			t.Helper()
			for _, w := range append(want, warning) {
				if !strings.Contains(notes, w) {
					t.Errorf("NOTES lacks %q:\n%s", w, notes)
				}
			}
		}
		has(notesOf(t, required(), small...), "quader-worker   needs 1662 MiB, its limit 1792Mi holds 1523 MiB; 1956Mi would fit   (worker.slotsMemoryCheck: false)")
		for _, sets := range [][]string{nil, {"worker.slotsMemoryCheck=false"}} { // on, and off where the limit holds the slots
			if notes := notesOf(t, required(), sets...); strings.Contains(notes, warning) {
				t.Errorf("%v: NOTES warns:\n%s", sets, notes)
			}
		}

		pool := []string{
			"worker.pools[0].name=load", "worker.pools[0].queues={downloads}",
			"worker.pools[0].extraEnv[0].name=QUADER_JOBS_WORKERS_DOWNLOADS", "worker.pools[0].extraEnv[0].value=33",
		}
		line := "quader-worker-load   needs 1582 MiB, its limit 1792Mi holds 1523 MiB; 1862Mi would fit"
		has(notesOf(t, required(), append(pool, "worker.slotsMemoryCheck=false")...), line+"   (worker.slotsMemoryCheck: false)")
		has(notesOf(t, required(), append(pool, "worker.pools[0].slotsMemoryCheck=false")...), line+"   (worker.pools[load].slotsMemoryCheck: false)")
		renderFails(t, required(), append(pool, "worker.slotsMemoryCheck=false", "worker.pools[0].slotsMemoryCheck=true"),
			"worker.pools[load].resources.limits.memory", "switch this check off with worker.pools[load].slotsMemoryCheck: false")
	})
	t.Run("the check of a serving role's memory has no switch", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"worker.slotsMemoryCheck=false", "packages.resources.limits.memory=256Mi"}, "packages.resources.limits.memory (256Mi)")
		renderFails(t, required(), []string{"packages.slotsMemoryCheck=false"}, "slotsMemoryCheck")
	})
}
