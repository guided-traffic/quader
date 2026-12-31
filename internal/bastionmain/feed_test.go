package bastionmain

import (
	"encoding/base64"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_015_TheMappingTableOfTheFeed: every row of the table of R-BAS-015, from the stored event to the
// entries it yields.
func TestR_BAS_015_TheMappingTableOfTheFeed(t *testing.T) {
	const (
		tok1, tok2 = "0192f1c4-0000-7000-8000-0000000000a1", "0192f1c4-0000-7000-8000-0000000000a2"
		u1, sa1    = "0192f1c4-0000-7000-8000-0000000000c1", "0192f1c4-0000-7000-8000-0000000000c2"
		u2         = "0192f1c4-0000-7000-8000-0000000000c3"
	)
	cases := []struct {
		name string
		ev   FeedEvent
		want []rawEntry
	}{
		{"token.revoked names its token", FeedEvent{Action: audit.EventTokenRevoked, ResourceID: tok1}, []rawEntry{{kind: iface.FeedToken, tokens: []string{tok1}}}},
		{
			"token.rotated names the predecessor",
			FeedEvent{Action: audit.EventTokenRotated, ResourceID: tok2, Details: []byte(`{"predecessor":"` + tok1 + `"}`)},
			[]rawEntry{{kind: iface.FeedToken, tokens: []string{tok1}}},
		},
		{
			"ci.token.revoked names every token",
			FeedEvent{Action: audit.EventCITokenRevoked, Details: []byte(`{"tokenIds":["` + tok1 + `","` + tok2 + `"]}`)},
			[]rawEntry{{kind: iface.FeedToken, tokens: []string{tok1, tok2}}},
		},
		{"a revoked token whose ID is missing drops every answer", FeedEvent{Action: audit.EventTokenRevoked}, []rawEntry{{kind: iface.FeedGrants}}},
		{
			"R-STOR-112 file.link.revoked names every link, a publisher's revoke and a file's delete alike",
			FeedEvent{Action: audit.EventFileLinkRevoked, Details: []byte(`{"linkIds":["` + tok1 + `","` + tok2 + `"],"reason":"file_deleted"}`)},
			[]rawEntry{{kind: iface.FeedToken, tokens: []string{tok1, tok2}}},
		},
		{"a revoked link whose IDs are missing drops every answer", FeedEvent{Action: audit.EventFileLinkRevoked}, []rawEntry{{kind: iface.FeedGrants}}},
		{"user.disabled", FeedEvent{Action: audit.EventUserDisabled, ResourceID: u1}, []rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1}}}},
		{"user.deleted", FeedEvent{Action: audit.EventUserDeleted, ResourceID: u1}, []rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1}}}},
		{"serviceaccount.disabled", FeedEvent{Action: audit.EventSADisabled, ResourceID: sa1}, []rawEntry{{kind: iface.FeedPrincipal, principals: []string{sa1}}}},
		{"serviceaccount.deleted", FeedEvent{Action: audit.EventSADeleted, ResourceID: sa1}, []rawEntry{{kind: iface.FeedPrincipal, principals: []string{sa1}}}},
		{
			"user.groups.synced that removed a group",
			FeedEvent{Action: audit.EventUserGroupsSynced, ResourceID: u1, Details: []byte(`{"added":[],"removed":["devs"]}`)},
			[]rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1}}},
		},
		{
			"R-BAS-096 user.groups.synced that added a group names the user, whose rule at a Bastion's place may change",
			FeedEvent{Action: audit.EventUserGroupsSynced, ResourceID: u1, Details: []byte(`{"added":["devs"],"removed":[]}`)},
			[]rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1}}},
		},
		{"user.groups.synced that changed no group yields none", FeedEvent{Action: audit.EventUserGroupsSynced, ResourceID: u1, Details: []byte(`{"added":[],"removed":[]}`)}, nil},
		{
			"group.members.changed names every removed and every added member by its ID, whatever its name reads",
			FeedEvent{
				Action:  audit.EventGroupMembersChanged,
				Details: []byte(`{"added":[{"member":"carol","memberId":"` + u2 + `","source":"api"}],"removed":[{"member":"alice","memberId":"` + u1 + `","source":"api"},{"member":"…","memberId":"` + sa1 + `","source":"api"},{"member":"alice","memberId":"` + u1 + `","source":"scim"}]}`),
			},
			[]rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1, sa1, u2}}},
		},
		{
			"group.members.changed with a member that has no ID drops every answer",
			FeedEvent{Action: audit.EventGroupMembersChanged, Details: []byte(`{"added":[],"removed":[{"member":"alice","memberId":"` + u1 + `","source":"api"},{"member":"ci-bot","source":"api"}]}`)},
			[]rawEntry{{kind: iface.FeedGrants}},
		},
		{
			"group.members.changed whose list does not read drops every answer",
			FeedEvent{Action: audit.EventGroupMembersChanged, Details: []byte(`{"added":[],"removed":"alice"}`)},
			[]rawEntry{{kind: iface.FeedGrants}},
		},
		{
			"R-BAS-096 group.members.changed that only added members names them, whose rule at a Bastion's place may change",
			FeedEvent{Action: audit.EventGroupMembersChanged, Details: []byte(`{"added":[{"member":"carol","memberId":"` + u2 + `","source":"api"}],"removed":[]}`)},
			[]rawEntry{{kind: iface.FeedPrincipal, principals: []string{u2}}},
		},
		{
			"R-AUTH-044 an addition to a group that marks its members external narrows the added member",
			FeedEvent{
				Action:  audit.EventGroupMembersChanged,
				Details: []byte(`{"added":[{"member":"carol","memberId":"` + u2 + `","source":"manual"}],"removed":[{"member":"alice","memberId":"` + u1 + `","source":"manual"}],"membersExternal":true}`),
			},
			[]rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1, u2}}},
		},
		{
			"R-AUTH-044 user.groups.synced that joined a group marking its members external narrows the user",
			FeedEvent{Action: audit.EventUserGroupsSynced, ResourceID: u1, Details: []byte(`{"added":["partners"],"removed":[],"externalAdded":true}`)},
			[]rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1}}},
		},
		{
			"authz.role.unbound from a user",
			FeedEvent{Action: "authz.role.unbound", Details: []byte(`{"role":"admin","principal":"user:alice","principalId":"` + u1 + `"}`)},
			[]rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1}}},
		},
		{
			"authz.role.unbound from a service account",
			FeedEvent{Action: "authz.role.unbound", Details: []byte(`{"role":"admin","principal":"sa:ci","principalId":"` + sa1 + `"}`)},
			[]rawEntry{{kind: iface.FeedPrincipal, principals: []string{sa1}}},
		},
		{"authz.role.unbound from a group", FeedEvent{Action: "authz.role.unbound", Details: []byte(`{"role":"admin","principal":"group:devs","principalId":"` + u1 + `"}`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"authz.role.unbound from authenticated", FeedEvent{Action: "authz.role.unbound", Details: []byte(`{"role":"reader","principal":"authenticated","principalId":"x"}`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"group.deleted", FeedEvent{Action: audit.EventGroupDeleted}, []rawEntry{{kind: iface.FeedGrants}}},
		{"authz.policy.deleted", FeedEvent{Action: "authz.policy.deleted"}, []rawEntry{{kind: iface.FeedGrants}}},
		{"authz.policy.updated", FeedEvent{Action: "authz.policy.updated"}, []rawEntry{{kind: iface.FeedGrants}}},
		{"authz.settings.changed", FeedEvent{Action: "authz.settings.changed"}, []rawEntry{{kind: iface.FeedGrants}}},
		{
			"authz.settings.changed that lowered the artifacts level drops every answer and asks for the handshake",
			FeedEvent{Action: "authz.settings.changed", Details: []byte(`{"before":{"visibility.artifacts":"public"},"after":{"visibility.artifacts":"internal"}}`)},
			[]rawEntry{{kind: iface.FeedGrants}, {kind: iface.FeedSettings}},
		},
		{
			"authz.settings.changed that only raised levels keeps the answers and asks for the handshake",
			FeedEvent{Action: "authz.settings.changed", Details: []byte(`{"before":{"visibility.artifacts":"private","visibility.wiki":"private"},"after":{"visibility.artifacts":"public","visibility.wiki":"internal"}}`)},
			[]rawEntry{{kind: iface.FeedSettings}},
		},
		{
			"authz.settings.changed that raised the wiki only asks for nothing",
			FeedEvent{Action: "authz.settings.changed", Details: []byte(`{"before":{"visibility.wiki":"private"},"after":{"visibility.wiki":"internal"}}`)},
			nil,
		},
		{
			"authz.settings.changed that raised a level and changed another setting drops every answer",
			FeedEvent{Action: "authz.settings.changed", Details: []byte(`{"before":{"visibility.wiki":"private","cacheFillAction":"deploy"},"after":{"visibility.wiki":"internal","cacheFillAction":"read"}}`)},
			[]rawEntry{{kind: iface.FeedGrants}},
		},
		{
			"authz.settings.changed that unlisted a repository drops every answer (R-GENERIC-018)",
			FeedEvent{Action: "authz.settings.changed", Details: []byte(`{"before":{"unlisted":false},"after":{"unlisted":true}}`)},
			[]rawEntry{{kind: iface.FeedGrants}},
		},
		{"ci.issuer.updated", FeedEvent{Action: audit.EventCIIssuerUpdated}, []rawEntry{{kind: iface.FeedGrants}}},
		{"ci.issuer.disabled", FeedEvent{Action: audit.EventCIIssuerDisabled}, []rawEntry{{kind: iface.FeedGrants}}},
		{"ci.issuer.deleted", FeedEvent{Action: audit.EventCIIssuerDeleted}, []rawEntry{{kind: iface.FeedGrants}}},
		{"ci.mapping.updated", FeedEvent{Action: audit.EventCIMappingUpdated}, []rawEntry{{kind: iface.FeedGrants}}},
		{"ci.mapping.disabled", FeedEvent{Action: audit.EventCIMappingDisabled}, []rawEntry{{kind: iface.FeedGrants}}},
		{"ci.mapping.deleted", FeedEvent{Action: audit.EventCIMappingDeleted}, []rawEntry{{kind: iface.FeedGrants}}},
		{"the exposure of the default endpoint", FeedEvent{Action: "endpoint.exposure.updated", Details: []byte(`{"endpoint":"default","name":"x","repository":"r","epoch":1}`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"the exposure of the default endpoint, deleted", FeedEvent{Action: "endpoint.exposure.deleted", Details: []byte(`{"endpoint":"default"}`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"the exposure of another endpoint is none of a Bastion's business", FeedEvent{Action: "endpoint.exposure.updated", Details: []byte(`{"endpoint":"customers"}`)}, nil},
		{"settings.auth.changed that leaves anonymous access as it was", FeedEvent{
			Action:  audit.EventSettingsAuthChanged,
			Details: []byte(`{"before":{"anonymousAccess":true},"after":{"anonymousAccess":true,"patMaxTTLSeconds":60}}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"settings.auth.changed asks the handshake again and drops nothing", FeedEvent{
			Action:  audit.EventSettingsAuthChanged,
			Details: []byte(`{"before":{"expiryNoticeSeconds":null},"after":{"expiryNoticeSeconds":3600}}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"R-BAS-093 a Bastion's configuration changed: every Bastion handshakes again and drops nothing", FeedEvent{
			Action: audit.EventBastionConfigurationChanged, Details: []byte(`{"parts":["mode"],"before":{"mode":"enforce"},"after":{"mode":"audit"}}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"R-BAS-096 a rule of a Bastion's place updated keeps its callers: the handshake brings its figures", FeedEvent{
			Action: audit.EventBastionConfigurationChanged, Details: []byte(`{"parts":["rules"],"rule":"r-devs"}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"R-BAS-096 a rule of a Bastion's place created or deleted stales the answers naming the rules it names", FeedEvent{
			Action: audit.EventBastionConfigurationChanged, Details: []byte(`{"parts":["rules"],"rule":"r-devs","resolveAgain":["r-ops","kind-user","r-ops","not a rule id"]}`),
		}, []rawEntry{{kind: iface.FeedSettings}, {kind: iface.FeedRule, rules: []string{"r-ops", "kind-user"}}}},
		{"R-BAS-128 the installation's form of a time changed: every Bastion handshakes again for its display and drops nothing", FeedEvent{
			Action: audit.EventTimeFormatChanged, Details: []byte(`{"from":"dmy-weekday","to":"iso"}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"R-BAS-128 the installation's theme changed: every Bastion handshakes again for its display and drops nothing", FeedEvent{
			Action: audit.EventThemeChanged, Details: []byte(`{"from":"warm","to":"cold"}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"R-BAS-057 the default endpoint's host_roots changed: every Bastion handshakes again for the binding and drops nothing", FeedEvent{
			Action: audit.EventEndpointHostRootsChanged, Details: []byte(`{"endpoint":"default","before":{"mirror.example.com":"web/docker-hub"},"after":{"mirror.example.com":"web/docker-local"}}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"R-BAS-012 the default endpoint narrowed: exposure from everything to its rules", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"exposure":"rules"`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"R-BAS-012 the default endpoint narrowed: no fetch from an upstream any more", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"cacheFill":false`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"R-BAS-012 the default endpoint narrowed: a token type gone while another came", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"tokenTypes":["cit","lnk"]`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"R-BAS-012 the default endpoint narrowed: no package route any more", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"surface":["files"]`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"R-BAS-012 the default endpoint narrowed: no token as a password any more", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"basic":false`)}, []rawEntry{{kind: iface.FeedGrants}, {kind: iface.FeedSettings}}},
		{"R-BAS-012 the default endpoint narrowed: only tokens bound to it", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"boundTokensOnly":true`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"R-BAS-012 the default endpoint narrowed: registry tokens of a shorter life", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"registryTokenSeconds":60`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"R-BAS-012 the default endpoint narrowed: a key of the ring taken out", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"registryKeys":["a1b2c3d4e5f60718"]`)}, []rawEntry{{kind: iface.FeedGrants}}},
		{"R-BAS-012 a key added to the ring narrows nothing", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"registryKeys":["3f0c9a51d27be864","77aa00ff12345678","a1b2c3d4e5f60718"]`)}, nil},
		{"R-BAS-012 the default endpoint narrowed: no request without a credential any more", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"anonymous":false`)}, []rawEntry{{kind: iface.FeedSettings}}},
		{"R-BAS-012 the default endpoint narrowed: no anonymous request and a token type gone", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"anonymous":false,"tokenTypes":["sat"]`)}, []rawEntry{{kind: iface.FeedGrants}, {kind: iface.FeedSettings}}},
		{"R-BAS-012 the default endpoint narrowed: a value that does not read counts as narrower in both", FeedEvent{Action: audit.EventEndpointAccessChanged, Details: accessPair(narrowAccessBase, `"exposure":7`)}, []rawEntry{{kind: iface.FeedGrants}, {kind: iface.FeedSettings}}},
		{"R-BAS-012 the default endpoint widened in every member yields none", FeedEvent{
			Action:  audit.EventEndpointAccessChanged,
			Details: accessPair(`"exposure":"rules","cacheFill":false,"surface":[],"tokenTypes":["sat"],"boundTokensOnly":true,"anonymous":false,"basic":false,"registryTokenSeconds":60,"registryKeys":["a1b2c3d4e5f60718"]`, narrowAccessBase),
		}, nil},
		{"a lowered project level asks the handshake again and drops every answer", FeedEvent{
			Action:  audit.EventProjectVisibilityChanged,
			Details: []byte(`{"before":"public","after":"internal"}`),
		}, []rawEntry{{kind: iface.FeedSettings}, {kind: iface.FeedGrants}}},
		{"a raised project level asks the handshake again only", FeedEvent{
			Action:  audit.EventProjectVisibilityChanged,
			Details: []byte(`{"before":"private","after":"public"}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"an unreadable project level pair is read as a lowering", FeedEvent{
			Action:  audit.EventProjectVisibilityChanged,
			Details: []byte(`{}`),
		}, []rawEntry{{kind: iface.FeedSettings}, {kind: iface.FeedGrants}}},
		{"a user flagged external is dropped from what a Bastion keeps for it", FeedEvent{
			Action: audit.EventUserExternalChanged, ResourceID: u1,
			Details: []byte(`{"before":false,"after":true}`),
		}, []rawEntry{{kind: iface.FeedPrincipal, principals: []string{u1}}}},
		{"a user whose external flag is cleared widens only", FeedEvent{
			Action: audit.EventUserExternalChanged, ResourceID: u1,
			Details: []byte(`{"before":true,"after":false}`),
		}, nil},
		{"R-AUTH-044 a group that marks its members external drops every permission answer", FeedEvent{
			Action: audit.EventGroupExternalChanged, Details: []byte(`{"before":false,"after":true}`),
		}, []rawEntry{{kind: iface.FeedGrants}}},
		{"R-AUTH-044 a group whose switch is turned off widens only", FeedEvent{
			Action: audit.EventGroupExternalChanged, Details: []byte(`{"before":true,"after":false}`),
		}, nil},
		{"npm.unpublish names the repository", FeedEvent{Action: audit.EventNPMUnpublish, Repository: "web/npm-local"}, []rawEntry{{kind: iface.FeedContent, repository: "web/npm-local"}}},
		{"package.deleted names the repository", FeedEvent{Action: audit.EventPackageDeleted, Repository: "web/nuget-local"}, []rawEntry{{kind: iface.FeedContent, repository: "web/nuget-local"}}},
		{"a withdrawal without a repository yields no entry", FeedEvent{Action: audit.EventPackageDeleted}, nil},
		{"oci.manifest.deleted names the repository", FeedEvent{Action: audit.EventOCIManifestDeleted, Repository: "web/docker-local"}, []rawEntry{{kind: iface.FeedContent, repository: "web/docker-local"}}},
		{"ollama.manifest.deleted names the repository", FeedEvent{Action: audit.EventOllamaManifestDeleted, Repository: "ai/ollama-local"}, []rawEntry{{kind: iface.FeedContent, repository: "ai/ollama-local"}}},
		{"deb.package.deleted names the repository", FeedEvent{Action: audit.EventDebPackageDeleted, Repository: "web/apt"}, []rawEntry{{kind: iface.FeedContent, repository: "web/apt"}}},
		{"deb.coordinates.changed that took a file out of a suite names the repository", FeedEvent{
			Action: audit.EventDebCoordinatesChanged, Repository: "web/apt",
			Details: []byte(`{"path":"pool/h/hello/hello_1.0-1_amd64.deb","added":[],"removed":[{"distribution":"stable","component":"main"}]}`),
		}, []rawEntry{{kind: iface.FeedContent, repository: "web/apt"}}},
		{"deb.coordinates.changed that only listed a file in more suites narrows nothing", FeedEvent{
			Action: audit.EventDebCoordinatesChanged, Repository: "web/apt",
			Details: []byte(`{"path":"pool/h/hello/hello_1.0-1_amd64.deb","added":[{"distribution":"stable","component":"main"}],"removed":[]}`),
		}, nil},
		{"repository.signing_key.promoted names the repository", FeedEvent{Action: audit.EventRepoSigningKeyPromoted, Repository: "web/apt"}, []rawEntry{{kind: iface.FeedContent, repository: "web/apt"}}},
		{"repository.signing_key.retired names the repository", FeedEvent{Action: audit.EventRepoSigningKeyRetired, Repository: "web/apt"}, []rawEntry{{kind: iface.FeedContent, repository: "web/apt"}}},
		{"ansible.version.deleted names the repository", FeedEvent{Action: audit.EventAnsibleVersionDeleted, Repository: "web/galaxy"}, []rawEntry{{kind: iface.FeedContent, repository: "web/galaxy"}}},
		{"a deleted manifest without a repository yields no entry", FeedEvent{Action: audit.EventOCIManifestDeleted}, nil},
		{"ansible.tombstone.cleared frees a number and yields none", FeedEvent{Action: audit.EventAnsibleTombstoneCleared, Repository: "web/galaxy"}, nil},
		{"repository.disabled drops every answer", FeedEvent{Action: audit.EventRepositoryDisabled, Repository: "web/npm-local"}, []rawEntry{{kind: iface.FeedGrants}}},
		{"repository.deleted drops every answer", FeedEvent{Action: "repository.deleted", Repository: "web/npm-local"}, []rawEntry{{kind: iface.FeedGrants}}},
		{"repository.updated that added a member to a virtual repository drops every answer", FeedEvent{
			Action: "repository.updated", Repository: "web/npm-all",
			Details: []byte(`{"class":"virtual","format":"npm","changes":["virtual"],"project":"web","membersAdded":["web/npm-new"]}`),
		}, []rawEntry{{kind: iface.FeedGrants}}},
		{"repository.updated that changed a virtual repository and added no member yields none", FeedEvent{
			Action: "repository.updated", Repository: "web/npm-all", Details: []byte(`{"class":"virtual","format":"npm","changes":["virtual"],"project":"web"}`),
		}, nil},
		{"repository.updated with an empty list of members yields none", FeedEvent{
			Action: "repository.updated", Repository: "web/npm-all", Details: []byte(`{"class":"virtual","format":"npm","changes":["virtual"],"membersAdded":[]}`),
		}, nil},
		{"repository.updated that gave a remote another upstream address drops every answer, and the entry names no address", FeedEvent{
			Action: "repository.updated", Repository: "web/docker-hub",
			Details: []byte(`{"class":"remote","format":"oci","changes":["description","remote"],"project":"web","anotherAddress":true,` +
				`"upstream":{"from":"https://registry-1.docker.io","to":"https://mirror.example.org"}}`),
		}, []rawEntry{{kind: iface.FeedGrants}}},
		{"repository.updated that changed a remote's section and not its address, a secret sent again among it, yields none", FeedEvent{
			Action: "repository.updated", Repository: "web/docker-hub", Details: []byte(`{"class":"remote","format":"oci","changes":["remote"],"project":"web"}`),
		}, nil},
		// R-BAS-133: the disable is a member of the registration's configuration; every Bastion handshakes again and applies its own.
		{"bastion.disabled asks for the handshake", FeedEvent{Action: audit.EventBastionDisabled, ResourceID: u1}, []rawEntry{{kind: iface.FeedSettings}}},
		{"bastion.enabled asks for the handshake", FeedEvent{Action: audit.EventBastionEnabled, ResourceID: u1}, []rawEntry{{kind: iface.FeedSettings}}},
		// R-BAS-138: the live deployments are the configuration's member deployments; every Bastion handshakes again for its share.
		{"R-BAS-138 a deployment that joined asks for the handshake and drops nothing", FeedEvent{
			Action: audit.EventBastionDeploymentsChanged, ResourceID: u1, Details: []byte(`{"before":1,"after":2}`),
		}, []rawEntry{{kind: iface.FeedSettings}}},
		{"bastion.deleted concerns no caller", FeedEvent{Action: audit.EventBastionDeleted, ResourceID: u1}, nil},
		{"user.updated removes a pending link no caller holds", FeedEvent{Action: audit.EventUserUpdated, ResourceID: u1}, nil},
		{"group.updated removes no membership", FeedEvent{Action: audit.EventGroupUpdated, ResourceID: u1}, nil},
		{"authz.ownership.removed bounds writes", FeedEvent{Action: "authz.ownership.removed"}, nil},
		{"package.published reserves numbers", FeedEvent{Action: audit.EventPackagePublished, Repository: "web/npm-local"}, nil},
		{"an event of no table row", FeedEvent{Action: "project.updated"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := mapEvent(c.ev, "default")
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("entries = %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestR_BAS_015_ANarrowingYieldsContentAndAGlobalClaimGrants: repository.narrowed yields the content of its repository, and
// repository.claims_changed reads its added list: claims of scope members yield content, a global claim yields grants, a
// change that only removed claims yields none, and a repository that is not named yields grants (Q-BAS-146). The removed list
// of the claims event, a list of strings, is not read as the member list of group.members.changed.
func TestR_BAS_015_ANarrowingYieldsContentAndAGlobalClaimGrants(t *testing.T) {
	content := []rawEntry{{kind: iface.FeedContent, repository: "web/npm-local"}}
	grants := []rawEntry{{kind: iface.FeedGrants}}
	cases := []struct {
		name string
		ev   FeedEvent
		want []rawEntry
	}{
		{"narrowed", FeedEvent{Action: audit.EventRepositoryNarrowed, Repository: "web/npm-remote", Details: []byte(`{"class":"remote","format":"npm","project":"web","parts":["excludeAdded"]}`)}, []rawEntry{{kind: iface.FeedContent, repository: "web/npm-remote"}}},
		{"narrowed without a repository", FeedEvent{Action: audit.EventRepositoryNarrowed}, grants},
		{"a members claim", FeedEvent{Action: "repository.claims_changed", Repository: "web/npm-local", Details: []byte(`{"source":"auto","added":[{"pattern":"@acme/lib","scope":"members"}],"removed":[],"claimsVersion":2}`)}, content},
		{"a global claim among members claims", FeedEvent{Action: "repository.claims_changed", Repository: "web/npm-local", Details: []byte(`{"source":"manual","added":[{"pattern":"@a/*","scope":"members"},{"pattern":"@b/*","scope":"global"}],"removed":[],"claimsVersion":2}`)}, grants},
		{"a removal only", FeedEvent{Action: "repository.claims_changed", Repository: "web/npm-local", Details: []byte(`{"source":"manual","added":[],"removed":["@a/*"],"claimsVersion":3}`)}, nil},
		{"a claim without a repository", FeedEvent{Action: "repository.claims_changed", Details: []byte(`{"source":"auto","added":[{"pattern":"x","scope":"members"}],"removed":[],"claimsVersion":2}`)}, grants},
		{"details that do not read", FeedEvent{Action: "repository.claims_changed", Repository: "web/npm-local", Details: []byte(`{"added":"x"}`)}, grants},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mapEvent(c.ev, "default"); !reflect.DeepEqual(got, c.want) {
				t.Errorf("entries = %+v, want %+v", got, c.want)
			}
		})
	}
	for _, name := range []string{audit.EventRepositoryNarrowed, "repository.claims_changed"} {
		if !slices.Contains(FeedActions(), name) {
			t.Errorf("%s is not among the actions the feed reads", name)
		}
	}
}

// TestR_BAS_015_EveryJournaledEventIsClassified is driven by the audit registry: every event the revocation journal
// copies is either read by the feed (FeedActions) or listed with its reason in the set of events that yield no
// entry (NoFeedEntry), never both, so a new journaled event fails here until someone decides whether it narrows
// what a Bastion may keep. Every action the feed reads is a registered transactional event, and an event of the
// no-entry set yields no entry.
func TestR_BAS_015_EveryJournaledEventIsClassified(t *testing.T) {
	read := map[string]bool{}
	for _, name := range FeedActions() {
		read[name] = true
		typ, ok := audit.Lookup(name)
		if !ok {
			t.Errorf("%s is read by the feed and is not a registered audit event", name)
			continue
		}
		if typ.Mode != audit.Transactional {
			t.Errorf("%s is %s: the feed reads committed state changes", name, typ.Mode)
		}
	}
	none := NoFeedEntry()
	journaled := 0
	for _, typ := range audit.Types() {
		if typ.Journal != audit.JournalRevocation {
			continue
		}
		journaled++
		reason, listed := none[typ.Name]
		switch {
		case read[typ.Name] && listed:
			t.Errorf("%s is read by the feed and listed as yielding no entry", typ.Name)
		case !read[typ.Name] && !listed:
			t.Errorf("%s is journaled as a revocation and not classified: map it in mapEvent and FeedActions, or list it in noFeedEntry with the reason it narrows nothing a Bastion keeps", typ.Name)
		case listed && strings.TrimSpace(reason) == "":
			t.Errorf("%s is listed without a reason", typ.Name)
		}
	}
	if journaled == 0 {
		t.Fatal("the registry holds no journaled event: the test reads the wrong registry")
	}
	for name := range none {
		typ, ok := audit.Lookup(name)
		if !ok || typ.Journal != audit.JournalRevocation {
			t.Errorf("%s is listed as yielding no entry but is no journaled event: drop it from the list", name)
		}
		if got := mapEvent(FeedEvent{Action: name, Repository: "web/npm-local", ResourceID: "0192f1c4-0000-7000-8000-0000000000a1"}, "default"); got != nil {
			t.Errorf("%s is listed as yielding no entry and yields %+v", name, got)
		}
	}
	if !slices.Contains(FeedActions(), audit.EventNPMUnpublish) {
		t.Error("npm.unpublish is not in the feed")
	}
	// Every format a Bastion serves has its withdrawals in the feed (R-BAS-055, Q-BAS-175); the number a tombstone frees is none.
	for _, name := range []string{
		audit.EventOCIManifestDeleted, audit.EventDebPackageDeleted,
		audit.EventRepoSigningKeyPromoted, audit.EventRepoSigningKeyRetired, audit.EventAnsibleVersionDeleted,
		audit.EventOllamaManifestDeleted,
	} {
		if !slices.Contains(FeedActions(), name) || !withdrawal(name) {
			t.Errorf("%s is not read by the feed as a withdrawal of its repository", name)
		}
	}
	if _, listed := none[audit.EventAnsibleTombstoneCleared]; !listed {
		t.Error("ansible.tombstone.cleared is not listed with its reason")
	}
}

// TestR_BAS_015_MovingARepositoryDropsEveryPermissionAnswer: a repository that moves leaves its project's roles and
// policies behind and changes its address (R-REPO-060), so every caller's read of it may have narrowed. A content
// entry would not do: the Bastion drops the URL answers of a repository on it, not the shape answers (R-BAS-026), so
// a full answer the move ended would be kept (Q-BAS-120).
func TestR_BAS_015_MovingARepositoryDropsEveryPermissionAnswer(t *testing.T) {
	ev := FeedEvent{
		Action: eventRepositoryMoved, Repository: "web/npm-local",
		Details: []byte(`{"epoch":7,"repository":"web/npm-local","repositoryId":"r","fromProject":"web","toProject":"data"}`),
	}
	if got := mapEvent(ev, "default"); !reflect.DeepEqual(got, []rawEntry{{kind: iface.FeedGrants}}) {
		t.Errorf("entries = %+v, want one grants entry", got)
	}
	if !slices.Contains(FeedActions(), eventRepositoryMoved) {
		t.Error("the feed's query does not read repository.moved")
	}
}

// TestR_BAS_015_AMemberLosingARoleDropsEveryPermissionAnswer: a member's role grants reads on every repository of the
// project (R-AUTHZ-026), so a removal or a changed role narrows every answer of the member; the event names the
// project, not the repositories, so only grants is exact enough.
func TestR_BAS_015_AMemberLosingARoleDropsEveryPermissionAnswer(t *testing.T) {
	for _, action := range []string{eventProjectMemberRemoved, eventProjectMemberChanged} {
		ev := FeedEvent{Action: action, Details: []byte(`{"epoch":7,"project":"web","projectId":"p","principal":"group:web-devs","principalId":"g"}`)}
		if got := mapEvent(ev, "default"); !reflect.DeepEqual(got, []rawEntry{{kind: iface.FeedGrants}}) {
			t.Errorf("%s: entries = %+v, want one grants entry", action, got)
		}
		if !slices.Contains(FeedActions(), action) {
			t.Errorf("the feed's query does not read %s", action)
		}
	}
}

// TestR_BAS_015_ContentEntriesCarryQualifiedNames: the repository of a withdrawal event is the qualified name the
// audit row holds, and the entry lists it and every virtual repository over it by qualified name; a withheld Debian
// package names the virtual repositories over its repository as an npm unpublish does (R-BAS-055).
func TestR_BAS_015_ContentEntriesCarryQualifiedNames(t *testing.T) {
	ev := FeedEvent{ID: "0192f2a0-0000-7000-8000-000000000003", Action: audit.EventNPMUnpublish, Repository: "web/npm-local"}
	l := lookups{closure: map[string][]string{
		"web/npm-local": {"web/npm-local", "data/npm-all", "web/npm-all"},
		"web/apt":       {"web/apt", "web/apt-all"},
	}}
	got := l.entries(ev, mapEvent(ev, "default"))
	if len(got) != 1 || got[0].Kind != iface.FeedContent || !reflect.DeepEqual(got[0].Repositories, []string{"web/npm-local", "data/npm-all", "web/npm-all"}) {
		t.Errorf("entries = %+v", got)
	}
	deb := FeedEvent{ID: "0192f2a0-0000-7000-8000-000000000004", Action: audit.EventDebPackageDeleted, Repository: "web/apt"}
	if got := l.entries(deb, mapEvent(deb, "default")); len(got) != 1 || got[0].ID != deb.ID || !reflect.DeepEqual(got[0].Repositories, []string{"web/apt", "web/apt-all"}) {
		t.Errorf("deb.package.deleted: entries = %+v", got)
	}
}

// TestR_BAS_015_TheEntriesOfOneEventHaveIDsOfTheirOwn: the second entry of an event is "<event ID>:1" (Q-BAS-49).
func TestR_BAS_015_TheEntriesOfOneEventHaveIDsOfTheirOwn(t *testing.T) {
	ev := FeedEvent{
		ID: "0192f2a0-0000-7000-8000-000000000001", Action: audit.EventProjectVisibilityChanged,
		Details: []byte(`{"before":"public","after":"private"}`),
	}
	got := lookups{}.entries(ev, mapEvent(ev, "default"))
	if len(got) != 2 || got[0].ID != ev.ID || got[0].Kind != iface.FeedSettings || got[1].ID != ev.ID+":1" || got[1].Kind != iface.FeedGrants {
		t.Errorf("entries = %+v", got)
	}
	// A rule of a Bastion's place deleted: the handshake, then the rule entry naming it (Q-BAS-553).
	rule := FeedEvent{ID: "0192f2a0-0000-7000-8000-000000000005", Action: audit.EventBastionConfigurationChanged, Details: []byte(`{"parts":["rules"],"rule":"r1","resolveAgain":["r1"]}`)}
	if es := (lookups{}).entries(rule, mapEvent(rule, "default")); len(es) != 2 || es[1].ID != rule.ID+":1" || es[1].Kind != iface.FeedRule || !reflect.DeepEqual(es[1].Rules, []string{"r1"}) {
		t.Errorf("a deleted rule: %+v", es)
	}
}

// TestR_BAS_015_ACursorTheFeedCannotHaveWrittenIsRefused: an entry cursor whose ID is no event ID in the feed's form and a time
// the database cannot hold are malformed cursors, refused before a query sees them.
func TestR_BAS_015_ACursorTheFeedCannotHaveWrittenIsRefused(t *testing.T) {
	const at, id = "2026-01-01T00:00:00Z", "0192f1c4-0000-7000-8000-0000000000a1"
	entry := func(at, id string) string { return base64.RawURLEncoding.EncodeToString([]byte(at + "|" + id)) }
	for name, c := range map[string]struct {
		after string
		ok    bool
	}{
		"an entry cursor":           {entry(at, id), true},
		"a synthetic cursor":        {"t:" + at, true},
		"the first year":            {"t:0001-01-01T00:00:00Z", true},
		"an ID that is no UUID":     {entry(at, "not-a-uuid"), false},
		"an upper-case UUID":        {entry(at, strings.ToUpper(id)), false},
		"a UUID without hyphens":    {entry(at, strings.ReplaceAll(id, "-", "")), false},
		"an entry of the year 0":    {entry("0000-01-01T00:00:00Z", id), false},
		"the year 0":                {"t:0000-01-01T00:00:00Z", false},
		"an offset past year 9999":  {"t:9999-12-31T23:59:59-01:00", false},
		"an entry's, the same time": {entry("9999-12-31T23:59:59-01:00", id), false},
	} {
		_, err := feedCursor(c.after)
		if (err == nil) != c.ok || (err != nil && !errors.Is(err, iface.ErrCursor)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// narrowAccessBase are the values of the default endpoint every row about a narrowing starts from.
const narrowAccessBase = `"exposure":"all","cacheFill":true,"surface":["files","packages"],"tokenTypes":["cit","sat"],"boundTokensOnly":false,"anonymous":true,"basic":true,"registryTokenSeconds":300,"registryKeys":["3f0c9a51d27be864","a1b2c3d4e5f60718"]`

// accessPair is the details of endpoint.access.changed: before, and after as before with the members of changed over it.
func accessPair(before, changed string) []byte {
	return []byte(`{"endpoint":"default","phase":"start","before":{` + before + `},"after":{` + before + `,` + changed + `}}`)
}
