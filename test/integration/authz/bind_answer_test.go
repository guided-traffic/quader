//go:build integration

package authz

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/stack"
)

// bindingRead is a query tracer that calls at before every read of the role bindings; a true of at makes the read fail.
type bindingRead struct {
	mu sync.Mutex
	at func() (fail bool)
}

func (b *bindingRead) set(at func() bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.at = at
}

func (b *bindingRead) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	b.mu.Lock()
	at := b.at
	b.mu.Unlock()
	if at == nil || !strings.Contains(d.SQL, "name: AuthzListBindings ") || !at() {
		return ctx
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	return ended
}

func (b *bindingRead) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// TestR_AUTHZ_022_ABindAnswersWhatIsStored: the answer of a bind is the stored binding, never one put together without it. A bind whose
// binding cannot be read stores nothing and says that it failed, and one that meets an unbind of the same binding makes it again.
func TestR_AUTHZ_022_ABindAnswersWhatIsStored(t *testing.T) {
	read := &bindingRead{}
	f := newAPI(t, stack.Options{Database: []postgres.Option{postgres.WithQueryTracer(read)}})
	me, path := f.admin.Name, "/api/v1/role-bindings/auditor/group:team-web"
	const bound = "SELECT count(*) FROM authz_role_binding WHERE role = 'auditor'"
	const events = "SELECT count(*) FROM audit_event WHERE action = 'authz.role.bound'"
	wantGranter := func(r stack.Response, name string) {
		t.Helper()
		if by := r.JSON(t)["grantedBy"]; by != "user:"+name {
			t.Fatalf("grantedBy = %v, want user:%s\n%s", by, name, r.Body)
		}
	}

	read.set(func() bool { return true })
	if r := f.cl.Do(me, "PUT", path, nil); r.Status < 500 {
		t.Fatalf("a bind whose binding could not be read answered %d\n%s", r.Status, r.Body)
	}
	if n, ev := f.e.Number(bound), f.e.Number(events); n != 0 || ev != 0 {
		t.Fatalf("the failed bind left %d bindings and %d events", n, ev)
	}
	read.set(nil)
	first := f.cl.Do(me, "PUT", path, nil)
	wantStatus(t, first, 201, "")
	wantGranter(first, f.admin.Name)

	// The binding goes between the bind that found it and the read of it.
	var once sync.Once
	read.set(func() bool {
		once.Do(func() { f.e.Exec("DELETE FROM authz_role_binding WHERE role = 'auditor'") })
		return false
	})
	again := f.cl.Do(me, "PUT", path, nil)
	read.set(nil)
	wantStatus(t, again, 201, "")
	wantGranter(again, f.admin.Name)
	if n, ev := f.e.Number(bound), f.e.Number(events); n != 1 || ev != 2 {
		t.Fatalf("%d bindings and %d events, want 1 and 2", n, ev)
	}
}
