package authz

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// The event names of authz (internal/audit/events_authz.go).
const (
	EventDenied        = "authz.denied"
	EventReadAllowed   = "authz.read.allowed"
	EventWriteAllowed  = "authz.write.allowed"
	EventPolicyCreated = "authz.policy.created"
	EventPolicyUpdated = "authz.policy.updated"
	EventPolicyDeleted = "authz.policy.deleted"
	EventRoleBound     = "authz.role.bound"
	EventRoleUnbound   = "authz.role.unbound"
)

// actorOf converts the subject to the actor of an audit event. The kind of a
// principal is the string of its principal.Kind, which is also the kind of the
// edge type (v1.ActorFrom), so both build the same actor.
func actorOf(sub Subject) audit.Actor {
	if sub.Anonymous {
		return audit.Actor{Kind: string(principal.KindAnonymous)}
	}
	kind := string(sub.Kind)
	if kind == "" { // a subject a test built by name only
		kind = string(principal.KindUser)
	}
	return audit.Actor{Kind: kind, ID: sub.ID, Name: sub.Name, TokenID: sub.TokenID, AuthMethod: sub.AuthMethod, CI: ActorCI(sub.CI)}
}

// ActorCI is the job of a CI token's audit events (Q-AUTHZ-447, Q-AUTHZ-449): the issuer and the repository of its bundle and
// the run its claims named, read from the bundle without a query. Nil for a subject without a bundle.
func ActorCI(f *claims.Frozen) *audit.CIJob {
	if f == nil {
		return nil
	}
	j := audit.CIJob{Issuer: f.Issuer, RepositoryID: f.RepositoryID, RepositoryPath: f.RepositoryPath}
	if f.Job != nil {
		j.Ref, j.Environment, j.PipelineID, j.JobID, j.TriggeredBy = f.Job.Ref, f.Job.Environment, f.Job.PipelineID, f.Job.JobID, f.Job.TriggeredBy
	}
	return &j
}

func credentialKind(sub Subject) string {
	switch {
	case isCertificate(sub):
		return "client_certificate"
	case isLink(sub):
		return "link"
	case sub.SessionID != "":
		return "session"
	case sub.TokenID != "":
		return "token"
	}
	return "none"
}

func actionStrings(c Coordinate) []string {
	if len(c.Actions) == 0 {
		return []string{string(Read)}
	}
	out := make([]string, len(c.Actions))
	for i, a := range c.Actions {
		out[i] = string(a)
	}
	return out
}

// audit records the decision as R-AUTHZ-029 says. Refusals are recorded
// asynchronously: refused writes always, refused reads with authz.audit.reads
// denied or all, anonymous refusals only with audit.record_anonymous_denials.
// Allowed reads are recorded only with reads: all. An allowed write is recorded
// by the writer in the transaction of the change (see [Engine.RecordAllowed]).
func (e *Engine) audit(ctx context.Context, sub Subject, c Coordinate, d Decision) {
	if isSystem(sub) {
		// A system subject reads for the installation's own records; no event per request (R-OCI-037 "Audit").
		return
	}
	read := readType(c)
	reads := e.o.Config.Audit.Reads
	switch d.Outcome {
	case Allow:
		if read && reads == config.AuthzReadsAll {
			e.rec.Record(ctx, e.decisionEvent(EventReadAllowed, sub, c, d))
		}
		return
	case DenyEpochUnknown:
		return
	}
	if read && reads == config.AuthzReadsNone {
		return
	}
	if sub.Anonymous && !e.o.Audit.RecordAnonymousDenials {
		return
	}
	e.rec.Record(ctx, e.decisionEvent(EventDenied, sub, c, d))
}

func (e *Engine) decisionEvent(name string, sub Subject, c Coordinate, d Decision) audit.Event {
	details := map[string]any{
		"reason": d.Reason, "status": d.Status(), "actions": actionStrings(c), "repository": c.Repository,
		"required_action": strings.Join(actionStrings(c), ","),
		"credential":      credentialKind(sub), "replica": e.o.Replica, "epoch": d.Epoch,
	}
	if c.Class != "" {
		details["class"] = string(c.Class)
	}
	if c.Format != "" {
		details["format"] = c.Format
	}
	if c.Package != "" {
		details["package"] = c.Package
	}
	if c.Path != "" {
		details["path"] = c.Path
	}
	if sub.Endpoint != "" {
		details["endpoint"] = sub.Endpoint
	}
	if d.reserved != nil {
		// The reservation that refused a first publish (R-AUTHZ-018 rule 1), by its pattern.
		details["reservation"] = d.reserved.pattern
	}
	if d.spelling != "" {
		details["spelling"] = d.spelling
	}
	if by := d.AskedBy.Principal; by.Kind != "" {
		details["askedBy"] = refOfActor(by)
		if by.ID != "" {
			details["askedById"] = by.ID
		}
	}
	if sub.CertSerial != "" {
		// The certificate subject's serial stands where a token stands (Q-CLAMAV-12); the audit's token column holds token IDs only.
		details["client_cert_serial"] = sub.CertSerial
	}
	if len(d.Sources) > 0 {
		details["sources"] = d.Sources
	}
	if name == EventWriteAllowed || name == EventReadAllowed {
		if u := decisionUnit(c); u != "" {
			details["unit"] = u
		}
	}
	raw, _ := json.Marshal(details)
	// Repository and Path are the columns the writer's deduplication keys on
	// (R-OPS-015); a package operation has a package name and no path.
	out := audit.Event{
		Type: name, Actor: actorOf(sub), Outcome: audit.Denied, Reason: d.Reason,
		Subject:    audit.Subject{Kind: "repository", Name: c.Repository.String()},
		Repository: c.Repository.String(), Path: firstNonEmpty(c.Path, c.Package), Endpoint: sub.Endpoint,
		Source: audit.Source{TraceID: d.AskedBy.TraceID}, Details: raw,
	}
	if d.Outcome == Allow {
		out.Outcome = audit.Success
	}
	return out
}

