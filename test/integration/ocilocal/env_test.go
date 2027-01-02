//go:build integration

// Package ocilocal tests what a replica does with a local OCI repository: the deletion cascade of the storage hook behind a raw delete,
// the sweep of unreferenced blobs, the journal replay (R-OCI-018, R-OCI-019, R-OCI-033). The state they start from is
// what a push leaves: items committed through the replica's item store, and the format's rows written through the data port. The
// data port's reads, which need no replica, are tested in test/integration/oci.
package ocilocal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	_ "github.com/guided-traffic/quader/internal/formatdata/oci"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/oci"
	ocimanifest "github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project   = "it"
	repoLocal = "docker-local"
	repoOther = "docker-other"
	repoCache = "docker-hub"
	// repoVirtual has repoLocal as its one member.
	repoVirtual = "docker-all"
	// repoRelease is a local repository that keeps untagged images 200 days, its own value (R-OCI-018).
	repoRelease = "docker-release"
	// repoExam is a remote repository that delivers only what a rule allows, so what it fetches is held for examination (R-CUR-016).
	repoExam = "docker-exam"
	// repoUnused is a remote repository that removes cached files no client used for 48 hours (R-REPO-046, R-STOR-045).
	repoUnused = "docker-unused"
	manifest   = "application/vnd.oci.image.manifest.v1+json"
	index      = "application/vnd.oci.image.index.v1+json"
)

