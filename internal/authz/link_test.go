package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
)

// linkSub is the link subject of a request on the link route, as edge.SubjectOf builds it: the one file the link opens, or none.
func linkSub(endpoint, repo, path string) Subject {
	s := Subject{Kind: principal.KindLink, Name: "qdr_lnk_7Hq2", TokenID: "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12", AuthMethod: "link", Endpoint: endpoint}
	if repo != "" {
		s.Link = &LinkTarget{Repo: qr(repo), Path: path}
	}
	return s
}

// TestR_AUTHZ_044_TheLinkSubjectReadsExactlyOneFile: the link subject reads the artifact at its link's path of its link's local
// repository and nothing else - no other path, no listing, no description, no wiki, no write, no other repository, nothing through a
// virtual repository, nothing of a remote one - whatever the repository's level (a private repository is the point of a link); a link
// that opens nothing reads nothing. Every ceiling binds it: an endpoint's exposure, a Bastion's distribution. It holds no role, is not
// internal and never populates (storage.md R-STOR-113).
func TestR_AUTHZ_044_TheLinkSubjectReadsExactlyOneFile(t *testing.T) {
	f := exposureFixture().repo("generic-remote", "remote", "generic", "").levels("generic-local", "private", "private").
		distribute(bastionPartners, "generic-other")
	e := newTestEngine(t, f, func(o *Options) { o.Ceiling = exposureCeiling() })
	const file = "releases/1.0/app.zip"
	sub := linkSub("default", "generic-local", file)
	n := 0
	runAuthzCases(t, e, []authzCase{
		{"the file of a private repository", sub, read("generic-local", "", file), Allow, ReasonAllowLink, ""},
		{"another path of the repository", sub, read("generic-local", "", "releases/1.0/other.zip"), DenyHidden, ReasonNoGrant, Read},
		{"the file's folder as a listing", sub, Coordinate{Repository: qr("generic-local"), Path: "releases/1.0", Kind: KindMetadata, Listing: true, Actions: []Action{Read}}, DenyHidden, ReasonNoGrant, Read},
		{"the file's description, a metadata read", sub, Coordinate{Repository: qr("generic-local"), Path: file, Kind: KindMetadata, Actions: []Action{Read}}, DenyHidden, ReasonNoGrant, Read},
		{"the file as a listing", sub, Coordinate{Repository: qr("generic-local"), Path: file, Kind: KindArtifact, Listing: true, Actions: []Action{Read}}, DenyHidden, ReasonNoGrant, Read},
		{"the wiki", sub, Coordinate{Repository: qr("generic-local"), Path: file, Kind: KindArtifact, Part: PartWiki, Actions: []Action{Read}}, DenyHidden, ReasonNoGrant, Read},
		{"a deploy to the file's path", sub, write("generic-local", "", file, Deploy), DenyHidden, ReasonNoGrant, Deploy},
		{"the same path of another repository", sub, read("generic-other", "", file), DenyHidden, ReasonNoGrant, Read},
		{"the file through a virtual repository", sub, Coordinate{Repository: qr("generic-local"), Addressed: qr("files-virtual"), Path: file, Kind: KindArtifact, Actions: []Action{Read}}, DenyHidden, ReasonNoGrant, Read},
		{"the virtual repository itself", sub, read("files-virtual", "", file), DenyHidden, ReasonNoGrant, Read},
		{"a remote repository's file", linkSub("default", "generic-remote", file), read("generic-remote", "", file), DenyHidden, ReasonNoGrant, Read},
		{"a link that opens nothing", linkSub("default", "", ""), read("generic-local", "", file), DenyHidden, ReasonNoGrant, Read},
		{"R-EP-013 the exposure of a further endpoint binds it", linkSub("customers", "generic-local", "internal/x.bin"), read("generic-local", "", "internal/x.bin"), DenyHidden, ReasonExposure, Read},
		{"R-EP-013 an exposed file on a further endpoint", linkSub("customers", "generic-local", file), read("generic-local", "", file), Allow, ReasonAllowLink, ""},
		{"R-AUTHZ-043 through a Bastion that does not distribute the repository", through(sub, bastionPartners), read("generic-local", "", file), DenyHidden, ReasonDistribution, Read},
		{"R-AUTHZ-043 through a Bastion that distributes it", through(linkSub("default", "generic-other", file), bastionPartners), read("generic-other", "", file), Allow, ReasonAllowLink, ""},
	}, &n)
	idx, err := e.Begin(t.Context(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if idx.rolesOf(sub) != 0 || e.capabilities(idx, sub) != 0 || sub.Internal() {
		t.Fatal("the link subject holds a role, a capability or is internal")
	}
	if got := e.readShapeOf(e.newEvalState(idx, sub), sub, idx.repo(qr("generic-local")), true, PartArtifacts); got != ReadRows {
		t.Fatalf("shape on its repository %v, want rows", got)
	}
	if got := e.readShapeOf(e.newEvalState(idx, sub), sub, idx.repo(qr("generic-other")), true, PartArtifacts); got != ReadNone {
		t.Fatalf("shape on another repository %v, want none", got)
	}
}
