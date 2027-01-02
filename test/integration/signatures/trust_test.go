//go:build integration

package signatures

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The second package of stage 1 against the stack: the job signature-verify reads and checks what the hooks recorded, the trust step
// judges it against the anchors of a scope, and the management API writes anchors, blocks and the switch (signatures.md R-SIG-011,
// R-SIG-012, R-SIG-018 to R-SIG-021, R-SIG-034). The signatures are made in the test with a release key of its own (the owner's third
// way, R-SIG-042); the schemes themselves are tested at the unit tier in internal/signatures/scheme/....

// trustEnv is one installation with a web replica and a worker that runs the jobs, and six callers:
//
//	rita   an administrator
//	olga   an auditor (settings:read, content:metadata-read)
//	owen   the Owner of web
//	mia    a member of web (developer)
//	dave   holds no grant
//	pia    an external auditor
//
// web/files-internal and ops/files are generic local repositories of two projects; ops and its files are public.
type trustEnv struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokRita, tokOlga, tokOwen, tokMia, tokDave, tokPia string
}

// at is the trustEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *trustEnv) at(t *testing.T) *trustEnv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

func newTrustEnv(t *testing.T) *trustEnv {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "signatures"})
	rita, olga, owen, mia, dave := st.User("rita"), st.User("olga"), st.User("owen"), st.User("mia"), st.User("dave")
	st.Bind("admin", rita)
	st.Bind("auditor", olga)
	st.Repository("web/files-internal", "local", "generic", `{}`)
	st.Project("ops")
	st.RepositoryIn("ops", "files", "local", "generic", `{}`)
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = 'ops'")
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = 'files'")
	pia := st.User("pia")
	st.Bind("auditor", pia)
	st.Exec("UPDATE app_user SET external = true WHERE principal_id = $1::uuid", pia.ID)
	st.Member("web", owen, "owner")
	st.Member("web", mia, "developer")
	e := &trustEnv{t: t, st: st}
	e.tokRita = st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	e.tokOlga = st.Token(olga, scope.Scope{Inherit: true, System: []string{"settings:read", "content:metadata-read"}})
	e.tokOwen = st.Token(owen, scope.Scope{Inherit: true, Admin: true})
	e.tokMia = st.Token(mia, scope.Default())
	e.tokDave = st.Token(dave, scope.Default())
	e.tokPia = st.Token(pia, scope.Scope{Inherit: true, System: []string{"settings:read", "content:metadata-read"}})
	env := []string{"QUADER_API_RATE_LIMITS_ENABLED=false", "QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_CLUSTER_EPOCH_POLL_INTERVAL=500ms"}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web1", Env: env})
	st.Start(t, testenv.ReplicaOptions{Name: "worker1", Role: "worker", Env: env})
	return e
}

func (e *trustEnv) put(token, path string, content []byte) {
	e.t.Helper()
	a := e.st.Do(e.r, "PUT", "/files/"+path, token, content, "Content-Type", "application/octet-stream")
	if a.Status != http.StatusCreated && a.Status != http.StatusOK {
		e.t.Fatalf("deploy %s: %d %s", path, a.Status, a.Body)
	}
}

// call sends a JSON request and requires the status.
func (e *trustEnv) call(method, path, token string, body any, want int, hdr ...string) testenv.Answer {
	e.t.Helper()
	if body != nil {
		hdr = append(hdr, "Content-Type", contentType(method))
	}
	a := e.st.Do(e.r, method, path, token, body, hdr...)
	if a.Status != want {
		e.t.Fatalf("%s %s: %d, want %d: %s", method, path, a.Status, want, a.Body)
	}
	return a
}

func contentType(method string) string {
	if method == http.MethodPatch {
		return "application/merge-patch+json"
	}
	return "application/json"
}

