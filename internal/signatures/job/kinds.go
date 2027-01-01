package job

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures/store"
)

// The job kinds of signatures on artifacts (R-SIG-011, R-SIG-012) beside the task store.KindTrustRoot (R-SIG-017).
const (
	// KindVerify reads and checks the due signatures, after discovery, the orphan removal and the daily retry of failed (R-SIG-011).
	KindVerify = "signature-verify"
	// KindTrust recomputes the trust rows computed under an older anchor epoch, or missing (R-SIG-012); with arguments (TrustReach) the
	// rows of one project.
	KindTrust = "signature-trust"
	// The dedup keys: the kinds' names.
	DedupVerify = KindVerify
	DedupTrust  = KindTrust
)

// The two kinds, declared (Q-ARCH-1392): the application registers each with its handler, and store.TrustRootKind with RunTrustRoot; the
// wake-ups write them with jobs.EnqueueTx. Each has three attempts, so a failed run is tried again after about 2 s and 4 s and then waits
// for the next wake-up or the task.
var (
	// VerifyKind is KindVerify: queue signatures, coalesce (the work is read from the table, and a wake-up while a run works is kept
	// for the next run).
	VerifyKind = jobs.DeclareKind(KindVerify, jobs.KindSpec{Queue: store.QueueSignatures, DedupMode: jobs.Coalesce, MaxAttempts: 3})
	// TrustKind is KindTrust: queue signatures, coalesce.
	TrustKind = jobs.DeclareKind(KindTrust, jobs.KindSpec{Queue: store.QueueSignatures, DedupMode: jobs.Coalesce, MaxAttempts: 3})
)

// WakeVerify enqueues KindVerify in tx: store.Options.Wake and the job's own continuation (Options.Enqueue).
func WakeVerify(ctx context.Context, tx meta.Tx) error {
	_, err := jobs.EnqueueTx(ctx, tx, VerifyKind, jobs.EnqueueSpec{DedupKey: DedupVerify})
	if err != nil {
		return fmt.Errorf("wake %s: %w", KindVerify, err)
	}
	return nil
}

// WakeTrust enqueues KindTrust in tx: store.Options.WakeTrust and the job's own continuation (Options.EnqueueTrust).
func WakeTrust(ctx context.Context, tx meta.Tx) error {
	_, err := jobs.EnqueueTx(ctx, tx, TrustKind, jobs.EnqueueSpec{DedupKey: DedupTrust})
	if err != nil {
		return fmt.Errorf("wake %s: %w", KindTrust, err)
	}
	return nil
}

// TrustReach are the arguments of a run of KindTrust for one project that starts to reach further signatures (R-SIG-012): Project is its
// uuid, and Refuted has the run ask again about the signatures a named key refuted too, as a repository moved into the project needs it.
// A run without arguments is the recomputation of every row.
type TrustReach struct {
	Project string `json:"project,omitempty"`
	Refuted bool   `json:"refuted,omitempty"`
}

// WakeTrustReach enqueues a run of KindTrust for a project in tx: store.Options.WakeTrustReach, the move of a repository
// (project.Options.OnRepositoryMoved) and the job's own continuation (Options.EnqueueTrustReach).
func WakeTrustReach(ctx context.Context, tx meta.Tx, project string, refuted bool) error {
	if _, err := jobs.EnqueueTx(ctx, tx, TrustKind, trustReachSpec(TrustReach{Project: project, Refuted: refuted})); err != nil {
		return fmt.Errorf("wake %s for a project: %w", KindTrust, err)
	}
	return nil
}

// trustReachSpec is the enqueue of a run for a project: one waits per project, and it does what any request asked for.
func trustReachSpec(a TrustReach) jobs.EnqueueSpec {
	return jobs.EnqueueSpec{
		DedupKey: DedupTrust + "/" + a.Project, Args: a,
		MergeArgs: func(waiting json.RawMessage) (json.RawMessage, bool) {
			var w TrustReach
			if json.Unmarshal(waiting, &w) == nil && (w.Refuted || !a.Refuted) {
				return waiting, false
			}
			merged, err := json.Marshal(a)
			return merged, err == nil
		},
	}
}
