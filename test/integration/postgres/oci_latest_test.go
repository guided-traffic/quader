//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_OCI_031_ACommitTagIsTheLatestOnlyOfAnImageThatHasNothingElse: an image tagged main, edge and latest, then by five builds named by
// their commit alone, newer than every named tag (formats/oci.md Q-OCI-357). The order of the versions picks the newest tag no order ranks,
// a commit tag; the format's statement OCINamedLatest names latest, edge and main in its place, newest first, for any commit tag asked,
// and nothing for a named tag; the package list's own latest (the filter deprecated, the sort grade) reads latest. An image of commit tags
// alone keeps its newest commit tag. Integration in process against the stack's PostgreSQL, rows of bytes, no image pushed;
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
	tags := func(name string, tags ...string) map[string]int64 {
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
	cosign := tags("signing/cosign", append([]string{"main", "edge", "latest"}, commits...)...)
	nightly := tags("signing/nightly", "84c94b6361848bfac9e083483b66f41e55c3d613", "c85db3a32445a742f7d3632e911e6152e6797c4e")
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

	t.Run("the package list's latest passes over the commit tags", func(t *testing.T) {
		// The filter deprecated keeps a package whose latest is among the ids: the list's own choice of the latest (latest_vid).
		kept := func(ids ...int64) []string {
			t.Helper()
			rows, err := qs.PackageViewList(ctx, q.PackageViewListParams{
				Sort: "name", MaxRows: 10, Deprecated: true, DeprecatedIds: ids,
				WalkRepos: []int64{}, Withheld: []int64{}, Whole: []int64{repo}, Rows: []string{}, Readable: json.RawMessage(`{}`),
				Formats: []string{}, Repos: []int64{}, QIds: []int64{}, Names: []string{}, QRanks: []int32{}, KeywordIds: []int64{},
				DependsIds: []int64{}, AnyFile: []string{}, LeadName: []string{}, Document: []string{"oci"},
			})
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, r := range rows {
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
}
