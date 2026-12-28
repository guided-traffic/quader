//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_OCI_031_ACommitTagIsTheLatestOnlyOfAnImageThatHasNothingElse: an image tagged main, edge and latest, then by five builds named by
// their commit alone, newer than every named tag (formats/oci.md Q-OCI-357). The order of the versions picks the newest tag no order ranks,
// a commit tag; the format's statement OCINamedLatest names latest, edge and main in its place, newest first, for any commit tag asked,
// and nothing for a named tag; the package list's own latest (the filter deprecated, the sort grade) reads latest. An image of commit tags
// alone keeps its newest commit tag. Each tag of internal/formats/oci/testdata/commit-tags.json, pushed after main, is a commit tag to
// both statements where commitTag says so. A build cache is the list's latest only of an image that is nothing else (R-OCI-053). Integration in process against the stack's PostgreSQL, rows of bytes, no image pushed;
// milliseconds after the database's clone.
func TestR_OCI_031_ACommitTagIsTheLatestOnlyOfAnImageThatHasNothingElse(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	f := newM2Fixture(t, admin)
	ctx := context.Background()
	qs := q.New(admin)
	repo := f.repo("oci-commit-tags", "oci", "local")

	// tags writes an image's tags as a push does, the first the oldest, a second apart: a version row each, its key and pre-release flag by
	// the format's rule as the database states it (00123, 00126), and the manifest it names. It returns the ids by tag.
	tags := func(repo int64, name string, tags ...string) map[string]int64 {
		t.Helper()
		pkg := scalar[int64](t, admin, "INSERT INTO quader.packages (repo_id, name, display_name) VALUES ($1, $2, $2) RETURNING id", repo, name)
		ids := map[string]int64{}
		for i, tag := range tags {
			digest := f.blob()
			mustExec(t, admin, `INSERT INTO quader.oci_manifests (repo_id, name, digest, media_type, size)
				VALUES ($1, $2, $3, 'application/vnd.oci.image.manifest.v1+json', 500)`, repo, name, digest)
			ids[tag] = scalar[int64](t, admin, `INSERT INTO quader.package_versions
				(package_id, version, display_version, sort_key, prerelease, document_sha256, created_at)
				VALUES ($1, $2, $2, quader.oci_tag_sort_key($2), quader.oci_tag_prerelease($2), $3, now() - make_interval(secs => $4))
				RETURNING id`, pkg, tag, digest, len(tags)-i)
		}
		return ids
	}
	commits := []string{
		"076e1794aa2de8bde4445d532c7910cebb94ab6a", "c2c3a1d", "5d866c373cfc983c2ec4455f36bc6388f64e9aaa",
		"5a337316c145c553847662d19cbb92f94d336a6b", "645ebf09fc555762a0494baa30edc08c38435368",
	}
	cosign := tags(repo, "signing/cosign", append([]string{"main", "edge", "latest"}, commits...)...)
	nightly := tags(repo, "signing/nightly", "84c94b6361848bfac9e083483b66f41e55c3d613", "c85db3a32445a742f7d3632e911e6152e6797c4e")
	newest, newestNightly := cosign[commits[4]], nightly["c85db3a32445a742f7d3632e911e6152e6797c4e"]

	t.Run("the format names the newest named tags in place of a commit tag", func(t *testing.T) {
		rows, err := qs.OCINamedLatest(ctx, q.OCINamedLatestParams{
			VersionIds: []int64{newest, cosign[commits[1]], cosign["latest"], newestNightly}, CacheType: manifest.MediaTypeBuildCacheConfig, PerPackage: 20,
		})
		if err != nil {
			t.Fatal(err)
		}
		named := map[int64][]string{}
		for _, r := range rows {
			named[r.VersionID] = append(named[r.VersionID], r.Version)
		}
		want := []string{"latest", "edge", "main"}
		if !slices.Equal(named[newest], want) || !slices.Equal(named[cosign[commits[1]]], want) {
			t.Errorf("named in place of the commit tags: %v and %v, want %v", named[newest], named[cosign[commits[1]]], want)
		}
		if got, ok := named[cosign["latest"]]; ok {
			t.Errorf("named in place of latest, which is a name: %v", got)
		}
		if got, ok := named[newestNightly]; ok {
			t.Errorf("named in place of an image's commit tag where it has nothing else: %v", got)
		}
	})

	// list reads the package list of a repository: with the filter deprecated the packages whose latest is among ids, the list's own choice
	// of the latest (latest_vid); by the sort grade every package, its key the stored grade's rank where that grade is the latest's
	// (latest_version).
	list := func(repo int64, sort string, ids ...int64) []q.PackageViewListRow {
		t.Helper()
		rows, err := qs.PackageViewList(ctx, q.PackageViewListParams{
			Sort: sort, MaxRows: 100, Deprecated: sort != "grade", DeprecatedIds: append([]int64{}, ids...),
			WalkRepos: []int64{}, Withheld: []int64{}, Whole: []int64{repo}, Rows: []string{}, Readable: json.RawMessage(`{}`),
			Formats: []string{}, Repos: []int64{}, QIds: []int64{}, Names: []string{}, QRanks: []int32{}, KeywordIds: []int64{},
			DependsIds: []int64{}, AnyFile: []string{}, LeadName: []string{}, Document: []string{"oci"},
		})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}

	t.Run("the package list's latest passes over the commit tags", func(t *testing.T) {
		kept := func(ids ...int64) []string {
			t.Helper()
			var names []string
			for _, r := range list(repo, "name", ids...) {
				names = append(names, r.Name)
			}
			return names
		}
		if got := kept(cosign["latest"], newestNightly); !slices.Equal(got, []string{"signing/cosign", "signing/nightly"}) {
			t.Errorf("the packages whose latest is latest or nightly's newest commit tag: %v, want both", got)
		}
		if got := kept(newest); len(got) != 0 {
			t.Errorf("the packages whose latest is cosign's newest commit tag: %v, want none", got)
		}
	})

	caches := f.repo("oci-build-caches", "oci", "local")
	t.Run("the package list's latest passes over the build caches", func(t *testing.T) {
		const rank = 7
		// Each image's tags, the oldest first, those of BuildKit's cache among them (formats/oci.md R-OCI-053), and its latest: a cache is one
		// only where the image is nothing else, and then by the order of the versions.
		cases := []struct {
			name   string
			tags   []string
			cached []string
			latest string
		}{
			{"a cache newer than main", []string{"main", "buildcache"}, []string{"buildcache"}, "main"},
			{"a cache under a version", []string{"main", "1.4.0"}, []string{"1.4.0"}, "main"},
			{"a cache newer than a commit tag", []string{commits[0], "buildcache"}, []string{"buildcache"}, commits[0]},
			{"a version beside a cache", []string{"1.4.0", "main", "buildcache"}, []string{"buildcache"}, "1.4.0"},
			{"caches alone", []string{"1.4.0", "2.0.0-rc.1", "main"}, []string{"1.4.0", "2.0.0-rc.1", "main"}, "1.4.0"},
			{"caches alone, a commit's the newest", []string{"main", commits[0]}, []string{"main", commits[0]}, commits[0]},
		}
		latest := make([]int64, len(cases))
		for i, c := range cases {
			name := fmt.Sprintf("caches/%02d", i)
			latest[i] = tags(caches, name, c.tags...)[c.latest]
			mustExec(t, admin, `UPDATE quader.oci_manifests m SET artifact_type = $3 FROM quader.package_versions v
				JOIN quader.packages p ON p.id = v.package_id
				WHERE p.repo_id = $1 AND p.name = $2 AND v.version = ANY($4) AND m.repo_id = p.repo_id AND m.name = p.name AND m.digest = v.document_sha256`,
				caches, name, manifest.MediaTypeBuildCacheConfig, c.cached)
			mustExec(t, admin, "UPDATE quader.packages SET grade_rank = $3, grade_version = $4 WHERE repo_id = $1 AND name = $2", caches, name, rank, c.latest)
		}
		filtered, sorted := list(caches, "name", latest...), list(caches, "grade")
		for i, c := range cases {
			is := func(r q.PackageViewListRow) bool { return r.Name == fmt.Sprintf("caches/%02d", i) }
			if !slices.ContainsFunc(filtered, is) {
				t.Errorf("a filter: %s: the latest is not %s", c.name, c.latest)
			}
			if !slices.ContainsFunc(sorted, func(r q.PackageViewListRow) bool { return is(r) && r.GradeKey == rank }) {
				t.Errorf("the grade: %s: the latest is not %s", c.name, c.latest)
			}
		}
	})

	casesRepo := f.repo("oci-commit-tag-cases", "oci", "local")
	t.Run("the statements call the tags commit tags that the format does", func(t *testing.T) {
		raw, err := os.ReadFile("../../../internal/formats/oci/testdata/commit-tags.json")
		if err != nil {
			t.Fatal(err)
		}
		var cases []struct {
			Tag, Why string
			Commit   bool
		}
		if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
			t.Fatalf("the cases: %d, %v", len(cases), err)
		}
		// An image per tag, main pushed before it: main is the latest beside a commit tag, and never beside a name, which is newer or a version.
		const rank = 7
		var asked, mains []int64
		for i, c := range cases {
			name := fmt.Sprintf("cases/%02d", i)
			ids := tags(casesRepo, name, "main", c.Tag)
			asked, mains = append(asked, ids[c.Tag]), append(mains, ids["main"])
			mustExec(t, admin, "UPDATE quader.packages SET grade_rank = $3, grade_version = 'main' WHERE repo_id = $1 AND name = $2", casesRepo, name, rank)
		}
		// And an image that carries every tag of the table: in place of a commit tag it is named by its names alone.
		all, names := []string{commits[0]}, []string{}
		for _, c := range cases {
			if c.Tag != commits[0] {
				all = append(all, c.Tag)
			}
			if !c.Commit {
				names = append(names, c.Tag)
			}
		}
		every := tags(casesRepo, "every-case", all...)[commits[0]]
		named, err := qs.OCINamedLatest(ctx, q.OCINamedLatestParams{VersionIds: append(asked, every), CacheType: manifest.MediaTypeBuildCacheConfig, PerPackage: 100})
		if err != nil {
			t.Fatal(err)
		}
		var inPlace []string
		for _, r := range named {
			if r.VersionID == every {
				inPlace = append(inPlace, r.Version)
			}
		}
		slices.Sort(inPlace)
		slices.Sort(names)
		if !slices.Equal(inPlace, names) {
			t.Errorf("named in place of a commit tag: %q, want the names %q", inPlace, names)
		}
		filtered, sorted := list(casesRepo, "name", mains...), list(casesRepo, "grade")
		for i, c := range cases {
			is := func(r q.PackageViewListRow) bool { return r.Name == fmt.Sprintf("cases/%02d", i) }
			got := map[string]bool{
				"OCINamedLatest":             slices.ContainsFunc(named, func(r q.OCINamedLatestRow) bool { return r.VersionID == asked[i] }),
				"PackageViewList, a filter":  slices.ContainsFunc(filtered, is),
				"PackageViewList, the grade": slices.ContainsFunc(sorted, func(r q.PackageViewListRow) bool { return is(r) && r.GradeKey == rank }),
			}
			for statement, commit := range got {
				if commit != c.Commit {
					t.Errorf("%s: %q is a commit tag: %v, want %v: %s", statement, c.Tag, commit, c.Commit, c.Why)
				}
			}
		}
	})
}
