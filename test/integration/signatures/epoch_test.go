//go:build integration

package signatures

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The anchor epoch's writers against PostgreSQL, in this process (R-SIG-016, R-SIG-017): no replica runs; each test opens the stack's
// database itself and drives the store directly.

// epochEnv is a stack's database with the store of signatures on it.
type epochEnv struct {
	t  *testing.T
	st *testenv.Stack
	s  *sigstore.Store
}

// newEpochEnv opens the database of a new stack.
func newEpochEnv(t *testing.T) *epochEnv {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigepoch"})
	db, err := postgres.Open(context.Background(), st.DatabaseConfig(), "sigepoch", meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return &epochEnv{t: t, st: st, s: sigstore.New(sigstore.Options{Runner: db})}
}

// npmSignature stores an npm registry signature of a version by keyid, attached in web/files: its message's digest is kept, so the check
// needs no subject, and no anchor knows the keyid, so it reads no_key (R-SIG-006, Q-SIG-50). A few hundred bytes.
func (e *epochEnv) npmSignature(n int, keyid, state, reason string, due bool) int64 {
	e.t.Helper()
	raw := fmt.Sprintf(`{"keyid":%q,"sig":%q}`, keyid, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{byte(n)}, 70)))
	e.st.Exec(`INSERT INTO signature_objects (sha256, scheme, raw, size) VALUES (sha256($1::bytea), 'npm-registry', $1::bytea, length($1::bytea))`, []byte(raw))
	id := e.st.Number(`INSERT INTO signatures (object_sha256, subject_sha256, subject_name, role, state, reason, key_ids, signed_digest, digest_alg, due)
		VALUES (sha256($1::bytea), sha256($2::bytea), $3, 'registry', $4, NULLIF($5, ''), ARRAY[$6], sha256($2::bytea), 'sha256', $7) RETURNING id`,
		[]byte(raw), []byte("tool-"+strconv.Itoa(n)), "tool@1.0."+strconv.Itoa(n), state, reason, keyid, due)
	e.st.Exec(`INSERT INTO signature_attachments (repo_id, signature_id, location, source)
		SELECT r.id, $1, 'tool/-/tool-1.0.'||$2||'.tgz#/dist/signatures/0', 'document' FROM repositories r WHERE r.key = 'files'`, id, strconv.Itoa(n))
	return id
}

// TestR_SIG_017_ARefreshedRootChecksTheVerdictsItMayHaveDecidedAgain: a stored refresh of the public Sigstore root and npm's keys
// changes the material of the shipped anchors sigstore-public and npmjs, so the invalid verdicts such material can decide
// (log_entry_invalid, timestamp_invalid, signature_mismatch) are due for their check again in its transaction; one of the bytes alone
// (digest_mismatch) stays as it is, and a refresh that is not newer makes nothing due (R-SIG-016, R-SIG-017, Q-SIG-430). Integration in
// process, under a second, three rows of bytes.
func TestR_SIG_017_ARefreshedRootChecksTheVerdictsItMayHaveDecidedAgain(t *testing.T) {
	e := newEpochEnv(t)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	logEntry := e.npmSignature(1, "SHA256:a", "invalid", signatures.ReasonLogEntryInvalid, false)
	stamp := e.npmSignature(2, "SHA256:a", "invalid", signatures.ReasonTimestampInvalid, false)
	digest := e.npmSignature(3, "SHA256:a", "invalid", signatures.ReasonDigestMismatch, false)
	due := func() string {
		return e.st.Text(`SELECT COALESCE(string_agg(id::text, ',' ORDER BY id) FILTER (WHERE due), '') FROM signatures`)
	}
	rel := shipped.Release()
	refreshed := shipped.Refreshed{TrustedRoot: rel.TrustedRoot, NPMKeys: rel.NPMKeys, TUFVersion: rel.TUFVersion + 1}
	if stored, err := e.s.StoreTrustRoot(ctx, refreshed); err != nil || !stored {
		t.Fatalf("the refresh: stored %v, %v", stored, err)
	}
	if got, want := due(), fmt.Sprintf("%d,%d", logEntry, stamp); got != want {
		t.Fatalf("due after the refresh: %q, want %q (the digest mismatch %d stays)", got, want, digest)
	}
	e.st.Exec(`UPDATE signatures SET due = false`)
	if stored, err := e.s.StoreTrustRoot(ctx, refreshed); err != nil || stored {
		t.Fatalf("the same version again: stored %v, %v", stored, err)
	}
	if got := due(); got != "" {
		t.Fatalf("a refresh that stored nothing made %q due", got)
	}
}
