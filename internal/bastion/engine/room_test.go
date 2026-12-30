package engine

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_BAS_089_AFillWithoutRoomIsServedAndNotKept: with an artifact area of 384 KiB, the second tarball of 300 KiB finds no
// room: its caller receives it whole from the fill's spool, nothing of it is kept, and the next request for it is a miss.
func TestR_BAS_089_AFillWithoutRoomIsServedAndNotKept(t *testing.T) {
	small := func(c *config.BastionConfig) {
		c.Bastion.Cache.MaxBytes, c.Bastion.Cache.DocumentsMaxBytes = 1<<20, 640<<10
	}
	s := newSiteHarness(t, options{cfg: []func(*config.BastionConfig){small}})
	auth := []string{"Authorization", bearer(s.full)}
	s.site.artifacts[tgz] = payload(300 << 10)
	s.site.artifacts[other] = payload(300<<10 + 1)
	if w := s.get(tgz, auth...); w.Code != 200 {
		t.Fatal(w.Code)
	}
	s.e.wg.Wait()
	if n := s.cache.objectCount(); n != 1 {
		t.Fatalf("%d objects after the first fill, want 1", n)
	}
	w := s.get(other, auth...)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), s.site.artifacts[other]) {
		t.Fatalf("the fill without room: %d, %d bytes", w.Code, w.Body.Len())
	}
	s.e.wg.Wait()
	if n := s.cache.objectCount(); n != 1 {
		t.Fatalf("%d objects after the fill without room, want 1", n)
	}
	if got := readCounter(s.m.CacheNoRoom.WithLabelValues(metrics.AreaArtifacts)); got != 1 {
		t.Fatalf("quader_bastion_cache_no_room_total{artifacts} = %v, want 1", got)
	}
	if left := s.cache.files("tmp"); len(left) != 0 {
		t.Fatalf("%d spool files left: %v", len(left), left)
	}
	before := s.main.count(mainclient.KindForward)
	if w := s.get(other, auth...); w.Code != 200 || s.main.count(mainclient.KindForward) != before+1 {
		t.Fatalf("the next request was not a miss: %d, forwards %d -> %d", w.Code, before, s.main.count(mainclient.KindForward))
	}
}

// TestR_BAS_090_FillBytesCarryTheClassOfTheCallerThatStartedTheFill: quader_bastion_fill_bytes_total counts a fill started with a
// credential and one started anonymously under their budget classes, both from the main installation.
func TestR_BAS_090_FillBytesCarryTheClassOfTheCallerThatStartedTheFill(t *testing.T) {
	s := newSiteHarness(t, options{})
	s.site.artifacts[tgz] = payload(10 << 10)
	s.site.artifacts[other] = payload(3<<10 + 7)
	if w := s.get(tgz, "Authorization", bearer(s.full)); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := s.get(other); w.Code != 200 {
		t.Fatal(w.Code)
	}
	s.e.wg.Wait()
	for _, c := range []struct {
		source, class string
		want          float64
	}{
		{metrics.SourceMain, metrics.BudgetAuthenticated, 10 << 10},
		{metrics.SourceMain, metrics.BudgetAnonymous, 3<<10 + 7},
		{metrics.SourceStore, metrics.BudgetAuthenticated, 0},
		{metrics.SourceStore, metrics.BudgetAnonymous, 0},
	} {
		if got := readCounter(s.m.FillBytes.WithLabelValues(c.source, c.class)); got != c.want {
			t.Errorf("quader_bastion_fill_bytes_total{source=%q,class=%q} = %v, want %v", c.source, c.class, got, c.want)
		}
	}
}

// smallSpool is a temporary storage of 1 MiB, which holds one file of 700 KiB and not two.
func smallSpool(c *configT) { c.Bastion.Cache.SpoolMaxBytes = 1 << 20 }

// stuckReader starts a request of $FULL for path whose client takes no byte of the body until read is called, so the file it fetches
// stays in the temporary storage.
func stuckReader(s *siteHarness, path string) (client *liveWriter, read func()) {
	w := &stuckWriter{liveWriter: newLiveWriter(), gate: make(chan struct{})}
	req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+path, nil)
	req.RemoteAddr = "203.0.113.7:4711"
	req.Header.Set("Authorization", bearer(s.full))
	go s.e.ServeHTTP(w, req)
	synctest.Wait()
	return w.liveWriter, func() { close(w.gate); synctest.Wait() }
}

// spoolRefusals is quader_bastion_cache_errors_total{op="spool"}.
func (h *harness) spoolRefusals() float64 {
	return readCounter(h.m.CacheErrors.WithLabelValues(metrics.OpSpool))
}

