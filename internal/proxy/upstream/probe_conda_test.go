package upstream

import (
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_CONDA_016_TheTestReadsWhereAChannelKeepsItsShards: the test of a conda remote reads the channel's shard index in the stage index
// and fails where the shards or the package files lie on a host the repository may not reach, as every fetch of them would; with the host
// among the further hosts it asks one shard there. A channel that names no other host is asked nothing more; of one without shards the
// stage counts the records of the classic index (R-CONDA-016, Q-CONDA-20060, Q-CONDA-109750, R-UI-288). Milliseconds; loopback stubs, one package of under a kilobyte.
func TestR_CONDA_016_TheTestReadsWhereAChannelKeepsItsShards(t *testing.T) {
	const channel, cdn = "conda.example.com", "shards.example.com"
	const probe, index = channel + "/c/noarch/repodata.json", channel + "/c/noarch/repodata_shards.msgpack.zst"
	pkg := []condatest.Spec{{Name: "acme", Version: "1.0", Build: "0"}}
	plain := condatest.NewChannel(pkg, condatest.ChannelOptions{})
	shards := condatest.NewChannel(pkg, condatest.ChannelOptions{ShardsBaseURL: "http://" + cdn + "/s/"})
	files := condatest.NewChannel(pkg, condatest.ChannelOptions{BaseURL: "http://" + cdn + "/p/"})
	shard := cdn + "/s/" + shards.ShardPath("noarch", "acme")
	further := repository.ExtraHost{Pattern: cdn}

	cases := []struct {
		name  string
		c     *condatest.Channel
		hosts []repository.ExtraHost
		// without is a file name the stubs do not have.
		without string
		reason  string
		says    string
		asked   []string
		facts   map[string]string
	}{
		{"its own host", plain, nil, "", "", "", []string{probe, index}, map[string]string{"packages": "1", "shardsHost": "", "filesHost": ""}},
		{
			"no shard index", plain, nil, "repodata_shards.msgpack.zst", "", "",
			[]string{probe, index, channel + "/c/noarch/repodata.json.zst"},
			map[string]string{"shardIndex": "none", "records": "1", "recordsLeftOut": "0", "firstLeftOut": ""},
		},
		{
			"shards on a host not allowed", shards, nil, "", conda.ReasonHostNotAllowed, cdn,
			[]string{probe, index},
			map[string]string{"packages": "1", "shardsHost": cdn},
		},
		{
			"shards on a further host", shards,
			[]repository.ExtraHost{further},
			"", "", "",
			[]string{probe, index, shard},
			map[string]string{"shardsHost": cdn, "status": "200 OK"},
		},
		{
			"a further host without the shards", shards,
			[]repository.ExtraHost{further},
			shard[strings.LastIndex(shard, "/")+1:],
			conda.ReasonShardAbsent, "answered 404",
			[]string{probe, index, shard},
			map[string]string{"shardsHost": cdn},
		},
		{
			"files on a host not allowed", files, nil, "", conda.ReasonHostNotAllowed, cdn,
			[]string{probe, index},
			map[string]string{"filesHost": cdn},
		},
		{"files on a further host", files, []repository.ExtraHost{further}, "", "", "", []string{probe, index}, map[string]string{"filesHost": cdn}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var (
				mu    sync.Mutex
				asked []string
			)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				asked = append(asked, r.Host+r.URL.Path)
				mu.Unlock()
				_, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
				body, ok := c.c.Docs[path]
				if r.Host == cdn {
					body, ok = c.c.Shards[path]
				}
				if !ok || c.without != "" && strings.HasSuffix(path, c.without) {
					http.NotFound(w, r)
					return
				}
				_, _ = w.Write(body)
			}))
			defer srv.Close()
			at := srv.Listener.Addr().String()
			f := newFixture(t, fixtureOpts{
				entries: []catalog.Entry{formats.CatalogEntry(conda.New())},
				factory: factoryWith(t, map[string]string{net.JoinHostPort(channel, "80"): at, net.JoinHostPort(cdn, "80"): at}),
			})
			s := settings("http://"+channel+"/c/", repository.AuthNone)
			s.ExtraHosts = c.hosts
			res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "conda", Settings: s}, nil)
			var st outbound.Stage
			if c.reason == "" {
				wantPassed(t, res)
				st = stageOf(t, res, conda.StageIndex)
			} else {
				st = wantFailure(t, res, conda.StageIndex, c.reason)
				if !strings.Contains(st.Detail, c.says) {
					t.Errorf("the sentence %q does not say %q", st.Detail, c.says)
				}
			}
			for name, want := range c.facts {
				if got := factOf(st, name); got != want {
					t.Errorf("the fact %s is %q, want %q", name, got, want)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(asked, c.asked) {
				t.Errorf("asked %v, want %v", asked, c.asked)
			}
		})
	}
}
