package app

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/malware/unpack"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability/health"
)

// requestOverhead is what a request holds besides a download's buffer and the
// object store's receive window: the connection, the goroutine stacks, the
// request and the object-store call. It is charged to every admitted request
// (Q-ARCH-328). 100 downloads of 5 and 8 MiB held open measured 623 to 642 KiB
// of live heap and stacks each on Linux against the 640 KiB charged; the garbage
// beside them is the Go limit's, so the charge stays (Q-ARCH-1072).
const requestOverhead = 128 << 10

// replicaOwnBytes is what a replica holds beside its requests and its caches: 61 to 67 MiB measured idle with the caches off
// (Q-ARCH-1072, Q-ARCH-1073), rounded down, so a limit it finds too small surely is. The memory slots take 0.8 of the Go limit, and the
// 0.2 they leave must hold it (Q-ARCH-1074). The chart's check of a serving pod's memory limit uses the same figure
// (deploy/helm/quader/templates/_validate_roles.tpl).
const replicaOwnBytes = 64 << 20

// ownMemoryLeft is what the memory slots leave of the Go limit for the replica itself, whether that is less than replicaOwnBytes, and the
// least Go limit that would hold it.
func ownMemoryLeft(goLimit int64) (left int64, short bool, least int64) {
	left = int64(0.2 * float64(goLimit))
	return left, left < replicaOwnBytes, int64(math.Ceil(replicaOwnBytes / 0.2))
}

// applyMemoryLimit applies R-HA-036: unless GOMEMLIMIT is set, the Go runtime's
// limit is runtime.memory_limit_ratio × runtime.memory_limit_bytes. It returns
// the limit in effect, 0 when none is known, and where it came from.
func applyMemoryLimit(rt config.Runtime, environ []string) (int64, string) {
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "GOMEMLIMIT="); ok && v != "" {
			if l := debug.SetMemoryLimit(-1); l != math.MaxInt64 {
				return l, "GOMEMLIMIT"
			}
			return 0, "GOMEMLIMIT"
		}
	}
	if rt.MemoryLimitBytes <= 0 {
		return 0, ""
	}
	l := rt.GoMemoryLimit()
	debug.SetMemoryLimit(l)
	return l, "runtime.memory_limit_bytes"
}

// retainedAtLowWater is what a replica keeps with full caches (its cache budgets and its own memory), the heap gate's low-water mark of
// the Go limit, and whether the first reaches the second: the live heap then never falls below the mark, so a closed gate never opens
// (Q-HA-508). The chart refuses the same values (deploy/helm/quader/templates/_validate_roles.tpl).
func retainedAtLowWater(budgets, goLimit int64) (retained, low int64, over bool) {
	retained, low = budgets+replicaOwnBytes, int64(httpserver.MemoryLowWater*float64(goLimit))
	return retained, low, retained >= low
}

// cacheBudgets is what the per-replica caches hold when they are full
// (Q-ARCH-243): the rendition cache, what the formats keep parsed of stored
// documents, the two metadata caches of the proxy and virtual engines and the
// cache of pass-through answers. The guard charges the
// bytes the caches hold now (cacheBytes); the budgets are the most they can
// hold, which the chart's check of the slots and the warning at start use.
func cacheBudgets(c *config.Config) int64 {
	return int64(c.Cache.RenditionBytes) + int64(c.Cache.ReadingBytes) + int64(c.Proxy.MetadataCacheBytes) +
		int64(c.Proxy.MergedMetadataCacheBytes) + int64(c.Proxy.QueryCacheBytes)
}

// cacheBytes is the weighted size of the replica's caches now.
func (a *App) cacheBytes() int64 {
	r := a.Caches()
	if r == nil {
		return 0
	}
	var n int64
	for _, s := range r.Stats() {
		n += s.Bytes
	}
	return n
}

// requestMemory is what a download of a large object holds, the unit of the
// memory slots (Q-ARCH-240): the buffer of a verified download, the object
// store's receive window and the overhead.
func requestMemory(c *config.Config) int64 {
	return blob.DownloadBufferBytes(c.Storage.Download) + int64(c.Storage.ObjectStore.HTTP.ReceiveWindow) + requestOverhead
}

// kernelGate returns the reader of the kernel's memory of the replica's cgroup
// and its budget, the container's limit less the Go memory limit (Q-ARCH-500),
// or why there is no kernel gate.
func (a *App) kernelGate(goLimit int64) (func() (int64, error), int64, string) {
	c := int64(a.cfg.Runtime.MemoryLimitBytes)
	if c > 0 && goLimit >= c {
		return nil, 0, "the Go memory limit leaves the kernel nothing of runtime.memory_limit_bytes"
	}
	read, err := httpserver.KernelMemory(a.root(), c)
	if err != nil {
		return nil, 0, err.Error()
	}
	return read, c - goLimit, ""
}

// defaultTCPWmemMax is the most Linux's autotuning grows a send buffer to by
// default (the third value of net.ipv4.tcp_wmem), used where it cannot be read.
const defaultTCPWmemMax = 4 << 20