// env is one installation with a local OCI repository, a second one, a remote one, a virtual one over the first, an administrator and a
// replica.
type env struct {
	t        *testing.T
	st       *testenv.Stack
	r        *testenv.Replica
	db       *postgres.DB
	tokAdmin string
	// tokEvict holds delete on the remote repoCache, tokManage manage without delete: the cache deletion asks for delete (Q-REPO-505).
	tokEvict, tokManage string
	// tokRead holds read alone on the local repository and on the remote repoExam.
	tokRead string
	store   *ocidata.Store
	events  *captured
	// registry are the registry tokens of the restore test (v2), by replica and image name.
	registry map[string]string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// captured records the events the data port writes outside a request (the store of a test has no audit writer of its own).
type captured struct{ got []audit.Event }

func (c *captured) RecordTx(_ context.Context, _ meta.Tx, ev audit.Event) error {
	c.got = append(c.got, ev)
	return nil
}
func (c *captured) Record(context.Context, audit.Event) {}

func newEnv(t *testing.T, extra ...string) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "ocilocal", Env: extra})
	e := &env{t: t, st: st, events: &captured{}, registry: map[string]string{}}
	admin := st.User("ops")
	st.Bind("admin", admin)
	e.tokAdmin = st.Token(admin, scope.Scope{Inherit: true, Admin: true})
	st.Repository(repoLocal, "local", "oci", "{}")
	st.Repository(repoOther, "local", "oci", "{}")
	st.Repository(repoCache, "remote", "oci", "{}")
	st.Repository(repoVirtual, "virtual", "oci", "{}")
	st.Repository(repoRelease, "local", "oci", `{"oci":{"untaggedManifestRetentionDays":200}}`)
	st.Repository(repoExam, "remote", "oci", `{"remote":{"url":"https://registry.example/","delivery":{"mode":"onlyAllowed"}}}`)
	st.Repository(repoUnused, "remote", "oci", `{"remote":{"url":"https://registry.example/","cache":{"unusedRetentionHours":48}}}`)
	st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, repoVirtual, repoLocal)
	evictor, manager, reader := st.User("evictor"), st.User("manager"), st.User("reader")
	st.Policy("cache-evictors", []string{"read", "delete"}, []string{repoCache}, evictor)
	st.Policy("cache-managers", []string{"read", "manage"}, []string{repoCache}, manager)
	st.Policy("image-readers", []string{"read"}, []string{repoLocal, repoExam}, reader)
	e.tokRead = st.Token(reader, scope.Scope{Inherit: true})
	e.tokEvict = st.Token(evictor, scope.Scope{Inherit: true})
	e.tokManage = st.Token(manager, scope.Scope{Inherit: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1"})
	loaded, err := config.Load(config.Options{Environ: st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	e.db, err = postgres.Open(context.Background(), loaded.Config.Database, "ocilocal", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.db.Close)
	e.store, err = ocidata.New(ocidata.Options{DB: e.db, Recorder: e.events})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// put commits a file as the item at path of the repository, the way a push stores a manifest, a tag or a blob (with the payload oci.SeededItem, the one
// the format's commit hook admits besides its own push path: the rows are written through the data port below), and returns the SHA-256
// of its content. The storage hook of the format runs with it.
func (e *env) put(repo, path, body, mediaType string) [32]byte {
	e.t.Helper()
	ctx := context.Background()
	rp, err := e.r.App.Repositories().ByName(ctx, qname.Repo{Project: project, Key: repo})
	if err != nil {
		e.t.Fatal(err)
	}
	sp, err := e.r.App.Items().Spool(ctx, strings.NewReader(body), items.IngestOptions{ContentLength: int64(len(body))})
	if err != nil {
		e.t.Fatal(err)
	}
	defer sp.Close()
	if _, err := e.r.App.Items().Commit(ctx, items.CommitSpec{
		Repo: rp, Path: repository.Cleaned{Path: path}, Spooled: sp, MediaType: mediaType, Origin: items.OriginFill, Upstream: items.UpstreamAddress{URL: "https://seed.invalid/"}, MayOverwrite: true, Payload: oci.SeededItem{},
		Actor: audit.Actor{Kind: "system", Name: "push"},
	}); err != nil {
		e.t.Fatalf("commit %s: %v", path, err)
	}
	return sha256.Sum256([]byte(body))
}

func dg(d [32]byte) string { return "sha256:" + hex.EncodeToString(d[:]) }

// image is a manifest of an image name as a push leaves it: the item `<name>/_manifests/<digest>` and its row.
type image struct {
	name   string
	digest [32]byte
}

func (i image) path() string { return i.name + "/_manifests/" + dg(i.digest) }

// refs are the references of a manifest row.
type ref struct {
	target [32]byte
	kind   string
}

// manifestOf stores a manifest item and its row; subject and artifactType may be empty.
func (e *env) manifestOf(repo, name, body, mediaType string, subject *[32]byte, artifactType string, refs ...ref) image {
	e.t.Helper()
	d := e.put(repo, name+"/_manifests/"+dg(sha256.Sum256([]byte(body))), body, mediaType)
	im := image{name: name, digest: d}
	e.rowOf(repo, im, body, mediaType, subject, artifactType, int64(len(body)), refs...)
	return im
}

// rowOf writes the rows of a manifest through the data port, in a transaction, as the commit hook of a push does (PutManifest dedupes
// the references and bounds the annotations). The facts the format recognises at the commit are taken from the manifest's bytes as the
// hook takes them: an attachment by R-SIG-063 and an image to scan by R-VULN-033, the layers of a signature manifest read as documents.
// A body that is no manifest (a test's placeholder bytes) records neither.
func (e *env) rowOf(repo string, im image, body, mediaType string, subject *[32]byte, artifactType string, size int64, refs ...ref) {
	e.t.Helper()
	in := rows.ManifestInput{Manifest: rows.Manifest{
		RepoID: e.repoID(repo), Name: im.name, Digest: im.digest, MediaType: mediaType, ArtifactType: artifactType, Subject: subject, Size: size,
	}}
	if m, err := ocimanifest.Parse([]byte(body), mediaType, untrusted.Limits{DocumentBytes: oci.MaxDocumentBytes}); err == nil {
		in.Attachment, in.Image = oci.IsAttachment(m, ocimanifest.LayersDocuments), oci.IsImage(m, ocimanifest.CacheConfigUnread, ocimanifest.LayersDocuments)
	}
	for _, r := range refs {
		in.References = append(in.References, rows.Reference{Target: r.target, Kind: r.kind})
	}
	if err := e.db.InTx(context.Background(), func(tx meta.Tx) error { return e.store.PutManifest(context.Background(), tx, in) }); err != nil {
		e.t.Fatalf("PutManifest: %v", err)
	}
}

// tag stores the tag item of a manifest (the same bytes) and the version row it leads.
func (e *env) tag(repo, name, tag, body string) {
	e.t.Helper()
	e.put(repo, name+"/_tags/"+tag, body, manifest)
	id := e.repoID(repo)
	e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, id, name)
	key, _ := testenv.VersionKey(e.t, "oci", tag)
	e.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, lead_item_id, sort_key, prerelease)
		SELECT p.id, $3, $3, i.id, $5, false FROM packages p, items i WHERE p.repo_id = $1 AND p.name = $2 AND i.repo_id = $1 AND i.path = $4`,
		id, name, tag, name+"/_tags/"+tag, key)
	e.st.Exec(`UPDATE items SET version_id = pv.id FROM package_versions pv, packages p
		WHERE pv.package_id = p.id AND p.repo_id = $1 AND p.name = $2 AND pv.version = $3 AND items.repo_id = $1 AND items.path = $4`,
		id, name, tag, name+"/_tags/"+tag)
}

// trashOff switches the trash can off (storage.md R-STOR-022), so that a delete removes for good: the tests of what a permanent removal
// does to the format's rows; the trash keeps them (R-OCI-007), which the format contract's kit shows.
func (e *env) trashOff() {
	e.t.Helper()
	e.st.Exec(`UPDATE storage_settings SET trash_enabled = false, version = version + 1 WHERE id = 1`)
}

// trashedIn is the number of trashed items of the repository and the number of trash operations that hold them.
func (e *env) trashedIn(repo string) (items, operations int64) {
	e.t.Helper()
	id := e.repoID(repo)
	return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND trashed_at IS NOT NULL`, id),
		e.st.Number(`SELECT count(DISTINCT trash_operation) FROM items WHERE repo_id = $1 AND trashed_at IS NOT NULL`, id)
}

// itemCount is the number of live items at the path.
func (e *env) itemCount(repo, path string) int64 {
	return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, e.repoID(repo), path)
}

func (e *env) revSeq(repo, name string) int64 {
	return e.st.Number(`SELECT COALESCE(max(rev_seq), 0) FROM packages WHERE repo_id = $1 AND name = $2`, e.repoID(repo), name)
}

func (e *env) liveVersions(repo, name string) int64 {
	return e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id
		WHERE p.repo_id = $1 AND p.name = $2 AND pv.trashed_at IS NULL`, e.repoID(repo), name)
}

// age sets the creation time of the items at the paths back, so that a grace period has passed for them.
func (e *env) age(repo string, d time.Duration, paths ...string) {
	e.t.Helper()
	for _, p := range paths {
		e.st.Exec(`UPDATE items SET created_at = now() - make_interval(secs => $3) WHERE repo_id = $1 AND path = $2`, e.repoID(repo), p, d.Seconds())
	}
}

// strings runs a query of one text column and returns its rows.
func (e *env) strings(sql string, args ...any) []string {
	e.t.Helper()
	var out []string
	e.st.Query(sql, func(r pgx.Rows) error {
		var s string
		if err := r.Scan(&s); err != nil {
			return err
		}
		out = append(out, s)
		return nil
	}, args...)
	return out
}

func sha256Of(s string) [32]byte { return sha256.Sum256([]byte(s)) }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
