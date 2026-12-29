package cluster

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_OPS_026_ALockIsNamedWithItsReplicaAndClass holds how a row of pg_locks becomes an item of the lock diagnostics: the category
// and key by name (the key of a repository's lock and of its settings' lock is the repository's id, a name's lock is keyed by its repository's id and name, or its number when
// the row of lock_names is gone), the replica and class from application_name, the wait's start only for a waiter, the retired fetch category
// and an unknown one not shown, and a lease's heldSince found under a replica name application_name cut. Unit tier, milliseconds, no data.
func TestR_OPS_026_ALockIsNamedWithItsReplicaAndClass(t *testing.T) {
	wait := pgtype.Timestamptz{Time: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), Valid: true}
	cases := []struct {
		row  q.ListAdvisoryLocksRow
		want LockItem
		ok   bool
	}{
		{
			q.ListAdvisoryLocksRow{Category: 1, Object: 1, Pid: 7, Granted: true, WaitStart: wait, ApplicationName: "quader:quader-worker-1:lease"},
			LockItem{Category: "lease", Key: "scheduler", Replica: "quader-worker-1", Class: "lease", PID: 7, Granted: true},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 1, Object: 9999, Pid: 8, ApplicationName: "quader:quader-worker-2:lease", WaitStart: wait},
			LockItem{Category: "lease", Key: "9999", Replica: "quader-worker-2", Class: "lease", PID: 8, WaitStart: wait.Time},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 3, Object: 0, Pid: 9, Granted: true, ApplicationName: "quader:quader-backup-x:backup"},
			LockItem{Category: "migration", Key: "0", Replica: "quader-backup-x", Class: "backup", PID: 9, Granted: true},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 4, Object: int64(ConfigAutoClaims), Pid: 10, Granted: true, ApplicationName: "psql"},
			LockItem{Category: "config", Key: "auto_claims", PID: 10, Granted: true},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 5, Object: 4711, Pid: 11, WaitStart: wait, ApplicationName: "quader:quader-web-1:main"},
			LockItem{Category: "repository", Key: "4711", Replica: "quader-web-1", Class: "main", PID: 11, WaitStart: wait.Time},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 6, Object: 4711, Pid: 12, Granted: true, ApplicationName: "quader:quader-worker-1:main"},
			LockItem{Category: "deb_remote_coordinates", Key: "4711", Replica: "quader-worker-1", Class: "main", PID: 12, Granted: true},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 7, Object: 3, Pid: 13, Granted: true, LockName: "4711:dists/stable"},
			LockItem{Category: "deb_remote_directory", Key: "4711:dists/stable", PID: 13, Granted: true},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 8, Object: 4, Pid: 14, WaitStart: wait, LockName: "12:example.com/!mod"},
			LockItem{Category: "go_module_fold", Key: "12:example.com/!mod", PID: 14, WaitStart: wait.Time},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 8, Object: 5, Pid: 15, Granted: true},
			LockItem{Category: "go_module_fold", Key: "5", PID: 15, Granted: true},
			true,
		},
		{
			q.ListAdvisoryLocksRow{Category: 9, Object: 4711, Pid: 16, WaitStart: wait, ApplicationName: "quader:quader-web-1:main"},
			LockItem{Category: "repository_settings", Key: "4711", Replica: "quader-web-1", Class: "main", PID: 16, WaitStart: wait.Time},
			true,
		},
		{q.ListAdvisoryLocksRow{Category: 2, Object: 5, Granted: true}, LockItem{}, false},
		{q.ListAdvisoryLocksRow{Category: 77, Object: 5, Granted: true}, LockItem{}, false},
	}
	for _, c := range cases {
		got, ok := lockItemOf(c.row)
		if ok != c.ok || got != c.want {
			t.Errorf("%+v: %+v %v, want %+v %v", c.row, got, ok, c.want, c.ok)
		}
	}
	for in, want := range map[string][2]string{
		"quader:a:b:main": {"a:b", "main"}, "quader:web-1:main": {"web-1", "main"}, "quader::main": {"", ""}, "quader:web-1:": {"", ""}, "other:a:b": {"", ""},
	} {
		if r, c := splitApplicationName(in); r != want[0] || c != want[1] {
			t.Errorf("%q: %q %q, want %v", in, r, c, want)
		}
	}
	at := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	since := map[string]map[string]time.Time{"quader-worker-with-a-very-long-name-0": {"scheduler": at}, "quader-worker-1": {"gc": at}}
	if got := leaseSince(since, "quader-worker-with-a-very-long", "scheduler"); !got.Equal(at) {
		t.Errorf("a cut replica name: %v", got)
	}
	if got := leaseSince(since, "quader-worker-1", "scheduler"); !got.IsZero() {
		t.Errorf("a lease the replica does not list: %v", got)
	}
}
