//go:build integration

package ociremote

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// TestR_OCI_059_ARemoteCopiesWhatItCachedAndRefusesWhatNoClientPulled: a remote copies only what its cache holds (R-OCI-059, R-STOR-119).
// library/nginx:1 is an index of two platforms of which a client pulled one: its copy refuses the version with oci_not_cached, naming the
// platform no client pulled (Q-OCI-336), stores nothing and wakes nothing. acme/a:1.0, pulled whole, is promoted into
// a local repository as release/a:1.0.0: a pull through the target answers the remote's digest, and the copy woke vuln-grade, which keeps
// the grade the lists sort by (R-UI-094). The copies run on a second replica, whose waker has not woken the job within its delay. In
// process, two replicas, the stub's images of a few KiB each; about 2 s past the stack.
func TestR_OCI_059_ARemoteCopiesWhatItCachedAndRefusesWhatNoClientPulled(t *testing.T) {
	e := newEnv(t, options{})
	const target = "oci-release"
	e.st.Repository(target, "local", "oci", "{}")
	rs := e.start(2)
	pulled, copier := rs[0], rs[1]

	// One platform of nginx:1, as a client of that platform pulls it, and the whole of acme/a:1.0.
	idx := e.get(pulled, rAnon, "library/nginx/manifests/1")
	var index struct{ Manifests []struct{ Digest string } }
	if idx.Status != http.StatusOK || json.Unmarshal(idx.Body, &index) != nil || len(index.Manifests) != 2 {
		t.Fatalf("library/nginx:1 through the remote: %d %s", idx.Status, idx.Body)
	}
	e.pull(pulled, rAnon, "library/nginx", index.Manifests[0].Digest)
	tag := e.get(pulled, rAnon, "acme/a/manifests/1.0")
	if tag.Status != http.StatusOK {
		t.Fatalf("acme/a:1.0 through the remote: %d %s", tag.Status, tag.Body)
	}
	digest := tag.Header.Get("Docker-Content-Digest")
	e.pull(pulled, rAnon, "acme/a", digest)

	// The pulls woke vuln-grade on their replica; that job is removed, so a job queued from here on is a copy's.
	eventually(t, 10*time.Second, "the pulls to wake vuln-grade", func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-grade'`) > 0
	})
	e.st.Exec(`DELETE FROM job WHERE kind = 'vuln-grade'`)
	grades := func() int64 {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-grade' AND state = 'queued'`)
	}
	stored := func() int64 { return e.itemCount(target, "") }

	copyOf := func(name, version string, body map[string]any) (int, copyResult) {
		t.Helper()
		body["target"] = "it/" + target
		a := e.st.Do(copier, http.MethodPost, "/api/v1/projects/it/repositories/"+rAnon+"/packages/"+name+"/versions/"+version+"/copy", e.admin, body)
		var res copyResult
		if a.Status == http.StatusOK && json.Unmarshal(a.Body, &res) != nil {
			t.Fatalf("the copy of %s:%s: %s", name, version, a.Body)
		}
		if a.Status != http.StatusOK {
			t.Logf("the copy of %s:%s: %d %s", name, version, a.Status, a.Body)
		}
		return a.Status, res
	}

	// The platform no client pulled refuses the version: its manifest with oci_not_cached, and every other item of the unit with the
	// first refusal's code (Q-OCI-336).
	status, res := copyOf("library%2Fnginx", "1", map[string]any{})
	unpulled, others := 0, 0
	for _, m := range res.Messages {
		switch {
		case m.Code != "oci_not_cached":
			t.Errorf("the half-pulled index's message %+v, want oci_not_cached", m)
		case m.Path == "library/nginx/_manifests/"+index.Manifests[1].Digest:
			unpulled++
		default:
			others++
		}
	}
	if status != http.StatusOK || res.Files != 0 || unpulled != 1 || others == 0 || len(res.Versions) != 1 ||
		res.Versions[0].Outcome != "refused" || res.Versions[0].Code != "oci_not_cached" {
		t.Errorf("the copy of a half-pulled index: %d, %d files, versions %+v, messages %+v; want the version refused with oci_not_cached, "+
			"naming the unpulled platform", status, res.Files, res.Versions, res.Messages)
	}
	if n := stored(); n != 0 {
		t.Errorf("the refused copy stored %d items in the target", n)
	}
	if n := grades(); n != 0 {
		t.Errorf("the refused copy woke vuln-grade: %d jobs", n)
	}

	// The image pulled whole, promoted under another name and tag: the manifest, its config and its two layers, and the tag.
	status, res = copyOf("acme%2Fa", "1.0", map[string]any{"package": "release/a", "version": "1.0.0"})
	if status != http.StatusOK || res.Files == 0 || len(res.Messages) != 0 || len(res.Versions) != 1 || res.Versions[0].Outcome != "done" {
		t.Fatalf("the promotion of acme/a:1.0: %d, %d files, versions %+v, messages %+v", status, res.Files, res.Versions, res.Messages)
	}
	got := e.doAs(copier, e.admin, "pull", http.MethodGet, target, "release/a/manifests/1.0.0")
	if got.Status != http.StatusOK || got.Header.Get("Docker-Content-Digest") != digest {
		t.Errorf("release/a:1.0.0 through the target: %d %s, want %s", got.Status, got.Header.Get("Docker-Content-Digest"), digest)
	}
	if n := grades(); n != 1 {
		t.Errorf("%d queued vuln-grade jobs after the promotion, want the copy's wake-up", n)
	}
	e.st.CopiedOut(copier, e.admin, "oci", rAnon, "acme/a", "1.0")
}

// copyResult is the answer of a copy (R-STOR-019).
type copyResult struct {
	Files    int
	Messages []struct{ Level, Path, Code string }
	Versions []struct{ Outcome, Code string }
}
