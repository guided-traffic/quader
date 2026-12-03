package nuget

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// TestR_NUGET_036_AFillOfAPackageQueuesTheDescriptionOfItsID: the fill of a .nupkg queues nuget-remote-describe of its ID in the fill's
// transaction, one per repository and ID while it waits, and a fill that takes an evicted version back queues it again. Unit, the twin,
// milliseconds.
func TestR_NUGET_036_AFillOfAPackageQueuesTheDescriptionOfItsID(t *testing.T) {
	h, f, st := fillHost(t)
	repo := h.Ref().ID
	for _, c := range []struct{ id, declared, v string }{
		{"acme.old", "Acme.Old", "1.0.0"}, {"acme.old", "Acme.Old", "1.1.0"}, {"acme.other", "Acme.Other", "2.0.0"},
	} {
		if err := commitFilled(t, h, f, st, c.id, c.v, buildNupkg(t, c.declared, c.v)); err != nil {
			t.Fatal(err)
		}
	}
	want := []nugettest.DescribeJob{{RepoID: repo, LowerID: "acme.old"}, {RepoID: repo, LowerID: "acme.other"}}
	if got := st.TakeDescribes(); !slices.Equal(got, want) {
		t.Errorf("the jobs of three fills of two IDs: %+v, want %+v", got, want)
	}
	if err := commitFilled(t, h, f, st, "acme.old", "1.0.0", buildNupkg(t, "Acme.Old", "1.0.0")); err != nil {
		t.Fatal(err)
	}
	if got := st.TakeDescribes(); !slices.Equal(got, want[:1]) {
		t.Errorf("the jobs of a version fetched again: %+v, want %+v", got, want[:1])
	}
}

// TestR_NUGET_036_TheDescriptionWritesWhatTheRegistrationStatesOfTheCachedVersions: the job reads the registration through the remote,
// the index and of its pages only those that hold a cached version, and writes the deprecation of every cached version it names: set,
// cleared where the version has none, kept where the registration does not name it. A repository that holds no version of the ID asks
// for nothing, an upstream without a registration writes nothing. Unit, the twin and a stub registration, milliseconds.
func TestR_NUGET_036_TheDescriptionWritesWhatTheRegistrationStatesOfTheCachedVersions(t *testing.T) {
	h, f, st := fillHost(t)
	repo := h.Ref().ID
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0", "3.0.0"} {
		if err := commitFilled(t, h, f, st, "acme.old", v, buildNupkg(t, "Acme.Old", v)); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	// 1.1.0 carries a deprecation the upstream has lifted since; 1.2.0 one the registration does not speak of.
	other := &rows.Deprecation{Reasons: []string{"Other"}}
	if err := st.SetRemoteDeprecations(ctx, nil, repo, "acme.old", map[string]*rows.Deprecation{"1.1.0": other, "1.2.0": other}); err != nil {
		t.Fatal(err)
	}
	up := newFakeUpstream(false, false)
	up.docs[RegistrationIndexPath("acme.old")] = []byte(`{"items":[
	 {"@id":"x#page/1.0.0/1.1.0","lower":"1.0.0","upper":"1.1.0","items":[
	   {"catalogEntry":{"id":"Acme.Old","version":"1.0.0","deprecation":{"reasons":["Legacy"],"message":"use Acme.New",
	     "alternatePackage":{"id":"Acme.New","range":"[2.0.0, )"}}}},
	   {"catalogEntry":{"id":"Acme.Old","version":"1.1.0"}}]},
	 {"@id":"https://feed.test/reg/acme.old/page/2.0.0/2.5.0.json","lower":"2.0.0","upper":"2.5.0"},
	 {"@id":"https://feed.test/reg/acme.old/page/3.0.0/3.0.0.json","lower":"3.0.0","upper":"3.0.0"}]}`)
	up.docs[RegistrationPagePath("acme.old", "3.0.0", "3.0.0")] = []byte(`{"items":[
	   {"catalogEntry":{"id":"Acme.Old","version":"3.0.0","deprecation":{"reasons":["CriticalBugs"]}}}]}`)
	if err := DescribeCached(ctx, up, st, repo, "Acme.Old"); err != nil {
		t.Fatal(err)
	}
	got := deprecations(t, st, repo, "acme.old")
	if d := got["1.0.0"]; d == nil || !slices.Equal(d.Reasons, []string{"Legacy"}) || d.Message != "use Acme.New" || d.AlternatePackage == nil ||
		d.AlternatePackage.ID != "Acme.New" {
		t.Errorf("1.0.0, deprecated upstream: %+v", d)
	}
	if d := got["1.1.0"]; d != nil {
		t.Errorf("1.1.0, named without a deprecation: %+v, want it cleared", d)
	}
	if d := got["1.2.0"]; d == nil || !slices.Equal(d.Reasons, []string{"Other"}) {
		t.Errorf("1.2.0, not named by the registration: %+v, want its row kept", d)
	}
	if d := got["3.0.0"]; d == nil || !slices.Equal(d.Reasons, []string{"CriticalBugs"}) {
		t.Errorf("3.0.0, on a page of its own: %+v", d)
	}
	wantDocs := []string{"acme.old/.registration/index.json|doc", "acme.old/.registration/page/3.0.0/3.0.0.json|doc"}
	if !slices.Equal(up.docReqs, wantDocs) {
		t.Errorf("documents %v, want %v: a page without a cached version is not read", up.docReqs, wantDocs)
	}

	// Nothing cached of the ID: nothing is asked. No registration upstream: nothing is written.
	up.docReqs = nil
	if err := DescribeCached(ctx, up, st, repo, "acme.none"); err != nil || len(up.docReqs) != 0 {
		t.Errorf("an ID the repository does not hold: %v, documents %v", err, up.docReqs)
	}
	delete(up.docs, RegistrationIndexPath("acme.old"))
	if err := DescribeCached(ctx, up, st, repo, "acme.old"); err != nil {
		t.Fatal(err)
	}
	if d := deprecations(t, st, repo, "acme.old")["1.0.0"]; d == nil {
		t.Error("a registration the upstream does not have cleared a deprecation")
	}
}

// deprecations reads the member deprecation of every stored version of an ID from the twin.
func deprecations(t *testing.T, st *nugettest.Store, repo int64, lower string) map[string]*rows.Deprecation {
	t.Helper()
	pkg, found, err := st.Registration(context.Background(), repo, lower)
	if err != nil || !found {
		t.Fatalf("the registration of %s: %v, found %v", lower, err, found)
	}
	out := map[string]*rows.Deprecation{}
	for _, v := range pkg.Versions {
		var m struct {
			Deprecation *rows.Deprecation `json:"deprecation"`
		}
		if err := json.Unmarshal(v.Metadata, &m); err != nil {
			t.Fatal(err)
		}
		out[v.LowerVersion] = m.Deprecation
	}
	return out
}
