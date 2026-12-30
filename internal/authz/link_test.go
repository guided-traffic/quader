package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
)

// linkSub is the link subject of a request on the link route, as edge.SubjectOf builds it: the one file the link opens, or none, made by
// alice, a developer who may read and deploy everywhere in the fixtures.
func linkSub(endpoint, repo, path string) Subject {
	return linkBy(endpoint, repo, path, creatorOf(aliceSub))
}

// linkBy is linkSub made by the creator given (nil: unknown).
func linkBy(endpoint, repo, path string, creator *LinkCreator) Subject {
	s := Subject{Kind: principal.KindLink, Name: "qdr_lnk_7Hq2", TokenID: "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12", AuthMethod: "link", Endpoint: endpoint}
	if repo != "" {
		s.Link = &LinkTarget{Repo: qr(repo), Path: path, Creator: creator}
	}
	return s
}

// creatorOf is a principal as the stage reads it for a link's creator: active, with its groups.
func creatorOf(sub Subject) *LinkCreator {
	return &LinkCreator{ID: sub.ID, Kind: sub.Kind, Name: sub.Name, Active: true, Groups: sub.Groups}
}

// TestR_STOR_112_ALinkOpensOnlyWhileItsCreatorMayReadAndDeploy: a link opens its file only while its creator is an active user whose own
// decision allows read of the artifact and deploy on the file's path (Q-STOR-645, Q-STOR-70150): a creator who may do both opens it, also
// on an endpoint and through a Bastion that bind the request and not the creator; a creator who holds one of the two or neither, a
// disabled one, an unknown one, a service account and a CI mapping that may do both open nothing, each with the refusal of a link that
// opens nothing. The creator's access comes back with its grant: nothing is stored about the refusal.
func TestR_STOR_112_ALinkOpensOnlyWhileItsCreatorMayReadAndDeploy(t *testing.T) {
	const idDepositor, idReader = "user-depositor", "user-reader"
	f := exposureFixture().levels("generic-local", "private", "private").distribute(bastionPartners, "generic-other").
		policy(policyDef{name: "bot-deploy", selectors: []string{"@any"}, entries: map[string][]string{
			idBot: {"read", "deploy"}, idDepositor: {"deploy"}, idReader: {"read"},
		}})
	e := newTestEngine(t, f, func(o *Options) { o.Ceiling = exposureCeiling() })
	const file = "releases/1.0/app.zip"
	disabled := creatorOf(aliceSub)
	disabled.Active = false
	ci := &LinkCreator{ID: "ci-mapping-1", Kind: principal.KindCI, Name: "gitlab/deploy", Active: true}
	bot := &LinkCreator{ID: idBot, Kind: principal.KindServiceAccount, Name: "ci-bot", Active: true}
	n := 0
	runAuthzCases(t, e, []authzCase{
		{"a creator who may read and deploy opens the file", linkSub("default", "generic-local", file), read("generic-local", "", file), Allow, ReasonAllowLink, ""},
		{"through a Bastion's endpoint the creator's own decision counts", through(linkSub("default", "generic-other", file), bastionPartners), read("generic-other", "", file), Allow, ReasonAllowLink, ""},
		{"a creator with deploy alone", linkBy("default", "generic-local", file, creatorOf(userSub(idDepositor, "depositor"))), read("generic-local", "", file), DenyHidden, ReasonNoGrant, Read},
		{"a creator with read alone", linkBy("default", "generic-local", file, creatorOf(userSub(idReader, "reader"))), read("generic-local", "", file), DenyHidden, ReasonNoGrant, Read},
		{"a creator with neither", linkBy("default", "generic-local", file, creatorOf(carolSub)), read("generic-local", "", file), DenyHidden, ReasonNoGrant, Read},
		{"a disabled creator", linkBy("default", "generic-local", file, disabled), read("generic-local", "", file), DenyHidden, ReasonNoGrant, Read},
		{"an unknown creator", linkBy("default", "generic-local", file, nil), read("generic-local", "", file), DenyHidden, ReasonNoGrant, Read},
		{"a service account that may deploy", linkBy("default", "generic-local", file, bot), read("generic-local", "", file), DenyHidden, ReasonNoGrant, Read},
		{"a CI mapping", linkBy("default", "generic-local", file, ci), read("generic-local", "", file), DenyHidden, ReasonNoGrant, Read},
	}, &n)
	if _, ok := LinkCreatorSubject(bot); ok {
		t.Fatal("a service account is a link creator's subject")
	}
	if sub, ok := LinkCreatorSubject(creatorOf(aliceSub)); !ok || sub.Endpoint != "" || sub.Bastion != "" || sub.Scope != nil || sub.ID != idAlice {
		t.Fatalf("the creator's subject carries a request's ceiling: %+v", sub)
	}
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
