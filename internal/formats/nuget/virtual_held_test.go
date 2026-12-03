package nuget

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/merge"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/repository"
)

// holdVersions stores that the remote repository repo holds versions of acme.widgets: the rows a cached package wrote
// (repositories-and-proxy.md Q-REPO-494).
func holdVersions(st *nugettest.Store, repo int64, vs ...string) {
	for i, s := range vs {
		v := version.MustParse(s)
		st.Seed(rows.VersionInput{
			RepoID: repo, VersionID: 9000 + repo*100 + int64(i), LowerID: "acme.widgets", DeclaredID: "Acme.Widgets", OriginalVersion: s,
			LowerVersion: v.URLForm(), SortKey: v.SortKey(), FullVersion: v.FullNormalized(), PackageTypes: []string{"dependency"},
			Metadata: []byte(`{}`), Origin: rows.OriginCache, PublishedAt: time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC),
		})
	}
}

// pageDown is the registration index of a remote member that lists its one page by address, a page its upstream does not serve.
func pageDown(key string, id int64, position int) formats.MemberDocument {
	return formats.MemberDocument{
		Member: formats.RepoRef{ID: id, Name: qr(key)}, Tier: formats.TierRemote, Position: position,
		Doc: []byte(`{"count":1,"items":[{"@id":"https://up.test/reg/acme.widgets/page/1.0.0/1.1.0.json","count":2,"lower":"1.0.0","upper":"1.1.0"}]}`),
	}
}

// TestR_REPO_020_ARemoteMemberLeftOutOfTheMergeKeepsListingWhatItHolds (Q-REPO-500, D11: a remote keeps what it cached): a remote
// member whose registration page cannot be read is left out of the merge, but the versions it holds stay listed and the merge is
// partial; when every member is left out, what one of them holds is the answer, and only when none holds anything the first failure
// is. The member's versions were dropped with it before. Unit, milliseconds, bytes.
func TestR_REPO_020_ARemoteMemberLeftOutOfTheMergeKeepsListingWhatItHolds(t *testing.T) {
	members := []repository.Repository{
		{ID: "7", Name: qr("down"), Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active},
		{ID: "8", Name: qr("other"), Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active},
	}
	merged := func(t *testing.T, st *nugettest.Store, docs ...formats.MemberDocument) (formats.MergeResult, []merge.Entry, error) {
		t.Helper()
		f := New()
		h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Virtual, RepoKey: "all", Data: st, Remote: &formattest.MemRemote{Docs: map[string][]byte{}}})
		*h.Repo() = repository.Assemble(*h.Repo(), members, nil, 60)
		rq, err := h.NewRequest(context.Background(), http.MethodGet, "v3/registration-semver2/acme.widgets/index.json", nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := f.Virtual().Merge(context.Background(), rq, formats.Path{Path: "acme.widgets/.registration/index.json"}, docs)
		if err != nil {
			return res, nil, err
		}
		es, err := merge.Decode(res.Doc)
		if err != nil {
			t.Fatal(err)
		}
		return res, es, nil
	}
	versions := func(es []merge.Entry) []string {
		var out []string
		for _, e := range es {
			out = append(out, e.Version+"@"+e.Source)
		}
		return out
	}

	t.Run("R-REPO-020 a member whose page fails lists the two versions it holds, and the merge is partial", func(t *testing.T) {
		st := nugettest.New()
		holdVersions(st, 7, "1.0.0", "1.1.0")
		res, es, err := merged(t, st,
			localPart(t, "local", 0, registrationVersion("Acme.Widgets", "0.9.0", true, `{"description":"local"}`)),
			pageDown("down", 7, 1))
		if err != nil {
			t.Fatal(err)
		}
		if got := versions(es); !slices.Equal(got, []string{"0.9.0@it/local", "1.0.0@it/down", "1.1.0@it/down"}) {
			t.Errorf("versions %v, want the local one and the two the member holds", got)
		}
		if len(res.LeftOut) != 1 || res.LeftOut[0].Member.Name != qr("down") || !res.LeftOut[0].Held || res.LeftOut[0].Cause == nil {
			t.Errorf("left out %+v, want the member with its cause, its held versions listed", res.LeftOut)
		}
	})

	t.Run("R-REPO-019 step 7 every member fails and one holds a version: that version, partial", func(t *testing.T) {
		st := nugettest.New()
		holdVersions(st, 8, "2.0.0")
		res, es, err := merged(t, st, pageDown("down", 7, 0), pageDown("other", 8, 1))
		if err != nil {
			t.Fatal(err)
		}
		if got := versions(es); !slices.Equal(got, []string{"2.0.0@it/other"}) {
			t.Errorf("versions %v, want the one the second member holds", got)
		}
		if len(res.LeftOut) != 2 || res.LeftOut[0].Held || !res.LeftOut[1].Held {
			t.Errorf("left out %+v, want both, the second with its held versions", res.LeftOut)
		}
	})

	t.Run("R-REPO-019 step 7 every member fails and none holds anything: the first failure", func(t *testing.T) {
		_, _, err := merged(t, nugettest.New(), pageDown("down", 7, 0), pageDown("other", 8, 1))
		if errs.KindOf(err) != errs.UpstreamFailed {
			t.Fatalf("err = %v, want the first member's upstream failure", err)
		}
	})
}
