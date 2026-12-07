package authz

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/errs"
)

// The rule of a delegated manager (R-AUTHZ-025) on the entries under the lock, without a database: the acceptance's
// lead-web, who holds deploy, manage and read in team-web-publish and is a member of team-web.

func delegateFixture() (Subject, Policy, map[string]stored) {
	web := "web"
	lead := Subject{Kind: principal.KindUser, ID: "u-lead", Name: "lead-web", Groups: []principal.GroupRef{{ID: "g-web", Name: "team-web"}}}
	current := Policy{PolicyInput: PolicyInput{
		Name: "web/team-web-publish", Description: "Team web publishes", ResourceType: "repository", Project: &web,
		Resources: Resources{
			Repositories: []string{"npm-internal"}, Packages: PatternLists{Include: []string{"@web/*"}, Exclude: []string{}},
			Paths: PatternLists{Include: []string{}, Exclude: []string{}},
		},
	}}
	had := map[string]stored{
		"g-web":   {ref: "group:team-web", actions: SetOf(Annotate, Deploy, Read)},
		"u-lead":  {ref: "user:lead-web", actions: SetOf(Deploy, Manage, Read)},
		"u-erin":  {ref: "user:erin", actions: SetOf(Read)},
		"u-frank": {ref: "user:frank", actions: SetOf(Read, Delete)},
		"u-gina":  {ref: "user:gina", actions: SetOf(Read, Manage)},
	}
	return lead, current, had
}

func entry(t *testing.T, ref, id string, acts ...Action) resolvedEntry {
	t.Helper()
	r, err := ParseRef(ref)
	if err != nil {
		t.Fatal(err)
	}
	return resolvedEntry{ref: r, id: id, actions: SetOf(acts...)}
}

// unchanged lists the stored entries as resolved entries, the base every case edits.
func unchanged(t *testing.T, had map[string]stored) []resolvedEntry {
	out := make([]resolvedEntry, 0, len(had))
	for id, e := range had {
		r, err := ParseRef(e.ref)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, resolvedEntry{ref: r, id: id, actions: e.actions})
	}
	return out
}

func without(list []resolvedEntry, id string) []resolvedEntry {
	out := []resolvedEntry{}
	for _, e := range list {
		if e.id != id {
			out = append(out, e)
		}
	}
	return out
}

func replaced(list []resolvedEntry, e resolvedEntry) []resolvedEntry {
	return append(without(list, e.id), e)
}

func TestR_AUTHZ_025_DelegatedManagerChangesEntries(t *testing.T) {
	lead, current, had := delegateFixture()
	rule, err := delegateOf(lead, current, had)
	if err != nil {
		t.Fatal(err)
	}
	base := unchanged(t, had)
	for _, tc := range []struct {
		name string
		next []resolvedEntry
		code string // "" for allowed
	}{
		{"adds user:dave with deploy and read", append(unchanged(t, had), entry(t, "user:dave", "u-dave", Deploy, Read)), ""},
		{"adds user:dave with read only, fewer than it holds", append(unchanged(t, had), entry(t, "user:dave", "u-dave", Read)), ""},
		{"removes user:erin, whose read it holds", without(base, "u-erin"), ""},
		{"gives user:frank deploy beside the delete it does not hold", replaced(base, entry(t, "user:frank", "u-frank", Read, Delete, Deploy)), ""},
		{"saves the entries as they are", base, ""},
		{"adds user:dave with delete", append(unchanged(t, had), entry(t, "user:dave", "u-dave", Delete)), errs.CodeDelegateActionNotHeld},
		{"adds user:dave with manage", append(unchanged(t, had), entry(t, "user:dave", "u-dave", Manage, Read)), errs.CodeDelegateActionNotHeld},
		{"takes delete from user:frank", replaced(base, entry(t, "user:frank", "u-frank", Read)), errs.CodeDelegateActionNotHeld},
		{"removes user:frank, who holds delete", without(base, "u-frank"), errs.CodeDelegateActionNotHeld},
		{"removes the other manager user:gina", without(base, "u-gina"), errs.CodeDelegateActionNotHeld},
		{"changes the entry of its group team-web", replaced(base, entry(t, "group:team-web", "g-web", Read)), errs.CodeDelegateOwnEntry},
		{"removes the entry of its group team-web", without(base, "g-web"), errs.CodeDelegateOwnEntry},
		{"removes its own entry", without(base, "u-lead"), errs.CodeDelegateOwnEntry},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := rule.checkEntries(had, tc.next)
			if tc.code == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if codeOf(err) != tc.code || errs.KindOf(err) != errs.Forbidden {
				t.Fatalf("got %v, want 403 %s", err, tc.code)
			}
		})
	}
}

