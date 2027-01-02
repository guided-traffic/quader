package ci

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
)

// Q-CI-26: a project Owner's record shows the contributions of its project's tier only.
func TestR_CI_019_AProjectsRecordShowsItsOwnMappingsOnly(t *testing.T) {
	var f claims.Frozen
	f.Version, f.Issuer, f.IssuerID, f.RepositoryID = claims.FrozenVersion, "gitlab-main", "i", "4711"
	f.Add(claims.FrozenMapping{Ref: "ci:gitlab-main/acme-read", ID: "m1", Tier: "system", GrantVersion: 1})
	user := "u-7"
	f.Add(claims.FrozenMapping{Ref: "ci:gitlab-main/web-publish", ID: "m2", Tier: "project:web", Project: &claims.FrozenProject{Key: "web", ID: "p"}, GrantVersion: 1, TriggeringUser: &user})
	is := onlyProject(Issuance{
		MappingIDs: f.MappingIDs, MappingNames: []string{"acme-read", "web-publish"}, Grants: f,
		ClaimGroupsIgnored: &ClaimGroupsIgnored{Names: []IgnoredClaimGroup{{Name: "admins", Reason: IgnoredNotAllowed}}, Count: 1},
		RequestedScope:     "read:npm-internal deploy:npm-web", GrantedScope: "read:npm-internal deploy:npm-web read:npm-acme",
		JTI: "jti-1", ActorID: "7", ActorLogin: "alice", ClientIP: "192.0.2.7", UserAgent: "curl/8",
		Claims: map[string]any{"project_id": "4711", "job_id": "77", "ref": "main", "user_id": "7", "user_login": "alice", "jti": "jti-1", "runner_id": 3.0},
	}, ProjectTier("web"), claims.Roles{
		RepositoryID: claims.ClaimRef{"project_id"}, JobID: claims.ClaimRef{"job_id"}, Ref: claims.ClaimRef{"ref"},
		ActorID: claims.ClaimRef{"user_id"}, ActorLogin: claims.ClaimRef{"user_login"}, Extra: []string{"runner_id"},
	})
	if !slices.Equal(is.MappingNames, []string{"web-publish"}) || !slices.Equal(is.MappingIDs, []string{"m2"}) ||
		len(is.Grants.Contributions) != 1 || is.Grants.Mappings[0] != "ci:gitlab-main/web-publish" || is.Grants.RepositoryID != "4711" {
		t.Fatalf("narrowed %+v", is)
	}
	// Q-CI-52: the scope strings list every tier's items, so the project's view has none; the person, the token ID of
	// the exchange and the client are left out of the record and of its claim snapshot, the job's identity stays.
	if is.GrantedScope != "" || is.RequestedScope != "" {
		t.Errorf("the scope strings %q and %q survive", is.GrantedScope, is.RequestedScope)
	}
	if is.JTI != "" || is.ActorID != "" || is.ActorLogin != "" || is.ClientIP != "" || is.UserAgent != "" {
		t.Errorf("personal or client fields survive: %+v", is)
	}
	// Q-CI-107: the user a contribution is bound to is the person too, and the ignored claim groups are the system tier's.
	if is.Grants.Contributions[0].TriggeringUser != nil || is.ClaimGroupsIgnored != nil || f.Contributions[1].TriggeringUser == nil {
		t.Errorf("the triggering user or the ignored names survive: %+v", is)
	}
	for _, name := range []string{"user_id", "user_login", "jti", "runner_id"} {
		if _, ok := is.Claims[name]; ok {
			t.Errorf("the claim snapshot keeps %s", name)
		}
	}
	if is.Claims["project_id"] != "4711" || is.Claims["job_id"] != "77" || is.Claims["ref"] != "main" {
		t.Errorf("the job's identity is gone: %v", is.Claims)
	}
}

// R-CI-020, Q-CI-52: a record is active only when its token row exists, is unrevoked and the record is unexpired; a
// token row that is gone while the record is unexpired reads as removed.
func TestR_CI_020_TheStateOfARecordIsOneValue(t *testing.T) {
	for state, active := range map[string]bool{StateActive: true, StateRevoked: false, StateExpired: false, StateRemoved: false} {
		if got := (Issuance{State: state}).Active(); got != active {
			t.Errorf("state %q: Active() = %v", state, got)
		}
	}
}

