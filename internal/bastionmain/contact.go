package bastionmain

import (
	"context"
	"log/slog"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

const (
	// contactInterval is the least time between two writes of one replica's contact row (R-BAS-010).
	contactInterval = time.Minute
	// contactRetention is how long a replica that is not heard stays in the table: the pod names of old rollouts and the replicas that
	// fell silent. BastionContactPrune says which rows stay longer (Q-BAS-78241).
	contactRetention = 7 * 24 * time.Hour
	// pruneInterval is how often a replica runs the prune of old contacts.
	pruneInterval = time.Hour
	// maxTrackedReplicas bounds the memory gate; beyond it the gate forgets everything and the database
	// statement alone enforces the once-a-minute rule.
	maxTrackedReplicas = 4096
	// maxReplicasPerBastion bounds the contact rows of one registration: the names of the replicas are what
	// the Bastion reports.
	maxReplicasPerBastion = 256
	// outsideLogEvery is how often the log names one replica a contact from outside the registration's networks named too.
	outsideLogEvery = time.Hour
	maxReleaseLen   = 64
	maxBaseURLLen   = 2048
	unknownReplica  = "unknown"
)

// Report is what a handshake tells the main installation about the replica that called.
type Report struct {
	// ClientAddress is the address the request came from after the trusted-proxy rule.
	ClientAddress string
	// UserAgent is the User-Agent of the request; "quader-bastion/<release>" carries the release.
	UserAgent string
	// ResponseBaseURL is the response base URL the main installation derived for the request.
	ResponseBaseURL string
	// EdgeLimit is the edge figure the replica reports (Quader-Bastion-Edge-Limit, R-BAS-093) and CatalogueKept whether its
	// catalogue survives a restart (Quader-Bastion-Catalogue-Kept, R-BAS-101); nil when the replica reports none. They go into
	// the event bastion.contact and the contact's row (edge_limit, catalogue_kept, 00147).
	EdgeLimit     *iface.EdgeLimit
	CatalogueKept *bool
}

// Signaler raises a signal after a commit; *cluster.Signals implements it.
type Signaler interface {
	Publish(area, payload string)
}

// ContactOptions configure [NewContacts].
type ContactOptions struct {
	DB    meta.Runner
	Audit audit.Recorder
	// Signals carries the signal bastion_base_url of a contact that reports a base URL the builder of the registration's public
	// catalogue does not read yet (R-BAS-105); nil raises none, and the hourly run takes it.
	Signals Signaler
	// Log names the contacts that were not recorded because their replica is heard from inside the registration's networks; nil logs
	// none.
	Log *slog.Logger
	Now func() time.Time
}

// Contacts records the last contact of a Bastion replica (R-BAS-010).
type Contacts struct {
	o ContactOptions

	mu       sync.Mutex
	last     map[string]contactMark
	prunedAt time.Time
	// outside is when the log last named a replica a contact from outside the registration's networks named too.
	outside map[string]time.Time
}

type contactMark struct {
	at time.Time
	fp string
}

// NewContacts returns the recorder.
func NewContacts(o ContactOptions) *Contacts {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Contacts{o: o, last: map[string]contactMark{}, outside: map[string]time.Time{}}
}

// Release extracts the release from the User-Agent of a Bastion ("quader-bastion/<release> …"), "" for any other.
func Release(userAgent string) string {
	rest, ok := strings.CutPrefix(userAgent, iface.UserAgentPrefix)
	if !ok {
		return ""
	}
	rel, _, _ := strings.Cut(rest, " ")
	return clip(rel, maxReleaseLen)
}

// Record stores the contact of the replica the recognition names, at most once a minute (R-BAS-010): the memory
// of this replica skips a repeat of unchanged values, and the statement itself writes a row only when it is a
// minute old or a value differs, so replicas that share a registration never write more often. It records
// bastion.contact (asynchronous) when the row is new or a reported value changed, and raises bastion_base_url when the written row
// brings the registration a base URL its catalogue's builder does not read yet (R-BAS-105). A written row that raises the
// registration's live deployments records bastion.deployments.changed in its transaction (R-BAS-138); a repeat the memory or the
// statement skips writes no row, and its deployment is live already. Once the registration lists the networks its Bastion connects
// from, a contact from any other address is stored and shown but is no deployment and brings no base URL, its row is the first the bound
// removes, and it changes nothing of a replica heard from inside the networks within iface.DeploymentWindow (Q-BAS-15531): the log
// names that replica, once an hour. The statement judges the caller and the row by one list, the registration's at that moment.
func (c *Contacts) Record(ctx context.Context, rec Recognition, rep Report) error {
	replica := rec.Replica
	if replica == "" {
		replica = unknownReplica
	}
	addr := ""
	if a, err := netip.ParseAddr(rep.ClientAddress); err == nil {
		addr = a.Unmap().WithZone("").String()
	}
	release := Release(rep.UserAgent)
	baseURL := clip(rep.ResponseBaseURL, maxBaseURLLen)
	edge, kept := "", ""
	if rep.EdgeLimit != nil {
		edge = rep.EdgeLimit.Header()
	}
	if rep.CatalogueKept != nil {
		kept = strconv.FormatBool(*rep.CatalogueKept)
	}
	fp := strings.Join([]string{addr, release, strconv.Itoa(rec.Interface), baseURL, rec.TokenID, edge, kept}, "\x00")
	key := rec.BastionID + "\x00" + replica
	now := c.o.Now()
	c.mu.Lock()
	if m, ok := c.last[key]; ok && m.fp == fp && now.Sub(m.at) < contactInterval {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	var row q.BastionContactUpsertRow
	err := c.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		qs := q.New(ptx)
		var err error
		row, err = qs.BastionContactUpsert(ctx, q.BastionContactUpsertParams{
			ClientAddress: addr, Release: release, InterfaceVersion: int32(rec.Interface), //nolint:gosec // a small positive version
			BaseUrl: baseURL, BastionID: rec.BastionID, Replica: replica, TokenID: rec.TokenID, EdgeLimit: edge, CatalogueKept: kept,
			WindowSecs: iface.DeploymentWindow.Seconds(),
		})
		if err != nil || row.Written == 0 {
			return err
		}
		// The replica name is the Bastion's to choose: keep the newest rows of the registration only.
		if _, err = qs.BastionContactTrim(ctx, q.BastionContactTrimParams{BastionID: rec.BastionID, Keep: maxReplicasPerBastion}); err != nil {
			return err
		}
		if !deploymentJoined(row) {
			return nil
		}
		// A deployment joined (R-BAS-138): with the contact, so the feed's settings entry and the count of the next handshake agree.
		return c.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventBastionDeploymentsChanged, Outcome: audit.Success,
			Actor:   BastionActor(rec),
			Source:  audit.Source{ClientAddr: addr, UserAgent: rep.UserAgent},
			Subject: audit.Subject{Kind: "bastion", ID: rec.BastionID, Name: rec.Bastion},
			Details: mustJSON(map[string]any{
				"before": row.DeploymentsBefore, "after": row.DeploymentsAfter, "responseBaseUrl": baseURL, "replica": replica,
			}),
		})
	})
	if err != nil {
		return err
	}
	if row.Held {
		c.logOutside(key, rec, replica, addr, now)
		return nil
	}
	c.mu.Lock()
	if row.Written > 0 {
		// Only this replica's own write is remembered: a statement that wrote nothing found a row another
		// replica wrote within the minute, and the next call asks again.
		if len(c.last) >= maxTrackedReplicas {
			clear(c.last)
		}
		c.last[key] = contactMark{at: now, fp: fp}
	}
	prune := row.Written > 0 && now.Sub(c.prunedAt) >= pruneInterval
	if prune {
		c.prunedAt = now
	}
	c.mu.Unlock()
	if prune {
		_ = c.o.DB.InTx(ctx, func(tx meta.Tx) error { // best effort: the next write tries again
			ptx, ok := postgres.Unwrap(tx)
			if !ok {
				return errNotPostgres
			}
			_, err := q.New(ptx).BastionContactPrune(ctx, contactRetention.Seconds())
			return err
		})
	}
	if row.Written > 0 && row.BaseUrlMoved && c.o.Signals != nil {
		c.o.Signals.Publish(cluster.AreaBastionBaseURL, rec.BastionID)
	}
	if row.Written > 0 && row.Changed {
		c.o.Audit.Record(ctx, audit.Event{
			Type: audit.EventBastionContact, Outcome: audit.Success,
			Actor:   BastionActor(rec),
			Source:  audit.Source{ClientAddr: addr, UserAgent: rep.UserAgent},
			Subject: audit.Subject{Kind: "bastion", ID: rec.BastionID, Name: rec.Bastion},
			Details: mustJSON(contactDetails(replica, release, rec.Interface, baseURL, addr, edge, kept)),
		})
	}
	return nil
}

