package testenv

import (
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// SignatureDiagnosis is what a test that waits for the verdict of a stored file's signatures prints when its wait ends without it:
// the signatures whose subject is the file's blob, each with its verdict, whether and when it is due, and its trust row of the
// installation; and the jobs of the queue signatures (signature-verify, signature-trust, signature-trust-root) with their dedup
// mode, the task that scheduled them, and when they were queued, started and ended, on the database's clock. It tells a verdict that
// was never asked for (no run after the upload's commit) from one that was deferred (not_before ahead) or decided otherwise.
func (s *Stack) SignatureDiagnosis(repo, path string) string {
	var b strings.Builder
	b.WriteString("signatures of the subject (id state reason due attempts not_before received checked trust):\n")
	err := s.TryQuery(`SELECT s.id, s.state, COALESCE(s.reason, '-'), s.due, s.attempts,
			to_char(s.not_before, 'HH24:MI:SS.MS'), to_char(s.received_at, 'HH24:MI:SS.MS'),
			COALESCE(to_char(s.checked_at, 'HH24:MI:SS.MS'), '-'),
			COALESCE((SELECT t.state || ' at epoch ' || t.anchor_epoch FROM signature_trust t WHERE t.signature_id = s.id AND t.project_id IS NULL), '-')
		FROM signatures s
		WHERE s.subject_sha256 IN (SELECT i.blob_sha256 FROM items i JOIN repositories r ON r.id = i.repo_id
		                            WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL)
		ORDER BY s.id`, func(r pgx.Rows) error {
		var (
			id                                      int64
			state, reason, notBefore, recv, checked string
			trust                                   string
			due                                     bool
			attempts                                int
		)
		if err := r.Scan(&id, &state, &reason, &due, &attempts, &notBefore, &recv, &checked, &trust); err != nil {
			return err
		}
		fmt.Fprintf(&b, "  %d %s %s due=%t attempts=%d not_before=%s received=%s checked=%s trust=%s\n", id, state, reason, due, attempts,
			notBefore, recv, checked, trust)
		return nil
	}, repo, path)
	if err != nil {
		fmt.Fprintf(&b, "  (the read failed: %v)\n", err)
	}
	b.WriteString("jobs of the queue signatures (kind mode task state created started finished result error):\n")
	err = s.TryQuery(`SELECT j.kind, COALESCE(j.dedup_mode, '-'), COALESCE(j.task, '-'), j.state::text,
			to_char(j.created_at, 'HH24:MI:SS.MS'), COALESCE(to_char(j.started_at, 'HH24:MI:SS.MS'), '-'),
			COALESCE(to_char(j.finished_at, 'HH24:MI:SS.MS'), '-'), COALESCE(j.result::text, '-'), COALESCE(j.error::text, '-')
		FROM job j WHERE j.kind IN ('signature-verify', 'signature-trust', 'signature-trust-root')
		ORDER BY j.created_at, j.id`, func(r pgx.Rows) error {
		var kind, mode, task, state, created, started, finished, result, jobErr string
		if err := r.Scan(&kind, &mode, &task, &state, &created, &started, &finished, &result, &jobErr); err != nil {
			return err
		}
		fmt.Fprintf(&b, "  %s %s task=%s %s created=%s started=%s finished=%s result=%s error=%s\n", kind, mode, task, state, created,
			started, finished, result, jobErr)
		return nil
	})
	if err != nil {
		fmt.Fprintf(&b, "  (the read failed: %v)\n", err)
	}
	b.WriteString("now: " + s.dbNow())
	return b.String()
}

// dbNow is the database's clock, as the diagnoses print it.
func (s *Stack) dbNow() string {
	now, err := s.TryText(`SELECT to_char(clock_timestamp(), 'HH24:MI:SS.MS')`)
	if err != nil {
		return "(unknown: " + err.Error() + ")"
	}
	return now
}
