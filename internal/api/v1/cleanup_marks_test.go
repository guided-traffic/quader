package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/cleanup"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
)

// checkAnswer validates an answer's body against the operation of the request in the OpenAPI document.
func checkAnswer(t *testing.T, path string, body any) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	hdr := http.Header{"Content-Type": {"application/json; charset=utf-8"}, "ETag": {`"1"`}}
	if _, err := newValidator(t).Check(httptest.NewRequest("GET", path, nil), 200, hdr, b); err != nil {
		t.Fatalf("GET %s answered outside the document: %v\n%s", path, err, b)
	}
}

// declares fails unless the document's schema declares the member: a member it does not declare would pass the validator unnoticed.
func declares(t *testing.T, schema, member string) {
	t.Helper()
	s := specDocument(t).Components.Schemas[schema]
	if s == nil || s.Value.Properties[member] == nil {
		t.Fatalf("the schema %s declares no member %s", schema, member)
	}
}

// markAt is a mark of a repository's rule in web/npm-remote.
func markAt(rule string, marked time.Time, execute *time.Time) cleanup.UnitMark {
	return cleanup.UnitMark{
		MarkID: uuid.NewString(), RuleKey: rule, Scope: cleanup.ScopeRepository, Repo: qname.Repo{Project: "web", Key: "npm-remote"},
		MarkedAt: marked, ExecuteAt: execute,
	}
}

// TestR_STOR_041_AVersionsReadCarriesEachRepositorysMark: a version the caller reads in a local repository, a remote repository and a
// virtual one over both. A rule of the remote marked the remote's row; the page describes the local row, which no rule marked. The
// version's own member stays absent, the remote's entry carries its mark, the local and the virtual entry none (Q-STOR-798);
// of a repository's two rows the one deleted first is its mark. Validated against the OpenAPI document. No database; milliseconds.
func TestR_STOR_041_AVersionsReadCarriesEachRepositorysMark(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 2, 30, 0, 0, time.UTC) }
	repo := func(key string) qname.Repo { return qname.Repo{Project: "web", Key: key} }
	d := view.VersionDetail{
		PackageID: view.ID("npm", "@acme/ui"), Format: "npm", Name: "@acme/ui", Version: "1.2.0", PublishedAt: day(1),
		ArrivedBy: view.ArrivalUpload, Licenses: []string{}, Keywords: []string{}, Metadata: map[string]any{}, Files: []view.File{},
		Repo: repo("npm-internal"), VersionID: 11,
		Repositories: []view.RepositoryEntry{
			{Repo: repo("npm-internal"), Class: "local", PublishedAt: day(1), ArrivedBy: view.ArrivalUpload, VersionIDs: []int64{11}},
			{Repo: repo("npm-remote"), Class: "remote", PublishedAt: day(2), ArrivedBy: view.ArrivalFetch, VersionIDs: []int64{12, 13}},
			{Repo: repo("npm"), Class: "virtual", PublishedAt: day(1), ArrivedBy: view.ArrivalUpload},
		},
	}
	later, sooner := day(20), day(18)
	marks := map[int64][]cleanup.UnitMark{
		12: {markAt("stale-cache", day(3), &later), markAt("by-button", day(2), nil)},
		13: {markAt("old-tags", day(4), &sooner)},
	}
	out := versionOf(oneBase("https://quader.example.com"), d)
	versionCleanups(d, marks, &out)
	if out.Cleanup != nil {
		t.Errorf("the version carries %+v, though the row the page describes has no mark", out.Cleanup)
	}
	if c := out.Repositories[1].Cleanup; c == nil || c.Rule != "old-tags" || !c.Scheduled || c.ExecuteAt == nil || !c.ExecuteAt.Equal(sooner) ||
		c.Repository != "web/npm-remote" || c.Version != nil {
		t.Errorf("the remote's entry carries %+v, want old-tags's deletion on %v", c, sooner)
	}
	if out.Repositories[0].Cleanup != nil || out.Repositories[2].Cleanup != nil {
		t.Errorf("the local or the virtual entry carries a mark: %+v, %+v", out.Repositories[0].Cleanup, out.Repositories[2].Cleanup)
	}
	declares(t, "PackageVersionRepository", "cleanup")
	checkAnswer(t, "/api/v1/packages/"+d.PackageID+"/versions/1.2.0", out)

	// The row the page describes is marked too: the version's own member is that row's, by the button, after every timed mark.
	marks[11] = []cleanup.UnitMark{markAt("by-button", day(5), nil)}
	out = versionOf(oneBase("https://quader.example.com"), d)
	versionCleanups(d, marks, &out)
	if out.Cleanup == nil || out.Cleanup.Rule != "by-button" || out.Cleanup.ExecuteAt != nil || out.Repositories[0].Cleanup == nil {
		t.Errorf("the described row's mark: %+v, the local entry's %+v", out.Cleanup, out.Repositories[0].Cleanup)
	}
	checkAnswer(t, "/api/v1/packages/"+d.PackageID+"/versions/1.2.0", out)
}

