package formathost

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// nameServersRetry is how long a caller is told to wait when the scope of a remote member did not settle within nameServersWait: the
// format enqueued the fetch and the parse through the background path, and a retry decides once they ended (R-DEB-023, Q-DEB-41).
const nameServersRetry = 10 * time.Second

// nameServersWait bounds how long the check waits for the fill a format's NameServer queued when it found the scope unread (R-REPO-048,
// Q-REPO-270): the first publish waits for one fill of the remote's index, as a format with a package document waits for its one probe,
// instead of answering shadow_check_unavailable, on which a first helm cm-push failed. A fill that has not ended by then (an
// upstream that hangs, no replica claiming the job) answers as before.
const nameServersWait = 10 * time.Second

// nameServersPoll is the first pause between two questions while the check waits; each pause doubles up to nameServersPollMax, so a fill
// of a small index is seen within a few hundredths of a second and a long one costs a question a second.
const (
	nameServersPoll    = 50 * time.Millisecond
	nameServersPollMax = time.Second
)

// nameServers is the virtual engine's NameServers (Q-REPO-270): it asks the format's NameServer of the remote member for the name in
// the scope of the virtual repository of the pair. A format without one (every format whose upstream has a document per package) is
// asked by the engine's probe and never reaches this.
type nameServers struct {
	h formats.Host
	// of is the NameServer of a format, nil for one without; the registry's in the product.
	of func(formats.ID) formats.NameServer
	// indexes is the NameIndexer of a format, nil for one without; the registry's in the product.
	indexes func(formats.ID) formats.NameIndexer
	// remotes asks a remote member's upstream and has the member store an index (ADR-940); nil leaves an unread directory undetermined.
	remotes virtual.Remotes
	// wait bounds a publish's wait for an unread scope's fill (nameServersWait in the product).
	wait time.Duration
	// globalOffline says that no remote repository may contact its upstream now (R-REPO-031, the remote engine's GlobalOffline); nil
	// is never.
	globalOffline func() bool
}

// bindingHost is the Host a NameServer is handed when the shadowing check runs: the data ports of the formats, the reading cache and nothing else. The
// check runs inside the virtual engine, which is built before the format host (the host's Resolver is the engine); a NameServer reads
// the rows of its format's data port through FormatData, keeps what it parsed through Readings, and every other method of the contract is absent here and panics if called.
type bindingHost struct {
	formats.Host
	b *Bindings
}

func (h bindingHost) FormatData(id formats.ID) any { return h.b.Get(id) }

func (h bindingHost) Readings() formats.ReadingCache { return h.b.Readings() }

// NewNameServers returns the virtual engine's name servers over the data ports of the formats. globalOffline is the remote engine's
// global offline mode (R-REPO-031), which the question passes on as NameQuery.Offline with a remote's own offline mode. remotes asks the
// upstream of a member for the indexes beside a published path (formats.NameIndexer).
func NewNameServers(b *Bindings, remotes virtual.Remotes, globalOffline func() bool) virtual.NameServers {
	return nameServers{
		h: bindingHost{b: b}, of: registeredNameServer, indexes: registeredNameIndexer, remotes: remotes, wait: nameServersWait,
		globalOffline: globalOffline,
	}
}

func registeredNameIndexer(id formats.ID) formats.NameIndexer {
	return formats.RemoteCapabilities(id).NameIndexes
}

func registeredNameServer(id formats.ID) formats.NameServer {
	return formats.RemoteCapabilities(id).Names
}

