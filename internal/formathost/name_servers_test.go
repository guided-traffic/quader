package formathost

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// unreadNameServer is a format's NameServer whose remote has not read its index for the first `unread` questions; then it answers known,
// served when served is set. fail makes every answer an error.
type unreadNameServer struct {
	unread int32
	served bool
	fail   bool
	asked  atomic.Int32
}

func (s *unreadNameServer) ServesName(context.Context, formats.Host, formats.NameQuery) (served, known bool, err error) {
	n := s.asked.Add(1)
	if s.fail {
		return false, false, errors.New("the rows do not read")
	}
	if n <= s.unread {
		return false, false, nil
	}
	return s.served, true, nil
}

// TestR_REPO_048_TheCheckWaitsForTheFillOfAnUnreadIndex: the shadowing check of a format without a package document asks its NameServer
// again while the fill the format queued runs, and answers with the first settled answer; an unread scope that stays unread past the bound
// is undetermined with Retry-After, and an error is not waited on (R-REPO-048, Q-REPO-270). Milliseconds, no data.
func TestR_REPO_048_TheCheckWaitsForTheFillOfAnUnreadIndex(t *testing.T) {
	x := virtual.Exposure{
		Virtual: repository.Repository{Format: "helm", Class: repository.Virtual},
		Remote:  repository.Repository{Format: "helm", Class: repository.Remote},
	}
	ask := func(t *testing.T, s *unreadNameServer, wait time.Duration) (virtual.ProbeResult, error) {
		t.Helper()
		n := nameServers{of: func(formats.ID) formats.NameServer { return s }, wait: wait}
		return n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app", time.Time{})
	}
	t.Run("an index filled while the check waits decides", func(t *testing.T) {
		for _, served := range []bool{true, false} {
			s := &unreadNameServer{unread: 2, served: served}
			pr, err := ask(t, s, 5*time.Second)
			want := virtual.NotServed
			if served {
				want = virtual.Served
			}
			if err != nil || pr.Outcome != want || s.asked.Load() != 3 {
				t.Errorf("served %v: %+v %v after %d questions, want %v after 3", served, pr, err, s.asked.Load(), want)
			}
		}
	})
	t.Run("an index still unread after the bound is undetermined", func(t *testing.T) {
		s := &unreadNameServer{unread: 1 << 30}
		start := time.Now()
		pr, err := ask(t, s, 120*time.Millisecond)
		if err != nil || pr.Outcome != virtual.Undetermined || pr.RetryAfter != nameServersRetry {
			t.Errorf("%+v %v, want undetermined with Retry-After %s", pr, err, nameServersRetry)
		}
		if took := time.Since(start); took < 120*time.Millisecond || s.asked.Load() < 2 {
			t.Errorf("answered after %s and %d questions, want the bound and more than one", took, s.asked.Load())
		}
	})
	t.Run("a caller's own end takes the place of the bound", func(t *testing.T) {
		for _, c := range []struct {
			wait  time.Duration
			asked func(int32) bool
		}{{0, func(n int32) bool { return n == 1 }}, {3 * time.Second, func(n int32) bool { return n > 1 }}} {
			synctest.Test(t, func(t *testing.T) {
				s, start := &unreadNameServer{unread: 1 << 30}, time.Now()
				n := nameServers{of: func(formats.ID) formats.NameServer { return s }, wait: time.Hour}
				pr, err := n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app", start.Add(c.wait))
				if err != nil || pr.Outcome != virtual.Undetermined || time.Since(start) != c.wait || !c.asked(s.asked.Load()) {
					t.Errorf("%+v %v after %s and %d questions, want undetermined at the end given, %s", pr, err, time.Since(start), s.asked.Load(), c.wait)
				}
			})
		}
	})
	t.Run("a failing answer is not waited on", func(t *testing.T) {
		s := &unreadNameServer{fail: true}
		if pr, err := ask(t, s, 5*time.Second); err == nil || pr.Outcome != virtual.Undetermined || s.asked.Load() != 1 {
			t.Errorf("%+v %v after %d questions, want the error at once", pr, err, s.asked.Load())
		}
	})
	t.Run("a format without a NameServer is undetermined", func(t *testing.T) {
		n := nameServers{of: func(formats.ID) formats.NameServer { return nil }, wait: 5 * time.Second}
		if pr, err := n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app", time.Time{}); err != nil || pr.Outcome != virtual.Undetermined {
			t.Errorf("%+v %v", pr, err)
		}
	})
}

// offlineSeen is a format's NameServer that records whether the question named the remote offline.
type offlineSeen struct{ offline []bool }

func (s *offlineSeen) ServesName(_ context.Context, _ formats.Host, q formats.NameQuery) (served, known bool, err error) {
	s.offline = append(s.offline, q.Offline)
	return false, true, nil
}

// TestR_REPO_048_TheQuestionSaysWhetherTheRemoteIsOffline: the question to a format's NameServer names the remote offline in its own
// offline mode and while the global switch is on, and online otherwise, as the remote engine decides it (R-REPO-048 step 3, R-REPO-030,
// R-REPO-031, Q-ARCH-1470). Microseconds, no data.
func TestR_REPO_048_TheQuestionSaysWhetherTheRemoteIsOffline(t *testing.T) {
	remote := func(mode string) repository.Repository {
		doc := `{"remote":{"url":"https://upstream.example.org/","availability":{"mode":"` + mode + `"}}}`
		repo, err := repository.Build(7, 1, qr("cran-remote"), repository.Remote, "cran", []byte(doc), nil)
		if err != nil {
			t.Fatal(err)
		}
		return repo
	}
	global := false
	s := &offlineSeen{}
	n := nameServers{of: func(formats.ID) formats.NameServer { return s }, wait: time.Second, globalOffline: func() bool { return global }}
	virt := repository.Repository{Format: "cran", Class: repository.Virtual}
	for _, c := range []struct {
		mode   string
		global bool
	}{{repository.AvailabilityOnline, false}, {repository.AvailabilityOffline, false}, {repository.AvailabilityOnline, true}} {
		global = c.global
		if _, err := n.ServesName(t.Context(), virtual.Caller{}, virtual.Exposure{Virtual: virt, Remote: remote(c.mode)}, "acmehello", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	if want := []bool{false, true, true}; !slices.Equal(s.offline, want) {
		t.Errorf("offline %v, want %v (online, its own mode, the global switch)", s.offline, want)
	}
}
