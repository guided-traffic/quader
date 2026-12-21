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

	"github.com/guided-traffic/quader/internal/formats/apk/alpinekeys"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/job"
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
	ctx := context.Background()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigupstream"})
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "sigupstream", meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if n := st.Number(`SELECT count(*) FROM signature_anchors`); n != 0 {
		t.Fatalf("%d anchors before the test, want none: an anchor would decide what only the upstream keys are to decide here", n)
	}
	// The store reads a remote's stored keys document from the blobs the check reads.
	blobs := pkitest.NewBlobs()
	s := sigstore.New(sigstore.Options{Runner: db, Blobs: blobs})
	j, err := job.New(job.Options{DB: db, Store: s, Blobs: blobs})
	if err != nil {
		t.Fatal(err)
	}
	// remote creates a remote repository of format whose settings member holds the upstream keys.
	remote := func(key, format, keys string) int64 {
		t.Helper()
		cfg, err := json.Marshal(map[string]any{format: map[string]string{"upstreamKeys": keys}})
		if err != nil {
			t.Fatal(err)
		}
		st.Repository("web/"+key, "remote", format, string(cfg))
		return st.Number(`SELECT id FROM repositories WHERE key = $1`, key)
	}
	// attach records the signatures of a package as the format's detector names them, attached in the repository, and stores the
	// package as the blob the check reads.
	attach := func(repo int64, path string, pkg []byte, scheme, locator string, raws [][]byte) {
		t.Helper()
		sum := blobs.Put(pkg)
		st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size)
			SELECT sha256(v), substring(sha512(v) FROM 1 FOR 20), decode(md5(v), 'hex'), sha512(v), octet_length(v) FROM (SELECT $1::bytea AS v) c
			ON CONFLICT DO NOTHING`, pkg)
		b := signatures.Batch{RepoID: repo, Priority: signatures.PriorityFill}
		for _, raw := range raws {
			b.Candidates = append(b.Candidates, signatures.Candidate{
				Object:  signatures.Object{SHA256: sha256.Sum256(raw), Scheme: scheme, Raw: raw, Size: int64(len(raw))},
				Subject: sum, Role: signatures.RolePublisher, Source: "embedded", Location: path, ContentBlob: sum, ContentLocator: locator,
			})
		}
		if err := db.InTx(ctx, func(tx meta.Tx) error { return s.Record(ctx, tx, b) }); err != nil {
			t.Fatal(err)
		}
	}
	// verdicts runs both jobs and reads the signatures of the package: per signature its integrity state and its trust row in the
	// installation's scope, with the key IDs it names.
	verdicts := func(pkg []byte) []string {
		t.Helper()
		if err := j.RunVerify(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
		if err := j.RunTrust(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(pkg)
		text := st.Text(`SELECT coalesce(string_agg(s.state || ' ' || coalesce(t.state, '-') || ' ' || array_to_string(s.key_ids, ','), ';' ORDER BY s.id), '')
			FROM signatures s LEFT JOIN signature_trust t ON t.signature_id = s.id AND t.project_id IS NULL
			WHERE s.subject_sha256 = $1`, sum[:])
		return strings.Split(text, ";")
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	t.Run("an RPM remote's keys verify its packages and no other remote's", func(t *testing.T) {
		const dir = "../../../internal/formats/rpm/testdata/signed/"
		publisher, second := read(dir+"publisher.asc"), read(dir+"second.asc")
		fp := func(armored []byte) string {
			t.Helper()
			p, err := anchors.Parse(anchors.KindOpenPGP, anchors.Material{OpenPGP: &anchors.OpenPGPMaterial{Keys: string(armored)}})
			if err != nil || len(p.OpenPGP) != 1 {
				t.Fatalf("the fixture's key: %v", err)
			}
			return strings.ToUpper(p.OpenPGP[0].Fingerprint)
		}
		packets := func(pkg []byte) [][]byte {
			t.Helper()
			sigs, err := rpmfile.ReadSignatures(bytes.NewReader(pkg))
			if err != nil {
				t.Fatal(err)
			}
			return sigs.HeaderSignatures()
		}
		// rocky-a trusts the publisher's key and holds quader-hello, which that key signs; rocky-b trusts the second key and holds
		// quader-six, which both keys sign.
		a, b := remote("rocky-a", "rpm", string(publisher)), remote("rocky-b", "rpm", string(second))
		hello, six := read(dir+"quader-hello-1.0-1.noarch.rpm"), read(dir+"quader-six-1.0-1.noarch.rpm")
		attach(a, "9/BaseOS/x86_64/os/Packages/quader-hello-1.0-1.noarch.rpm", hello, signatures.SchemeOpenPGP, "rpm-header", packets(hello))
		attach(b, "9/BaseOS/x86_64/os/Packages/quader-six-1.0-1.noarch.rpm", six, signatures.SchemeOpenPGP, "rpm-header", packets(six))

		if got := verdicts(hello); len(got) != 1 || !strings.HasPrefix(got[0], "valid untrusted ") || !strings.Contains(got[0], fp(publisher)) {
			t.Fatalf("quader-hello in rocky-a: %q, want one signature valid by the remote's key and untrusted", got)
		}
		got := verdicts(six)
		want := map[string]string{fp(second): "valid untrusted", fp(publisher): "no_key untrusted"}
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
		st := st.For(t)
		key := vsxtest.NewKey(5)
		pem := key.PEM()
		// vsx-a stored the key of its version, as a fill stores it beside the .sigzip; vsx-b names the same key and never stored it.
		vsxRemote := func(repo string) int64 {
			t.Helper()
			st.Repository("web/"+repo, "remote", "vsx", "")
			return st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)
		}
		a, b := vsxRemote("vsx-a"), vsxRemote("vsx-b")
		storeBlob := func(data []byte) [32]byte {
			t.Helper()
			st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size)
				SELECT sha256(v), substring(sha512(v) FROM 1 FOR 20), decode(md5(v), 'hex'), sha512(v), octet_length(v) FROM (SELECT $1::bytea AS v) c
				ON CONFLICT DO NOTHING`, data)
			return blobs.Put(data)
		}
		keyBlob := storeBlob(pem)
		st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at)
			VALUES ($1, $2, '', 'metadata', $3, 'https://open-vsx.localhost/', now(), now(), now() + interval '1 hour', now())`, a, key.Path(), keyBlob[:])
		// fill stores a version's .vsix as the remote's fill commits it, its row naming the key, and records the .sigzip beside it as
		// the format's detector names it.
		fill := func(repo int64, v vsxtest.Spec) []byte {
			t.Helper()
			vsix, sigzip := vsxtest.VSIX(v), key.Sigzip(vsxtest.VSIX(v))
			sum := storeBlob(vsix)
			path := strings.ToLower(v.VSIXPath())
			st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) VALUES ($1, $2, $3, 'file', $4, $5)`,
				repo, path, path[:strings.LastIndex(path, "/")], sum[:], len(vsix))
			st.Exec(`INSERT INTO vsx_files (item_id, repo_id, folded, version, platform, signature, key_id)
				SELECT id, repo_id, $3, $4, 'universal', 'verified', $5 FROM items WHERE repo_id = $1 AND path = $2`,
				repo, path, strings.ToLower(v.ID()), v.Version, key.ID)
			b := signatures.Batch{RepoID: repo, Priority: signatures.PriorityFill, Candidates: []signatures.Candidate{{
				Object:  signatures.Object{SHA256: sha256.Sum256(sigzip), Scheme: signatures.SchemeOpenVSXEd25519, Raw: sigzip, Size: int64(len(sigzip))},
				Subject: sum, Role: signatures.RoleRegistry, Source: "sibling", Location: strings.TrimSuffix(path, ".vsix") + ".sigzip",
			}}}
			if err := db.InTx(ctx, func(tx meta.Tx) error { return s.Record(ctx, tx, b) }); err != nil {
				t.Fatal(err)
			}
			return vsix
		}
		core := fill(a, vsxtest.Spec{Namespace: "acme", Name: "core", Version: "1.0.0"})
		other := fill(b, vsxtest.Spec{Namespace: "acme", Name: "other", Version: "1.0.0"})

		if got := verdicts(core); len(got) != 1 || !strings.HasPrefix(got[0], "valid untrusted ") || !strings.Contains(got[0], key.ID) {
			t.Fatalf("acme.core in vsx-a: %q, want one signature valid by the stored key, untrusted, named by Open VSX's ID %s", got, key.ID)
		}
		if got := verdicts(other); len(got) != 1 || !strings.HasPrefix(got[0], "no_key untrusted") {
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
		members := func(pkg []byte) [][]byte {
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
		// alpine-a trusts the key that signs both packages and holds libjpeg; alpine-b trusts another of Alpine's keys and holds kea.
		a, b := remote("alpine-a", "apk", signer), remote("alpine-b", "apk", other)
		libjpeg, kea := read(dir+"libjpeg-9f-r0.apk"), read(dir+"kea-3.2.1-r1.apk")
		attach(a, "v3.25/main/x86_64/libjpeg-9f-r0.apk", libjpeg, signatures.SchemeAPKRSA, "apk-control", members(libjpeg))
		attach(b, "v3.25/main/x86_64/kea-3.2.1-r1.apk", kea, signatures.SchemeAPKRSA, "apk-control", members(kea))

		if got := verdicts(libjpeg); len(got) != 1 || !strings.HasPrefix(got[0], "valid untrusted") {
			t.Fatalf("libjpeg in alpine-a: %q, want one signature valid by the remote's key and untrusted", got)
		}
		if got := verdicts(kea); len(got) != 1 || !strings.HasPrefix(got[0], "no_key untrusted") {
			t.Fatalf("kea in alpine-b: %q, want no_key: alpine-a's key does not check a package only alpine-b holds", got)
		}
	})
}