// decisionUnit is the unit an allowed write or read names (operations-and-observability.md R-OPS-056): its package, so that the writes
// of one act of one caller on one package are one row of the audit log beside the act's own, and the reads of a pull one beside its
// download; for a path of no package, its folder (the folder with a slash at its end, "/" for the root, as a change of a format whose unit
// is a file names it); "" where it names neither.
func decisionUnit(c Coordinate) string {
	switch {
	case c.Package != "":
		return c.Package
	case c.Path != "":
		folder := ""
		if i := strings.LastIndexByte(c.Path, '/'); i >= 0 {
			folder = c.Path[:i]
		}
		return folder + "/"
	}
	return ""
}

// auditCapability records a refused management operation (R-AUTHZ-029).
func (e *Engine) auditCapability(ctx context.Context, sub Subject, permission string, d Decision) {
	if sub.Anonymous && !e.o.Audit.RecordAnonymousDenials {
		return
	}
	details := map[string]any{
		"reason": d.Reason, "status": d.Status(), "permission": permission, "required_action": permission,
		"credential": credentialKind(sub), "replica": e.o.Replica, "epoch": d.Epoch,
	}
	// The project the operation names, which a delegate's role would have had to admit (R-AUTHZ-029): denials of probing
	// across projects can then be filtered per project. The subject, and so the deduplication, stays the permission.
	if p := RequestProjectFrom(ctx); p != "" {
		details["project"] = p
	}
	raw, _ := json.Marshal(details)
	e.rec.Record(ctx, audit.Event{
		Type: EventDenied, Actor: actorOf(sub), Outcome: audit.Denied, Reason: d.Reason,
		Subject: audit.Subject{Kind: "permission", Name: permission}, Details: raw,
	})
}

// RefusedChange is a change of a repository that the decision point admitted and its service refused with 403, because of what the change
// reaches beyond the repository (Q-AUTHZ-15550).
type RefusedChange struct {
	// Repository is the repository the change is of. What else the change reaches is not part of the event.
	Repository qname.Repo
	// Reason is ReasonShadowingWithheld, or ReasonCapability where the change needs a capability the caller lacks for it.
	Reason string
	// Required is the capability the caller lacks, or RequiredConfirmShadowing.
	Required string
}

// RequiredConfirmShadowing is the required action of a change refused with ReasonShadowingWithheld: the confirmation its request carries
// in confirmShadowing, which the caller cannot give.
const RequiredConfirmShadowing = "confirmShadowing"

// RecordRefused implements [Decider]: a refused change is counted and recorded as a refused write, with the repository as its subject.
func (e *Engine) RecordRefused(ctx context.Context, idx *Index, sub Subject, c RefusedChange) {
	d := Decision{Outcome: DenyVisible, Reason: c.Reason, Epoch: idx.Epoch()}
	e.m.decisions.WithLabelValues("deny", d.Reason, c.Required).Inc()
	if sub.Anonymous && !e.o.Audit.RecordAnonymousDenials {
		return
	}
	details := map[string]any{
		"reason": d.Reason, "status": d.Status(), "repository": c.Repository, "project": c.Repository.Project,
		"required_action": c.Required, "credential": credentialKind(sub), "replica": e.o.Replica, "epoch": d.Epoch,
	}
	if c.Reason == ReasonCapability {
		details["permission"] = c.Required
	}
	if sub.Endpoint != "" {
		details["endpoint"] = sub.Endpoint
	}
	raw, _ := json.Marshal(details)
	e.rec.Record(ctx, audit.Event{
		Type: EventDenied, Actor: actorOf(sub), Outcome: audit.Denied, Reason: d.Reason,
		Subject:    audit.Subject{Kind: "repository", Name: c.Repository.String()},
		Repository: c.Repository.String(), Endpoint: sub.Endpoint, Details: raw,
	})
}

// requestProjectKey carries the project an operation names to the audit event of its refusal.
type requestProjectKey struct{}

// WithRequestProject returns ctx carrying the project key the operation names; the shared authorization step of the management
// API sets it before it asks for a capability, and the event of a refusal names it (R-AUTHZ-029).
func WithRequestProject(ctx context.Context, project string) context.Context {
	if project == "" {
		return ctx
	}
	return context.WithValue(ctx, requestProjectKey{}, project)
}

// RequestProjectFrom returns the project WithRequestProject put into ctx, "" for none.
func RequestProjectFrom(ctx context.Context) string {
	p, _ := ctx.Value(requestProjectKey{}).(string)
	return p
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// RecordAllowed records an allowed write or populate in the transaction of the
// change (R-AUTHZ-029): if the audit row cannot be written, the change fails.
// The writer (files, formats) calls it with the decision it acted on.
func (e *Engine) RecordAllowed(ctx context.Context, tx meta.Tx, sub Subject, c Coordinate, d Decision) error {
	return e.rec.RecordTx(ctx, tx, e.decisionEvent(EventWriteAllowed, sub, c, d))
}