// logOutside names a replica that a contact from outside the registration's networks named too, once every outsideLogEvery: another
// deployment whose pods have the same names and whose network nobody listed reads like this. Only a replica with a row is named here, so
// the map holds no more names than the registrations have rows.
func (c *Contacts) logOutside(key string, rec Recognition, replica, addr string, now time.Time) {
	c.mu.Lock()
	at, named := c.outside[key]
	due := !named || now.Sub(at) >= outsideLogEvery
	if due {
		if len(c.outside) >= maxTrackedReplicas {
			clear(c.outside)
		}
		c.outside[key] = now
	}
	c.mu.Unlock()
	if due {
		c.o.Log.Warn("a contact from outside the registration's networks names a replica that is heard from inside them; it is not recorded",
			"bastion", rec.Bastion, "replica", replica, "clientAddress", addr)
	}
}

// deploymentJoined reports whether a contact's row raised its registration's live deployments to more than one (R-BAS-138,
// Q-BAS-540): a written row whose base URL had no contact within iface.DeploymentWindow while another deployment had. A row the
// statement did not write changes nothing, and a registration's only deployment (its first contact, or its return after a silence)
// takes no other deployment's share: its replicas read the count at their own handshakes.
func deploymentJoined(row q.BastionContactUpsertRow) bool {
	return row.Written > 0 && row.DeploymentsAfter > row.DeploymentsBefore && row.DeploymentsAfter > 1
}

