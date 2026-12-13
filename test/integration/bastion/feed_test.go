//go:build integration

package bastion

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
)

// TestR_BAS_015_R_BAS_026_AFeedResetDropsEveryAnswer: the entry the Bastion's cursor names no longer exists at the
// main installation although its time lies within the audit retention (what a point-in-time restore leaves). The
// feed answers reset, the Bastion drops every answer and the next request of a caller is decided by the main
// installation again.
func TestR_BAS_015_R_BAS_026_AFeedResetDropsEveryAnswer(t *testing.T) {
	w := newWorld(t, worldOptions{})
	w.content()
	b := w.newBastion(t, bastionOptions{}).wait()
	r := b.reps[0]
	path := tarballPath(npmAll, "@acme/sdk", "1.0.0")
	c := callOpts{token: w.full.token, addr: "198.51.100.161"}
	warm(t, b, c, path)
	m := w.front.Mark()
	r.do(t, "GET", path, c)
	if n := w.front.Cost(m); n != 0 {
		t.Fatalf("the warm cache costs %d requests", n)
	}

	// An entry the Bastion consumes, then the audit rows are gone.
	other := w.newReader(npmAll, npmLocal, npmRemote)
	before := sumMetric(r.metrics(t), "quader_bastion_feed_entries_applied_total")
	w.mustAPI("DELETE", "/api/v1/tokens/"+other.id, 204, nil)
	testWait(t, "the Bastion applies the entry", func() bool {
		return sumMetric(r.metrics(t), "quader_bastion_feed_entries_applied_total") > before
	})
	if sumMetric(r.metrics(t), "quader_bastion_feed_resets_total") != 0 {
		t.Fatal("a reset was counted before there was one")
	}
	w.st.Exec(`DELETE FROM audit_event`)
	waitFeedReset(t, w, r, w.front.Mark())

	m = w.front.Mark()
	got := r.do(t, "GET", path, c)
	if got.Status != http.StatusOK {
		t.Fatalf("after the reset: %d", got.Status)
	}
	if n := len(w.front.Kind(m, "check")) + len(w.front.Forwards(m, "/api/")); n == 0 {
		t.Fatal("the answers survived the reset: the main installation was not asked")
	}
	if n := len(w.front.Artifacts(m)); n != 0 {
		t.Fatalf("the reset made the Bastion fetch %d artifacts; the bytes are not answers", n)
	}
	// An answer obtained within the skew margin of the reset is not usable (R-BAS-026: the history starts at the
	// reset); past it the replica settles and the next requests are hits again.
	b.clk.Advance(answers.SkewMargin + time.Second)
	r.do(t, "GET", path, c)
	m = w.front.Mark()
	r.do(t, "GET", path, c)
	if n := w.front.Cost(m); n != 0 {
		t.Fatalf("after the margin the request costs %d requests", n)
	}
}

// TestR_BAS_015_R_BAS_026_ARestoreMakesABastionBeforeItStartAgain: a restore re-applies the narrowings made after its restore
// point with a journal replay, which writes no audit event, so the feed carries none of them. A Bastion whose cursor lies
// before the restore (every event it names is older than restored_at) is answered reset once, drops its answers, and then
// settles on a cursor after the restore instead of being reset on every poll (R-REPO-061).
func TestR_BAS_015_R_BAS_026_ARestoreMakesABastionBeforeItStartAgain(t *testing.T) {
	w := newWorld(t, worldOptions{})
	w.content()
	b := w.newBastion(t, bastionOptions{}).wait()
	r := b.reps[0]
	path := tarballPath(npmAll, "@acme/sdk", "1.0.0")
	c := callOpts{token: w.full.token, addr: "198.51.100.171"}
	warm(t, b, c, path)

	// An event the Bastion's cursor names, then the restore.
	other := w.newReader(npmAll, npmLocal, npmRemote)
	before := sumMetric(r.metrics(t), "quader_bastion_feed_entries_applied_total")
	w.mustAPI("DELETE", "/api/v1/tokens/"+other.id, 204, nil)
	testWait(t, "the Bastion applies the entry", func() bool {
		return sumMetric(r.metrics(t), "quader_bastion_feed_entries_applied_total") > before
	})
	if sumMetric(r.metrics(t), "quader_bastion_feed_resets_total") != 0 {
		t.Fatal("a reset was counted before there was one")
	}
	w.st.Exec(`INSERT INTO system_state (key, value) VALUES ('restored_at', to_jsonb(now()))
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`)
	waitFeedReset(t, w, r, w.front.Mark())

	// It settles: two reads of the feed after the reset, answered and applied, count no further reset (a replica reset on every
	// poll counts one at the first).
	n := sumMetric(r.metrics(t), "quader_bastion_feed_resets_total")
	feedReads(t, w, w.front.Mark(), "two answered reads after the reset", func(reads []rec) bool { return answered(reads) >= 2 })
	if got := sumMetric(r.metrics(t), "quader_bastion_feed_resets_total"); got != n {
		t.Fatalf("the Bastion was reset %v times after the restore, want once", got)
	}
	m := w.front.Mark()
	if got := r.do(t, "GET", path, c); got.Status != http.StatusOK {
		t.Fatalf("after the reset: %d", got.Status)
	}
	if len(w.front.Kind(m, "check"))+len(w.front.Forwards(m, "/api/")) == 0 {
		t.Fatal("the answers survived the restore: the main installation was not asked")
	}
}

