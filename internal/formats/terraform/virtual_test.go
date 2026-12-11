package terraform

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/qname"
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

// TestR_TF_020_TheDownloadLocationOfAMember: a location that names a member's archive of the version is the member's own and is
// rewritten to the virtual repository's address; an upstream's location is passed on. Microseconds.
func TestR_TF_020_TheDownloadLocationOfAMember(t *testing.T) {
	for _, c := range []struct {
		loc, typ string
		own      bool
	}{
		{"https://q.example/api/terraform/infra/tf-a/v1/modules/acme/network/aws/1.0.0/archive.tar.gz?grant=x", ArchiveTarGz, true},
		{"https://q.example/api/terraform/infra/tf-a/v1/modules/acme/network/aws/1.0.0/archive.zip", ArchiveZip, true},
		{"https://q.example/api/terraform/infra/tf-a/v1/modules/acme/network/aws/1.1.0/archive.zip", "", false},
		{"git::https://github.example/acme/terraform-aws-network?ref=v1.0.0", "", false},
	} {
		typ, own := ownArchive(c.loc, "acme/network/aws", "1.0.0")
		if typ != c.typ || own != c.own {
			t.Errorf("ownArchive(%q) = %q, %v; want %q, %v", c.loc, typ, own, c.typ, c.own)
		}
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
