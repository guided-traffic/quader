//go:build e2e

package e2e

// The downloads of the Hugging Face acceptance tests (formats/huggingface.md R-HF-017): hf of huggingface_hub and llama.cpp's llama-cli,
// each with the environment the repository's setup snippets render (R-HF-013), download models of the counting Hub test upstream
// (test/hfstub, deploy/dev/hfstub.yaml) through a remote repository. Each step runs once; what the upstream's protocol does in between
// (redirects, the listing's pages, the Xet signals, a wrong byte) is the integration area's (test/integration/huggingfaceremote). Every file
// a client wrote is compared with the commit's listing of the test upstream, and what reached Quader is read from the request counters of
// the serving replicas: the routes are the format's (internal/formats/huggingface).

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/test/hfstub"
)

const (
	// hfRemoteRepo is the private remote repository of the hf case: every request carries the reader's token (HF_TOKEN).
	hfRemoteRepo = "huggingface-remote"
	// hfLlamaCppRepo is the private remote repository of the llama.cpp case: llama.cpp sends the reader's token in the Hub's spelling,
	// which the setup's HF_TOKEN holds (R-HF-009).
	hfLlamaCppRepo = "huggingface-llamacpp"
	// hfFileGET and hfFileHEAD are the counters of resolve, the route of a file.
	hfFileGET  = huggingface.RouteFile + " GET"
	hfFileHEAD = huggingface.RouteFile + " HEAD"
)

// TestHuggingFace_R_HF_001_HfDownloadsAModelAndAFileAndAgainFromItsCache: hf downloads the stub's model of four files whole, then one file
// of it in a home of its own, and that file again from its cache; the environment is the setup's (R-HF-013). The client has hf_xet
// installed: every file reaches it by a GET of resolve, so no Xet signal led it elsewhere (R-HF-008). The second download of the one file
// sends a HEAD of resolve and nothing else of the format's routes, and Quader answers it from the stored listing without asking the
// upstream (R-HF-006). A download by a former name of the model follows Quader's redirect and holds the same file at the same commit (R-HF-002).
//
// e2e, set huggingface: four `hf download` of a model of four files of 1.5 KB; about 13 seconds beyond the fixture.
func TestHuggingFace_R_HF_001_HfDownloadsAModelAndAFileAndAgainFromItsCache(t *testing.T) {
	fx := hfFx(t)
	fx.remoteRepo(t, hfRemoteRepo)
	model := hfCommit(t, hfstub.ModelTiny, hfstub.DefaultBranch)
	steps := hfSnippets(t, fx.setupSnippets(t, hfRemoteRepo, "hf", hfstub.ModelTiny, ""), "hf.configure.env", "hf.install")
	env, install := steps[0], steps[1]
	if !strings.Contains(env, "HF_ENDPOINT=") || !strings.Contains(env, "HF_TOKEN=") {
		t.Fatalf("the hf setup of the private %s does not set HF_ENDPOINT and HF_TOKEN:\n%s", hfRemoteRepo, env)
	}
	token := []string{"QUADER_TOKEN=" + fx.token}
	start := time.Now()

	// download runs a download in a home and returns the files of the model's snapshots in the client's cache, by "<commit>/<path>", and
	// what Quader answered; the cache holds one model, under the name the client asked for. What hf prints is its own (a path in one output format, a table in another) and is shown only on a failure.
	download := func(t *testing.T, home, command string) (map[string][]byte, hfServed) {
		t.Helper()
		before := hfServedNow(t)
		out := hfMust(t, hfHF, home, token, "set -e\n"+env+strings.TrimSpace(command)+" >\"$HOME/hf.log\" 2>&1 || { cat \"$HOME/hf.log\"; exit 1; }\n"+
			hfFilesScript(`"$HOME"/.cache/huggingface/hub/models--*/snapshots`))
		return hfFiles(t, out), hfServedNow(t).since(t, before)
	}
	// same checks that the cache holds the files, the model's at the commit main names, in the snapshot of that commit and no other.
	same := func(t *testing.T, files map[string][]byte, want ...string) {
		t.Helper()
		wantKeys := make([]string, 0, len(want))
		for _, w := range want {
			wantKeys = append(wantKeys, model.SHA+"/"+w)
		}
		if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, slices.Sorted(slices.Values(wantKeys))) {
			t.Fatalf("the cache's snapshots hold %v, want %v", got, slices.Sorted(slices.Values(wantKeys)))
		}
		byPath := make(map[string][]byte, len(files))
		for k, b := range files {
			byPath[strings.TrimPrefix(k, model.SHA+"/")] = b
		}
		for _, d := range hfSameAsListing(model, byPath) {
			t.Error(d)
		}
	}

	t.Run("R-HF-001 R-HF-008 hf downloads the model whole, every file by a GET of resolve", func(t *testing.T) {
		var all []string
		for _, f := range model.Files {
			all = append(all, f.Path)
		}
		files, served := download(t, hfHome(t, hfHF), install)
		same(t, files, all...)
		if served[hfFileGET] != float64(len(all)) {
			t.Errorf("Quader answered %v GETs of resolve for the %d files of the model, want one each; it answered %s", served[hfFileGET], len(all), served)
		}
		t.Logf("hf: the whole model: %s", served)
	})

	t.Run("R-HF-002 hf downloads a file by a former name of the model", func(t *testing.T) {
		former := strings.Replace(strings.TrimSpace(install), hfstub.ModelTiny, hfstub.MovedModel, 1) + " config.json"
		files, _ := download(t, hfHome(t, hfHF), former)
		same(t, files, "config.json")
	})

	home := hfHome(t, hfHF)
	one := strings.TrimSpace(install) + " config.json"
	t.Run("R-HF-001 hf downloads one file of the model", func(t *testing.T) {
		files, served := download(t, home, one)
		same(t, files, "config.json")
		if served[hfFileGET] != 1 {
			t.Errorf("Quader answered %v GETs of resolve for one file, want 1; it answered %s", served[hfFileGET], served)
		}
		t.Logf("hf: one file: %s", served)
	})

	t.Run("R-HF-006 hf takes the file again from its cache, and only its HEAD reaches Quader", func(t *testing.T) {
		hfStub(t).send(t, http.MethodPost, "/-/stub/reset", nil)
		files, served := download(t, home, one)
		same(t, files, "config.json")
		if want := (hfServed{hfFileHEAD: 1}); served.String() != want.String() {
			t.Errorf("the second download of one file reached Quader as %s, want %s: the client's cache answers the file", served, want)
		}
		if n := hfStubAsked(t); n != 0 {
			t.Errorf("the second download sent %d requests to the upstream, want none: the HEAD is answered from the stored listing (R-HF-006)", n)
		}
	})
	t.Logf("huggingface: the hf cases took %s beyond the fixture of the set", time.Since(start).Round(100*time.Millisecond))
}

