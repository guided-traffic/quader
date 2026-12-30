package terraform

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_TF_020_TheMergeKeepsTheWinnersEntry: the merged list is newest first, each version's entry is the one of the member that comes
// first by the source rule, with every field it wrote, and the local tier comes before a remote member of a lower position. Milliseconds,
// no data.
func TestR_TF_020_TheMergeKeepsTheWinnersEntry(t *testing.T) {
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Virtual, Data: newMem(), Resolver: noShadow{}})
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "v1/modules/acme/network/aws/versions", nil)
	if err != nil {
		t.Fatal(err)
	}
	remote := fixtureMember(2, "tf-remote", formats.Remote)
	parts := []formats.MemberDocument{
		{Member: remote, Tier: formats.TierRemote, Position: 0, Doc: moduleList("tf-remote", "1.0.0", "2.0.0-rc.1")},
		{Member: fixtureMember(1, "tf-a", formats.Local), Tier: formats.TierLocal, Position: 1, Doc: moduleList("tf-a", "1.0.0", "1.10.0")},
	}
	out, err := virtualAdapter{}.Merge(rq.Context(), rq, formats.Path{Path: VersionsDocumentPath("acme/network/aws")}, parts)
	if err != nil || len(out.LeftOut) > 0 {
		t.Fatalf("merge: %v, left out %v", err, out.LeftOut)
	}
	es := fixtureEntries(out.Doc)
	var got []string
	for _, e := range es {
		got = append(got, e["version"].(string)+"@"+e["src"].(string))
	}
	if want := []string{"2.0.0-rc.1@tf-remote", "1.10.0@tf-a", "1.0.0@tf-a"}; !slices.Equal(got, want) {
		t.Fatalf("merged %v, want %v", got, want)
	}
}

// TestR_TF_020_AMemberLeftOutListsWhatItHolds: a remote member whose list cannot be read is left out, and the provider versions it holds
// stay listed with the platforms of their stored zips (Q-REPO-500). Milliseconds, no data.
func TestR_TF_020_AMemberLeftOutListsWhatItHolds(t *testing.T) {
	m := newMem()
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Virtual, Data: m, Resolver: noShadow{}})
	remote := fixtureMember(7, "tf-remote", formats.Remote)
	if err := m.PutVersion(context.Background(), nil, rows.Version{
		RepoID: remote.ID, Name: "acme/inventory", Version: "0.4.0", Protocols: []string{"6.0"},
		Files: []rows.File{{Name: "terraform-provider-inventory_0.4.0_darwin_arm64.zip"}, {Name: "terraform-provider-inventory_0.4.0_SHA256SUMS"}},
	}); err != nil {
		t.Fatal(err)
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "v1/providers/acme/inventory/versions", nil)
	if err != nil {
		t.Fatal(err)
	}
	parts := []formats.MemberDocument{
		{Member: fixtureMember(1, "tf-a", formats.Local), Tier: formats.TierLocal, Doc: providerList("tf-a", "0.3.0")},
		{Member: remote, Tier: formats.TierRemote, Position: 1, Doc: []byte("<html>")},
	}
	out, err := virtualAdapter{}.Merge(rq.Context(), rq, formats.Path{Path: ProviderVersionsPath("acme/inventory")}, parts)
	if err != nil || len(out.LeftOut) != 1 || !out.LeftOut[0].Held {
		t.Fatalf("merge: %v, left out %+v", err, out.LeftOut)
	}
	want := `{"versions":[{"version":"0.4.0","protocols":["6.0"],"platforms":[{"os":"darwin","arch":"arm64"}]},` +
		`{"platforms":[{"arch":"amd64","os":"linux"}],"protocols":["5.0"],"src":"tf-a","version":"0.3.0"}]}`
	if string(out.Doc) != want {
		t.Fatalf("merged %s\nwant     %s", out.Doc, want)
	}
}

