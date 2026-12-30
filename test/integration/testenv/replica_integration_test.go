//go:build integration

package testenv

import (
	"strings"
	"testing"
	"testing/fstest"
)

// A replica of the harness drains for no time, serves the committed placeholder page and none of the documentation's files, unless
// the test says otherwise (Q-ARCH-582, Q-ARCH-1083).
func TestReplicaOfTheHarness(t *testing.T) {
	// drained stops r and returns the delay its log names for the drain, "" when it did not drain.
	drained := func(t *testing.T, r *Replica) string {
		t.Helper()
		if err := r.Stop(); err != nil {
			t.Fatalf("stop %s: %v", r.Name, err)
		}
		for _, line := range strings.Split(r.Logs.String(), "\n") {
			if strings.Contains(line, `"msg":"draining"`) {
				return line
			}
		}
		return ""
	}
	shared := NewStack(t, StackOptions{Name: "drain"})
	t.Run("a service account's token is minted while token-cleanup runs", func(t *testing.T) {
		s := shared.For(t)
		mintBesideTheCleanup(t, s)
	})
	t.Run("a web replica drains for no time unless the test sets a delay, and the test's delay wins", func(t *testing.T) {
		s := shared.For(t)
		if line := drained(t, s.Start(t, ReplicaOptions{Name: "web-default"})); line != "" {
			t.Errorf("the harness's replica drained: %s", line)
		}
		if line := drained(t, s.Start(t, ReplicaOptions{Name: "web-own", Env: []string{"QUADER_HEALTH_SHUTDOWN_DRAIN_DELAY=250ms"}})); !strings.Contains(line, "250ms") {
			t.Errorf("a replica whose Env sets 250ms: drain line %q", line)
		}
		st := NewStack(t, StackOptions{Name: "drainst", Env: []string{"QUADER_HEALTH_SHUTDOWN_DRAIN_DELAY=300ms"}})
		if line := drained(t, st.Start(t, ReplicaOptions{Name: "web-stack"})); !strings.Contains(line, "300ms") {
			t.Errorf("a stack whose Env sets 300ms: drain line %q", line)
		}
	})
	t.Run("a replica whose options name no UI and no documentation files serves the placeholder page and publishes no file", func(t *testing.T) {
		s := NewStack(t, StackOptions{Name: "uiph"})
		r := s.Start(t, ReplicaOptions{Name: "web-ui"})
		a := s.Do(r, "GET", "/ui/", "", nil)
		if a.Status != 200 || !strings.Contains(string(a.Body), "built without the web interface") {
			t.Fatalf("GET /ui/: %d %.300s", a.Status, a.Body)
		}
		if n := s.Number(`SELECT count(*) FROM ui_assets`); n != 0 {
			t.Fatalf("the shared asset store holds %d files, want none (Q-ARCH-582, Q-ARCH-1083)", n)
		}
		// A test that names the documentation's files gets them served and published (directory docs, R-API-054).
		docs := fstest.MapFS{"shots/probe-ABCDEFGH.webp": &fstest.MapFile{Data: []byte("picture")}}
		d := s.Start(t, ReplicaOptions{Name: "web-docs", Docs: docs})
		if a := s.Do(d, "GET", "/docs/_/shots/probe-ABCDEFGH.webp", "", nil); a.Status != 200 || string(a.Body) != "picture" {
			t.Fatalf("GET the named picture: %d %.300s", a.Status, a.Body)
		}
		if n := s.Number(`SELECT count(*) FROM ui_assets WHERE locale = 'docs' AND path = 'shots/probe-ABCDEFGH.webp'`); n != 1 {
			t.Fatalf("the shared asset store holds the named picture %d times, want once", n)
		}
	})
}
