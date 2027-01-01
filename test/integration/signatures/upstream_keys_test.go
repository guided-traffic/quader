//go:build integration

package signatures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/apk/alpinekeys"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/job"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_SIG_006_ARemotesUpstreamKeysCheckOnlyItsOwnPackagesSignatures: the keys an RPM remote's rpm.upstreamKeys and an apk remote's
// apk.upstreamKeys hold, and the key a VS Code extension remote stored for a version (formats/vsx.md Q-VSX-66), verify the signatures
// of the packages that remote attaches, which read valid and untrusted, as a Debian remote's release does (Q-SIG-31, Q-SIG-515); a
// package signed by the same key that only another remote attaches is not checked with them and stays no_key. Driven in this process:
// the store's records, the jobs signature-verify and signature-trust against the stack's database, no anchor. Integration, about 1 s
// beside the stack's start; the committed fixtures quader-hello (9.4 KB) and quader-six (6.6 KB) of RPM and libjpeg and kea (1.3 KB
// each) of Alpine, and two .vsix files of under a kilobyte built in the test.
func TestR_SIG_006_ARemotesUpstreamKeysCheckOnlyItsOwnPackagesSignatures(t *testing.T) {
	u := newUpstreamRig(t, "sigupstream")
	remote, attach, verdicts := u.remote, u.attach, u.verdicts

	t.Run("an RPM remote's keys verify its packages and no other remote's", func(t *testing.T) {
		const dir = "../../../internal/formats/rpm/testdata/signed/"
		publisher, second := readFile(t, dir+"publisher.asc"), readFile(t, dir+"second.asc")
		// rocky-a trusts the publisher's key and holds quader-hello, which that key signs; rocky-b trusts the second key and holds
		// quader-six, which both keys sign.
		a, b := remote(t, "rocky-a", "rpm", string(publisher)), remote(t, "rocky-b", "rpm", string(second))
		hello, six := readFile(t, dir+"quader-hello-1.0-1.noarch.rpm"), readFile(t, dir+"quader-six-1.0-1.noarch.rpm")
		attach(t, a, "9/BaseOS/x86_64/os/Packages/quader-hello-1.0-1.noarch.rpm", hello, signatures.SchemeOpenPGP, "rpm-header", rpmSignatures(t, hello))
		attach(t, b, "9/BaseOS/x86_64/os/Packages/quader-six-1.0-1.noarch.rpm", six, signatures.SchemeOpenPGP, "rpm-header", rpmSignatures(t, six))

		if got := verdicts(t, hello); len(got) != 1 || !strings.HasPrefix(got[0], "valid untrusted ") || !strings.Contains(got[0], fingerprint(t, publisher)) {
			t.Fatalf("quader-hello in rocky-a: %q, want one signature valid by the remote's key and untrusted", got)
		}
		got := verdicts(t, six)
		want := map[string]string{fingerprint(t, second): "valid untrusted", fingerprint(t, publisher): "no_key untrusted"}
		if len(got) != 2 {
			t.Fatalf("quader-six in rocky-b: %q, want two signatures", got)
		}
		for _, v := range got {
			for key, state := range want {
				if strings.Contains(v, key) && !strings.HasPrefix(v, state+" ") {
					t.Errorf("quader-six's signature by %s in rocky-b reads %q, want %s: only rocky-b's own keys check it", key, v, state)
				}
			}
		}
	})

	t.Run("a VS Code extension remote's stored key verifies its .vsix and no other remote's", func(t *testing.T) {
		u := u.at(t)
		st := u.st
		key := vsxtest.NewKey(5)
		pem := key.PEM()
		// vsx-a stored the key of its version, as a fill stores it beside the .sigzip; vsx-b names the same key and never stored it.
		vsxRemote := func(repo string) int64 {
			t.Helper()
			st.Repository("web/"+repo, "remote", "vsx", "")
			return st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)
		}
		a, b := vsxRemote("vsx-a"), vsxRemote("vsx-b")
		keyBlob := u.storeBlob(pem)
		st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at)
			VALUES ($1, $2, '', 'metadata', $3, 'https://open-vsx.localhost/', now(), now(), now() + interval '1 hour', now())`, a, key.Path(), keyBlob[:])
		core := u.attachVSIX(t, a, key, vsxtest.Spec{Namespace: "acme", Name: "core", Version: "1.0.0"})
		other := u.attachVSIX(t, b, key, vsxtest.Spec{Namespace: "acme", Name: "other", Version: "1.0.0"})

		if got := verdicts(t, core); len(got) != 1 || !strings.HasPrefix(got[0], "valid untrusted ") || !strings.Contains(got[0], key.ID) {
			t.Fatalf("acme.core in vsx-a: %q, want one signature valid by the stored key, untrusted, named by Open VSX's ID %s", got, key.ID)
		}
		if got := verdicts(t, other); len(got) != 1 || !strings.HasPrefix(got[0], "no_key untrusted") {
			t.Fatalf("acme.other in vsx-b: %q, want no_key: vsx-a's key does not check a .vsix only vsx-b holds", got)
		}
	})

	t.Run("an apk remote's keys verify its packages and no other remote's", func(t *testing.T) {
		const dir = "../../../internal/formats/apk/apkfile/testdata/"
		var signer, other string
		for _, k := range alpinekeys.Keys() {
			switch {
			case strings.Contains(k.Name, "6165ee59"):
				signer = string(k.PEM)
			case other == "":
				other = string(k.PEM)
			}
		}
		// alpine-a trusts the key that signs both packages and holds libjpeg; alpine-b trusts another of Alpine's keys and holds kea.
		a, b := remote(t, "alpine-a", "apk", signer), remote(t, "alpine-b", "apk", other)
		libjpeg, kea := readFile(t, dir+"libjpeg-9f-r0.apk"), readFile(t, dir+"kea-3.2.1-r1.apk")
		attach(t, a, "v3.25/main/x86_64/libjpeg-9f-r0.apk", libjpeg, signatures.SchemeAPKRSA, "apk-control", apkSignatures(t, libjpeg))
		attach(t, b, "v3.25/main/x86_64/kea-3.2.1-r1.apk", kea, signatures.SchemeAPKRSA, "apk-control", apkSignatures(t, kea))

		if got := verdicts(t, libjpeg); len(got) != 1 || !strings.HasPrefix(got[0], "valid untrusted") {
			t.Fatalf("libjpeg in alpine-a: %q, want one signature valid by the remote's key and untrusted", got)
		}
		if got := verdicts(t, kea); len(got) != 1 || !strings.HasPrefix(got[0], "no_key untrusted") {
			t.Fatalf("kea in alpine-b: %q, want no_key: alpine-a's key does not check a package only alpine-b holds", got)
		}
	})
}

// upstreamRig is one installation without an anchor whose signature jobs run in this process, over blobs held in memory.
type upstreamRig struct {
	st    *testenv.Stack
	db    *postgres.DB
	s     *sigstore.Store
	j     *job.Job
	blobs *watchedBlobs
}

// watchedBlobs are the blobs a check reads; onRead, when set, runs once, at the next read.
type watchedBlobs struct {
	*pkitest.Blobs
	onRead func()
}

func (b *watchedBlobs) Content(ctx context.Context, d [32]byte) (scheme.Content, error) {
	if f := b.onRead; f != nil {
		b.onRead = nil
		f()
	}
	return b.Blobs.Content(ctx, d)
}

func newUpstreamRig(t *testing.T, name string) *upstreamRig {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: name})
	db, err := postgres.Open(context.Background(), st.DatabaseConfig(), name, meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if n := st.Number(`SELECT count(*) FROM signature_anchors`); n != 0 {
		t.Fatalf("%d anchors before the test, want none: an anchor would decide what only the upstream keys are to decide here", n)
	}
	// The store reads a remote's stored keys document from the blobs the check reads.
	u := &upstreamRig{st: st, db: db, blobs: &watchedBlobs{Blobs: pkitest.NewBlobs()}}
	u.s = sigstore.New(sigstore.Options{Runner: db, Blobs: u.blobs})
	if u.j, err = job.New(job.Options{DB: db, Store: u.s, Blobs: u.blobs, Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	return u
}

// at is the rig as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (u *upstreamRig) at(t *testing.T) *upstreamRig {
	c := *u
	c.st = u.st.For(t)
	return &c
}

// remote creates a remote repository of format whose settings member holds the upstream keys.
func (u *upstreamRig) remote(t *testing.T, key, format, keys string) int64 {
	t.Helper()
	cfg, err := json.Marshal(map[string]any{format: map[string]string{"upstreamKeys": keys}})
	if err != nil {
		t.Fatal(err)
	}
	u.st.Repository("web/"+key, "remote", format, string(cfg))
	return u.st.Number(`SELECT id FROM repositories WHERE key = $1`, key)
}

// storeBlob stores data as a blob the check reads.
func (u *upstreamRig) storeBlob(data []byte) [32]byte {
	u.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size)
		SELECT sha256(v), substring(sha512(v) FROM 1 FOR 20), decode(md5(v), 'hex'), sha512(v), octet_length(v) FROM (SELECT $1::bytea AS v) c
		ON CONFLICT DO NOTHING`, data)
	return u.blobs.Put(data)
}

