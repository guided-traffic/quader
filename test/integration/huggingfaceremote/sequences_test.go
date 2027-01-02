//go:build integration

package huggingfaceremote

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/hfstub"
)

// step is one request of a recorded client sequence as it reaches Quader, and what the client must receive.
type step struct {
	method, path string
	status       int
	code         string // X-Error-Code, "" for none
}

// transformers is the request sequence of transformers 5.7.0 for AutoConfig and AutoTokenizer of a model with a fast tokenizer,
// recorded against the stub on 2026-12-11 and replayed as it reaches Quader: Quader answers the HEAD of resolve itself, so the client's
// GET goes to the same URL without the upstream's resolve-cache hop. The optional files and additional_chat_templates are absent: 404
// EntryNotFound, which the client caches as an absence.
var transformers = []step{
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/config.json", http.StatusOK, ""},
	{http.MethodGet, hfstub.ModelTiny + "/resolve/main/config.json", http.StatusOK, ""},
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/config.json", http.StatusOK, ""},
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/tokenizer_config.json", http.StatusOK, ""},
	{http.MethodGet, hfstub.ModelTiny + "/resolve/main/tokenizer_config.json", http.StatusOK, ""},
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/tokenizer_config.json", http.StatusOK, ""},
	{http.MethodGet, "api/models/" + hfstub.ModelTiny + "/tree/main/additional_chat_templates?recursive=false&expand=false", http.StatusNotFound, "EntryNotFound"},
	{http.MethodGet, "api/models/" + hfstub.ModelTiny + "/tree/main?recursive=true&expand=false", http.StatusOK, ""},
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/tokenizer.json", http.StatusOK, ""},
	{http.MethodGet, hfstub.ModelTiny + "/resolve/main/tokenizer.json", http.StatusOK, ""},
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/tokenizer.model", http.StatusNotFound, "EntryNotFound"},
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/added_tokens.json", http.StatusNotFound, "EntryNotFound"},
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/special_tokens_map.json", http.StatusNotFound, "EntryNotFound"},
	{http.MethodHead, hfstub.ModelTiny + "/resolve/main/chat_template.jinja", http.StatusNotFound, "EntryNotFound"},
}

// gated is huggingface_hub's download of a gated model as it reaches Quader. Against the Hub, recorded in the same run, the client sent
// two HEADs of config.json and raised GatedRepoError on the 401. Quader reads the commit's listing for the HEAD, and the Hub masks its
// digests for a caller without access: the HEAD is refused as the Hub refuses it, and a GET without a HEAD before it too.
var gated = []step{
	{http.MethodHead, hfstub.ModelGated + "/resolve/main/config.json", http.StatusForbidden, "GatedRepo"},
	{http.MethodHead, hfstub.ModelGated + "/resolve/main/config.json", http.StatusForbidden, "GatedRepo"},
	{http.MethodGet, hfstub.ModelGated + "/resolve/main/config.json", http.StatusForbidden, "GatedRepo"},
}

// ranged is a step that reads a part of a file, as HfFileSystem and a streaming load_dataset read a Parquet file: the Range it sends
// ("0-824") and the bytes the answer must hold. A step without a range checks no body.
type ranged struct {
	step
	rng  string
	part []byte
}

// replay sends a sequence and checks each answer: its status, its X-Error-Code, X-Repo-Commit on every answer of a file (an absent one
// included) and a Hub error body on a refused GET.
func (e *tenv) replay(t *testing.T, repo string, seq []step, commit string) {
	t.Helper()
	parts := make([]ranged, len(seq))
	for i, s := range seq {
		parts[i] = ranged{step: s}
	}
	e.replayParts(t, repo, parts, commit)
}

// replayParts is replay of steps that may read a part of a file: a part answers 206 with the commit and the bytes of the range.
func (e *tenv) replayParts(t *testing.T, repo string, seq []ranged, commit string) {
	t.Helper()
	r := e.st.Replicas()[0]
	for i, s := range seq {
		var hdr []string
		if s.rng != "" {
			hdr = []string{"Range", "bytes=" + s.rng}
		}
		a := e.do(r, s.method, repo, s.path, hdr...)
		if a.Status != s.status || errorCode(a) != s.code {
			t.Errorf("step %d %s %s: %d %q, want %d %q: %s", i+1, s.method, s.path, a.Status, errorCode(a), s.status, s.code, a.Body)
			continue
		}
		if commit != "" && (a.Status == http.StatusOK || a.Status == http.StatusPartialContent || s.code == "EntryNotFound") &&
			a.Header.Get("X-Repo-Commit") != commit {
			t.Errorf("step %d %s %s: X-Repo-Commit %q, want %s", i+1, s.method, s.path, a.Header.Get("X-Repo-Commit"), commit)
		}
		if a.Status >= 400 && s.method == http.MethodGet && hubError(a.Body) == "" {
			t.Errorf("step %d %s %s: no Hub error body: %s", i+1, s.method, s.path, a.Body)
		}
		if s.rng != "" && (!bytes.Equal(a.Body, s.part) || !strings.HasPrefix(a.Header.Get("Content-Range"), "bytes "+s.rng+"/")) {
			t.Errorf("step %d %s %s: %d bytes of the range %s, Content-Range %q", i+1, s.method, s.path, len(a.Body), s.rng, a.Header.Get("Content-Range"))
		}
	}
}

