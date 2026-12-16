//go:build integration

package huggingfaceremote

import (
	"net/http"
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
// two HEADs of config.json and raised GatedRepoError on the 401; the Hub lists a gated model's files to anyone, so Quader answers the
// HEAD from the listing and the refusal arrives at the GET, which the client raises the same way.
var gated = []step{
	{http.MethodHead, hfstub.ModelGated + "/resolve/main/config.json", http.StatusOK, ""},
	{http.MethodGet, hfstub.ModelGated + "/resolve/main/config.json", http.StatusForbidden, "GatedRepo"},
}

// replay sends a sequence and checks each answer: its status, its X-Error-Code, X-Repo-Commit on every answer of a file (an absent one
// included) and a Hub error body on a refused GET.
func (e *tenv) replay(t *testing.T, repo string, seq []step, commit string) {
	t.Helper()
	r := e.st.Replicas()[0]
	for i, s := range seq {
		a := e.do(r, s.method, repo, s.path)
		if a.Status != s.status || errorCode(a) != s.code {
			t.Errorf("step %d %s %s: %d %q, want %d %q: %s", i+1, s.method, s.path, a.Status, errorCode(a), s.status, s.code, a.Body)
			continue
		}
		if commit != "" && (a.Status == http.StatusOK || s.code == "EntryNotFound") && a.Header.Get("X-Repo-Commit") != commit {
			t.Errorf("step %d %s %s: X-Repo-Commit %q, want %s", i+1, s.method, s.path, a.Header.Get("X-Repo-Commit"), commit)
		}
		if a.Status >= 400 && s.method == http.MethodGet && hubError(a.Body) == "" {
			t.Errorf("step %d %s %s: no Hub error body: %s", i+1, s.method, s.path, a.Body)
		}
	}
}

// TestR_HF_010_RecordedClientSequencesMeetTheHubsAnswers replays the recorded sequences through a remote: transformers' loading of a
// model, whose absent optional files answer 404 EntryNotFound with the commit and whose listing is fetched once; huggingface_hub's
// download of a gated model, which ends with 403 GatedRepo whether the upstream refused an anonymous remote (401 GatedRepo) or an account
// that has not accepted (403 GatedRepo, the stub's answer where the Hub's is not verified); and an unknown model of an anonymous remote,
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
