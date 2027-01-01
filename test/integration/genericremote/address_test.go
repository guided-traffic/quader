//go:build integration

package genericremote

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/generic"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_016_WhoIsToldAnAddressIsDecidedAtTheFetchAndKeptWithTheFile: a file fetched from a preset of the format names its address to
// every reader, one fetched from another upstream only to who manages the remote it lies in or reads its configuration. The answer stays
// with the file (remote-curation.md Q-CUR-93310): at a copy in a local repository of another project, whose maintainer reads no remote's
// configuration; at a copy written over another file; in what an overwrite sends to the trash can; after a move; and when the remote's
// upstream is a preset later. Integration, area genericremote, one replica, two files of 32 bytes, about 3 s after the stack.
func TestR_STOR_016_WhoIsToldAnAddressIsDecidedAtTheFetchAndKeptWithTheFile(t *testing.T) {
	e := newEnv(t)
	const engine, tool = "flutter_infra_release/flutter/0a1b2c/linux-x64/artifacts.zip", "tool.zip"
	e.repo("sdk", nil, map[string]any{"url": generic.FlutterStorageURL})
	e.repo("inner", nil, map[string]any{"delivery": map[string]any{"examineOnRequest": false}}) // as the API stores a generic remote
	e.st.RepositoryIn("other", "kept", "local", "generic", "{}")
	e.st.RepositoryIn("other", "released", "local", "generic", "{}")
	lead, otherLead, reader := e.st.User("lead"), e.st.User("other-lead"), e.st.User("reader")
	e.st.Member(project, lead, "maintainer")
	e.st.Member("other", otherLead, "maintainer")
	e.st.Policy("readers", []string{"read"}, []string{"sdk", "inner", "other/kept", "other/released"}, reader)
	tokens := map[string]string{}
	for name, p := range map[string]testenv.Person{"the remotes' maintainer": lead, "the copies' maintainer": otherLead, "a reader": reader} {
		tokens[name] = e.st.Token(p, scope.Scope{Inherit: true})
	}
	e.start()
	e.stub.set(storageHost, "/"+engine, answer{status: http.StatusOK, ctype: "application/zip", body: bytesOf("engine ", 32)})
	e.stub.file(tool, "application/zip", bytesOf("tool ", 32))
	served(t, "the preset's file", e.get("sdk", engine), bytesOf("engine ", 32))
	served(t, "the other upstream's file", e.get("inner", tool), bytesOf("tool ", 32))

	public, internal := generic.FlutterStorageURL+engine, e.stub.url(filesHost, "/releases/"+tool)
	// told holds the address the description of a file names to each reader, "" for none.
	told := func(what, project, repo, path string, want map[string]string) {
		t.Helper()
		for name, address := range want {
			a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+repo+"/items?path="+path, tokens[name], nil)
			var got struct{ UpstreamURL *string }
			if err := json.Unmarshal(a.Body, &got); err != nil || a.Status != http.StatusOK {
				t.Fatalf("%s for %s: %d %.300s", what, name, a.Status, a.Body)
			}
			if shown := got.UpstreamURL; (shown == nil) != (address == "") || shown != nil && *shown != address {
				t.Errorf("%s names %v to %s, want %q", what, a.JSON(t)["upstreamUrl"], name, address)
			}
		}
	}
	transfer := func(op, fromRepo, from, toRepo, to string, extra ...string) {
		t.Helper()
		body := map[string]any{"source": map[string]string{"repository": fromRepo, "path": from}, "target": map[string]string{"repository": toRepo, "path": to}}
		for _, x := range extra {
			body[x] = true
		}
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/content/"+op, e.admin, body, "Content-Type", "application/json"); a.Status != http.StatusOK {
			t.Fatalf("%s of %s: %d %.500s", op, from, a.Status, a.Body)
		}
	}
	told("the preset's file", project, "sdk", engine, map[string]string{"the remotes' maintainer": public, "a reader": public})
	told("the other upstream's file", project, "inner", tool, map[string]string{"the remotes' maintainer": internal, "a reader": ""})

	everywhere := func(address string) map[string]string {
		return map[string]string{"the copies' maintainer": address, "a reader": address}
	}
	transfer("copy", project+"/sdk", engine, "other/kept", "engine.zip")
	transfer("copy", project+"/inner", tool, "other/kept", "tool.zip")
	told("the copy of the preset's file", "other", "kept", "engine.zip", everywhere(public))
	told("the copy of the other upstream's file", "other", "kept", "tool.zip", everywhere(""))

	transfer("move", "other/kept", "engine.zip", "other/released", "engine.zip")
	told("the moved copy", "other", "released", "engine.zip", everywhere(public))

	// A copy over another file takes the answer of its source, and what it replaced keeps its own in the trash can.
	transfer("copy", project+"/inner", tool, "other/released", "engine.zip", "overwrite")
	told("the copy over the preset's file", "other", "released", "engine.zip", everywhere(""))

	e.st.MoveUpstream(e.r, e.admin, "inner", generic.FlutterStorageURL)
	told("a file from before the remote's upstream was a preset", project, "inner", tool, map[string]string{"the remotes' maintainer": internal, "a reader": ""})

	if n := e.st.Number(`SELECT count(*) FROM items WHERE path = 'engine.zip' AND trashed_at IS NOT NULL AND upstream_url = $1 AND upstream_public`, public); n != 1 {
		t.Errorf("%d trashed files keep the preset's address and its answer, want the one the copy replaced", n)
	}
}
