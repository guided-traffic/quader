//go:build integration

package oci

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_CUR_015_WhatNoDeliveredTagHolds: of a remote's image, the manifests and blobs no delivered tag holds (remote-curation.md
// Q-CUR-108150): a waiting index, its platform, the platform's layer, the referrer of the platform with its layer, the attachment tag of the
// index and what it names, a manifest fetched by its digest alone and a layer without a manifest; not what a delivered tag holds, through an
// index, a shared layer or as an attachment, also of a tag the upstream no longer offers, and nothing of another image. It is the same
// once the waiting tag names another manifest or its entry is gone. An undelivered tag whose manifest names the shown one as its subject
// holds it alone. Integration, rows without a replica; under 1 s, bytes.
func TestR_CUR_015_WhatNoDeliveredTagHolds(t *testing.T) {
	e := newEnv(t)
	e.st.Repository("oci-far", "remote", "oci", `{"remote":{"url":"https://registry.example.com"}}`)
	remote := e.st.Number(`SELECT id FROM repositories WHERE key = 'oci-far'`)
	const image, index = "application/vnd.oci.image.manifest.v1+json", "application/vnd.oci.image.index.v1+json"
	stored := map[string]bool{}
	store := func(path, seed string) {
		if !stored[path] {
			stored[path] = true
			e.itemIn(remote, path, seed)
		}
	}
	// put stores a manifest and the blobs it names.
	put := func(name, mediaType, seed, subject string, blobs, children []string) {
		m := rows.Manifest{RepoID: remote, Name: name, Digest: sum(seed), MediaType: mediaType, Size: 1, Image: subject == "" && mediaType == image}
		if subject != "" {
			s := sum(subject)
			m.Subject = &s
		}
		var refs []rows.Reference
		for _, b := range blobs {
			store(name+"/_blobs/"+dg(b), b)
			refs = append(refs, rows.Reference{Target: sum(b), Kind: rows.KindBlob})
		}
		for _, c := range children {
			refs = append(refs, rows.Reference{Target: sum(c), Kind: rows.KindManifest})
		}
		store(name+"/_manifests/"+dg(seed), seed)
		e.put(rows.ManifestInput{Manifest: m, References: refs})
	}
	tag := func(name, tag, seed string) {
		e.st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at)
			VALUES ($1, $2, '', 'metadata', $3, 'https://registry.example.com/', now(), now(), now(), now())`, remote, name+"/_tags/"+tag, sumBytes(seed))
	}
	for _, name := range []string{"app", "other"} {
		put(name, image, "shown", "", []string{"base", "shown-layer"}, nil)
		put(name, image, "platform", "", []string{"base", "own-layer"}, nil)
		put(name, index, "waiting", "", nil, []string{"platform"})
		put(name, image, "listed", "", []string{"base", "listed-layer"}, nil)
		put(name, index, "multi", "", nil, []string{"listed"})
		put(name, image, "gone", "", []string{"gone-layer"}, nil)
		tag(name, "1.0", "shown")
		tag(name, "2.0", "multi")
		tag(name, "0.9", "gone")
		tag(name, "rc", "waiting")
	}
	e.st.Exec(`UPDATE remote_cache_entries SET upstream_gone_at = now() WHERE repo_id = $1 AND path = 'app/_tags/0.9'`, remote)
	put("app", image, "shown-signature", "shown", []string{"empty", "shown-bundle"}, nil)
	put("app", image, "own-signature", "platform", []string{"empty", "own-bundle"}, nil)
	put("app", image, "cosign", "", []string{"cosign-layer"}, nil)
	cosign := "sha256-" + dg("waiting")[len("sha256:"):] + ".sig"
	tag("app", cosign, "cosign")
	put("app", image, "by-digest", "", []string{"by-digest-layer"}, nil)
	store("app/_blobs/"+dg("orphan"), "orphan")
	put("app", image, "derived", "shown", []string{"derived-layer"}, nil)
	tag("app", "derived", "derived")
	// The next two images of the waiting tag; of the second the layers are not stored yet.
	put("app", image, "second", "", nil, nil)
	put("app", image, "third", "", []string{"base", "third-layer"}, nil)

	read := func(withheld ...string) []string {
		t.Helper()
		var got map[string][]string
		if err := e.db.InTx(t.Context(), func(tx meta.Tx) (err error) {
			got, err = e.store.WithheldContent(t.Context(), tx, remote, []string{"app"}, func(_, tag string) bool { return slices.Contains(withheld, tag) })
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if len(got) > 1 || len(got) == 1 && got["app"] == nil {
			t.Errorf("names beside the one asked for: %v", got)
		}
		return got["app"]
	}
	paths := func(manifests, blobs []string, tags ...string) []string {
		var out []string
		for _, m := range manifests {
			out = append(out, "app/_manifests/"+dg(m))
		}
		for _, b := range blobs {
			out = append(out, "app/_blobs/"+dg(b))
		}
		for _, name := range tags {
			out = append(out, "app/_tags/"+name)
		}
		slices.Sort(out)
		return out
	}
	// What no tag holds, and with it the graph of the waiting index.
	untagged, lost := []string{"by-digest", "second", "third"}, []string{"by-digest-layer", "orphan", "third-layer"}
	waiting := slices.Concat(untagged, []string{"waiting", "platform", "own-signature", "cosign"})
	layers := slices.Concat(lost, []string{"own-layer", "own-bundle", "cosign-layer"})
	point := func(seed string) func() {
		return func() {
			e.st.Exec(`UPDATE remote_cache_entries SET blob_sha256 = $2 WHERE repo_id = $1 AND path = 'app/_tags/rc'`, remote, sumBytes(seed))
		}
	}
	for _, c := range []struct {
		name     string
		before   func()
		withheld []string
		want     []string
	}{
		{"an image that names the shown one", nil, []string{"derived"}, paths(append(untagged, "derived"), append(lost, "derived-layer"))},
		{"an index", nil, []string{"rc"}, paths(waiting, layers, cosign)},
		{"a tag that names its second image", point("second"), []string{"rc"}, paths(waiting, layers, cosign)},
		{"a tag that names its third image", point("third"), []string{"rc"}, paths(waiting, layers, cosign)},
		{"a tag whose entry is gone", func() {
			e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND path = 'app/_tags/rc'`, remote)
		}, nil, paths(waiting, layers, cosign)},
	} {
		if c.before != nil {
			c.before()
		}
		if got := read(c.withheld...); !slices.Equal(got, c.want) {
			t.Errorf("%s: withheld\n%v\nwant\n%v", c.name, got, c.want)
		}
	}
}
