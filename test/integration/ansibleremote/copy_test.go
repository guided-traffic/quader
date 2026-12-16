//go:build integration

package ansibleremote

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/ansiblestub"
)

// signedBy returns the stub's SignatureOf that lists a detached signature made with a key of the test (Ed25519, milliseconds) for every
// signed version, the same on every request, and that key's fingerprint in lower-case hexadecimal. The signature signs the version's name: a copy reads no byte and
// checks nothing, so what it signs is not the point.
func signedBy(t *testing.T) (func(name, version string) string, string) {
	t.Helper()
	secret, _, fp, err := openpgp.Generate("Galaxy signing service", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	made := map[string]string{}
	return func(name, version string) string {
		mu.Lock()
		defer mu.Unlock()
		if sig, ok := made[name+" "+version]; ok {
			return sig
		}
		sig, err := openpgp.DetachSign([]byte(name+" "+version), []*openpgp.Key{key}, time.Now().Add(-time.Minute))
		if err != nil {
			t.Error(err)
		}
		made[name+" "+version] = string(sig)
		return string(sig)
	}, strings.ToLower(strings.ReplaceAll(fp, " ", ""))
}

// TestR_ANS_012_AVersionCopiedFromARemoteTakesItsUpstreamsSignaturesAlong: acme.signed 1.0.0, whose upstream's version document lists a
// signature of the signing service, is cached through a remote and copied into a local repository through the version route
// (Q-ANS-160). The target's version document lists the signature with its key's fingerprint, and the signature store attaches it at the
// target's archive with the source upload, so a signature gate on the target sees it; the version page says the remote fetched it and
// the target took it by a copy (Q-STOR-797). The target holds the documentation it generated from the archive when the copy answers
// (Q-ANS-166). In process, one replica, one archive of a few hundred bytes and one signature; 5.5 s as the area's first test, its
// one-time start included.
func TestR_ANS_012_AVersionCopiedFromARemoteTakesItsUpstreamsSignaturesAlong(t *testing.T) {
	sign, fp := signedBy(t)
	e := newEnv(t, options{stub: ansiblestub.Config{SignatureOf: sign}})
	const target = "ans-release"
	e.st.Repository(target, "local", "ansible", "{}")
	r := e.start(1)[0]
	remote := e.fresh()

	if a := e.get(r, remote, "v3/artifacts/collections/acme-signed-1.0.0.tar.gz"); a.Status != http.StatusOK {
		t.Fatalf("the archive through the remote: %d %s", a.Status, a.Body)
	}
	route := "/api/v1/projects/" + project + "/repositories/" + remote + "/packages/acme.signed/versions/1.0.0/copy"
	a := e.st.Do(r, http.MethodPost, route, e.admin, map[string]any{"target": project + "/" + target})
	var res struct {
		Files    int
		Messages []struct{ Code, Path string }
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &res) != nil || res.Files != 1 || len(res.Messages) != 0 {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}

	// The remote's documentation is its upstream's, so the target generates its own from the archive; the copy's request did so once
	// the copy committed, and the queued reindex waits behind it (Q-ANS-157, Q-ANS-166).
	if n := e.st.Number(`SELECT count(*) FROM ansible_version_docs WHERE repo_id = $1 AND name = 'acme.signed' AND version = '1.0.0'
		AND source = 'generated'`, e.repoID(target)); n != 1 {
		t.Errorf("%d generated documentation rows of the copy in the target as the copy answered, want 1", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'ansible-reindex' AND target_key = $1::bigint::text AND finished_at IS NULL`,
		e.repoID(target)); n != 1 {
		t.Errorf("%d reindexes of the target waiting behind the request's, want 1", n)
	}

	// How the version came to be in each repository (Q-STOR-797, Q-UI-2140): the remote fetched it, the target took it by a copy.
	pv := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+view.ID("ansible", "acme.signed")+"/versions/1.0.0", e.admin, nil)
	var detail struct {
		ArrivedBy    string `json:"arrivedBy"`
		Repositories []struct{ Key, ArrivedBy string }
	}
	if pv.Status != http.StatusOK || json.Unmarshal(pv.Body, &detail) != nil {
		t.Fatalf("the version: %d %s", pv.Status, pv.Body)
	}
	arrived := map[string]string{}
	for _, h := range detail.Repositories {
		arrived[h.Key] = h.ArrivedBy
	}
	if arrived[project+"/"+remote] != "fetch" || arrived[project+"/"+target] != "copy" || detail.ArrivedBy != "fetch" {
		t.Errorf("arrived by %v, the version by %q; want the remote's fetch and the target's copy", arrived, detail.ArrivedBy)
	}

	doc := e.get(r, target, "v3/collections/acme/signed/versions/1.0.0/")
	var vd struct {
		Signatures []struct {
			Signature   string `json:"signature"`
			Fingerprint string `json:"pubkey_fingerprint"`
		} `json:"signatures"`
	}
	if doc.Status != http.StatusOK || json.Unmarshal(doc.Body, &vd) != nil {
		t.Fatalf("the target's version document: %d %s", doc.Status, doc.Body)
	}
	if len(vd.Signatures) != 1 || vd.Signatures[0].Fingerprint != fp || vd.Signatures[0].Signature != sign("acme.signed", "1.0.0") {
		t.Errorf("the target's signatures[] = %+v, want the upstream's signature of %s", vd.Signatures, fp)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_attachments a JOIN items i ON i.id = a.item_id
		WHERE a.repo_id = $1 AND a.source = 'upload' AND i.path = 'collections/acme/signed/acme-signed-1.0.0.tar.gz'
		  AND a.location = i.path || '#/signatures/' || $2::text`, e.repoID(target), fp); n != 1 {
		t.Errorf("%d upload attachments of the signature at the target's archive, want 1", n)
	}
	// The attachment is the signature the remote's document named: one signature row, checked once, reached from both repositories.
	if n := e.st.Number(`SELECT count(DISTINCT a.signature_id) FROM signature_attachments a WHERE a.repo_id IN ($1, $2)`,
		e.repoID(target), e.repoID(remote)); n != 1 {
		t.Errorf("the remote and the target attach %d signatures, want the one the upstream named", n)
	}
}
