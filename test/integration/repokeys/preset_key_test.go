//go:build integration

package repokeys

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

const (
	presets   = "/api/v1/upstream-repositories"
	presetAPI = "/api/v1/projects/upstream/repositories/hex-pm"
)

// presetState switches the preset hex-pm on or off; nil is a 200.
func (e *env) presetState(to string) error {
	e.t.Helper()
	return e.switched("PUT", presets+"/hex-pm/state", map[string]any{"state": to})
}

// switched sends a switch of the administrator's; nil is a 200. One that the handler's bound cut on a loaded host is asked again: the cut
// attempt made a key with its event, which the next one keeps, or none.
func (e *env) switched(method, path string, body any) error {
	e.t.Helper()
	a, _ := e.st.DoSetup(e.r, method, path, e.tok["admin"], body)
	if a.Status != 200 {
		return fmt.Errorf("%d %s", a.Status, a.Body)
	}
	return nil
}

// keylessPreset leaves the preset as the migration of an installation does, which has no key ring: switched off, with no key. In the
// test's process the creation hook of the replica that runs beside it makes one.
func (e *env) keylessPreset() {
	e.t.Helper()
	if err := e.presetState("off"); err != nil {
		e.t.Fatal(err)
	}
	e.st.Exec(`DELETE FROM repo_signing_keys WHERE repo_id = (SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id
		WHERE p.key = 'upstream' AND r.key = 'hex-pm')`)
	if a := e.call("admin", "GET", presetAPI+"/signing-keys", nil); a.Status != 200 || len(a.JSON(e.t)["keys"].([]any)) != 0 {
		e.t.Fatalf("before: %d %s, want no key", a.Status, a.Body)
	}
}

// presetKey wants the preset's one primary key, as the list and public_key show it, and returns its fingerprint.
func (e *env) presetKey() string {
	e.t.Helper()
	a := e.call("admin", "GET", presetAPI+"/signing-keys", nil)
	raw, _ := a.JSON(e.t)["keys"].([]any)
	if a.Status != 200 || len(raw) != 1 || raw[0].(map[string]any)["state"] != "primary" {
		e.t.Fatalf("the preset's keys: %d %s", a.Status, a.Body)
	}
	if a := e.call("admin", "GET", "/api/hex/upstream/hex-pm/public_key", nil); a.Status != 200 || !strings.Contains(string(a.Body), "BEGIN PUBLIC KEY") {
		e.t.Errorf("public_key: %d %.200s", a.Status, a.Body)
	}
	return fp(raw[0].(map[string]any))
}

// presetKeyEvents counts the recorded creations of a key of the preset by the administrator.
func (e *env) presetKeyEvents() int64 {
	return e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'repository.signing_key.created' AND repository = 'upstream/hex-pm'
		AND actor_id = $1`, e.who["admin"].ID)
}

// TestR_REPO_080_APresetHasItsKeyOnceItIsSwitchedOn: `quader migrate` declares the presets without a key, and hex.pm's, whose registry
// Quader signs itself, has its primary key and answers public_key from the change that switches it on, by its own switch and by the
// switch of all (Q-REPO-249560). Two switches at once make one key, a later one none, and the audit trail
// names who switched it on. Nothing is asked of the upstream: public_key is Quader's own. Three RSA keys.
func TestR_REPO_080_APresetHasItsKeyOnceItIsSwitchedOn(t *testing.T) {
	e := newEnv(t)
	if err := e.st.Declare(); err != nil {
		t.Fatal(err)
	}
	for name, on := range map[string]func(e *env) error{
		"two switches at once": func(e *env) error {
			var wg sync.WaitGroup
			got := make([]error, 2)
			for i := range got {
				wg.Go(func() { got[i] = e.presetState("on") })
			}
			wg.Wait()
			return errors.Join(got...)
		},
		"the switch of all": func(e *env) error {
			return e.switched("POST", presets+"/switch-on-all", nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := e.at(t)
			e.keylessPreset()
			before := e.presetKeyEvents()
			if err := on(e); err != nil {
				t.Fatal(err)
			}
			first := e.presetKey()
			if n := e.presetKeyEvents() - before; n != 1 {
				t.Errorf("%d events of the key with its maker, want one", n)
			}
			for _, to := range []string{"off", "on"} {
				if err := e.presetState(to); err != nil {
					t.Fatal(err)
				}
			}
			if again := e.presetKey(); again != first {
				t.Errorf("switched on again it has the key %s, want its first, %s", again, first)
			}
		})
	}
}