// TestR_TF_020_TheDownloadLocationOfAMember: a location that is the member's own archive address of the version, with or without a
// grant and with the subdirectory a remote member adds (Q-TF-60), is the member's and is rewritten to the virtual repository's address
// with that subdirectory; every other location is passed on, also an upstream's that ends as this protocol's archive route does, which a
// remote member whose upstream is another Quader answers (R-TF-017, R-TF-018). Microseconds.
func TestR_TF_020_TheDownloadLocationOfAMember(t *testing.T) {
	const member = "https://q.example/api/terraform/infra/tf-remote/v1/modules/acme/network/aws/1.0.0/"
	archiveURL := func(typ string) string { return member + archiveFile(typ) }
	for _, c := range []struct {
		loc, typ, dir string
		own           bool
	}{
		{member + "archive.tar.gz?qdr_exp=1&qdr_sig=x", ArchiveTarGz, "", true},
		{member + "archive.zip", ArchiveZip, "", true},
		{member + "archive.tar.gz//modules/vpc?qdr_exp=1&qdr_sig=x", ArchiveTarGz, "modules/vpc", true},
		{member + "archive.tar.gz//modules/vpc", ArchiveTarGz, "modules/vpc", true},
		{member + "archive.tar.gz//*?qdr_sig=x", "", "", false},
		{member + "archive.tar.gz/x", "", "", false},
		{"https://q.example/api/terraform/infra/tf-remote/v1/modules/acme/network/aws/1.1.0/archive.zip", "", "", false},
		{"https://q.example/api/terraform/infra/tf-a/v1/modules/acme/network/aws/1.0.0/archive.tar.gz", "", "", false},
		{"https://upstream.example/api/terraform/infra/tf-local/v1/modules/acme/network/aws/1.0.0/archive.tar.gz?qdr_sig=x", "", "", false},
		{"git::https://github.example/acme/terraform-aws-network?ref=v1.0.0", "", "", false},
	} {
		typ, dir, own := ownArchive(c.loc, archiveURL)
		if typ != c.typ || dir != c.dir || own != c.own {
			t.Errorf("ownArchive(%q) = %q, %q, %v; want %q, %q, %v", c.loc, typ, dir, own, c.typ, c.dir, c.own)
		}
	}
	const virtual = "https://q.example/api/terraform/infra/tf-all/v1/modules/acme/network/aws/1.0.0/archive.tar.gz?qdr_member=0123456789abcdef&qdr_sig=x"
	if got, want := withDirectory(virtual, "modules/vpc"), strings.Replace(virtual, "?", "//modules/vpc?", 1); got != want {
		t.Errorf("the virtual repository's answer: %q, want %q", got, want)
	}
}

// TestR_TF_020_TheArchiveAddressCarriesTheTagOfTheMemberThatAnswered: the virtual repository's archive address carries the tag of the
// member whose download answer named it, and not its key (R-EP-018), and the archive route takes that member of the plan alone: no tag, an
// unknown one or the one of a member the plan left out finds none, so no other member's cache stands in for it (Q-TF-87). Microseconds.
func TestR_TF_020_TheArchiveAddressCarriesTheTagOfTheMemberThatAnswered(t *testing.T) {
	const archive = "https://q.example/api/terraform/infra/tf-all/v1/modules/acme/network/aws/1.0.0/archive.tar.gz"
	first, later := fixtureMember(1, "tf-first", formats.Remote), fixtureMember(2, "tf-later", formats.Remote)
	loc := archiveLocation(archive, first.ID)
	if want := archive + "?qdr_member=" + formats.MemberTag(1); loc != want || strings.Contains(loc, "tf-first") {
		t.Fatalf("archiveLocation = %q, want %q", loc, want)
	}
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	ms := []vmember{{pm: formats.PlannedMember{Member: first, Tier: formats.TierRemote}}, {pm: formats.PlannedMember{Member: later, Tier: formats.TierRemote, Position: 1}}}
	if vm := memberTagged(ms, u.Query().Get(paramMember)); vm == nil || vm.pm.Member != first {
		t.Errorf("the member of %q: %+v, want tf-first", loc, vm)
	}
	if vm := memberTagged(ms, formats.MemberTag(later.ID)); vm == nil || vm.pm.Member != later {
		t.Errorf("the member infra/tf-later: %+v", vm)
	}
	for _, name := range []string{"", "tf-first", "infra/tf-first", formats.MemberTag(3)} {
		if vm := memberTagged(ms, name); vm != nil {
			t.Errorf("memberTagged(%q) = %v, want none", name, vm.pm.Member.Name)
		}
	}
	if vm := memberTagged(ms[1:], formats.MemberTag(first.ID)); vm != nil {
		t.Errorf("a member the plan left out was taken: %v", vm.pm.Member.Name)
	}
}

