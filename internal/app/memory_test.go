package app

import (
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
)

func TestMemoryLimit(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(before) })

	t.Run("R-ARCH-005 the kernel gate's budget is the container's limit less the Go memory limit, read from the replica's own cgroup", func(t *testing.T) {
		root := t.TempDir()
		for p, s := range map[string]string{
			"proc/self/cgroup":          "0::/\n",
			"sys/fs/cgroup/memory.max":  "1073741824\n",
			"sys/fs/cgroup/memory.stat": "anon 1\nsock 4096\nkernel 1024\n",
		} {
			p = filepath.Join(root, p)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		a := &App{cfg: &config.Config{}, o: Options{CgroupRoot: root}}
		a.cfg.Runtime.MemoryLimitBytes = 1 << 30
		goLimit := int64(912680550) // 0.85 of 1 GiB, the dev profile's packages pod
		read, budget, off := a.kernelGate(goLimit)
		if read == nil || off != "" || budget != 1<<30-goLimit {
			t.Fatalf("reader %v, budget %d, off %q; want a reader and %d", read != nil, budget, off, 1<<30-goLimit)
		}
		if n, err := read(); n != 5120 || err != nil {
			t.Fatalf("read %d, %v", n, err)
		}
		if read, _, off := a.kernelGate(1 << 30); read != nil || off == "" {
			t.Fatal("a Go limit that leaves the kernel nothing gave a kernel gate")
		}
		a.cfg.Runtime.MemoryLimitBytes = 256 << 20
		if read, _, off := a.kernelGate(goLimit / 4); read != nil || !strings.Contains(off, "not the replica's own") {
			t.Fatalf("a cgroup with another limit gave a kernel gate (%q)", off)
		}
	})
	t.Run("R-ARCH-005 full caches and the replica's own memory must stay below the heap gate's low-water mark", func(t *testing.T) {
		caches, ratio := budgetedCaches(t, loadCfg(t, "web", baseEnv(t, nil)).Config), 0.85
		budgets, _ := cacheBudgets(caches.Stats())
		if retained, low, over := retainedAtLowWater(budgets, int64(ratio*(1536<<20))); !over || retained != 1182793728 || low != 958314577 {
			t.Errorf("1536 MiB: retained %d, low-water mark %d, over %t; want over", retained, low, over)
		}
		if _, low, over := retainedAtLowWater(budgets, int64(ratio*(2<<30))); over || low != 1277752770 {
			t.Errorf("2 GiB, the chart's limit of a serving pod: low-water mark %d, over %t; want below", low, over)
		}
		// the check at the start, of a process that serves clients and of one that only runs jobs
		for role, want := range map[string]string{config.RoleWeb: "every request answers 503 server_busy", config.RoleWorker: "every job that reads fails"} {
			var log strings.Builder
			a := &App{log: slog.New(slog.NewTextHandler(&log, nil)), caches: caches, memGuard: &httpserver.MemoryGuard{}, goLimit: int64(ratio * (1536 << 20))}
			if role == config.RoleWeb {
				a.eps = []*endpointRuntime{{}}
			}
			a.checkCacheBudgets()
			if !strings.Contains(log.String(), "level=ERROR") || !strings.Contains(log.String(), want) || !strings.Contains(log.String(), "fixed_cache_bytes=301989888") {
				t.Errorf("%s with 1536 MiB: the log %s", role, log.String())
			}
			log.Reset()
			a.goLimit = int64(ratio * (2 << 30))
			a.checkCacheBudgets()
			if strings.Contains(log.String(), "level=ERROR") || !strings.Contains(log.String(), "cache_budget_bytes=1115684864") {
				t.Errorf("%s with 2 GiB: the log %s", role, log.String())
			}
		}
	})
	t.Run("R-HA-036 the 0.2 of the Go limit the memory slots leave must hold the replica's own 64 MiB", func(t *testing.T) {
		ratio := 0.85
		// 256 MiB at the default ratio leaves 43.5 MiB, the container of the old admission test (Q-ARCH-1073); 384 MiB leaves 65.3 MiB.
		if left, short, least := ownMemoryLeft(int64(ratio * (256 << 20))); !short || left != 45634027 || least != 335544320 {
			t.Errorf("256 MiB: %d left, short %t, least %d", left, short, least)
		}
		if left, short, _ := ownMemoryLeft(int64(ratio * (384 << 20))); short || left != 68451041 {
			t.Errorf("384 MiB: %d left, short %t", left, short)
		}
	})
	t.Run("R-HA-068 a malware scanner whose limit does not hold its slots says so at its start", func(t *testing.T) {
		for name, c := range map[string]struct {
			limit, ratio string
			slots        int
			kind         string
			want         bool
		}{
			"the chart's defaults":  {"1536MiB", "0.85", 2, config.ScannerKindClamav, false},
			"a slot more":           {"1536MiB", "0.85", 3, config.ScannerKindClamav, true},
			"a lower limit":         {"1GiB", "0.85", 2, config.ScannerKindClamav, true},
			"the least for two":     {"1431MiB", "0.85", 2, config.ScannerKindClamav, false},
			"another ratio":         {"1536MiB", "0.7", 2, config.ScannerKindClamav, true},
			"no known limit":        {"0", "0.85", 2, config.ScannerKindClamav, false},
			"another kind's limits": {"256MiB", "0.85", 2, config.ScannerKindFreshclam, false},
		} {
			debug.SetMemoryLimit(math.MaxInt64)
			var log strings.Builder
			a := &App{cfg: &config.Config{}, log: slog.New(slog.NewJSONHandler(&log, nil))}
			a.id.Role, a.cfg.Process.ScannerKind, a.cfg.Malware.Scanner.Slots = config.RoleScanner, c.kind, c.slots
			var size config.ByteSize
			if err := size.UnmarshalText([]byte(c.limit)); err != nil {
				t.Fatal(err)
			}
			ratio, err := strconv.ParseFloat(c.ratio, 64)
			if err != nil {
				t.Fatal(err)
			}
			a.cfg.Runtime = config.Runtime{MemoryLimitRatio: ratio, MemoryLimitBytes: size}
			if g := a.startMemoryGuard(t.Context()); g != nil {
				t.Fatalf("%s: a scanner has a memory guard", name)
			}
			if got := strings.Contains(log.String(), `"level":"ERROR"`); got != c.want {
				t.Errorf("%s: the log %s", name, log.String())
			}
			if name == "a lower limit" && (!strings.Contains(log.String(), `"need_bytes":1275068416`) || !strings.Contains(log.String(), `"least_memory_limit_bytes":1500080490`)) {
				t.Errorf("%s: the log %s", name, log.String())
			}
		}
	})
	t.Run("R-ARCH-005 a request may hold the download buffer, the object store's receive window and the overhead", func(t *testing.T) {
		c := &config.Config{}
		c.Storage.Download = config.StorageDownload{BufferSize: 256 << 10, HoldBack: 64 << 10}
		c.Storage.ObjectStore.HTTP.ReceiveWindow = 256 << 10
		if got := requestMemory(c); got != 640<<10 {
			t.Fatalf("request memory %d, want 640 KiB", got)
		}
	})
}
