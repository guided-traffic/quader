package ci

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/errs"
)

// R-CI-013, R-CI-017 (the owner's choice of 2026-11-30): every replacement of a mapping but a pure widening ends what the
// issued tokens hold of it; the comparator of R-CI-020, read in reverse, decides which edit widens.
func TestR_CI_017_EveryEditButAPureWideningEndsTheIssuedGrants(t *testing.T) {
	base := replayMappingFixture()
	base.Grants.Groups = []string{"ci-readers"}
	for _, tc := range []struct {
		name   string
		edit   func(m *Mapping)
		widens bool
	}{
		{"no change", func(*Mapping) {}, true},
		{"the description alone", func(m *Mapping) { m.Description = "now with a description" }, true},
		{"another policy", func(m *Mapping) { m.Grants.Policies = append(m.Grants.Policies, "ci-more") }, true},
		{"another group", func(m *Mapping) { m.Grants.Groups = append(m.Grants.Groups, "ci-more") }, true},
		{"a longer lifetime bound", func(m *Mapping) { m.MaxTTLSeconds = i64p(7200) }, true},
		{"unprotected refs allowed", func(m *Mapping) { m.Options.AllowUnprotectedRefs = true }, true},
		{"a policy removed", func(m *Mapping) { m.Grants.Policies = nil }, false},
		{"a group removed", func(m *Mapping) { m.Grants.Groups = nil }, false},
		{"an inline action removed", func(m *Mapping) { m.Grants.Inline[0].Actions = []claims.Action{claims.Read} }, false},
		{"a shorter lifetime bound", func(m *Mapping) { m.MaxTTLSeconds = i64p(600) }, false},
		{"another condition", func(m *Mapping) {
			m.Match = mustNode(`{"all": [{"claim": "namespace_id", "equals": "4712"}, {"claim": "ref_protected", "equals": true}]}`)
		}, false},
		{"another priority", func(m *Mapping) { m.Priority = 5 }, false},
		{"a disable", func(m *Mapping) { m.Enabled = false }, false},
	} {
		t.Run("R-CI-017 "+tc.name, func(t *testing.T) {
			after := replayMappingFixture()
			after.Grants.Groups = []string{"ci-readers"}
			after.Grants.Inline = []claims.InlineGrant{base.Grants.Inline[0]}
			after.Grants.Inline[0].Actions = []claims.Action{claims.Read, claims.Deploy}
			tc.edit(&after)
			if got := widens(base, after); got != tc.widens {
				t.Fatalf("widens %v, want %v", got, tc.widens)
			}
		})
	}
	t.Run("R-CI-017 an enable is no widening, so a project mapping's old shares stay ended", func(t *testing.T) {
		off := base
		off.Enabled = false
		if widens(off, base) {
			t.Fatal("an enable revived the grant version of the tokens issued before the disable")
		}
	})
}

// R-CI-013: a refused policy write names a mapping only to a caller who may read it; anyone else learns that a CI mapping
// of the installation depends on the policy, and nothing of it.
func TestR_CI_013_ARefusedPolicyWriteNamesOnlyTheMappingsTheCallerMayRead(t *testing.T) {
	system := replayMappingFixture()
	web := sampleMapping(true)
	web.Issuer = "gitlab-com"
	rule := &claims.Error{Reason: reason.UnprotectedWrite, Pointer: "/match", Detail: "the mapping grants deploy, overwrite or delete"}
	found := []widened{{m: system, rule: rule}, {m: web, rule: rule}}
	problem := func(t *testing.T, err error) (string, []string) {
		t.Helper()
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.Conflict || e.Code != errs.CodeMappingsWidened {
			t.Fatalf("%v", err)
		}
		names, _ := e.Extensions["mappings"].([]string)
		return e.Detail, names
	}
	t.Run("R-CI-013 a reader of the CI mappings is told every mapping and its rule", func(t *testing.T) {
		detail, names := problem(t, widenedError(found, "", true))
		if strings.Join(names, ",") != "gitlab-com/acme-release-publish,gitlab-com/web/publish" ||
			!strings.Contains(detail, "gitlab-com/acme-release-publish (unprotected_write: ") || strings.Contains(detail, "of the installation") {
			t.Fatalf("%q %v", detail, names)
		}
	})
	t.Run("R-CI-013 a project's Owner is told the project's own mapping and that one of the installation depends on the policy", func(t *testing.T) {
		detail, names := problem(t, widenedError(found, "web", false))
		if strings.Join(names, ",") != "gitlab-com/web/publish" || strings.Contains(detail, "acme-release-publish") ||
			!strings.Contains(detail, "A CI mapping of the installation depends on this policy as well.") {
			t.Fatalf("%q %v", detail, names)
		}
	})
	t.Run("R-CI-013 a system mapping alone is never named to a project's Owner", func(t *testing.T) {
		detail, names := problem(t, widenedError(found[:1], "web", false))
		if len(names) != 0 || strings.Contains(detail, "acme") || strings.Contains(detail, "unprotected_write") ||
			detail != "A CI mapping of the installation depends on this policy, and the change would give it deploy, overwrite or delete "+
				"that its save rules refuse. An administrator of the CI mappings changes the mapping first." {
			t.Fatalf("%q %v", detail, names)
		}
	})
	t.Run("R-CI-013 another project's mapping is not named to an Owner either", func(t *testing.T) {
		if _, names := problem(t, widenedError(found[1:], "shop", false)); len(names) != 0 {
			t.Fatalf("%v", names)
		}
	})
	if widenedError(nil, "", true) != nil {
		t.Fatal("a write that widens nothing is refused")
	}
}