// TestR_TF_020_ARemoteMembersListIsMergedAsItAnswers: a remote member's module list takes part in the merge as the remote answers it when
// addressed (R-TF-017): a version outside the grammar is passed over and the member's other versions stay, a version it holds that its
// upstream's list dropped is listed (Q-REPO-494), and a version its delivery rules refuse is not, though it is in the list and held
// (R-TF-019, remote-curation.md R-CUR-003). Milliseconds, no data.
func TestR_TF_020_ARemoteMembersListIsMergedAsItAnswers(t *testing.T) {
	const pkg = "acme/network/aws"
	ref := fixtureMember(2, "tf-remote", formats.Remote)
	remote, err := repository.WithRules(repository.Repository{ID: "2", Name: ref.Name, Class: repository.Remote, Format: string(ID)},
		rc.AllExceptBlocked, []rules.Rule{{Kind: rc.KindVersion, Name: pkg, Version: "1.2.0", Effect: rc.Block}}, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	m := newMem()
	for _, v := range []string{"0.9.0", "1.2.0"} {
		if err := m.PutVersion(context.Background(), nil, rows.Version{
			RepoID: ref.ID, Name: pkg, Version: v, Kind: rows.KindModule, SortKey: version.Key(v), Files: []rows.File{{Name: "archive.tar.gz"}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Virtual, Data: m, Resolver: noShadow{}, Members: []repository.Repository{remote}})
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "v1/modules/"+pkg+"/versions", nil)
	if err != nil {
		t.Fatal(err)
	}
	parts := []formats.MemberDocument{
		{Member: fixtureMember(1, "tf-a", formats.Local), Tier: formats.TierLocal, Doc: moduleList("tf-a", "1.0.0")},
		{Member: ref, Tier: formats.TierRemote, Position: 1, Doc: moduleList("tf-remote", "1.2.0", "1.1.0", "1.0.0", "1.0.0+build.7")},
	}
	out, err := virtualAdapter{}.Merge(rq.Context(), rq, formats.Path{Path: VersionsDocumentPath(pkg)}, parts)
	if err != nil || len(out.LeftOut) > 0 {
		t.Fatalf("merge: %v, left out %v", err, out.LeftOut)
	}
	var got []string
	for _, e := range fixtureEntries(out.Doc) {
		src, _ := e["src"].(string)
		got = append(got, e["version"].(string)+"@"+src)
	}
	if want := []string{"1.1.0@tf-remote", "1.0.0@tf-a", "0.9.0@"}; !slices.Equal(got, want) {
		t.Fatalf("merged %v, want %v", got, want)
	}
}

// TestR_TF_020_TheMirrorsHostBinding: a mirror request's hostname is looked up without its port, and a request without an endpoint
// binds no host, so no local member is served through the mirror. Microseconds.
func TestR_TF_020_TheMirrorsHostBinding(t *testing.T) {
	bound := qname.Repo{Project: "infra", Key: "tf-all"}
	rq := &formats.Request{Endpoint: formats.EndpointFacts{HostRoot: func(host string) qname.Repo {
		if host == "tf.example.com" {
			return bound
		}
		return qname.Repo{}
	}}}
	for host, want := range map[string]qname.Repo{"tf.example.com": bound, "tf.example.com:8443": bound, "registry.terraform.io": {}} {
		if got := boundRoot(rq, host); got != want {
			t.Errorf("boundRoot(%q) = %v, want %v", host, got, want)
		}
	}
	if got := boundRoot(&formats.Request{}, "tf.example.com"); !got.IsZero() {
		t.Errorf("a request without an endpoint binds %v", got)
	}
}
