package formathost

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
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
		return n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app")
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
	t.Run("a failing answer is not waited on", func(t *testing.T) {
		s := &unreadNameServer{fail: true}
		if pr, err := ask(t, s, 5*time.Second); err == nil || pr.Outcome != virtual.Undetermined || s.asked.Load() != 1 {
			t.Errorf("%+v %v after %d questions, want the error at once", pr, err, s.asked.Load())
		}
	})
	t.Run("a format without a NameServer is undetermined", func(t *testing.T) {
		n := nameServers{of: func(formats.ID) formats.NameServer { return nil }, wait: 5 * time.Second}
		if pr, err := n.ServesName(t.Context(), virtual.Caller{}, x, "acme-app"); err != nil || pr.Outcome != virtual.Undetermined {
			t.Errorf("%+v %v", pr, err)
		}
	})
}
