//go:build integration

package files

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
)

// TestR_OCI_059_ASignedIndexIsPromotedWithItsSignatures: app:1.0 is an index of two platforms, each an image of a config and a layer of
// its own, signed by a referrer and by cosign's .sig tag. The version route copies it from oci-local into oci-release as app:1.0
// (R-OCI-059, R-STOR-119): a pull through the target answers the same digest, the target lists the referrer and the .sig tag, the copy
// makes no request of the object store, and a dry run of a caller without deploy on the target lists forbidden for every item and changes
// nothing. A platform whose build cache's config the source has not read yet still waits in the target, and its job is queued there
// (R-OCI-053). In process, one replica, eleven items of a few hundred bytes, about 2 s past the stack.
func TestR_OCI_059_ASignedIndexIsPromotedWithItsSignatures(t *testing.T) {
	f := newOCIFixture(t)
	f.r.createRepository("oci-release", map[string]any{"format": "oci"})
	f.e.grant(f.r, "oci-release", []string{"oci-release"}, authz.PatternLists{}, map[string][]string{
		"user:writer": {"read", "deploy"}, "user:reader": {"read"},
	})
	waitFor(t, "the policies of oci-release", 10*time.Second, func() bool {
		return f.r.get("reader", "/files/it/oci-release/").status == http.StatusOK
	})

	cfg := f.blob("app", []byte("{}"))
	var kids []string
	for _, seed := range []string{"amd64 layer", "arm64 layer"} {
		m := ociManifest(cfg, f.blob("app", []byte(seed)))
		wantOCI(t, f.push("writer", "app", shaOf(m), m, ociCT), http.StatusCreated, "")
		kids = append(kids, shaOf(m))
	}
	idx := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"manifests":[`+
		`{"mediaType":%q,"digest":%q,"size":%d,"platform":{"os":"linux","architecture":"amd64"}},`+
		`{"mediaType":%q,"digest":%q,"size":%d,"platform":{"os":"linux","architecture":"arm64"}}]}`,
		ociIndexCT, ociCT, kids[0], sizeOf(kids[0]), ociCT, kids[1], sizeOf(kids[1])))
	wantOCI(t, f.push("writer", "app", "1.0", idx, ociIndexCT), http.StatusCreated, "")
	index := shaOf(idx)
	payload := f.blob("app", []byte(`{"critical":{"type":"cosign container image signature"}}`))
	referrer := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"artifactType":"application/vnd.dev.cosign.artifact.sig.v1+json",`+
		`"config":{"mediaType":"application/vnd.oci.empty.v1+json","digest":%q,"size":%d},`+
		`"layers":[{"mediaType":"application/vnd.dev.cosign.simplesigning.v1+json","digest":%q,"size":%d}],`+
		`"subject":{"mediaType":%q,"digest":%q,"size":%d}}`,
		ociCT, cfg, sizeOf(cfg), payload, sizeOf(payload), ociIndexCT, index, len(idx)))
	wantOCI(t, f.push("writer", "app", shaOf(referrer), referrer, ociCT), http.StatusCreated, "")
	sigTag := "sha256-" + strings.TrimPrefix(index, "sha256:") + ".sig"
	wantOCI(t, f.push("writer", "app", sigTag, ociManifest(cfg, payload), ociCT), http.StatusCreated, "")

	// The two signatures as the signature detector records them (R-SIG-004): one per carrier manifest, attached to the referrer's item
	// and to the .sig tag's item under the name app; no detector runs here.
	for _, a := range []struct{ carrier, location, source string }{
		{shaOf(referrer), "app/_manifests/" + shaOf(referrer), "referrer"},
		{shaOf(ociManifest(cfg, payload)), "app/_tags/" + sigTag, "cosign_tag"},
	} {
		f.e.exec(`WITH o AS (INSERT INTO signature_objects (sha256, scheme, item_blob, size) VALUES (decode($1, 'hex'), 'cosign-legacy', decode($1, 'hex'), 100)
		                     ON CONFLICT (sha256) DO UPDATE SET size = 100 RETURNING sha256),
		          s AS (INSERT INTO signatures (object_sha256, subject_sha256, role, state) SELECT sha256, decode($2, 'hex'), 'publisher', 'valid' FROM o RETURNING id),
		          t AS (INSERT INTO signature_trust (signature_id, state, anchor_epoch) SELECT id, 'untrusted', 1 FROM s)
		     INSERT INTO signature_attachments (repo_id, signature_id, location, item_id, source, name)
		     SELECT i.repo_id, s.id, i.path, i.id, $4, 'app' FROM s, items i JOIN repositories r ON r.id = i.repo_id
		      WHERE r.key = 'oci-local' AND i.path = $3 AND i.trashed_at IS NULL`,
			strings.TrimPrefix(a.carrier, "sha256:"), strings.TrimPrefix(index, "sha256:"), a.location, a.source)
	}

	copyRoute := "/api/v1/projects/it/repositories/oci-local/packages/app/versions/1.0/copy"
	release := "SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'oci-release' AND i.trashed_at IS NULL"

	// A dry run of a caller who may read the target and not deploy to it: forbidden for every item, nothing stored.
	res := f.r.postJSON("reader", copyRoute, map[string]any{"target": "it/oci-release", "dryRun": true})
	dry := copyAnswer(t, res)
	if len(dry.Messages) != 11 || dry.Files != 0 {
		t.Fatalf("the dry run without deploy: %d %s", res.status, res.body)
	}
	for _, m := range dry.Messages {
		if m.Code != "forbidden" {
			t.Errorf("the dry run lists %s for %s, want forbidden", m.Code, m.Path)
		}
	}
	if n := f.count(release); n != 0 {
		t.Fatalf("the dry run stored %d items", n)
	}

	// As a remote records a manifest before its config; a push never leaves one unread.
	f.e.exec(`UPDATE oci_manifests SET image = true, cache_config_unread = decode($1, 'hex') WHERE digest = decode($2, 'hex')`,
		strings.TrimPrefix(cfg, "sha256:"), strings.TrimPrefix(kids[0], "sha256:"))

	// The mark of a receipt Quader wrote stays with the row: what an endpoint with exposure rules serves of it is decided by it (R-SIG-054).
	f.e.exec(`UPDATE oci_manifests SET receipt = true WHERE digest = decode($1, 'hex')`, strings.TrimPrefix(shaOf(referrer), "sha256:"))

	gets, puts := f.r.obj.gets.Load(), f.r.obj.puts.Load()
	res = f.r.postJSON("writer", copyRoute, map[string]any{"target": "it/oci-release"})
	if got := copyAnswer(t, res); got.Files != 11 || len(got.Messages) != 0 {
		t.Fatalf("the copy: %d %s", res.status, res.body)
	}
	if f.r.obj.gets.Load() != gets || f.r.obj.puts.Load() != puts {
		t.Errorf("the copy made object-store requests: %d gets, %d puts", f.r.obj.gets.Load()-gets, f.r.obj.puts.Load()-puts)
	}

	pull := f.r.get("writer", "/api/oci/it/oci-release/app/manifests/1.0", "Accept", ociIndexCT)
	if pull.status != http.StatusOK || pull.header.Get("Docker-Content-Digest") != index {
		t.Fatalf("the pull through the target: %d %s, want %s", pull.status, pull.header.Get("Docker-Content-Digest"), index)
	}
	for _, kid := range kids {
		if got := f.r.get("writer", "/api/oci/it/oci-release/app/manifests/"+kid, "Accept", ociCT); got.status != http.StatusOK {
			t.Errorf("the platform %s through the target: %d", kid, got.status)
		}
	}
	refs := f.r.get("writer", "/api/oci/it/oci-release/app/referrers/"+index)
	if refs.status != http.StatusOK || !strings.Contains(refs.text(), shaOf(referrer)) {
		t.Errorf("the target's referrers of the index: %d %s", refs.status, refs.body)
	}
	tags := f.r.get("writer", "/api/oci/it/oci-release/app/tags/list")
	if tags.status != http.StatusOK || !strings.Contains(tags.text(), `"1.0"`) || !strings.Contains(tags.text(), sigTag) {
		t.Errorf("the target's tags: %d %s", tags.status, tags.body)
	}
	attached := func(repo string) int64 {
		return f.count("SELECT count(*) FROM signature_attachments a JOIN repositories r ON r.id = a.repo_id WHERE r.key = $1", repo)
	}
	if src, dst := attached("oci-local"), attached("oci-release"); src != 2 || dst != 2 {
		t.Errorf("signature attachments: %d in the source, %d in the target, want the referrer's and the .sig tag's in each", src, dst)
	}
	// The checked signatures now reach the target's project: their installation rows go, and the trust step is woken to compute them
	// again with the projects that reach them (R-SIG-008).
	if n := f.count(`SELECT count(*) FROM signature_trust`); n != 0 {
		t.Errorf("%d trust rows of the installation stayed", n)
	}
	if n := f.count(`SELECT count(*) FROM job WHERE kind = 'signature-trust' AND state = 'queued'`); n != 1 {
		t.Errorf("%d queued signature-trust jobs, want the copy's wake-up", n)
	}
	if n := f.count(`SELECT count(*) FROM signature_attachments a JOIN repositories r ON r.id = a.repo_id JOIN items i ON i.id = a.item_id
		WHERE r.key = 'oci-release' AND i.repo_id = r.id AND i.path = a.location AND a.name = 'app' AND i.trashed_at IS NULL`); n != 2 {
		t.Errorf("%d of the target's attachments name its own carrier item", n)
	}
	if n := f.count("SELECT count(*) FROM oci_manifests m JOIN repositories r ON r.id = m.repo_id WHERE r.key = 'oci-release'"); n != 5 {
		t.Errorf("the target records %d manifest rows, want the index, two platforms and two signatures", n)
	}
	if n := f.count("SELECT count(*) FROM oci_manifests m JOIN repositories r ON r.id = m.repo_id WHERE r.key = 'oci-release' AND m.receipt"); n != 1 {
		t.Errorf("%d of the target's manifests are marked as Quader's receipt, want the one marked in the source", n)
	}
	if n := f.count(`SELECT count(*) FROM oci_manifests m JOIN repositories r ON r.id = m.repo_id
		JOIN job j ON j.kind = 'oci-describe' AND j.state = 'queued' AND (j.args->>'repoId')::bigint = m.repo_id AND j.args->>'manifest' = encode(m.digest, 'hex')
		WHERE r.key = 'oci-release' AND m.image AND m.cache_config_unread = decode($1, 'hex')`, strings.TrimPrefix(cfg, "sha256:")); n != 1 {
		t.Errorf("%d copied manifests wait for their config with a queued job in the target, want the one that waited in the source", n)
	}
}

// copyAnswered is the answer of a copy (R-STOR-019).
type copyAnswered struct {
	Files    int
	Messages []struct{ Level, Path, Code string }
}

// copyAnswer reads the answer of a copy, which must be 200.
func copyAnswer(t *testing.T, res response) (out copyAnswered) {
	t.Helper()
	if res.status != http.StatusOK {
		t.Fatalf("the copy: %d %s", res.status, res.body)
	}
	if err := json.Unmarshal(res.body, &out); err != nil {
		t.Fatalf("%s: %v", res.body, err)
	}
	return out
}