// R-API-010: the cursor of the list is the sort key of the last record, and anything else is invalid_cursor.
func TestTheIssuanceCursorIsTheSortKey(t *testing.T) {
	is := Issuance{TokenID: "0190a4c2-0000-7000-8000-000000000001", IssuedAt: time.UnixMicro(1767225600123456)}
	got, err := decodeAfter(strings.Join(IssuanceSortKey(is), ","))
	if err != nil || got.us != 1767225600123456 || got.id != is.TokenID {
		t.Fatalf("decoded %+v %v", got, err)
	}
	for _, bad := range []string{"x", "1,2", "0," + is.TokenID, "-5," + is.TokenID, "1767225600123456"} {
		if _, err := decodeAfter(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		} else if e, _ := errs.As(err); e == nil || e.Code != errs.CodeInvalidCursor {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// R-CI-020: the bulk revoke needs the issuer and at least one of projectId, pipelineId, jobId, mapping.
func TestR_CI_020_TheBulkRevokeNeedsAnIssuerAndAFilter(t *testing.T) {
	for name, f := range map[string]RevokeFilter{
		"nothing":        {},
		"no issuer":      {RepositoryID: "1"},
		"only an issuer": {Issuer: "gitlab-main"},
	} {
		err := checkRevokeFilter(f)
		if e, _ := errs.As(err); e == nil || e.Kind != errs.Unprocessable {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, f := range []RevokeFilter{{Issuer: "g", RepositoryID: "1"}, {Issuer: "g", RunID: "1"}, {Issuer: "g", JobID: "1"}, {Issuer: "g", Mapping: "m"}} {
		if err := checkRevokeFilter(f); err != nil {
			t.Errorf("%+v: %v", f, err)
		}
	}
	if got := (RevokeFilter{Issuer: "g", JobID: "9"}).record(); len(got) != 2 || got["jobId"] != "9" {
		t.Errorf("the event's filter %v", got)
	}
}

// R-CI-020, R-AUTHZ-002: an issuance's bundle lists its groups by ID; the read names each by the name the group has now, once per
// record in the order of the bundle, and a group deleted since keeps its ID without a name. A page reads the names of all its records'
// groups at once, and a record without a group reads none.
func TestR_CI_020_AnIssuancesGroupsAreNamedAndADeletedOneHasNoName(t *testing.T) {
	bundle := func(groups ...[]string) claims.Frozen {
		var f claims.Frozen
		for i, g := range groups {
			f.Add(claims.FrozenMapping{Ref: "ci:gitlab-main/m" + strconv.Itoa(i), ID: "m" + strconv.Itoa(i), Tier: "system", Groups: g, GrantVersion: 1})
		}
		return f
	}
	items := []Issuance{
		{Grants: bundle([]string{"g-release", "g-gone"}, []string{"g-release", "g-deploy"})},
		{Grants: bundle([]string{"g-deploy"})},
		{Grants: bundle(nil)},
	}
	setGroups(items, nil)
	if got := bundlePrincipals(items); !slices.Equal(got, []string{"g-release", "g-gone", "g-deploy"}) {
		t.Fatalf("the page asks for %v", got)
	}
	if got := bundlePrincipals(items[2:]); len(got) != 0 {
		t.Fatalf("a record without a group asks for %v", got)
	}
	setGroups(items, map[string]string{"g-release": "release-managers", "g-deploy": "deployers"})
	want := []IssuanceGroup{{ID: "g-release", Name: "release-managers"}, {ID: "g-gone"}, {ID: "g-deploy", Name: "deployers"}}
	if !slices.Equal(items[0].Groups, want) {
		t.Errorf("first record: %+v", items[0].Groups)
	}
	if !slices.Equal(items[1].Groups, []IssuanceGroup{{ID: "g-deploy", Name: "deployers"}}) {
		t.Errorf("second record: %+v", items[1].Groups)
	}
	if items[2].Groups != nil {
		t.Errorf("a record without a group has %+v", items[2].Groups)
	}
}

// R-CI-024, Q-CI-107: a record lists the claim groups its bundle froze after the listed groups, marked as from the claim, and names
// the user its contributions are bound to and the service accounts they add; a project's view says only that a kept contribution is
// bound.
func TestR_CI_024_ARecordNamesItsClaimGroupsUserAndAccounts(t *testing.T) {
	var f claims.Frozen
	f.Version, f.Issuer, f.IssuerID = claims.FrozenVersion, "gitlab-main", "i"
	user := "u-7"
	f.Add(claims.FrozenMapping{
		Ref: "ci:gitlab-main/release", ID: "m1", Tier: "system", Groups: []string{"g-release"}, GrantVersion: 1,
		ClaimGroups: []string{"g-release", "g-claim"}, ServiceAccounts: []string{"sa-1", "sa-gone"}, TriggeringUser: &user,
	})
	f.Add(claims.FrozenMapping{
		Ref: "ci:gitlab-main/web/publish", ID: "m2", Tier: "project:web", Project: &claims.FrozenProject{Key: "web", ID: "p"},
		GrantVersion: 1, TriggeringUser: &user,
	})
	items := []Issuance{{Grants: f, Derived: derivedOf(f)}}
	setGroups(items, nil)
	if got := bundlePrincipals(items); !slices.Equal(got, []string{"g-release", "g-claim", "u-7", "sa-1", "sa-gone"}) {
		t.Fatalf("the page asks for %v", got)
	}
	setGroups(items, map[string]string{"g-release": "release-managers", "g-claim": "team-a", "u-7": "alice", "sa-1": "deployer"})
	is := items[0]
	if want := []IssuanceGroup{{ID: "g-release", Name: "release-managers"}, {ID: "g-claim", Name: "team-a", FromClaim: true}}; !slices.Equal(is.Groups, want) {
		t.Errorf("groups %+v", is.Groups)
	}
	if !is.Derived.TriggeringUserBound || is.Derived.TriggeringUser == nil || *is.Derived.TriggeringUser != (IssuancePrincipal{ID: "u-7", Name: "alice"}) {
		t.Errorf("triggering user %+v", is.Derived)
	}
	if want := []IssuancePrincipal{{ID: "sa-1", Name: "deployer"}, {ID: "sa-gone"}}; !slices.Equal(is.Derived.ServiceAccounts, want) {
		t.Errorf("service accounts %+v", is.Derived.ServiceAccounts)
	}
	web := onlyProject(Issuance{Grants: f, Derived: derivedOf(f)}, ProjectTier("web"), claims.Roles{})
	if !web.Derived.TriggeringUserBound || web.Derived.TriggeringUser != nil || web.Derived.ServiceAccounts != nil {
		t.Errorf("the project's view %+v", web.Derived)
	}
}
