package vuln

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// DataState is the state of one ecosystem's advisory data; the type lives in the leaf so that the format contract can
// hand it to a format without importing this package.
type DataState = advisory.DataState

// States answers the state of an ecosystem's advisory data from the replica's cache vuln_source_state (change area
// vuln_data, SafetyTTL 60 s, R-VULN-027): no query per call, so the download path, the audits and the Host may ask on
// every request. An ecosystem it does not know is the zero DataState (not complete). Work package A implements it
// (sync/states.go).
type States interface {
	State(ecosystem string) DataState
}

// CommittedVersion is what the commit hook tells the evaluation of a stored version (R-VULN-011): the repository, the
// item the commit wrote and the trigger. The item's items.version_id, which the format's OnCommit has set before this
// runs, names the version; an item without one (a file that belongs to no version) is no evaluation.
type CommittedVersion struct {
	RepoID int64
	// Repo is the repository's name; the evaluation reads the repository's snapshot with it, which costs no query.
	Repo   qname.Repo
	Format string
	ItemID int64
	// Trigger is TriggerPublish for an upload and TriggerFill for the fill of a remote cache.
	Trigger Trigger
	// Copied says that a copy brought the item. A file a remote fetched can join a version of the repository's own that way, whose lead
	// item no copy commits: the version is then evaluated by the joining file (R-VULN-010).
	Copied bool
}

// Miss is a remote miss that is about to be fetched (R-VULN-015 "Remote miss"): the version a path maps to
// (formats.PathInfo) in a repository, before anything is fetched.
type Miss struct {
	// Repo is the repository the miss is in; the evaluation reads its snapshot (class, upstream, claims, member).
	Repo   qname.Repo
	Format string
	// Name and Version are normalized by the format.
	Name, Version string
	// Path is the path of the repository the request asks for, "" for a question about a version alone (the upstream catalogue's). Where
	// the upstream's index names the file, the path finds the entry the fill will store it by.
	Path string
}

// Evaluator is the evaluation of stored versions that the commit path and the remote engine call. Work package B
// implements it (evaluate/). A nil Evaluator is a replica that has not wired the scanning: the hooks skip it.
type Evaluator interface {
	// OnVersionCommitted evaluates the version of a committed item in the commit's transaction, after the format's
	// OnCommit linked the item to its version (R-VULN-011): one indexed query, findings inserted in the same
	// transaction. An error rolls the commit back.
	OnVersionCommitted(ctx context.Context, tx meta.Tx, ev CommittedVersion) error
	// VersionsRemoving is called in a removing transaction before the format's hook, with the versions of the removed files
	// (package_versions.id). after is called once that hook has run: it resolves the findings of those versions that are not stored any
	// more, with reason version_removed (R-VULN-011); nil where no finding is open.
	VersionsRemoving(ctx context.Context, tx meta.Tx, versionIDs []int64) (after func(context.Context) error, err error)
	// EvaluateMiss returns the block the miss would carry once fetched, without storing anything: a finding of the
	// version in the repository that resolved with version_removed while blocked counts as blocked (R-VULN-015). The
	// zero Block is no block; Block.Provisional and Block.Assumed say that the stored file may be judged otherwise.
	EvaluateMiss(ctx context.Context, m Miss) (Block, error)
}

// Advisories reads advisory data for the client audits (R-VULN-017, R-VULN-018). Work package D implements it over
// vuln/store; the format contract's VulnerabilityData hands it to the formats.
type Advisories interface {
	// ForNames returns the non-withdrawn advisories of an ecosystem that name any of the names, keyed by name, in one
	// query. The names are normalized by the format's adapter; advisories carry their affected entries.
	ForNames(ctx context.Context, ecosystem string, names []string) (map[string][]advisory.Advisory, error)
	// All returns every non-withdrawn advisory of an ecosystem (the NuGet page).
	All(ctx context.Context, ecosystem string) ([]advisory.Advisory, error)
	// LastWithdrawn returns, keyed by name, in one query, the last of these times of each of the names: a record that names it was withdrawn
	// (the later of its withdrawal and its modification), stopped naming it or arrived with a modified not later than such a time, and the
	// ecosystem was read anew. A name without any has no key.
	LastWithdrawn(ctx context.Context, ecosystem string, names []string) (map[string]time.Time, error)
}

// InternalNames is the rule of the internal names of a client audit (R-VULN-010); evaluate.AuditRule implements it. The names and the
// reach come from the replica's claim index and snapshot without a query, the copies of an upstream's versions from one statement. It needs
// no advisory data: it is wired while the scanning is off too, where a NuGet repository passes its upstream's vulnerability pages through
// (R-NUGET-023).
type InternalNames interface {
	// InternalNames reports which of the names are internal for a client audit through the repository (R-VULN-010): covered
	// by a namespace claim of a local repository the audit reaches (the repository itself when local, a local member of a
	// virtual one) that does not set matchPublicAdvisories always. The audit withholds them.
	InternalNames(ctx context.Context, format string, repo qname.Repo, names []string) (map[string]bool, error)
	// ReachKey is the text of the holders an audit through the repository honours: two repositories with the same key
	// withhold the same names, so it keys a cached audit answer (the NuGet page, R-VULN-018).
	ReachKey(ctx context.Context, format string, repo qname.Repo) (string, error)
	// HeldCopies returns, of names internal for an audit through the repository, the versions that a local repository serving the name
	// through it holds by a copy out of a remote (R-VULN-010), and beside each what the other serving ones hold under that version. The
	// entries of one name and version follow each other in the order the audited repository serves them: the first one its caller reads
	// is what the caller is served. One statement, none for no names.
	HeldCopies(ctx context.Context, format string, repo qname.Repo, names []string) ([]HeldCopy, error)
}

// HeldCopy is a version of a package as one local repository holds it: Fetched is false for a version that holds only files of the
// repository's own.
type HeldCopy struct {
	Repo          qname.Repo
	Name, Version string
	Fetched       bool
}
