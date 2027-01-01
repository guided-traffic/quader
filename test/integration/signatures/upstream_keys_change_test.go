//go:build integration

package signatures

import (
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_006_AChangeOfARemotesUpstreamKeysHasItsSignaturesCheckedAgain: a save of a remote's upstream keys through the management API
// makes the signatures that remote attaches due where they are no_key, or invalid because a key refuted them, and wakes the job; the next
// run decides them with the keys in force. A valid one and one that only another remote attaches are not checked again, and with the keys
// taken out only the refuted ones are. A check that was running while the keys changed writes no verdict of the keys before, whether a
// save or a restore's replay changed them. What is checked again waits behind every signature that is due for its first check. Driven in
// this process but for the saves, which a replica of the role api takes. Integration, about 1 s beside the stack's start; the committed
// fixtures quader-hello (9.4 KB) and quader-six (6.6 KB) of RPM and libjpeg (1.3 KB) of Alpine.
func TestR_SIG_006_AChangeOfARemotesUpstreamKeysHasItsSignaturesCheckedAgain(t *testing.T) {
	u := newUpstreamRig(t, "sigkeychange")
	rita := u.st.User("rita")
	u.st.Bind("admin", rita)
	tok := u.st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	api := u.st.Start(t, testenv.ReplicaOptions{Name: "api-1", Role: "api"})

	const dir = "../../../internal/formats/rpm/testdata/signed/"
	publisher, second := readFile(t, dir+"publisher.asc"), readFile(t, dir+"second.asc")
	both := string(publisher) + string(second)
	hello, six := readFile(t, dir+"quader-hello-1.0-1.noarch.rpm"), readFile(t, dir+"quader-six-1.0-1.noarch.rpm")
	libjpeg := readFile(t, "../../../internal/formats/apk/apkfile/testdata/libjpeg-9f-r0.apk")

	// rocky trusts the second key and holds hello, which the publisher signs, and six, which both keys sign; alpine has no key.
	u.st.CreateRepository(api, tok, map[string]any{
		"key": "rocky", "format": "rpm", "class": "remote", "remote": map[string]any{"url": "https://rocky.localhost/"},
		"rpm": map[string]any{"upstreamKeys": string(second)},
	})
	rocky, alpine := u.st.Number(`SELECT id FROM repositories WHERE key = 'rocky'`), u.remote(t, "alpine", "apk", "")
	u.attach(t, rocky, "9/BaseOS/x86_64/os/Packages/quader-hello-1.0-1.noarch.rpm", hello, signatures.SchemeOpenPGP, "rpm-header", rpmSignatures(t, hello))
	u.attach(t, rocky, "9/BaseOS/x86_64/os/Packages/quader-six-1.0-1.noarch.rpm", six, signatures.SchemeOpenPGP, "rpm-header", rpmSignatures(t, six))
	u.attach(t, alpine, "v3.25/main/x86_64/libjpeg-9f-r0.apk", libjpeg, signatures.SchemeAPKRSA, "apk-control", apkSignatures(t, libjpeg))

	// save stores the remote's upstream keys, nil for none.
	save := func(keys any) {
		t.Helper()
		a := u.st.Do(api, http.MethodPatch, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/rocky", tok, map[string]any{"rpm": map[string]any{"upstreamKeys": keys}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusOK {
			t.Fatalf("save the upstream keys: %d %s", a.Status, a.Body)
		}
	}
	// due names the signatures that wait for a check, each by its package and the verdict it has.
	due := func() string {
		t.Helper()
		sum := func(pkg []byte) []byte { s := sha256.Sum256(pkg); return s[:] }
		return u.st.Text(`SELECT coalesce(string_agg(CASE subject_sha256 WHEN $1 THEN 'hello' WHEN $2 THEN 'six' ELSE 'libjpeg' END || ' ' || state, ', '
			ORDER BY subject_sha256 = $2, id), '') FROM signatures WHERE due`, sum(hello), sum(six))
	}
	expect := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	state := func(pkg []byte) string { t.Helper(); s, _, _ := strings.Cut(u.verdicts(t, pkg)[0], " "); return s }

	expect("hello without its key", state(hello), "no_key")
	save(both)
	expect("due once the publisher's key is saved", due(), "hello no_key, six no_key")
	if n := u.st.Number(`SELECT count(*) FROM job WHERE kind = 'signature-verify' AND state = 'queued'`); n != 1 {
		t.Errorf("%d queued runs of signature-verify after the save, want 1", n)
	}
	if n := u.st.Number(`SELECT count(*) FROM signatures WHERE due AND priority = 3`); n != 2 {
		t.Errorf("%d signatures due at discovery's priority after the save, want 2", n)
	}
	expect("hello with its key", state(hello), "valid")
	expect("due after the run", due(), "")

	save(string(second))
	expect("due once the key that verified is gone", due(), "")
	refute := func() {
		t.Helper()
		u.st.Exec(`UPDATE signatures SET state = 'invalid', reason = 'signature_mismatch' WHERE subject_sha256 = (SELECT sha256 FROM blobs WHERE size = $1)`, len(hello))
	}
	refute()
	save(both)
	expect("due once the keys that refuted hello changed", due(), "hello invalid")
	expect("hello with the corrected keys", state(hello), "valid")

	refute()
	u.st.Exec(`UPDATE signatures SET state = 'no_key' WHERE subject_sha256 = (SELECT sha256 FROM blobs WHERE size = $1)`, len(six))
	save(nil)
	expect("due once the remote has no key", due(), "hello invalid")
	expect("hello without a key", state(hello), "no_key")

	save(string(second))
	u.blobs.onRead = func() { save(both) }
	expect("hello, whose key was saved while it was checked", state(hello), "valid")

	// A restore's replay takes the repository's row, writes the keys and no lock of the settings: a verdict waits for it too.
	object := sha256.Sum256(rpmSignatures(t, hello)[0])
	id := u.st.Number(`SELECT id FROM signatures WHERE object_sha256 = $1`, object[:])
	before, err := u.s.UpstreamKeys(t.Context(), []int64{id})
	if err != nil {
		t.Fatal(err)
	}
	asked := make(chan inForce, 1)
	if err := u.db.InTx(t.Context(), func(tx meta.Tx) error {
		if err := exec(tx, `SELECT id FROM repositories WHERE id = $1 FOR UPDATE`, rocky); err != nil {
			return err
		}
		go func() { asked <- u.inForce(id, before[id].Source) }()
		u.waits(t, "the verdict at the row the replay holds")
		return exec(tx, `UPDATE repositories SET config = jsonb_set(config, '{rpm,upstreamKeys}', to_jsonb($2::text)) WHERE id = $1`, rocky, string(second))
	}); err != nil {
		t.Fatal(err)
	}
	if a := <-asked; a.err != nil || a.same {
		t.Errorf("after the replay wrote the keys: in force %v, %v, want another source", a.same, a.err)
	}
}
