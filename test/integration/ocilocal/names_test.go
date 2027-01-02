//go:build integration

package ocilocal

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_UI_283_TheFilesBrowserNamesAManifestByTheTagsItsCallerIsListed: the folder of an image's manifests answers each manifest with its
// tags, and the one of an index with the index's tag and the platform; in a remote repository a tag an examination withholds is in the label of
// the manifest it shares with a delivered tag for who manages the repository, and not for a reader (formats/oci.md R-OCI-007). Integration;
// five manifests of a few bytes, about 1 s with the start of the installation.
func TestR_UI_283_TheFilesBrowserNamesAManifestByTheTagsItsCallerIsListed(t *testing.T) {
	e := newEnv(t)
	labels := func(repo, token string) map[string]string {
		t.Helper()
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+repo+"/children?path=app/_manifests", token, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the manifests of %s: %d %s", repo, a.Status, a.Body)
		}
		out := map[string]string{}
		rows, _ := a.JSON(t)["items"].([]any)
		for _, r := range rows {
			m, _ := r.(map[string]any)
			path, _ := m["path"].(string)
			out[path], _ = m["label"].(string)
		}
		return out
	}

	child := e.manifestOf(repoLocal, "app", `{"arch":"arm64"}`, manifest, nil, "")
	single := e.manifestOf(repoLocal, "app", `{"single":1}`, manifest, nil, "")
	plain := e.manifestOf(repoLocal, "app", `{"untagged":1}`, manifest, nil, "")
	list := e.manifestOf(repoLocal, "app", `{"index":1}`, index, nil, "")
	must(t, e.db.InTx(t.Context(), func(tx meta.Tx) error {
		return e.store.PutManifest(t.Context(), tx, rows.ManifestInput{
			Manifest:   rows.Manifest{RepoID: e.repoID(repoLocal), Name: "app", Digest: list.digest, MediaType: index, Size: 11},
			References: []rows.Reference{{Target: child.digest, Kind: rows.KindManifest, Platform: "linux/arm64"}},
		})
	}))
	e.tag(repoLocal, "app", "1.3.0", `{"single":1}`)
	e.tag(repoLocal, "app", "latest", `{"single":1}`)
	e.tag(repoLocal, "app", "1.4.0", `{"index":1}`)
	for token, who := range map[string]string{e.tokRead: "a reader", e.tokAdmin: "an administrator"} {
		got := labels(repoLocal, token)
		for im, want := range map[image]string{child: "1.4.0, linux/arm64", single: "1.3.0, latest", plain: "", list: "1.4.0"} {
			if l, listed := got[dg(im.digest)]; !listed || l != want {
				t.Errorf("%s reads the manifest %s as %q (listed %v), want %q", who, dg(im.digest), l, listed, want)
			}
		}
	}
	// What a further round reads of a manifest begins behind the first.
	more, err := e.store.ManifestTags(t.Context(), []rows.ManifestName{{Repo: project + "/" + repoLocal, Name: "app", Digest: single.digest}}, 1, 20, 20)
	if err != nil || len(more) != 1 || more[0].Tag != "latest" {
		t.Errorf("the tags after the first: %+v, %v, want latest", more, err)
	}

	shared := e.manifestOf(repoExam, "app", `{"shared":1}`, manifest, nil, "")
	e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, 'app', 'app')`, e.repoID(repoExam))
	e.st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, kind, blob_sha256, background_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at)
		SELECT $1, 'app/_tags/' || t, 'metadata', $2, $2, 'https://registry.example/', now(), now(), now() + interval '1 hour', now()
		  FROM unnest('{1.0.0,2.0.0}'::text[]) t`, e.repoID(repoExam), shared.digest[:])
	e.st.MustPutDeliveryRule(e.r, e.tokAdmin, repoExam, testenv.VersionRule("app", "1.0.0", "allow"))
	e.st.WaitDelivered(t, e.r, e.tokAdmin, repoExam, "app", "1.0.0", true)
	e.st.Exec(`WITH asked AS (INSERT INTO remote_delivery_requests (id, repo_id, name, state, askers) VALUES (gen_random_uuid(), $1, 'app', 'open', 1) RETURNING id)
		INSERT INTO remote_examinations (repo_id, name, version, request_id, files) SELECT $1, 'app', '2.0.0', id, '{}' FROM asked`, e.repoID(repoExam))
	for _, c := range []struct{ who, token, want string }{{"a reader", e.tokRead, "1.0.0"}, {"an administrator", e.tokAdmin, "2.0.0, 1.0.0"}} {
		if got, listed := labels(repoExam, c.token)[dg(shared.digest)]; !listed || got != c.want {
			t.Errorf("%s reads the shared manifest as %q (listed %v), want %q", c.who, got, listed, c.want)
		}
	}
}
