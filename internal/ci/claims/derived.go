package claims

import (
	"regexp"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The save rules of the grant kinds derived from the job's subject (R-CI-024): the tiers that may hold them (Q-CI-99), the
// write rule that caps the grants of service accounts and claim groups (Q-CI-100), groups_from_claim (Q-CI-102) and
// triggering_user (Q-CI-103). Whether a service account exists needs the database and is the mapping service's (Q-CI-101).

// MaxServiceAccounts bounds a mapping's service accounts (Q-CI-101): each is read on every exchange and every request of
// its tokens, so the list stays small; the OpenAPI's maxItems says the same.
const MaxServiceAccounts = 64

// claimNamePattern is a top-level claim name of the template language (R-CI-014), the claim of groups_from_claim.
var claimNamePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,255}$`)

// checkDerived checks the grant kinds of R-CI-024 of a save and writes their checked form into out: per kind present, in
// the order of the body (serviceAccounts, groupsFromClaim, triggeringUser), first the tier (derived_grant_not_allowed_in_tier),
// then its own rules. templates receives the groups_from_claim template.
func checkDerived(f IssuerFacts, in SaveInput, out *Spec, templates map[string]*Template) error {
	g := in.Grants
	if len(g.ServiceAccounts) > 0 {
		if err := derivedTier(f, "/grants/serviceAccounts", "service accounts", true); err != nil {
			return err
		}
		if len(g.ServiceAccounts) > MaxServiceAccounts {
			return refuse(reason.InvalidValue, "/grants/serviceAccounts", "a mapping names at most "+strconv.Itoa(MaxServiceAccounts)+" service accounts")
		}
		out.ServiceAccounts = slices.Clone(g.ServiceAccounts)
	}
	if g.GroupsFromClaim != nil {
		cg, err := checkClaimGroups(f, *g.GroupsFromClaim, templates)
		if err != nil {
			return err
		}
		out.GroupsFromClaim = &cg
	}
	if g.TriggeringUser != nil {
		tu, err := checkTriggeringUser(f, in, *g.TriggeringUser)
		if err != nil {
			return err
		}
		out.TriggeringUser = &tu
	}
	return nil
}

// derivedTier is derived_grant_not_allowed_in_tier (Q-CI-99): a kind that adds grants (systemOnly) only in the system tier,
// the triggering user, which only narrows, in every tier but the every-job one.
func derivedTier(f IssuerFacts, ptr, what string, systemOnly bool) error {
	tier := f.tierName()
	if tier == "" || (!systemOnly && !f.EveryJob && !f.Provisioning) {
		return nil
	}
	where := "the system tier's mappings"
	if !systemOnly {
		where = "every mapping but the every-job mapping and a provisioning choice, whose rights do not depend on who triggered the job"
	}
	return refuse(reason.DerivedGrantNotAllowedInTier, ptr, what+" belong to "+where+"; "+tier+" does not name them")
}

// checkClaimGroups applies the rules of groups_from_claim (R-CI-024, Q-CI-102): the system tier only, an issuer that is not
// public (claim_groups_on_public_issuer), a top-level claim name, a template that parses and substitutes `value`, and 1 to
// 256 allowed globs, each valid and with a literal character (claim_groups_allowed_unanchored).
func checkClaimGroups(f IssuerFacts, cg ClaimGroups, templates map[string]*Template) (ClaimGroups, error) {
	const ptr = "/grants/groupsFromClaim"
	if err := derivedTier(f, ptr, "groups from a claim", true); err != nil {
		return ClaimGroups{}, err
	}
	if f.PublicIssuer {
		return ClaimGroups{}, refuse(reason.ClaimGroupsOnPublicIssuer, ptr, "the issuer is public: anyone can create a group at the CI service under any free path and join it, so a claim proves no membership in the organisation")
	}
	if !claimNamePattern.MatchString(cg.Claim) {
		return ClaimGroups{}, refuse(reason.InvalidValue, ptr+"/claim", "claim is a top-level claim name ([a-z_][a-z0-9_]*)")
	}
	t, err := ParseTemplate(cg.Template)
	if err != nil {
		return ClaimGroups{}, under(ptr+"/template", err)
	}
	if !t.UsesValue() {
		return ClaimGroups{}, refuse(reason.TemplateInvalid, ptr+"/template", "the template substitutes {{ value }}, the element of the claim, for example gitlab-{{ value | slug }}")
	}
	templates[ptr+"/template"] = t
	if len(cg.Allowed) == 0 || len(cg.Allowed) > maxPatterns {
		return ClaimGroups{}, refuse(reason.InvalidValue, ptr+"/allowed", "allowed names 1 to 256 globs; a rendered name counts only when one of them matches it")
	}
	for i, glob := range cg.Allowed {
		p := ptr + "/allowed/" + strconv.Itoa(i)
		if err := GlobValid(glob); err != nil {
			return ClaimGroups{}, refuse(reason.InvalidPattern, p, "invalid glob: "+err.Error())
		}
		if !globHasLiteral(glob) {
			return ClaimGroups{}, refuse(reason.ClaimGroupsAllowedUnanchored, p, "an allowed glob holds a character other than * and ?, for example gitlab-*, so a claim value cannot name any group")
		}
	}
	return ClaimGroups{Claim: cg.Claim, Template: cg.Template, Allowed: slices.Clone(cg.Allowed)}, nil
}

// globHasLiteral reports whether a glob of R-CI-010 matches a fixed character somewhere: a character other than the
// wildcards `*` and `?`, or an escaped one.
func globHasLiteral(glob string) bool {
	return slices.ContainsFunc([]rune(glob), func(r rune) bool { return r != '*' && r != '?' })
}

// checkTriggeringUser applies the rules of triggering_user (R-CI-024, Q-CI-103): every tier but the every-job one, an
// ifUnknown of deny (the default) or mapping_only, a login provider that is configured (unknown_login_provider) and whose
// issuer is the CI issuer's (login_provider_issuer_mismatch). The result carries the resolved ifUnknown.
func checkTriggeringUser(f IssuerFacts, in SaveInput, tu TriggeringUser) (TriggeringUser, error) {
	const ptr = "/grants/triggeringUser"
	if err := derivedTier(f, ptr, "the triggering user", false); err != nil {
		return TriggeringUser{}, err
	}
	switch tu.IfUnknown {
	case "", IfUnknownDeny, IfUnknownMappingOnly:
	default:
		return TriggeringUser{}, refuse(reason.InvalidValue, ptr+"/ifUnknown", "ifUnknown is deny or mapping_only")
	}
	issuer, known := "", false
	if in.LoginIssuer != nil && tu.LoginProvider != "" {
		issuer, known = in.LoginIssuer(tu.LoginProvider)
	}
	if !known {
		return TriggeringUser{}, refuse(reason.UnknownLoginProvider, ptr+"/loginProvider", "no login provider "+strconv.Quote(tu.LoginProvider)+" is configured in auth.oidc.providers")
	}
	if issuer != f.Issuer {
		return TriggeringUser{}, refuse(reason.LoginProviderIssuerMismatch, ptr+"/loginProvider", "the login provider's issuer is not the CI issuer's: the user IDs of two instances are unrelated numbers and would bind the job to a stranger's account")
	}
	return TriggeringUser{LoginProvider: tu.LoginProvider, IfUnknown: tu.ResolvedIfUnknown()}, nil
}

// DerivedWriteRule is the write rule of the grants of service accounts and claim groups (R-CI-024, Q-CI-100): they write only
// where the mapping could write through a group, so it applies pin_required, unprotected_write or unconfirmed_write_unpinned and
// unpinned_write as if a listed group gave the mapping deploy, and returns the first violation, nil where those grants may
// write. The save warns derived_grants_read_only for a violation; the exchange freezes it as FrozenMapping.DerivedReadOnly,
// and the evaluator caps those grants to read. in carries the condition, the grants and the options of the mapping as stored.
func DerivedWriteRule(f IssuerFacts, in SaveInput) error {
	in.PolicyActions = append(slices.Clone(in.PolicyActions), Deploy)
	return checkWriteRules(f, in, in.Grants)
}

// derivedWarnings are derived_grants_read_only (Q-CI-100) of a save whose service accounts or claim groups fail the write
// rules, and unguarded_template_claim for the claim of groups_from_claim.
func derivedWarnings(f IssuerFacts, in SaveInput, c Checked) []Warning {
	var out []Warning
	if cg := c.Grants.GroupsFromClaim; cg != nil && !slices.Contains(f.RequiredClaims, cg.Claim) && !slices.Contains(in.Match.GuardedClaims(), cg.Claim) {
		out = append(out, Warning{
			Code: reason.WarnUnguardedTemplateClaim, Pointer: "/grants/groupsFromClaim/claim", Names: []string{cg.Claim},
			Detail: "groups from the claim " + cg.Claim + ", which the issuer does not require and no top-level present: true guards; a token without it fails the exchange with grant_render_failed",
		})
	}
	if !c.Grants.Derived() {
		return out
	}
	err := DerivedWriteRule(f, SaveInput{Match: in.Match, Grants: c.Grants, Options: c.Options, PolicyActions: in.PolicyActions})
	if err == nil {
		return out
	}
	return append(out, Warning{
		Code: reason.WarnDerivedGrantsReadOnly, Pointer: "/grants",
		Detail: "the service accounts and the groups from a claim give this mapping read only, because it fails a write rule as if a group gave it deploy (" + err.Error() + ")",
	})
}