// attachVSIX stores a version's .vsix as a VS Code extension remote's fill commits it, its row naming the key, and records the .sigzip
// beside it as the format's detector names it.
func (u *upstreamRig) attachVSIX(t *testing.T, repo int64, key vsxtest.Key, v vsxtest.Spec) []byte {
	t.Helper()
	vsix, sigzip := vsxtest.VSIX(v), key.Sigzip(vsxtest.VSIX(v))
	sum := u.storeBlob(vsix)
	path := strings.ToLower(v.VSIXPath())
	u.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) VALUES ($1, $2, $3, 'file', $4, $5)`,
		repo, path, path[:strings.LastIndex(path, "/")], sum[:], len(vsix))
	u.st.Exec(`INSERT INTO vsx_files (item_id, repo_id, folded, version, platform, signature, key_id)
		SELECT id, repo_id, $3, $4, 'universal', 'verified', $5 FROM items WHERE repo_id = $1 AND path = $2`,
		repo, path, strings.ToLower(v.ID()), v.Version, key.ID)
	b := signatures.Batch{RepoID: repo, Priority: signatures.PriorityFill, Candidates: []signatures.Candidate{{
		Object:  signatures.Object{SHA256: sha256.Sum256(sigzip), Scheme: signatures.SchemeOpenVSXEd25519, Raw: sigzip, Size: int64(len(sigzip))},
		Subject: sum, Role: signatures.RoleRegistry, Source: "sibling", Location: strings.TrimSuffix(path, ".vsix") + ".sigzip",
	}}}
	if err := u.db.InTx(context.Background(), func(tx meta.Tx) error { return u.s.Record(context.Background(), tx, b) }); err != nil {
		t.Fatal(err)
	}
	return vsix
}

// attach records the signatures of a package as the format's detector names them, attached in the repository, and stores the package as
// the blob the check reads.
func (u *upstreamRig) attach(t *testing.T, repo int64, path string, pkg []byte, scheme, locator string, raws [][]byte) {
	t.Helper()
	sum := u.storeBlob(pkg)
	b := signatures.Batch{RepoID: repo, Priority: signatures.PriorityFill}
	for _, raw := range raws {
		b.Candidates = append(b.Candidates, signatures.Candidate{
			Object:  signatures.Object{SHA256: sha256.Sum256(raw), Scheme: scheme, Raw: raw, Size: int64(len(raw))},
			Subject: sum, Role: signatures.RolePublisher, Source: "embedded", Location: path, ContentBlob: sum, ContentLocator: locator,
		})
	}
	if err := u.db.InTx(context.Background(), func(tx meta.Tx) error { return u.s.Record(context.Background(), tx, b) }); err != nil {
		t.Fatal(err)
	}
}

// waits waits until a transaction of this stack waits for a lock another one holds.
func (u *upstreamRig) waits(t *testing.T, what string) {
	t.Helper()
	testenv.WaitFor(t, what, 20*time.Second, func() bool {
		return u.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
	})
}

// inForce asks, as the write of a verdict does, whether the upstream keys of a signature are still those of source.
func (u *upstreamRig) inForce(id int64, source sigstore.KeysSource) (a inForce) {
	a.err = u.db.InTx(context.Background(), func(tx meta.Tx) (err error) {
		a.same, err = u.s.KeysInForce(context.Background(), tx, id, source)
		return err
	})
	return a
}

// inForce is an answer of KeysInForce.
type inForce struct {
	same bool
	err  error
}

// exec runs a statement in tx.
func exec(tx meta.Tx, sql string, args ...any) error {
	ptx, _ := postgres.Unwrap(tx)
	_, err := ptx.Exec(context.Background(), sql, args...)
	return err
}

// verdicts runs both jobs and reads the signatures of the package: per signature its integrity state and its trust row in the
// installation's scope, with the key IDs it names.
func (u *upstreamRig) verdicts(t *testing.T, pkg []byte) []string {
	t.Helper()
	if err := u.j.RunVerify(context.Background(), &result{}); err != nil {
		t.Fatal(err)
	}
	if err := u.j.RunTrust(context.Background(), &result{}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(pkg)
	text := u.st.Text(`SELECT coalesce(string_agg(s.state || ' ' || coalesce(t.state, '-') || ' ' || array_to_string(s.key_ids, ','), ';' ORDER BY s.id), '')
		FROM signatures s LEFT JOIN signature_trust t ON t.signature_id = s.id AND t.project_id IS NULL
		WHERE s.subject_sha256 = $1`, sum[:])
	return strings.Split(text, ";")
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fingerprint is the fingerprint of an armored key, as a signature's key IDs name it.
func fingerprint(t *testing.T, armored []byte) string {
	t.Helper()
	p, err := anchors.Parse(anchors.KindOpenPGP, anchors.Material{OpenPGP: &anchors.OpenPGPMaterial{Keys: string(armored)}})
	if err != nil || len(p.OpenPGP) != 1 {
		t.Fatalf("the fixture's key: %v", err)
	}
	return strings.ToUpper(p.OpenPGP[0].Fingerprint)
}

// rpmSignatures are the signatures of an RPM package's header.
func rpmSignatures(t *testing.T, pkg []byte) [][]byte {
	t.Helper()
	sigs, err := rpmfile.ReadSignatures(bytes.NewReader(pkg))
	if err != nil {
		t.Fatal(err)
	}
	return sigs.HeaderSignatures()
}

// apkSignatures are the signature members of an apk package.
func apkSignatures(t *testing.T, pkg []byte) [][]byte {
	t.Helper()
	sigs, err := apkfile.ReadSignatures(bytes.NewReader(pkg))
	if err != nil || len(sigs) == 0 {
		t.Fatalf("the package's signature members: %v", err)
	}
	out := make([][]byte, len(sigs))
	for i, s := range sigs {
		out[i] = pkg[s.Offset : s.Offset+s.Size]
	}
	return out
}
