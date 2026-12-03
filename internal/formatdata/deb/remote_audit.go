package deb

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// systemDebRemote is the actor of the event a job of the remote class meets; the event a request meets names the request's caller.
var systemDebRemote = audit.Actor{Kind: "system", Name: "deb-remote"}

// claimEvery is the least time between two claims of one repository and release directory a replica asks the database for. The
// claim decides the once an hour; this bounds what a broken upstream costs the database while every client's request meets it, at
// the price of an event written up to a minute after the hour (Q-DEB-146).
const claimEvery = time.Minute

// signatureClaims remembers when this replica last asked for the claim of each repository and directory.
type signatureClaims struct {
	mu   sync.Mutex
	last map[string]time.Time
}

// due reports whether the claim of key may be asked for at now, and if so remembers now.
func (c *signatureClaims) due(key string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t, ok := c.last[key]; ok && now.Sub(t) < claimEvery {
		return false
	}
	if c.last == nil {
		c.last = map[string]time.Time{}
	}
	// An entry older than the period is of no use; the map is bounded by the directories that failed within a minute.
	for k, t := range c.last {
		if now.Sub(t) >= claimEvery {
			delete(c.last, k)
		}
	}
	c.last[key] = now
	return true
}

// BindSignatureCounter keeps the counter of quader_deb_upstream_signature_failures_total of the replica the port is bound to (the
// format's Bind). A port nobody bound counts nothing.
func (s remoteStore) BindSignatureCounter(count func(repo, reason string)) {
	s.sigCount.Store(&count)
}

// SignatureFailed counts a release document of a remote that failed the verification against deb.upstreamKeys (R-DEB-020), and writes
// the security audit event deb.upstream_signature_invalid when the claim of deb_remote_signature_events grants it: at most once an hour
// for the repository and the release directory, whichever replica or job met the failure (Q-DEB-146). reason is one of the labels of
// openpgp.Reason. It reports whether it wrote the event. A replica asks for the claim at most once a minute per directory; a claim the
// database refuses writes no event. The counter counts every call.
func (s remoteStore) SignatureFailed(ctx context.Context, repoID int64, project, repoKey, dir, reason string) bool {
	name := qname.Repo{Project: project, Key: repoKey}.String()
	if c := s.sigCount.Load(); c != nil {
		(*c)(name, reason)
	}
	if !s.sigClaims.due(strconv.FormatInt(repoID, 10)+"|"+dir, time.Now()) {
		return false
	}
	var claimed int64
	if err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		claimed, err = qs.DebRemoteClaimSignatureEvent(ctx, q.DebRemoteClaimSignatureEventParams{RepoID: repoID, Dir: dir})
		return err
	}); err != nil {
		if s.o.Log != nil {
			s.o.Log.WarnContext(ctx, "the security event of a failed release verification was not written", "repository", name, "dir", dir,
				"reason", reason, "error", err)
		}
		return false
	}
	if claimed != 1 {
		return false
	}
	raw, err := json.Marshal(map[string]string{"dir": dir, "reason": reason})
	if err != nil {
		return false
	}
	ev := audit.Event{
		Type: audit.EventDebUpstreamSignatureError, Actor: systemDebRemote, Outcome: audit.Failure,
		Subject: audit.Subject{Kind: "repository", ID: strconv.FormatInt(repoID, 10), Name: name}, Repository: name, Project: project, Details: raw,
	}
	if s.o.Actor != nil {
		if a := s.o.Actor(ctx); a.Kind != "" {
			ev.Actor = a
		}
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	s.o.Recorder.Record(ctx, ev)
	return true
}
