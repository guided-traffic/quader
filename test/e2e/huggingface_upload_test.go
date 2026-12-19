//go:build e2e

package e2e

// The writes of the Hugging Face acceptance tests (formats/huggingface.md R-HF-039, L3): hf of huggingface_hub uploads into a local
// repository by both write paths, makes a branch and a tag, downloads a file above huggingface.xet_read_threshold by Xet, and downloads
// through a virtual repository over the local one and a remote of the counting Hub test upstream (test/hfstub). Each step is one thing
// only the client shows: the protocol's sequences, its refusals and the codecs are the integration areas' (test/integration/
// huggingfacelocal, huggingfacevirtual, huggingfaceremote). The dev profile sets the threshold to 1 MiB (deploy/dev/values-dev.yaml), so
// the one file of 2 MiB is read by Xet and every other file of the set by plain HTTP (R-HF-008). What Quader served is read from the
// request counters of the serving replicas, by the format's route.

import (
	"bytes"
	"encoding/base64"
	"fmt"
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
	// hfUpKey names the upload case's repositories (newHFUpEnv). The writer's policy names every repository of a case that writes by the
	// glob huggingface-up*.
	hfUpKey = "huggingface-up"
	// hfWriter reads and deploys on them.
	hfWriter = "e2e-huggingface-writer"
	// hfUpModel is the model hf creates by its first upload; hfUpCache is its directory in the client's cache.
	hfUpModel = "e2e/model"
	hfUpCache = `"$HOME/.cache/huggingface/hub/models--e2e--model/snapshots"`
	// hfBigFile is the file of 2 MiB, above the dev profile's threshold of 1 MiB; its first byte is NUL, so the preupload names it LFS
	// (R-HF-023) and hf with hf_xet uploads it by Xet.
	hfBigFile = "big.bin"
	hfBigSize = 2 << 20
)

// hfUpEnv is the installation of a case that writes: the writer's token, three repositories and the environment of the setup snippets,
// per repository.
type hfUpEnv struct {
	adm   *api
	token string
	// local, remote and virtual are the repositories' keys: the virtual one's members are the local one and a remote of the test
	// upstream, its deployment target the local one.
	local, remote, virtual string
	env                    map[string]string // the snippet hf.configure.env of each repository
}

