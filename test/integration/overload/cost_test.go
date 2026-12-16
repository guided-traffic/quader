//go:build integration

package overload

import (
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestHeldDownloadCost measures what a download held open costs the replica
// through the real serving path (Q-ARCH-328): n slow downloads of one size are
// held in their writes, and the live heap and the goroutine stacks are read
// against the idle replica, the bytes the guard charges (Q-ARCH-1072).
//
// The live heap is go_gc_heap_live_bytes, what a GC cycle marked, the number
// the guard's heap gate reads; each side is the lowest of the first cycles that
// complete after it is reached. The held downloads are live in every cycle, so
// the lowest holds them whole; what it leaves out came and went beside them: a
// background job's buffers (the Sentinel probe's three connections every 5 s
// held 1.4 MB each until 2026-12-01) and the scrape's own. The heap in use read once,
// which this test read before 2026-12-01, also holds the garbage and the free
// slots of the moment: on Linux the same held state read 605 to 663 KiB per
// download, where the lowest live reading was 624 to 630, and run 46608362064
// failed at 705 (Q-ARCH-1072). GOGC=1 lets the scrapes complete cycles quickly.
func TestHeldDownloadCost(t *testing.T) {
	in := newInstall(t)
	const n = 100
	// A download is held only while the replica's write waits for the client. The client reads through a 4 KiB receive
	// buffer, but the replica's send buffer on a loopback connection takes a whole 1 MiB file on Linux (autotuned up to
	// tcp_wmem's 4 MiB; Test and Release run 42146436982 held 0 of 100 at 1 MiB, run 42387599073 0 of 100 at 2 MiB), so
	// every size is above that maximum.
	for _, size := range []int{5 << 20, 8 << 20} {
		name := fmt.Sprintf("f%d.bin", size)
		t.Run(fmt.Sprintf("R-ARCH-005 %d KiB held downloads", size>>10), func(t *testing.T) {
			in := in.at(t)
			// A replica of its own per size, so the pooled buffers of another size are not counted.
			r := in.start(t, fmt.Sprintf("cost%d", size>>10), fmt.Sprintf("QUADER_RUNTIME_MEMORY_LIMIT_BYTES=%d", 8<<30), "GOGC=1",
				"QUADER_CACHE_RENDITION_BYTES=0", "QUADER_PROXY_METADATA_CACHE_BYTES=0", "QUADER_PROXY_MERGED_METADATA_CACHE_BYTES=0",
				"QUADER_PROXY_QUERY_CACHE_BYTES=0")
			in.deploy(t, r, name, size)
			rss := func() float64 {
				out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(r.cmd.Process.Pid)).Output()
				if err != nil {
					t.Fatal(err)
				}
				kb, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
				return kb * 1024
			}
			path := filesRoot + name
			heap0, stacks0 := liveCost(t, r)
			r0 := rss()
			downloads := make([]*slow, n)
			for i := range downloads {
				downloads[i] = slowGet(t, r.client, path, in.token)
			}
			var held float64
			testenv.WaitFor(t, "downloads held", 30*time.Second, func() bool {
				held = r.metric(t, "quader_http_memory_slots_in_use")
				return held >= n/2
			})
			time.Sleep(2 * time.Second)
			held = r.metric(t, "quader_http_memory_slots_in_use")
			heap1, stacks1 := liveCost(t, r)
			r1 := rss()
			if held < n/2 {
				t.Fatalf("only %.0f of %d downloads of %d KiB were still held when the cost was read: the replica's socket buffers took the rest, so this size measures nothing here", held, n, size>>10)
			}
			t.Logf("size %4d KiB: %3.0f of %d held; per held download: live heap %6.0f KiB, stacks %5.0f KiB, resident %6.0f KiB",
				size>>10, held, n, (heap1-heap0)/held/1024, (stacks1-stacks0)/held/1024, (r1-r0)/held/1024)
			// The guard charges 640 KiB for a download of a large object (internal/app/memory.go): a held
			// download that costs more than 10 % above it means the charge is no longer true.
			if per := (heap1 - heap0 + stacks1 - stacks0) / held; per > 1.1*640*1024 {
				t.Errorf("a held download costs %.0f KiB of live heap and stacks, more than 10 %% above the 640 KiB the guard charges", per/1024)
			}
			for _, d := range downloads {
				if res := d.finish(); res.status != http.StatusOK {
					t.Errorf("status %d, err %v", res.status, res.err)
				}
			}
		})
	}
}

// liveCost returns the live heap and the goroutine stacks of the lowest of the first five GC cycles that complete after the
// call (their sum is the lowest). The scrapes ask for no compression, so that the scrape itself holds little a cycle could
// mark: a compressed one allocates about 1.4 MiB.
func liveCost(t *testing.T, r *replica) (heap, stacks float64) {
	t.Helper()
	const cycles = 5
	scrape := func() (live, stacks, done float64) {
		req, err := http.NewRequest(http.MethodGet, "http://"+r.ops+"/metrics", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "identity")
		res, err := testenv.Client.Do(req)
		if err != nil {
			t.Fatalf("metrics: %v", err)
		}
		b, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("metrics: %d %v", res.StatusCode, err)
		}
		body := string(b)
		return testenv.MetricValue(body, "go_gc_heap_live_bytes"), testenv.MetricValue(body, "go_memstats_stack_inuse_bytes"),
			testenv.MetricValue(body, "go_gc_duration_seconds_count")
	}
	_, _, last := scrape()
	seen := 0
	heap = -1
	for end := time.Now().Add(30 * time.Second); seen < cycles; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the replica completed %d GC cycles in 30 s, %d are needed to read its live heap", seen, cycles)
		}
		live, s, done := scrape()
		if live < 0 || s < 0 || done < 0 {
			t.Fatal("the replica's /metrics lacks go_gc_heap_live_bytes, go_memstats_stack_inuse_bytes or go_gc_duration_seconds_count")
		}
		if done > last {
			seen += int(done - last)
			last = done
			if heap < 0 || live+s < heap+stacks {
				heap, stacks = live, s
			}
		}
	}
	return heap, stacks
}