// Deployments counts the deployments of the registration bastionID heard within iface.DeploymentWindow, from the networks it lists
// once it lists any (R-BAS-138, Q-BAS-540, Q-BAS-15531): the handshake's member deployments. It is at least 1, since the replica that
// asks is live whatever its row says (a contact that could not be written), and at most iface.MaxDeployments.
func (c *Contacts) Deployments(ctx context.Context, bastionID string) (int, error) {
	var n int64
	err := c.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		var err error
		n, err = q.New(ptx).BastionLiveDeployments(ctx, q.BastionLiveDeploymentsParams{
			BastionID: bastionID, WindowSecs: iface.DeploymentWindow.Seconds(),
		})
		return err
	})
	if err != nil {
		return 0, err
	}
	return boundDeployments(n), nil
}

// boundDeployments holds a count to 1 to iface.MaxDeployments.
func boundDeployments(n int64) int {
	return int(min(max(n, 1), iface.MaxDeployments))
}

// BastionActor is the actor of an event a Bastion's call caused.
func BastionActor(rec Recognition) audit.Actor {
	return audit.Actor{Kind: "bastion", ID: rec.BastionID, Name: rec.Bastion, TokenID: rec.TokenID, AuthMethod: "bearer"}
}

// contactDetails are the details of bastion.contact: the replica's report, the edge figure and the catalogue's keeping only
// when the replica reported them.
func contactDetails(replica, release string, version int, baseURL, addr, edge, kept string) map[string]any {
	d := map[string]any{"replica": replica, "release": release, "interfaceVersion": version, "responseBaseUrl": baseURL, "clientAddress": addr}
	if edge != "" {
		d["edgeLimit"] = edge
	}
	if kept != "" {
		d["catalogueKept"] = kept == "true"
	}
	return d
}
