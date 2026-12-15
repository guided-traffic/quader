//go:build integration

package signatures

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_065_AVirtualRepositorysPreviewAndReleaseReadAMemberWhereItsPullDoes: the gated virtual repository files-all over files-b, then
// files-a (generic, local). files-a holds pub/x.bin and priv/z.bin, each signed by the release key, and the unsigned priv/y.bin; files-b
// holds z.bin's bytes unsigned. pia, a security-admin, reads files-all and files-b, and of files-a only the path pattern pub/**. Her pull is
// the reference: x.bin is served, z.bin (from files-b) is refused as missing, since its signature lies on a path of files-a she does not read
// through files-all, and y.bin is not found. Her preview of files-all examines and names only what she pulls, z.bin of files-b refused; the
// release check decides as her pull: y.bin's digest is not found, z.bin's is released as missing, after which her pull serves it, and
// files-all's releases list it for her. rita, an administrator, and olga, an auditor who reads every repository's metadata and pulls
// nothing, preview every item, and z.bin passes for them by files-a's signature: the difference is the path grant alone (R-SIG-065, R-SIG-070, R-SIG-072, Q-SIG-502, Q-SIG-503). Two locals stand for a local and a remote
// member: whether a member counts for a path is the same question for both classes, and a remote adds an upstream and a fill the
// assertions do not read. Integration, about 2 s (6 s alone on a loaded host), four files of 16 bytes and two
// signatures of about 120 bytes.
func TestR_SIG_065_AVirtualRepositorysPreviewAndReleaseReadAMemberWhereItsPullDoes(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "signatures"})
	rita, pia, olga := st.User("rita"), st.User("pia"), st.User("olga")
	st.Bind("admin", rita)
	st.Bind("security-admin", pia)
	st.Bind("auditor", olga)
	st.Repository("web/files-a", "local", "generic", `{}`)
	st.Repository("web/files-b", "local", "generic", `{}`)
	st.Repository("web/files-all", "virtual", "generic", `{"signatures":{"onlyVerified":true}}`)
	for i, m := range []string{"files-b", "files-a"} {
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = 'files-all' AND m.key = $1`, m, i)
	}
	st.Policy("pia-reads", []string{"read"}, []string{"web/files-all", "web/files-b"}, pia)
	st.Policy("pia-public", []string{"read"}, []string{"web/files-a"}, pia)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'path', 'include', 'pub/**'
		FROM authz_policy WHERE name = 'pia-public'`)
	e := &trustEnv{t: t, st: st}
	e.tokRita = st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	tokPia := st.Token(pia, scope.Scope{Inherit: true, System: []string{"repositories:read-config", "vulnerabilities:triage"}})
	tokOlga := st.Token(olga, scope.Scope{Inherit: true, System: []string{"repositories:read-config", "content:metadata-read"}})
	env := []string{"QUADER_API_RATE_LIMITS_ENABLED=false", "QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_CLUSTER_EPOCH_POLL_INTERVAL=500ms"}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web1", Env: env})
	st.Start(t, testenv.ReplicaOptions{Name: "worker1", Role: "worker", Env: env})

	k := newReleaseKey(t)
	x, y, z := []byte("x: a public file"), []byte("y: a private one"), []byte("z: signed in a/b")
	e.put(e.tokRita, "web/files-a/pub/x.bin", x)
	e.put(e.tokRita, "web/files-a/pub/x.bin.asc", k.sign(t, x))
	e.put(e.tokRita, "web/files-a/priv/y.bin", y)
	e.put(e.tokRita, "web/files-a/priv/z.bin", z)
	e.put(e.tokRita, "web/files-a/priv/z.bin.asc", k.sign(t, z))
	e.put(e.tokRita, "web/files-b/priv/z.bin", z)
	e.call("POST", "/api/v1/signatures/anchors", e.tokRita, map[string]any{
		"key": "release-key", "title": "Release key", "kind": "openpgp", "openpgp": map[string]string{"keys": string(k.public)},
	}, http.StatusCreated)
	e.waitFor("the trust of x.bin", signedTrust, "1", "files-a", "pub/x.bin")
	e.waitFor("the trust of z.bin", signedTrust, "1", "files-a", "priv/z.bin")

	// The pull through files-all is the reference.
	for _, c := range []struct {
		token, path string
		want        int
	}{
		{tokPia, "pub/x.bin", http.StatusOK},
		{tokPia, "priv/z.bin", http.StatusForbidden},
		{tokPia, "priv/y.bin", http.StatusNotFound},
		{e.tokRita, "priv/z.bin", http.StatusOK},
	} {
		if a := st.Do(e.r, "GET", "/files/web/files-all/"+c.path, c.token, nil); a.Status != c.want {
			t.Fatalf("the pull of %s through files-all: %d, want %d: %s", c.path, a.Status, c.want, a.Body)
		}
	}

	type preview struct {
		Examined, Artifacts, Pass int
		Refused                   map[string]int
		Examples                  []struct{ Repository, Path, Reason string }
	}
	previewOf := func(token string) preview {
		t.Helper()
		var p preview
		a := e.call("GET", "/api/v1/projects/web/repositories/files-all/signatures/preview", token, nil, http.StatusOK)
		if err := json.Unmarshal(a.Body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Run("the preview counts and names what the pull serves the caller", func(t *testing.T) {
		p := previewOf(tokPia)
		if p.Examined != 3 || p.Artifacts != 2 || p.Pass != 1 || p.Refused["missing"] != 1 || len(p.Examples) != 1 ||
			p.Examples[0].Repository != "web/files-b" || p.Examples[0].Path != "priv/z.bin" || p.Examples[0].Reason != "missing" {
			t.Errorf("pia's preview: %+v; want 3 examined, 2 artifacts, x.bin passing and files-b's z.bin refused as missing", p)
		}
		for who, token := range map[string]string{"rita": e.tokRita, "olga, an auditor": tokOlga} {
			p = previewOf(token)
			if p.Examined != 6 || p.Artifacts != 4 || p.Pass != 3 || p.Refused["missing"] != 1 || len(p.Examples) != 1 || p.Examples[0].Path != "priv/y.bin" {
				t.Errorf("%s's preview: %+v; want 6 examined, 4 artifacts, 3 passing and y.bin refused as missing", who, p)
			}
		}
	})
	t.Run("the release check decides as the pull", func(t *testing.T) {
		sha := func(b []byte) string { return hex.EncodeToString(sha256Of(b)) }
		releases := "/api/v1/projects/web/repositories/files-all/signatures/releases"
		// The file pia cannot read is not found as a file, in a repository she reads (not repository_not_found).
		wantStatus(t, e.call("POST", releases, tokPia, map[string]string{"sha256": sha(y), "reason": "a file pia cannot read"}, http.StatusNotFound),
			http.StatusNotFound, `"code":"not_found"`)
		e.call("POST", releases, e.tokRita, map[string]string{"sha256": sha(z), "reason": "rita reads its signature"}, http.StatusConflict)
		rel := e.call("POST", releases, tokPia, map[string]string{"sha256": sha(z), "reason": "the pull refuses it"}, http.StatusCreated).JSON(t)
		if rel["refusedReason"] != "missing" {
			t.Errorf("pia's release of z.bin: %v, want refusedReason missing", rel)
		}
		if a := st.Do(e.r, "GET", "/files/web/files-all/priv/z.bin", tokPia, nil); a.Status != http.StatusOK {
			t.Errorf("the pull of z.bin after its release: %d, want 200", a.Status)
		}
		var list struct{ Items []map[string]any }
		if err := json.Unmarshal(e.call("GET", releases, tokPia, nil, http.StatusOK).Body, &list); err != nil || len(list.Items) != 1 || list.Items[0]["sha256"] != sha(z) {
			t.Errorf("files-all's releases for pia: %v %v", list.Items, err)
		}
	})
}
