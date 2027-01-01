//go:build integration

package bastion

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_013_AFilesReadOfAVirtualRepositoryThroughABastionIsTheCallersOwnRead: a GET of /files/ of a virtual repository through a
// Bastion is the main installation's read of the file its members store, decided for the caller as its own request (R-STOR-012,
// Q-STOR-795): the member's bytes without the member's name (R-BAS-099 row 5), and for acme-part, who may read plain-lib through no
// member of npm-all, the 404 of a missing file, each time from the main installation, although the Bastion keeps the bytes a full
// reader fetched (R-BAS-022). A remote member's delivery rules and the virtual repository's own malware switch decide it too: a block
// written on npm-remote and the switch turned on at nuget-all are each a content entry of the feed for the virtual repository, so the
// Bastion stops serving what it kept and relays the main installation's refusal, whose text names no member (R-BAS-114), while the
// member's own address still serves the file the virtual repository's switch refuses (Q-MAL-32). The virtual repository's signature gate
// reads the attachments of the members each caller reads (R-SIG-065): a package whose one signature nuget-remote holds passes for a full
// reader and is refused as missing for acme-part, before and after the full reader's read. The malware switch is on nuget-all, not
// npm-all: the content entry of the block makes every answer of npm-all the Bastion keeps ask again for the skew margin (R-BAS-022,
// Q-BAS-31), so a kept answer of npm-all could not be shown after it. Integration, area bastion: one world, one Bastion, two npm
// tarballs and two nupkgs of a few hundred bytes, and left-pad 1.3.0 (3.6 KB) of the npm stub in the remote's store.
func TestR_BAS_013_AFilesReadOfAVirtualRepositoryThroughABastionIsTheCallersOwnRead(t *testing.T) {
	w := newWorld(t, worldOptions{})
	w.publishNPM("@acme/sdk", "1.0.0")
	w.publishNPM("plain-lib", "1.0.0")
	w.publishNuGet("Acme.Sdk", "1.0.0")
	w.publishNuGet("Other.Lib", "1.0.0")
	// left-pad 1.3.0 in the remote's store: the format's address fills it from the upstream; /files/ never fetches (R-STOR-012).
	if a := w.api(http.MethodGet, tarballPath(npmRemote, "left-pad", "1.3.0"), w.admin, nil); a.Status != http.StatusOK {
		t.Fatalf("the remote's fill of left-pad 1.3.0: %d %s", a.Status, a.Body)
	}
	files := func(repo, p string) string { return "/files/" + repo + "/" + p }
	const (
		sdk     = "@acme/sdk/-/sdk-1.0.0.tgz"
		plain   = "plain-lib/-/plain-lib-1.0.0.tgz"
		pad     = "left-pad/-/left-pad-1.3.0.tgz"
		checked = "acme.sdk/1.0.0/acme.sdk.1.0.0.nupkg"
		other   = "other.lib/1.0.0/other.lib.1.0.0.nupkg"
	)
	stored := map[string][]byte{}
	for p, holder := range map[string]string{sdk: npmLocal, plain: npmLocal, pad: npmRemote, checked: ngLocal, other: ngLocal} {
		a := w.api(http.MethodGet, files(holder, p), w.admin, nil)
		if a.Status != http.StatusOK || len(a.Body) == 0 {
			t.Fatalf("the main installation's read of %s in %s: %d %s", p, holder, a.Status, a.Body)
		}
		stored[p] = a.Body
	}
	b := w.newBastion(t, bastionOptions{}).wait()
	r := b.reps[0]
	full := callOpts{token: w.full.token, addr: "198.51.100.191"}
	part := callOpts{token: w.part.token, addr: "198.51.100.192"}
	served := func(t *testing.T, path, want string, c callOpts) {
		t.Helper()
		got := r.do(t, http.MethodGet, path, c)
		if got.Status != http.StatusOK || !bytes.Equal(got.Body, stored[want]) {
			t.Fatalf("GET %s: %d, %d bytes %s; want 200 with the %d bytes the member stores", path, got.Status, len(got.Body), got.Body, len(stored[want]))
		}
		if from := got.Header.Get("Quader-Resolved-From"); from != "" {
			t.Errorf("GET %s names the member %q to a caller of the Bastion", path, from)
		}
	}
	// kept is served to the full reader from what the Bastion keeps: the main installation is not asked (R-BAS-022).
	kept := func(t *testing.T, path, want string) {
		t.Helper()
		m := w.front.Mark()
		served(t, path, want, full)
		if fw := w.front.Forwards(m, path); len(fw) != 0 {
			t.Fatalf("GET %s by a full reader asked the main installation %d times, want the Bastion's copy", path, len(fw))
		}
	}

	t.Run("R-STOR-012 the member's file, decided for each caller", func(t *testing.T) {
		served(t, files(npmAll, sdk), sdk, full)
		kept(t, files(npmAll, sdk), sdk)
		served(t, files(npmAll, sdk), sdk, part) // acme-part reads @acme/* of npm-local through npm-all
		served(t, files(npmAll, plain), plain, full)
		missing := r.do(t, http.MethodGet, files(npmAll, "plain-lib/-/plain-lib-9.9.9.tgz"), part)
		m := w.front.Mark()
		for i := range 2 {
			got := r.do(t, http.MethodGet, files(npmAll, plain), part)
			if got.Status != http.StatusNotFound || got.Code() != missing.Code() || bytes.Contains(got.Body, stored[plain][:16]) {
				t.Fatalf("acme-part's read %d of plain-lib, which it may read through no member: %d %s; want the 404 of a missing file (%d %s)",
					i+1, got.Status, got.Body, missing.Status, missing.Body)
			}
		}
		// Each refusal is the main installation's answer to that read, not a negative entry of the Bastion (R-BAS-024).
		if fw := w.front.Forwards(m, files(npmAll, plain)); len(fw) != 2 || fw[0].Status != http.StatusNotFound || fw[1].Status != http.StatusNotFound {
			t.Errorf("acme-part's two reads of plain-lib reached the main installation as %d forwards (%s), want two answered 404", len(fw), statuses(fw))
		}
		kept(t, files(npmAll, plain), plain) // the refusal of one caller removed nothing the Bastion keeps
	})

	t.Run("R-CUR-003 a remote member's delivery rules", func(t *testing.T) {
		w := w.at(t)
		served(t, files(npmAll, pad), pad, full)
		kept(t, files(npmAll, pad), pad)
		w.st.MustPutDeliveryRule(w.main, w.admin, npmRemote, testenv.VersionRule("left-pad", "1.3.0", "block"))
		w.st.WaitDelivered(t, w.main, w.admin, npmRemote, "left-pad", "1.3.0", false)
		t.Logf("refused after %v", refused(t, b, files(npmAll, pad), full, http.StatusForbidden))
		got := r.do(t, http.MethodGet, files(npmAll, pad), full)
		const text = "left-pad 1.3.0 is not allowed in this repository: blocked by a rule of the repository."
		if got.Code() != "not_allowed_in_repository" || !strings.Contains(string(got.Body), text) ||
			strings.Contains(string(got.Body), "npm-remote") || strings.Contains(string(got.Body), "/ui/") {
			t.Fatalf("the refusal through npm-all: %d %s; want not_allowed_in_repository with %q, naming no member and no page", got.Status, got.Body, text)
		}
	})

	t.Run("R-MAL-020 the virtual repository's malware switch", func(t *testing.T) {
		w := w.at(t)
		// Other.Lib's package could not be scanned and Acme.Sdk's is clean, as the job writes the verdicts: both served while no switch is on.
		w.st.Exec(`INSERT INTO malware_scan (sha256, state, reason, holder_repo_id, size, due, scanned_at)
			SELECT i.blob_sha256, CASE WHEN i.path = $1 THEN 'unscannable' ELSE 'clean' END, CASE WHEN i.path = $1 THEN 'encrypted' END,
			       i.repo_id, i.size, false, now()
			  FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'nuget-local' AND i.path IN ($1, $2)
			ON CONFLICT (sha256) DO UPDATE SET state = EXCLUDED.state, reason = EXCLUDED.reason, due = false, scanned_at = now()`, other, checked)
		served(t, files(ngAll, other), other, full)
		kept(t, files(ngAll, other), other)
		w.mustAPI(http.MethodPatch, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/nuget-all", http.StatusOK,
			map[string]any{"malware": map[string]any{"onlyChecked": true}}, "If-Match", "*", "Content-Type", "application/merge-patch+json")
		testenv.WaitFor(t, "the switch of nuget-all at the main installation", 15*time.Second, func() bool {
			return w.api(http.MethodGet, files(ngAll, other), w.full.token, nil).Status == http.StatusForbidden
		})
		t.Logf("refused after %v", refused(t, b, files(ngAll, other), full, http.StatusForbidden))
		if got := r.do(t, http.MethodGet, files(ngAll, other), full); got.Code() != "malware_not_checked" {
			t.Fatalf("the unchecked package through nuget-all: %d %s; want malware_not_checked", got.Status, got.Body)
		}
		served(t, files(ngAll, checked), checked, full) // a checked package is served through the switch
		served(t, files(ngLocal, other), other, full)   // the member's own switch is off
	})

	t.Run("R-SIG-065 the virtual repository's signature gate reads the members of each caller", func(t *testing.T) {
		w := w.at(t)
		served(t, files(ngAll, checked), checked, part) // acme-part reads Acme.* of nuget-local through nuget-all
		// Acme.Sdk's one signature is attached at nuget-remote, which acme-part does not read. The rows are a settled verdict, as the jobs
		// write it, since no worker is part of this suite.
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		w.mustAPI(http.MethodPost, "/api/v1/signatures/anchors", http.StatusCreated, map[string]any{
			"key": "acme-release", "title": "Acme release key", "kind": "public-key",
			"publicKey": map[string]any{"keys": []map[string]string{{"pem": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}}},
		})
		w.st.Exec(`WITH o AS (INSERT INTO signature_objects (sha256, scheme, raw, size) VALUES (sha256('sig'::bytea), 'openpgp', 'sig'::bytea, 3) RETURNING sha256),
			s AS (INSERT INTO signatures (object_sha256, subject_sha256, role, state, due, checked_at)
			      SELECT o.sha256, i.blob_sha256, 'publisher', 'valid', false, now()
			        FROM o, items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'nuget-local' AND i.path = $1 RETURNING id),
			a AS (INSERT INTO signature_attachments (repo_id, signature_id, location, source)
			      SELECT r.id, s.id, $1, 'upload' FROM s, repositories r WHERE r.key = 'nuget-remote' RETURNING signature_id)
			INSERT INTO signature_trust (signature_id, state, anchor_ids, time_anchor_ids, anchor_epoch)
			SELECT a.signature_id, 'internal', ARRAY[t.id], '{}', g.anchor_epoch FROM a, signature_anchors t, signature_settings g WHERE t.key = 'acme-release'`, checked)
		w.mustAPI(http.MethodPatch, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/nuget-all", http.StatusOK,
			map[string]any{"signatures": map[string]any{"onlyVerified": true}}, "If-Match", "*", "Content-Type", "application/merge-patch+json")
		testenv.WaitFor(t, "the gate of nuget-all at the main installation", 15*time.Second, func() bool {
			return w.api(http.MethodGet, files(ngAll, checked), w.part.token, nil).Status == http.StatusForbidden &&
				w.api(http.MethodGet, files(ngAll, checked), w.full.token, nil).Status == http.StatusOK
		})
		t.Logf("refused after %v", refused(t, b, files(ngAll, checked), part, http.StatusForbidden))
		served(t, files(ngAll, checked), checked, full)
		for i := range 2 { // after the full reader's read through the same Bastion
			got := r.do(t, http.MethodGet, files(ngAll, checked), part)
			if got.Status != http.StatusForbidden || got.Code() != "signature_not_verified" || !strings.Contains(string(got.Body), `"reason":"missing"`) ||
				strings.Contains(string(got.Body), "nuget-remote") {
				t.Fatalf("acme-part's read %d of a package whose signature a member it does not read holds: %d %s; want signature_not_verified, missing, naming no member",
					i+1, got.Status, got.Body)
			}
		}
		served(t, files(ngLocal, checked), checked, part) // the member's own gate is off
	})
}