// TestR_HF_010_RecordedClientSequencesMeetTheHubsAnswers replays the recorded sequences through a remote: transformers' loading of a
// model, whose absent optional files answer 404 EntryNotFound with the commit and whose listing is fetched once; huggingface_hub's
// download of a gated model, which ends with 403 GatedRepo whether the remote is anonymous or its account has not accepted (the Hub
// masks the listing for both, its answer on 2027-01-02); and an unknown model of an anonymous remote,
// which the live Hub answers 401 without X-Error-Code and Quader 404 RepoNotFound. Integration, shard c; four files of a few hundred
// bytes.
func TestR_HF_010_RecordedClientSequencesMeetTheHubsAnswers(t *testing.T) {
	e := newEnv(t, nil)
	e.start()
	c := e.commit(hfstub.ModelTiny, "main")

	t.Run("transformers", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		e.replay(t, repo, transformers, c.SHA)
		counts := e.stub.Counts()
		if n := counts.OfKind(hfstub.KindTree, ""); n != 1 {
			t.Errorf("%d listings fetched, want one", n)
		}
		if n := counts.OfKind(hfstub.KindResolve, http.MethodHead); n != 0 {
			t.Errorf("%d HEADs forwarded upstream", n)
		}
	})
	t.Run("gated, anonymous remote", func(t *testing.T) {
		e := e.at(t)
		e.replay(t, e.fresh(), gated, "")
	})
	t.Run("gated, an account that has not accepted", func(t *testing.T) {
		e := e.at(t)
		e.stub.SetMode(hfstub.Mode{Unaccepted: []string{hfstub.ModelGated}})
		defer e.stub.SetMode(hfstub.Mode{})
		e.replay(t, rToken, gated, "")
	})
	t.Run("unknown model, anonymous remote", func(t *testing.T) {
		e := e.at(t)
		e.replay(t, e.fresh(), []step{
			{http.MethodGet, "api/models/t/unknown/revision/main", http.StatusNotFound, "RepoNotFound"},
			{http.MethodHead, "t/unknown/resolve/main/config.json", http.StatusNotFound, "RepoNotFound"},
		}, "")
	})
}

// The recorded sequences of a dataset's clients (formats/huggingface.md R-HF-043, R-HF-051): hf download --repo-type dataset and
// HfFileSystem of huggingface_hub 2.7.0, under pandas' read_parquet("hf://datasets/…"), and load_dataset of datasets 5.2.0, run on
// 2026-12-19 against a stand-in that answered as the spec says and logged every request, replayed for t/tickets as they reach Quader. The
// HEADs and GETs of hf download come from its threads, in the order recorded. Left out: hf's GET api/agent-harnesses, sent without the
// token and its answer ignored, and load_dataset's GET of the viewer's info at datasets-server.<host>, which never reaches Quader (H-4300)
// and whose failure the library falls back from.

const ticketsID = "t/tickets"

// dsFile is the path of a file of the dataset at a revision, dsAPI of a document below api/datasets/t/tickets.
func dsFile(rev, p string) string { return hfstub.DatasetTickets + "/resolve/" + rev + "/" + p }
func dsAPI(p string) string       { return "api/datasets/" + ticketsID + p }

// found is a step the remote answers 200, absent one it answers 404 EntryNotFound with the commit, part a range of a file.
func found(method, path string) ranged { return ranged{step: step{method, path, http.StatusOK, ""}} }

func absent(method, path string) ranged {
	return ranged{step: step{method, path, http.StatusNotFound, "EntryNotFound"}}
}

func part(path, rng string, b []byte) ranged {
	return ranged{step: step{http.MethodGet, path, http.StatusPartialContent, ""}, rng: rng, part: b}
}

