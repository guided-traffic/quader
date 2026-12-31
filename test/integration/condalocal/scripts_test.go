//go:build integration

package condalocal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	condadata "github.com/guided-traffic/quader/internal/formatdata/conda"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// linkScripts uploads a .tar.bz2 with three link scripts that conda-package-handling wrote (R-CONDA-11570): its version names them in the
// upload's own commit, the job reads their texts, and a copy of the version has both at once. A script whose job was lost is read by the
// task describe, and the Bastion's catalogue renders the package again once it is. One package of 941 bytes, about 2 s.
func linkScripts(t *testing.T, e *env) {
	body, err := os.ReadFile("../../../internal/formats/conda/condapkg/testdata/acme-tools-1.0.0-0.tar.bz2")
	if err != nil {
		t.Fatal(err)
	}
	status(t, e.put(e.tokA, "noarch/acme-tools-1.0.0-0.tar.bz2", body), http.StatusCreated, "")
	page := "/api/v1/packages/" + view.ID("conda", "acme-tools") + "/versions/1.0.0"
	runs, err := json.Marshal(e.st.Do(e.r, http.MethodGet, page, e.tokA, nil).JSON(t)["runs"])
	if want := `[{"kind":"link-scripts","names":["Scripts/.acme-tools-post-link.bat","bin/.acme-tools-post-link.sh","bin/.acme-tools-pre-unlink.sh"]}]`; err != nil || string(runs) != want {
		t.Errorf("the version runs %s, %v; want %s", runs, err, want)
	}
	scripts := func(channel string) (kinds, texts []string) {
		var s struct {
			Files []struct{ Label string }
			Items []struct{ Kind, Text string }
		}
		a := e.st.Do(e.r, http.MethodGet, page+"/scripts?repository="+project+"/"+channel, e.tokA, nil)
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &s) != nil || len(s.Files) != 1 || s.Files[0].Label != "noarch" {
			t.Fatalf("the scripts in %s: %d %s", channel, a.Status, a.Body)
		}
		for _, i := range s.Items {
			kinds, texts = append(kinds, i.Kind), append(texts, i.Text)
		}
		return kinds, texts
	}
	want := []string{"@echo off\necho linked\n", "#!/bin/sh\necho linked >> \"$PREFIX/.messages.txt\"\n", "#!/bin/sh\necho leaving\n"}
	read := func(channel string) bool {
		_, texts := scripts(channel)
		return slices.Equal(texts, want)
	}
	testenv.WaitFor(t, "the texts of the link scripts", 20*time.Second, func() bool { return read(repo) })

	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/packages/acme-tools/versions/1.0.0/copy", e.tokA,
		map[string]any{"target": project + "/" + release}); a.Status != http.StatusOK {
		t.Fatalf("the copy: %d %s", a.Status, a.Body)
	}
	if kinds, texts := scripts(release); !slices.Equal(texts, want) {
		t.Errorf("the copy's scripts are %v %q", kinds, texts)
	}

	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "condalocal", "worker", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	catalogued := func() string {
		facts, err := catalogue.NewDB(db).PackageFacts(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return facts[catalogue.PackageKey{Format: "conda", Name: "acme-tools"}].Content
	}
	e.st.WaitJobsOfKind(t, "describe")
	e.st.Exec(`UPDATE item_scripts SET kind = 'pending', body = NULL WHERE item_id IN (SELECT c.item_id FROM conda_records c
		JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.name = 'acme-tools')`, repo)
	if kinds, _ := scripts(repo); !slices.Equal(kinds, []string{"pending", "pending", "pending"}) {
		t.Errorf("scripts whose job was lost are %v", kinds)
	}
	waiting := catalogued()
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/system/tasks/describe/run", e.admin, nil); a.Status != http.StatusAccepted {
		t.Fatalf("run the task describe: %d %s", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the texts read again", 20*time.Second, func() bool { return read(repo) })
	if now := catalogued(); waiting == "" || now == waiting {
		t.Errorf("the catalogue's fingerprint of the package is %q before and %q after its scripts are read", waiting, now)
	}
	oneFileFails(t, e, db)
}

// oneFileFails: a package file whose bytes the store does not hand out keeps its scripts waiting and fails the job, and the package's other
// file is read by the same run. The same package as a .conda of 1,406 bytes, milliseconds.
func oneFileFails(t *testing.T, e *env, db *postgres.DB) {
	second, err := os.ReadFile("../../../internal/formats/conda/condapkg/testdata/acme-tools-1.0.0-0.conda")
	if err != nil {
		t.Fatal(err)
	}
	status(t, e.put(e.tokA, "noarch/acme-tools-1.0.0-0.conda", second), http.StatusCreated, "")
	e.st.WaitJobsOfKind(t, condadata.LinkScriptsJobKind)
	e.st.Exec(`UPDATE item_scripts SET kind = 'pending', body = NULL WHERE item_id IN (SELECT c.item_id FROM conda_records c
		JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.name = 'acme-tools')`, repo)
	broken := errors.New("connection reset")
	port, err := condadata.New(condadata.Options{DB: db, Blobs: brokenBlobs{broken}, Ranges: rangesOf(second)})
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	e.st.Query(`SELECT id FROM repositories WHERE key = $1`, func(r pgx.Rows) error { return r.Scan(&id) }, repo)
	if err := port.ReadLinkScripts(context.Background(), id, "acme-tools"); !errors.Is(err, broken) {
		t.Errorf("the job over a file that fails: %v", err)
	}
	var waits []string
	e.st.Query(`SELECT array_agg(DISTINCT c.file || ' ' || s.kind ORDER BY c.file || ' ' || s.kind) FROM item_scripts s
		JOIN conda_records c ON c.item_id = s.item_id WHERE c.repo_id = $1 AND c.name = 'acme-tools'`, func(r pgx.Rows) error { return r.Scan(&waits) }, id)
	if want := []string{"acme-tools-1.0.0-0.conda text", "acme-tools-1.0.0-0.tar.bz2 pending"}; !slices.Equal(waits, want) {
		t.Errorf("after the run the scripts are %q, want %q", waits, want)
	}
}

// brokenBlobs is a store that hands out no blob.
type brokenBlobs struct{ err error }

func (b brokenBlobs) Open(context.Context, [32]byte, int64) (io.ReadCloser, error) { return nil, b.err }

// rangesOf is a store that reads one blob by ranges.
type rangesOf []byte

func (b rangesOf) ReaderAt(context.Context, []byte, int64) io.ReaderAt { return bytes.NewReader(b) }
