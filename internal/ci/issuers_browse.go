package ci

import (
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// The provider connection an issuer is browsed with in the mapping editor (R-CI-038, Q-CI-81): browsing exists only where a pick
// becomes a pin, so only the CI systems whose provider has a connection kind are browsed. GitHub Actions, GitLab and Bitbucket
// Pipelines through their logins, Forgejo and Codeberg through a pasted token. Every other recipe (Jenkins, CircleCI, Buildkite,
// Azure DevOps via Entra, Kubernetes) has no browser: its tokens name no repository a user could pick at a provider, or the
// provider has no connection kind.

// BrowseKind is the provider connection kind an issuer is browsed with, "" for an issuer that has none.
func BrowseKind(kind, recipe string) string {
	switch kind {
	case KindGitHub:
		return config.CIProviderGitHub
	case KindGitLab:
		return config.CIProviderGitLab
	case KindBitbucket:
		return config.CIProviderBitbucket
	case KindGeneric:
		if recipe == "forgejo" {
			return config.CIProviderForgejo
		}
	}
	return ""
}

// browseHost is the host of the provider's web address that runs the CI system of an issuer URL: github.com for GitHub's own
// and an enterprise's issuer, <subdomain>.ghe.com for GHE.com, the instance's host for a self-managed GitLab, a GitHub
// Enterprise Server and a Forgejo, bitbucket.org for every workspace; "" where the issuer URL is none of the profile's hosts.
func browseHost(kind, recipe, issuer string) string {
	id := kind
	if kind == KindGeneric {
		id = recipe
	}
	p, ok := profile.ByID(id)
	if !ok {
		return ""
	}
	h, value, ok := p.HostOf(issuer)
	if !ok {
		return ""
	}
	switch h.ID {
	case "github.com", "enterprise-cloud":
		return "github.com"
	case "ghe.com":
		return value + ".ghe.com"
	case "bitbucket.org":
		return "bitbucket.org"
	case "gitlab.com", "codeberg.org":
		return h.ID
	}
	// self-managed and enterprise-server: the parameter is the host.
	return value
}

// DefaultBrowseProvider is the connection an issuer is browsed with when nobody named one (R-CI-038): the first connection by
// name of the issuer's browse kind whose web address is on the host that runs the issuer's CI system; "" when none is.
func DefaultBrowseProvider(kind, recipe, issuer string, providers []config.CIProvider) string {
	want := BrowseKind(kind, recipe)
	host := browseHost(kind, recipe, issuer)
	if want == "" || host == "" {
		return ""
	}
	var names []string
	for _, p := range providers {
		u, err := url.Parse(p.EffectiveWebURL())
		if p.Kind == want && err == nil && strings.EqualFold(u.Hostname(), host) {
			names = append(names, p.Name)
		}
	}
	slices.Sort(names)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// browseProviderField checks a browse provider an input names: a declared connection of the issuer's browse kind.
func browseProviderField(name, kind, recipe string, providers []config.CIProvider) *errs.FieldError {
	want := BrowseKind(kind, recipe)
	if want == "" {
		f := field("/browseProvider", string(reason.BrowseProviderInvalid),
			"This CI system has no pipeline picker: its tokens name nothing a user could pick at a provider (R-CI-038).")
		return &f
	}
	for _, p := range providers {
		if p.Name == name {
			if p.Kind != want {
				f := field("/browseProvider", string(reason.BrowseProviderInvalid), "The provider connection "+name+" is of kind "+p.Kind+", not "+want+".")
				return &f
			}
			return nil
		}
	}
	f := field("/browseProvider", string(reason.BrowseProviderInvalid), "No provider connection of that name is declared in ci.providers.")
	return &f
}

// resolveBrowseProvider fills Issuer.BrowseProvider from an input (R-CI-038): nil takes the default by host, "" names none.
func resolveBrowseProvider(in IssuerInput, is *Issuer, providers []config.CIProvider) []errs.FieldError {
	if in.BrowseProvider == nil {
		is.BrowseProvider = DefaultBrowseProvider(is.Kind, is.Recipe, is.Issuer, providers)
		return nil
	}
	is.BrowseProvider = strings.TrimSpace(*in.BrowseProvider)
	if is.BrowseProvider == "" {
		return nil
	}
	if f := browseProviderField(is.BrowseProvider, is.Kind, is.Recipe, providers); f != nil {
		return []errs.FieldError{*f}
	}
	return nil
}
