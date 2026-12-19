//go:build e2e

package e2e

// The datasets of the Hugging Face acceptance tests (formats/huggingface.md R-HF-051): hf and HfFileSystem of huggingface_hub, in the
// set's hf image as it is, read the test upstream's dataset t/tickets (test/hfstub) through a private remote repository, and hf uploads
// a dataset into a local repository and reads it through a virtual one over it. Each step is one thing only the client shows: the cache
// datasets--…, the X-Repo-Commit and ETags of a dataset's files, the convert ref by its encoded name, a range served to fsspec and the
// commit URL hf parses as a dataset's. hf's downloads are the commands the setup renders for the kind dataset (hf.install.dataset, Q-HF-152),
// the ones a dataset's Download panel shows. The request sequences of hf, HfFileSystem and load_dataset, the classes and the refusals are the
// integration areas' (huggingfaceremote, huggingfacelocal, huggingfacevirtual); the library datasets is in no image. What Quader served
// is read from the request counters of the serving replicas, by the format's route: a dataset's twins are named huggingface.dataset.….

import (
	"bytes"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/test/hfstub"
)

const (
	// hfDSKey names the dataset case's repositories (newHFUpEnv): its remote reads the test upstream, its local one takes the upload.
	hfDSKey = hfUpKey + "-datasets"
	// hfDSUpload is the dataset hf creates by its upload; hfDSFile is its one file, of hfDSSize bytes with a NUL in the first 512, so the
	// preupload names it LFS and hf with hf_xet uploads it by Xet (R-HF-045). It stays below the dev profile's Xet read threshold of 1 MiB,
	// so it is read back by HTTP.
	hfDSUpload = "e2e/tickets"
	hfDSFile   = "data/train.bin"
	hfDSSize   = 1 << 10
)

// The counters of a dataset's read routes.
const (
	hfDSInfo     = huggingface.RouteDataset + " GET"
	hfDSRevision = huggingface.RouteDatasetRevision + " GET"
	hfDSTree     = huggingface.RouteDatasetTree + " GET"
	hfDSFileGET  = huggingface.RouteDatasetFile + " GET"
	hfDSFileHEAD = huggingface.RouteDatasetFile + " HEAD"
)

// hfDatasetCache is a folder of a dataset in hf's cache: snapshots, by commit and path, or blobs, by the ETag of each file's HEAD.
func hfDatasetCache(id, folder string) string {
	return `"$HOME/.cache/huggingface/hub/datasets--` + strings.ReplaceAll(id, "/", "--") + "/" + folder + `"`
}

// hfRun is the script line that runs an hf command and shows its output only when it fails.
func hfRun(command string) string {
	return command + " >hf.log 2>&1 || { cat hf.log; exit 1; }\n"
}

