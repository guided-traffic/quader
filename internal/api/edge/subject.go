// Package edge holds the conversions every HTTP entry point of the edge layer
// shares: the request to the subject authorization decides on and to the actor of
// an audit event, and the holder of the index a request decides on. It imports
// httpserver, authz, audit and bastionmain (the recognition of a forward) and none
// of the entry points (internal/api/v1, the raw /files/ routes, the format
// dispatcher), which all import it; the architecture test keeps it that way.
package edge

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// ActorFrom converts the caller into the actor of an audit event: kind, principal
// ID, name, and the credential that proved it (token ID and method). Every
// handler and every Caller of a domain call builds its actor here, so an event
// names the credential whatever area records it (Q-OPS-49).
func ActorFrom(p caller.Principal) audit.Actor {
	return audit.Actor{
		Kind: string(p.Kind), ID: p.ID, Name: p.Name,
		TokenID: p.Credential.TokenID, AuthMethod: string(p.Credential.Method), CI: authz.ActorCI(p.CI),
	}
}

// SubjectFrom converts a request into the subject authorization evaluates: the
// caller the authentication stage stored, and the endpoint whose listener
// accepted the request (R-EP-002), which selects the exposure ceiling of every
// decision on the subject (R-EP-013, Q-EP-20). It is the one conversion between
// the edge types and the domain type; the architecture test refuses a Subject
// built anywhere else, so a decision cannot lose its ceiling by a hand-made
// subject.
func SubjectFrom(r *http.Request) authz.Subject { return SubjectOf(r.Context()) }

// SubjectOf is [SubjectFrom] for code that holds the context of the request and
// not the request itself. The context is the one the endpoint's chain stored the
// caller and the endpoint in; outside a request it yields the anonymous subject
// without an endpoint, which a job or a command may not be.
func SubjectOf(ctx context.Context) authz.Subject {
	p := caller.PrincipalFrom(ctx)
	s := authz.Subject{
		Anonymous:  p.Anonymous,
		Kind:       principal.Kind(p.Kind),
		ID:         p.ID,
		Name:       p.Name,
		Mappings:   p.Mappings,
		CI:         p.CI,
		Scope:      p.Credential.Scope,
		TokenID:    p.Credential.TokenID,
		SessionID:  p.Credential.SessionID,
		AuthMethod: string(p.Credential.Method),
		MinEpoch:   p.MinEpoch,
		External:   p.External,
		Bastion:    bastionOf(ctx),
	}
	for _, g := range p.Groups {
		s.Groups = append(s.Groups, principal.GroupRef{ID: g.ID, Name: g.Name})
	}
	for _, c := range p.CIPrincipals {
		// The triggering users and service accounts of a CI token's bundle, whose live state bounds and widens it (R-CI-024, Q-AUTH-666).
		cp := authz.CIPrincipal{ID: c.ID, Kind: principal.Kind(c.Kind), Name: c.Name, Active: c.Active, External: c.External}
		for _, g := range c.Groups {
			cp.Groups = append(cp.Groups, principal.GroupRef{ID: g.ID, Name: g.Name})
		}
		s.CIPrincipals = append(s.CIPrincipals, cp)
	}
	if p.Kind == caller.KindSystem && p.Credential.Registry != nil && len(p.Credential.Registry.Entries) == 1 {
		// The one repository a scan token names, which the fixed rule of system:vuln-scanner-trivy reads (R-OCI-037, Q-OCI-228).
		s.SystemRepo = p.Credential.Registry.Entries[0].Repo
	}
	if l := p.Credential.Link; p.Kind == caller.KindLink && l.Opens() {
		// The one file the link subject reads and its creator, whose access opens it (R-AUTHZ-044, Q-STOR-645); a link that opens
		// nothing leaves it nil and reads nothing.
		s.Link = &authz.LinkTarget{Repo: l.Repo, Path: l.Path, Creator: LinkCreator(l.Creator)}
	}
	if c := p.Credential.ClientCert; p.Kind == caller.KindCertificate && c != nil {
		s.CertSerial = c.Serial // the certificate subject's serial, which its audit events name (Q-CLAMAV-12)
	}
	if ep := httpserver.EndpointFrom(ctx); ep != nil {
		// The endpoint's cache-fill policy and its exposure mode travel with its name, so the populate check and
		// whoever words an answer read one source (R-EP-019, Q-AUTHZ-153, R-EP-018).
		s.Endpoint, s.CacheFill, s.ExposureRules = ep.Name(), ep.CacheFill(), ep.ExposureMode() == config.ExposureRules
	}
	return s
}

// InternalCaller reports whether an answer may name the installation's hosts (Q-MAL-131), a project's people (Q-AUTHZ-470), who changed a
// signing key (Q-API-652), who added an owner to a package name (Q-AUTHZ-1142), who released a file and why (Q-MAL-179), who uploaded
// it (Q-SIG-2240), why a signer is blocked (Q-SIG-138360), who keeps the trust anchors and the signing identity (Q-SIG-139600)
// and who keeps a setting of the installation (Q-API-15270): an internal subject at the main installation's own door.
func InternalCaller(ctx context.Context) bool {
	_, viaBastion := bastionmain.RecognitionFrom(ctx)
	return SubjectOf(ctx).Internal() && !viaBastion
}

// LinkCreator is the creator of a link in the decision point's form; nil stays nil.
func LinkCreator(c *caller.LinkCreator) *authz.LinkCreator {
	if c == nil {
		return nil
	}
	out := &authz.LinkCreator{ID: c.ID, Kind: principal.Kind(c.Kind), Name: c.Name, Active: c.Active, External: c.External}
	for _, g := range c.Groups {
		out.Groups = append(out.Groups, principal.GroupRef{ID: g.ID, Name: g.Name})
	}
	return out
}

// bastionOf is the Bastion registration the request came through, whose distribution is a ceiling of every decision on the subject
// (R-AUTHZ-043, Q-AUTHZ-342): the one a forward was recognized for (an interface route of the Bastion itself decides no caller), or
// the one the Bastion's check and a catalogue's renderer store for their callers (caller.WithBastion). "" for a request at the
// main installation's own door.
func bastionOf(ctx context.Context) string {
	if id := caller.BastionFrom(ctx); id != "" {
		return id
	}
	if rec, ok := bastionmain.RecognitionFrom(ctx); ok && !rec.Route {
		return rec.BastionID
	}
	return ""
}
