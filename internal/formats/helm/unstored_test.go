package helm

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// untaken is a remote engine whose every index the object store did not take.
type untaken struct{ formats.RemoteFetcher }

var errUntaken = errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "the object store is full", errs.WithMemberFailure())

func (untaken) Metadata(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, error) {
	return &formats.RemoteDocument{NotStored: errUntaken}, nil
}

// TestR_HELM_013_R_HELM_017_AnIndexTheObjectStoreDidNotTake: while no row says what the upstream lists, a remote's index.yaml is 507 and
// never an index without entries; a virtual repository's index keeps the local member's charts and the remote's stored ones and is partial,
// and a chart nobody lists is 507, not 404. Where an earlier index left rows, they answer as before. Unit, rows of some hundred bytes.
func TestR_HELM_013_R_HELM_017_AnIndexTheObjectStoreDidNotTake(t *testing.T) {
	get := func(h *formattest.Host, path string) *formattest.Response {
		t.Helper()
		r, err := h.Serve(t.Context(), http.MethodGet, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	local := vrowOf("tiny", "1.0.0", "local")
	held := vrowOf("held", "1.0.0", "held")
	for _, c := range []struct {
		name    string
		listed  []rows.IndexRow // the remote's rows of an earlier index
		remote  int             // the remote's own index
		partial string
		want    []string // the charts of the virtual index
		unknown int      // a chart nobody lists
	}{
		{"never stored", nil, http.StatusInsufficientStorage, statusPartial, []string{"tiny"}, http.StatusInsufficientStorage},
		{"an earlier index", []rows.IndexRow{held}, http.StatusOK, "", []string{"held", "tiny"}, http.StatusNotFound},
	} {
		st := &vstore{
			stored: map[int64][]rows.IndexRow{vLocal.ID: {local}}, revs: map[int64]int64{},
			listed: map[int64][]rows.IndexRow{vRemote.ID: c.listed},
		}
		own := hostOptions()
		own.Class, own.RemoteURL, own.Remote, own.Data = formats.Remote, kitUpstream, untaken{}, st
		direct := formattest.NewHost(New(), own)
		st.listed[direct.Ref().ID] = c.listed
		if r := get(direct, fileIndex); r.Code != c.remote {
			t.Errorf("%s: the remote's index answers %d %s, want %d", c.name, r.Code, r.Body, c.remote)
		}
		h := virtualHost(st, &vresolver{}, nil, untaken{})
		r := get(h, fileIndex)
		got, _ := indexVersions(t, r)
		names := make([]string, 0, len(got))
		for n := range got {
			names = append(names, n)
		}
		if slices.Sort(names); !slices.Equal(names, c.want) || r.Header().Get("Cache-Status") != c.partial {
			t.Errorf("%s: the virtual index lists %v with the Cache-Status %q, want %v with %q", c.name, names, r.Header().Get("Cache-Status"), c.want, c.partial)
		}
		if r := get(h, ArchivePath("other", "1.0.0")); r.Code != c.unknown {
			t.Errorf("%s: a chart nobody lists answers %d %s, want %d", c.name, r.Code, r.Body, c.unknown)
		}
	}
}
