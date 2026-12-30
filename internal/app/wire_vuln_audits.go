package app

import (
	"errors"

	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// The wiring of the client audits (R-VULN-017, R-VULN-018): the rule of the internal names over the claim
// index and the repository snapshot, and the ports the Host hands to the formats.

// wireAudits builds the rule of the internal names, the advisories behind the formats' audit routes and the cache of the NuGet
// page. The rule is wired always: a NuGet repository that passes its upstream's vulnerability pages through, the default while the
// scanning is off, withholds the internal names too (R-NUGET-023). The advisories and the page's cache are wired while
// vulnerabilities.enabled is true; the audit modes then default to local while the OSV source is not off (Q-VULN-44).
func (a *App) wireAudits(in infra, repo repositoryArea, vir virtualArea, out *vulnArea) error {
	if repo.reader == nil || vir.routing == nil {
		return errors.New("vuln: the client audits need the repository reader and the claim routing")
	}
	// The internal-names rule is the evaluation's (R-VULN-010), scoped to the claim holders the audited repository reaches.
	rule := evaluate.ClaimRule{Claims: vir.routing, Repos: repo.reader}
	out.names = evaluate.AuditRule{ClaimRule: rule, Router: vir.routing, Copies: store.NewAPI(in.db)}
	cfg := a.cfg.Vulnerabilities
	if !cfg.Enabled {
		return nil
	}
	adv, err := store.NewAudits(in.db)
	if err != nil {
		return err
	}
	pages, err := store.NewPages(in.caches, out.states, in.changes)
	if err != nil {
		return err
	}
	out.advisories, out.pages, out.rule = adv, pages, rule
	out.localAudits = cfg.Sources.OSV.Mode != "off"
	return nil
}

// hostPorts are the ports the Host hands to the formats' audit routes (R-VULN-017, R-VULN-018).
func (v vulnArea) hostPorts() formathost.VulnPorts {
	p := formathost.VulnPorts{Enabled: v.enabled, States: v.states, Advisories: v.advisories, Names: v.names, Audit: v.countAudit, LocalDefault: v.localAudits}
	if v.pages != nil {
		p.Pages = v.pages
	}
	return p
}
