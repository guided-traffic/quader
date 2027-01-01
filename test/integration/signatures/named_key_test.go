//go:build integration

package signatures

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// A signature whose hint names a key that did not make it (R-SIG-012, R-SIG-016, Q-SIG-95520): which key decides, and which writes ask
// again.

// signingKey is an ECDSA key of the test (P-256, milliseconds) with its public half as PEM and its SHA-256.
type signingKey struct {
	key *ecdsa.PrivateKey
	pem string
	sum [32]byte
}

func newSigningKey(t *testing.T) signingKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return signingKey{key: k, pem: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), sum: sha256.Sum256(der)}
}

// bundle is the Sigstore bundle of k's message signature over file whose hint names the key named.
func (k signingKey) bundle(t *testing.T, file []byte, named signingKey) []byte {
	t.Helper()
	sum := sha256.Sum256(file)
	sig, err := ecdsa.SignASN1(rand.Reader, k.key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString
	return fmt.Appendf(nil, `{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","verificationMaterial":{"publicKey":{"hint":%q}},`+
		`"messageSignature":{"messageDigest":{"algorithm":"SHA2_256","digest":%q},"signature":%q}}`, b64(named.sum[:]), b64(sum[:]), b64(sig))
}

// anchor is the body that creates a public-key anchor of k.
func (k signingKey) anchor(key string) map[string]any {
	return map[string]any{"key": key, "title": key, "kind": "public-key", "publicKey": map[string]any{"keys": []map[string]string{{"pem": k.pem}}}}
}

// material is the stored material of a public-key anchor of k.
func (k signingKey) material(t *testing.T) json.RawMessage {
	t.Helper()
	m, err := json.Marshal(anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{{PEM: k.pem}}}})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestR_SIG_012_AProjectsKeyThatMadeASignatureWinsOverTheKeyItNames: a bundle whose hint names an installation anchor's key that did not
