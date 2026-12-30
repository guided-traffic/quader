package apk

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// storedPlan plans the remote member alone, which the caller may fill where mayFill is set (R-AUTHZ-008, R-EP-019).
type storedPlan struct {
	formattest.Resolver
	member  formats.RepoRef
	mayFill bool
}

func (r storedPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: r.member, Tier: formats.TierRemote, MayFill: r.mayFill}}}, nil
}

func (storedPlan) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, nil
}

// TestR_APK_018_ACallerWhoMayNotFillARemoteMemberGetsWhatItStored: for a caller who may not fill the remote member, a virtual
// repository's indexes are made of the member's stored indexes, read from its cache without asking the upstream, and list only the
// package the member stored (Q-APK-49). In-memory host, two packages of about 600 bytes.
func TestR_APK_018_ACallerWhoMayNotFillARemoteMemberGetsWhatItStored(t *testing.T) {
	h, foo := storedHost(t)
	for _, p := range []string{remoteDir + "/" + IndexV2, remoteDir + "/" + IndexV3} {
		r := must(get(h, p))
		if r.Code != http.StatusOK {
			t.Fatalf("%s = %d %s, want the stored index's merge", p, r.Code, r.Body.String())
		}
		_, names := mergedEntries(t, r.Body.Bytes(), p == remoteDir+"/"+IndexV3)
		if !slices.Equal(names, []string{"libfoo-1.0-r0@" + string(foo.info.Hash[:2])}) {
			t.Errorf("%s lists %q, want the stored libfoo 1.0-r0 alone", p, names)
		}
	}
}

// storedHost is a virtual repository over a remote member the caller may not fill, whose indexes list two packages and which stored the
// first, libfoo 1.0-r0.
func storedHost(t *testing.T) (*formattest.Host, remotePkg) {
	t.Helper()
	o, foo, _ := storedOptions(t)
	return formattest.NewHost(New(), o), foo
}

// storedOptions are the options of storedHost with the two packages its remote's indexes list; Hosts of one value share the data port, as
// replicas share the database, and each keeps its own merges.
func storedOptions(t *testing.T) (o formattest.HostOptions, foo, tool remotePkg) {
	t.Helper()
	foo, tool = newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("tool", "3.0-r0", "x86_64")
	member := formats.RepoRef{ID: 12, Name: qname.Repo{Project: "it", Key: "apk-remote"}, Class: formats.Remote, Format: ID}
	config, err := json.Marshal(map[string]any{"apk": keyMember(upstreamKey())})
	if err != nil {
		t.Fatal(err)
	}
	up := &formattest.MemRemote{Docs: map[string][]byte{
		remoteDir + "/" + IndexV2: indexV2("x86_64", upstreamKey(), foo, tool), remoteDir + "/" + IndexV3: indexV3(upstreamKey(), foo, tool),
	}}
	o = hostOptions()
	o.Class, o.RepoKey, o.Remote, o.Resolver = formats.Virtual, "apk-all", up, storedPlan{member: member}
	o.Members = []repository.Repository{{
		ID: "12", Name: member.Name, Class: member.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1, Config: config,
	}}
	if err := o.Data.(*twin).PutPackage(context.Background(), nil, storedRow(1, foo)); err != nil {
		t.Fatal(err)
	}
	return o, foo, tool
}

// storedRow is the row of a package file the remote member of storedOptions stored.
func storedRow(item int64, p remotePkg) rows.Package {
	return rows.Package{
		ItemID: item, RepoID: 12, Path: remoteDir + "/" + FileName(p.info.Name, p.info.Version), Dir: remoteDir, Arch: "x86_64",
		PackageArch: "x86_64", Name: p.info.Name, Version: p.info.Version, Identity: p.info.Hash, State: rows.StateLive,
	}
}

