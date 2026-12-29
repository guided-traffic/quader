package conda

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_CONDA_016_TheStageIndexFailsAsAFillWould: an answer that is no shard index, and one that names a place no remote fetches from, fail
// the stage with a sentence that names the address and repeats nothing of the answer; a replica without memory for the index says that,
// and nothing of the channel (Q-CONDA-20060, ADR-939). No network; one package of under a kilobyte.
func TestR_CONDA_016_TheStageIndexFailsAsAFillWould(t *testing.T) {
	const channel = "https://conda.example.com/c/"
	index := func(o condatest.ChannelOptions) string {
		return string(condatest.NewChannel([]condatest.Spec{{Name: "acme", Version: "1.0", Build: "0"}}, o).Docs[noarch+"/"+FileShardIndex])
	}
	run := func(ctx context.Context, status int, body string, header http.Header) formats.ProbeVerdict {
		return remoteAdapter{}.ProbeStage(ctx, StageIndex, formats.ProbeRun{
			Answer: formats.ProbeAnswer{
				Address: channel + noarch + "/" + FileRepodata, Status: http.StatusOK,
				MayReach: func(u *url.URL) bool { return u.Scheme == "https" && u.Hostname() == "conda.example.com" },
			},
			Fetch: func(_ context.Context, rel string, w io.Writer) (formats.ProbeAnswer, error) {
				_, err := io.Copy(w, strings.NewReader(body))
				return formats.ProbeAnswer{Address: channel + rel, Status: status, Header: header}, err
			},
		})
	}
	for _, c := range []struct {
		name   string
		status int
		body   string
		code   string
		says   string
	}{
		{"a refusal", http.StatusUnauthorized, "no", ReasonShardIndexUnreadable, "answered 401"},
		{"a web page", http.StatusOK, "<html>blocked</html>", ReasonShardIndexUnreadable, "is not one conda reads"},
		{"a base that is no address", http.StatusOK, index(condatest.ChannelOptions{ShardsBaseURL: "ftp://files.example.com/"}), ReasonShardIndexUnreadable, "cannot fetch from"},
		{"files over plain http", http.StatusOK, index(condatest.ChannelOptions{BaseURL: "http://conda.example.com/c/"}), errs.CodeInsecureRedirect, "plain http"},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := run(t.Context(), c.status, c.body, nil)
			if v.Err != nil || v.Code != c.code || !strings.Contains(v.Message, c.says) || strings.Contains(v.Message, "blocked") {
				t.Errorf("%q %q (%v), want %s saying %q", v.Code, v.Message, v.Err, c.code, c.says)
			}
		})
	}
	v := run(workmem.With(t.Context(), &fullGuard{}), http.StatusOK, index(condatest.ChannelOptions{}), nil)
	if e, ok := errs.As(v.Err); !ok || e.Kind != errs.Unavailable || v.Code != "" {
		t.Errorf("without memory: %q (%v), want the guard's refusal and no verdict on the channel", v.Code, v.Err)
	}
	// A channel that refuses the path of its shard index is read without it; one that asks for patience is not judged by that.
	v = run(t.Context(), http.StatusForbidden, "no", nil)
	if want := []formats.ProbeFact{{Name: "shardIndex", Value: "none"}, {Name: "shardIndexStatus", Value: "403"}}; v.Err != nil || v.Code != "" || !slices.Equal(v.Facts, want) {
		t.Errorf("a 403: %q %v (%v), want it passed with %v", v.Code, v.Facts, v.Err, want)
	}
	v = run(t.Context(), http.StatusForbidden, "no", http.Header{"Retry-After": {"5"}})
	if v.Code != ReasonShardIndexUnreadable || !strings.Contains(v.Message, "answered 403") {
		t.Errorf("a 403 with Retry-After: %q %q (%v), want %s", v.Code, v.Message, v.Err, ReasonShardIndexUnreadable)
	}
}
