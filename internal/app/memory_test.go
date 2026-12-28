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
)

func TestMemoryLimit(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(before) })

	t.Run("R-HA-036 without GOMEMLIMIT the Go memory limit is runtime.memory_limit_ratio times runtime.memory_limit_bytes", func(t *testing.T) {
		debug.SetMemoryLimit(math.MaxInt64)
		l, src := applyMemoryLimit(config.Runtime{MemoryLimitRatio: 0.85, MemoryLimitBytes: 1 << 30}, nil)
		ratio := 0.85
		if want := int64(ratio * (1 << 30)); l != want || debug.SetMemoryLimit(-1) != want || src != "runtime.memory_limit_bytes" {
			t.Fatalf("limit %d from %q, runtime %d", l, src, debug.SetMemoryLimit(-1))
		}
	})
	t.Run("R-HA-036 an explicit GOMEMLIMIT wins and is left as the runtime read it", func(t *testing.T) {
		debug.SetMemoryLimit(300 << 20)
		l, src := applyMemoryLimit(config.Runtime{MemoryLimitRatio: 0.85, MemoryLimitBytes: 1 << 30}, []string{"GOMEMLIMIT=300MiB"})
		if l != 300<<20 || debug.SetMemoryLimit(-1) != 300<<20 || src != "GOMEMLIMIT" {
			t.Fatalf("limit %d from %q", l, src)
		}
		debug.SetMemoryLimit(math.MaxInt64)
		if l, _ := applyMemoryLimit(config.Runtime{MemoryLimitRatio: 0.85, MemoryLimitBytes: 1 << 30}, []string{"GOMEMLIMIT=off"}); l != 0 {
			t.Fatalf("GOMEMLIMIT=off gave a limit of %d", l)
		}
	})
	t.Run("R-HA-036 without a known container limit nothing is set", func(t *testing.T) {
		debug.SetMemoryLimit(math.MaxInt64)
		if l, src := applyMemoryLimit(config.Runtime{MemoryLimitRatio: 0.85}, nil); l != 0 || src != "" || debug.SetMemoryLimit(-1) != math.MaxInt64 {
			t.Fatalf("limit %d from %q", l, src)
		}
	})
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
		budgets, ratio := cacheBudgets(loadCfg(t, "web", baseEnv(t, nil)).Config), 0.85
		if budgets != 813694976 { // the default budgets: 256 + 128 + 128 + 256 + 8 MiB
			t.Errorf("the default cache budgets are %d bytes, want 776 MiB", budgets)
		}
		if retained, low, over := retainedAtLowWater(budgets, int64(ratio*(1280<<20))); !over || retained != 880803840 || low != 798595481 {
			t.Errorf("1280 MiB: retained %d, low-water mark %d, over %t; want over", retained, low, over)
		}
		if _, low, over := retainedAtLowWater(budgets, int64(ratio*(2<<30))); over || low != 1277752770 {
			t.Errorf("2 GiB, the chart's limit of a serving pod: low-water mark %d, over %t; want below", low, over)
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
