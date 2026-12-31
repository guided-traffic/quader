//go:build integration

package signatures

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Stage 3, package 2 against the stack (signatures.md R-SIG-070 to R-SIG-073): the releases of a repository's gate, the impact of a change
// of anchors before it is saved, the preview before the gate is switched on, and the API's refused downloads and members. One web replica
// and a worker; signatures are made in the test with two OpenPGP keys of its own (R-SIG-042's third way).

// gateUsers are the callers of the stage-3 operations beside the trust environment's: an auditor whose token carries the triage right,
// a security-admin without read on web's repositories, and a reader of web who may not push.
type gateUsers struct {
	tokAuditor, tokSam, tokRex string
}

// newReleasesEnv is the trust environment with files-second (a second generic repository of web), ops/files, which only an administrator
// and an auditor read, and the callers of gateUsers, all seeded before the replicas start.
func newReleasesEnv(t *testing.T) (*trustEnv, gateUsers) {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "signatures"})
	rita, owen, mia, dave := st.User("rita"), st.User("owen"), st.User("mia"), st.User("dave")
	olga, sam, rex := st.User("olga"), st.User("sam"), st.User("rex")
	st.Bind("admin", rita)
	st.Bind("auditor", olga)
	st.Bind("security-admin", sam)
	st.Repository("web/files-internal", "local", "generic", `{}`)
	st.Repository("web/files-second", "local", "generic", `{}`)
	st.Repository("web/docker-local", "local", "oci", `{"signatures":{"onlyVerified":true}}`)
	st.Repository("ops/files", "local", "generic", `{}`)
	st.Member("web", rex, "reader")
	st.Member("web", owen, "owner")
	st.Member("web", mia, "developer")
	e := &trustEnv{t: t, st: st}
	e.tokRita = st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	e.tokOwen = st.Token(owen, scope.Scope{Inherit: true, Admin: true})
	e.tokMia = st.Token(mia, scope.Default())
	e.tokDave = st.Token(dave, scope.Default())
	u := gateUsers{
		tokAuditor: st.Token(olga, scope.Scope{Inherit: true, System: []string{"settings:read", "content:metadata-read", "vulnerabilities:triage"}}),
		tokSam:     st.Token(sam, scope.Scope{Inherit: true, System: []string{"vulnerabilities:triage"}}),
		tokRex:     st.Token(rex, scope.Default()),
	}
	env := []string{"QUADER_API_RATE_LIMITS_ENABLED=false", "QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_CLUSTER_EPOCH_POLL_INTERVAL=500ms"}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web1", Env: env})
	st.Start(t, testenv.ReplicaOptions{Name: "worker1", Role: "worker", Env: env})
	return e, u
}

const signedTrust = `SELECT count(*)::text FROM signature_trust t JOIN signatures s ON s.id = t.signature_id
	JOIN items i ON i.blob_sha256 = s.subject_sha256 JOIN repositories r ON r.id = i.repo_id
	WHERE r.key = $1 AND i.path = $2 AND t.project_id IS NULL AND t.state = 'internal'`