// ServesName implements [virtual.NameServers]. A scope the remote has not read yet is asked again until the fill the format queued has
// settled it, until end, or for nameServersWait where end is the zero time (R-REPO-048, Q-REPO-270). A remote whose format has no
// NameServer, whose answer fails, or whose scope is still unread then is undetermined: a publisher without manage gets 503
// shadow_check_unavailable, and a configuration change confirms the name unchecked (Q-REPO-45760). The
// question says whether the remote is offline (step 3, Q-ARCH-1470): it serves only what it stores, and no fill would ever settle its
// scope. Of a format whose indexes stand beside the packages the upstream is asked here instead, once, within the same end (askUpstream).
func (n nameServers) ServesName(ctx context.Context, c virtual.Caller, x virtual.Exposure, name string, end time.Time) (virtual.ProbeResult, error) {
	ns := n.of(formats.ID(x.Remote.Format))
	if ns == nil {
		return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
	}
	q := formats.NameQuery{
		Remote: repoRef(x.Remote), Via: repoRef(x.Virtual), ViaSettings: memberOf(x.Virtual.Config, x.Virtual.Format), Name: name,
		Offline: n.offline(x.Remote), Path: c.Publish,
	}
	if end.IsZero() {
		end = time.Now().Add(n.wait)
	}
	beside := n.beside(x, c.Publish)
	pause := nameServersPoll
	for {
		served, known, err := ns.ServesName(ctx, n.h, q)
		switch {
		case err != nil:
			return virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: nameServersRetry}, err
		case served:
			return virtual.ProbeResult{Outcome: virtual.Served}, nil
		case known:
			return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
		case len(beside) > 0:
			if pr, err := n.askUpstream(ctx, x, name, beside, end); err != nil || pr.Outcome != virtual.Served {
				return pr, err
			}
			beside = nil // stored now: the rows decide
			continue
		}
		left := time.Until(end)
		if left <= 0 {
			return virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: nameServersRetry}, nil
		}
		t := time.NewTimer(min(pause, left))
		select {
		case <-ctx.Done():
			t.Stop()
			return virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: nameServersRetry}, ctx.Err()
		case <-t.C:
		}
		pause = min(2*pause, nameServersPollMax)
	}
}

// beside are the indexes beside the path a publish stores, for a format that names them.
func (n nameServers) beside(x virtual.Exposure, publish string) []formats.Path {
	if publish == "" || n.indexes == nil {
		return nil
	}
	ix := n.indexes(formats.ID(x.Remote.Format))
	if ix == nil {
		return nil
	}
	return ix.NameIndexes(formats.Path{Path: publish})
}

// askUpstream asks the remote's upstream for the indexes beside a published path (R-REPO-048, ADR-940): the engine's probe of each in
// turn, which stores nothing and reads no negative entry, and of the first that is there the engine's fetch, which verifies, bounds and
// stores it. Served says that an index is stored now, not that it lists the name; NotServed that the upstream has none; everything else,
// an answer still out at end included, is undetermined. The probe names the package, so a name the remote's delivery rules do not deliver
// asks nobody. The fetch is the system's, as every index fill of the check is: the publisher needs no cache-fill right for it and pays
// nothing. The error is the end of ctx, or errs.ErrUpstreamElsewhere of a replica that contacts no upstream.
func (n nameServers) askUpstream(ctx context.Context, x virtual.Exposure, name string, indexes []formats.Path, end time.Time) (virtual.ProbeResult, error) {
	open := virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: nameServersRetry}
	if n.remotes == nil {
		return open, nil
	}
	// A cancellation and no deadline: the remote engine counts no request its caller ended toward the circuit (R-REPO-029).
	asking, stop := context.WithCancel(ctx)
	defer stop()
	defer time.AfterFunc(time.Until(end), stop).Stop()
	for _, p := range indexes {
		call := virtual.RemoteCall{Remote: x.Remote, Addressed: x.Virtual, Path: p.Path, Package: name}
		pr, err := n.remotes.Probe(asking, call)
		switch {
		case ctx.Err() != nil:
			return open, ctx.Err()
		case errs.IsUpstreamElsewhere(err):
			return open, err
		case err == nil && pr.Outcome == virtual.NotServed:
			continue
		case err != nil || pr.Outcome != virtual.Served:
			open.RetryAfter = max(open.RetryAfter, pr.RetryAfter)
			return open, nil
		}
		call.Package, call.Subject, call.MayFill = "", mirrorSubject, true
		if _, err := n.remotes.Metadata(limits.WithCharge(asking, nil), call); err != nil {
			return open, ctx.Err()
		}
		return virtual.ProbeResult{Outcome: virtual.Served}, nil
	}
	return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
}

// offline reports whether the remote may not contact its upstream now, as the remote engine decides it (R-REPO-030, R-REPO-031).
func (n nameServers) offline(r repository.Repository) bool {
	if s, ok := r.Remote(); ok && s.Availability.Mode == repository.AvailabilityOffline {
		return true
	}
	return n.globalOffline != nil && n.globalOffline()
}

// memberOf is the member of a repository's stored document that holds the settings of a format ("deb" for the Debian format).
func memberOf(config []byte, format string) json.RawMessage {
	var doc map[string]json.RawMessage
	if json.Unmarshal(config, &doc) != nil {
		return nil
	}
	return doc[format]
}
