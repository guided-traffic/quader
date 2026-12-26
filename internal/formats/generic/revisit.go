package generic

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// A stored file follows its upstream (R-GENERIC-021, Q-GENERIC-3800). A file that is read is compared with the upstream's once per
// cache.metadataTtlSeconds, by the question of its name (names.go), whose answer states what the upstream has at the path now; where that
// is another file, the fill of the name removes the stored one with what was stated about it, and the read fetches the upstream's.
//
//	GET x, stored ──▶ due? ──no──▶ the stored file, no upstream request
//	                  └─yes──▶ HEAD x ──the same file, or no answer──▶ the stored file
//	                                  └─another file──▶ x and the files beside it go, proxy.upstream_replaced ──▶ GET x as for a miss
//
// The question is asked at the gate of a stored artifact, which every road to one passes: the remote's own route and a virtual
// repository's stored tier.

const (
	// maxNotes bounds the paths a replica remembers as not due.
	maxNotes = 4096
	// maxFreshNote bounds how long a replica trusts that a name is fresh without reading it again, so that an administrator's
	// invalidation (R-REPO-045) takes effect while the period runs.
	maxFreshNote = 5 * time.Minute
	// pacedNote is how long a path is left alone when the remote's pace had no turn for its question.
	pacedNote = time.Minute
)

// noteKey is a path of a repository at one version of its settings, on one host: a change of the settings asks again.
type noteKey struct {
	host          formats.Host
	repo, version int64
	path          string
}

// notes is what a replica remembers of the paths that are not due: until when each is left alone. A read of such a path costs neither a
// statement nor a request. Full, it forgets everything, which costs one read of each stored item. A nil one remembers nothing.
type notes struct {
	mu    sync.Mutex
	until map[noteKey]time.Time
}

func (n *notes) quiet(k noteKey, now time.Time) bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	t, ok := n.until[k]
	if ok && !now.Before(t) {
		delete(n.until, k)
	}
	return ok && now.Before(t)
}

func (n *notes) leave(k noteKey, now, until time.Time) {
	if n == nil || !until.After(now) {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.until == nil || len(n.until) >= maxNotes {
		n.until = make(map[noteKey]time.Time)
	}
	n.until[k] = until
}

// followsChanges reads generic.followChanges, on when the repository's document does not say.
func followsChanges(config json.RawMessage) bool {
	var doc struct {
		Generic struct {
			FollowChanges *bool `json:"followChanges"`
		} `json:"generic"`
	}
	if len(config) == 0 || json.Unmarshal(config, &doc) != nil || doc.Generic.FollowChanges == nil {
		return true
	}
	return *doc.Generic.FollowChanges
}

// BeforeArtifact implements [formats.RemoteAdapter]; the host asks BeforeArtifactWith.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	d, _, err := a.BeforeArtifactWith(ctx, h, rq, p, formats.ServeFacts{})
	return d, err
}

// BeforeArtifactWith implements [formats.FactsGate]: it compares a stored file that is due with the upstream's and says so in the facts,
// so that the host reads the stored file again. It refuses nothing and announces no digest: whatever the question comes to, the read goes
// on, with the file the remote holds or with the upstream's.
func (a remoteAdapter) BeforeArtifactWith(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.Digests, formats.ServeFacts, error) {
	if a.revisit(ctx, h, rq, p) {
		have.Refreshed = true
	}
	return formats.Digests{}, have, nil
}

// revisit asks the upstream what it has at p when the remote holds a file there that is due, and reports whether it was answered.
func (a remoteAdapter) revisit(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) bool {
	remote, ok := rq.Repo.Remote()
	if !ok || !followsChanges(rq.Repo.Config) {
		return false
	}
	now := time.Now()
	k := noteKey{host: h, repo: rq.Repo.NumericID(), version: rq.Repo.Version, path: p.Path}
	if a.notes.quiet(k, now) {
		return false
	}
	it, stored, err := h.Remote().Cached(ctx, rq, p)
	if err != nil || !stored || undelivered(rq, Format{}, it) {
		return false
	}
	if due := it.Modified.Add(seconds(remote.Cache.MetadataTTLSeconds)); due.After(now) {
		a.notes.leave(k, now, due)
		return false
	}
	if !h.Remote().MayAsk(ctx, rq, p) {
		return false
	}
	asking, cancel := context.WithTimeout(ctx, seconds(remote.Cache.MetadataRefreshTimeoutSeconds))
	defer cancel()
	doc, err := h.Remote().Metadata(asking, rq, p, nameVariant)
	if ctx.Err() == nil {
		a.notes.leave(k, now, nextQuestion(now, doc, err, seconds(remote.Cache.NotFoundTTLSeconds)))
	}
	return err == nil
}

