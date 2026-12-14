//go:build integration

package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The support bundles of R-OPS-027 on the running replicas of TestReplicas. Integration tier, about 1.5 s: a CPU profile of 1 s on each
// replica, the job's poll of 1 s, and a second bundle for the expiry; the download is about 50 KB, because the ring buffers hold 200
// records and the bundle asks for no heap profile, no goroutine dump and no metrics (the unit tests of internal/support write those).

// supportEnv lowers what a replica's part holds and how long a bundle collects, for the replicas of TestReplicas.
func supportEnv() []string {
	return []string{"QUADER_LOG_RING_BUFFER_RECORDS=200", "QUADER_SUPPORT_COLLECT_TIMEOUT=20s", "QUADER_SUPPORT_MAX_CPU_PROFILE_SECONDS=1"}
}

type supportBundleView struct {
	ID, State string
	Parts     []struct {
		Name, State string
		Items       []struct{ Name, State, Reason string }
	}
}

// testSupportBundles creates a bundle through the web replica, downloads it through the all replica once every replica wrote its part,
// and checks the tar and that no credential is in it; deletes it; and lets the task support-bundle-expiry delete a second bundle whose
// expiry passed.
func testSupportBundles(t *testing.T, in *install, web, all *replica) {
	admin := in.seedSupportAdmin(t)
	// The grep of R-OPS-027's acceptance criterion: a Quader token in either spelling.
	tokenShape := regexp.MustCompile(`qdr_(pat|sat|cit)_[0-9A-Za-z]{10,}|hf_qdr(pat|sat|cit)[0-9A-Za-z]{10,}`)
	call := func(r *replica, method, path, body string) (int, http.Header, []byte) {
		req, _ := http.NewRequest(method, "http://"+r.client+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+admin)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 30 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, b
	}
	create := func(body string) string {
		code, hdr, b := call(web, http.MethodPost, "/api/v1/system/support-bundles", body)
		var out struct {
			ID  string
			Job struct{ ID, Kind string }
		}
		if err := json.Unmarshal(b, &out); code != 202 || err != nil || out.ID == "" || out.Job.Kind != "support-bundle-collect" ||
			!strings.HasSuffix(hdr.Get("Location"), "/api/v1/system/jobs/"+out.Job.ID) {
			t.Fatalf("create: %d %s %v", code, b, hdr)
		}
		return out.ID
	}
	read := func(id string) supportBundleView {
		code, _, b := call(all, http.MethodGet, "/api/v1/system/support-bundles/"+id, "")
		var v supportBundleView
		if err := json.Unmarshal(b, &v); code != 200 || err != nil {
			t.Fatalf("read: %d %s", code, b)
		}
		return v
	}
	settled := func(id string) supportBundleView {
		var v supportBundleView
		waitFor(t, "the bundle to end its collection", 20*time.Second, func() bool { v = read(id); return v.State != "collecting" })
		return v
	}

	// A request with the admin token, so that the ring buffers have a credential to keep out.
	web.get(t, "/api/v1/system/info", "Authorization", "Bearer "+admin)

	if code, _, b := call(web, http.MethodPost, "/api/v1/system/support-bundles", `{"name":"x","include":{"cpuProfileSeconds":2}}`); code != 422 ||
		!strings.Contains(string(b), `"/include/cpuProfileSeconds"`) {
		t.Fatalf("a CPU profile above support.max_cpu_profile_seconds: %d %s", code, b)
	}
	id := create(`{"name":"it-case","description":"R-OPS-027","include":{"goroutineDumps":0,"heapProfile":false,"metrics":false,` +
		`"cpuProfileSeconds":1,"slowQueries":true}}`)
	if code, _, b := call(all, http.MethodGet, "/api/v1/system/support-bundles/"+id+"/download", ""); code != 409 ||
		!strings.Contains(string(b), "support_bundle_collecting") {
		t.Errorf("a download while the replicas profile for 1 s: %d %s", code, b)
	}
	v := settled(id)
	if v.State != "ready" {
		t.Fatalf("the bundle ended %s: %+v", v.State, v)
	}
	var parts []string
	for _, p := range v.Parts {
		if p.State != "collected" {
			t.Errorf("part %s is %s", p.Name, p.State)
		}
		parts = append(parts, p.Name)
	}
	wantParts := []string{"cluster", "replica/quader-all-it", "replica/quader-web-it", "replica/quader-worker-it"}
	if !slices.Equal(parts, wantParts) {
		t.Errorf("parts %v, want %v", parts, wantParts)
	}

	code, hdr, tarball := call(all, http.MethodGet, "/api/v1/system/support-bundles/"+id+"/download", "")
	if code != 200 || hdr.Get("Content-Type") != "application/x-tar" || hdr.Get("Content-Encoding") != "" {
		t.Fatalf("download: %d %v", code, hdr)
	}
	t.Logf("the download: %d bytes", len(tarball))
	entries := untarAll(t, bytes.NewReader(tarball))
	var names []string
	for _, e := range entries {
		names = append(names, e.name)
	}
	wantEntries := []string{"MANIFEST.json", "cluster.tar.gz", "replica/quader-all-it.tar.gz", "replica/quader-web-it.tar.gz", "replica/quader-worker-it.tar.gz"}
	if !slices.Equal(names, wantEntries) {
		t.Fatalf("entries %v, want %v", names, wantEntries)
	}
	secrets := []string{admin, in.admin}
	for _, k := range []string{"QUADER_TEST_PG_PASSWORD"} {
		if s := testenv.Get(t, k); len(s) >= 10 {
			secrets = append(secrets, s)
		}
	}
	if vk := testenv.ValkeyConfig(t); len(vk.Password) >= 10 {
		secrets = append(secrets, vk.Password)
	}
	files := map[string]string{}
	for _, e := range entries {
		if e.name == "MANIFEST.json" {
			files[e.name] = e.body
			continue
		}
		for _, f := range untarAll(t, gunzip(t, e.body)) {
			files[e.name+"/"+f.name] = f.body
		}
	}
	for name, body := range files {
		if strings.HasSuffix(name, ".pb.gz") {
			continue
		}
		if m := tokenShape.FindString(body); m != "" {
			t.Errorf("%s holds a token: %s…", name, m[:12])
		}
		for _, s := range secrets {
			if strings.Contains(body, s) {
				t.Errorf("%s holds a credential of the installation", name)
			}
		}
	}
	for _, f := range []string{
		"cluster.tar.gz/system-info.json", "cluster.tar.gz/effective-config.json", "cluster.tar.gz/replicas.json",
		"cluster.tar.gz/tasks.json", "cluster.tar.gz/database.json", "replica/quader-web-it.tar.gz/logs.jsonl",
		"replica/quader-worker-it.tar.gz/cpu.pb.gz", "replica/quader-all-it.tar.gz/valkey.json",
	} {
		if files[f] == "" {
			t.Errorf("the download lacks %s", f)
		}
	}
	if m := files["MANIFEST.json"]; !strings.Contains(m, `"config-export.json"`) || !strings.Contains(m, "configuration as code") ||
		!strings.Contains(m, `"neverIncluded"`) {
		t.Errorf("MANIFEST.json does not list the absent configuration export: %s", m)
	}
	for _, action := range []string{"system.support_bundle_created", "system.support_bundle_downloaded"} {
		if n := scalarInt(t, in, `SELECT count(*) FROM audit_event WHERE action = $1`, action); n != 1 {
			t.Errorf("%d events %s", n, action)
		}
	}

	if code, _, b := call(all, http.MethodDelete, "/api/v1/system/support-bundles/"+id, ""); code != 204 {
		t.Fatalf("delete: %d %s", code, b)
	}
	if code, _, _ := call(web, http.MethodGet, "/api/v1/system/support-bundles/"+id, ""); code != 404 {
		t.Errorf("a deleted bundle answers %d", code)
	}
	if code, _, _ := call(web, http.MethodDelete, "/api/v1/system/support-bundles/"+id, ""); code != 404 {
		t.Errorf("a second delete answers %d", code)
	}
	if n := scalarInt(t, in, `SELECT count(*) FROM support_bundle_part WHERE bundle_id = $1::uuid`, id); n != 0 {
		t.Errorf("%d parts of the deleted bundle stay", n)
	}

	// The expiry: a bundle whose expiry passed is gone after a run of the task.
	old := create(`{"name":"it-expiry","include":{"logs":false,"goroutineDumps":0,"heapProfile":false,"metrics":false,` +
		`"systemInfo":false,"effectiveConfig":false,"configExport":false,"database":false,"jobs":false}}`)
	settled(old)
	if _, err := in.conn.Exec(context.Background(), `UPDATE support_bundle SET expires_at = now() - interval '1 second' WHERE id = $1::uuid`, old); err != nil {
		t.Fatal(err)
	}
	if code, _, b := call(web, http.MethodPost, "/api/v1/system/tasks/support-bundle-expiry/run", ""); code != 202 {
		t.Fatalf("run support-bundle-expiry: %d %s", code, b)
	}
	waitFor(t, "the expired bundle to be gone", 15*time.Second, func() bool {
		return scalarInt(t, in, `SELECT count(*) FROM support_bundle WHERE id = $1::uuid`, old) == 0
	})
	if n := scalarInt(t, in, `SELECT count(*) FROM support_bundle_part WHERE bundle_id = $1::uuid`, old); n != 0 {
		t.Errorf("%d parts of the expired bundle stay", n)
	}
}

// seedSupportAdmin writes a PAT of the installation's admin user that may exercise its system roles (scope admin), as the role admin
// of the support bundles' operations asks.
func (in *install) seedSupportAdmin(t *testing.T) string {
	t.Helper()
	raw, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	h := token.Hash(raw)
	if _, err := in.conn.Exec(context.Background(), `INSERT INTO api_token (id, type, secret_sha256, hint, principal_id, description, scope, created_via, expires_at)
		SELECT gen_random_uuid(), $1, $2, $3, p.id, 'test', $4::text::jsonb, 'admin-cli', now() + interval '1 day' FROM principal p WHERE p.name = 'srv-admin'`,
		string(token.TypePAT), h[:], token.Hint(raw), string(scope.Scope{Inherit: true, Admin: true}.Marshal())); err != nil {
		t.Fatal(err)
	}
	return raw
}

type tarEntry struct{ name, body string }

func untarAll(t *testing.T, r io.Reader) []tarEntry {
	t.Helper()
	tr := tar.NewReader(r)
	var out []tarEntry
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, tarEntry{h.Name, string(b)})
	}
}

func gunzip(t *testing.T, s string) io.Reader {
	t.Helper()
	gz, err := gzip.NewReader(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return gz
}
