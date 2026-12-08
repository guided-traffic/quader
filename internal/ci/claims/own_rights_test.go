package claims_test

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The bounds of a Maintainer's mapping of its project's tier by its own rights (R-CI-019, Q-CI-97, Q-CI-98): pure, no database,
// microseconds.

// everyAction is what a Maintainer's role holds on every repository of its project through a session.
var everyAction = []claims.Action{claims.Read, claims.Annotate, claims.Deploy, claims.Overwrite, claims.Delete, "manage"}

// narrowToken is a Maintainer through a token whose scope names npm-team-a with read and deploy, and npm-shared with read.
func narrowToken() claims.Rights {
	held := map[string][]claims.Action{"npm-team-a": {claims.Read, claims.Deploy}, "npm-shared": {claims.Read}}
	return claims.Rights{Project: "web", Holds: func(key string, a claims.Action) bool { return slices.Contains(held[key], a) }}
}

func ownPointers(v []*claims.Error) []string {
	out := make([]string, 0, len(v))
	for _, e := range v {
		if e.Reason != reason.OutsideOwnRights {
			panic("a violation of another reason: " + string(e.Reason))
		}
		out = append(out, e.Pointer)
	}
	return out
}

func inlineOn(actions []claims.Action, repos ...string) claims.Spec {
	return claims.Spec{Inline: []claims.InlineGrant{{Repositories: repos, Packages: &claims.PatternSet{Include: []string{"*"}}, Actions: actions}}}
}

func TestR_CI_019_AMaintainersMappingWithinItsOwnRightsPasses(t *testing.T) {
	session := claims.Rights{Project: "web", Wide: everyAction}
	for name, tc := range map[string]struct {
		r      claims.Rights
		grants claims.Spec
	}{
		"a session's role: any selector with any action": {session, inlineOn([]claims.Action{claims.Deploy, claims.Delete}, "@any", "npm-*", "npm-{{ project_path | slug }}")},
		"a session's role: a policy": {func() claims.Rights {
			r := session
			r.PolicyActions = []claims.Action{claims.Read, claims.Deploy}
			return r
		}(), claims.Spec{Policies: []string{"ci-publish"}}},
		"a token: keys it holds the actions on": {narrowToken(), inlineOn([]claims.Action{claims.Read, claims.Deploy}, "npm-team-a")},
		"a token: read on two keys it reads":    {narrowToken(), inlineOn([]claims.Action{claims.Read}, "npm-team-a", "npm-shared")},
	} {
		t.Run(name, func(t *testing.T) {
			if v := claims.CheckOwnRights(tc.r, tc.grants); len(v) > 0 {
				t.Fatalf("refused %v", ownPointers(v))
			}
		})
	}
}

func TestR_CI_019_WhatAMaintainerDoesNotHoldIsRefusedAtItsMember(t *testing.T) {
	for _, tc := range []struct {
		name   string
		r      claims.Rights
		grants claims.Spec
		want   []string
	}{
		{"a repository it holds nothing on", narrowToken(), inlineOn([]claims.Action{claims.Read}, "npm-internal"), []string{"/grants/inline/0/actions/0"}},
		{"an action it does not hold on the key", narrowToken(), inlineOn([]claims.Action{claims.Read, claims.Deploy}, "npm-shared"), []string{"/grants/inline/0/actions/1"}},
		{"overwrite beside held actions", narrowToken(), inlineOn([]claims.Action{claims.Read, claims.Deploy, claims.Overwrite}, "npm-team-a"), []string{"/grants/inline/0/actions/2"}},
		{"a pattern", narrowToken(), inlineOn([]claims.Action{claims.Read}, "npm-team-a", "npm-*"), []string{"/grants/inline/0/repositories/1"}},
		{"the class @any", narrowToken(), inlineOn([]claims.Action{claims.Read}, "@any"), []string{"/grants/inline/0/repositories/0"}},
		{"a template", narrowToken(), inlineOn([]claims.Action{claims.Deploy}, "npm-{{ project_path | slug }}"), []string{"/grants/inline/0/repositories/0"}},
		{
			"a policy that gives more than it holds on every repository",
			claims.Rights{Project: "web", Wide: []claims.Action{claims.Read}, PolicyActions: []claims.Action{claims.Read, claims.Deploy}},
			claims.Spec{Policies: []string{"ci-publish"}},
			[]string{"/grants/policies"},
		},
		{"a policy through a narrow token", func() claims.Rights { r := narrowToken(); r.PolicyActions = []claims.Action{claims.Read}; return r }(), claims.Spec{Policies: []string{"ci-read"}}, []string{"/grants/policies"}},
		{"a group", claims.Rights{Project: "web", Wide: everyAction}, claims.Spec{Groups: []string{"release"}}, []string{"/grants/groups"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ownPointers(claims.CheckOwnRights(tc.r, tc.grants))
			if !slices.Equal(got, tc.want) {
				t.Fatalf("refused %v, want %v", got, tc.want)
			}
		})
	}
}