// hfDownload is hf download --repo-type dataset t/tickets of main, whose commit is c, into an empty cache.
func hfDownload(c string) []ranged {
	return []ranged{
		found(http.MethodGet, dsAPI("/revision/main")),
		found(http.MethodGet, dsAPI("/tree/"+c+"?recursive=true&expand=false")),
		found(http.MethodHead, dsFile(c, hfstub.TicketsTrain)), found(http.MethodHead, dsFile(c, hfstub.TicketsTest)),
		found(http.MethodHead, dsFile(c, ".gitattributes")), found(http.MethodHead, dsFile(c, "README.md")),
		found(http.MethodGet, dsFile(c, ".gitattributes")), found(http.MethodGet, dsFile(c, hfstub.TicketsTest)),
		found(http.MethodGet, dsFile(c, "README.md")), found(http.MethodGet, dsFile(c, hfstub.TicketsTrain)),
	}
}

// hfDownloadConvert is hf download --repo-type dataset t/tickets --revision refs/convert/parquet, whose commit is conv.
func hfDownloadConvert(conv string) []ranged {
	return []ranged{
		found(http.MethodGet, dsAPI("/revision/"+url.PathEscape(hfstub.ConvertParquet))),
		found(http.MethodGet, dsAPI("/tree/"+conv+"?recursive=true&expand=false")),
		found(http.MethodHead, dsFile(conv, ".gitattributes")), found(http.MethodHead, dsFile(conv, hfstub.ConvertTrain)),
		found(http.MethodHead, dsFile(conv, hfstub.ConvertTest)),
		found(http.MethodGet, dsFile(conv, hfstub.ConvertTest)), found(http.MethodGet, dsFile(conv, hfstub.ConvertTrain)),
		found(http.MethodGet, dsFile(conv, ".gitattributes")),
	}
}

// loadDatasetHead is what load_dataset("t/tickets") asks before it reads data, whose commit is c: the card by main (its GET only into
// an empty cache), the absent dataset script, the info by the commit, the absent .huggingface.yaml, the folder data and the top folder
// of the tree, the absent dataset_infos.json.
func loadDatasetHead(c string, cached bool) []ranged {
	seq := []ranged{found(http.MethodHead, dsFile("main", "README.md"))}
	if !cached {
		seq = append(seq, found(http.MethodGet, dsFile("main", "README.md")))
	}
	return append(seq,
		absent(http.MethodHead, dsFile(c, "tickets.py")),
		found(http.MethodGet, dsAPI("/revision/"+c)),
		absent(http.MethodHead, dsFile(c, ".huggingface.yaml")),
		found(http.MethodGet, dsAPI("/tree/"+c+"/data?recursive=false&expand=false")),
		found(http.MethodGet, dsAPI("/tree/"+c+"?recursive=false&expand=false")),
		absent(http.MethodHead, dsFile(c, "dataset_infos.json")),
	)
}

// loadDataset is load_dataset("t/tickets") into an empty cache: loadDatasetHead, then a HEAD and a GET of each data file by the commit.
func loadDataset(c string) []ranged {
	return append(loadDatasetHead(c, false),
		found(http.MethodHead, dsFile(c, hfstub.TicketsTrain)), found(http.MethodGet, dsFile(c, hfstub.TicketsTrain)),
		found(http.MethodHead, dsFile(c, hfstub.TicketsTest)), found(http.MethodGet, dsFile(c, hfstub.TicketsTest)),
	)
}

// loadDatasetStreaming is load_dataset("t/tickets", split="train", streaming=True).take(2): the train file of 825 bytes by a range
// of all of it, twice.
func loadDatasetStreaming(c string, train []byte) []ranged {
	return append(loadDatasetHead(c, false),
		part(dsFile(c, hfstub.TicketsTrain), "0-824", train), part(dsFile(c, hfstub.TicketsTrain), "0-824", train))
}

// loadDatasetConvert is load_dataset("t/tickets", revision="refs/convert/parquet"), whose commit is conv: the card by the encoded ref,
// absent, then everything by the commit, the folder default of the tree recursively.
func loadDatasetConvert(conv string) []ranged {
	enc := url.PathEscape(hfstub.ConvertParquet)
	return []ranged{
		absent(http.MethodHead, dsFile(enc, "README.md")),
		found(http.MethodGet, dsAPI("/revision/"+enc)),
		absent(http.MethodHead, dsFile(conv, "tickets.py")),
		absent(http.MethodHead, dsFile(conv, "README.md")),
		found(http.MethodGet, dsAPI("/revision/"+conv)),
		absent(http.MethodHead, dsFile(conv, ".huggingface.yaml")),
		absent(http.MethodGet, dsAPI("/tree/"+conv+"/data?recursive=false&expand=false")),
		found(http.MethodGet, dsAPI("/tree/"+conv+"?recursive=false&expand=false")),
		found(http.MethodGet, dsAPI("/tree/"+conv+"/default?recursive=true&expand=false")),
		absent(http.MethodHead, dsFile(conv, "dataset_infos.json")),
		found(http.MethodHead, dsFile(conv, hfstub.ConvertTrain)), found(http.MethodGet, dsFile(conv, hfstub.ConvertTrain)),
		found(http.MethodHead, dsFile(conv, hfstub.ConvertTest)), found(http.MethodGet, dsFile(conv, hfstub.ConvertTest)),
	}
}