// TestHuggingFace_R_HF_051_HfReadsADatasetAndUploadsOne: hf, by the command of the setup's snippet for a dataset (R-HF-050), downloads the
// test upstream's dataset t/tickets through a private remote
// repository into its datasets-- cache, every file in the snapshot of the commit main names and kept by the ETag Quader names, the
// listing's SHA-256 or git blob SHA-1, and again from that cache, which asks Quader
// one document and the upstream nothing; by refs/convert/parquet it downloads the conversion's commit; HfFileSystem reads the first four
// bytes of a Parquet file, PAR1, by a range; hf upload --repo-type dataset creates a dataset in the local repository by Xet and prints the
// commit's URL as a dataset's of the repository's address, and hf downloads that commit through the virtual repository by that
// repository's snippet. Every step reaches only a dataset's routes and the one shared create_repo.
//
// e2e, set huggingface: six steps of one `kubectl exec` each and two reads of the setup; the stub's dataset of four files of 46 to 825
// bytes and its conversion of three, and one file of 1 KiB written in the pod.
func TestHuggingFace_R_HF_051_HfReadsADatasetAndUploadsOne(t *testing.T) {
	start := time.Now()
	e := newHFUpEnv(t, hfDSKey)
	t.Logf("huggingface: the dataset case's repositories and token took %s", time.Since(start).Round(100*time.Millisecond))

	id := strings.TrimPrefix(hfstub.DatasetTickets, "datasets/")
	main := hfCommit(t, hfstub.DatasetTickets, hfstub.DefaultBranch)
	conv := hfCommit(t, hfstub.DatasetTickets, hfstub.ConvertParquet)
	cache := hfDatasetCache(id, "snapshots")
	fx := &hfFixture{adm: e.adm}
	// datasetDownload is the download a repository's setup writes for a dataset of the given ID (hf.install.dataset of a remote,
	// hf.install.dataset.local of a local or a virtual repository): hf download --repo-type dataset <id>.
	datasetDownload := func(t *testing.T, key, snippet, id string) string {
		t.Helper()
		line := strings.TrimSpace(hfSnippets(t, fx.setupSnippets(t, key, "hf", id, huggingface.KindDataset), snippet)[0])
		if !strings.Contains(line, "--repo-type dataset") {
			t.Fatalf("the setup of %s downloads the dataset %s as %q, without --repo-type dataset", key, id, line)
		}
		return line
	}
	download := datasetDownload(t, e.remote, "hf.install.dataset", id)

	// snapshot checks that the cache's snapshots, read by "<commit>/<path>", hold the commit's files and no other, each with the
	// listing's size and SHA-256 or git blob SHA-1.
	snapshot := func(t *testing.T, files map[string][]byte, c hfstub.Commit) {
		t.Helper()
		want := make([]string, 0, len(c.Files))
		for _, f := range c.Files {
			want = append(want, c.SHA+"/"+f.Path)
		}
		slices.Sort(want)
		if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, want) {
			t.Fatalf("the cache's snapshots hold %v, want %v", got, want)
		}
		byPath := make(map[string][]byte, len(files))
		for k, b := range files {
			byPath[strings.TrimPrefix(k, c.SHA+"/")] = b
		}
		for _, d := range hfSameAsListing(c, byPath) {
			t.Error(d)
		}
	}
	// exactly checks that Quader answered these requests of the format's routes and no other.
	exactly := func(t *testing.T, step string, served, want hfServed) {
		t.Helper()
		if served.String() != want.String() {
			t.Errorf("%s reached Quader as %s, want %s", step, served, want)
		}
	}

	home := hfHome(t, hfHF)
	t.Run("R-HF-043 hf downloads the dataset through a private remote into its datasets-- cache by the commit main names", func(t *testing.T) {
		out, served := e.hf(t, home, e.remote, nil, hfRun(download)+
			"ls "+hfDatasetCache(id, "blobs")+" | sed 's/^/blob /'\n"+hfFilesScript(cache))
		t.Logf("hf download of the dataset: %s", served)
		snapshot(t, hfFiles(t, out), main)
		var blobs, etags []string
		for line := range strings.Lines(out) {
			if b, ok := strings.CutPrefix(strings.TrimSpace(line), "blob "); ok {
				blobs = append(blobs, b)
			}
		}
		for _, f := range main.Files {
			etags = append(etags, f.ETag())
		}
		slices.Sort(blobs)
		slices.Sort(etags)
		if !slices.Equal(blobs, etags) {
			t.Errorf("hf keeps the blobs %v, want one per file named by its ETag %v", blobs, etags)
		}
		n := float64(len(main.Files))
		exactly(t, "the download", served, hfServed{hfDSRevision: 1, hfDSTree: 1, hfDSFileHEAD: n, hfDSFileGET: n})
	})

	t.Run("R-HF-043 hf downloads the dataset again from its cache: Quader answers the revision without the upstream", func(t *testing.T) {
		hfStub(t).send(t, http.MethodPost, "/-/stub/reset", nil)
		out, served := e.hf(t, home, e.remote, nil, hfRun(download)+hfFilesScript(cache))
		snapshot(t, hfFiles(t, out), main)
		exactly(t, "the second download", served, hfServed{hfDSRevision: 1})
		if n := hfStubAsked(t); n != 0 {
			t.Errorf("the second download sent %d requests to the upstream, want none: the remote keeps the revision", n)
		}
	})

	t.Run("R-HF-043 hf downloads the Parquet conversion by refs/convert/parquet", func(t *testing.T) {
		out, served := e.hf(t, "", e.remote, nil, hfRun(download+" --revision "+hfstub.ConvertParquet)+hfFilesScript(cache))
		t.Logf("hf download by %s: %s", hfstub.ConvertParquet, served)
		snapshot(t, hfFiles(t, out), conv)
		n := float64(len(conv.Files))
		exactly(t, "the download of the conversion", served, hfServed{hfDSRevision: 1, hfDSTree: 1, hfDSFileHEAD: n, hfDSFileGET: n})
	})

	// With the cache "none" fsspec returns what the answer holds, so a range the remote ignored would read the whole file.
	t.Run("R-HF-043 HfFileSystem reads a Parquet file's magic number PAR1 by a range", func(t *testing.T) {
		script := "python - <<'EOF'\nfrom huggingface_hub import HfFileSystem\n" +
			"with HfFileSystem().open('" + hfstub.DatasetTickets + "/" + hfstub.TicketsTrain + "', 'rb', cache_type='none') as f:\n" +
			"    print('read', f.size, f.read(4).hex())\nEOF\n"
		out, served := e.hf(t, "", e.remote, nil, script)
		t.Logf("HfFileSystem: %s", served)
		want := fmt.Sprintf("read %d %x", hfListed(main, hfstub.TicketsTrain).Size, "PAR1")
		if !slices.Contains(strings.Split(out, "\n"), want) {
			t.Errorf("HfFileSystem printed %q, want the line %q", tailLines(out, 10), want)
		}
		exactly(t, "HfFileSystem", served, hfServed{hfDSInfo: 1, hfDSTree: 1, hfDSFileGET: 1})
	})

	body := hfBlob(hfDSSize, 51)
	var uploaded string
	t.Run("R-HF-045 hf upload --repo-type dataset creates a dataset in a local repository by Xet and prints its commit URL", func(t *testing.T) {
		script := hfWrite("train.bin", body) + `echo "endpoint=$HF_ENDPOINT"` + "\n" +
			hfRun("hf upload --repo-type dataset "+hfDSUpload+" train.bin "+hfDSFile+" --commit-message 'tickets'") + "cat hf.log\n"
		out, served := e.hf(t, "", e.local, nil, script)
		t.Logf("hf upload of the dataset: %s", served)
		endpoint := regexp.MustCompile(`(?m)^endpoint=(\S+)$`).FindStringSubmatch(out)
		commit := regexp.MustCompile(`(\S+)/datasets/` + regexp.QuoteMeta(hfDSUpload) + `/commit/([0-9a-f]{40})\b`).FindStringSubmatch(out)
		if endpoint == nil || commit == nil || !strings.HasSuffix(commit[1], endpoint[1]) {
			t.Fatalf("hf printed no commit URL of the dataset below the repository's address:\n%s", tailLines(out, 20))
		}
		uploaded = commit[2]
		for route, want := range map[string]float64{
			huggingface.RouteRepoCreate + " POST": 1, huggingface.RouteDatasetPreupload + " POST": 1,
			huggingface.RouteDatasetCommit + " POST": 1, huggingface.RouteDatasetLFSBatch + " POST": 0,
		} {
			if served[route] != want {
				t.Errorf("Quader answered %v of %s, want %v: %s", served[route], route, want, served)
			}
		}
		if served[huggingface.RouteDatasetXetWriteToken+" GET"] < 1 || served[huggingface.RouteDatasetXetWritePost+" POST"] < 2 {
			t.Errorf("Quader answered %s, want the dataset's Xet write token, a xorb and a shard posted", served)
		}
		for route := range served {
			if !strings.HasPrefix(route, "huggingface.dataset.") && route != huggingface.RouteRepoCreate+" POST" {
				t.Errorf("the upload of a dataset reached a model's route: %s", route)
			}
		}
	})

	t.Run("R-HF-046 hf downloads the uploaded dataset through the virtual repository", func(t *testing.T) {
		if uploaded == "" {
			t.Fatal("the upload did not finish")
		}
		out, served := e.hf(t, "", e.virtual, nil, hfRun(datasetDownload(t, e.virtual, "hf.install.dataset.local", hfDSUpload))+
			hfFilesScript(hfDatasetCache(hfDSUpload, "snapshots")))
		t.Logf("hf download through the virtual repository: %s", served)
		got := hfFiles(t, out)
		if len(got) != 1 || !bytes.Equal(got[uploaded+"/"+hfDSFile], body) {
			t.Errorf("hf read %v through the virtual repository, want %s/%s as uploaded", slices.Sorted(maps.Keys(got)), uploaded, hfDSFile)
		}
		exactly(t, "the download through the virtual repository", served, hfServed{hfDSRevision: 1, hfDSTree: 1, hfDSFileHEAD: 1, hfDSFileGET: 1})
	})
	t.Logf("huggingface: the dataset case took %s", time.Since(start).Round(100*time.Millisecond))
}
