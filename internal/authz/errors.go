package authz

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// Reason codes of R-AUTHZ-029, the values of Decision.Reason.
const (
	ReasonAllowGrant = "allow.grant"
	ReasonAllowRole  = "allow.role"
	// ReasonAllowSystem: the fixed rule of a system subject admitted it (R-AUTHZ-002, system.go).
	ReasonAllowSystem = "allow.system"
	// ReasonAllowCertificate: the fixed rule of the certificate subject admitted it (R-AUTHZ-002, certificate.go).
	ReasonAllowCertificate = "allow.certificate"
	// ReasonAllowLink: the fixed rule of the link subject admitted it (R-AUTHZ-044, link.go).
	ReasonAllowLink = "allow.link"
	// ReasonAllowVisibility: a visibility level admitted the read (R-AUTHZ-035 rule 9); ReasonWiki: the wiki read was refused
	// where the artifacts read is allowed (R-AUTHZ-034).
	ReasonAllowVisibility = "allow.visibility"
	ReasonWiki            = "deny.wiki"
	ReasonUnauthenticated = "deny.unauthenticated"
	ReasonNoGrant         = "deny.no-grant"
	ReasonScope           = "deny.scope"
	// ReasonTriggeringUser: a CI token's contributions give the action only where they are bound to the triggering user, whose own
	// decision refuses it (ci-federation.md R-CI-024, Q-AUTHZ-421).
	ReasonTriggeringUser          = "deny.triggering-user"
	ReasonVirtualGate             = "deny.virtual-gate"
	ReasonAnonymousPartialVirtual = "deny.anonymous-partial-virtual"
	// ReasonUnlisted: the caller reads an unlisted repository only by its level, which reads no listing (formats/generic.md
	// R-GENERIC-018); the refusal is a 404.
	ReasonUnlisted         = "deny.unlisted"
	ReasonCapability       = "deny.capability"
	ReasonStale            = "deny.stale"
	ReasonExposure         = "deny.exposure"
	ReasonEndpointReadOnly = "deny.endpoint_read_only"
	ReasonEpochUnknown     = "deny.epoch-unknown"
	// ReasonRepositoryDisabled: a system subject's rule refused only because the repository is disabled in the replica's index
	// (system.go, Q-VULN-226); the 404 names the code repository_disabled.
	ReasonRepositoryDisabled = "deny.repository-disabled"
	// ReasonPopulate: the caller may read the remote repository but not populate
	// it (R-AUTHZ-008); ReasonOwnership: the action is allowed, ownership is not
	// (R-AUTHZ-018).
	ReasonPopulate  = "deny.populate"
	ReasonOwnership = "deny.ownership"
	// ReasonShadowingWithheld: the action is allowed, but the change of the repository moves names the caller is not told, so it cannot
	// confirm them (repositories-and-proxy.md R-REPO-048, 403 shadowing_withheld; RefusedChange).
	ReasonShadowingWithheld = "deny.shadowing_withheld"
	// ReasonMirror is the reason of the populate event of a fill that a mirror's pass made: the system filled the cache and
	// no request asked for it (R-REPO-057, Q-REPO-145).
	ReasonMirror = "mirror"
	// ReasonBackgroundDownload is the reason of the populate event of a fill that the background download of a probe made: the
	// system filled the cache for the version a client named without fetching it (repositories-and-proxy.md R-REPO-065).
	ReasonBackgroundDownload = "background-download"
	// ReasonDownloadAhead is the reason of the populate event of a fill that a download ahead of a client made: a person, a bulk, a
	// request or an allow queued the version (remote-curation.md R-CUR-010); the actor is system:background-download as for a probe's.
	ReasonDownloadAhead = "download-ahead"
	// ReasonImageDatabase is the reason of the populate event of a fill that the image scanning's task made: the system made the
	// database's repository hold the layer of the analyser's database (vulnerability-scanning.md R-VULN-044).
	ReasonImageDatabase = "image-database"
	// ReasonShadowCheck is the reason of the populate event of an index that the shadowing check had a remote store or renew: the system
	// filled the cache, for the upload or the change that Decision.AskedBy names (repositories-and-proxy.md R-REPO-048).
	ReasonShadowCheck = "shadow-check"
)

