//go:build integration

package upstream

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

// startingCeiling is the operations' case of the ceiling a remote of Docker Hub starts with (usage-and-limits.md R-LIM-015, Q-LIM-17251):
// the anonymous class holds the preset's figure while the remote sends no account, whoever writes the remote (the reconcile, the
// operations, a project's create, the configuration's declaration), and a figure a person changed is left alone. That a ceiling
// refuses is the area limits' and the unit tier's. Two more runs of the migration, no replica of its own, bytes of data.
func startingCeiling(t *testing.T, f *fixture) {
	const hub, own = "/api/v1/projects/upstream/repositories/docker-hub/limits/ceilings", "/api/v1/projects/web/repositories/"
	// want reads a remote's ceilings through the API and compares the anonymous class's upstream requests, nil for unlimited.
	want := func(what, path string, requests any) (etag string) {
		t.Helper()
		r := f.do(f.admin, "GET", path, nil)
		wantStatus(t, r, 200, "")
		b := r.JSON(t)
		anonymous, signedIn := b["anonymous"].(map[string]any), b["signedIn"].(map[string]any)
		if anonymous["upstreamRequestsPerHour"] != requests || anonymous["uncachedBytesPerHour"] != nil || signedIn["upstreamRequestsPerHour"] != nil {
			t.Fatalf("%s: anonymous %v, signed in %v, want %v upstream requests for the anonymous class and nothing else", what, anonymous, signedIn, requests)
		}
		return r.Header.Get("ETag")
	}
	changes := func() int64 { return f.events("limits.ceiling.changed", "docker-hub") }
	started := float64(380)
	account := map[string]any{"authMode": "basic", "username": "robot", "password": map[string]any{"value": "dummy-hub-7a"}}

	first := want("the well-known repository without an account", hub, started)
	want("another registry", strings.Replace(hub, "docker-hub", "quay", 1), nil)

	before := changes()
	wantStatus(t, f.do(f.admin, "PUT", items+"/docker-hub/account", account, "If-Match", "*"), 200, "")
	second := want("with an account", hub, nil)
	wantStatus(t, f.do(f.admin, "DELETE", items+"/docker-hub/account", nil, "If-Match", "*"), 200, "")
	third := want("with its account removed", hub, started)
	if first == second || second == third || first == third {
		t.Errorf("the ETags of three states are %s, %s and %s", first, second, third)
	}
	if n := changes() - before; n != 2 {
		t.Errorf("%d events for the two changes", n)
	}

	files := map[string]config.UpstreamAccount{"docker-hub": {
		UsernameFile: filepath.Join(t.TempDir(), "username"), PasswordFile: filepath.Join(t.TempDir(), "password"), SecretName: "quader-upstream-docker-hub",
	}}
	for _, c := range []struct {
		what     string
		accounts map[string]config.UpstreamAccount
		requests any
	}{{"with a declared account", files, nil}, {"with the declaration gone", nil, started}} {
		if err := migrateWith(t, f.e, nil, c.accounts); err != nil {
			t.Fatal(err)
		}
		want(c.what, hub, c.requests)
	}

	// A project's own remote on the host is one too; one created with its account is not.
	for key, a := range map[string]map[string]any{"hub-none": nil, "hub-account": account} {
		remote := map[string]any{"url": "https://registry-1.docker.io/"}
		requests := any(started)
		for k, v := range a {
			remote[k], requests = v, nil
		}
		wantStatus(t, f.do(f.admin, "POST", own[:len(own)-1], map[string]any{"key": key, "class": "remote", "format": "oci", "remote": remote}, "Idempotency-Key", key), 201, "")
		want(key, own+key+"/limits/ceilings", requests)
	}

	// A person who sets the other class leaves the started one what it is; one who empties it keeps it empty.
	path := own + "hub-none/limits/ceilings"
	put := func(what string, requests, signedIn any) {
		t.Helper()
		wantStatus(t, f.do(f.admin, "PUT", path, map[string]any{
			"anonymous": map[string]any{"uncachedBytesPerHour": nil, "upstreamRequestsPerHour": requests},
			"signedIn":  map[string]any{"uncachedBytesPerHour": signedIn, "upstreamRequestsPerHour": nil},
		}, "If-Match", f.do(f.admin, "GET", path, nil).Header.Get("ETag")), 200, "")
		want(what, path, requests)
	}
	patch := func(what string, a map[string]any, requests any) {
		t.Helper()
		wantStatus(t, f.do(f.admin, "PATCH", own+"hub-none", map[string]any{"remote": a}, "If-Match", "*", "Content-Type", "application/merge-patch+json"), 200, "")
		want(what, path, requests)
	}
	gone := map[string]any{"authMode": "none", "username": nil, "password": nil}
	put("the signed-in class set", started, 1000000)
	patch("an account after the other class was set", account, nil)
	patch("the account gone again", gone, started)
	put("the ceiling emptied", nil, nil)
	patch("an account beside an emptied ceiling", account, nil)
	patch("no account beside an emptied ceiling", gone, nil)
}
