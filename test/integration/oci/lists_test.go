//go:build integration

package oci

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// repository creates a repository of the class and format beside oci-local and returns its ID.
func (e *env) repository(key, class, format string) int64 {
	e.t.Helper()
	e.st.Repository(key, class, format, "{}")
	return e.st.Number(`SELECT id FROM repositories WHERE key = $1`, key)
}

// manifestIn stores the item <name>/_manifests/<digest> of body in the repository and its row, as a push leaves them, once however
// often it is pushed; subject and artifactType may be empty.
func (e *env) manifestIn(repoID int64, name, body string, subject *[32]byte, artifactType string) [32]byte {
	e.t.Helper()
	path := name + "/_manifests/" + dg(body)
	if e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2`, repoID, path) == 0 {
		e.itemIn(repoID, path, body)
	}
	e.put(rows.ManifestInput{Manifest: rows.Manifest{
		RepoID: repoID, Name: name, Digest: sum(body), MediaType: manifestType, ArtifactType: artifactType, Subject: subject, Size: int64(len(body)),
	}})
	return sum(body)
}

// TestTheTagsListPagesAcrossManyTags: 2,500 tag items of an image name come in pages in byte order, and a name the
// repository holds nothing of has no page (R-OCI-015).
//
// Mechanism of R-OCI-015, not a proof of its criteria: it checks hidden-tag handling or an edge case; the criteria are the n=2
// paging and the conformance content-discovery category.
func TestTheTagsListPagesAcrossManyTags(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	other := e.repository("oci-other", "local", "oci")
	// One tag item and its blob; the others are rows of the same shape.
	body := `{"schemaVersion":2}`
	e.item("big/_tags/t0000", body)
	e.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, media_type)
		SELECT repo_id, 'big/_tags/t' || lpad(n::text, 4, '0'), parent_path, kind, blob_sha256, size, media_type
		FROM items, generate_series(1, 2499) AS n WHERE repo_id = $1 AND path = 'big/_tags/t0000'`, e.repoID)
	e.item("small/_tags/b", body)
	e.item("small/_tags/a", body)
	e.item("small/_tags/c", `{"other":1}`)

	var all []string
	after := ""
	pages := 0
	for {
		page, err := e.store.Tags(ctx, e.repoID, "big", after, 1000)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		all = append(all, page.Tags...)
		if page.Next == "" {
			break
		}
		if page.Next != page.Tags[len(page.Tags)-1] {
			t.Fatalf("Next %q is not the last tag of the page", page.Next)
		}
		after = page.Next
	}
	if pages != 3 || len(all) != 2500 || !slices.IsSorted(all) || all[0] != "t0000" || all[2499] != "t2499" {
		t.Fatalf("%d pages, %d tags, sorted %v", pages, len(all), slices.IsSorted(all))
	}

	t.Run("a page of exactly the remaining tags has no next page", func(t *testing.T) {
		for _, c := range []struct {
			after string
			limit int
			tags  string
			next  string
		}{{"", 3, "a,b,c", ""}, {"a", 1, "b", "b"}, {"c", 5, "", ""}} {
			page, err := e.store.Tags(ctx, e.repoID, "small", c.after, c.limit)
			if err != nil || strings.Join(page.Tags, ",") != c.tags || page.Next != c.next {
				t.Fatalf("after %q, %d: %+v %v", c.after, c.limit, page, err)
			}
		}
	})
	t.Run("another repository and another name hold none of these tags", func(t *testing.T) {
		for _, c := range []struct {
			repo int64
			name string
		}{{other, "small"}, {e.repoID, "smal"}, {e.repoID, "small/_tags"}} {
			page, err := e.store.Tags(ctx, c.repo, c.name, "", 10)
			if err != nil || len(page.Tags) != 0 {
				t.Errorf("%v: %v %v", c, page.Tags, err)
			}
		}
	})
	t.Run("the 404 of a name rests on what the repository holds", func(t *testing.T) {
		e := e.at(t)
		e.item("blobsonly/_blobs/"+dg("layer"), "layer")
		for name, want := range map[string]bool{"small": true, "big": true, "blobsonly": true, "nothing": false, "smal": false, "small/x": false} {
			held, err := e.store.Holds(ctx, e.repoID, name)
			if err != nil || held != want {
				t.Errorf("Holds(%q) = %v, %v, want %v", name, held, err, want)
			}
		}
		if held, err := e.store.Holds(ctx, other, "small"); err != nil || held {
			t.Errorf("another repository holds the name: %v %v", held, err)
		}
	})
}