// TestR_APK_018_TwoReplicasDateAMergeAlike: two replicas over one database give a merged index one Last-Modified by the database's clock,
// whichever made it first: the same bytes keep the date hours later and on the other replica, which answers 304 to a client that holds
// them; a change is dated by the same clock, a second change within that second one second later; and a merge that returns to bytes a
// replica still keeps is dated after the one a client holds, not when it was first made (Q-APK-47). In-memory hosts, two packages of
// about 600 bytes.
func TestR_APK_018_TwoReplicasDateAMergeAlike(t *testing.T) {
	ctx := context.Background()
	o, _, tool := storedOptions(t)
	clock := time.Date(2026, 12, 1, 12, 0, 0, 200e6, time.UTC)
	o.Now = func() time.Time { return clock }
	a, b := formattest.NewHost(New(), o), formattest.NewHost(New(), o)
	index := remoteDir + "/" + IndexV2
	dated := func(when string, h *formattest.Host, want time.Time) []byte {
		t.Helper()
		r := must(get(h, index))
		if got := r.Header().Get("Last-Modified"); r.Code != http.StatusOK || got != want.Format(http.TimeFormat) {
			t.Fatalf("%s: %d dated %q, want %q", when, r.Code, got, want.Format(http.TimeFormat))
		}
		return r.Body.Bytes()
	}
	since := func(h *formattest.Host, at time.Time) int {
		t.Helper()
		return must(h.Serve(ctx, http.MethodGet, index, nil, false, func(rq *http.Request) {
			rq.Header.Set("If-Modified-Since", at.Format(http.TimeFormat))
		})).Code
	}
	first := clock.Truncate(time.Second)
	one := dated("the first merge", a, first)
	clock = clock.Add(3 * time.Hour)
	if other := dated("the same merge on the other replica", b, first); !bytes.Equal(one, other) {
		t.Fatal("two replicas made different bytes of one merge")
	}
	if code := since(b, first); code != http.StatusNotModified {
		t.Errorf("the other replica answers %d to a client that holds the merge, want 304", code)
	}

	if err := o.Data.(*twin).PutPackage(ctx, nil, storedRow(2, tool)); err != nil {
		t.Fatal(err)
	}
	second := clock.Truncate(time.Second)
	dated("a change", b, second)
	dated("the change on the other replica", a, second)

	if err := o.Data.(*twin).RemovePackages(ctx, nil, 12, []int64{2}); err != nil {
		t.Fatal(err)
	}
	if code := since(a, second); code != http.StatusOK {
		t.Errorf("a client that holds the changed merge gets %d for the one before it, want 200", code)
	}
	back := dated("the merge before the change, which the replica keeps", a, second.Add(time.Second))
	if !bytes.Equal(back, one) {
		t.Error("the merge without the change is not the first one")
	}
}

// TestR_APK_018_ATooLargeMergedPackagesAdbIsRefusedByName: a merged Packages.adb above what its format holds, here lowered below one
// entry, answers 409 with a sentence that names the file and the limit, when it is made and from the kept merge; the directory's
// APKINDEX.tar.gz is served. Unit tier, two entries.
func TestR_APK_018_ATooLargeMergedPackagesAdbIsRefusedByName(t *testing.T) {
	product := maxMergedV3
	t.Cleanup(func() { maxMergedV3 = product })
	maxMergedV3 = 100
	h, _ := storedHost(t)
	for _, when := range []string{"made", "kept"} {
		r := must(get(h, remoteDir+"/"+IndexV3))
		if body := r.Body.String(); r.Code != http.StatusConflict || !strings.Contains(body, errs.CodeAPKDirectoryFull) ||
			!strings.Contains(body, "The index "+IndexV3+" of the directory "+remoteDir+" is not served") || !strings.Contains(body, `"limit":100`) {
			t.Errorf("%s, %s: %d %s", IndexV3, when, r.Code, body)
		}
		if r := must(get(h, remoteDir+"/"+IndexV2)); r.Code != http.StatusOK {
			t.Errorf("%s, %s: %d %s, want it served", IndexV2, when, r.Code, r.Body.String())
		}
	}
}

// TestR_REPO_005_TheIndexesOfAVirtualRepositoryFollowItsPatterns: neither index lists a package the repository's own exclude pattern
// refuses or its include list leaves out, and a changed pattern ends the kept merge. In-memory host, two packages of about 600 bytes.
func TestR_REPO_005_TheIndexesOfAVirtualRepositoryFollowItsPatterns(t *testing.T) {
	o, foo, tool := storedOptions(t)
	if err := o.Data.(*twin).PutPackage(t.Context(), nil, storedRow(2, tool)); err != nil {
		t.Fatal(err)
	}
	h := formattest.NewHost(New(), o)
	first, second := "libfoo-1.0-r0@"+string(foo.info.Hash[:2]), "tool-3.0-r0@"+string(tool.info.Hash[:2])
	for _, c := range []struct{ include, exclude, want []string }{
		{nil, nil, []string{first, second}},
		{nil, []string{"libf*"}, []string{second}},
		{[]string{"libf*"}, nil, []string{first}},
	} {
		h.SetPatterns(t, c.include, c.exclude)
		for _, index := range []string{IndexV2, IndexV3} {
			r := must(get(h, remoteDir+"/"+index))
			if r.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", index, r.Code, r.Body)
			}
			if _, names := mergedEntries(t, r.Body.Bytes(), index == IndexV3); !slices.Equal(names, c.want) {
				t.Errorf("include %q, exclude %q: %s lists %q, want %q", c.include, c.exclude, index, names, c.want)
			}
		}
	}
}
