//go:build integration

package rpmremote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// descriptions counts the rows of rpm_remote_descriptions of a repository, with a condition on the row t.
func (e *env) descriptions(repo, where string) int64 {
	e.t.Helper()
	return e.number(repo, `count(*) FROM rpm_remote_descriptions t JOIN repositories r ON r.id = t.repo_id`+where+` JOIN project p ON p.id = r.project_id`)
}

// described: the versions a remote cached are described from their stored files as an upload's are, both architectures of one version, the
// summary, the licence, the requirements and the changes (R-RPM-026); a file whose header does not read keeps a row without entries, so that
// it is read once; the scripts of each file are kept with its description, unread where the header does not read (R-RPM-8530); and the task describe describes again what lost its row, without the upstream, which the Bastion's catalogue notices
// (R-BAS-105).
func (e *env) described(repo string) {
	e.t.Helper()
	l := e.api(http.MethodGet, "/api/v1/packages/lookup?format=rpm&name=quader-epoch", nil)
	id, _ := l.JSON(e.t)["id"].(string)
	if l.Status != http.StatusOK || id == "" {
		e.t.Fatalf("the lookup: %d %s", l.Status, l.Body)
	}
	var v struct {
		Licenses []string
		Runs     []struct {
			Kind  string
			Names []string
		}
		Metadata struct {
			Architectures []string
			Requires      []struct{ Name, Op, Version string }
			Changelog     []struct{ Text string }
		}
	}
	page := "/api/v1/packages/" + id + "/versions/" + url.PathEscape("2:1.0-1.el10")
	var last testenv.Answer
	testenv.WaitFor(e.t, "the description of both architectures", 20*time.Second, func() bool {
		last = e.api(http.MethodGet, page, nil)
		if last.Status != http.StatusOK || json.Unmarshal(last.Body, &v) != nil {
			e.t.Fatalf("the version: %d %s", last.Status, last.Body)
		}
		return len(v.Metadata.Architectures) == 2
	})
	if p := e.api(http.MethodGet, "/api/v1/packages/"+id, nil).JSON(e.t); p["description"] != "Reads an epoch" {
		e.t.Errorf("the package's description is %v, want the summary of its newest version", p["description"])
	}
	if !slices.Equal(v.Licenses, []string{"MIT"}) || len(v.Metadata.Requires) != 1 ||
		v.Metadata.Requires[0].Name != "libc.so.6" || v.Metadata.Requires[0].Op != ">=" || v.Metadata.Requires[0].Version != "2.39" ||
		len(v.Metadata.Changelog) != 1 || v.Metadata.Changelog[0].Text != "- The first release" {
		e.t.Errorf("the version is described as %s", last.Body)
	}
	testenv.WaitFor(e.t, "a row of each file, the one without entries included", 20*time.Second, func() bool {
		return e.descriptions(repo, "") == 4 && e.descriptions(repo, " AND t.primary_xml IS NULL") == 1
	})
	if len(v.Runs) != 1 || v.Runs[0].Kind != "scriptlets" || !slices.Equal(v.Runs[0].Names, []string{"%post"}) {
		e.t.Errorf("the version runs %+v", v.Runs)
	}
	for at, want := range map[string]string{
		page: `aarch64 x86_64 read [{"bidi":0,"controls":0,"interpreter":"/bin/sh","kind":"text","lines":1,"name":"%post","size":11,"text":"echo ready\n"}]`,
		"/api/v1/packages/" + url.PathEscape(view.ID("rpm", "quader-broken")) + "/versions/1.0-1": "noarch unread []",
	} {
		var s struct {
			Files []struct{ Label string }
			State string
			Items json.RawMessage
		}
		a := e.api(http.MethodGet, at+"/scripts", nil)
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &s) != nil {
			e.t.Fatalf("the scripts: %d %s", a.Status, a.Body)
		}
		got := ""
		for _, f := range s.Files {
			got += f.Label + " "
		}
		if got += s.State + " " + string(s.Items); got != want {
			e.t.Errorf("the scripts of %s are %s, want %s", at, got, want)
		}
	}

	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "rpmremote", "worker", testenv.Quiet())
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	catalogued := func() string {
		facts, err := catalogue.NewDB(db).PackageFacts(context.Background())
		if err != nil {
			e.t.Fatal(err)
		}
		return facts[catalogue.PackageKey{Format: "rpm", Name: "quader-epoch"}].Content
	}
	e.st.Exec(`DELETE FROM rpm_remote_descriptions`)
	without := catalogued()
	e.st.WaitJobsOfKind(e.t, "describe")
	if a := e.api(http.MethodPost, "/api/v1/system/tasks/describe/run", nil); a.Status != http.StatusAccepted {
		e.t.Fatalf("run the task describe: %d %s", a.Status, a.Body)
	}
	testenv.WaitFor(e.t, "the rows written again", 20*time.Second, func() bool { return e.descriptions(repo, "") == 4 })
	if with := catalogued(); without == "" || with == without {
		e.t.Errorf("the catalogue's fingerprint of the package is %q before and %q after its description", without, with)
	}
}
