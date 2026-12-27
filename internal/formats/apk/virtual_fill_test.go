package apk

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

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
	foo, tool := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("tool", "3.0-r0", "x86_64")
	member := formats.RepoRef{ID: 12, Name: qname.Repo{Project: "it", Key: "apk-remote"}, Class: formats.Remote, Format: ID}
	config, err := json.Marshal(map[string]any{"apk": keyMember(upstreamKey())})
	if err != nil {
		t.Fatal(err)
	}
	up := &formattest.MemRemote{Docs: map[string][]byte{
		remoteDir + "/" + IndexV2: indexV2("x86_64", upstreamKey(), foo, tool), remoteDir + "/" + IndexV3: indexV3(upstreamKey(), foo, tool),
	}}
	o := hostOptions()
	o.Class, o.RepoKey, o.Remote, o.Resolver = formats.Virtual, "apk-all", up, storedPlan{member: member}
	o.Members = []repository.Repository{{
		ID: "12", Name: member.Name, Class: member.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1, Config: config,
	}}
	h := formattest.NewHost(New(), o)
	if err := twinOf(h).PutPackage(context.Background(), nil, rows.Package{
		ItemID: 1, RepoID: member.ID, Path: remoteDir + "/" + FileName("libfoo", "1.0-r0"), Dir: remoteDir, Arch: "x86_64",
		PackageArch: "x86_64", Name: "libfoo", Version: "1.0-r0", Identity: foo.info.Hash, State: rows.StateLive,
	}); err != nil {
		t.Fatal(err)
	}
	return h, foo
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
