//go:build integration

package signatures

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/job"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// unforeseen is the store with one signature whose verdict no check lets through: it stands for a result the database refuses for a
// reason the check does not know.
type unforeseen struct {
	*sigstore.Store
	subject string
	ids     map[int64]bool
}

func (u *unforeseen) DueChecks(ctx context.Context, limit int, inFlight []int64) ([]sigstore.Check, error) {
	cs, err := u.Store.DueChecks(ctx, limit, inFlight)
	for _, c := range cs {
		if c.Signature.SubjectName == u.subject {
			u.ids[c.Signature.ID] = true
		}
	}
	return cs, err
}

func (u *unforeseen) WriteCheck(ctx context.Context, tx meta.Tx, id int64, scheme string, r signatures.Result, at time.Time) (signatures.State, bool, error) {
	if u.ids[id] {
		r.PredicateType = strings.Repeat("p", 600)
	}
	return u.Store.WriteCheck(ctx, tx, id, scheme, r, at)
}

// TestR_SIG_011_ASignatureWithUnusualTextNeverStopsTheOthers: Sigstore bundles whose statement or whose skipped member holds what the
// signature's row or a later read of it is refused for, stored in one repository, are malformed, and a verdict the database refuses all
// the same spends an attempt of its own row; the run ends without an error and checks the signature behind them, one of another
// repository. Then the row itself: a result at every bound of the check is written, and what the check refuses the database refuses too,
// as an error of the data. Integration in process, no replica, about 0.3 s beside its stack, rows of bytes and one of 48 KiB.
func TestR_SIG_011_ASignatureWithUnusualTextNeverStopsTheOthers(t *testing.T) {
	ctx := context.Background()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigrefused"})
	st.Repository("web/files-internal", "local", "generic", `{}`)
	st.Project("ops")
	st.RepositoryIn("ops", "files", "local", "generic", `{}`)
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "sigrefused", meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	s := sigstore.New(sigstore.Options{Runner: db})

	// record stores a bundle signed with a key nobody knows over a statement of predicateType, as a commit in the repository does; extra is
	// a member the verifier skips. The subject's name and digest let the check run without the subject's blob.
	record := func(repo, name, predicateType, extra string) {
		t.Helper()
		subject := sha256.Sum256([]byte(name))
		statement := fmt.Sprintf(`{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":"%s","digest":{"sha256":"%x"}}],"predicateType":"%s"}`,
			name, subject, predicateType)
		raw := fmt.Appendf(nil, `{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","verificationMaterial":{"publicKey":{"hint":"a-key"}%s},`+
			`"dsseEnvelope":{"payload":"%s","payloadType":"application/vnd.in-toto+json","signatures":[{"sig":"bm9uZQ=="}]}}`,
			extra, base64.StdEncoding.EncodeToString([]byte(statement)))
		if err := db.InTx(ctx, func(tx meta.Tx) error {
			return s.Record(ctx, tx, signatures.Batch{
				RepoID: st.Number(`SELECT id FROM repositories WHERE key = $1`, repo), Priority: signatures.PriorityFill,
				Candidates: []signatures.Candidate{{
					Object:  signatures.Object{SHA256: sha256.Sum256(raw), Scheme: signatures.SchemeSigstoreBundle, Raw: raw, Size: int64(len(raw))},
					Subject: subject, SubjectName: name, SignedDigest: subject[:], DigestAlg: "sha256", Role: signatures.RoleAttestation,
					Source: "sibling", Location: name + ".sigstore.json",
				}},
			})
		}); err != nil {
			t.Fatal(err)
		}
	}
	const slsa = "https://slsa.dev/provenance/v1"
	record("files-internal", "long", strings.Repeat("p", 600), "")
	record("files-internal", "nul", `a\u0000b`, "")
	record("files-internal", "skipped", slsa, `,"x":"\u0000"`)
	record("files-internal", "unforeseen", slsa, "")
	record("files", "ordinary", slsa, "")

	j, err := job.New(job.Options{DB: db, Store: &unforeseen{Store: s, subject: "unforeseen", ids: map[int64]bool{}}, Concurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.RunVerify(ctx, &result{}); err != nil {
		t.Fatalf("the run ended with %v", err)
	}
	for name, want := range map[string]string{
		"long":       "malformed limits_exceeded due=false attempts=0 later=false",
		"nul":        "malformed content_unreadable due=false attempts=0 later=false",
		"skipped":    "malformed content_unreadable due=false attempts=0 later=false",
		"unforeseen": "pending  due=true attempts=1 later=true",
		"ordinary":   "no_key  due=false attempts=0 later=false",
	} {
		if got := st.Text(`SELECT state || ' ' || COALESCE(reason, '') || ' due=' || due || ' attempts=' || attempts || ' later=' || (not_before > now())
			FROM signatures WHERE subject_name = $1`, name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}

	id := st.Number(`SELECT id FROM signatures WHERE subject_name = 'ordinary'`)
	write := func(change func(r *signatures.Result)) error {
		r := signatures.Result{State: signatures.StateValid, Role: signatures.RoleAttestation}
		change(&r)
		return db.InTx(ctx, func(tx meta.Tx) error {
			_, ok, err := s.WriteCheck(ctx, tx, id, signatures.SchemeSigstoreBundle, r, time.Time{})
			if err == nil && !ok {
				t.Error("the verdict was not written")
			}
			return err
		})
	}
	// text is n characters no compression shortens, which an index of the key identifiers holds at their full length.
	text := func(n int) string {
		b := make([]byte, n)
		if _, err := rand.Read(b); err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(b)[:n]
	}
	if err := write(func(r *signatures.Result) {
		r.PredicateType, r.KeyIDs = strings.Repeat("ü", signatures.MaxPredicateType), []string{text(signatures.MaxKeyID)}
		// The signer that grows most as the column writes it: an array of empty strings, a space behind each comma.
		r.Signer = []byte(`{"chain":[` + strings.Repeat(`"",`, (signatures.MaxSigner-len(`{"chain":[""]}`))/3) + `""]}`)
		r.ClaimedAt, r.ProvenAt = time.Date(1, 1, 1, 0, 0, 1, 0, time.UTC), time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	}); err != nil {
		t.Errorf("a result at the bounds: %v", err)
	}
	for name, change := range map[string]func(r *signatures.Result){
		"a predicate type of 513 characters": func(r *signatures.Result) { r.PredicateType = strings.Repeat("ü", signatures.MaxPredicateType+1) },
		"a predicate type with U+0000":       func(r *signatures.Result) { r.PredicateType = "a\x00b" },
		"a signer with U+0000":               func(r *signatures.Result) { r.Signer = []byte(`{"subject":"\u0000"}`) },
		"a signer of 64 KiB":                 func(r *signatures.Result) { r.Signer = []byte(`{"subject":"` + strings.Repeat("s", 64<<10) + `"}`) },
		"a key identifier with U+0000":       func(r *signatures.Result) { r.KeyIDs = []string{"a\x00"} },
		"a key identifier that is no UTF-8":  func(r *signatures.Result) { r.KeyIDs = []string{"Caf\xe9"} },
		"a key identifier of 3,000 bytes":    func(r *signatures.Result) { r.KeyIDs = []string{text(3000)} },
		"a time before the year 1":           func(r *signatures.Result) { r.ClaimedAt = time.Unix(-1<<40, 0) },
	} {
		if err := write(change); !sigstore.Refused(err) {
			t.Errorf("%s: %v, want the database's refusal of the data", name, err)
		}
	}
}