// kernelRequestMemory is what one request may make the kernel hold
// (Q-ARCH-500): the send buffer of its connection, which the kernel doubles from
// server.send_buffer for its bookkeeping, or with autotuning the most the buffer
// grows to.
func kernelRequestMemory(c *config.Config, root string) int64 {
	if n := int64(c.Server.SendBuffer); n > 0 {
		return 2 * n
	}
	b, err := os.ReadFile(filepath.Join(root, "proc/sys/net/ipv4/tcp_wmem")) //nolint:gosec // G304: a fixed path below root, which is "/" outside tests
	if err != nil {
		return defaultTCPWmemMax
	}
	f := strings.Fields(string(b))
	if len(f) != 3 {
		return defaultTCPWmemMax
	}
	n, err := strconv.ParseInt(f[2], 10, 64)
	if err != nil || n <= 0 {
		return defaultTCPWmemMax
	}
	return n
}

// root is where /proc and /sys are read: "/" outside tests.
func (a *App) root() string {
	if a.o.CgroupRoot == "" {
		return "/"
	}
	return a.o.CgroupRoot
}

// kernelReadFailed logs the first failed reading of the kernel's memory; the
// gate keeps its state until a reading succeeds.
func (a *App) kernelReadFailed() func(error) {
	var once sync.Once
	return func(err error) {
		once.Do(func() { a.log.Warn("reading the kernel's memory of the replica's cgroup failed", "error", err) })
	}
}

// scannerMemory is what a malware scanner needs of the Go limit: its own memory and, for each slot, what the walk of one artifact may hold
// at its bounds (R-HA-068, Q-HA-19320). The chart refuses a limit below it (deploy/helm/quader/templates/_malware.tpl).
func scannerMemory(slots int) int64 { return replicaOwnBytes + int64(slots)*unpack.MaxMemory }

// checkScannerMemory says at the start of a malware scanner that its limit does not hold its slots, where no chart refused it. The scanner
// starts all the same: only content near the walk's bounds needs that much.
func (a *App) checkScannerMemory(limit int64) {
	slots := a.cfg.Malware.Scanner.Slots
	need := scannerMemory(slots)
	if !a.isMalwareScanner() || limit <= 0 || limit >= need {
		return
	}
	a.log.Error("the memory limit does not hold what the malware scanner's slots may use at the bounds of the unpacking; raise the container's memory limit and runtime.memory_limit_bytes with it, or lower malware.scanner.slots",
		"component", unitMalwareScannerClamav, "need_bytes", need, "go_memory_limit_bytes", limit, "slots", slots, "slot_bytes", int64(unpack.MaxMemory),
		"least_memory_limit_bytes", int64(math.Ceil(float64(need)/a.cfg.Runtime.MemoryLimitRatio)))
}

// loopHeapGate is the watchdog's name of the heap gate (R-OPS-001).
const loopHeapGate = "memory.heap_gate"

// watchHeapGate makes the replica not live once memory that no request holds has kept the heap gate closed for HeapGateStuck, so the
// platform restarts it (Q-ARCH-40700). Readiness does not change: the replica leaves its Service when it drains.
func watchHeapGate(h *health.Health, g *httpserver.MemoryGuard) {
	h.AddLiveness(loopHeapGate, g.HeapGateProgress, httpserver.HeapGateStuck)
}

// startJobGuard starts the guard of a process that runs jobs and serves no client (Q-ARCH-179560): the charges and the heap gate of the same
// Go limit, without what belongs to a door, the connection budget, the kernel gate and the metrics of the slots, and without the liveness
// watch, since a job may hold much for longer than HeapGateStuck. nil where no limit is known: the jobs charge nothing.
func (a *App) startJobGuard(ctx context.Context, limit int64, source string) *httpserver.MemoryGuard {
	g := httpserver.NewMemoryGuard(httpserver.MemoryGuardConfig{
		Limit: limit, RequestBytes: requestMemory(a.cfg), Overhead: requestOverhead, Held: a.cacheBytes,
		OnChange: func(gate string, closed bool, n uint64) {
			if closed {
				a.log.Warn("the live heap reached the high-water mark: jobs wait for memory until it falls below the low-water mark, and one that waited 30 seconds is tried again later",
					"gate", gate, "bytes", n, "budget_bytes", limit)
				return
			}
			a.log.Info("the live heap fell below the low-water mark: jobs go on", "gate", gate, "bytes", n, "budget_bytes", limit)
		},
	})
	if g == nil {
		a.log.Warn("no memory limit is known (runtime.memory_limit_bytes, GOMEMLIMIT): what the jobs of this process read is not bounded by its memory")
		return nil
	}
	budgets := cacheBudgets(a.cfg)
	if retained, low, over := retainedAtLowWater(budgets, limit); over {
		a.log.Error("the caches' byte budgets and the process's own memory reach the heap gate's low-water mark: once the caches are full and the gate closes, every job that reads fails until the process is restarted; lower cache.rendition_bytes, cache.reading_bytes, proxy.metadata_cache_bytes, proxy.merged_metadata_cache_bytes and proxy.query_cache_bytes or raise the memory limit",
			"cache_budget_bytes", budgets, "replica_own_bytes", replicaOwnBytes, "retained_bytes", retained, "low_water_bytes", low, "go_memory_limit_bytes", limit)
	}
	a.log.Info("memory limit", "go_memory_limit_bytes", limit, "source", source, "cache_budget_bytes", budgets)
	a.runMemoryGuard(ctx, g)
	return g
}