// TestR_BAS_030_AFileTheSpoolHasNoRoomForIsPassedThrough: a file whose size the temporary storage has no room for reaches its caller
// whole and is not kept, and the file that takes the room arrives whole and is kept. Over the double of the main installation, two
// files of 700 KiB in memory.
func TestR_BAS_030_AFileTheSpoolHasNoRoomForIsPassedThrough(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSiteHarness(t, options{cfg: []func(*configT){smallSpool}})
		s.site.artifacts[tgz], s.site.artifacts[other] = payload(700<<10), payload(700<<10+1)
		first, read := stuckReader(s, tgz)
		w, done := serveAsync(s.harness, other, "Authorization", bearer(s.full))
		synctest.Wait()
		if !ended(done) {
			t.Error("the file without room waits for the other one's client")
		}
		if status, got := w.got(); status != http.StatusOK || !bytes.Equal(got, s.site.artifacts[other]) {
			t.Errorf("the file without room: %d with %d bytes, want it whole", status, len(got))
		}
		if n := s.spoolRefusals(); n != 1 || s.cache.entryCount() != 1 {
			t.Errorf("%v refusals and %d entries, want 1 and the first file's", n, s.cache.entryCount())
		}
		read()
		if status, got := first.got(); status != http.StatusOK || !bytes.Equal(got, s.site.artifacts[tgz]) {
			t.Errorf("the file that took the room: %d with %d bytes, want it whole", status, len(got))
		}
		if room := s.cache.SpoolRoom(); room != 1<<20 {
			t.Errorf("%d bytes of room after both ended, want all of it", room)
		}
	})
}

// TestR_BAS_030_AFileThatFoundNoRoomAsksForItAgainAfterAMinute: the callers of a file that found no room are passed through for a minute
// without asking for room, also when there is some by then, and take none while their bodies arrive. After the minute two callers share
// one request and the file is kept. Every wait is for a state of the bubble (synctest). Over the double of the main installation, two
// files of 700 KiB in memory.
func TestR_BAS_030_AFileThatFoundNoRoomAsksForItAgainAfterAMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSiteHarness(t, options{cfg: []func(*configT){smallSpool}})
		s.site.artifacts[tgz], s.site.artifacts[other] = payload(700<<10), payload(700<<10+1)
		want, auth := s.site.artifacts[other], []string{"Authorization", bearer(s.full)}
		_, read := stuckReader(s, tgz)
		if w := s.get(other, auth...); !bytes.Equal(w.Body.Bytes(), want) || s.spoolRefusals() != 1 {
			t.Fatalf("the file without room: %d with %d bytes, %v refusals", w.Code, w.Body.Len(), s.spoolRefusals())
		}
		read()

		var bodies []*gatedBody
		viaSite := s.main.doFn
		s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
			r, err := viaSite(f)
			if err == nil && r.Status == http.StatusOK {
				body := newGatedBody(want, 100<<10)
				bodies = append(bodies, body)
				r.Body = body
			}
			return r, err
		}
		// pair sends two requests and, while their bodies are held, expects n requests to the main installation and the room given.
		pair := func(what string, n int, room int64, entries int) {
			t.Helper()
			before := s.main.count()
			one, _ := serveAsync(s.harness, other, auth...)
			synctest.Wait()
			two, _ := serveAsync(s.harness, other, auth...)
			synctest.Wait()
			if got := s.main.count() - before; got != n || s.cache.SpoolRoom() != room {
				t.Errorf("%s: %d requests and %d bytes of room while the bodies are held, want %d and %d", what, got, s.cache.SpoolRoom(), n, room)
			}
			for _, b := range bodies {
				close(b.gate)
			}
			bodies = nil
			synctest.Wait()
			for _, w := range []*liveWriter{one, two} {
				if status, got := w.got(); status != http.StatusOK || !bytes.Equal(got, want) {
					t.Errorf("%s: %d with %d bytes, want the whole file", what, status, len(got))
				}
			}
			if s.spoolRefusals() != 1 || s.cache.entryCount() != entries || s.cache.SpoolRoom() != 1<<20 {
				t.Errorf("%s: %v refusals, %d entries, %d bytes of room, want 1, %d and all", what, s.spoolRefusals(), s.cache.entryCount(), s.cache.SpoolRoom(), entries)
			}
		}
		pair("within the minute", 2, 1<<20, 1)
		s.clock.advance(volatileTTL + time.Second)
		pair("after the minute", 1, 1<<20-int64(len(want)), 2)
	})
}

// TestR_BAS_021_AFilePassedThroughAnswersARangeWhole: a caller's Range and conditions are not forwarded, so a file the Bastion passes
// through is answered 200 with the whole body and its length, for a file above the largest object and for one the temporary storage has
// no room for. Over the double of the main installation, files of up to 700 KiB in memory.
func TestR_BAS_021_AFilePassedThroughAnswersARangeWhole(t *testing.T) {
	for name, c := range map[string]struct {
		cfg  func(*configT)
		full bool
	}{
		"above the largest object": {cfg: func(c *configT) { c.Bastion.Cache.MaxObjectBytes = 2048 }},
		"no room in the spool":     {cfg: smallSpool, full: true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newSiteHarness(t, options{cfg: []func(*configT){c.cfg}})
				s.site.artifacts[tgz], s.site.artifacts[other] = payload(700<<10), payload(700<<10+1)
				if c.full {
					_, read := stuckReader(s, tgz)
					defer read()
				}
				want := s.site.artifacts[other]
				for _, hdr := range [][]string{
					{"Range", "bytes=100-199"}, {"If-None-Match", `"another"`}, {"Range", "bytes=0-9", "If-Range", `"` + sha(want) + `"`},
				} {
					w := s.get(other, append(hdr, "Authorization", bearer(s.full))...)
					if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), want) || w.Header().Get("Content-Length") != itoa(len(want)) {
						t.Errorf("%v: %d, %d bytes, Content-Length %q, want 200 and the whole file", hdr, w.Code, w.Body.Len(), w.Header().Get("Content-Length"))
					}
				}
			})
		})
	}
}