func seconds(n int) time.Duration { return time.Duration(n) * time.Second }

// nextQuestion is when a path whose question ended with doc or err is due again: when the name expires, read again after maxFreshNote at
// the latest; after the period of a missing file where the upstream gave no answer or has no such file; soon where only this request had
// no turn.
func nextQuestion(now time.Time, doc *formats.RemoteDocument, err error, notFound time.Duration) time.Time {
	if err != nil {
		switch e, ok := errs.As(err); {
		case ok && e.Kind == errs.RateLimited:
			return now // the caller's own budget: another caller may ask
		case ok && e.Code == errs.CodeUpstreamPaced:
			return now.Add(pacedNote)
		}
		return now.Add(notFound)
	}
	switch s := doc.Status; {
	case s.Detail == "stale-budget":
		return now
	case s.Detail == "stale-pace":
		return now.Add(pacedNote)
	case s.Negative || s.Stale || doc.Stale || !doc.GoneAt.IsZero():
		return now.Add(notFound)
	}
	if latest := now.Add(maxFreshNote); doc.ExpiresAt.After(latest) {
		return latest
	}
	return doc.ExpiresAt
}

// replaced reports whether the upstream's answer n to the question of the held file's path states another file than the held one. The
// digest decides where it is stated, then the length, then the time of the last change, then the entity tag; an answer that states
// nothing the held file has too tells nothing, and the file stays.
func replaced(n name, held formats.HeldFile) bool {
	if n.Target != held.Path {
		return true
	}
	if sum, ok := sha256Member(n.Digest); ok {
		return !slices.Equal(sum, held.SHA256[:])
	}
	if n.Size > 0 && n.Size != held.Size {
		return true
	}
	if !n.LastModified.IsZero() && !held.LastModified.IsZero() {
		return !n.LastModified.Truncate(time.Second).Equal(held.LastModified.Truncate(time.Second))
	}
	if n.ETag != "" && held.ETag != "" && n.LastModified.IsZero() && held.LastModified.IsZero() {
		return strings.TrimPrefix(n.ETag, "W/") != strings.TrimPrefix(held.ETag, "W/")
	}
	return false
}

// statedAbout are p and the files stated about it: its checksum files and its signature files; for a path that is itself one of those,
// the file it is about with that file's own as well. One level: what is stated about a signature of a checksum file names no more.
func statedAbout(p string) []string {
	out := beside(p)
	if file, _, ok := sidecar.Split(p); ok {
		out = append(out, beside(file)...)
	} else if file, _, ok := SignedFile(p); ok {
		out = append(out, beside(file)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func beside(p string) []string {
	out := []string{p}
	for _, a := range sidecar.Algorithms {
		out = append(out, p+a.Suffix())
	}
	for _, s := range signatureSuffixes() {
		out = append(out, p+s)
	}
	return out
}

// takeReplacement is the fill of a name: where the answer states another file than the one the remote holds at the path, the held file
// goes with the files stated about it, and the event says so. A file stored after the question was sent is not compared.
func takeReplacement(ctx context.Context, f formats.FillEvent, n name) error {
	if f.Held == nil {
		return nil
	}
	about := statedAbout(f.Path.Path)
	held, err := f.Held(ctx, about...)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(held, func(h formats.HeldFile) bool { return h.Path == f.Path.Path })
	if at < 0 || held[at].StoredAt.After(f.FetchedAt) || !replaced(n, held[at]) {
		return nil
	}
	if f.DropFiles == nil || f.RecordReplaced == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "The replica cannot remove a stored file the upstream replaced; the fill is refused.")
	}
	// Only what is held as a file is removed: the removal of a path takes everything below it, and a folder may bear a checksum file's name.
	drop := make([]string, len(held))
	for i, h := range held {
		drop[i] = h.Path
	}
	if err := f.DropFiles(ctx, drop...); err != nil {
		return err
	}
	r := formats.ReplacedFile{Held: held[at], Size: n.Size, ETag: n.ETag, LastModified: n.LastModified}
	if n.Target != f.Path.Path {
		r.Target = n.Target
	}
	r.SHA256, _ = sha256Member(n.Digest)
	return f.RecordReplaced(ctx, r)
}
