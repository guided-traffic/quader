//go:build integration

package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
)

// signingKey is a custody of one key.
type signingKey struct {
	noKeys
	secret []byte
}

func (k *signingKey) Signers(context.Context, int64) ([]repokeys.SigningKey, error) {
	return []repokeys.SigningKey{{Secret: bytes.Clone(k.secret)}}, nil
}

// twoMembers is the virtual repository it/all over the local members it/team-a and it/team-b and their files, by "<key>/<path>"; lists counts the
// lists a build opened.
type twoMembers struct {
	repo  rpmdata.VirtualRepo
	files map[string]string
	lists int
}

func (m *twoMembers) CatchUp(context.Context) error { return nil }

func (m *twoMembers) Virtual(context.Context, int64) (rpmdata.VirtualRepo, bool, error) {
	return m.repo, true, nil
}

func (m *twoMembers) Allowed(context.Context, int64, string) (map[string]bool, error) {
	return map[string]bool{"it/team-a": true, "it/team-b": true}, nil
}

func (m *twoMembers) Open(_ context.Context, repo items.RepoRef, path string) (io.ReadCloser, bool, error) {
	if !strings.HasSuffix(path, "repomd.xml") {
		m.lists++
	}
	f, ok := m.files[repo.Name.Key+"/"+path]
	return io.NopCloser(strings.NewReader(f)), ok, nil
}

// committed is a publication that writes the caller's rows.
type committed struct {
	*indexjobtest.Port
	db interface {
		InTx(ctx context.Context, fn func(meta.Tx) error) error
	}
}

func (p committed) Publish(ctx context.Context, repo items.RepoRef, files []items.GeneratedFile, remove []repository.Cleaned, commit func(context.Context, meta.Tx) error) error {
	if err := p.Port.Publish(ctx, repo, files, remove, commit); err != nil {
		return err
	}
	return p.db.InTx(ctx, func(tx meta.Tx) error { return commit(ctx, tx) })
}

// rpmMember is the published metadata of a member with the packages named.
func rpmMember(files map[string]string, key string, names ...string) {
	var primary, filelists, other strings.Builder
	for _, n := range names {
		id := fmt.Sprintf("%064x", n)
		id = id[len(id)-64:]
		fmt.Fprintf(&primary, `<package type="rpm"><name>%s</name><arch>noarch</arch><version epoch="0" ver="1" rel="1"/><checksum type="sha256" pkgid="YES">%s</checksum><size package="1"/><location href="%s.rpm"/></package>`, n, id, n)
		fmt.Fprintf(&filelists, `<package pkgid="%s" name="%s" arch="noarch"><version epoch="0" ver="1" rel="1"/></package>`, id, n)
		fmt.Fprintf(&other, `<package pkgid="%s" name="%s" arch="noarch"><version epoch="0" ver="1" rel="1"/></package>`, id, n)
	}
	md := `<repomd xmlns="http://linux.duke.edu/metadata/repo">`
	for _, l := range []struct{ typ, ns, tag, body string }{
		{"primary", "common", "metadata", primary.String()}, {"filelists", "filelists", "filelists", filelists.String()}, {"other", "other", "otherdata", other.String()},
	} {
		doc := fmt.Sprintf(`<%s xmlns="http://linux.duke.edu/metadata/%s" packages="%d">%s</%s>`, l.tag, l.ns, len(names), l.body, l.tag)
		files[key+"/repodata/"+l.typ+".xml"] = doc
		md += fmt.Sprintf(`<data type="%s"><checksum type="sha256">%x</checksum><location href="repodata/%s.xml"/></data>`, l.typ, sha256.Sum256([]byte(doc)), l.typ)
	}
	files[key+"/repodata/repomd.xml"] = md + `</repomd>`
}

// TestR_RPM_021_ARefusedFolderIsCheckedUntilAMemberChanges: a virtual folder whose members are too large together keeps its generation and
// says so with what each member adds; the next automatic build opens no list and only records its check; once a member is smaller the
// folder is published and the refusal is gone. On a clone with the bound lowered, two members of up to three packages, no container's work
// but the rows, under a second.
func TestR_RPM_021_ARefusedFolderIsCheckedUntilAMemberChanges(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-rpm-refused", meta.RoleWeb, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	secret, _, _, err := openpgp.Generate("test", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	f := newM2Fixture(t, admin)
	all := f.repo("all", "rpm", "virtual")
	ref := func(id int64, key, class string) items.RepoRef {
		return items.RepoRef{ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: class, Format: "rpm"}
	}
	members := &twoMembers{files: map[string]string{}, repo: rpmdata.VirtualRepo{Ref: ref(all, "all", "virtual"), Fingerprint: "v1"}}
	for _, key := range []string{"team-a", "team-b"} {
		id := f.repo(key, "rpm", "local")
		mustExec(t, admin, `INSERT INTO quader.rpm_roots (repo_id, root, change_seq, built_seq, generation) VALUES ($1, '', 1, 1, 1)`, id)
		members.repo.Members = append(members.repo.Members, rpmdata.VirtualMember{ID: id, Key: key, Name: "it/" + key, Class: "local", Ref: ref(id, key, "local")})
	}
	rpmMember(members.files, "team-a", "one")
	rpmMember(members.files, "team-b", "two", "six", "ten")

	store, err := rpmdata.New(rpmdata.Options{DB: db, Keys: &signingKey{secret: secret}})
	if err != nil {
		t.Fatal(err)
	}
	// Three packages with names of three letters fit, a fourth does not.
	limits := repodata.DefaultLimits()
	row := int64(256 + 85 + repodata.MemberPathBytes)
	limits.KeptBytes = 3*row + row/2
	x := &rpmdata.Indexer{
		Store: store, Virtual: members, Members: members, Limits: limits,
		Publisher: func() indexjob.Port { return committed{indexjobtest.New(t), db} },
		Sleep:     func(context.Context, time.Duration) error { return nil },
	}
	type state struct {
		said    string
		checked time.Time
	}
	build := func() state {
		t.Helper()
		members.lists = 0
		if err := x.Build(t.Context(), all, indexjob.Args{}); err != nil {
			t.Fatal(err)
		}
		return state{
			scalar[string](t, admin, `SELECT concat_ws('|', state, generation, refused_inputs IS NOT NULL, reason) FROM quader.rpm_roots WHERE repo_id = $1`, all),
			scalar[time.Time](t, admin, `SELECT coalesce(checked_at, 'epoch') FROM quader.rpm_roots WHERE repo_id = $1`, all),
		}
	}

	refused := build()
	if !strings.HasPrefix(refused.said, fmt.Sprintf("failed|0|t|members_too_large: rows %d, it/team-b ", limits.KeptBytes)) || !strings.Contains(refused.said, ", it/team-a ") || members.lists != 2 {
		t.Fatalf("the folder says %q after %d lists", refused.said, members.lists)
	}
	if again := build(); again.said != refused.said || members.lists != 0 || !again.checked.After(refused.checked) {
		t.Errorf("the next build: %q after %d lists, checked %s; want the same state, no list and a check after %s", again.said, members.lists, again.checked, refused.checked)
	}
	rpmMember(members.files, "team-b", "two", "six")
	if now := build(); now.said != "current|1|f" || members.lists != 6 {
		t.Errorf("with a smaller member the folder says %q after %d lists, want a first generation of both", now.said, members.lists)
	}
}