// make it is invalid in both projects that hold it; the Owner's anchor of the key that made it has it checked again and valid, internal
// in the Owner's project and untrusted in the other, and signature.invalid is recorded once in all. Integration, about 1 s beside the
// stack's start, a file and a bundle of a few hundred bytes.
func TestR_SIG_012_AProjectsKeyThatMadeASignatureWinsOverTheKeyItNames(t *testing.T) {
	e := newTrustEnv(t)
	signer, named := newSigningKey(t), newSigningKey(t)
	file := []byte("tool")
	bundle := signer.bundle(t, file, named)
	settings := e.call("GET", "/api/v1/signatures/settings", e.tokRita, nil, http.StatusOK)
	e.call("PATCH", "/api/v1/signatures/settings", e.tokRita, map[string]bool{"projectAnchors": true}, http.StatusOK, "If-Match", settings.Header.Get("ETag"))
	e.call("POST", "/api/v1/signatures/anchors", e.tokRita, named.anchor("named-key"), http.StatusCreated)
	for _, at := range []string{"web/files-internal", "ops/files"} {
		e.put(e.tokRita, at+"/tool.bin", file)
		e.put(e.tokRita, at+"/tool.bin.sigstore.json", bundle)
	}
	const states = `SELECT COALESCE(string_agg(state || ' ' || due || ' ' || (SELECT count(*) FROM signature_attachments), ','), '') FROM signatures`
	e.waitFor("the verdict under the named key", states, "invalid false 2")
	e.call("POST", "/api/v1/projects/web/signatures/anchors", e.tokOwen, signer.anchor("signing-key"), http.StatusCreated)
	e.waitFor("the verdict by the project's key", states, "valid false 2")
	e.waitFor("the trust in web", `SELECT t.state FROM signature_trust t JOIN project p ON p.id = t.project_id WHERE p.key = 'web'`, "internal")
	if got := e.badge(e.tokOwen, "web", "files-internal", "tool.bin"); got != "verified_internal" {
		t.Errorf("badge in web = %s, want verified_internal", got)
	}
	if got := e.badge(e.tokRita, "ops", "files", "tool.bin"); got != "untrusted signer_unknown" {
		t.Errorf("badge in ops = %s, want untrusted signer_unknown", got)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'signature.invalid'`); n != 1 {
		t.Errorf("%d events signature.invalid, want 1", n)
	}
}

// TestR_SIG_016_AVirtualThatListsAnUpstreamAsksItsProjectsKeys: of two signatures attached in a repository of the project upstream, one a
// named key refuted and one whose key nobody held, both are valid and internal in the project that holds the key that made them once a
// virtual repository of it is created with that repository as a member, and so is one of a repository moved into that project, through the API
// and the jobs of the server. Integration, about 2 s beside the stack's start, three files and bundles of a few hundred bytes.
func TestR_SIG_016_AVirtualThatListsAnUpstreamAsksItsProjectsKeys(t *testing.T) {
	e := newTrustEnv(t)
	signer, named := newSigningKey(t), newSigningKey(t)
	file := []byte("tool")
	settings := e.call("GET", "/api/v1/signatures/settings", e.tokRita, nil, http.StatusOK)
	e.call("PATCH", "/api/v1/signatures/settings", e.tokRita, map[string]bool{"projectAnchors": true}, http.StatusOK, "If-Match", settings.Header.Get("ETag"))
	e.call("POST", "/api/v1/signatures/anchors", e.tokRita, named.anchor("named-key"), http.StatusCreated)
	e.call("POST", "/api/v1/projects/web/signatures/anchors", e.tokOwen, signer.anchor("signing-key"), http.StatusCreated)
	e.put(e.tokRita, "ops/files/tool.bin", file)
	e.put(e.tokRita, "ops/files/tool.bin.sigstore.json", signer.bundle(t, file, named))
	e.put(e.tokRita, "ops/files/other.bin", []byte("other"))
	e.put(e.tokRita, "ops/files/other.bin.sigstore.json", signer.bundle(t, []byte("other"), signer))
	const states = `SELECT COALESCE(string_agg(state || ' ' || due, ',' ORDER BY state), '') FROM signatures`
	e.waitFor("the verdicts without the project's key", states, "invalid false,no_key false")
	// What a fill of the remote attaches, without an upstream to fetch from.
	e.st.Exec(`WITH r AS (INSERT INTO repositories (key, class, format, config, project_id)
			SELECT 'mirror', 'remote', 'generic', '{}', id FROM project WHERE key = 'upstream' RETURNING id),
		u AS (INSERT INTO upstream_repository (repository_id, kind) SELECT id, 'preset' FROM r)
		INSERT INTO signature_attachments (signature_id, repo_id, source, location) SELECT s.id, r.id, 'sibling', s.state || '.sigstore.json' FROM signatures s, r`)
	e.call("POST", "/api/v1/projects/web/repositories", e.tokOwen, map[string]any{
		"key": "all", "class": "virtual", "format": "generic", "virtual": map[string]any{"members": []string{"upstream/mirror"}},
	}, http.StatusCreated)
	e.waitFor("the verdicts by the key of the virtual repository's project", states, "valid false,valid false")
	const inWeb = `SELECT COALESCE(string_agg(t.state, ','), '') FROM signature_trust t JOIN project p ON p.id = t.project_id WHERE p.key = 'web'`
	e.waitFor("the trust in web", inWeb, "internal,internal")
	e.call("POST", "/api/v1/projects/ops/repositories", e.tokRita, map[string]any{"key": "moving", "class": "local", "format": "generic"}, http.StatusCreated)
	e.put(e.tokRita, "ops/moving/third.bin", []byte("third"))
	e.put(e.tokRita, "ops/moving/third.bin.sigstore.json", signer.bundle(t, []byte("third"), signer))
	e.waitFor("the verdict before the move", states, "no_key false,valid false,valid false")
	e.call("POST", "/api/v1/projects/ops/repositories/moving/move", e.tokRita, map[string]string{"project": "web"}, http.StatusOK)
	e.waitFor("the trust in web after the move", inWeb, "internal,internal,internal")
}

// TestR_SIG_016_WhichRefutedSignaturesAPublicKeyAnchorAsksAgain: of the signatures a named key refuted, a project's public-key anchor that
// is created, switched on or given another material makes due those of the scheme sigstore-bundle its project reaches, by a repository of
// its own or through a virtual one that lists an upstream's, and the switch of project anchors turned on does so for every project that
// holds such an anchor; an anchor of the installation asks for all. A further member of a virtual repository asks for what its project starts
// to reach by it, ordered with a verdict being written and with a new anchor. Nothing else is asked: no other reason, no anchor that is off
// or of another kind, and a row that is due keeps its attempts. A first attachment in a repository, by a detector's batch or by a copy, asks
// again, a second one does not, and a copy is ordered with a verdict being written: it takes a signature before its trust row, as a check
// does. Integration in process, under a second beside the stack's start, seven rows of bytes.
func TestR_SIG_016_WhichRefutedSignaturesAPublicKeyAnchorAsksAgain(t *testing.T) {
	ctx := context.Background()
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	e.st.Repository("web/all", "virtual", "generic", `{}`)
	e.st.RepositoryIn("ops", "ops-files", "local", "generic", `{}`)
	for _, key := range []string{"mirror", "unlisted"} {
		e.st.Exec(`WITH r AS (INSERT INTO repositories (key, class, format, config, project_id)
				SELECT $1, 'remote', 'generic', '{}', id FROM project WHERE key = 'upstream' RETURNING id)
			INSERT INTO upstream_repository (repository_id, kind) SELECT id, 'preset' FROM r`, key)
	}
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'all' AND m.key = 'mirror'`)
	project := func(key string) string { return e.st.Text(`SELECT id::text FROM project WHERE key = $1`, key) }
	repo := func(key string) int64 { return e.st.Number(`SELECT id FROM repositories WHERE key = $1`, key) }

	// record stores a signature as a detector's batch does; its name is the object's bytes.
	record := func(name, scheme, repoKey string) {
		t.Helper()
		object := sha256.Sum256([]byte(name))
		b := signatures.Batch{RepoID: repo(repoKey), Priority: signatures.PriorityFill, Candidates: []signatures.Candidate{{
			Object:  signatures.Object{SHA256: object, Scheme: scheme, Raw: []byte(name), Size: int64(len(name))},
			Subject: sha256.Sum256([]byte("subject")), Role: signatures.RolePublisher, Source: "sibling", Location: name,
		}}}
		if err := e.db.InTx(ctx, func(tx meta.Tx) error { return e.s.Record(ctx, tx, b) }); err != nil {
			t.Fatal(err)
		}
	}
	names := map[string]string{}
	for _, s := range []struct{ name, scheme, repo, reason string }{
		{"own", signatures.SchemeSigstoreBundle, "files", signatures.ReasonSignatureMismatch},
		{"listed", signatures.SchemeSigstoreBundle, "mirror", signatures.ReasonSignatureMismatch},
		{"unlisted", signatures.SchemeSigstoreBundle, "unlisted", signatures.ReasonSignatureMismatch},
		{"ops", signatures.SchemeSigstoreBundle, "ops-files", signatures.ReasonSignatureMismatch},
		{"npm", signatures.SchemeNPMRegistry, "files", signatures.ReasonSignatureMismatch},
		{"digest", signatures.SchemeSigstoreBundle, "files", signatures.ReasonDigestMismatch},
		{"waiting", signatures.SchemeSigstoreBundle, "files", signatures.ReasonSignatureMismatch},
	} {
		record(s.name, s.scheme, s.repo)
		sum := sha256.Sum256([]byte(s.name))
		names[hex.EncodeToString(sum[:])] = s.name
		e.st.Exec(`UPDATE signatures SET state = 'invalid', reason = $2 WHERE object_sha256 = $1`, sum[:], s.reason)
	}
	rest := func() {
		t.Helper()
		waiting := sha256.Sum256([]byte("waiting"))
		e.st.Exec(`UPDATE signatures SET due = (object_sha256 = $1), attempts = 3`, waiting[:])
	}
	// asked are the signatures that are due with their attempts anew, sorted; the one that was due before is not among them.
	asked := func() string {
		t.Helper()
		var out []string
		for _, sum := range strings.Split(e.st.Text(`SELECT COALESCE(string_agg(encode(object_sha256, 'hex'), ','), '') FROM signatures WHERE due AND attempts = 0`), ",") {
			if sum != "" {
				out = append(out, names[sum])
			}
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	off, on := false, true
	create := func(in signatures.AnchorInput) int64 {
		t.Helper()
		in.Title = in.Key
		if in.ProjectID != "" {
			in.Scope = anchors.ScopeProject
		} else {
			in.Scope = anchors.ScopeInstallation
		}
		a, err := e.s.CreateAnchor(ctx, admin, in)
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	update := func(id int64, p signatures.AnchorPatch) {
		t.Helper()
		if _, err := e.s.UpdateAnchor(ctx, admin, id, p, 0); err != nil {
			t.Fatal(err)
		}
	}
	projectAnchors := func(on bool) {
		t.Helper()
		s, err := e.s.Settings(ctx)
		if err == nil {
			_, err = e.s.UpdateSettings(ctx, admin, on, s.Version)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// member lists a repository in a virtual one as a save does, and hands it to the store.
	e.st.Repository("web/more", "virtual", "generic", `{}`)
	e.st.RepositoryIn("ops", "ops-all", "virtual", "generic", `{}`)
	list := func(tx meta.Tx, inProject, virtual, key string) error {
		if err := exec(tx, `INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT $1, (SELECT count(*) FROM virtual_members WHERE virtual_id = $1), $2`, repo(virtual), repo(key)); err != nil {
			return err
		}
		_, err := e.s.RecheckAddedMembers(ctx, tx, project(inProject), repo(virtual), []int64{repo(key)})
		return err
	}
	member := func(inProject, virtual, key string) {
		t.Helper()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error { return list(tx, inProject, virtual, key) }); err != nil {
			t.Fatal(err)
		}
	}
	unlist := func() {
		e.st.Exec(`DELETE FROM virtual_members WHERE NOT (virtual_id = $1 AND member_id = $2)`, repo("all"), repo("mirror"))
	}
	projectAnchors(true)
	var inWeb, inInstallation int64
	title := "Another title"
	release := newReleaseKey(t)
	openPGP, err := json.Marshal(anchors.Material{OpenPGP: &anchors.OpenPGPMaterial{Keys: string(release.public)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		act  func()
		want string
	}{
		{"an OpenPGP anchor of web", func() {
			create(signatures.AnchorInput{ProjectID: project("web"), Key: "release", Kind: anchors.KindOpenPGP, Material: openPGP})
		}, ""},
		{"a public-key anchor of web that is off", func() {
			inWeb = create(signatures.AnchorInput{ProjectID: project("web"), Key: "off", Kind: anchors.KindPublicKey, Material: newSigningKey(t).material(t), Enabled: &off})
		}, ""},
		{"that anchor switched on", func() { update(inWeb, signatures.AnchorPatch{Enabled: &on}) }, "listed own"},
		{"another title", func() { update(inWeb, signatures.AnchorPatch{Title: &title}) }, ""},
		{"another material", func() { update(inWeb, signatures.AnchorPatch{Material: newSigningKey(t).material(t)}) }, "listed own"},
		{"switched off", func() { update(inWeb, signatures.AnchorPatch{Enabled: &off}) }, ""},
		{"another material while it is off", func() { update(inWeb, signatures.AnchorPatch{Material: newSigningKey(t).material(t)}) }, ""},
		{"a public-key anchor of web created", func() {
			create(signatures.AnchorInput{ProjectID: project("web"), Key: "on", Kind: anchors.KindPublicKey, Material: newSigningKey(t).material(t)})
		}, "listed own"},
		{"a further member that attaches what web reaches by another virtual repository", func() { member("web", "more", "mirror") }, ""},
		{"a further member that attaches what web does not reach", func() { member("web", "all", "unlisted") }, "unlisted"},
		{"the same member of a second virtual repository", func() { member("web", "more", "unlisted"); unlist() }, ""},
		{"a further member of a project without an anchor", func() { member("ops", "ops-all", "unlisted"); unlist() }, ""},
		{"project anchors switched off", func() { projectAnchors(false) }, ""},
		{"a further member while project anchors are off", func() { member("web", "all", "unlisted"); unlist() }, ""},
		{"project anchors switched on", func() { projectAnchors(true) }, "listed own"},
		{"an anchor of the installation that is off", func() {
			inInstallation = create(signatures.AnchorInput{Key: "installation", Kind: anchors.KindPublicKey, Material: newSigningKey(t).material(t), Enabled: &off})
		}, ""},
		{"that anchor switched on", func() { update(inInstallation, signatures.AnchorPatch{Enabled: &on}) }, "listed npm ops own unlisted"},
		{"an anchor of the installation created", func() {
			create(signatures.AnchorInput{Key: "installation-2", Kind: anchors.KindPublicKey, Material: newSigningKey(t).material(t)})
		}, "listed npm ops own unlisted"},
		{"a first attachment in a repository", func() { record("own", signatures.SchemeSigstoreBundle, "ops-files") }, "own"},
		{"a second one", func() { record("own", signatures.SchemeSigstoreBundle, "ops-files") }, ""},
		{"a first attachment of another reason", func() { record("digest", signatures.SchemeSigstoreBundle, "ops-files") }, ""},
		{"a first attachment of another scheme", func() { record("npm", signatures.SchemeNPMRegistry, "ops-files") }, ""},
	} {
		rest()
		if c.act(); asked() != c.want {
			t.Errorf("%s: asked again %q, want %q", c.name, asked(), c.want)
		}
	}

	// A check that writes the verdict while a save lists the member: the save waits for the row and asks again.
	rest()
	unlisted, done := sha256.Sum256([]byte("unlisted")), make(chan error, 1)
	e.st.Exec(`UPDATE signatures SET due = true WHERE object_sha256 = $1`, unlisted[:])
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		if err := exec(tx, `UPDATE signatures SET due = false WHERE object_sha256 = $1`, unlisted[:]); err != nil {
			return err
		}
		go func() { done <- e.db.InTx(ctx, func(tx meta.Tx) error { return list(tx, "web", "all", "unlisted") }) }()
		e.waitLocked(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || asked() != "unlisted" {
		t.Errorf("a member listed beside a verdict: %v, asked again %q, want %q", err, asked(), "unlisted")
	}
	unlist()
	// A project's first public-key anchor beside a save that lists a member: the anchor waits for the save and asks what it lists.
	rest()
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		if err := list(tx, "ops", "ops-all", "unlisted"); err != nil {
			return err
		}
		key := newSigningKey(t).material(t)
		go func() {
			_, err := e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
				Scope: anchors.ScopeProject, ProjectID: project("ops"), Key: "first", Title: "first", Kind: anchors.KindPublicKey, Material: key,
			})
			done <- err
		}()
		e.waitLocked(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || asked() != "ops own unlisted" {
		t.Errorf("an anchor beside a listed member: %v, asked again %q, want %q", err, asked(), "ops own unlisted")
	}
	unlist()

	// A copy's own statements, whose sources are items: every signature of files hangs on one.
	item := e.st.Number(`WITH b AS (INSERT INTO blobs (sha256, sha1, md5, sha512, size)
			SELECT sha256(v), substring(sha512(v) FROM 1 FOR 20), decode(md5(v), 'hex'), sha512(v), octet_length(v) FROM (SELECT 'subject'::bytea AS v) c RETURNING sha256, size)
		INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) SELECT $1, 'tool.bin', '', 'file', sha256, size FROM b RETURNING id`, repo("files"))
	e.st.Exec(`UPDATE signature_attachments SET item_id = $1 WHERE repo_id = $2`, item, repo("files"))
	copied := func(tx meta.Tx, target string) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			t.Fatal("not a PostgreSQL transaction")
		}
		_, err := items.ReopenVerdicts(ctx, q.New(ptx), repo("files"), []int64{item}, repo(target))
		return err
	}
	e.st.Repository("web/release", "local", "generic", `{}`)
	for target, want := range map[string]string{"release": "own", "ops-files": ""} {
		rest()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error { return copied(tx, target) }); err != nil {
			t.Fatal(err)
		}
		if got := asked(); got != want {
			t.Errorf("a copy to %s: asked again %q, want %q", target, got, want)
		}
	}
	// A check that writes the verdict while the copy runs: the copy waits for the row and asks again.
	rest()
	waiting := sha256.Sum256([]byte("waiting"))
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		if err := exec(tx, `UPDATE signatures SET due = false WHERE object_sha256 = $1`, waiting[:]); err != nil {
			return err
		}
		go func() { done <- e.db.InTx(ctx, func(tx meta.Tx) error { return copied(tx, "release") }) }()
		e.waitLocked(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || asked() != "own waiting" {
		t.Errorf("a copy beside a verdict: %v, asked again %q, want %q", err, asked(), "own waiting")
	}
	// A check takes the signature before its trust row, and so does a copy: the one that wrote the signature writes its trust row while the
	// copy waits, and the copy then removes that row.
	e.st.Exec(`UPDATE signatures SET state = 'no_key', reason = NULL, due = (object_sha256 = $1)`, waiting[:])
	held := e.st.Number(`INSERT INTO signature_trust (signature_id, state, time_anchor_ids, anchor_epoch)
		SELECT id, 'untrusted', '{}', 0 FROM signatures WHERE object_sha256 = $1 RETURNING signature_id`, waiting[:])
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		if err := exec(tx, `UPDATE signatures SET due = false WHERE object_sha256 = $1`, waiting[:]); err != nil {
			return err
		}
		go func() { done <- e.db.InTx(ctx, func(tx meta.Tx) error { return copied(tx, "release") }) }()
		e.waitLocked(1)
		ptx, _ := postgres.Unwrap(tx)
		return q.New(ptx).SignatureTrustUpsert(ctx, q.SignatureTrustUpsertParams{
			Epoch: 1, SignatureIds: []int64{held}, ProjectIds: []string{""}, States: []string{"untrusted"}, AnchorIds: []string{"{}"}, TimeAnchorIds: []string{"{}"},
			BlockIds: []int64{0},
		})
	}); err != nil {
		t.Fatal(err)
	}
	err = <-done
	if n := e.st.Number(`SELECT count(*) FROM signature_trust`); err != nil || n != 0 || len(e.bad.list()) > 0 {
		t.Errorf("a copy beside a check's trust row: %v, %d rows left, want none, failed statements %v", err, n, e.bad.list())
	}
}
