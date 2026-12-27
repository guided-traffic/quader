package formathost

import (
	"context"
	"encoding/json"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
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
	// wait bounds a publish's wait for an unread scope's fill (nameServersWait in the product).
	wait time.Duration
	// globalOffline says that no remote repository may contact its upstream now (R-REPO-031, the remote engine's GlobalOffline); nil
	// is never.
	globalOffline func() bool
}

// bindingHost is the Host a NameServer is handed when the shadowing check runs: the data ports of the formats and nothing else. The
// check runs inside the virtual engine, which is built before the format host (the host's Resolver is the engine); a NameServer reads
// the rows of its format's data port through FormatData, and every other method of the contract is absent here and panics if called.
type bindingHost struct {
	formats.Host
	b *Bindings
}

func (h bindingHost) FormatData(id formats.ID) any { return h.b.Get(id) }

// NewNameServers returns the virtual engine's name servers over the data ports of the formats. globalOffline is the remote engine's
// global offline mode (R-REPO-031), which the question passes on as NameQuery.Offline with a remote's own offline mode.
func NewNameServers(b *Bindings, globalOffline func() bool) virtual.NameServers {
	return nameServers{h: bindingHost{b: b}, of: registeredNameServer, wait: nameServersWait, globalOffline: globalOffline}
}

func registeredNameServer(id formats.ID) formats.NameServer {
	return formats.RemoteCapabilities(id).Names
}

// ServesName implements [virtual.NameServers]. A scope the remote has not read yet is asked again until the fill the format queued has
// settled it, until end, or for nameServersWait where end is the zero time (R-REPO-048, Q-REPO-270). A remote whose format has no
// NameServer, whose answer fails, or whose scope is still unread then is undetermined: a publisher without manage gets 503
// shadow_check_unavailable, and a configuration change confirms the name unchecked (Q-REPO-45760). The
// question says whether the remote is offline (step 3, Q-ARCH-1470): it serves only what it stores, and no fill would ever settle its
// scope.
func (n nameServers) ServesName(ctx context.Context, _ virtual.Caller, x virtual.Exposure, name string, end time.Time) (virtual.ProbeResult, error) {
	ns := n.of(formats.ID(x.Remote.Format))
	if ns == nil {
		return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
	}
	q := formats.NameQuery{
		Remote: repoRef(x.Remote), Via: repoRef(x.Virtual), ViaSettings: memberOf(x.Virtual.Config, x.Virtual.Format), Name: name,
		Offline: n.offline(x.Remote),
	}
	if end.IsZero() {
		end = time.Now().Add(n.wait)
	}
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