// TestR_STOR_041_AGenericFilesReadAndItsFolderCarryItsMark: a file a generic repository's rule marked carries the mark in its read and
// in its folder's row; another file and a folder carry none (Q-STOR-798). Validated against the OpenAPI document. No database;
// milliseconds.
func TestR_STOR_041_AGenericFilesReadAndItsFolderCarryItsMark(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	execute := at.Add(14 * 24 * time.Hour)
	repo := qname.Repo{Project: "web", Key: "files"}
	marks := map[int64][]cleanup.UnitMark{21: {markAt("old-builds", at, &execute)}}

	it := items.Item{
		ID: 21, Repository: repo, Path: "builds/41/app.tar.gz", Kind: items.KindFile, Size: 512, CreatedAt: at, ModifiedAt: at, UpdatedAt: at,
		ContentStatus: "ok",
	}
	file := itemRep{ItemView: edge.DescribeItem(it, edge.Links{Base: "https://quader.example.com"}, nil, edge.ItemAudience{Names: true}), Cleanup: scheduledDeletion(marks[it.ID])}
	if file.Cleanup == nil || file.Cleanup.Rule != "old-builds" || !file.Cleanup.ExecuteAt.Equal(execute) {
		t.Fatalf("the file's read carries %+v", file.Cleanup)
	}
	declares(t, "Item", "cleanup")
	checkAnswer(t, "/api/v1/projects/web/repositories/files/items?path=builds/41/app.tar.gz", file)

	size := int64(512)
	reps := []childRep{
		{Child: items.Child{Path: "logs", Kind: items.KindFolder, ID: 20}},
		{Child: items.Child{Path: "app.tar.gz", Kind: items.KindFile, Size: &size, ModifiedAt: &at, ID: 21}},
		{Child: items.Child{Path: "app.tar.gz.sha256", Kind: items.KindFile, Size: &size, ModifiedAt: &at, ID: 22}},
	}
	childCleanups(reps, marks)
	if reps[0].Cleanup != nil || reps[1].Cleanup == nil || reps[1].Cleanup.Rule != "old-builds" || reps[2].Cleanup != nil {
		t.Fatalf("the folder's rows carry %+v, %+v, %+v", reps[0].Cleanup, reps[1].Cleanup, reps[2].Cleanup)
	}
	declares(t, "Child", "cleanup")
	checkAnswer(t, "/api/v1/projects/web/repositories/files/children?path=builds/41", Page[childRep]{Items: reps})
}

// fakeItemMarks answers the marks of files from a map and counts its statements.
type fakeItemMarks struct {
	marks map[int64][]cleanup.UnitMark
	calls [][]int64
}

func (f *fakeItemMarks) MarksOfItems(_ context.Context, ids []int64) (map[int64][]cleanup.UnitMark, error) {
	f.calls = append(f.calls, ids)
	out := map[int64][]cleanup.UnitMark{}
	for _, id := range ids {
		if m, ok := f.marks[id]; ok {
			out[id] = m
		}
	}
	return out, nil
}