// TestReferrersAreReadFromTheRowsInDigestOrder: the referrers of a subject, filtered by artifact type, paged by the cursor
// digest, without the manifests of another subject, another name or another repository, and without one in the trash can (R-OCI-016).
//
// Mechanism of R-OCI-016, not a proof of its criteria: it checks paging, bounds or hidden rows of the referrers list; the
// criteria are the concurrent signatures with the artifactType filter and the conformance referrers specifications.
func TestReferrersAreReadFromTheRowsInDigestOrder(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	other := e.repository("oci-other", "local", "oci")
	const sig, sbom = "application/vnd.dev.cosign.artifact.sig.v1+json", "application/spdx+json"
	subject := e.manifestIn(e.repoID, "app", `{"subject":"image"}`, nil, "")
	another := e.manifestIn(e.repoID, "app", `{"subject":"other"}`, nil, "")
	var made [][32]byte
	for i, at := range []string{sig, sig, sbom, sig} {
		made = append(made, e.manifestIn(e.repoID, "app", fmt.Sprintf(`{"referrer":%d}`, i), &subject, at))
	}
	e.manifestIn(e.repoID, "app", `{"referrer":"of-other"}`, &another, sig)
	e.manifestIn(e.repoID, "different", `{"referrer":"other-name"}`, &subject, sig)
	e.manifestIn(other, "app", `{"referrer":"other-repo"}`, &subject, sig)

	got, err := e.store.Referrers(ctx, e.repoID, "app", subject, "", nil, 100)
	if err != nil || len(got) != 4 {
		t.Fatalf("%d referrers, want 4 (%v)", len(got), err)
	}
	for i := 1; i < len(got); i++ {
		if bytes.Compare(got[i-1].Digest[:], got[i].Digest[:]) >= 0 {
			t.Fatalf("not in digest order: %v", got)
		}
	}
	for _, m := range got {
		if m.Subject == nil || *m.Subject != subject || m.MediaType != manifestType || m.Name != "app" || m.RepoID != e.repoID {
			t.Errorf("row %+v", m)
		}
	}

	filtered, err := e.store.Referrers(ctx, e.repoID, "app", subject, sig, nil, 100)
	if err != nil || len(filtered) != 3 {
		t.Fatalf("%d signatures, want 3 (%v)", len(filtered), err)
	}
	for _, m := range filtered {
		if m.ArtifactType != sig {
			t.Errorf("artifact type %q", m.ArtifactType)
		}
	}

	t.Run("the cursor continues after a digest", func(t *testing.T) {
		first, err := e.store.Referrers(ctx, e.repoID, "app", subject, "", nil, 2)
		if err != nil || len(first) != 2 {
			t.Fatalf("first page %v %v", first, err)
		}
		next, err := e.store.Referrers(ctx, e.repoID, "app", subject, "", &first[1].Digest, 2)
		if err != nil || len(next) != 2 || next[0].Digest != got[2].Digest || next[1].Digest != got[3].Digest {
			t.Fatalf("pages %v / %v %v", first, next, err)
		}
		rest, err := e.store.Referrers(ctx, e.repoID, "app", subject, "", &got[3].Digest, 2)
		if err != nil || len(rest) != 0 {
			t.Fatalf("after the last: %v %v", rest, err)
		}
	})
	t.Run("a subject nobody refers to has none", func(t *testing.T) {
		none, err := e.store.Referrers(ctx, e.repoID, "app", sum("nothing"), "", nil, 10)
		if err != nil || len(none) != 0 {
			t.Fatalf("%v %v", none, err)
		}
	})
	t.Run("a referrer in the trash can is not listed", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE items SET trashed_at = now() WHERE repo_id = $1 AND path = $2`, e.repoID, fmt.Sprintf("app/_manifests/sha256:%x", made[0]))
		after, err := e.store.Referrers(ctx, e.repoID, "app", subject, "", nil, 100)
		if err != nil || len(after) != 3 {
			t.Fatalf("%d referrers, want 3 (%v)", len(after), err)
		}
		for _, m := range after {
			if m.Digest == made[0] {
				t.Error("the trashed referrer is listed")
			}
		}
	})
}

// Mechanism of R-OCI-017, not a proof of its criteria: it checks the data port page of one repository; the criteria are what the
// caller grants admit and the scoped, paged list.
func TestTheCatalogPageOfARepositoryListsTheNamesWithAManifest(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	other := e.repository("oci-other", "local", "oci")
	for _, name := range []string{"team/zeta", "app", "team/app", "app"} {
		e.manifestIn(e.repoID, name, `{"name":"`+name+fmt.Sprint(len(name))+`"}`, nil, "")
	}
	e.manifestIn(e.repoID, "app", `{"second":"app"}`, nil, "")
	e.manifestIn(other, "elsewhere", `{"n":"x"}`, nil, "")
	e.item("tagless/_blobs/"+dg("l"), "l")

	all, err := e.store.CatalogNames(ctx, e.repoID, "", 10)
	if err != nil || strings.Join(all, ",") != "app,team/app,team/zeta" {
		t.Fatalf("%v %v", all, err)
	}
	page, err := e.store.CatalogNames(ctx, e.repoID, "app", 1)
	if err != nil || strings.Join(page, ",") != "team/app" {
		t.Fatalf("%v %v", page, err)
	}
	if none, err := e.store.CatalogNames(ctx, e.repoID, "team/zeta", 5); err != nil || len(none) != 0 {
		t.Fatalf("%v %v", none, err)
	}
	// A name leaves the catalog with its last manifest that is not in the trash can, and a page goes on behind it.
	e.st.Exec(`UPDATE items SET trashed_at = now() WHERE repo_id = $1 AND (path LIKE 'team/app/%' OR path = $2)`, e.repoID, "app/_manifests/"+dg(`{"second":"app"}`))
	if all, err := e.store.CatalogNames(ctx, e.repoID, "", 10); err != nil || strings.Join(all, ",") != "app,team/zeta" {
		t.Errorf("with the image team/app in the trash can: %v %v", all, err)
	}
	if page, err := e.store.CatalogNames(ctx, e.repoID, "app", 1); err != nil || strings.Join(page, ",") != "team/zeta" {
		t.Errorf("the page behind app: %v %v", page, err)
	}
}
