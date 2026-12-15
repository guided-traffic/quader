package blob

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
)

// The fence of a displaced installation (backup-and-restore.md R-BAK-025, Q-BAK-134): a restore that keeps an installation's
// locations writes its new incarnation into every connection's marker (Q-BAK-133). A replica that still runs on the old database
// reads its markers at an interval (MarkerWatch); once one names another incarnation it is displaced for the rest of its life: its
// guards refuse every write and every delete outside _probe/, so it uploads nothing and ships no journal entry (Q-BAK-137), its
// readiness check objectStoreMarker fails, and it writes the sign of life that a resume of deletions on the restored installation is
// refused on (Q-BAK-135).

// MarkerWatchInterval is how often a replica reads its connections' markers, and how often a displaced replica writes its sign of
// life: a predecessor deletes at most this long, plus one request in flight, after a restore wrote its marker.
const MarkerWatchInterval = time.Minute

// PredecessorFresh is how young a predecessor's sign of life must be for a resume of deletions to be refused: five of its intervals,
// beyond the clock skew between the store and a replica that R-BAK-025's writer check allows (5 minutes).
const PredecessorFresh = 10 * time.Minute

// predecessorPrefix is the start of the key of a displaced replica's sign of life below a connection's _probe/ (storage.md
// R-STOR-059), followed by its incarnation. The orphan sweep's staging step removes one that stopped being written.
const predecessorPrefix = "_probe/predecessor-"

// PredecessorKey is the key of the sign of life of a displaced installation of incarnation on the connection below prefix.
func PredecessorKey(prefix, incarnation string) string {
	if prefix == "" {
		return predecessorPrefix + incarnation
	}
	return prefix + "/" + predecessorPrefix + incarnation
}

// Displacement is what displaced a replica: the connection whose marker named another incarnation, that incarnation and installation,
// and when the replica read it.
type Displacement struct {
	Connection   string
	Installation string
	Incarnation  string
	At           time.Time
}

// ErrDisplaced is the error of a write or a delete a displaced replica's guard refused before any request left (Q-BAK-134, Q-BAK-137).
// It also answers errors.Is(err, object.ErrCircuitOpen), so every caller stops as it does for a guard that refuses: the collection keeps
// the copy for a later run, the sweep ends its walk, nothing is marked deleted, an upload answers 503 with nothing stored, and the
// journal's shipper keeps the outbox row.
var ErrDisplaced = errors.New("this installation was displaced by a restore and writes and deletes nothing")

type displacedError struct{ d Displacement }

func (e *displacedError) Error() string {
	return fmt.Sprintf("%v: the marker of connection '%s' names incarnation %s since %s (backup-and-restore.md R-BAK-025)", ErrDisplaced,
		e.d.Connection, e.d.Incarnation, e.d.At.UTC().Format(time.RFC3339))
}

func (e *displacedError) Is(target error) bool {
	return target == ErrDisplaced || target == object.ErrCircuitOpen
}

// Fence holds whether this replica is displaced. The zero value and a nil Fence are open. Once displaced it stays displaced: only a
// new start, whose start check decides on the marker, ends it.
type Fence struct{ d atomic.Pointer[Displacement] }

// Displace fences the replica; it reports whether this call did it (a fence already set keeps its first displacement).
func (f *Fence) Displace(d Displacement) bool { return f.d.CompareAndSwap(nil, &d) }

// Displaced is the displacement, ok false while the replica is not displaced.
func (f *Fence) Displaced() (Displacement, bool) {
	if f == nil {
		return Displacement{}, false
	}
	d := f.d.Load()
	if d == nil {
		return Displacement{}, false
	}
	return *d, true
}

// refuse is the guard's question before a write or a delete: nil while the replica is not displaced or for a key below _probe/, which
// holds nothing of a database's: the readiness probe's object and the sign of life stay writable.
func (f *Fence) refuse(key string) error {
	d, ok := f.Displaced()
	if !ok || isProbeKey(key) {
		return nil
	}
	return &displacedError{d: d}
}

func isProbeKey(key string) bool {
	return strings.HasPrefix(key, "_probe/") || strings.Contains(key, "/_probe/")
}

// MarkerWatchOptions configure NewMarkerWatch.
type MarkerWatchOptions struct {
	Connections *Connections
	Fence       *Fence
	// Installation and Incarnation are this replica's (system_state). While either is empty the watch asks Identity each round and
	// reads no marker until it answers; with neither it does not run.
	Installation, Incarnation string
	Identity                  func(ctx context.Context) (installation, incarnation string, err error)
	// Replica names the replica in its sign of life.
	Replica  string
	Log      *slog.Logger
	Interval time.Duration // 0 is MarkerWatchInterval
	Now      func() time.Time
}

// MarkerWatch reads every connection's marker at an interval and fences the replica when one names another installation, another
// connection or another incarnation; while fenced it writes the sign of life of its incarnation on every connection (Q-BAK-134). It
// reads nothing on the request path: the guards ask the Fence, which is memory.
type MarkerWatch struct {
	o    MarkerWatchOptions
	stop context.CancelFunc
	done chan struct{}
}