// TestR_BAS_015_AFirstPublishIntoAnAutoClaimRepositoryEndsTheCachedAnswersOfItsVirtualRepositories: the auto claim of a first
// publish is journaled as repository.claims_changed and read by the feed as a content entry (Q-BAS-146). A Bastion that has
// the virtual repository's answer cached applies the entry and asks the main installation again, where the claim now decides
// where the name resolves from.
func TestR_BAS_015_AFirstPublishIntoAnAutoClaimRepositoryEndsTheCachedAnswersOfItsVirtualRepositories(t *testing.T) {
	w := newWorld(t, worldOptions{})
	w.content()
	b := w.newBastion(t, bastionOptions{}).wait()
	r := b.reps[0]
	path := tarballPath(npmAll, "@acme/sdk", "1.0.0")
	c := callOpts{token: w.full.token, addr: "198.51.100.181"}
	warm(t, b, c, path)
	m := w.front.Mark()
	r.do(t, "GET", path, c)
	if n := w.front.Cost(m); n != 0 {
		t.Fatalf("the warm cache costs %d requests", n)
	}

	before := sumMetric(r.metrics(t), "quader_bastion_feed_entries_applied_total")
	w.publishNPMKeepingEvents("fresh-lib", "1.0.0") // the auto claim of a first publish, with its event
	testWait(t, "the Bastion applies the content entry", func() bool {
		return sumMetric(r.metrics(t), "quader_bastion_feed_entries_applied_total") > before
	})
	m = w.front.Mark()
	if got := r.do(t, "GET", path, c); got.Status != http.StatusOK {
		t.Fatalf("after the entry: %d", got.Status)
	}
	if n := len(w.front.Kind(m, "check")) + len(w.front.Forwards(m, "/api/")); n == 0 {
		t.Fatal("the cached answer survived the claim: the main installation was not asked")
	}
}

// The bounds of feedReads: the replica reads the feed every second (bastion.feed.poll_interval) and gives a read up at
// bastion.main.unreachable_after (10 s), so a gap of feedReadStall between two reads is a replica that stopped polling;
// feedReadsMax reads the main installation failed end the wait.
const (
	feedReadStall = 30 * time.Second
	feedReadsMax  = 30
)

// feedReads follows the replica's polls instead of a clock: it waits until done holds for the reads of the feed the front
// recorded after mark and returns them. It fails when no read came for feedReadStall, or after feedReadsMax reads. The world
// runs one Bastion of one replica here, so every read is that replica's.
func feedReads(t *testing.T, w *world, mark int, what string, done func([]rec) bool) []rec {
	t.Helper()
	seen, since := 0, time.Now()
	for {
		reads := w.front.Kind(mark, "feed")
		if done(reads) {
			return reads
		}
		if len(reads) != seen {
			seen, since = len(reads), time.Now()
		}
		switch {
		case len(reads) > feedReadsMax:
			t.Fatalf("%s: not after %d reads of the feed (%s)", what, len(reads), statuses(reads))
		case time.Since(since) > feedReadStall:
			t.Fatalf("%s: no read of the feed for %s after %d reads (%s)", what, feedReadStall, len(reads), statuses(reads))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// waitFeedReset waits until the replica counted the feed's reset (R-BAS-026), following its polls: mark is the front's
// position once the change that makes the reset was committed. The replica reads one page at a time, so every read after the
// first one past the mark began after that commit; once such a read was answered 200 and the replica sent the next, it had
// applied the answer, and the reset was counted then or will not be: the wait fails at once. A read the main installation
// failed is followed by the next.
func waitFeedReset(t *testing.T, w *world, r *replica, mark int) {
	t.Helper()
	feedReads(t, w, mark, "the reset", func(reads []rec) bool {
		// The counter is read after the reads: a reset applied before a listed read went out is counted by then.
		if sumMetric(r.metrics(t), "quader_bastion_feed_resets_total") >= 1 {
			return true
		}
		if len(reads) > 1 && answered(reads[1:]) > 0 {
			t.Fatalf("a read of the feed that began after the change was answered 200 and applied without a reset (%s)", statuses(reads))
		}
		return false
	})
}

// answered counts the reads that were answered 200 and whose answer the replica applied: a read after them went out.
func answered(reads []rec) int {
	n := 0
	for i := 0; i+1 < len(reads); i++ {
		if reads[i].Status == http.StatusOK {
			n++
		}
	}
	return n
}

// statuses lists the answers of the reads for a failure message.
func statuses(reads []rec) string {
	s := make([]string, len(reads))
	for i, rc := range reads {
		s[i] = fmt.Sprintf("%d at %s", rc.Status, rc.At.Format("15:04:05.000"))
	}
	return strings.Join(s, ", ")
}