func TestR_AUTHZ_025_TheGroupOfTheRefusalIsNamed(t *testing.T) {
	lead, current, had := delegateFixture()
	rule, _ := delegateOf(lead, current, had)
	err := rule.checkEntries(had, without(unchanged(t, had), "g-web"))
	if want := "you are a member of team-web"; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("%v does not say %q", err, want)
	}
}

// The credentials a manager controls (R-AUTHZ-025): a mapping of a CI delegation whose delegate is in the manager's set
// (R-CI-023) is its own, so the manager neither adds nor changes an entry of it. Another mapping is not.
func TestR_AUTHZ_025_AMappingOfTheManagersCIDelegationIsItsOwn(t *testing.T) {
	lead, current, had := delegateFixture()
	rule, err := delegateOf(lead, current, had)
	if err != nil {
		t.Fatal(err)
	}
	rule.controls = map[string]bool{"m-team-a": true}
	mine := append(unchanged(t, had), entry(t, "ci:gitlab-acme/delegation:0190f1d2-0000-7000-8000-000000000001/team-a", "m-team-a", Read))
	err = rule.checkEntries(had, mine)
	if codeOf(err) != errs.CodeDelegateOwnEntry || !strings.Contains(err.Error(), "mapping of your CI delegation") {
		t.Fatalf("adding its delegation's mapping: got %v, want 403 delegate_own_entry", err)
	}
	other := append(unchanged(t, had), entry(t, "ci:gitlab-acme/release", "m-release", Read))
	if err := rule.checkEntries(had, other); err != nil {
		t.Fatalf("adding another mapping: %v", err)
	}
}

func TestR_AUTHZ_025_OnlyTheEntriesChange(t *testing.T) {
	_, current, _ := delegateFixture()
	same := current.PolicyInput
	same.ResourceType = "" // the default is the stored type
	same.Resources.Packages.Include = []string{"@web/*", "@web/*"}
	if err := fixedUnchanged(current, same); err != nil {
		t.Fatalf("the stored members refused: %v", err)
	}
	for name, change := range map[string]func(*PolicyInput){
		"description":  func(in *PolicyInput) { in.Description = "Everything" },
		"repositories": func(in *PolicyInput) { in.Resources.Repositories = []string{"*"} },
		"packages":     func(in *PolicyInput) { in.Resources.Packages.Include = nil },
		"paths":        func(in *PolicyInput) { in.Resources.Paths.Exclude = []string{"secret/**"} },
	} {
		t.Run("a changed "+name+" is refused", func(t *testing.T) {
			in := current.PolicyInput
			in.Resources.Packages.Include = append([]string(nil), in.Resources.Packages.Include...)
			change(&in)
			if err := fixedUnchanged(current, in); codeOf(err) != errs.CodeDelegatePolicyFixed {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestR_AUTHZ_025_WhoIsADelegate(t *testing.T) {
	lead, current, had := delegateFixture()
	t.Run("a caller whose set holds no manage is refused", func(t *testing.T) {
		erin := Subject{Kind: principal.KindUser, ID: "u-erin", Name: "erin"}
		if _, err := delegateOf(erin, current, had); errs.KindOf(err) != errs.Forbidden {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("manage through a group makes a manager", func(t *testing.T) {
		withManage := map[string]stored{"g-web": {ref: "group:team-web", actions: SetOf(Manage, Read)}}
		dave := Subject{Kind: principal.KindUser, ID: "u-dave", Name: "dave", Groups: []principal.GroupRef{{ID: "g-web", Name: "team-web"}}}
		if _, err := delegateOf(dave, current, withManage); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a token without admin: true manages nothing", func(t *testing.T) {
		narrow := lead
		narrow.Scope = &scope.Scope{}
		if _, err := delegateOf(narrow, current, had); errs.KindOf(err) != errs.Forbidden {
			t.Fatalf("got %v", err)
		}
		if MayDelegate(narrow) {
			t.Fatal("a narrow token may delegate")
		}
	})
	t.Run("a global policy has no delegate", func(t *testing.T) {
		global := current
		global.Project = nil
		if _, err := delegateOf(lead, global, had); errs.KindOf(err) != errs.Forbidden {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("a service account manages nothing", func(t *testing.T) {
		sa := Subject{Kind: principal.KindServiceAccount, ID: "u-lead", Name: "bot"}
		if MayDelegate(sa) {
			t.Fatal("a service account may delegate")
		}
	})
}

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}
