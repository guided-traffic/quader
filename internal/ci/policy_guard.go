package ci

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// The check of a policy write against the CI mappings it reaches (R-CI-013): the write rules of a mapping's save
// (pin_required, unprotected_write, unpinned_write; R-CI-005, R-CI-010, R-CI-011) count the actions the mapping's
// policies and groups give it, and those actions are the policy's. A policy write that would give a mapping writes
// those rules refuse is refused where it is made, as an issuer change that would leave a mapping unpinned is
// (issuers_trust.go). The policy store calls it through authz.CIPolicyGuard, because internal/authz cannot import
// this package.

// PolicyGuard implements [authz.CIPolicyGuard]. It holds no state: everything it reads, it reads in the policy
// write's transaction.
type PolicyGuard struct{}

var _ authz.CIPolicyGuard = PolicyGuard{}

// widened is a mapping a policy write would make fail a write rule, with the rule.
type widened struct {
	m    Mapping
	rule *claims.Error
}

// CheckPolicyTx implements [authz.CIPolicyGuard]. It reads the mappings the policy's entries reach (CiMappingsOfPolicy:
// the mappings an entry names, the system mappings that list a group an entry names), the actions their policies and
// groups give them now, and each one's issuer, and refuses with 409 mappings_widened when one of them would fail a
// write rule. The write's entries hold the key-share lock of every principal they name, so a mapping save that lists
// one of them (which locks those rows, CiPrincipalsLock) waits for this write or this write for it.
func (PolicyGuard) CheckPolicyTx(ctx context.Context, tx meta.Tx, policyID, project string, showSystem bool) error {
	qs, err := queriesOf(tx)
	if err != nil {
		return err
	}
	rows, err := qs.CiMappingsOfPolicy(ctx, policyID)
	if err != nil || len(rows) == 0 {
		return err
	}
	ms, err := readMappings(ctx, qs, listRows(rows))
	if err != nil {
		return err
	}
	if err := delegatedNamed(ms); err != nil {
		return err
	}
	acts, err := mappingActions(ctx, qs, ms, false)
	if err != nil {
		return err
	}
	issuers := map[string]Issuer{}
	var found []widened
	for i, m := range ms {
		is, ok := issuers[m.IssuerID]
		if !ok {
			if is, ok, err = loadByID(ctx, qs, m.IssuerID); err != nil {
				return err
			} else if !ok {
				return fmt.Errorf("ci: the issuer %s of the mapping %s vanished inside the policy write", m.IssuerID, m.ID)
			}
			issuers[m.IssuerID] = is
		}
		facts := is.FactsOf(m)
		err := claims.WriteRuleViolation(facts, claims.SaveInput{Name: m.Name, Match: m.Match, Grants: m.Grants, Options: m.Options, PolicyActions: acts[i]})
		var ce *claims.Error
		switch {
		case err == nil:
		case errors.As(err, &ce):
			found = append(found, widened{m: m, rule: ce})
		default:
			return err
		}
	}
	return widenedError(found, project, showSystem)
}

// delegatedNamed is the 422 principal_not_allowed of a policy entry that names a mapping of a delegation's tier (R-CI-023,
// Q-CI-95): such a mapping grants inline only, within its delegation's bounds, and its delegate rewrites its condition at
// will, so a policy grant to it would reach beyond the delegation through a door its delegate holds. A delegated mapping
// lists no group, so every one among the mappings the policy reaches is named by an entry.
func delegatedNamed(ms []Mapping) error {
	for _, m := range ms {
		if m.Delegation != "" {
			return errs.E(errs.Unprocessable, errs.CodePrincipalNotAllowed, fmt.Sprintf(
				"The CI mapping ci:%s belongs to a delegation and grants inline only, within the delegation's bounds; no policy names it.", m.PrincipalName()))
		}
	}
	return nil
}

// widenedError is the refusal of a policy write that widens mappings, nil for none. It names a mapping only to a caller
// who may read it: a system mapping with showSystem (ci:read), a mapping of the policy's own project always, since that
// project's Owner manages it. A mapping the caller may not read is not named; the answer says that a CI mapping of the
// installation depends on the policy, and nothing else of it (R-CI-013).
func widenedError(found []widened, project string, showSystem bool) error {
	if len(found) == 0 {
		return nil
	}
	names := []string{}
	var parts []string
	hidden := false
	for _, w := range found {
		if !showSystem && (w.m.Project == "" || w.m.Project != project) {
			hidden = true
			continue
		}
		names = append(names, w.m.PrincipalName())
		parts = append(parts, fmt.Sprintf("%s (%s: %s)", w.m.PrincipalName(), w.rule.Reason, w.rule.Detail))
	}
	var detail string
	switch {
	case len(names) == 0:
		detail = "A CI mapping of the installation depends on this policy, and the change would give it deploy, overwrite or delete " +
			"that its save rules refuse. An administrator of the CI mappings changes the mapping first."
	default:
		detail = "The change would give CI mappings writes that their save rules refuse: " + strings.Join(parts, "; ") +
			". Change the mappings first, or leave the policy as it is."
		if hidden {
			detail += " A CI mapping of the installation depends on this policy as well."
		}
	}
	return errs.E(errs.Conflict, errs.CodeMappingsWidened, detail, errs.WithExtension("mappings", names))
}
