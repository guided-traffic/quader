package postgres

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// LockWait names what a statement that only takes a lock of Quader's own order waits for: a row by its key, or an advisory lock. A wait
// that runs out, on a request or in a job, is answered in these words and is no fault of the database (architecture.md R-ARCH-019,
// Q-ARCH-48850). A statement that also works keeps database_timeout, which then says that it was slow.
type LockWait struct {
	code, clause, waitedFor string
}

// The names of the rows a change waits for, as the member waitedFor of change_in_progress shows them. A configuration lock has its
// registered name there, any other advisory lock its category's (internal/cluster).
const (
	WaitedForProject       = "project"
	WaitedForEndpointRules = "endpoint_rules"
	WaitedForOCISettings   = "oci_settings"
	WaitedForAccount       = "account"
	WaitedForBastion       = "bastion"

	// A setting, a rule, a key or a registration, each named by its kind and never by its key (Q-ARCH-219790).
	WaitedForAgentSettings        = "agent_settings"
	WaitedForAvatar               = "avatar"
	WaitedForCIDelegation         = "ci_delegation"
	WaitedForCIIssuer             = "ci_issuer"
	WaitedForCIIssuerKeys         = "ci_issuer_keys"
	WaitedForCIMapping            = "ci_mapping"
	WaitedForCleanupRule          = "cleanup_rule"
	WaitedForCleanupRuns          = "cleanup_runs"
	WaitedForClientCertificate    = "client_certificate"
	WaitedForDeliveryRequest      = "delivery_request"
	WaitedForDeliveryRule         = "delivery_rule"
	WaitedForDownloadLinkSettings = "download_link_settings"
	WaitedForDownloadSync         = "download_sync"
	WaitedForOfflineSwitch        = "offline_switch"
	WaitedForOutboundProxy        = "outbound_proxy"
	WaitedForPolicy               = "policy"
	WaitedForPropertySet          = "property_set"
	WaitedForRegistryPresets      = "registry_presets"
	WaitedForRepositoryKeys       = "repository_keys"
	WaitedForSignatureSettings    = "signature_settings"
	WaitedForSigningIdentities    = "signing_identities"
	WaitedForStorageSettings      = "storage_settings"
	WaitedForTrustAnchor          = "trust_anchor"
	WaitedForVisibilityDefault    = "visibility_default"
	WaitedForVulnFinding          = "vuln_finding"
)

// RepositoryWait is the wait for a repository's own row, or for the repository locks of what is served together with it: 503
// repository_busy. clause is a main clause that says what is going on ("The repository web/npm-local is being written to"); it is the
// beginning of the answer's sentence, so it names nothing the caller may not read.
func RepositoryWait(clause string) LockWait {
	return LockWait{code: errs.CodeRepositoryBusy, clause: clause}
}

// ChangeWait is the wait for any other change: 503 change_in_progress with the member waitedFor. clause is as in [RepositoryWait].
func ChangeWait(waitedFor, clause string) LockWait {
	return LockWait{code: errs.CodeChangeInProgress, clause: clause, waitedFor: waitedFor}
}

// ProjectWait is the wait for the row of the project key, which a change of the project or its deletion holds.
func ProjectWait(key string) LockWait {
	return ChangeWait(WaitedForProject, "The project "+key+" is being changed or deleted")
}

// AccountWait is the wait for the row of a user, a service account or a group, which another change of it holds. It names none: the
// caller addressed it, and the answer is the same for every account.
func AccountWait() LockWait {
	return ChangeWait(WaitedForAccount, "The account or group is being changed")
}

// PolicyWait is the wait for the rows of policies, which another change of one of them holds. It names none: a write reaches them before
// it knows whether the caller may read them.
func PolicyWait() LockWait { return ChangeWait(WaitedForPolicy, "A policy is being changed") }

// Take runs lock, which takes the locks w names and does nothing else, and answers a wait that ran out with w's words.
// Every other error is returned as it is. A wait is worded once: an answer of a Take inside lock is returned unchanged.
func (w LockWait) Take(ctx context.Context, lock func() error) error {
	start := time.Now()
	err := lock()
	if !lockWaitRanOut(ctx, err) {
		return err
	}
	return w.busy(err, time.Since(start))
}

// TakeRows is [LockWait.Take] for a statement that returns what it locked: its rows, or the one row of a table that has one.
func TakeRows[T any](ctx context.Context, w LockWait, lock func() (T, error)) (rows T, err error) {
	err = w.Take(ctx, func() error {
		rows, err = lock()
		return err
	})
	return rows, err
}

// lockWaitRanOut reports that the database ended a statement that waited for a lock. PostgreSQL waits for the holders of a row one after
// the other, each a wait of its own for lock_timeout, so the wait ends at the session's lock_timeout (55P03) or, over them all, at the
// statement's bound, a request's or the session's (57014); both are the wait. One that ended itself waited for nothing any more.
func lockWaitRanOut(ctx context.Context, err error) bool {
	return ctx.Err() == nil && IsStatementTimeout(err)
}

// busy is the answer to a wait that ran out after waited. Its cause keeps the database's words for the log without its error, so that
// nothing above reads the wait as a timeout of the database.
func (w LockWait) busy(err error, waited time.Duration) error {
	opts := []errs.Option{errs.WithRetryAfter(time.Second), errs.WithCause(errors.New(err.Error()))}
	if w.waitedFor != "" {
		opts = append(opts, errs.WithExtension("waitedFor", w.waitedFor))
	}
	return errs.E(errs.Unavailable, w.code, w.clause+", and that did not end within "+
		strconv.FormatFloat(waited.Seconds(), 'f', 1, 64)+" s. Nothing was stored; try again in a moment.", opts...)
}
