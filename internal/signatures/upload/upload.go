// Package upload checks a publisher's attestations while their upload waits (signatures.md R-SIG-081 to R-SIG-083, ADR-435): the format
// hands its host the file's name and SHA-256 and the attestation objects (PEP 740), the host hands them here with the repository and
// the uploading credential, and the answer is the publisher statement written from the uploading CI job and, per attestation, valid or
// the first failing step's reason. The check is the worker's verifier (sigstore.CheckUpload through all.CheckUpload), run in the replica
// that serves the upload, offline: the trust roots are the public root in use and the own roots of the Sigstore identity anchors of the
// repository's scope, read from the store and kept until the anchor epoch moves. A refusal records signature.attestation_refused, and
// every check counts in quader_signatures_upload_checks_total and quader_signatures_upload_check_duration_seconds.
package upload

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/all"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore"
	"github.com/guided-traffic/quader/internal/signatures/store"
)

// The bounds of an upload's attestations (formats/pypi.md Q-PYPI-46, H-3311): at most MaxAttestations objects of together MaxBytes.
const (
	MaxAttestations = 8
	MaxBytes        = 256 << 10
)

// noPublisher is the detail of an upload whose credential names no publisher (R-SIG-082).
const noPublisher = "the upload names no publisher: attestations are taken from the upload of a GitHub or GitLab CI job"

// publicRootHeld follows the detail of a certificate no root in use issued while a restore holds the public root (Q-SIG-8430): the
// uploader learns that the attestation need not be at fault, not that a restore happened.
const publicRootHeld = "; the public Sigstore root is out of use in this installation until its refresh succeeds, " +
	"which an administrator sees in the signature settings"

// DefaultTimeout is the deadline of one upload's check, all its attestations together (signatures.check_timeout's default).
const DefaultTimeout = 5 * time.Second

// Source is what the check reads: the anchor epoch, the material of the scopes under it, and the CI job of a token. *store.Store
// implements it.
type Source interface {
	Epoch(ctx context.Context) (int64, error)
	TrustMaterial(ctx context.Context) (store.TrustMaterial, error)
	UploadJob(ctx context.Context, tokenID string) (store.UploadJob, bool, error)
}

