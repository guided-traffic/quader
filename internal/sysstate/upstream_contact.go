package sysstate

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/panics"
)

// KeyUpstreamContact is the system_state key of the installation's contact address for the public registries that ask every client for
// one (R-REPO-11280).
const KeyUpstreamContact = "upstream_contact"

// The bounds of a contact address and of the part before its @ (RFC 5321).
const (
	MaxContactAddressBytes = 254
	maxContactLocalBytes   = 64
	maxHostLabelBytes      = 63
)

// UpstreamContactReload is the follower's safety period: a lost note is read again after it.
const UpstreamContactReload = 30 * time.Second

type storedUpstreamContact struct {
	Address string `json:"address"`
}

// ValidContactAddress reports whether v is one plain e-mail address: ASCII, a dot-atom of RFC 5322 before the @ and a domain of at least
// two labels after it. A display name, a quoted local part, a comment, an address literal and white space are refused: the address goes
// into the comment of a User-Agent, where a parenthesis, a backslash or a line break would change what is sent.
func ValidContactAddress(v string) bool {
	local, domain, ok := strings.Cut(v, "@")
	if !ok || len(v) > MaxContactAddressBytes || len(local) > maxContactLocalBytes {
		return false
	}
	for atom := range strings.SplitSeq(local, ".") {
		if atom == "" || strings.ContainsFunc(atom, func(r rune) bool { return !alphanumeric(r) && !strings.ContainsRune("!#$%&'*+-/=?^_`{|}~", r) }) {
			return false
		}
	}
	labels := strings.Split(domain, ".")
	for _, l := range labels {
		if l == "" || len(l) > maxHostLabelBytes || l[0] == '-' || l[len(l)-1] == '-' ||
			strings.ContainsFunc(l, func(r rune) bool { return !alphanumeric(r) && r != '-' }) {
			return false
		}
	}
	return len(labels) > 1
}

func alphanumeric(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// readUpstreamContact reads the stored address. One that does not have the form, which only a hand could have written, is none: it would
// go into a header.
func readUpstreamContact(ctx context.Context, qs *q.Queries) (string, error) {
	var v storedUpstreamContact
	if err := readKey(ctx, qs, KeyUpstreamContact, &v); err != nil || !ValidContactAddress(v.Address) {
		return "", err
	}
	return v.Address, nil
}

// SetUpstreamContact validates and stores the contact address (R-REPO-11280), "" for none, writes system.upstream_contact_changed and
// notes the change in one transaction. White space around the address is cut. Setting the stored address changes nothing and writes no
// event.
func (s *Store) SetUpstreamContact(ctx context.Context, c Caller, address string) (string, error) {
	next := strings.TrimSpace(address)
	if next != "" && !ValidContactAddress(next) {
		return "", fieldErrors([]errs.FieldError{errs.InvalidValue("/address", errs.ReasonEmail,
			"The contact address is one plain e-mail address, such as registry-contact@example.com, without a name beside it.")})
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		cur, err := readUpstreamContact(ctx, qs)
		if err != nil || cur == next {
			return err
		}
		if err := write(ctx, qs, KeyUpstreamContact, storedUpstreamContact{Address: next}, c.Actor.ID); err != nil {
			return err
		}
		if err := s.o.Notifier.Notify(tx, cluster.AreaCache, ChangeVersion, map[string]string{"kind": ChangeKind}); err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventUpstreamContactChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "system", Name: "upstream_contact"},
			Details: mustJSON(map[string]any{"from": cur, "to": next}),
		})
	})
	if err != nil {
		return "", err
	}
	return next, nil
}

// UpstreamContactFollowerOptions configure [NewUpstreamContactFollower].
type UpstreamContactFollowerOptions struct {
	Store StateReader
	// Caches is the replica's cache registry: a note of the kind system_state in the area cache, and a flush of the area, read the
	// address again. A nil registry reads it only at the safety period.
	Caches *cache.Registry
	Log    *slog.Logger
}

// UpstreamContactFollower holds the contact address in force on the replica (R-REPO-11280): it reads it at start, on every note of the
// settings' kind and at its safety period, so that a request to a registry reads a value in memory and never waits for the database.
type UpstreamContactFollower struct {
	o       UpstreamContactFollowerOptions
	address atomic.Pointer[string]
	kick    chan struct{}

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewUpstreamContactFollower builds the follower and registers its cache on o.Caches.
func NewUpstreamContactFollower(o UpstreamContactFollowerOptions) *UpstreamContactFollower {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	f := &UpstreamContactFollower{o: o, kick: make(chan struct{}, 1)}
	if o.Caches != nil {
		cache.Register(o.Caches, "upstream_contact", cache.Options[struct{}, struct{}]{
			MaxEntries: 1, SafetyTTL: UpstreamContactReload, Areas: []string{cluster.AreaCache},
			OnChange: func(_ *cache.Cache[struct{}, struct{}], _ string, _ int, payload json.RawMessage) {
				var p struct {
					Kind string `json:"kind"`
				}
				// A payload the follower cannot read is read as its own: reading the address once more is always safe.
				if err := json.Unmarshal(payload, &p); err != nil || p.Kind == ChangeKind || p.Kind == "" {
					f.Reload()
				}
			},
			OnFlush: func(string) { f.Reload() },
		})
	}
	return f
}

// Address is the address in force, "" for none and before the first read that succeeded.
func (f *UpstreamContactFollower) Address() string {
	if a := f.address.Load(); a != nil {
		return *a
	}
	return ""
}

// Reload asks the loop to read the address now.
func (f *UpstreamContactFollower) Reload() {
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

// Name implements the composition root's Component.
func (f *UpstreamContactFollower) Name() string { return "upstream-contact" }

// Start reads the address once and runs the loop. A first read that fails does not stop the replica: its requests name no contact until
// the loop has read it.
func (f *UpstreamContactFollower) Start(ctx context.Context) error {
	f.Load(ctx)
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	f.cancel = cancel
	f.wg.Add(1)
	panics.Go(f.o.Log, "the upstream contact's reload loop", func() {
		defer f.wg.Done()
		t := time.NewTicker(UpstreamContactReload)
		defer t.Stop()
		for {
			select {
			case <-lctx.Done():
				return
			case <-t.C:
			case <-f.kick:
			}
			f.Load(lctx)
		}
	}, nil)
	return nil
}

// Stop ends the loop.
func (f *UpstreamContactFollower) Stop(context.Context) error {
	if f.cancel != nil {
		f.cancel()
	}
	f.wg.Wait()
	return nil
}

// Load reads the address and puts it in force; a failed read keeps the one in force.
func (f *UpstreamContactFollower) Load(ctx context.Context) {
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	st, err := f.o.Store.Read(lctx)
	if err != nil {
		if ctx.Err() == nil {
			f.o.Log.Warn("the contact address for public registries was not read; the replica keeps the last one it knows", "error", err)
		}
		return
	}
	f.address.Store(&st.UpstreamContact)
}
