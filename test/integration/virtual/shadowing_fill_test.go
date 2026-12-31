//go:build integration

package virtual

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// TestR_REPO_048_AnEnablingRecordsWhatItsFillsMayRead: a change that enables a remote member which is stored disabled records, when its
// check asks, the version it is stored in for 15 minutes, which each try renews; none for a remote disabled beside the change, and none
// for one the check does not ask because the change moves its upstream settings. The record counts for that version alone and until it
// ends, and a later try removes one that has ended (Q-REPO-142090). Area virtual, one database, four repositories of one name, about 1 s.
func TestR_REPO_048_AnEnablingRecordsWhatItsFillsMayRead(t *testing.T) {
	e := newEnv(t)
	remote := vt.NewRemote()
	a := e.newReplica("virt-fill", replicaOpts{grants: standardGrants(), remote: remote})
	a.create("own", "local", `"local":{"autoClaim":false}`)
	const off = `"disabled":true,"remote":{"url":"https://upstream.example.test/"}`
	up, beside := a.create("up", "remote", off), a.create("beside", "remote", off)
	remote.Register(up)
	remote.Register(beside)
	remote.SetPathProbe("up", "lodash", virtual.ProbeResult{Outcome: virtual.Served})
	a.publish("own", "lodash", "1.0.0")
	a.create("all", "virtual", `"virtual":{"members":["own","up","beside"]}`)

	db := admin(t, e.cfg.Name)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const table = schemaName + ".remote_check_fills"
	// recorded is the version recorded for a repository and the minutes left, rounded; zeros without a record.
	recorded := func(key string) (version, minutes int64) {
		t.Helper()
		if err := db.QueryRow(context.Background(), `SELECT COALESCE(max(config_version), 0), COALESCE(max(round(extract(epoch FROM expires_at - now()) / 60)), 0)::bigint
			FROM `+table+` WHERE repo_id = $1`, a.id(key)).Scan(&version, &minutes); err != nil {
			t.Fatal(err)
		}
		return version, minutes
	}
	fillReads := func() bool {
		t.Helper()
		r, err := repository.ForCheckFill(context.Background(), a.reader, a.repo("up"))
		if err != nil {
			t.Fatal(err)
		}
		return !r.Disabled
	}
	enable := func(d map[string]any) { d["disabled"] = false }

	unconfirmed(t, a.patchDoc("up", "", func(d map[string]any) {
		enable(d)
		d["remote"].(map[string]any)["url"] = "https://elsewhere.example.test/"
	}))
	if v, _ := recorded("up"); v != 0 || fillReads() {
		t.Errorf("a remote the check does not ask is recorded in version %d", v)
	}

	exec(`INSERT INTO `+table+` VALUES ($1, 1, now() - interval '1 second')`, a.id("beside"))
	unconfirmed(t, a.patchDoc("up", "", enable))
	if v, m := recorded("up"); v != a.repo("up").Version || m != 15 || !fillReads() {
		t.Errorf("recorded version %d for %d minutes, the fill reads it %v; want version %d for 15 minutes", v, m, fillReads(), a.repo("up").Version)
	}
	if v, _ := recorded("beside"); v != 0 {
		t.Errorf("the remote disabled beside the change is recorded in version %d, want its ended record removed and none", v)
	}

	exec(`UPDATE `+table+` SET expires_at = now() - interval '1 second' WHERE repo_id = $1`, a.id("up"))
	if fillReads() {
		t.Error("a record that has ended still counts")
	}
	unconfirmed(t, a.patchDoc("up", "", enable))
	if _, m := recorded("up"); m != 15 || !fillReads() {
		t.Errorf("after another try %d minutes are left, want 15", m)
	}

	if err := a.patchDoc("up", "", func(d map[string]any) { d["description"] = "stored again" }); err != nil {
		t.Fatal(err)
	}
	if fillReads() {
		t.Error("the record counts for another version than the one it names")
	}
	if err := a.confirmPatch("up", enable); err != nil {
		t.Fatal(err)
	}
	if r := a.repo("up"); r.Disabled {
		t.Error("the confirmed change left the remote disabled")
	}
}