// Options configure a [Checker].
type Options struct {
	Source Source
	// Audit records signature.attestation_refused; nil records nothing.
	Audit audit.Recorder
	// Metrics counts the checks; nil counts nothing.
	Metrics *Metrics
	// Limits are the bounds of R-SIG-013 (signatures.max_object_size, max_chain); zero fields are the defaults.
	Limits scheme.Limits
	// Timeout is the deadline of one upload's check (signatures.check_timeout); 0 is DefaultTimeout.
	Timeout time.Duration
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Request is one upload's attestations and what the host knows of the upload.
type Request struct {
	// Format is the format's ID, the metrics' label.
	Format string
	// Repository is the repository the upload stores into and ProjectID its project's ID, whose anchors join the scope (R-SIG-016).
	Repository qname.Repo
	ProjectID  string
	// Path is the canonical path the upload stores its file at.
	Path string
	// SubjectName is the uploaded file's name and Subject its SHA-256, which each statement must name.
	SubjectName string
	Subject     [32]byte
	// Attestations are the attestation objects as uploaded.
	Attestations [][]byte
	// CIToken is the ID of the CI token that authenticated the upload, "" for every other credential (R-SIG-082).
	CIToken string
	// Actor, Source and Endpoint are the audit event's.
	Actor    audit.Actor
	Origin   audit.Source
	Endpoint string
}

// Verdict is one attestation's: Reason "" when it passed, else the first failing step's closed reason (R-SIG-006, R-SIG-080) with a
// sentence in plain words, and the certificate's identity as the read found it.
type Verdict struct {
	Reason   string
	Detail   string
	Identity string
}

// Answer is an upload's check: the publisher statement written from the uploading CI job (nil when the credential names none) and one
// verdict per attestation, in order.
type Answer struct {
	Publisher []byte
	Verdicts  []Verdict
}

// Refused answers the index of the first attestation that failed; ok is false when every one passed.
func (a Answer) Refused() (int, bool) {
	for i, v := range a.Verdicts {
		if v.Reason != "" {
			return i, true
		}
	}
	return 0, false
}

// Checker checks uploads' attestations; one per replica, safe for concurrent use.
type Checker struct {
	o Options

	mu     sync.Mutex
	loaded bool
	epoch  int64
	scopes scopes
}

// scopes are the roots of the scopes under one epoch: the installation's (the public root in use and the installation's anchors'
// own) and, while project anchors are on, each project's anchors' own by project ID; held says that a restore holds the public root out
// of use.
type scopes struct {
	held         bool
	installation []scheme.SigstoreRoot
	projects     map[string][]scheme.SigstoreRoot
}

// New builds a Checker.
func New(o Options) (*Checker, error) {
	if o.Source == nil {
		return nil, errors.New("upload: no source of the trust roots")
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Checker{o: o}, nil
}

// Check checks the attestations of one upload. An error is a check that could not run (the store, the deadline): the upload fails
// without a verdict.
func (c *Checker) Check(ctx context.Context, r Request) (Answer, error) {
	start := c.o.Now()
	ctx, cancel := context.WithTimeout(ctx, c.o.Timeout)
	defer cancel()
	ans, err := c.check(ctx, r)
	if err != nil {
		c.o.Metrics.observe(r.Format, "failed", c.o.Now().Sub(start))
		return Answer{}, err
	}
	result := "valid"
	if i, refused := ans.Refused(); refused {
		result = ans.Verdicts[i].Reason
		c.record(ctx, r, ans, i)
	}
	c.o.Metrics.observe(r.Format, result, c.o.Now().Sub(start))
	return ans, nil
}

func (c *Checker) check(ctx context.Context, r Request) (Answer, error) {
	ans := Answer{Verdicts: make([]Verdict, len(r.Attestations))}
	if bounded(r.Attestations, ans.Verdicts) {
		return ans, nil
	}
	if r.CIToken != "" {
		job, ok, err := c.o.Source.UploadJob(ctx, r.CIToken)
		if err != nil {
			return Answer{}, fmt.Errorf("upload: the CI job of the token: %w", err)
		}
		if ok {
			ans.Publisher = Statement(job)
		}
	}
	if ans.Publisher == nil {
		// No publisher to hold them to: every attestation is refused unread, so only a CI job's upload makes this replica parse
		// one (security/artifact-signatures.md H-3311).
		for i := range ans.Verdicts {
			ans.Verdicts[i] = Verdict{Reason: signatures.ReasonPublisherUnknown, Detail: noPublisher}
		}
		return ans, nil
	}
	roots, held, err := c.roots(ctx, r.ProjectID)
	if err != nil {
		return Answer{}, err
	}
	for i, att := range r.Attestations {
		out, err := all.CheckUpload(ctx, scheme.Input{
			Role: signatures.RolePublisher, Raw: att, ObjectSize: int64(len(att)), Subject: r.Subject, SubjectName: r.SubjectName,
			Publisher: ans.Publisher, ReceivedAt: c.o.Now(), Now: c.o.Now(), Roots: roots, Limits: c.o.Limits,
		}, 0)
		if err != nil {
			return Answer{}, fmt.Errorf("upload: attestation %d: %w", i+1, err)
		}
		v := verdictOf(out.Result)
		if held && v.Detail == sigstore.NoRootDetail {
			v.Detail += publicRootHeld
		}
		ans.Verdicts[i] = v
	}
	return ans, nil
}

// bounded refuses every attestation with limits_exceeded when there are more than MaxAttestations or they are larger than MaxBytes
// together, and reports whether it did.
func bounded(atts [][]byte, out []Verdict) bool {
	total := 0
	for _, a := range atts {
		total += len(a)
	}
	var detail string
	switch {
	case len(atts) > MaxAttestations:
		detail = fmt.Sprintf("more than %d attestations", MaxAttestations)
	case total > MaxBytes:
		detail = fmt.Sprintf("the attestations are larger than %d KiB together", MaxBytes>>10)
	default:
		return false
	}
	for i := range out {
		out[i] = Verdict{Reason: signatures.ReasonLimitsExceeded, Detail: detail}
	}
	return true
}

// verdictOf is a check's result as a verdict: valid passes, any other state refuses with its reason.
func verdictOf(res signatures.Result) Verdict {
	var s signatures.Signer
	_ = json.Unmarshal(res.Signer, &s) // a signer the read could not fill leaves the identity empty
	if res.State == signatures.StateValid {
		return Verdict{Identity: s.Identity}
	}
	reason := res.Reason
	if reason == "" {
		reason = signatures.ReasonContentUnreadable
	}
	detail := s.Detail
	if detail == "" {
		detail = "the attestation does not verify"
	}
	return Verdict{Reason: reason, Detail: detail, Identity: s.Identity}
}

// roots answers the roots of a repository's scope: the installation's, and its project's anchors' own while project anchors are on; held
// says that the public root is left out since a restore.
// The material is read again when the anchor epoch moved since it was read.
func (c *Checker) roots(ctx context.Context, projectID string) (roots []scheme.SigstoreRoot, held bool, err error) {
	epoch, err := c.o.Source.Epoch(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("upload: the anchor epoch: %w", err)
	}
	c.mu.Lock()
	sc, fresh := c.scopes, c.loaded && c.epoch == epoch
	c.mu.Unlock()
	if !fresh {
		m, err := c.o.Source.TrustMaterial(ctx)
		if err != nil {
			return nil, false, fmt.Errorf("upload: the trust roots: %w", err)
		}
		sc = scopesOf(m)
		c.mu.Lock()
		c.loaded, c.epoch, c.scopes = true, m.Epoch, sc
		c.mu.Unlock()
	}
	out := append([]scheme.SigstoreRoot(nil), sc.installation...)
	return append(out, sc.projects[projectID]...), sc.held, nil
}

// scopesOf takes the Sigstore roots of the material: the public root in use, and each enabled Sigstore identity anchor's own root in the
// installation's scope or its project's. An anchor whose material does not parse is skipped, as the worker skips it.
func scopesOf(m store.TrustMaterial) scopes {
	sc := scopes{held: m.PublicRootHeld, projects: map[string][]scheme.SigstoreRoot{}}
	if len(m.PublicRoot) > 0 {
		sc.installation = append(sc.installation, scheme.SigstoreRoot{TrustedRoot: m.PublicRoot})
	}
	for _, a := range m.Anchors {
		p := a.Anchor.Parsed
		if p == nil || p.Sigstore == nil || len(p.Sigstore.TrustedRoot) == 0 {
			continue
		}
		r := scheme.SigstoreRoot{AnchorID: a.Anchor.ID, TrustedRoot: p.Sigstore.TrustedRoot}
		switch {
		case a.Anchor.Scope != anchors.ScopeProject:
			sc.installation = append(sc.installation, r)
		case m.ProjectAnchors && a.Project != "":
			sc.projects[a.Project] = append(sc.projects[a.Project], r)
		}
	}
	return sc
}

// record writes signature.attestation_refused for the attestation at i (R-SIG-083).
func (c *Checker) record(ctx context.Context, r Request, ans Answer, i int) {
	v := ans.Verdicts[i]
	d := map[string]any{
		"repository": r.Repository.String(), "path": r.Path, "attestation": i + 1, "reason": v.Reason, "identity": v.Identity,
	}
	if json.Valid(ans.Publisher) {
		d["publisher"] = json.RawMessage(ans.Publisher)
	}
	body, err := json.Marshal(d)
	if err != nil {
		return
	}
	c.o.Audit.Record(ctx, audit.Event{
		Type: audit.EventSignatureAttestationRefused, Actor: r.Actor, Outcome: audit.Denied, Reason: v.Reason, Source: r.Origin,
		Subject:    audit.Subject{Kind: "repository", Name: r.Repository.String()},
		Repository: r.Repository.String(), Project: r.Repository.Project, Path: r.Path, Endpoint: r.Endpoint, Details: body,
	})
}
