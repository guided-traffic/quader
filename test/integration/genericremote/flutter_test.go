//go:build integration

package genericremote

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/generic"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// storageHost is the host of the preset flutter-sdk; the replica reaches the stub under it (tenv.dial).
const storageHost = "storage.googleapis.com"

// Integration, area genericremote: the preset flutter-sdk against the stub at the preset's own address (R-GENERIC-026, R-GENERIC-031,
// Q-GENERIC-11750). The connection test asks the preset's probe, a file of the storage is fetched once for two downloads, one of them
// anonymous, and the client setup names the repository's address once anonymous callers read it. One replica, two files of at most 64 bytes.
func TestR_GENERIC_026_TheFlutterPreset(t *testing.T) {
	e := newEnv(t)
	e.start()
	const releases, engine = "flutter_infra_release/releases/releases_linux.json", "flutter_infra_release/flutter/0a1b2c/linux-x64/artifacts.zip"
	body := bytesOf("engine ", 64)
	e.stub.set(storageHost, "/"+releases, answer{status: http.StatusOK, ctype: "application/json", body: []byte(`{"releases":[]}`)})
	e.stub.set(storageHost, "/"+engine, answer{status: http.StatusOK, ctype: "application/zip", body: body})
	const repos = "/api/v1/projects/" + project + "/repositories"
	remote := map[string]any{"url": generic.FlutterStorageURL}
	api := func(status int, method, path string, body any, header ...string) testenv.Answer {
		t.Helper()
		a := e.st.Do(e.r, method, path, e.admin, body, header...)
		if a.Status != status {
			t.Fatalf("%s %s = %d %.500s, want %d", method, path, a.Status, a.Body, status)
		}
		return a
	}

	tested := api(http.StatusOK, http.MethodPost, "/api/v1/projects/"+project+"/upstream-tests", map[string]any{"format": "generic", "remote": remote})
	_, done, _ := strings.Cut(string(tested.Body), "event: done\ndata: ")
	var res struct{ Passed bool }
	if err := json.Unmarshal([]byte(strings.SplitN(done, "\n", 2)[0]), &res); err != nil || !res.Passed || e.stub.counts.Snapshot().Requests(http.MethodGet, "/"+releases) != 1 {
		t.Errorf("the connection test of the preset: %v %.500s, want it passed after one GET of %s", err, tested.Body, releases)
	}

	api(http.StatusCreated, http.MethodPost, repos, map[string]any{"key": "flutter", "class": "remote", "format": "generic", "remote": remote})
	served(t, "the first GET", e.get("flutter", engine), body)

	const setup = repos + "/flutter/client-setup?client=curl&credentials="
	const line = "export FLUTTER_STORAGE_BASE_URL=http://quader.test/files/" + project + "/flutter\n"
	if a := api(http.StatusOK, http.MethodGet, setup+"env", nil); strings.Contains(string(a.Body), "FLUTTER_STORAGE_BASE_URL") {
		t.Errorf("the setup of a repository that asks for a token has the line the SDK cannot use: %s", a.Body)
	}
	api(http.StatusOK, http.MethodPut, "/api/v1/projects/"+project+"/visibility", map[string]any{"level": "public"}, "If-Match", "*")
	api(http.StatusOK, http.MethodPatch, repos+"/flutter", map[string]any{"visibility": map[string]any{"artifacts": "public"}},
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
	anonymous := func() testenv.Answer {
		return e.st.Do(e.r, http.MethodGet, "/files/"+project+"/flutter/"+engine, "", nil)
	}
	testenv.WaitFor(t, "an anonymous caller to read the repository", 10*time.Second, func() bool { return anonymous().Status == http.StatusOK })
	served(t, "the SDK's GET without a token", anonymous(), body)
	if n := e.stub.counts.Snapshot().Requests(http.MethodGet, "/"+engine); n != 1 {
		t.Errorf("the stub was asked for the file %d times, want once", n)
	}
	for _, credentials := range []string{"env", "none"} {
		a := api(http.StatusOK, http.MethodGet, setup+credentials, nil)
		var got struct {
			Snippets []struct{ ID, Content string }
		}
		if err := json.Unmarshal(a.Body, &got); err != nil {
			t.Fatal(err)
		}
		found := ""
		for _, s := range got.Snippets {
			if s.ID == "curl.configure.flutter" {
				found = s.Content
			}
		}
		if found != line {
			t.Errorf("credentials=%s: the line is %q, want %q", credentials, found, line)
		}
	}
}