// codeEndpointReadOnly is registered by the endpoints area (R-EP-013); authz
// only names it.
const codeEndpointReadOnly = "endpoint_read_only"

// staleRetryAfter is the Retry-After of an authz_stale answer: it does not
// depend on the coordinate, so it reveals nothing about existence (R-AUTHZ-016).
const staleRetryAfter = 2 * time.Second

// NotFound is the one answer for a resource that does not exist and for one the
// caller may not read. A hiding 404 must be indistinguishable from the 404 of a
// missing resource on the same endpoint, body and headers (R-AUTHZ-016):
// Decision.Err returns this error for DenyHidden, and every caller that answers a
// missing resource in the same place builds that answer here as well, so the two
// are the same bytes by construction.
func NotFound() *errs.Error {
	return errs.E(errs.NotFound, errs.CodeNotFound, errs.DetailNotFound)
}

// Unauthenticated is the 401 of R-AUTHZ-016. The challenge is the generic bearer
// one; the protocol endpoints replace it with the challenge of their family
// (R-AUTH-002) by setting Challenge on the returned error.
func Unauthenticated() *errs.Error {
	return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated,
		"This endpoint requires an authenticated caller.", errs.WithChallenge("Bearer"))
}

// Err maps the decision to the error of R-AUTHZ-016's table, nil for Allow:
//
//	DenyStale            503 authz_stale with Retry-After
//	DenyUnauthenticated  401 with the challenge
//	DenyEpochUnknown     412 authz_epoch_unknown
//	DenyHidden           404, byte-identical to a missing resource (NotFound)
//	DenyVisible          403, naming the missing action and the coordinate the
//	                     caller sent; 403 endpoint_read_only for a write on an
//	                     endpoint that exposes rules, populate_not_permitted for
//	                     a refused populate, package_owned_by_other_owner for a
//	                     refused ownership check, name_reserved for one refused
//	                     under a reservation (R-AUTHZ-018 rule 1); 405
//	                     no_deploy_target with Allow for a write the gate let
//	                     through to a virtual repository without a deploy target
//	                     (NoDeployTarget, R-REPO-021)
//
// A 401 and a 403 carry the decision's reason for the request record (errs.WithReason, R-OPS-010); the answer does not hold it. No
// other error has one, so a hidden resource's 404 is that of a missing one here too.
func (d Decision) Err() error {
	err := d.refusal()
	if e, ok := errs.As(err); ok && (e.Status() == http.StatusUnauthorized || e.Status() == http.StatusForbidden) {
		errs.WithReason(d.Reason)(e)
	}
	return err
}

// refusal is Err without the reason: an error of its own for every call.
func (d Decision) refusal() error {
	switch d.Outcome {
	case Allow:
		return nil
	case DenyStale:
		return errs.E(errs.Unavailable, errs.CodeAuthzStale,
			"The authorization state of this replica could not be confirmed; retry.", errs.WithRetryAfter(staleRetryAfter))
	case DenyUnauthenticated:
		return Unauthenticated()
	case DenyEpochUnknown:
		return errs.E(errs.PreconditionFailed, errs.CodeAuthzEpochUnknown,
			"The authorization epoch named in Quader-Authz-Min-Epoch has not been reached by the database.")
	case DenyHidden:
		if d.Reason == ReasonRepositoryDisabled {
			// Only a system subject's decision has this reason, for the repository its token names (system.go): the scanner tells it
			// from a manifest or a layer the repository does not hold.
			return errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The repository is disabled.")
		}
		return NotFound()
	case DenyVisible:
		if d.noTarget {
			// The repository is read-only for every caller, which a caller past the gate may read (repositories-and-proxy.md
			// Q-REPO-549); every format renders it in its client's shape.
			return repository.NoDeployTarget()
		}
		if d.narrowed != nil {
			return errs.E(errs.Forbidden, errs.CodeForbidden, d.narrowedText())
		}
		switch d.Reason {
		case ReasonEndpointReadOnly:
			return errs.E(errs.Forbidden, codeEndpointReadOnly, "This endpoint is read-only.")
		case ReasonPopulate:
			// The caller may read the repository, so 403 reveals nothing (R-AUTHZ-016).
			return errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "The content is not cached, and this request may not fetch it from the upstream.")
		case ReasonOwnership:
			if d.reserved != nil {
				return errs.E(errs.Forbidden, errs.CodeNameReserved, d.reserved.text())
			}
			return errs.E(errs.Forbidden, errs.CodePackageOwnedByOtherOwner, d.ownedText())
		}
		return errs.E(errs.Forbidden, errs.CodeForbidden, d.forbiddenText())
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "The operation is not permitted.")
}