// NewMarkerWatch builds the watch; Start runs it.
func NewMarkerWatch(o MarkerWatchOptions) *MarkerWatch {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Interval <= 0 {
		o.Interval = MarkerWatchInterval
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &MarkerWatch{o: o}
}

// Name implements the app's Component.
func (w *MarkerWatch) Name() string { return "marker-watch" }

// Start reads the markers once and then runs the loop until Stop.
func (w *MarkerWatch) Start(ctx context.Context) error {
	if (w.o.Installation == "" || w.o.Incarnation == "") && w.o.Identity == nil || w.o.Connections == nil {
		return nil
	}
	ctx, w.stop = context.WithCancel(context.WithoutCancel(ctx))
	w.done = make(chan struct{})
	go func() {
		defer close(w.done)
		t := time.NewTicker(w.o.Interval)
		defer t.Stop()
		for {
			w.Tick(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return nil
}

// Stop ends the loop.
func (w *MarkerWatch) Stop(context.Context) error {
	if w.stop != nil {
		w.stop()
		<-w.done
	}
	return nil
}

// Tick is one round: a replica that is not displaced reads every marker; a displaced one writes its sign of life instead. A marker
// that cannot be read, or is absent, changes nothing: the start check decides on those.
func (w *MarkerWatch) Tick(ctx context.Context) {
	if d, ok := w.o.Fence.Displaced(); ok {
		w.signOfLife(ctx, d)
		return
	}
	if w.o.Installation == "" || w.o.Incarnation == "" {
		inst, inc, err := w.o.Identity(ctx)
		if err != nil || inst == "" || inc == "" {
			return // the start could not read system_state; the next round asks again
		}
		w.o.Installation, w.o.Incarnation = inst, inc
	}
	for _, c := range w.o.Connections.List() {
		rctx, cancel := context.WithTimeout(ctx, w.o.Interval)
		m, found, err := ReadMarker(rctx, c.Objects(), c.Prefix())
		cancel()
		if err != nil || !found {
			continue
		}
		if m.InstallationID == w.o.Installation && m.ConnectionID == c.ID() && !m.Displaces(w.o.Incarnation) {
			continue
		}
		d := Displacement{Connection: c.ID(), Installation: m.InstallationID, Incarnation: m.Incarnation, At: w.o.Now().UTC()}
		if w.o.Fence.Displace(d) {
			w.o.Log.Error("the marker of a connection names another installation, connection or incarnation: a restore took this installation's locations over; this replica writes and deletes nothing more on its object store and is not ready, stop it (backup-and-restore.md R-BAK-025)",
				"connection", c.ID(), "marker", m.Key, "markerInstallation", m.InstallationID, "markerConnection", m.ConnectionID,
				"markerIncarnation", m.Incarnation, "incarnation", w.o.Incarnation)
		}
		w.signOfLife(ctx, d)
		return
	}
}

// predecessorSign is the content of a displaced replica's sign of life.
type predecessorSign struct {
	Incarnation string    `json:"incarnation"`
	DisplacedBy string    `json:"displacedBy"`
	Replica     string    `json:"replica"`
	At          time.Time `json:"at"`
}

// signOfLife writes <prefix>/_probe/predecessor-<incarnation> on every connection: a few dozen bytes per connection and interval,
// only while the replica is displaced (Q-BAK-135).
func (w *MarkerWatch) signOfLife(ctx context.Context, d Displacement) {
	data, _ := json.Marshal(predecessorSign{Incarnation: w.o.Incarnation, DisplacedBy: d.Incarnation, Replica: w.o.Replica, At: w.o.Now().UTC().Truncate(time.Second)})
	for _, c := range w.o.Connections.List() {
		alg := c.PayloadChecksum()
		if alg == "none" {
			alg = ""
		}
		wctx, cancel := context.WithTimeout(ctx, w.o.Interval)
		err := c.Objects().Put(wctx, PredecessorKey(c.Prefix(), w.o.Incarnation), strings.NewReader(string(data)), int64(len(data)), probeChecksum(alg, data), nil)
		cancel()
		if err != nil && ctx.Err() == nil {
			w.o.Log.Warn("the sign of life of a displaced replica could not be written", "connection", c.ID(), "error", err)
		}
	}
}

// Check is the readiness check objectStoreMarker: it fails, for the rest of the replica's life, once the replica is displaced.
func (w *MarkerWatch) Check(context.Context) error {
	d, ok := w.o.Fence.Displaced()
	if !ok {
		return nil
	}
	return &displacedError{d: d}
}

// Predecessor is a displaced installation's sign of life on a connection: its incarnation and when the store last wrote it.
type Predecessor struct {
	Connection  string
	Incarnation string
	SeenAt      time.Time
}

// Predecessors lists the signs of life on every connection that are younger than PredecessorFresh and name an incarnation other than
// own (Q-BAK-135): one listing of <prefix>/_probe/predecessor- per connection. A connection that cannot be listed is an error, because
// a resume must not pass for want of an answer.
func Predecessors(ctx context.Context, conns []*Connection, own string, now time.Time) ([]Predecessor, error) {
	var out []Predecessor
	for _, c := range conns {
		root := PredecessorKey(c.Prefix(), "")
		token := ""
		for {
			page, err := c.Objects().List(ctx, root, object.ListOptions{Token: token})
			if err != nil {
				return nil, fmt.Errorf("connection %s: list the signs of a displaced installation: %w", c.ID(), err)
			}
			for _, o := range page.Objects {
				inc := strings.TrimPrefix(o.Key, root)
				if inc == "" || inc == own || o.LastModified.IsZero() || now.Sub(o.LastModified) > PredecessorFresh {
					continue
				}
				out = append(out, Predecessor{Connection: c.ID(), Incarnation: inc, SeenAt: o.LastModified.UTC()})
			}
			if page.Next == "" {
				break
			}
			token = page.Next
		}
	}
	return out, nil
}
