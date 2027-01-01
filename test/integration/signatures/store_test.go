//go:build integration

// Package signatures tests signatures on artifacts against the stack (signatures.md, area signatures). Stage 1's first package builds
// the store and the hooks: a commit records what it carries and who uploaded it, in the commit's transaction. Nothing checks a signature
// yet (the job is the next package's), so these tests read the rows the hooks wrote.
package signatures

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/signatures"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

type env struct {
	t   *testing.T
	st  *testenv.Stack
	r   *testenv.Replica
	tok string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv is one installation with two generic repositories of the project web and an administrator, rita.
func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "signatures"})
	rita := st.User("rita")
	st.Bind("admin", rita)
	st.Repository("web/files-internal", "local", "generic", `{}`)
	st.Repository("web/files-other", "local", "generic", `{}`)
	e := &env{t: t, st: st, tok: st.Token(rita, scope.Scope{Inherit: true, Admin: true})}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web1", Env: []string{"QUADER_API_RATE_LIMITS_ENABLED=false"}})
	return e
}

func (e *env) deploy(repo, path string, content []byte) {
	e.t.Helper()
	a := e.st.Do(e.r, "PUT", "/files/web/"+repo+"/"+path, e.tok, content, "Content-Type", "application/octet-stream")
	if a.Status != http.StatusCreated && a.Status != http.StatusOK {
		e.t.Fatalf("deploy %s/%s: %d %s", repo, path, a.Status, a.Body)
	}
}

func (e *env) remove(repo, path string) {
	e.t.Helper()
	if a := e.st.Do(e.r, "DELETE", "/files/web/"+repo+"/"+path, e.tok, nil); a.Status != http.StatusNoContent && a.Status != http.StatusOK {
		e.t.Fatalf("delete %s/%s: %d %s", repo, path, a.Status, a.Body)
	}
}

func (e *env) count(sql string, args ...any) string {
	e.t.Helper()
	return e.st.Text(sql, args...)
}

