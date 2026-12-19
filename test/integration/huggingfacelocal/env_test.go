//go:build integration

// Package huggingfacelocal tests the class local of the Hugging Face format against the integration stack (formats/huggingface.md
// R-HF-020 to R-HF-036): commits seeded through the item store and the format's data port, as the commit route will write them, and read
// through L1's routes, a branch, a tag and a commit each resolving at the request; the write routes of L3 that FC-12 builds (create_repo,
// preupload, the commit, branches and tags, delete_repo) over the stack's transaction; and the LFS batch and transfers of FC-13 into
// upload sessions of the least part size, committed by lfsFile; and a dataset written by the same routes beside the model of its ID
// (R-HF-045). The documents' shapes, the LFS pointer's oid, the batch's rows and the removal's refusals are the unit tests' and the kit's
// (internal/formats/huggingface).
//
// What these tests do not prove, and who does: that the hf client itself uploads by LFS or by Xet to a local repository, which an e2e
// case and the Xet packages add.
package huggingfacelocal

import (
	"context"
	"crypto/sha1" //nolint:gosec // git's object ids of the seeded files
	"crypto/sha256"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/scope"
	hfdata "github.com/guided-traffic/quader/internal/formatdata/huggingface"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	hfformat "github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "hf-local"
	model   = "acme/tiny"
	base    = "/api/huggingface/" + project + "/" + repo + "/"
	// partSize is the least part size of an upload session, storage.uploads.part_size lowered to it so that an LFS object of two parts
	// costs 5 MiB and 1 KiB; storage.uploads.max_size is lowered with it to 1 GiB, within 10,000 such parts (R-STOR-117).
	partSize = 5 << 20
	// hubHost is the host of the endpoint hub, which admits no request without a credential (R-EP-010) and accepts the people's tokens
	// that no endpoint binds; it exposes every repository.
	hubHost     = "hub.acme.test"
	hubEndpoint = `{"hub":{"listen":"127.0.0.1:0","base_url":"https://` + hubHost + `","surface":["packages"],"exposure":"all",` +
		`"auth":{"token_types":["pat"],"bound_tokens_only":false}}}`
)

// env is one installation with the local repository hf-local, a replica, a reader's token and the format's data port over the stack's
// database.
type env struct {
	t      *testing.T
	st     *testenv.Stack
	r      *testenv.Replica
	db     *postgres.DB
	port   *hfdata.Store
	token  string
	writer string // bob's token: read, deploy and delete on hf-local
	admin  string // an instance administrator's token, for the trash can's restore
	// rt counts the statements of the replica's requests while a test turns it on (testenv.RequestTransactions).
	rt *testenv.RequestTransactions
}

// newEnv starts the stack, with extra as further settings, and its replica.
func newEnv(t *testing.T, extra ...string) *env {
	t.Helper()
	return newEnvWith(t, nil, extra...)
}

// newEnvWith is newEnv with before run on the stack once its repository and its people exist and before the replica starts, whose
// grant index reads a visibility level at its start.
func newEnvWith(t *testing.T, before func(st *testenv.Stack), extra ...string) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "huggingfacelocal", Env: append([]string{
		"QUADER_STORAGE_UPLOADS_PART_SIZE=" + strconv.Itoa(partSize),
		"QUADER_STORAGE_UPLOADS_MAX_SIZE=1GiB",
	}, extra...)})
	st.Repository(repo, "local", "huggingface", "")
	alice := st.User("alice")
	st.Policy("hf-readers", []string{"read"}, []string{repo}, alice)
	bob := st.User("bob")
	st.Policy("hf-writers", []string{"read", "deploy", "delete"}, []string{repo}, bob)
	ops := st.User("ops")
	st.Bind("admin", ops)
	e := &env{
		t: t, st: st, token: st.Token(alice, scope.Default()), writer: st.Token(bob, scope.Default()),
		admin: st.Token(ops, scope.Scope{Inherit: true, Admin: true}), rt: testenv.NewRequestTransactions(),
	}
	if before != nil {
		before(st)
	}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Database: []postgres.Option{e.rt.Option()}})
	db, err := postgres.Open(context.Background(), st.DatabaseConfig(), "it-huggingfacelocal", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	e.db = db
	if e.port, err = hfdata.New(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	return e
}

// file is a file of a seeded commit.
type file struct {
	path, body string
	lfs        bool
}

// commit writes a commit of the files on branch through the item store, the first file carrying it as the commit route's payload
// (hfformat.SeededCommit), the rest its companions in the one transaction.
func (e *env) commit(commit, parent, branch string, files ...file) {
	e.t.Helper()
	ctx := context.Background()
	rp, err := e.r.App.Repositories().ByName(ctx, qname.Repo{Project: project, Key: repo})
	if err != nil {
		e.t.Fatal(err)
	}
	listing := make([]rows.LocalFile, 0, len(files))
	spools := make([]*items.Spooled, 0, len(files))
	defer func() {
		for _, sp := range spools {
			_ = sp.Close()
		}
	}()
	for _, f := range files {
		lf := rows.LocalFile{Path: f.path, Size: int64(len(f.body)), SHA256: sha256.Sum256([]byte(f.body))}
		if !f.lfs {
			h := sha1.New() //nolint:gosec // see the import
			h.Write([]byte("blob " + strconv.Itoa(len(f.body)) + "\x00" + f.body))
			g := [20]byte(h.Sum(nil))
			lf.GitSHA1 = &g
		}
		listing = append(listing, lf)
		sp, err := e.r.App.Items().Spool(ctx, strings.NewReader(f.body), items.IngestOptions{ContentLength: int64(len(f.body))})
		if err != nil {
			e.t.Fatal(err)
		}
		spools = append(spools, sp)
	}
	spec := items.CommitSpec{
		Repo: rp, Path: repository.Cleaned{Path: hfformat.FilePath(model, commit, files[0].path)}, Spooled: spools[0],
		MediaType: "application/octet-stream", Origin: items.OriginUpload, Actor: audit.Actor{Kind: "user", Name: "alice"},
		Payload: &hfformat.SeededCommit{LocalCommit: hfformat.LocalCommit{
			Commit: commit, Parent: parent, Summary: "Upload " + commit[:8], Branch: branch, Files: listing,
		}},
	}
	for i, f := range files[1:] {
		spec.Companions = append(spec.Companions, items.Companion{
			Path: repository.Cleaned{Path: hfformat.FilePath(model, commit, f.path)}, Spooled: spools[i+1], MediaType: "application/octet-stream",
		})
	}
	if _, err := e.r.App.Items().Commit(ctx, spec); err != nil {
		e.t.Fatalf("commit %s: %v", commit, err)
	}
}

// tag points a tag at a commit through the data port, as the tag route will (R-HF-026).
func (e *env) tag(name, commit string) {
	e.t.Helper()
	v := e.st.Number(`SELECT version_id FROM huggingface_commits WHERE package = $1 AND commit_id = $2`, model, commit)
	repoID := e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, repo)
	if err := e.db.InTx(context.Background(), func(tx meta.Tx) error {
		return e.port.SetLocalRef(context.Background(), tx, repoID, model, rows.LocalRef{Name: name, Kind: rows.KindTag, VersionID: v})
	}); err != nil {
		e.t.Fatal(err)
	}
}