// TestR_SIG_070_ReleasesPreviewImpactAndTheAPI: an auditor releases an unsigned file and a file whose signer no anchor knows yet in
// files-internal (201, signature.release.granted); the unsigned one is served there and refused in files-second, which holds the same
// bytes; an Owner's release answers 403, a security-admin without read 404; the withdrawal refuses it again and journals
// signature.release.withdrawn (R-SIG-070). With the release key and a second key as anchors, the impact of removing the release key's
// anchor counts the two files only it knows (one per gated repository), not the file the second key signed too nor the released one, and a
// block of its fingerprint counts the same two (R-SIG-071). The preview of files-internal answers 3 passing and 1 missing with any anchor,
// and 2 passing, 1 not_chosen and 1 missing with only the second key's anchor (R-SIG-072; the specification's company CA is a second
// OpenPGP key here). The refused downloads list one row per artifact with its count for an administrator and an auditor, none for a
// caller without a grant, 401 anonymously; the items answer and the file's signatures answer carry refused and gate, the accepted anchors
// for a manager and null for a plain reader; the releases list answers the auditor (R-SIG-073). The pusher of an image reads it in a gated OCI repository to sign it, its HEAD counted nowhere and its
// GET once as a writer's read, a reader is refused with the image's name (R-SIG-064, Q-SIG-211, Q-SIG-213, Q-SIG-422). A refused image
// index answers each platform's decision, and a released platform is served by its digest (indexPlatforms). A block lists the
// released artifacts of its signer apart and withdraws them only when asked; the installation's list of releases (R-SIG-071, Q-SIG-424,
// blockReleases). Each of the three lists filtered by a repository the caller does not read answers as filtered by a missing one
// (R-AUTHZ-016). Integration, about 8 s, files and an image of a few bytes to a kilobyte.
func TestR_SIG_070_ReleasesPreviewImpactAndTheAPI(t *testing.T) {
	e, u := newReleasesEnv(t)
	k1, k2 := newReleaseKey(t), newReleaseKey(t)
	file := func(b byte) []byte {
		out := make([]byte, 1024)
		out[0] = b
		return out
	}
	a, b, r, c, unsigned := file(1), file(2), file(3), file(4), file(5)
	e.put(e.tokRita, "web/files-internal/tools/a.bin", a)
	e.put(e.tokRita, "web/files-internal/tools/a.bin.asc", k1.sign(t, a))
	e.put(e.tokRita, "web/files-internal/tools/b.bin", b)
	e.put(e.tokRita, "web/files-internal/tools/b.bin.asc", k1.sign(t, b))
	e.put(e.tokRita, "web/files-internal/tools/b.bin.sig", k2.sign(t, b))
	e.put(e.tokRita, "web/files-internal/tools/r.bin", r)
	e.put(e.tokRita, "web/files-internal/tools/r.bin.asc", k1.sign(t, r))
	e.put(e.tokRita, "web/files-internal/tools/u.bin", unsigned)
	e.put(e.tokRita, "web/files-second/tools/c.bin", c)
	e.put(e.tokRita, "web/files-second/tools/c.bin.asc", k1.sign(t, c))
	e.put(e.tokRita, "web/files-second/tools/u.bin", unsigned)
	e.waitFor("the check of r.bin's signature", stateOf, "no_key", "files-internal", "tools/r.bin")
	for _, repo := range []string{"files-internal", "files-second"} {
		path := "/api/v1/projects/web/repositories/" + repo
		cur := e.call("GET", path, e.tokRita, nil, http.StatusOK)
		e.call("PATCH", path, e.tokRita, map[string]any{"signatures": map[string]any{"onlyVerified": true}}, http.StatusOK, "If-Match", cur.Header.Get("ETag"))
	}
	releases := "/api/v1/projects/web/repositories/files-internal/signatures/releases"
	sha := func(path string) string {
		return e.st.Text(`SELECT encode(i.blob_sha256, 'hex') FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'files-internal' AND i.path = $1`, path)
	}
	download := func(repo, path string) int {
		return e.st.Do(e.r, "GET", "/files/web/"+repo+"/"+path, e.tokRita, nil).Status
	}

	t.Run("R-SIG-070 a release passes in its repository alone, an Owner cannot release, a withdrawal is journaled", func(t *testing.T) {
		e := e.at(t)
		body := func(path string) map[string]string {
			return map[string]string{"sha256": sha(path), "reason": "confirmed with the vendor"}
		}
		e.call("POST", releases, e.tokOwen, body("tools/u.bin"), http.StatusForbidden)
		e.call("POST", releases, u.tokSam, body("tools/u.bin"), http.StatusNotFound)
		rel := e.call("POST", releases, u.tokAuditor, body("tools/u.bin"), http.StatusCreated).JSON(t)
		if rel["refusedReason"] != "missing" || rel["repository"] != "web/files-internal" {
			t.Fatalf("%v", rel)
		}
		if got := e.call("POST", releases, u.tokAuditor, body("tools/r.bin"), http.StatusCreated).JSON(t); got["refusedReason"] != "untrusted" {
			t.Fatalf("%v", got)
		}
		e.call("POST", releases, u.tokAuditor, body("tools/u.bin"), http.StatusConflict)
		if download("files-internal", "tools/u.bin") != http.StatusOK || download("files-second", "tools/u.bin") != http.StatusForbidden {
			t.Fatal("the release is not the repository's alone")
		}
		e.call("DELETE", releases+"/"+sha("tools/u.bin"), u.tokAuditor, nil, http.StatusNoContent)
		if download("files-internal", "tools/u.bin") != http.StatusForbidden {
			t.Fatal("the withdrawn release still passes")
		}
		if n := withdrawalsJournaled(t, e.st, "web/files-internal"); n != 1 {
			t.Fatalf("%d journal entries of the withdrawal", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'signature.release.granted'`); n != 2 {
			t.Fatalf("%d grants recorded", n)
		}
	})

	e.call("POST", "/api/v1/signatures/anchors", e.tokRita, map[string]any{
		"key": "second-key", "title": "Second key", "kind": "openpgp", "openpgp": map[string]string{"keys": string(k2.public)},
	}, http.StatusCreated)
	e.call("POST", "/api/v1/signatures/anchors", e.tokRita, map[string]any{
		"key": "release-key", "title": "Release key", "kind": "openpgp", "openpgp": map[string]string{"keys": string(k1.public)},
	}, http.StatusCreated)
	e.waitFor("the trust of a.bin", signedTrust, "1", "files-internal", "tools/a.bin")
	e.waitFor("the trust of b.bin's two signatures", signedTrust, "2", "files-internal", "tools/b.bin")
	e.waitFor("the trust of c.bin", signedTrust, "1", "files-second", "tools/c.bin")
	e.gatePasses("files-internal", "tools/a.bin") // by the release key, whose anchor is the last created: the replica holds both

	t.Run("R-SIG-070 a file the gate passes cannot be released", func(t *testing.T) {
		e := e.at(t)
		e.call("POST", releases, u.tokAuditor, map[string]string{"sha256": sha("tools/a.bin"), "reason": "x"}, http.StatusConflict)
	})
	t.Run("R-SIG-071 the impact counts what only the release key passes", func(t *testing.T) {
		e := e.at(t)
		id := e.st.Number(`SELECT id FROM signature_anchors WHERE key = 'release-key'`)
		e.call("POST", "/api/v1/signatures/impact", e.tokOwen, map[string]any{"anchor": id, "change": "remove"}, http.StatusForbidden)
		imp := e.call("POST", "/api/v1/signatures/impact", e.tokRita, map[string]any{"anchor": id, "change": "remove"}, http.StatusOK).JSON(t)
		if imp["artifacts"] != float64(2) || imp["repositories"] != float64(2) || imp["complete"] != true || imp["bound"] != "exact" {
			t.Fatalf("remove: %v", imp)
		}
		blk := e.call("POST", "/api/v1/signatures/impact", e.tokRita, map[string]any{"block": map[string]string{"kind": "fingerprint", "value": k1.fp}}, http.StatusOK).JSON(t)
		if blk["artifacts"] != float64(2) {
			t.Fatalf("block: %v", blk)
		}
	})
	t.Run("R-SIG-072 the preview counts per reason with any and with chosen anchors", func(t *testing.T) {
		e := e.at(t)
		preview := "/api/v1/projects/web/repositories/files-internal/signatures/preview"
		var p struct {
			Examined, Artifacts, Pass int
			Complete                  bool
			Refused                   map[string]int
			Examples                  []map[string]any
		}
		decode := func(a testenv.Answer) {
			t.Helper()
			p.Refused = nil
			if err := json.Unmarshal(a.Body, &p); err != nil {
				t.Fatal(err)
			}
		}
		decode(e.call("GET", preview, e.tokOwen, nil, http.StatusOK))
		if p.Artifacts != 4 || p.Pass != 3 || p.Refused["missing"] != 1 || !p.Complete || len(p.Examples) != 1 || p.Examples[0]["path"] != "tools/u.bin" {
			t.Fatalf("any anchor: %+v", p)
		}
		decode(e.call("GET", preview+"?anchors=installation/second-key", e.tokOwen, nil, http.StatusOK))
		if p.Pass != 2 || p.Refused["notChosen"] != 1 || p.Refused["missing"] != 1 {
			t.Fatalf("the second key only: %+v", p)
		}
		e.call("GET", preview, e.tokMia, nil, http.StatusForbidden)
	})
	t.Run("R-SIG-073 the refused downloads, the members refused and gate, and the releases list", func(t *testing.T) {
		e := e.at(t)
		download("files-internal", "tools/u.bin")
		if got := e.st.Text(`SELECT f.reason || ' ' || f.count::text FROM signature_refusals f JOIN repositories r ON r.id = f.repo_id WHERE r.key = 'files-internal'`); got != "missing 2" {
			t.Fatalf("the refused download: %q", got)
		}
		count := func(token string) int {
			var page struct{ Items []map[string]any }
			if err := json.Unmarshal(e.call("GET", "/api/v1/signatures/refusals", token, nil, http.StatusOK).Body, &page); err != nil {
				t.Fatal(err)
			}
			return len(page.Items)
		}
		if n := count(e.tokRita); n != 2 {
			t.Fatalf("an administrator sees %d refused downloads, want 2 (files-internal and files-second)", n)
		}
		if n := count(u.tokAuditor); n != 2 {
			t.Fatalf("an auditor sees %d", n)
		}
		if n := count(e.tokDave); n != 0 {
			t.Fatalf("a caller without a grant sees %d", n)
		}
		e.call("GET", "/api/v1/signatures/refusals", "", nil, http.StatusUnauthorized)
		item := e.call("GET", "/api/v1/projects/web/repositories/files-internal/items?path=tools/u.bin", e.tokRita, nil, http.StatusOK).JSON(t)
		if sig, _ := item["signatures"].(map[string]any); sig["refused"] != true || sig["refusedReason"] != "missing" {
			t.Fatalf("the item's member: %v", item["signatures"])
		}
		rep := e.call("GET", "/api/v1/projects/web/repositories/files-internal/signatures?path=tools/a.bin", e.tokRita, nil, http.StatusOK).JSON(t)
		if g, _ := rep["gate"].(map[string]any); g["decision"] != "pass" || g["passedBy"].(map[string]any)["kind"] != "signature" {
			t.Fatalf("the file's gate: %v", rep["gate"])
		} else if list, ok := g["anchors"].([]any); !ok || len(list) != 0 {
			t.Fatalf("a manager reads the accepted anchors %v, want an empty list: any anchor", g["anchors"])
		}
		// A plain reader is told what the gate decides, not which anchors the repository accepts (Q-SIG-2080).
		rep = e.call("GET", "/api/v1/projects/web/repositories/files-internal/signatures?path=tools/a.bin", u.tokRex, nil, http.StatusOK).JSON(t)
		g, _ := rep["gate"].(map[string]any)
		if anchors, has := g["anchors"]; !has || anchors != nil || g["decision"] != "pass" {
			t.Fatalf("a plain reader's gate: %v", rep["gate"])
		}
		var list struct{ Items []map[string]any }
		if err := json.Unmarshal(e.call("GET", releases, u.tokAuditor, nil, http.StatusOK).Body, &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Items) != 1 || list.Items[0]["sha256"] != sha("tools/r.bin") {
			t.Fatalf("the releases: %v", list.Items)
		}
		e.call("GET", releases, e.tokDave, nil, http.StatusNotFound)
	})
	t.Run("R-SIG-064 a writer reads an image of a gated repository to sign it; a reader is refused in the client's words", func(t *testing.T) {
		e := e.at(t)
		cfg, layer := []byte(`{"architecture":"amd64","os":"linux"}`), []byte("a layer of a few bytes")
		digest := func(b []byte) string { return "sha256:" + hex.EncodeToString(sha256Of(b)) }
		v2 := "/v2/web/docker-local/app"
		for _, b := range [][]byte{cfg, layer} {
			if a := e.st.Do(e.r, "POST", v2+"/blobs/uploads/?digest="+digest(b), e.tokRita, b, "Content-Type", "application/octet-stream"); a.Status != http.StatusCreated {
				t.Fatalf("blob: %d %s", a.Status, a.Body)
			}
		}
		manifest, _ := json.Marshal(map[string]any{
			"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
			"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digest(cfg), "size": len(cfg)},
			"layers": []any{map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar", "digest": digest(layer), "size": len(layer)}},
		})
		if a := e.st.Do(e.r, "PUT", v2+"/manifests/1.0", e.tokRita, manifest, "Content-Type", "application/vnd.oci.image.manifest.v1+json"); a.Status != http.StatusCreated {
			t.Fatalf("manifest: %d %s", a.Status, a.Body)
		}
		byDigest := v2 + "/manifests/" + digest(manifest)
		const byWriter = `quader_signatures_downloads_by_writer_total{reason="missing"}`
		// A HEAD (a push's check whether the manifest exists, a signing tool's resolution) reads no content and is counted nowhere; the
		// GET is (Q-SIG-422).
		for _, step := range []struct {
			method string
			want   float64 // -1: no series yet
		}{{"HEAD", -1}, {"GET", 1}} {
			if a := e.st.Do(e.r, step.method, byDigest, e.tokRita, nil); a.Status != http.StatusOK {
				t.Fatalf("the writer's %s to sign: %d %s", step.method, a.Status, a.Body)
			}
			if got := testenv.MetricValue(e.r.Metrics(t), byWriter); got != step.want {
				t.Fatalf("after the writer's %s %s = %v, want %v", step.method, byWriter, got, step.want)
			}
		}
		a := e.st.Do(e.r, "GET", v2+"/manifests/1.0", u.tokRex, nil)
		if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "Quader refused app:1.0 of web/docker-local: it has no signature of its publisher or its build") {
			t.Fatalf("the reader: %d %s", a.Status, a.Body)
		}
	})
	t.Run("R-SIG-073 a refused image index names each platform's decision, and a passing platform is served by its digest", func(t *testing.T) {
		e := e.at(t)
		indexPlatforms(t, e, u)
	})
	t.Run("R-SIG-071 a block lists the released artifacts of its signer and withdraws them only when asked; the installation's list of releases", func(t *testing.T) {
		e := e.at(t)
		blockReleases(t, e, u, k1, sha, download)
	})
	// After the blocks, so that each of the three lists has an entry in web.
	t.Run("R-AUTHZ-016 a list of a repository the caller does not read answers as that of a missing one", func(t *testing.T) {
		e := e.at(t)
		e.waitFor("the blocked signer", installationTrust, "blocked", "files-second", "tools/d.bin")
		for _, list := range []string{"findings", "refusals", "releases"} {
			ask := func(token, query string) string {
				return string(e.call("GET", "/api/v1/signatures/"+list+query, token, nil, http.StatusOK).Body)
			}
			hidden := ask(u.tokRex, "?repository=ops/files")
			var page struct {
				Items      []any
				NextCursor *string
			}
			if err := json.Unmarshal([]byte(hidden), &page); err != nil || len(page.Items) != 0 || page.NextCursor != nil {
				t.Fatalf("%s of a hidden repository: %s (%v)", list, hidden, err)
			}
			for who, token := range map[string]string{"a reader of web": u.tokRex, "an auditor": u.tokAuditor} {
				if all := ask(token, ""); all == hidden {
					t.Fatalf("%s: %s sees no entry, so the filter shows nothing", list, who)
				}
				for _, missing := range []string{"ops/none", "none/files"} {
					if got := ask(token, "?repository="+missing); got != hidden {
						t.Fatalf("%s of %s for %s: %s, of a hidden repository %s", list, missing, who, got, hidden)
					}
				}
			}
		}
	})
}

// gatePasses waits until the replica's gate passes a file, at most 10 s: a stored trust row counts once the replica's snapshot of anchors
// and blocks holds its anchor, within the propagation bound (R-SIG-066). It reads the file's signatures answer, which records no refusal.
func (e *trustEnv) gatePasses(repo, path string) {
	e.t.Helper()
	var gate any
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		gate = e.call("GET", "/api/v1/projects/web/repositories/"+repo+"/signatures?path="+path, e.tokRita, nil, http.StatusOK).JSON(e.t)["gate"]
		if g, _ := gate.(map[string]any); g["decision"] == "pass" {
			return
		}
	}
	e.t.Fatalf("the gate of %s does not pass %s: %v", repo, path, gate)
}

// blockReleases: r.bin of files-internal was released while its signer (the release key) was unknown, d.bin of files-second is signed by a
// third key no anchor knows and released. The impact of a block lists each apart with its release and counts neither (Q-SIG-424); the
// installation's list answers both to a reader of web and an auditor, none to a caller without a grant, and filters by repository, by a
// signer and by an anchor. A block of the third key without a choice leaves d.bin's release passing it; a block of the release key that
// names r.bin's release withdraws it in the same act, journaled with the block as its cause.
func blockReleases(t *testing.T, e *trustEnv, u gateUsers, k1 releaseKey, sha func(string) string, download func(repo, path string) int) {
	t.Helper()
	k3 := newReleaseKey(t)
	d := make([]byte, 1024)
	d[0] = 6
	e.put(e.tokRita, "web/files-second/tools/d.bin", d)
	e.put(e.tokRita, "web/files-second/tools/d.bin.asc", k3.sign(t, d))
	e.waitFor("the check of d.bin's signature", stateOf, "no_key", "files-second", "tools/d.bin")
	dSum := e.st.Text(`SELECT encode(i.blob_sha256, 'hex') FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'files-second' AND i.path = 'tools/d.bin'`)
	e.call("POST", "/api/v1/projects/web/repositories/files-second/signatures/releases", u.tokAuditor,
		map[string]string{"sha256": dSum, "reason": "the vendor's third key"}, http.StatusCreated)

	impact := func(fp string) map[string]any {
		t.Helper()
		return e.call("POST", "/api/v1/signatures/impact", e.tokRita, map[string]any{"block": map[string]string{"kind": "fingerprint", "value": fp}}, http.StatusOK).JSON(t)
	}
	released := func(imp map[string]any) []map[string]any {
		t.Helper()
		items, _ := imp["released"].([]any)
		out := make([]map[string]any, len(items))
		for i, it := range items {
			out[i], _ = it.(map[string]any)
		}
		return out
	}
	if imp := impact(k3.fp); imp["artifacts"] != float64(0) || imp["releasedCount"] != float64(1) || len(released(imp)) != 1 ||
		released(imp)[0]["sha256"] != dSum || released(imp)[0]["path"] != "tools/d.bin" || released(imp)[0]["refusedReason"] != "untrusted" {
		t.Fatalf("the third key's impact: %v", imp)
	}
	imp := impact(k1.fp)
	if rel := released(imp); imp["artifacts"] != float64(2) || len(rel) != 1 || rel[0]["repository"] != "web/files-internal" || rel[0]["sha256"] != sha("tools/r.bin") ||
		rel[0]["reason"] != "confirmed with the vendor" || rel[0]["releasedBy"] == nil {
		t.Fatalf("the release key's impact: %v", imp)
	}

	list := func(token, query string, want int) []map[string]any {
		t.Helper()
		var page struct{ Items []map[string]any }
		if err := json.Unmarshal(e.call("GET", "/api/v1/signatures/releases"+query, token, nil, want).Body, &page); err != nil && want == http.StatusOK {
			t.Fatal(err)
		}
		return page.Items
	}
	anchor := e.st.Number(`SELECT id FROM signature_anchors WHERE key = 'release-key'`)
	for _, c := range []struct {
		who, token, query string
		want              []string
	}{
		{"an auditor", u.tokAuditor, "", []string{dSum, sha("tools/r.bin")}},
		{"a reader of web", u.tokRex, "", []string{dSum, sha("tools/r.bin")}},
		{"a caller without a grant", e.tokDave, "", nil},
		{"one repository", u.tokAuditor, "?repository=web/files-second", []string{dSum}},
		{"the release key", u.tokAuditor, "?signerKind=fingerprint&signer=" + k1.fp, []string{sha("tools/r.bin")}},
		{"the third key", u.tokAuditor, "?signerKind=fingerprint&signer=" + k3.fp, []string{dSum}},
		{"the release key's anchor", u.tokAuditor, "?anchor=" + strconv.FormatInt(anchor, 10), []string{sha("tools/r.bin")}},
	} {
		got := list(c.token, c.query, http.StatusOK)
		var sums []string
		for _, it := range got {
			sums = append(sums, it["sha256"].(string))
		}
		if strings.Join(sums, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: %v, want %v", c.who, sums, c.want)
		}
	}
	list(u.tokAuditor, "?signer=x", http.StatusUnprocessableEntity)
	list("", "", http.StatusUnauthorized)

	e.call("POST", "/api/v1/signatures/blocks", e.tokRita, map[string]any{"kind": "fingerprint", "value": k3.fp, "reason": "the third key leaked"}, http.StatusCreated)
	if download("files-second", "tools/d.bin") != http.StatusOK {
		t.Fatal("a block without the choice withdrew the release")
	}
	blk := e.call("POST", "/api/v1/signatures/blocks", e.tokRita, map[string]any{
		"kind": "fingerprint", "value": k1.fp, "reason": "the release key was stolen",
		"withdrawReleases": []map[string]string{{"repository": "web/files-internal", "sha256": sha("tools/r.bin")}},
	}, http.StatusCreated).JSON(t)
	if got := list(u.tokAuditor, "", http.StatusOK); len(got) != 1 || got[0]["sha256"] != dSum {
		t.Fatalf("after the block that withdrew r.bin's release: %v", got)
	}
	// Without its release r.bin still passes by the release key's anchor until the replica's snapshot of anchors and blocks holds the block,
	// within the propagation bound (R-SIG-066).
	if p := e.eventually(e.r, "files-internal/tools/r.bin", http.StatusForbidden).JSON(t); p["reason"] != "blocked" {
		t.Fatalf("r.bin after its release was withdrawn with the block: %v", p)
	}
	cause := e.st.Text(`SELECT details->>'cause' || ' ' || (details->>'block') FROM audit_event WHERE action = 'signature.release.withdrawn' AND details->>'sha256' = $1`, sha("tools/r.bin"))
	if want := "signature.signer.blocked " + strconv.FormatFloat(blk["id"].(float64), 'f', 0, 64); cause != want {
		t.Fatalf("the withdrawal's cause: %q, want %q", cause, want)
	}
	if n := withdrawalsJournaled(t, e.st, "web/files-internal"); n != 2 {
		t.Fatalf("%d journal entries of withdrawals in files-internal, want 2", n)
	}
}

// withdrawalsJournaled counts the revocation journal's signature.release.withdrawn entries of a repository, in the outbox or shipped
// already: the worker's shipper moves an entry to the object store within seconds, so the outbox alone loses the older ones.
func withdrawalsJournaled(t *testing.T, st *testenv.Stack, repository string) int {
	t.Helper()
	n := 0
	for _, j := range st.Journal(t, "signature.release.withdrawn") {
		if j.Entry["repository"] == repository {
			n++
		}
	}
	return n
}

func sha256Of(b []byte) []byte { d := sha256.Sum256(b); return d[:] }