// TestHuggingFace_R_HF_006_LlamaCppDownloadsAGGUFIntoItsCache: llama-cli -hf, with the environment the setup renders (R-HF-013), downloads
// the stub's GGUF model through a private remote repository: llama.cpp sends a token only in the Hub's own form, and the setup's HF_TOKEN
// is the reader's token in the Hub's spelling, which every route of the format reads (R-HF-009). The file lies in its cache in the
// directory of the commit main names, with the listing's SHA-256, fetched by one HEAD and one GET of resolve. The stub's GGUF is a header
// without tensors, so loading it fails by design: the step ends with llama-cli's exit status 1 and "failed to load model" for the file in the cache, which is pinned here, so that
// a client that stopped before the download, or one that loaded something else, fails the test.
//
// e2e, set huggingface: one `llama-cli -hf` of a GGUF of 112 bytes; about 3 seconds beyond the fixture.
func TestHuggingFace_R_HF_006_LlamaCppDownloadsAGGUFIntoItsCache(t *testing.T) {
	fx := hfFx(t)
	fx.remoteRepo(t, hfLlamaCppRepo)
	model := hfCommit(t, hfstub.ModelGGUF, hfstub.DefaultBranch)
	snippets := fx.setupSnippets(t, hfLlamaCppRepo, "llama.cpp", hfstub.ModelGGUF, "")
	steps := hfSnippets(t, snippets, "llama.cpp.configure.env", "llama.cpp.install")
	if !strings.Contains(steps[0], "MODEL_ENDPOINT=") || !strings.Contains(steps[0], "HF_TOKEN=") {
		t.Fatalf("the llama.cpp setup of the private %s does not set MODEL_ENDPOINT and HF_TOKEN:\n%s", hfLlamaCppRepo, steps[0])
	}
	cache := `"$HOME/.cache/huggingface/hub/models--t--tiny-gguf/snapshots"`
	script := "set +e\n" + steps[0] + strings.TrimSpace(steps[1]) + " </dev/null >llama.log 2>&1\necho \"exit=$?\"\ncat llama.log\n" + hfFilesScript(cache)

	before := hfServedNow(t)
	out := hfMust(t, hfLlamaCpp, "", []string{"QUADER_TOKEN=" + fx.token}, script)
	served := hfServedNow(t).since(t, before)
	t.Logf("llama.cpp: %s", served)

	t.Run("R-HF-006 llama.cpp's -hf writes the GGUF of the commit main names into its cache", func(t *testing.T) {
		files := hfFiles(t, out)
		path := model.SHA + "/" + hfstub.GGUFFile
		if _, ok := files[path]; !ok || len(files) != 1 {
			t.Fatalf("llama.cpp's cache holds %v, want %s only:\n%s", slices.Sorted(maps.Keys(files)), path, tailLines(out, 30))
		}
		for _, d := range hfSameAsListing(model, map[string][]byte{hfstub.GGUFFile: files[path]}) {
			t.Error(d)
		}
		if served[hfFileGET] != 1 || served[hfFileHEAD] != 1 {
			t.Errorf("Quader answered %s, want one HEAD and one GET of resolve", served)
		}
	})

	t.Run("R-HF-017 llama-cli ends with exit status 1 because the stub's GGUF has no tensors to load", func(t *testing.T) {
		if !strings.Contains(out, "exit=1\n") || !strings.Contains(out, "failed to load model") ||
			!strings.Contains(out, "/models--t--tiny-gguf/snapshots/"+model.SHA+"/"+hfstub.GGUFFile) {
			t.Errorf("llama-cli did not end as pinned (exit status 1, \"failed to load model\" for the file of its cache):\n%s", tailLines(out, 30))
		}
		for line := range strings.Lines(out) {
			if strings.Contains(line, "failed to load model") {
				t.Logf("llama-cli: %s", strings.TrimSpace(line))
			}
		}
	})
}