// runMemoryGuard samples the guard until ctx ends.
func (a *App) runMemoryGuard(ctx context.Context, g *httpserver.MemoryGuard) {
	a.bg.Add(1)
	go func() {
		defer a.bg.Done()
		g.Run(ctx, httpserver.MemorySampleInterval)
	}()
}

// startMemoryGuard sets the Go memory limit and, on a process with client
// listeners, sizes their connection budget and starts the guard of R-ARCH-005
// step 4 that every endpoint's chain and every job shares. Without a known limit
// the budget and the guard are nil: they bound nothing and admit everything. A
// worker has the guard for its jobs alone (startJobGuard), a scanner none.
func (a *App) startMemoryGuard(ctx context.Context) *httpserver.MemoryGuard {
	limit, source := applyMemoryLimit(a.cfg.Runtime, a.o.Environ)
	switch {
	case len(a.eps) > 0:
	case meta.RunsWorkers(a.id.Role):
		return a.startJobGuard(ctx, limit, source)
	default:
		if limit > 0 {
			a.log.Info("memory limit", "go_memory_limit_bytes", limit, "source", source)
		}
		a.checkScannerMemory(limit)
		return nil
	}
	a.conns = httpserver.NewConnectionBudget(limit)
	per, budgets := requestMemory(a.cfg), cacheBudgets(a.cfg)
	kernel, kernelBudget, kernelOff := a.kernelGate(limit)
	kernelPer := kernelRequestMemory(a.cfg, a.root())
	g := httpserver.NewMemoryGuard(httpserver.MemoryGuardConfig{
		Limit: limit, RequestBytes: per, Overhead: requestOverhead, Held: a.cacheBytes,
		Kernel: kernel, KernelBudget: kernelBudget, KernelRequestBytes: kernelPer,
		OnSlots: a.tele.metrics.MemorySlots,
		OnChange: func(gate string, closed bool, n uint64) {
			what, mark := "the live heap", limit
			if gate == httpserver.ShedKernel {
				what, mark = "the kernel's memory of the replica (socket buffers and its own)", kernelBudget
			}
			if closed {
				a.log.Warn(what+" reached the high-water mark: new requests answer 503 server_busy until it falls below the low-water mark",
					"gate", gate, "bytes", n, "budget_bytes", mark)
				return
			}
			a.log.Info(what+" fell below the low-water mark: requests are admitted again", "gate", gate, "bytes", n, "budget_bytes", mark)
		},
		OnError: a.kernelReadFailed(),
	})
	a.tele.metrics.MemorySlots(g.Slots())
	if g == nil {
		a.log.Warn("no memory limit is known (runtime.memory_limit_bytes, GOMEMLIMIT): the client listeners admit requests up to max_in_flight only")
		return nil
	}
	a.tele.metrics.MemorySlotsInUse(g.InUse)
	watchHeapGate(a.health, g)
	if retained, low, over := retainedAtLowWater(budgets, limit); over {
		a.log.Error("the caches' byte budgets and the replica's own memory reach the heap gate's low-water mark: once the caches are full and the gate closes, every request answers 503 server_busy until the replica is restarted; lower cache.rendition_bytes, cache.reading_bytes, proxy.metadata_cache_bytes, proxy.merged_metadata_cache_bytes and proxy.query_cache_bytes or raise the memory limit",
			"cache_budget_bytes", budgets, "replica_own_bytes", replicaOwnBytes, "retained_bytes", retained, "low_water_bytes", low, "go_memory_limit_bytes", limit)
	}
	if left, short, least := ownMemoryLeft(limit); short {
		// A warning, not a refusal: the figure is a measurement, and the heap gate still sheds what the slots let through
		// (Q-ARCH-1074).
		a.log.Warn("the memory slots leave the replica less than it holds itself, so they admit more downloads than the memory holds; raise the memory limit",
			"left_bytes", left, "replica_own_bytes", replicaOwnBytes, "go_memory_limit_bytes", limit, "least_go_memory_limit_bytes", least, "source", source)
	}
	a.log.Info("memory limit", "go_memory_limit_bytes", limit, "source", source, "memory_slots", g.Slots(), "request_bytes", per, "cache_budget_bytes", budgets,
		"kernel_budget_bytes", kernelBudget, "kernel_request_bytes", kernelPer, "kernel_writers", g.Writers(), "connections", a.conns.Connections())
	if kernelOff != "" {
		a.log.Info("no kernel gate: the socket buffers of the replica's connections are not bounded by the memory guard", "reason", kernelOff)
	}
	a.runMemoryGuard(ctx, g)
	return g
}