// TestR_STOR_041_AFileOfAPackageVersionCarriesItsVersionsMark: a rule of npm marked the version 1.0.0 in web/npm-internal, not its files.
// The folder of the package's tarballs asks the marks of its page's files in one statement, the folder left out; the tarball of 1.0.0
// carries the version's mark with the version it is deleted with and the repository Keep is decided in, the tarball of 1.1.0 none; the
// file's read carries the same; an empty page asks nothing (Q-STOR-803). Validated against the OpenAPI document. No
// database; milliseconds.
func TestR_STOR_041_AFileOfAPackageVersionCarriesItsVersionsMark(t *testing.T) {
	at := time.Date(2026, 12, 1, 2, 30, 0, 0, time.UTC)
	execute := at.Add(14 * 24 * time.Hour)
	repo := qname.Repo{Project: "web", Key: "npm-internal"}
	mark := cleanup.UnitMark{
		MarkID: uuid.NewString(), RuleKey: "stale-versions", Scope: cleanup.ScopeRepository, Repo: repo, MarkedAt: at, ExecuteAt: &execute,
		Version: &cleanup.MarkedVersion{Format: "npm", Package: "@acme/w", DisplayName: "@acme/w", Version: "1.0.0"},
	}
	fake := &fakeItemMarks{marks: map[int64][]cleanup.UnitMark{31: {mark}}}
	size := int64(180)
	reps := []childRep{
		{Child: items.Child{Path: "old", Kind: items.KindFolder, ID: 30}},
		{Child: items.Child{Path: "w-1.0.0.tgz", Kind: items.KindFile, Size: &size, ModifiedAt: &at, ID: 31}},
		{Child: items.Child{Path: "w-1.1.0.tgz", Kind: items.KindFile, Size: &size, ModifiedAt: &at, ID: 32}},
	}
	if err := childrenCleanup(context.Background(), fake, reps); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0], []int64{31, 32}) {
		t.Fatalf("the page's files were asked in %v, want one statement for 31 and 32", fake.calls)
	}
	c := reps[1].Cleanup
	if c == nil || c.Rule != "stale-versions" || c.Repository != "web/npm-internal" || c.Version == nil ||
		*c.Version != (gen.ScheduledDeletionVersion{Format: "npm", Key: "@acme/w", Name: "@acme/w", Version: "1.0.0"}) {
		t.Fatalf("the tarball of 1.0.0 carries %+v", c)
	}
	if reps[0].Cleanup != nil || reps[2].Cleanup != nil {
		t.Fatalf("the folder or the tarball of 1.1.0 carries a mark: %+v, %+v", reps[0].Cleanup, reps[2].Cleanup)
	}
	declares(t, "ScheduledDeletion", "version")
	checkAnswer(t, "/api/v1/projects/web/repositories/npm-internal/children?path=@acme/w/-", Page[childRep]{Items: reps})

	it := items.Item{
		ID: 31, Repository: repo, Path: "@acme/w/-/w-1.0.0.tgz", Kind: items.KindFile, Size: size, CreatedAt: at, ModifiedAt: at,
		UpdatedAt: at, ContentStatus: "ok", VersionID: 7,
	}
	got, err := itemCleanup(context.Background(), fake, it)
	if err != nil || got == nil || got.Version == nil || got.Version.Version != "1.0.0" || len(fake.calls) != 2 {
		t.Fatalf("the tarball's read carries %+v (%v), asked %v", got, err, fake.calls)
	}
	file := itemRep{ItemView: edge.DescribeItem(it, edge.Links{Base: "https://quader.example.com"}, nil, edge.ItemAudience{Names: true}), Cleanup: got}
	checkAnswer(t, "/api/v1/projects/web/repositories/npm-internal/items?path=@acme/w/-/w-1.0.0.tgz", file)

	if err := childrenCleanup(context.Background(), fake, reps[:1]); err != nil || len(fake.calls) != 2 {
		t.Fatalf("a page without files asked %v (%v)", fake.calls, err)
	}
	if err := childrenCleanup(context.Background(), nil, reps); err != nil {
		t.Fatalf("a replica without the engine: %v", err)
	}
}