// hfFileSystem is pandas' read_parquet("hf://datasets/t/tickets/data/train-00000-of-00001.parquet") through HfFileSystem: the info
// without a revision, the folder data by main, then the file by main in two ranges, the second after the magic number PAR1.
func hfFileSystem(train []byte) []ranged {
	return []ranged{
		found(http.MethodGet, dsAPI("")),
		found(http.MethodGet, dsAPI("/tree/main/data?recursive=false&expand=false")),
		part(dsFile("main", hfstub.TicketsTrain), "0-824", train),
		part(dsFile("main", hfstub.TicketsTrain), "4-824", train[4:]),
	}
}

// TestR_HF_043_RecordedDatasetSequencesReplay replays the recorded sequences of a dataset's clients through a remote, each answer with
// its status, X-Repo-Commit and error code: hf download by main stores the four files by the commit and, run again from its cache, asks
// one document that the remote answers without the upstream; by refs/convert/parquet it reads the convert's commit; load_dataset by
// main, again from its cache without the upstream, streaming by ranges of a file not yet stored, which the remote fetches once, and by
// the convert ref, whose absent card and folder data answer EntryNotFound with the convert's commit; HfFileSystem's two ranges.
// Integration, shard c; the stub's dataset of a card, two Parquet files of 825 and 777 bytes and the convert's commit of the same bytes.
func TestR_HF_043_RecordedDatasetSequencesReplay(t *testing.T) {
	e := newEnv(t, nil)
	e.start()
	c := e.commit(hfstub.DatasetTickets, hfstub.DefaultBranch)
	conv := e.commit(hfstub.DatasetTickets, hfstub.ConvertParquet)
	train := file(c, hfstub.TicketsTrain).Body

	t.Run("hf download", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		e.replayParts(t, repo, hfDownload(c.SHA), c.SHA)
		if n := e.storedBelow(repo, "datasets/"+ticketsID+"/"+c.SHA+"/"); n != 4 {
			t.Errorf("%d files stored by the commit, want 4", n)
		}
		e.stub.Reset()
		e.replayParts(t, repo, hfDownload(c.SHA)[:1], c.SHA)
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("again from the client's cache: %d requests upstream, want none", n)
		}
	})
	t.Run("hf download by the convert ref", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		e.replayParts(t, repo, hfDownloadConvert(conv.SHA), conv.SHA)
		if n := e.storedBelow(repo, "datasets/"+ticketsID+"/"+conv.SHA+"/"); n != 3 {
			t.Errorf("%d files of the convert's commit stored, want 3", n)
		}
	})
	t.Run("load_dataset", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		e.replayParts(t, repo, loadDataset(c.SHA), c.SHA)
		e.stub.Reset()
		e.replayParts(t, repo, loadDatasetHead(c.SHA, true), c.SHA)
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("again from the client's cache: %d requests upstream, want none", n)
		}
	})
	t.Run("load_dataset streaming", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		e.stub.Reset()
		e.replayParts(t, repo, loadDatasetStreaming(c.SHA, train), c.SHA)
		if n := e.stub.Counts().OfKind(hfstub.KindCDN, http.MethodGet); n != 1 {
			t.Errorf("the train file fetched %d times from the CDN, want once", n)
		}
	})
	t.Run("load_dataset by the convert ref", func(t *testing.T) {
		e := e.at(t)
		e.replayParts(t, e.fresh(), loadDatasetConvert(conv.SHA), conv.SHA)
	})
	t.Run("HfFileSystem", func(t *testing.T) {
		e := e.at(t)
		e.replayParts(t, e.fresh(), hfFileSystem(train), c.SHA)
	})
}

// storedBelow counts the live files a repository stores below a path.
func (e *tenv) storedBelow(repo, prefix string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND i.kind = 'file' AND i.trashed_at IS NULL AND starts_with(i.path, $3)`, project, repo, prefix)
}