// newHFUpEnv makes a case's three repositories again, the virtual one named key and its members key-local and key-remote, which go
// with the test; key begins with hfUpKey, so the writer's policy names them.
func newHFUpEnv(t *testing.T, key string) *hfUpEnv {
	t.Helper()
	e := &hfUpEnv{adm: adminAPI(t), local: key + "-local", remote: key + "-remote", virtual: key, env: map[string]string{}}
	ensureSA(t, e.adm, hfWriter)
	ensurePolicy(t, e.adm, hfWriter, []string{hfUpKey + "*"}, [2]any{"sa:" + hfWriter, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, hfWriter, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{e.virtual, e.local, e.remote} {
		deleteRepository(t, e.adm, k)
	}
	e.create(t, map[string]any{"key": e.local, "class": "local", "format": "huggingface"})
	e.create(t, map[string]any{
		"key": e.remote, "class": "remote", "format": "huggingface",
		"remote": map[string]any{"url": "https://" + hfStubHost(t) + "/"},
	})
	e.create(t, map[string]any{
		"key": e.virtual, "class": "virtual", "format": "huggingface",
		"virtual": map[string]any{"members": []string{e.local, e.remote}, "deployTarget": e.local},
	})
	hfReadableOnEveryReplica(t, e.token, e.local, e.remote, e.virtual)
	fx := &hfFixture{adm: e.adm}
	for _, k := range []string{e.local, e.remote, e.virtual} {
		e.env[k] = hfSnippets(t, fx.setupSnippets(t, k, "hf", hfUpModel, ""), "hf.configure.env")[0]
	}
	return e
}

// create makes a repository of the case; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first (cleanups run last in, first out).
func (e *hfUpEnv) create(t *testing.T, body map[string]any) {
	t.Helper()
	key, _ := body["key"].(string)
	var r reply
	waitFor(t, "the repository "+key+" to be created", time.Minute, time.Second, func() bool {
		r = e.adm.do(http.MethodPost, reposRoute, body)
		return r.Status != 409
	})
	r.want(t, "create "+key, 201)
	t.Cleanup(func() { deleteRepository(t, e.adm, key) })
}

// hf runs a script in a home with the environment of the repository's setup and the writer's token, and returns what it printed and what
// Quader answered meanwhile. hf's own output is shown only on a failure.
func (e *hfUpEnv) hf(t *testing.T, home, key string, extra []string, script string) (string, hfServed) {
	t.Helper()
	setup, ok := e.env[key]
	if !ok {
		t.Fatalf("%s is no repository of the case: without its setup hf would ask huggingface.co", key)
	}
	before := hfServedNow(t)
	env := append([]string{"QUADER_TOKEN=" + e.token}, extra...)
	out := hfMust(t, hfHF, home, env, "set -e\n"+setup+script)
	return out, hfServedNow(t).since(t, before)
}

// tree is the listing of a revision of the model, as the writer reads it from the local repository: the size and the identity of each
// file by its path (the SHA-256 of an LFS file, the git blob SHA-1 of a file in git).
func (e *hfUpEnv) tree(t *testing.T, rev string) map[string]string {
	t.Helper()
	var entries []struct {
		Type string `json:"type"`
		Path string `json:"path"`
		OID  string `json:"oid"`
		Size int64  `json:"size"`
		LFS  *struct {
			OID string `json:"oid"`
		} `json:"lfs"`
	}
	newAPI(t).withToken(e.token).get(hfRepoPath(e.local)+"/api/models/"+hfUpModel+"/tree/"+rev+"?recursive=true").
		want(t, "the tree of "+rev, 200).JSON(t, &entries)
	out := map[string]string{}
	for _, f := range entries {
		if f.Type != "file" {
			continue
		}
		id := "git " + f.OID
		if f.LFS != nil {
			id = "lfs " + f.LFS.OID
		}
		out[f.Path] = fmt.Sprintf("%s %d", id, f.Size)
	}
	return out
}

// hfWrite is the script line that writes a file of the given bytes below the home: the bytes travel in base64.
func hfWrite(path string, b []byte) string {
	return "mkdir -p \"$(dirname " + shellQuoteWord(path) + ")\" && printf %s " + shellQuoteWord(base64.StdEncoding.EncodeToString(b)) +
		" | base64 -d >" + shellQuoteWord(path) + "\n"
}

// hfBlob is a binary file of n bytes with a NUL in its first 512 (the preupload names it LFS, R-HF-023), the same in every run.
func hfBlob(n int, seed byte) []byte {
	b := make([]byte, n)
	x := uint32(seed) + 1
	for i := range b {
		x = x*1664525 + 1013904223
		b[i] = byte(x >> 24)
	}
	b[0] = 0
	return b
}

// TestHuggingFace_R_HF_039_HfUploadsBranchesAndReadsByXetAndThroughAVirtual: hf uploads a model into a local repository without hf_xet
// (LFS batch) and with it (Xet), each read back; `hf upload --revision dev` creates the branch dev and `hf repos tag create` a tag on it,
// read back by the tag; `hf download` of the 2 MiB file is served by Xet; and hf downloads through the virtual repository the local
// member's model and the remote member's.
//
// e2e, set huggingface: seven hf commands in five `kubectl exec`; files of 0.2 to 4 KiB and one of 2 MiB.
func TestHuggingFace_R_HF_039_HfUploadsBranchesAndReadsByXetAndThroughAVirtual(t *testing.T) {
	start := time.Now()
	e := newHFUpEnv(t, hfUpKey)
	t.Logf("huggingface: the upload case's repositories and token took %s", time.Since(start).Round(100*time.Millisecond))

	config := []byte(`{"architectures": ["E2EModel"], "hidden_size": 8, "model_type": "e2e"}` + "\n")
	weights := hfBlob(4<<10, 1)
	notes := []byte("dev notes of the e2e model\n")
	nameOf := func(cache map[string][]byte, path string) []byte {
		for k, b := range cache {
			if strings.HasSuffix(k, "/"+path) {
				return b
			}
		}
		return nil
	}

	t.Run("R-HF-028 hf without hf_xet uploads by the LFS batch into a local repository, and reads the model back", func(t *testing.T) {
		home := hfHome(t, hfHF)
		script := hfWrite("m/config.json", config) + hfWrite("m/weights.bin", weights) +
			"HF_HUB_DISABLE_XET=1 hf upload " + hfUpModel + " m . --commit-message 'by LFS' >hf.log 2>&1 || { cat hf.log; exit 1; }\n" +
			"hf download " + hfUpModel + " >>hf.log 2>&1 || { cat hf.log; exit 1; }\n" + hfFilesScript(hfUpCache)
		out, served := e.hf(t, home, e.local, nil, script)
		t.Logf("hf upload and download by LFS: %s", served)
		got := hfFiles(t, out)
		if len(got) != 2 || !bytes.Equal(nameOf(got, "config.json"), config) || !bytes.Equal(nameOf(got, "weights.bin"), weights) {
			t.Errorf("hf read back %v, want config.json and weights.bin as uploaded", slices.Sorted(maps.Keys(got)))
		}
		for route, want := range map[string]float64{
			huggingface.RouteRepoCreate + " POST": 1, huggingface.RouteCommit + " POST": 1, huggingface.RouteLFSBatch + " POST": 1,
			huggingface.RouteLFSObject + " PUT": 1,
		} {
			if served[route] != want {
				t.Errorf("Quader answered %v of %s, want %v: %s", served[route], route, want, served)
			}
		}
		if served[huggingface.RouteXetWriteToken+" GET"] != 0 {
			t.Errorf("hf with HF_HUB_DISABLE_XET=1 asked for a Xet write token: %s", served)
		}
	})

	var bigSHA string
	t.Run("R-HF-030 hf with hf_xet uploads the file of 2 MiB by Xet", func(t *testing.T) {
		home := hfHome(t, hfHF)
		// The pod writes the file by hfBlob's generator: 2 MiB do not fit an argument list.
		script := "python - <<'EOF'\nb = bytearray(" + fmt.Sprint(hfBigSize) + ")\nx = 40\nfor i in range(len(b)):\n" +
			"    x = (x * 1664525 + 1013904223) & 0xffffffff\n    b[i] = x >> 24\nb[0] = 0\nopen('" + hfBigFile + "', 'wb').write(b)\nEOF\n" +
			"sha256sum " + hfBigFile + "\n" +
			"hf upload " + hfUpModel + " " + hfBigFile + " " + hfBigFile + " --commit-message 'by Xet' >hf.log 2>&1 || { cat hf.log; exit 1; }\n"
		out, served := e.hf(t, home, e.local, nil, script)
		t.Logf("hf upload by Xet: %s", served)
		bigSHA = sha256Hex(hfBlob(hfBigSize, 39))
		if !strings.Contains(out, bigSHA+"  "+hfBigFile) {
			t.Fatalf("the pod wrote another file than the test's of 2 MiB (SHA-256 %s):\n%s", bigSHA, tailLines(out, 10))
		}
		if served[huggingface.RouteXetWriteToken+" GET"] < 1 || served[huggingface.RouteXetWritePost+" POST"] < 2 || served[huggingface.RouteLFSBatch+" POST"] != 0 {
			t.Errorf("Quader answered %s, want a Xet write token, a xorb and a shard posted, and no LFS batch", served)
		}
		if served[huggingface.RouteCommit+" POST"] != 1 {
			t.Errorf("Quader answered %v commits, want 1: %s", served[huggingface.RouteCommit+" POST"], served)
		}
		if got, want := e.tree(t, "main")[hfBigFile], fmt.Sprintf("lfs %s %d", bigSHA, hfBigSize); got != want {
			t.Errorf("main lists %s as %q, want %q", hfBigFile, got, want)
		}
	})

	t.Run("R-HF-026 hf upload --revision dev creates the branch dev, a tag goes on it, and hf reads the file by the tag", func(t *testing.T) {
		home := hfHome(t, hfHF)
		script := hfWrite("notes.txt", notes) +
			"hf upload " + hfUpModel + " notes.txt notes.txt --revision dev --commit-message 'on dev' >hf.log 2>&1 || { cat hf.log; exit 1; }\n" +
			"hf repos tag create " + hfUpModel + " v1 --revision dev >>hf.log 2>&1 || { cat hf.log; exit 1; }\n" +
			"rm -rf .cache\nhf download " + hfUpModel + " notes.txt --revision v1 >>hf.log 2>&1 || { cat hf.log; exit 1; }\n" + hfFilesScript(hfUpCache)
		out, served := e.hf(t, home, e.local, nil, script)
		t.Logf("hf upload --revision dev, tag, download by the tag: %s", served)
		if got := hfFiles(t, out); len(got) != 1 || !bytes.Equal(nameOf(got, "notes.txt"), notes) {
			t.Errorf("hf read %v by the tag v1, want notes.txt as uploaded", slices.Sorted(maps.Keys(got)))
		}
		if served[huggingface.RouteBranchCreate+" POST"] != 1 || served[huggingface.RouteTagCreate+" POST"] != 1 {
			t.Errorf("Quader answered %s, want one branch and one tag created", served)
		}
		if _, ok := e.tree(t, "main")["notes.txt"]; ok {
			t.Error("main lists notes.txt, which only dev holds")
		}
		if got := e.tree(t, "v1")["notes.txt"]; got == "" {
			t.Error("the tag v1 lists no notes.txt")
		}
	})

	t.Run("R-HF-034 hf downloads the file of 2 MiB by Xet", func(t *testing.T) {
		if bigSHA == "" {
			t.Fatal("the upload by Xet did not finish")
		}
		out, served := e.hf(t, "", e.local, nil, "hf download "+hfUpModel+" "+hfBigFile+" >hf.log 2>&1 || { cat hf.log; exit 1; }\n"+
			"cd "+hfUpCache+" && sha256sum */"+hfBigFile+"\n")
		t.Logf("hf download by Xet: %s", served)
		if !strings.Contains(out, bigSHA+"  ") {
			t.Errorf("the file in the cache is not the uploaded one (SHA-256 %s):\n%s", bigSHA, tailLines(out, 10))
		}
		if served[huggingface.RouteXetReadToken+" GET"] < 1 || served[huggingface.RouteXetRecon+" GET"] < 1 || served[huggingface.RouteXetXorb+" GET"] < 1 {
			t.Errorf("Quader answered %s, want a Xet read token, a reconstruction and a xorb's range", served)
		}
		if served[hfFileGET] != 0 {
			t.Errorf("hf fetched the file by a GET of resolve: %s", served)
		}
	})

	t.Run("R-HF-035 hf downloads through a virtual repository its local member's model and its remote member's", func(t *testing.T) {
		tiny := hfCommit(t, hfstub.ModelTiny, hfstub.DefaultBranch)
		out, served := e.hf(t, "", e.virtual, nil, "hf download "+hfUpModel+" config.json >hf.log 2>&1 || { cat hf.log; exit 1; }\n"+
			"hf download "+hfstub.ModelTiny+" config.json >>hf.log 2>&1 || { cat hf.log; exit 1; }\n"+
			hfFilesScript(`"$HOME/.cache/huggingface/hub"`))
		t.Logf("hf download through the virtual repository: %s", served)
		got := hfFiles(t, out)
		var local, remote []byte
		for k, b := range got {
			switch {
			case strings.HasPrefix(k, "models--e2e--model/snapshots/"):
				local = b
			case strings.HasPrefix(k, "models--t--tiny/snapshots/"+tiny.SHA+"/"):
				remote = b
			}
		}
		if !bytes.Equal(local, config) {
			t.Errorf("the local member's config.json read through the virtual repository is %q, want %q", local, config)
		}
		for _, d := range hfSameAsListing(tiny, map[string][]byte{"config.json": remote}) {
			t.Errorf("the remote member's model read through the virtual repository: %s", d)
		}
		if served[hfFileGET] != 2 {
			t.Errorf("Quader answered %v GETs of resolve, want one for each model: %s", served[hfFileGET], served)
		}
	})
	t.Logf("huggingface: the upload case took %s", time.Since(start).Round(100*time.Millisecond))
}