func (d Decision) forbiddenText() string {
	switch {
	case d.Missing != "" && d.Target != "":
		return fmt.Sprintf("The action %s is not permitted on %s.", d.Missing, d.Target)
	case d.Missing != "":
		return fmt.Sprintf("The action %s is not permitted.", d.Missing)
	}
	return "The operation is not permitted."
}

// narrowedText is the 403 of a decision that the loss of a renewed subject alone refused (Q-AUTH-612): the action refused, then what
// the principal lost since its request began. The groups named are the principal's own former ones.
func (d Decision) narrowedText() string {
	who := d.who
	if who == "" {
		who = "the principal"
	}
	var lost []string
	if n := len(d.narrowed.Left); n > 0 {
		names := make([]string, n)
		for i, g := range d.narrowed.Left {
			names[i] = g.Name
		}
		of := "the group " + names[0]
		if n > 1 {
			of = "the groups " + strings.Join(names[:n-1], ", ") + " and " + names[n-1]
		}
		lost = append(lost, "is no longer a member of "+of)
	}
	if d.narrowed.External {
		lost = append(lost, "is now an external user")
	}
	return fmt.Sprintf("%s Since the request began, %s %s; nothing of the write was stored.", d.forbiddenText(), who, strings.Join(lost, " and "))
}

// ownedText names the coordinate the caller sent and never an owner: who owns a
// name is for those who may read the owners (R-AUTHZ-019).
func (d Decision) ownedText() string {
	if d.spelling != "" {
		return fmt.Sprintf("%s is another spelling of a name that is owned by another owner; an owner or a holder of manage can add you.", d.Target)
	}
	if d.Target != "" {
		return fmt.Sprintf("%s is owned by another owner; an owner or a holder of manage can add you.", d.Target)
	}
	return "The package is owned by another owner; an owner or a holder of manage can add you."
}

// Status returns the HTTP status of the decision, 200 for Allow.
func (d Decision) Status() int {
	switch d.Outcome {
	case Allow:
		return 200
	case DenyUnauthenticated:
		return 401
	case DenyHidden:
		return 404
	case DenyVisible:
		if d.noTarget {
			return 405
		}
		return 403
	case DenyStale:
		return 503
	case DenyEpochUnknown:
		return 412
	}
	return 403
}

// Allowed reports whether the decision admits the request.
func (d Decision) Allowed() bool { return d.Outcome == Allow }

// ParseMinEpoch reads the Quader-Authz-Min-Epoch header (R-AUTHZ-032): absent is
// 0, a decimal integer between 1 and 2^63-1 is that integer, anything else is
// 400 invalid_header. The caller reads the header only for a request that
// authenticated; an anonymous request ignores it.
func ParseMinEpoch(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, invalidMinEpoch()
		}
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 {
		return 0, invalidMinEpoch()
	}
	return n, nil
}

func invalidMinEpoch() error {
	return errs.E(errs.Invalid, errs.CodeInvalidHeader,
		"Quader-Authz-Min-Epoch must be a decimal integer between 1 and 9223372036854775807.")
}

// HeaderMinEpoch is the request header that names the epoch a request needs
// (R-AUTHZ-032); HeaderEpoch is the response header that carries the epoch a
// write produced.
const (
	HeaderMinEpoch = "Quader-Authz-Min-Epoch"
	HeaderEpoch    = "Quader-Authz-Epoch"
)
