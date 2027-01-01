//go:build integration

package oci

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// TestR_SIG_026_ARowTellsWhetherItsSignaturesWereAskedFor: the read before a manifest is served says of a remote's top-level manifest that no
// fetch of its signatures was ever queued: of an image, also one that names a subject, and of an index; not of an attachment, of one that
// waits for its layers, of an artifact attached to an image, of what a stored index lists, of one with a fetch, whatever its state, and of
// nothing a local repository holds. Integration, rows without a replica; under 1 s, bytes.
func TestR_SIG_026_ARowTellsWhetherItsSignaturesWereAskedFor(t *testing.T) {
	e := newEnv(t)
	e.st.Repository("oci-far", "remote", "oci", `{"remote":{"url":"https://registry.example.com"}}`)
	remote := e.st.Number(`SELECT id FROM repositories WHERE key = 'oci-far'`)
	const image, index = "application/vnd.oci.image.manifest.v1+json", "application/vnd.oci.image.index.v1+json"
	subject := sum("subject")
	e.put(rows.ManifestInput{Manifest: rows.Manifest{RepoID: remote, Name: "app", Digest: sum("child"), MediaType: image, Size: 1, Image: true}})
	e.put(rows.ManifestInput{Manifest: rows.Manifest{RepoID: e.repoID, Name: "app", Digest: sum("child"), MediaType: image, Size: 1, Image: true}})
	for _, c := range []struct {
		name string
		m    rows.Manifest
		refs []rows.Reference
		want bool
	}{
		{"image", rows.Manifest{MediaType: image, Image: true}, nil, true},
		{"image-with-a-subject", rows.Manifest{MediaType: image, Image: true, Subject: &subject}, nil, true},
		{"index", rows.Manifest{MediaType: index, Subject: &subject}, []rows.Reference{{Target: sum("child"), Kind: rows.KindManifest}}, true},
		{"attachment", rows.Manifest{MediaType: image, Attachment: true}, nil, false},
		{"waiting", rows.Manifest{MediaType: image, Image: true, LayersUnread: true}, nil, false},
		{"report", rows.Manifest{MediaType: image, ArtifactType: "application/vnd.example.report", Subject: &subject}, nil, false},
		{"fetched", rows.Manifest{MediaType: image, Image: true}, nil, false},
	} {
		c.m.Name, c.m.Digest, c.m.Size = "app", sum(c.name), 1
		for _, repo := range []int64{e.repoID, remote} {
			c.m.RepoID = repo
			e.put(rows.ManifestInput{Manifest: c.m, References: c.refs})
		}
		if c.name == "fetched" {
			e.st.Exec(`INSERT INTO signature_fetches (repo_id, target, format) VALUES ($1, $2, 'oci')`, remote, "app@"+dg(c.name))
		}
		for repo, want := range map[int64]bool{remote: c.want, e.repoID: false} {
			if got := e.unasked(repo, c.name); got != want {
				t.Errorf("%s in the repository %d: never asked for %v, want %v", c.name, repo, got, want)
			}
		}
	}
	if e.unasked(remote, "child") {
		t.Error("a manifest a stored index lists is told as never asked for")
	}
}

func (e *env) unasked(repoID int64, name string) bool {
	e.t.Helper()
	f, err := e.store.ServeFacts(e.t.Context(), nil, repoID, "app", sum(name), nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return f.SignaturesUnasked
}
