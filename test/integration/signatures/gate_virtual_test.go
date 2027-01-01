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
// nothing, preview every item, and z.bin passes for them by files-a's signature: the difference is the path grant alone. The preview of the
// local files-a asks the same read: pia's counts x.bin and its signature only, sam's, a security-admin who reads nothing of files-a, is
// empty, rita's and olga's count all five files, and pia's release check of y.bin there is not found. The lists of releases ask the same
// read: rita's release of y.bin in files-a is not in pia's lists while only priv/y.bin holds it, is named pub/y.bin for her once that path
// holds the same bytes, and, with both paths deleted, stands unnamed in rita's and olga's lists alone (olga reads it in full by
// content:metadata-read); the installation's list holds files-all's release for pia. The gate of files-all is asked as the pull asks it:
// vic, whose read of files-all is narrowed to pub/** and who reads both members, pulls, previews and lists what rita does, since the gate
// is repository-level and the content is decided on the member; walt, who reads the members and not files-all, pulls nothing through it
// and previews it empty. The impact of a block of the release key lists w.bin's release at files-all, made while it was unsigned, for
// rita and not for pia, who reads no file of it. With w.bin deleted, files-all's release of it stands unnamed for rita, olga and vic, who
// read both members in full, and not for pia, who reads files-b in full and files-a in part (R-SIG-065, R-SIG-070, R-SIG-071, R-SIG-072, R-SIG-073, Q-SIG-502, Q-SIG-503, Q-SIG-504,
// Q-SIG-505, Q-SIG-509). Two locals stand for a local and a remote member: whether a member counts for a path is the same question for
// both classes, and a remote adds an upstream and a fill the assertions do not read. Integration, about 4 s (7 s alone on a loaded host),
// five files of 16 to 24 bytes and three signatures of about 120 bytes.
func TestR_SIG_065_AVirtualRepositorysPreviewAndReleaseReadAMemberWhereItsPullDoes(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "signatures"})
	rita, pia, olga, sam := st.User("rita"), st.User("pia"), st.User("olga"), st.User("sam")
	vic, walt := st.User("vic"), st.User("walt")
	st.Bind("admin", rita)
	for _, p := range []testenv.Person{pia, sam, vic, walt} {
		st.Bind("security-admin", p)
	}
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
	st.Policy("vic-all", []string{"read"}, []string{"web/files-all"}, vic)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'path', 'include', 'pub/**'
		FROM authz_policy WHERE name = 'vic-all'`)
	st.Policy("members", []string{"read"}, []string{"web/files-a", "web/files-b"}, vic, walt)
	e := &trustEnv{t: t, st: st}
	e.tokRita = st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	tokPia := st.Token(pia, scope.Scope{Inherit: true, System: []string{"repositories:read-config", "vulnerabilities:triage"}})
	tokOlga := st.Token(olga, scope.Scope{Inherit: true, System: []string{"repositories:read-config", "content:metadata-read"}})
	triager := scope.Scope{Inherit: true, System: []string{"repositories:read-config", "vulnerabilities:triage"}}
	tokSam, tokVic, tokWalt := st.Token(sam, triager), st.Token(vic, triager), st.Token(walt, triager)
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
	previewOf := func(repo, token string) preview {
		t.Helper()
		var p preview
		a := e.call("GET", "/api/v1/projects/web/repositories/"+repo+"/signatures/preview", token, nil, http.StatusOK)
		if err := json.Unmarshal(a.Body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Run("the preview counts and names what the pull serves the caller", func(t *testing.T) {
		p := previewOf("files-all", tokPia)
		if p.Examined != 3 || p.Artifacts != 2 || p.Pass != 1 || p.Refused["missing"] != 1 || len(p.Examples) != 1 ||
			p.Examples[0].Repository != "web/files-b" || p.Examples[0].Path != "priv/z.bin" || p.Examples[0].Reason != "missing" {
			t.Errorf("pia's preview: %+v; want 3 examined, 2 artifacts, x.bin passing and files-b's z.bin refused as missing", p)
		}
		for who, token := range map[string]string{"rita": e.tokRita, "olga, an auditor": tokOlga} {
			p = previewOf("files-all", token)
			if p.Examined != 6 || p.Artifacts != 4 || p.Pass != 3 || p.Refused["missing"] != 1 || len(p.Examples) != 1 || p.Examples[0].Path != "priv/y.bin" {
				t.Errorf("%s's preview: %+v; want 6 examined, 4 artifacts, 3 passing and y.bin refused as missing", who, p)
			}
		}
	})
	t.Run("a local repository's preview counts and names what the pull serves the caller", func(t *testing.T) {
		st := st.For(t)
		e := e.at(t)
		if a := st.Do(e.r, "GET", "/files/web/files-a/priv/y.bin", tokPia, nil); a.Status != http.StatusNotFound {
			t.Fatalf("pia's pull of files-a's y.bin: %d, want 404", a.Status)
		}
		if p := previewOf("files-a", tokPia); p.Examined != 2 || p.Artifacts != 1 || p.Pass != 1 || len(p.Examples) != 0 {
			t.Errorf("pia's preview of files-a: %+v; want x.bin and its signature examined, x.bin passing, no example", p)
		}
		if p := previewOf("files-a", tokSam); p.Examined != 0 || p.Artifacts != 0 || len(p.Examples) != 0 {
			t.Errorf("the preview of files-a for sam, who reads none of it: %+v; want the empty answer", p)
		}
		for who, token := range map[string]string{"rita": e.tokRita, "olga, an auditor": tokOlga} {
			if p := previewOf("files-a", token); p.Examined != 5 || p.Artifacts != 3 || p.Pass != 2 || p.Refused["missing"] != 1 ||
				len(p.Examples) != 1 || p.Examples[0].Path != "priv/y.bin" {
				t.Errorf("%s's preview of files-a: %+v; want 5 examined, 3 artifacts, 2 passing and y.bin refused as missing", who, p)
			}
		}
		// The release check of files-a judges only what the caller reads, as at files-all (Q-SIG-503).
		wantStatus(t, e.call("POST", "/api/v1/projects/web/repositories/files-a/signatures/releases", tokPia,
			map[string]string{"sha256": hex.EncodeToString(sha256Of(y)), "reason": "a file pia cannot read"}, http.StatusNotFound),
			http.StatusNotFound, `"code":"not_found"`)
	})
	t.Run("the release check decides as the pull", func(t *testing.T) {
		e := e.at(t)
		st := st.For(t)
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
	t.Run("the gate of the virtual repository decides as for the pull, and a path grant on it narrows nothing", func(t *testing.T) {
		st := st.For(t)
		e := e.at(t)
		// The gate is a read of the virtual repository itself, decided once (R-AUTHZ-009 rule 1); the content is decided on the member, so
		// vic, whose read of files-all is narrowed to pub/**, pulls priv/z.bin from the members he reads in full. walt reads the members
		// and not files-all: his pull of every path stops at the gate.
		for _, c := range []struct {
			who, token string
			want       map[string]int
		}{
			{"vic", tokVic, map[string]int{"pub/x.bin": http.StatusOK, "priv/z.bin": http.StatusOK, "priv/y.bin": http.StatusForbidden}},
			{"walt", tokWalt, map[string]int{"pub/x.bin": http.StatusNotFound, "priv/z.bin": http.StatusNotFound, "priv/y.bin": http.StatusNotFound}},
		} {
			for path, want := range c.want {
				if a := st.Do(e.r, "GET", "/files/web/files-all/"+path, c.token, nil); a.Status != want {
					t.Errorf("%s's pull of %s through files-all: %d, want %d", c.who, path, a.Status, want)
				}
			}
		}
		if p := previewOf("files-all", tokVic); p.Examined != 6 || p.Artifacts != 4 || p.Pass != 3 || p.Refused["missing"] != 1 ||
			len(p.Examples) != 1 || p.Examples[0].Path != "priv/y.bin" {
			t.Errorf("vic's preview: %+v; want rita's: 6 examined, 4 artifacts, 3 passing and y.bin refused as missing", p)
		}
		if p := previewOf("files-all", tokWalt); p.Examined != 0 || p.Artifacts != 0 || len(p.Examples) != 0 {
			t.Errorf("walt's preview of files-all, whose gate refuses him: %+v; want the empty answer", p)
		}
		var list struct{ Items []map[string]any }
		releases := "/api/v1/projects/web/repositories/files-all/signatures/releases"
		if err := json.Unmarshal(e.call("GET", releases, tokVic, nil, http.StatusOK).Body, &list); err != nil || len(list.Items) != 1 || list.Items[0]["path"] != "priv/z.bin" {
			t.Errorf("files-all's releases for vic: %v %v, want z.bin's named priv/z.bin", list.Items, err)
		}
		e.call("GET", releases, tokWalt, nil, http.StatusNotFound)
	})
	t.Run("the lists of releases name only a release the caller reads a file of", func(t *testing.T) {
		e := e.at(t)
		st := st.For(t)
		sha := hex.EncodeToString(sha256Of(y))
		// named answers the path of y's release in a list of releases, "" for one listed without a name, absent when not listed.
		named := func(list, token string) (string, bool) {
			t.Helper()
			var page struct{ Items []map[string]any }
			if err := json.Unmarshal(e.call("GET", list, token, nil, http.StatusOK).Body, &page); err != nil {
				t.Fatal(err)
			}
			for _, it := range page.Items {
				if it["sha256"] == sha {
					p, _ := it["path"].(string)
					return p, true
				}
			}
			return "", false
		}
		local := "/api/v1/projects/web/repositories/files-a/signatures/releases"
		all := "/api/v1/signatures/releases"
		e.call("POST", local, e.tokRita, map[string]string{"sha256": sha, "reason": "rita reads priv/"}, http.StatusCreated)
		for _, list := range []string{local, all} {
			if p, ok := named(list, e.tokRita); !ok || p != "priv/y.bin" {
				t.Errorf("rita's %s: y's release at %q (listed %v), want priv/y.bin", list, p, ok)
			}
			if p, ok := named(list, tokPia); ok {
				t.Errorf("pia's %s names y's release at %q, a path she does not read", list, p)
			}
		}
		// The same bytes at a path pia reads name the release for her there.
		e.put(e.tokRita, "web/files-a/pub/y.bin", y)
		for _, list := range []string{local, all} {
			if p, ok := named(list, tokPia); !ok || p != "pub/y.bin" {
				t.Errorf("pia's %s: y's release at %q (listed %v), want pub/y.bin", list, p, ok)
			}
		}
		// A virtual repository's release stands in the installation's list as in its own.
		var page struct{ Items []map[string]any }
		if err := json.Unmarshal(e.call("GET", all+"?repository=web/files-all", tokPia, nil, http.StatusOK).Body, &page); err != nil ||
			len(page.Items) != 1 || page.Items[0]["path"] != "priv/z.bin" {
			t.Errorf("pia's releases of files-all in the installation's list: %v %v, want z.bin's", page.Items, err)
		}
		// A release no stored file holds any more names nothing: it is listed to a caller who reads the repository in full.
		for _, p := range []string{"pub/y.bin", "priv/y.bin"} {
			if a := st.Do(e.r, "DELETE", "/files/web/files-a/"+p, e.tokRita, nil); a.Status != http.StatusNoContent && a.Status != http.StatusOK {
				t.Fatalf("delete %s: %d %s", p, a.Status, a.Body)
			}
		}
		for _, list := range []string{local, all} {
			for who, token := range map[string]string{"rita": e.tokRita, "olga, an auditor": tokOlga} {
				if p, ok := named(list, token); !ok || p != "" {
					t.Errorf("%s's %s: y's release at %q (listed %v), want it listed without a path", who, list, p, ok)
				}
			}
			if _, ok := named(list, tokPia); ok {
				t.Errorf("pia's %s lists y's release, which no file she reads holds", list)
			}
		}
	})
	t.Run("the impact lists a release only to a caller who reads a file of it", func(t *testing.T) {
		e := e.at(t)
		st := st.For(t)
		// w.bin, only at files-a's priv/, is released at files-all while unsigned and signed by the release key afterwards: a block of the
		// key would refuse it and z.bin there but for their releases.
		w := []byte("w: released, then signed")
		e.put(e.tokRita, "web/files-a/priv/w.bin", w)
		e.call("POST", "/api/v1/projects/web/repositories/files-all/signatures/releases", e.tokRita,
			map[string]string{"sha256": hex.EncodeToString(sha256Of(w)), "reason": "signed later"}, http.StatusCreated)
		e.put(e.tokRita, "web/files-a/priv/w.bin.asc", k.sign(t, w))
		e.waitFor("the trust of w.bin", signedTrust, "1", "files-a", "priv/w.bin")
		released := func(token string) map[string]any {
			t.Helper()
			imp := e.call("POST", "/api/v1/signatures/impact", token, map[string]any{"block": map[string]string{"kind": "fingerprint", "value": k.fp}}, http.StatusOK).JSON(t)
			out := map[string]any{}
			items, _ := imp["released"].([]any)
			for _, it := range items {
				m, _ := it.(map[string]any)
				out[m["sha256"].(string)] = m["path"]
			}
			return out
		}
		zSum, wSum := hex.EncodeToString(sha256Of(z)), hex.EncodeToString(sha256Of(w))
		if got := released(e.tokRita); len(got) != 2 || got[zSum] != "priv/z.bin" || got[wSum] != "priv/w.bin" {
			t.Errorf("rita's impact of a block of the release key: released %v, want z.bin's and w.bin's", got)
		}
		tokPiaSettings := st.Token(pia, scope.Scope{Inherit: true, System: []string{"security-settings:write"}})
		if got := released(tokPiaSettings); len(got) != 1 || got[zSum] != "priv/z.bin" {
			t.Errorf("pia's impact of a block of the release key: released %v, want z.bin's alone, w.bin lies outside her read", got)
		}
	})
	t.Run("a virtual repository's release of a deleted file is listed to who reads every member in full", func(t *testing.T) {
		e := e.at(t)
		st := st.For(t)
		if a := st.Do(e.r, "DELETE", "/files/web/files-a/priv/w.bin", e.tokRita, nil); a.Status != http.StatusNoContent && a.Status != http.StatusOK {
			t.Fatalf("delete w.bin: %d %s", a.Status, a.Body)
		}
		wSum := hex.EncodeToString(sha256Of([]byte("w: released, then signed")))
		for _, list := range []string{"/api/v1/projects/web/repositories/files-all/signatures/releases", "/api/v1/signatures/releases?repository=web/files-all"} {
			for _, c := range []struct {
				who, token string
				want       bool
			}{{"rita", e.tokRita, true}, {"olga, an auditor", tokOlga, true}, {"vic", tokVic, true}, {"pia", tokPia, false}} {
				var page struct{ Items []map[string]any }
				if err := json.Unmarshal(e.call("GET", list, c.token, nil, http.StatusOK).Body, &page); err != nil {
					t.Fatal(err)
				}
				listed := false
				for _, it := range page.Items {
					if it["sha256"] == wSum {
						listed = true
						if it["path"] != nil {
							t.Errorf("%s's %s names the deleted w.bin at %v", c.who, list, it["path"])
						}
					}
				}
				if listed != c.want {
					t.Errorf("%s's %s lists the release of the deleted w.bin: %v, want %v", c.who, list, listed, c.want)
				}
			}
		}
	})
}
