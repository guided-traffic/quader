package app

import (
	"time"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// endpointRules turns an endpoint's configuration into the rules the
// authentication stage applies after it selected the credential (R-EP-010):
// sessions only where the surface holds ui, the accepted token types, whether
// only tokens bound to the endpoint pass, whether a request without a
// credential may become anonymous, and whether the sign-in and the start of a
// command-line login stay open where it may not. The defaults are those of R-EP-001: the
// default endpoint accepts sessions, PATs, SATs, CI tokens, links and Ollama keys, unbound, and
// defers to R-AUTH-037; a further endpoint accepts only SATs bound to it and no
// anonymous request (Q-EP-10). Configuration validation refuses an empty list
// of token types, which the stage would read as no restriction.
func endpointRules(rt *endpointRuntime) auth.EndpointRules {
	types := make([]token.Type, 0, len(rt.cfg.TokenTypes))
	for _, t := range rt.cfg.TokenTypes {
		types = append(types, token.Type(t))
	}
	return auth.EndpointRules{
		Name:            rt.cfg.Name,
		AcceptsSession:  rt.ep.Serves(config.SurfaceUI),
		TokenTypes:      types,
		BoundTokensOnly: rt.cfg.BoundTokensOnly,
		Anonymous:       rt.cfg.Anonymous,
		// The configured surface: npm's legacy login is a route of packages, which serves no ui (R-AUTH-037).
		SignIn:       rt.cfg.Serves(config.SurfaceUI),
		BrowserLogin: rt.ep.OffersBrowserLogin(),
		CodeLogin:    rt.ep.OffersCodeLogin(),
		// A verified client certificate is the certificate subject's credential (R-EP-010 item 5, formats/clamav.md R-CLAMAV-010).
		ClientCertificates: rt.cfg.ClientCertificates,
		// The scan listener's endpoint accepts scan tokens only (R-ARCH-037, wire_scan_listener.go).
		ScanOnly: rt.cfg.Name == config.ScanEndpoint,
	}
}

// principalFromResult is the one conversion from the authentication stage's
// result to the value the chain stores. The identity area owns it; it holds IDs
// and states, never a token value, and a token's hash only as the value that renders nothing.
func principalFromResult(r auth.Result) caller.Principal {
	if r.Anonymous {
		p := caller.AnonymousPrincipal()
		if r.Credential.Registry != nil {
			// An anonymous registry token: anonymous, with its grant as a further ceiling (R-OCI-005).
			p.Credential = caller.Credential{
				Method: caller.AuthMethod(r.Credential.Method), ExpiresAt: r.Credential.ExpiresAt, Registry: registryGrant(r.Credential.Registry, nil),
			}
		}
		return p
	}
	p := caller.Principal{
		Kind: caller.PrincipalKind(r.Principal.Kind),
		ID:   r.Principal.ID,
		Name: r.Principal.Name,
		// The external flag the stage read with the status and the groups (R-AUTH-044).
		External: r.Principal.External,
		Credential: caller.Credential{
			Method:    caller.AuthMethod(r.Credential.Method),
			SessionID: r.Credential.SessionID,
			// The security key of a local administrator session (R-AUTH-048), for whoami.
			SecurityKey: r.Credential.SecurityKey,
			TokenID:     r.Credential.TokenID,
			ExpiresAt:   r.Credential.ExpiresAt,
			TokenType:   caller.TokenType(r.Credential.TokenType),
			// The subject of the request's budget for a technical token (R-AUTH-045, R-LIM-001).
			TechnicalTokenID: r.Credential.TechnicalTokenID,
			BasicUsername:    r.Credential.BasicUsername,
			Scope:            r.Credential.Scope,
			Registry:         registryGrant(r.Credential.Registry, r.Credential.NarrowedExpiresAt),
			// The scan's ID of a scan token, for the request log of the scan listener (R-OCI-037).
			ScanID: r.Credential.ScanID,
		},
	}
	if sum := r.Credential.SecretSHA256; sum != ([32]byte{}) {
		// What a download grant of the request is bound to (endpoints.md R-EP-021).
		p.Credential.TokenHash = caller.HashOf(sum)
	}
	if c := r.Credential.Certificate; c != nil {
		// The leaf of the certificate subject (R-CLAMAV-010): its subject stands where a user stands, its serial where a token stands.
		p.Credential.ClientCert = &caller.ClientCert{Subject: c.Subject, Issuer: c.Issuer, Serial: c.Serial}
	}
	if l := r.Credential.Link; l != nil {
		// The one file of a link and its creator, or the reason it opens none (R-STOR-113, Q-STOR-645).
		p.Credential.Link = &caller.LinkReach{Repo: l.Repo, ItemID: l.ItemID, Path: l.Path, Creator: linkCreator(l.Creator), Refusal: l.Refusal}
	}
	if b := r.Credential.Blob; b != nil {
		// The reach of a blob token, the malware scanner's read (R-MAL-006).
		p.Credential.ScanBlob = &caller.ScanBlob{Repo: b.Repo, Digest: b.Digest}
	}
	for _, g := range r.Groups {
		p.Groups = append(p.Groups, caller.GroupRef{ID: g.ID, Name: g.Name})
	}
	if r.CI != nil {
		// A CI token's principal set is its mappings (R-AUTHZ-002); the bundle carries the rest.
		p.CI = r.CI
		p.Mappings = append([]string(nil), r.CI.Mappings...)
		// The triggering users and service accounts the bundle names, as the stage read them (Q-AUTH-666).
		for _, c := range r.CIPrincipals {
			cp := caller.CIPrincipal{ID: c.ID, Kind: caller.PrincipalKind(c.Kind), Name: c.Name, Active: c.Active, External: c.External}
			for _, g := range c.Groups {
				cp.Groups = append(cp.Groups, caller.GroupRef{ID: g.ID, Name: g.Name})
			}
			p.CIPrincipals = append(p.CIPrincipals, cp)
		}
	}
	return p
}

// linkCreator converts the creator of a link to the edge's value; nil stays nil.
func linkCreator(c *auth.LinkCreator) *caller.LinkCreator {
	if c == nil {
		return nil
	}
	out := &caller.LinkCreator{
		ID: c.ID, Kind: caller.PrincipalKind(c.Kind), Name: c.Name, Active: c.Status == principal.StatusActive, External: c.External,
	}
	for _, g := range c.Groups {
		out.Groups = append(out.Groups, caller.GroupRef{ID: g.ID, Name: g.Name})
	}
	return out
}

// registryGrant converts the grant of a registry token to the edge's value (R-OCI-005); nil stays nil.
func registryGrant(g *registrytoken.Grant, narrowedExpires *time.Time) *caller.RegistryGrant {
	if g == nil {
		return nil
	}
	out := &caller.RegistryGrant{Catalog: g.Catalog, Digest: g.Digest, NarrowedExpiresAt: narrowedExpires}
	for _, e := range g.Entries {
		out.Entries = append(out.Entries, caller.RegistryEntry{
			Repo: e.Repo, Name: e.Name,
			Pull: e.Actions.Has(registrytoken.Pull), Push: e.Actions.Has(registrytoken.Push), Delete: e.Actions.Has(registrytoken.Delete),
		})
	}
	return out
}
