package conda

import (
	"cmp"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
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
	// A channel that asks for patience is not judged by its refusal.
	v = run(t.Context(), http.StatusForbidden, "no", http.Header{"Retry-After": {"5"}})
	if v.Code != ReasonShardIndexUnreadable || !strings.Contains(v.Message, "answered 403") {
		t.Errorf("a 403 with Retry-After: %q %q (%v), want %s", v.Code, v.Message, v.Err, ReasonShardIndexUnreadable)
	}
}

// TestR_CONDA_016_TheStageCountsTheRecordsOfAClassicIndex: where a channel has no shard index or refuses it, the stage reads noarch's
// classic index as a remote does, the .zst and else the plain one, and says how many records it holds, how many are left out and why the
// first (Q-CONDA-36220); one of which no record reads, or that does not come, fails the stage. A channel with a shard index is asked for no
// classic one. No network; three records of a few bytes.
func TestR_CONDA_016_TheStageCountsTheRecordsOfAClassicIndex(t *testing.T) {
	const shards, zst, plain = noarch + "/" + FileShardIndex, noarch + "/" + FileRepodataZst, noarch + "/" + FileRepodata
	doc := func(records ...string) string {
		return `{"info":{"subdir":"noarch"},"packages.conda":{` + strings.Join(records, ",") + `}}`
	}
	a, b, wrong := `"a-1-0.conda":{"name":"a"}`, `"b-1-0.conda":{"name":"b"}`, `"c-1-0.conda":7`
	pressed := func(doc string) string {
		out, err := repodata.Compress([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	none := formats.ProbeFact{Name: "shardIndex", Value: "none"}
	counts := func(records, leftOut, first string) []formats.ProbeFact {
		facts := []formats.ProbeFact{none, {Name: FactRecords, Value: records}, {Name: FactRecordsLeftOut, Value: leftOut}}
		if first != "" {
			facts = append(facts, formats.ProbeFact{Name: FactFirstLeftOut, Value: first})
		}
		return facts
	}
	const why = `the record of "c-1-0.conda" is not a JSON object`
	shardIndex := string(condatest.NewChannel([]condatest.Spec{{Name: "acme", Version: "1.0", Build: "0"}}, condatest.ChannelOptions{}).Docs[shards])
	for _, c := range []struct {
		name   string
		has    map[string]string
		status map[string]int // of a path the channel does not have, 404 for none
		asked  []string
		facts  []formats.ProbeFact
		code   string
		says   string
	}{
		{"one record does not read", map[string]string{zst: pressed(doc(a, wrong, b))}, nil, []string{shards, zst}, counts("2", "1", why), "", ""},
		{"every record reads, in the plain index", map[string]string{plain: doc(a, b)}, nil, []string{shards, zst, plain}, counts("2", "0", ""), "", ""},
		{
			"the shard index and the .zst refused",
			map[string]string{plain: doc(a)},
			map[string]int{shards: 403, zst: 403},
			[]string{shards, zst, plain},
			slices.Insert(counts("1", "0", ""), 1, formats.ProbeFact{Name: "shardIndexStatus", Value: "403"}),
			"", "",
		},
		{"no record", map[string]string{zst: pressed(doc())}, nil, []string{shards, zst}, counts("0", "0", ""), "", ""},
		{
			"no record reads",
			map[string]string{zst: pressed(doc(wrong))},
			nil,
			[]string{shards, zst},
			[]formats.ProbeFact{none},
			ReasonClassicIndexUnreadable, "none of the 1 records of the classic index reads, the first because " + why,
		},
		{"no index", map[string]string{zst: "<html>"}, nil, []string{shards, zst}, []formats.ProbeFact{none}, ReasonClassicIndexUnreadable, "is not one conda reads"},
		{"another answer", nil, map[string]int{zst: 500}, []string{shards, zst}, []formats.ProbeFact{none}, ReasonClassicIndexUnreadable, "answered 500"},
		{"a shard index", map[string]string{shards: shardIndex, zst: pressed(doc(a))}, nil, []string{shards}, []formats.ProbeFact{{Name: "packages", Value: "1"}}, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var asked []string
			v := remoteAdapter{}.ProbeStage(t.Context(), StageIndex, formats.ProbeRun{
				Answer: formats.ProbeAnswer{Address: "https://conda.example.com/c/" + plain, Status: http.StatusOK},
				Fetch: func(_ context.Context, rel string, w io.Writer) (formats.ProbeAnswer, error) {
					asked = append(asked, rel)
					body, ok := c.has[rel]
					an := formats.ProbeAnswer{Address: "https://conda.example.com/c/" + rel, Status: http.StatusOK}
					if !ok {
						body, an.Status = "no such file", cmp.Or(c.status[rel], http.StatusNotFound)
					}
					_, err := io.Copy(w, strings.NewReader(body))
					return an, err
				},
			})
			if v.Err != nil || v.Code != c.code || !strings.Contains(v.Message, c.says) || !slices.Equal(v.Facts, c.facts) {
				t.Errorf("%q %q (%v) with %v, want %q saying %q with %v", v.Code, v.Message, v.Err, v.Facts, c.code, c.says, c.facts)
			}
			if !slices.Equal(asked, c.asked) {
				t.Errorf("asked %q, want %q", asked, c.asked)
			}
		})
	}
}

// TestR_CONDA_016_AReplicaWithoutRoomSaysNothingOfAClassicIndex: a memory guard without room for the decoder of the classic index ends the
// stage with the guard's refusal, and not with a verdict on the channel (architecture.md Q-ARCH-219300). No network; milliseconds, bytes.
func TestR_CONDA_016_AReplicaWithoutRoomSaysNothingOfAClassicIndex(t *testing.T) {
	doc, err := repodata.Compress([]byte(`{"packages":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	full := formattest.WorkLedger{Refuse: true}
	v := remoteAdapter{}.ProbeStage(full.In(t.Context()), StageIndex, formats.ProbeRun{
		Answer: formats.ProbeAnswer{Address: "https://conda.example.com/c/" + noarch + "/" + FileRepodata, Status: http.StatusOK},
		Fetch: func(_ context.Context, rel string, w io.Writer) (formats.ProbeAnswer, error) {
			a := formats.ProbeAnswer{Address: "https://conda.example.com/c/" + rel, Status: http.StatusOK}
			if rel != noarch+"/"+FileRepodataZst {
				a.Status = http.StatusNotFound
				return a, nil
			}
			_, err := w.Write(doc)
			return a, err
		},
	})
	if !untrusted.NoRoom(v.Err) || v.Code != "" || v.Message != "" {
		t.Errorf("%q %q (%v), want the guard's refusal and no verdict on the channel", v.Code, v.Message, v.Err)
	}
}

// TestR_CONDA_016_ACountItsTimeEndsSaysAtLeast: an index that has not arrived whole when the time of its request ends passes with the
// records read until then, told as at least so many. A server on loopback and the client's own time; 0.1 s, two records of a few bytes.
func TestR_CONDA_016_ACountItsTimeEndsSaysAtLeast(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+noarch+"/"+FileRepodata {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"packages":{"a-1-0.tar.bz2":7,"b-1-0.tar.bz2":{"name":"b"},`)
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	client := &http.Client{Timeout: 100 * time.Millisecond}
	v := remoteAdapter{}.ProbeStage(t.Context(), StageIndex, formats.ProbeRun{
		Answer: formats.ProbeAnswer{Address: srv.URL + "/" + noarch + "/" + FileRepodata, Status: http.StatusOK},
		Fetch: func(ctx context.Context, rel string, w io.Writer) (formats.ProbeAnswer, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/"+rel, nil)
			if err != nil {
				return formats.ProbeAnswer{}, err
			}
			resp, err := client.Do(req)
			if err != nil {
				return formats.ProbeAnswer{}, err
			}
			defer func() { _ = resp.Body.Close() }()
			_, err = io.Copy(w, resp.Body)
			return formats.ProbeAnswer{Address: req.URL.String(), Status: resp.StatusCode}, err
		},
	})
	want := []formats.ProbeFact{
		{Name: "shardIndex", Value: "none"},
		{Name: FactRecordsAtLeast, Value: "1"},
		{Name: FactRecordsLeftOut, Value: "1"},
		{Name: FactFirstLeftOut, Value: `the record of "a-1-0.tar.bz2" is not a JSON object`},
	}
	if v.Err != nil || v.Code != "" || !slices.Equal(v.Facts, want) {
		t.Errorf("%q (%v) with %v, want it passed with %v", v.Code, v.Err, v.Facts, want)
	}
}