// waitFor polls a query until it answers want, at most 20 s: the jobs run on the worker. When the time is up it prints the
// signatures and the signature jobs (testenv.SignatureDiagnosis): of the stored file when the query's arguments are a repository and
// a path, else of every signature of the stack.
func (e *trustEnv) waitFor(what, sql, want string, args ...any) {
	e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	got := ""
	for time.Now().Before(deadline) {
		if got, _ = e.st.TryText(sql, args...); got == want {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	diagnosis := ""
	if repo, path, ok := repoAndPath(args); ok {
		diagnosis = e.st.SignatureDiagnosis(repo, path)
	} else {
		diagnosis = e.st.SignatureDiagnosisOf("true")
	}
	cur, _ := e.st.TryText(`SELECT discovery_after::text || ' ' || COALESCE(discovery_pass_at::text, '-') FROM signature_settings`)
	e.t.Fatalf("%s: %q, want %q\n%s\ndiscovery: %s", what, got, want, diagnosis, cur)
}

// repoAndPath reads the arguments of a waitFor query that names a stored file: its repository and its path.
func repoAndPath(args []any) (repo, path string, ok bool) {
	if len(args) != 2 {
		return "", "", false
	}
	repo, ok = args[0].(string)
	if !ok {
		return "", "", false
	}
	path, ok = args[1].(string)
	return repo, path, ok
}

// badge answers the state of a stored file's signatures as a caller reads them (R-SIG-034), with the reason after an untrusted one.
func (e *trustEnv) badge(token, project, repo, path string) string {
	e.t.Helper()
	a := e.call("GET", "/api/v1/projects/"+project+"/repositories/"+repo+"/signatures?path="+path, token, nil, http.StatusOK)
	var rep struct {
		State           string `json:"state"`
		UntrustedReason string `json:"untrustedReason"`
	}
	if err := json.Unmarshal(a.Body, &rep); err != nil {
		e.t.Fatal(err)
	}
	return strings.TrimSpace(rep.State + " " + rep.UntrustedReason)
}

// releaseKey is a release key made by the test (Ed25519, milliseconds): its armored public certificate, its fingerprint and a detached
// signer.
type releaseKey struct {
	public []byte
	fp     string
	key    *openpgp.Key
}

func newReleaseKey(t *testing.T) releaseKey {
	t.Helper()
	secret, public, fp, err := openpgp.Generate("Release key", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return releaseKey{public: public, fp: fp, key: key}
}

func (k releaseKey) sign(t *testing.T, data []byte) []byte {
	t.Helper()
	sig, err := openpgp.DetachSign(data, []*openpgp.Key{k.key}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

const stateOf = `SELECT s.state FROM signatures s JOIN items i ON i.blob_sha256 = s.subject_sha256 JOIN repositories r ON r.id = i.repo_id
	WHERE r.key = $1 AND i.path = $2`

const installationTrust = `SELECT t.state FROM signature_trust t JOIN signatures s ON s.id = t.signature_id
	JOIN items i ON i.blob_sha256 = s.subject_sha256 JOIN repositories r ON r.id = i.repo_id
	WHERE r.key = $1 AND i.path = $2 AND t.project_id IS NULL`

// blockReasonIsTheCompanys reads a blocked signature of a public repository, its finding and the list of blocks as each kind of reader:
// an internal account is told the block's reason, and who made it in the list; a caller without a credential and an external account are
// told the block, its kind and its time (R-SIG-020).
func (e *trustEnv) blockReasonIsTheCompanys(k releaseKey, block int64) {
	e.t.Helper()
	file := []byte("a tool everybody may fetch")
	e.put(e.tokRita, "ops/files/tool.bin", file)
	e.put(e.tokRita, "ops/files/tool.bin.asc", k.sign(e.t, file))
	e.waitFor("the block of the public file's signer", installationTrust, "blocked", "files", "tool.bin")
	type ref struct {
		ID        int64     `json:"id"`
		Kind      string    `json:"kind"`
		Reason    *string   `json:"reason"`
		CreatedBy *string   `json:"createdBy"`
		CreatedAt time.Time `json:"createdAt"`
	}
	told := func(what string, r *ref, reason, createdBy string) {
		e.t.Helper()
		switch {
		case r == nil:
			e.t.Errorf("%s: no block", what)
		case r.ID != block || r.Kind != "fingerprint" || r.CreatedAt.IsZero():
			e.t.Errorf("%s: block %d, kind %q, created %s, want block %d of a fingerprint with its time", what, r.ID, r.Kind, r.CreatedAt, block)
		case deref(r.Reason) != reason || deref(r.CreatedBy) != createdBy:
			e.t.Errorf("%s: reason %q, created by %q, want %q and %q", what, deref(r.Reason), deref(r.CreatedBy), reason, createdBy)
		}
	}
	const null = "null"
	for _, c := range []struct{ who, token, reason, createdBy string }{
		{"a caller without a credential", "", null, null},
		{"an external auditor", e.tokPia, null, null},
		{"an internal auditor", e.tokOlga, "the key left the build machine", "user:rita"},
	} {
		var report struct {
			Signatures []struct {
				Trust struct {
					Block *ref `json:"block"`
				} `json:"trust"`
			} `json:"signatures"`
		}
		a := e.call("GET", "/api/v1/projects/ops/repositories/files/signatures?path=tool.bin", c.token, nil, http.StatusOK)
		if err := json.Unmarshal(a.Body, &report); err != nil || len(report.Signatures) != 1 {
			e.t.Fatalf("the signatures told to %s: %v: %s", c.who, err, a.Body)
		}
		told("the signature read by "+c.who, report.Signatures[0].Trust.Block, c.reason, null)
		if c.token == "" {
			continue
		}
		var findings struct {
			Items []struct {
				Block *ref `json:"block"`
			} `json:"items"`
		}
		a = e.call("GET", "/api/v1/signatures/findings?kind=blocked&repository=ops/files", c.token, nil, http.StatusOK)
		if err := json.Unmarshal(a.Body, &findings); err != nil || len(findings.Items) != 1 {
			e.t.Fatalf("the findings told to %s: %v: %s", c.who, err, a.Body)
		}
		told("the finding read by "+c.who, findings.Items[0].Block, c.reason, null)
		var blocks struct {
			Items []*ref `json:"items"`
		}
		a = e.call("GET", "/api/v1/signatures/blocks", c.token, nil, http.StatusOK)
		if err := json.Unmarshal(a.Body, &blocks); err != nil || len(blocks.Items) != 1 {
			e.t.Fatalf("the blocks told to %s: %v: %s", c.who, err, a.Body)
		}
		told("the list of blocks read by "+c.who, blocks.Items[0], c.reason, c.createdBy)
	}
}

// deref is the text, or "null" for none.
func deref(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}

// TestR_SIG_011_TheJobChecksASignatureAndTrustFollowsTheAnchors: a signature the hooks recorded is checked by the job on the worker
// (no_key without an anchor); an OpenPGP anchor added through the API makes it valid and internal within one run of the trust job, a
// block of its fingerprint blocked and the badge "signer blocked", with the reason told to internal accounts alone, the block lifted
// internal again (R-SIG-011, R-SIG-012, R-SIG-020); a row removed is found again by discovery; a file replaced by other bytes makes its signature invalid, which the security dashboard's
// list shows (R-SIG-038). Integration, about 4 s, files of a kilobyte.
func TestR_SIG_011_TheJobChecksASignatureAndTrustFollowsTheAnchors(t *testing.T) {
	e := newTrustEnv(t)
	k := newReleaseKey(t)
	file := make([]byte, 1024)
	e.put(e.tokRita, "web/files-internal/tools/tool.tar.gz", file)
	e.put(e.tokRita, "web/files-internal/tools/tool.tar.gz.asc", k.sign(t, file))
	e.waitFor("the check without an anchor", stateOf, "no_key", "files-internal", "tools/tool.tar.gz")
	if got := e.badge(e.tokRita, "web", "files-internal", "tools/tool.tar.gz"); got != "untrusted signer_unknown" {
		t.Fatalf("badge without an anchor = %s, want untrusted signer_unknown", got)
	}

	a := e.call("POST", "/api/v1/signatures/anchors", e.tokRita, map[string]any{
		"key": "release-key", "title": "Release key", "kind": "openpgp", "openpgp": map[string]string{"keys": string(k.public)},
	}, http.StatusCreated)
	var anchor struct {
		ID           int64 `json:"id"`
		Fingerprints []struct {
			Value string `json:"value"`
		} `json:"fingerprints"`
	}
	if err := json.Unmarshal(a.Body, &anchor); err != nil || len(anchor.Fingerprints) == 0 {
		t.Fatalf("anchor %s: %v", a.Body, err)
	}
	e.waitFor("the integrity by the anchor's key", stateOf, "valid", "files-internal", "tools/tool.tar.gz")
	e.waitFor("the trust under the anchor", installationTrust, "internal", "files-internal", "tools/tool.tar.gz")
	if got := e.badge(e.tokRita, "web", "files-internal", "tools/tool.tar.gz"); got != "verified_internal" {
		t.Fatalf("badge = %s, want verified_internal", got)
	}

	t.Run("R-SIG-020 a block of the fingerprint acts on the signature at once", func(t *testing.T) {
		e := e.at(t)
		b := e.call("POST", "/api/v1/signatures/blocks", e.tokRita, map[string]string{
			"kind": "fingerprint", "value": k.fp, "reason": "the key left the build machine",
		}, http.StatusCreated)
		e.waitFor("the block", installationTrust, "blocked", "files-internal", "tools/tool.tar.gz")
		if got := e.badge(e.tokRita, "web", "files-internal", "tools/tool.tar.gz"); got != "untrusted signer_blocked" {
			t.Fatalf("badge of a blocked signer = %s, want untrusted signer_blocked", got)
		}
		item := e.call("GET", "/api/v1/projects/web/repositories/files-internal/items?path=tools/tool.tar.gz", e.tokRita, nil, http.StatusOK)
		if !strings.Contains(string(item.Body), `"untrustedReason":"signer_blocked"`) {
			t.Fatalf("the file's description does not say why: %s", item.Body)
		}
		var block struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(b.Body, &block); err != nil {
			t.Fatal(err)
		}
		e.blockReasonIsTheCompanys(k, block.ID)
		e.call("DELETE", "/api/v1/signatures/blocks/"+strconv.FormatInt(block.ID, 10), e.tokRita, nil, http.StatusNoContent)
		e.waitFor("the block lifted", installationTrust, "internal", "files-internal", "tools/tool.tar.gz")
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action IN ('signature.signer.blocked', 'signature.signer.unblocked')`); n != 2 {
			t.Fatalf("%d events of the block, want 2", n)
		}
	})

	t.Run("R-SIG-011 a row removed is found again by discovery", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`DELETE FROM signatures`)
		e.st.Exec(`UPDATE signature_settings SET discovery_after = 0, discovery_pass_at = now()`)
		// The task signature-verify runs discovery first (every five minutes by default); here it is run at once.
		e.call("POST", "/api/v1/system/tasks/signature-verify/run", e.tokRita, nil, http.StatusAccepted)
		e.waitFor("the signature found again", stateOf, "valid", "files-internal", "tools/tool.tar.gz")
	})

	t.Run("R-SIG-038 a file replaced by other bytes makes its signature invalid", func(t *testing.T) {
		e := e.at(t)
		e.put(e.tokRita, "web/files-internal/tools/tool.tar.gz", []byte("other bytes"))
		e.waitFor("the replaced file's signature", stateOf, "invalid", "files-internal", "tools/tool.tar.gz")
		if got := e.badge(e.tokRita, "web", "files-internal", "tools/tool.tar.gz"); got != "invalid" {
			t.Fatalf("badge = %s, want invalid", got)
		}
		f := e.call("GET", "/api/v1/signatures/findings?kind=invalid", e.tokOlga, nil, http.StatusOK)
		if !strings.Contains(string(f.Body), "digest_mismatch") || !strings.Contains(string(f.Body), "web/files-internal") {
			t.Fatalf("findings %s", f.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'signature.invalid'`); n != 1 {
			t.Fatalf("%d events signature.invalid, want 1", n)
		}
		if f := e.call("GET", "/api/v1/signatures/findings?kind=invalid", e.tokDave, nil, http.StatusOK); strings.Contains(string(f.Body), "digest_mismatch") {
			t.Fatalf("a caller who reads no repository sees a finding: %s", f.Body)
		}
	})

	t.Run("R-SIG-016 removing the anchor leaves the integrity and drops the trust", func(t *testing.T) {
		e := e.at(t)
		e.put(e.tokRita, "web/files-internal/tools/b.bin", []byte("b"))
		e.put(e.tokRita, "web/files-internal/tools/b.bin.asc", k.sign(t, []byte("b")))
		e.waitFor("the second signature", installationTrust, "internal", "files-internal", "tools/b.bin")
		// An invalid verdict a key of an anchor may have decided is computed again once the anchor goes (R-SIG-016): the replaced file's
		// signature stands for one here. The uploads' wake-ups of the check are spent first, so that only the removal's own wake can
		// compute the verdict again.
		e.waitFor("the uploads' checks done", `SELECT count(*) FROM job WHERE kind = 'signature-verify' AND state IN ('queued', 'running')`, "0")
		e.st.Exec(`UPDATE signatures SET reason = 'signature_mismatch', due = false WHERE state = 'invalid'`)
		e.call("DELETE", "/api/v1/signatures/anchors/"+strconv.FormatInt(anchor.ID, 10), e.tokRita, nil, http.StatusNoContent)
		e.waitFor("the trust without the anchor", installationTrust, "untrusted", "files-internal", "tools/b.bin")
		if got := e.st.Text(stateOf, "files-internal", "tools/b.bin"); got != "valid" {
			t.Fatalf("integrity after the anchor went = %s, want valid", got)
		}
		e.waitFor("the invalid verdict computed again", `SELECT COALESCE(string_agg(reason, ','), '') FROM signatures WHERE state = 'invalid'`,
			"digest_mismatch")
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'signature.invalid'`); n != 1 {
			t.Fatalf("%d events signature.invalid after the verdict was computed again, want still 1", n)
		}
	})
}

// TestR_SIG_019_ProjectAnchorsApplyInTheirProjectOnly: with the switch off the Owner of web is refused; an auditor cannot change the
// switch; an administrator switches it on; the Owner's OpenPGP anchor makes the release key's signature internal in web and leaves the
// same bytes and signature in another project untrusted; the administrator lists every project's anchors; switched off again, the
// project anchor stays listed, not applied, and the signature reads untrusted (R-SIG-008, R-SIG-019 to R-SIG-021). A project holds 32
// anchors, a further one is 409 anchor_limit_reached while another project takes it. Integration, about 4 s, bytes.
func TestR_SIG_019_ProjectAnchorsApplyInTheirProjectOnly(t *testing.T) {
	e := newTrustEnv(t)
	k := newReleaseKey(t)
	file := []byte("tool")
	asc := k.sign(t, file)
	for _, at := range []string{"web/files-internal", "ops/files"} {
		e.put(e.tokRita, at+"/tool.bin", file)
		e.put(e.tokRita, at+"/tool.bin.asc", asc)
	}
	e.waitFor("the check without an anchor", stateOf, "no_key", "files-internal", "tool.bin")
	projectAnchor := map[string]any{"key": "release-key", "title": "Release key", "kind": "openpgp", "openpgp": map[string]string{"keys": string(k.public)}}

	e.call("POST", "/api/v1/projects/web/signatures/anchors", e.tokOwen, projectAnchor, http.StatusForbidden)
	e.st.RefusedChange("owen", "project", "web", "security-settings:write")
	settings := e.call("GET", "/api/v1/signatures/settings", e.tokOlga, nil, http.StatusOK)
	etag := settings.Header.Get("ETag")
	e.call("PATCH", "/api/v1/signatures/settings", e.tokOlga, map[string]bool{"projectAnchors": true}, http.StatusForbidden, "If-Match", etag)
	e.call("PATCH", "/api/v1/signatures/settings", e.tokRita, map[string]bool{"projectAnchors": true}, http.StatusOK, "If-Match", etag)

	created := e.call("POST", "/api/v1/projects/web/signatures/anchors", e.tokOwen, projectAnchor, http.StatusCreated)
	e.waitFor("the integrity by the project's key", stateOf, "valid", "files-internal", "tool.bin")
	e.waitFor("the trust in web", `SELECT t.state FROM signature_trust t JOIN project p ON p.id = t.project_id WHERE p.key = 'web'`, "internal")
	if got := e.badge(e.tokOwen, "web", "files-internal", "tool.bin"); got != "verified_internal" {
		t.Fatalf("badge in web = %s, want verified_internal", got)
	}
	if got := e.badge(e.tokRita, "ops", "files", "tool.bin"); got != "untrusted signer_unknown" {
		t.Fatalf("badge in ops = %s, want untrusted", got)
	}
	if l := e.call("GET", "/api/v1/signatures/anchors?scope=project", e.tokRita, nil, http.StatusOK); !strings.Contains(string(l.Body), `"release-key"`) {
		t.Fatalf("the administrator's list of project anchors: %s", l.Body)
	}
	e.call("GET", "/api/v1/projects/web/signatures/anchors", e.tokMia, nil, http.StatusOK)
	e.call("POST", "/api/v1/signatures/blocks", e.tokOwen, map[string]string{"kind": "fingerprint", "value": k.fp, "reason": "no"}, http.StatusForbidden)
	var a struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body, &a); err != nil {
		t.Fatal(err)
	}
	// With the project anchors on, an anchor of web is no anchor of ops: the administrator, who writes both, changes and deletes nothing through ops.
	foreign := "/api/v1/projects/ops/signatures/anchors/" + strconv.FormatInt(a.ID, 10)
	e.call("PATCH", foreign, e.tokRita, map[string]string{"title": "Renamed"}, http.StatusNotFound, "If-Match", "*")
	e.call("DELETE", foreign, e.tokRita, nil, http.StatusNotFound)
	if l := e.call("GET", "/api/v1/projects/web/signatures/anchors", e.tokOwen, nil, http.StatusOK); !strings.Contains(string(l.Body), `"Release key"`) {
		t.Fatalf("web's anchor after the calls through ops: %s", l.Body)
	}

	// 30 copies of web's anchor, switched off, written by one statement: with the one Owen adds web holds the most it may.
	e.st.Exec(`INSERT INTO signature_anchors (scope, project_id, key, title, kind, material, enabled)
	           SELECT scope, project_id, 'fill-' || g, title, kind, material, false FROM signature_anchors, generate_series(1, 30) g WHERE id = $1`, a.ID)
	further := func(key string) map[string]any {
		return map[string]any{"key": key, "title": "Further key", "kind": "openpgp", "enabled": false, "openpgp": map[string]string{"keys": string(k.public)}}
	}
	last := e.call("POST", "/api/v1/projects/web/signatures/anchors", e.tokOwen, further("last"), http.StatusCreated)
	if r := e.call("POST", "/api/v1/projects/web/signatures/anchors", e.tokOwen, further("one-more"), http.StatusConflict); !strings.Contains(string(r.Body), `"anchor_limit_reached"`) {
		t.Fatalf("a 33rd anchor of the project: %s", r.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_anchors WHERE scope = 'project'`); n != 32 {
		t.Fatalf("%d project anchors after the refusal, want 32", n)
	}
	e.call("POST", "/api/v1/projects/ops/signatures/anchors", e.tokRita, further("one-more"), http.StatusCreated)
	var l32 struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(last.Body, &l32); err != nil {
		t.Fatal(err)
	}
	e.call("DELETE", "/api/v1/projects/web/signatures/anchors/"+strconv.FormatInt(l32.ID, 10), e.tokOwen, nil, http.StatusNoContent)
	e.call("POST", "/api/v1/projects/web/signatures/anchors", e.tokOwen, further("one-more"), http.StatusCreated)

	settings = e.call("GET", "/api/v1/signatures/settings", e.tokRita, nil, http.StatusOK)
	e.call("PATCH", "/api/v1/signatures/settings", e.tokRita, map[string]bool{"projectAnchors": false}, http.StatusOK, "If-Match", settings.Header.Get("ETag"))
	e.waitFor("the project's rows dropped", `SELECT count(*) FROM signature_trust WHERE project_id IS NOT NULL`, "0")
	if got := e.badge(e.tokOwen, "web", "files-internal", "tool.bin"); got != "untrusted signer_unknown" {
		t.Fatalf("badge in web with the switch off = %s, want untrusted", got)
	}
	l := e.call("GET", "/api/v1/projects/web/signatures/anchors", e.tokOwen, nil, http.StatusOK)
	if !strings.Contains(string(l.Body), `"applied":false`) {
		t.Fatalf("a stored project anchor with the switch off: %s", l.Body)
	}
	e.call("PATCH", "/api/v1/projects/web/signatures/anchors/"+strconv.FormatInt(a.ID, 10), e.tokOwen, map[string]string{"title": "Renamed"}, http.StatusForbidden, "If-Match", "*")
	e.call("DELETE", "/api/v1/signatures/anchors/"+strconv.FormatInt(a.ID, 10), e.tokRita, nil, http.StatusNoContent)
}

// TestR_SIG_008_AProjectThatStartsToReachACheckedSignatureReadsItsOwnTrust: a signature checked while only ops holds it reaches web once
// the same bytes are pushed there, and web's anchor decides it in web at once, not at the next change of anchors (R-SIG-008, R-SIG-012).
// Integration, about 2 s, a file of four bytes.
func TestR_SIG_008_AProjectThatStartsToReachACheckedSignatureReadsItsOwnTrust(t *testing.T) {
	e := newTrustEnv(t)
	k := newReleaseKey(t)
	file := []byte("tool")
	asc := k.sign(t, file)
	settings := e.call("GET", "/api/v1/signatures/settings", e.tokRita, nil, http.StatusOK)
	e.call("PATCH", "/api/v1/signatures/settings", e.tokRita, map[string]bool{"projectAnchors": true}, http.StatusOK, "If-Match", settings.Header.Get("ETag"))
	e.call("POST", "/api/v1/projects/web/signatures/anchors", e.tokRita,
		map[string]any{"key": "release-key", "title": "Release key", "kind": "openpgp", "openpgp": map[string]string{"keys": string(k.public)}}, http.StatusCreated)

	e.put(e.tokRita, "ops/files/tool.bin", file)
	e.put(e.tokRita, "ops/files/tool.bin.asc", asc)
	e.waitFor("the check in ops alone", installationTrust, "untrusted", "files", "tool.bin")

	e.put(e.tokRita, "web/files-internal/tool.bin", file)
	e.put(e.tokRita, "web/files-internal/tool.bin.asc", asc)
	e.waitFor("web's own trust", `SELECT t.state FROM signature_trust t JOIN project p ON p.id = t.project_id WHERE p.key = 'web'`, "internal")
	if got := e.badge(e.tokOwen, "web", "files-internal", "tool.bin"); got != "verified_internal" {
		t.Fatalf("badge in web = %s, want verified_internal", got)
	}
}

// TestR_SIG_018_TheConfigurationsAnchorsAreAppliedByTheMigration: quader migrate applies the shipped anchors and a CA anchor of the
// configuration; the API lists the latter read-only and refuses its removal with 409 anchor_managed; a shipped anchor can be switched
// off and nothing else; an anchor no longer declared is removed at the next migration; an invalid certificate stops the migration with
// the anchor's key named (R-SIG-016 to R-SIG-018). Integration, about 2 s, one certificate.
func TestR_SIG_018_TheConfigurationsAnchorsAreAppliedByTheMigration(t *testing.T) {
	e := newTrustEnv(t)
	ca := caPEM(t)
	declare := func(anchors map[string]config.SignatureAnchor) error {
		return e.st.DeclareWith(func(c *config.Config) { c.Signatures.Anchors = anchors })
	}
	if err := declare(map[string]config.SignatureAnchor{
		"company-ca": {Title: "Company CA", Kind: "ca", CA: &config.SignatureAnchorCA{Certificates: ca}},
	}); err != nil {
		t.Fatalf("declare: %v", err)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_anchors WHERE scope = 'shipped'`); n != 12 {
		t.Fatalf("%d shipped anchors, want 12", n)
	}
	l := e.call("GET", "/api/v1/signatures/anchors?scope=configuration", e.tokOlga, nil, http.StatusOK)
	var list struct {
		Items []struct {
			ID    int64  `json:"id"`
			Key   string `json:"key"`
			Scope string `json:"scope"`
		} `json:"items"`
	}
	if err := json.Unmarshal(l.Body, &list); err != nil || len(list.Items) != 1 || list.Items[0].Key != "company-ca" {
		t.Fatalf("configuration anchors %s: %v", l.Body, err)
	}
	cfgAnchor := "/api/v1/signatures/anchors/" + strconv.FormatInt(list.Items[0].ID, 10)
	e.call("DELETE", cfgAnchor, e.tokRita, nil, http.StatusConflict)
	cur := e.call("GET", cfgAnchor, e.tokRita, nil, http.StatusOK)
	e.call("PATCH", cfgAnchor, e.tokRita, map[string]bool{"enabled": false}, http.StatusConflict, "If-Match", cur.Header.Get("ETag"))

	// A removal the journal replays after a restore is undone by the next migration: the values win (R-HA-054).
	removed := `{"id":` + strconv.FormatInt(list.Items[0].ID, 10) + `,"scope":"configuration","key":"company-ca","fingerprints":[]}`
	if res := e.st.Replay(audit.EventSignatureAnchorRemoved, removed); res.Outcome != journal.Applied {
		t.Fatalf("replay = %+v", res)
	}
	if err := declare(map[string]config.SignatureAnchor{
		"company-ca": {Title: "Company CA", Kind: "ca", CA: &config.SignatureAnchorCA{Certificates: ca}},
	}); err != nil {
		t.Fatalf("declare after the replay: %v", err)
	}
	if got := e.st.Text(`SELECT enabled::text FROM signature_anchors WHERE scope = 'configuration' AND key = 'company-ca'`); got != "true" {
		t.Fatalf("the declared anchor after migrate: %q, want it back and on", got)
	}

	shipped := e.st.Text(`SELECT id::text FROM signature_anchors WHERE scope = 'shipped' AND key = 'sigstore-public'`)
	one := e.call("GET", "/api/v1/signatures/anchors/"+shipped, e.tokRita, nil, http.StatusOK)
	e.call("PATCH", "/api/v1/signatures/anchors/"+shipped, e.tokRita, map[string]string{"title": "Mine"}, http.StatusConflict,
		"If-Match", one.Header.Get("ETag"))
	e.call("PATCH", "/api/v1/signatures/anchors/"+shipped, e.tokRita, map[string]bool{"enabled": false}, http.StatusOK,
		"If-Match", one.Header.Get("ETag"))

	if err := declare(nil); err != nil {
		t.Fatalf("declare none: %v", err)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_anchors WHERE scope = 'configuration'`); n != 0 {
		t.Fatalf("%d configuration anchors after the declaration went, want 0", n)
	}
	if got := e.st.Text(`SELECT enabled::text FROM signature_anchors WHERE key = 'sigstore-public'`); got != "false" {
		t.Fatalf("a migration switched the shipped anchor back on: %s", got)
	}
	err := declare(map[string]config.SignatureAnchor{
		"broken-ca": {Title: "Broken", Kind: "ca", CA: &config.SignatureAnchorCA{Certificates: "not a certificate"}},
	})
	if err == nil || !strings.Contains(err.Error(), "broken-ca") {
		t.Fatalf("an invalid declaration: %v, want an error naming broken-ca", err)
	}
}

// TestR_SIG_015_AnOwnRootIsComparedWithThePublicRootInUse: an administrator's own trust root that repeats the public timestamp authority
// is created; one that names the authority under another root is 422 at the trusted root, created or as a change of the first, and as a
// declaration it stops the migration with the anchor's key and the member named (R-SIG-015, R-SIG-018). The comparison itself is a unit
// test (internal/signatures/anchors). Integration, about 1 s, the shipped trusted_root.json and one certificate.
func TestR_SIG_015_AnOwnRootIsComparedWithThePublicRootInUse(t *testing.T) {
	e := newTrustEnv(t)
	repeated := shipped.Release().TrustedRoot
	other := underAnotherRoot(t, repeated)
	anchor := func(root []byte) map[string]any {
		return map[string]any{
			"key": "private-sigstore", "title": "Private Sigstore", "kind": "sigstore",
			"sigstore": map[string]any{"issuer": "https://issuer.example.test", "identity": "ci", "trustRoot": "own", "trustedRoot": json.RawMessage(root)},
		}
	}
	refusedAtRoot := func(what string, body []byte) {
		t.Helper()
		if !strings.Contains(string(body), `"/sigstore/trustedRoot"`) {
			t.Errorf("%s: %s, want a refusal at /sigstore/trustedRoot", what, body)
		}
	}
	refusedAtRoot("created", e.call("POST", "/api/v1/signatures/anchors", e.tokRita, anchor(other), http.StatusUnprocessableEntity).Body)
	created := e.call("POST", "/api/v1/signatures/anchors", e.tokRita, anchor(repeated), http.StatusCreated)
	var a struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body, &a); err != nil {
		t.Fatal(err)
	}
	change := map[string]any{"sigstore": anchor(other)["sigstore"]}
	refusedAtRoot("changed", e.call("PATCH", "/api/v1/signatures/anchors/"+strconv.FormatInt(a.ID, 10), e.tokRita, change, http.StatusUnprocessableEntity, "If-Match", "*").Body)

	err := e.st.DeclareWith(func(c *config.Config) {
		c.Signatures.Anchors = map[string]config.SignatureAnchor{"declared-sigstore": {Title: "Declared", Kind: "sigstore", Sigstore: &config.SignatureAnchorSigstore{
			Issuer: "https://issuer.example.test", Identity: "ci", TrustRoot: "own", TrustedRoot: string(other),
		}}}
	})
	if err == nil || !strings.Contains(err.Error(), "declared-sigstore") || !strings.Contains(err.Error(), "/sigstore/trustedRoot") {
		t.Fatalf("the declaration: %v, want an error naming declared-sigstore and /sigstore/trustedRoot", err)
	}
}

// underAnotherRoot is a trusted_root.json whose first timestamp authority ends its chain in a CA made by the test.
func underAnotherRoot(t *testing.T, trustedRoot []byte) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(trustedRoot, &doc); err != nil {
		t.Fatal(err)
	}
	authority := doc["timestampAuthorities"].([]any)[0].(map[string]any)
	chain := authority["certChain"].(map[string]any)["certificates"].([]any)
	block, _ := pem.Decode([]byte(caPEM(t)))
	chain[len(chain)-1] = map[string]any{"rawBytes": block.Bytes}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// caPEM is a CA certificate made by the test (ECDSA P-256), valid for a day.
func caPEM(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Company CA", Organization: []string{"Example GmbH"}},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}