// releaseKeySign signs data detached with a release key made by the test (Ed25519, milliseconds; the owner's third way, R-SIG-042).
func releaseKeySign(t *testing.T, data []byte) []byte {
	t.Helper()
	secret, _, _, err := openpgp.Generate("Release key", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	sig, err := openpgp.DetachSign(data, []*openpgp.Key{key}, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

// TestR_SIG_003_ASignatureIsStoredOncePerObjectAndSubjectAndAttachedPerRepository: the same file and its signature in two repositories,
// stored in either order, make one object, one signature and two attachments, each following its signature file; a file replaced by
// other bytes takes its attachment to a new signature against the new bytes and leaves the other repository's; a signature file
// deleted takes its attachment with it (R-SIG-003, R-SIG-004, R-SIG-032, Q-SIG-47). Integration, about 2 s, files of a kilobyte.
func TestR_SIG_003_ASignatureIsStoredOncePerObjectAndSubjectAndAttachedPerRepository(t *testing.T) {
	e := newEnv(t)
	file := make([]byte, 1024)
	asc := releaseKeySign(t, file)
	e.deploy("files-internal", "tools/tool.tar.gz", file)
	e.deploy("files-internal", "tools/tool.tar.gz.asc", asc)
	// the other order in the second repository: the signature file first, named again when its file arrives
	e.deploy("files-other", "tools/tool.tar.gz.asc", asc)
	e.deploy("files-other", "tools/tool.tar.gz", file)

	if n := e.count(`SELECT count(*) FROM signature_objects`); n != "1" {
		t.Fatalf("%s signature objects, want 1", n)
	}
	if got := e.count(`SELECT o.scheme || ' ' || s.role || ' ' || s.state || ' ' || s.part FROM signatures s JOIN signature_objects o ON o.sha256 = s.object_sha256`); got != "openpgp publisher pending 0" {
		t.Fatalf("signature = %q", got)
	}
	if n := e.count(`SELECT count(*) FROM signature_attachments a JOIN items i ON i.id = a.item_id
		WHERE a.source = 'sibling' AND a.location = 'tools/tool.tar.gz.asc' AND i.path = 'tools/tool.tar.gz.asc' AND a.repo_id = i.repo_id`); n != "2" {
		t.Fatalf("%s attachments that follow their signature file, want 2", n)
	}
	if got := e.count(`SELECT count(*) FROM signatures s JOIN items i ON i.blob_sha256 = s.subject_sha256
		JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'files-internal' AND i.path = 'tools/tool.tar.gz'`); got != "1" {
		t.Fatalf("the subject is not the file's blob: %s", got)
	}

	t.Run("a replaced file takes its attachment to a signature against the new bytes", func(t *testing.T) {
		e := e.at(t)
		e.deploy("files-internal", "tools/tool.tar.gz", []byte("other bytes"))
		if n := e.count(`SELECT count(*) FROM signatures`); n != "2" {
			t.Fatalf("%s signatures, want 2 (one per subject)", n)
		}
		if n := e.count(`SELECT count(*) FROM signature_attachments a JOIN repositories r ON r.id = a.repo_id JOIN signatures s ON s.id = a.signature_id
			JOIN items i ON i.repo_id = r.id AND i.path = 'tools/tool.tar.gz' WHERE s.subject_sha256 = i.blob_sha256`); n != "2" {
			t.Fatalf("%s attachments against the bytes each repository holds, want 2", n)
		}
	})
	// The signature file goes to the trash can (R-STOR-022) and its attachment stays with its trashed row, for the restore; the purge
	// removes both. The file's report no longer lists it (Q-STOR-779).
	t.Run("a deleted signature file takes its attachment", func(t *testing.T) {
		e := e.at(t)
		listed := func() int {
			t.Helper()
			a := e.st.Do(e.r, "GET", "/api/v1/projects/web/repositories/files-other/signatures?path=tools/tool.tar.gz", e.tok, nil)
			var rep struct{ Signatures []json.RawMessage }
			if a.Status != http.StatusOK || json.Unmarshal(a.Body, &rep) != nil {
				t.Fatalf("the file's signatures: %d %s", a.Status, a.Body)
			}
			return len(rep.Signatures)
		}
		if n := listed(); n != 1 {
			t.Fatalf("the file lists %d signatures before the delete, want 1", n)
		}
		e.remove("files-other", "tools/tool.tar.gz.asc")
		if n := e.count(`SELECT count(*) FROM signature_attachments a JOIN repositories r ON r.id = a.repo_id JOIN items i ON i.id = a.item_id
			WHERE r.key = 'files-other' AND i.trashed_at IS NULL`); n != "0" {
			t.Fatalf("%s attachments of a live file left in files-other", n)
		}
		if n := e.count(`SELECT count(*) FROM signature_attachments a JOIN repositories r ON r.id = a.repo_id JOIN items i ON i.id = a.item_id
			WHERE r.key = 'files-other' AND i.trashed_at IS NOT NULL`); n != "1" {
			t.Fatalf("%s attachments kept with the trashed signature file, want 1 for the restore", n)
		}
		if n := listed(); n != 0 {
			t.Errorf("the file lists %d signatures after its signature file went to the trash, want 0", n)
		}
	})
}

// TestR_SIG_010_TheOriginOfAnUploadIsASnapshot: an upload records who uploaded at the item; for a credential that has an issuance
// record of a CI job, the allowlisted claims as they were, kept after the record is gone; never the e-mail (R-SIG-010, Q-SIG-40).
// Integration, about 1 s, bytes.
func TestR_SIG_010_TheOriginOfAnUploadIsASnapshot(t *testing.T) {
	e := newEnv(t)
	e.deploy("files-internal", "a.bin", []byte("a"))
	if got := e.count(`SELECT o.principal_kind || ' ' || o.principal_name || ' ' || (o.ci IS NULL) || ' ' || (o.token_id IS NOT NULL)
		FROM artifact_origins o JOIN items i ON i.id = o.item_id WHERE i.path = 'a.bin'`); got != "user rita true true" {
		t.Fatalf("origin = %q", got)
	}

	// The credential's issuance record, as the CI exchange writes one (ci-federation.md R-CI-020).
	issuer := e.count(`INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, public_issuer)
		VALUES (gen_random_uuid(), 'gitlab-main', 'gitlab', 'https://gitlab.example', '{https://quader.test}', '{}', '{project_id}', false, false)
		RETURNING id::text`)
	e.st.Exec(`INSERT INTO ci_token_issuances (token_id, issuer_id, mapping_ids, mapping_names, repository_id, repository_path, tenant_id, run_id,
		job_id, ref, ref_type, ref_protected, actor_login, claims, grants, granted_scope, issued_at, expires_at)
		SELECT t.id, $1::uuid, ARRAY[gen_random_uuid()], ARRAY['release'], '42', 'platform/tool', '7', '9001', '77', 'main', 'branch', true,
		       'dev', '{"namespace_path":"platform","user_email":"dev@example.com"}'::jsonb, '{}'::jsonb, 'read', now(), now() + interval '1 hour'
		  FROM api_token t JOIN principal p ON p.id = t.principal_id WHERE p.name = 'rita'`, issuer)
	e.deploy("files-internal", "b.bin", []byte("b"))
	e.st.Exec(`DELETE FROM ci_token_issuances`)
	want := `{"issuer": "gitlab-main", "kind": "gitlab", "repository_path": "platform/tool", "repository_id": "42", "tenant_id": "7",
		"run_id": "9001", "job_id": "77", "ref": "main", "ref_type": "branch", "ref_protected": true, "actor_login": "dev"}`
	if got := e.count(`SELECT (o.ci = $1::jsonb)::text FROM artifact_origins o JOIN items i ON i.id = o.item_id WHERE i.path = 'b.bin'`, want); got != "true" {
		t.Fatalf("ci = %s\nwant %s", e.count(`SELECT o.ci::text FROM artifact_origins o JOIN items i ON i.id = o.item_id WHERE i.path = 'b.bin'`), want)
	}
}

// TestR_SIG_080_APublisherStatementIsPartOfItsSignaturesRow: the store keeps a candidate's publisher statement on the signature's row and
// hands it to the check; the same attestation of the same file under two statements is two rows, each held to its own, and the same
// statement again is the row that is there (R-SIG-080, Q-SIG-457, migration 00248). Integration in process, no replica, under a second,
// rows of bytes.
func TestR_SIG_080_APublisherStatementIsPartOfItsSignaturesRow(t *testing.T) {
	ctx := context.Background()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigpublisher"})
	st.Repository("web/files-internal", "local", "generic", `{}`)
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "sigpublisher", meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	s := sigstore.New(sigstore.Options{Runner: db})
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'files-internal'`)
	raw := []byte(`{"version":1,"verification_material":{},"envelope":{}}`)
	cand := func(publisher string) signatures.Candidate {
		c := signatures.Candidate{
			Object:  signatures.Object{SHA256: sha256.Sum256(raw), Scheme: signatures.SchemePEP740, Raw: raw, Size: int64(len(raw))},
			Subject: sha256.Sum256([]byte("a wheel")), SubjectName: "acme_tools-1.0-py3-none-any.whl", Role: signatures.RolePublisher,
			Source: "sibling", Location: "packages/acme-tools/acme_tools-1.0-py3-none-any.whl.provenance#/attestation_bundles/0/attestations/0",
		}
		if publisher != "" {
			c.Publisher = []byte(publisher)
		}
		return c
	}
	const (
		tools = `{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":"","claims":{}}`
		other = `{"kind":"GitHub","repository":"acme/other","workflow":"release.yml","environment":"","claims":{}}`
	)
	record := func(cands ...signatures.Candidate) {
		t.Helper()
		if err := db.InTx(ctx, func(tx meta.Tx) error {
			return s.Record(ctx, tx, signatures.Batch{RepoID: repo, Candidates: cands, Priority: signatures.PriorityUpload})
		}); err != nil {
			t.Fatal(err)
		}
	}
	record(cand(tools), cand(other), cand(""))
	record(cand(tools))
	if got := st.Text(`SELECT string_agg(o.scheme || ' ' || COALESCE(s.publisher->>'repository', '-'), ', ' ORDER BY s.id)
		FROM signatures s JOIN signature_objects o ON o.sha256 = s.object_sha256`); got != "pep740 acme/tools, pep740 acme/other, pep740 -" {
		t.Fatalf("rows = %q", got)
	}
	due, err := s.DueChecks(ctx, 10, nil)
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]bool{}
	for _, c := range due {
		var v any
		if len(c.Signature.Publisher) > 0 && json.Unmarshal(c.Signature.Publisher, &v) != nil {
			t.Fatalf("the check is handed %q", c.Signature.Publisher)
		}
		if m, ok := v.(map[string]any); ok {
			held[m["repository"].(string)] = true
		} else {
			held["-"] = true
		}
	}
	if len(due) != 3 || !held["acme/tools"] || !held["acme/other"] || !held["-"] {
		t.Fatalf("the check is handed %d rows: %v", len(due), held)
	}
	if _, err := st.TryText(`UPDATE signatures SET publisher = '"GitHub"'::jsonb RETURNING 'stored'`); err == nil {
		t.Fatal("a statement that is no JSON object was stored")
	}

	// A signature whose place or statement the columns do not take is not recorded, a long media type is cut, and the transaction that
	// hands them goes on (R-SIG-003, Q-SIG-68640).
	broken, whole := cand(""), cand("")
	broken.Object.Locator, broken.Location = "a\x00b", "broken.provenance"
	stated := cand(`{"kind":"a\u0000b"}`)
	stated.Location = "stated.provenance"
	bundle := []byte(`{"version":2}`)
	whole.Object = signatures.Object{SHA256: sha256.Sum256(bundle), MediaType: "application/" + strings.Repeat("a", 288), Raw: bundle, Size: int64(len(bundle))}
	whole.Location = "whole.provenance"
	record(broken, stated, whole)
	if got := st.Text(`SELECT string_agg(location, ', ') FROM signature_attachments WHERE location NOT LIKE 'packages/%'`); got != "whole.provenance" {
		t.Errorf("attachments at %q, want the whole signature's alone", got)
	}

	// Two statements of a few kilobytes are two signatures, each recorded, and the one again is the row that is there (Q-SIG-110100).
	long := func(seed uint64) signatures.Candidate {
		r, b := rand.New(rand.NewPCG(seed, 1)), make([]byte, 3500) //nolint:gosec // G404: a test's letters
		for i := range b {
			b[i] = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"[r.IntN(62)]
		}
		c := cand(`{"kind":"long","claims":{"n":"` + string(b) + `"}}`)
		c.Location = "long.provenance"
		return c
	}
	record(long(1), long(2))
	record(long(1))
	// Two spellings of one number are two statements, recorded by one batch and each attached once; the order of the members makes none.
	number := func(location, publisher string) signatures.Candidate {
		c := cand(publisher)
		c.Location = location + ".provenance"
		return c
	}
	record(number("number", `{"kind":"number","claims":{"n":1.0}}`), number("number", `{"kind":"number","claims":{"n":1.00}}`),
		number("order", `{"claims":{"n":1.0},"kind":"number"}`))
	for _, kind := range []string{"long", "number"} {
		if n := st.Number(`SELECT count(*) FROM signatures WHERE publisher->>'kind' = $1`, kind); n != 2 {
			t.Errorf("%d signatures of the statements %q, want 2", n, kind)
		}
		if n := st.Number(`SELECT count(DISTINCT signature_id) FROM signature_attachments WHERE location = $1`, kind+".provenance"); n != 2 {
			t.Errorf("%d signatures attached of the statements %q, want 2", n, kind)
		}
	}
}
