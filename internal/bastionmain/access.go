package bastionmain

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Whom the default endpoint answers (R-BAS-012, R-BAS-015): a part of it is configuration, which a rollout changes without an act on the
// API. A Bastion keeps the permission answers a replica gave, so a rollout that narrows this part has to end them twice: when the first
// replica of the new configuration starts, and when each replica of the old one stops, because it answers until then. Both compare
// their values with the ones the database recorded (system_state default_endpoint_access) and record endpoint.access.changed, which the
// feed maps to a grants or a settings entry.

// EndpointAccess is the part. A configuration key belongs here when a narrower value refuses a caller a Bastion would still answer from
// what it keeps (a grants entry: its next read is forwarded and the main installation refuses it), or when it reaches a Bastion by the
// handshake (Anonymous: a settings entry). The other keys of the default endpoint's block, and why they do not:
//
//	listen, base_url, ui_base_url, trusted_proxies, pool,   refused on the default endpoint (config.Server validates it)
//	max_in_flight, tls, auth.client_certificates
//	host_roots                                              has a record and an event of its own (RecordBoundHosts)
//	hosts, wildcard_host                                    say which host is answered, not who
//	rate_limit_class, replica_header                        a rate, and a header of an answer
//
// TestR_BAS_012_EveryKeyOfAnEndpointIsClassified holds the keys to this list. Outside the block, two values refuse a caller:
// auth.clients.basic.enabled off a token presented as a password, and oci.token_lifetime a registry token that spans more
// (registrytoken.Signer). A key taken out of the key ring refuses the registry tokens it signed and is not recorded (bastion.md H-385).
type EndpointAccess struct {
	// Exposure is config.ExposureAll or config.ExposureRules; the latter ends a full read shape, as CacheFill off does.
	Exposure  string `json:"exposure"`
	CacheFill bool   `json:"cacheFill"`
	// Surface are the route families of the surface a Bastion reads, packages and files, sorted.
	Surface []string `json:"surface"`
	// TokenTypes are sorted.
	TokenTypes      []string `json:"tokenTypes"`
	BoundTokensOnly bool     `json:"boundTokensOnly"`
	Anonymous       bool     `json:"anonymous"`
	// Basic is auth.clients.basic.enabled.
	Basic bool `json:"basic"`
	// RegistryTokenSeconds is oci.token_lifetime.
	RegistryTokenSeconds int64 `json:"registryTokenSeconds"`
}

// EndpointAccessOf reads the part from the resolved default endpoint, so a default and the same value written out are equal.
func EndpointAccessOf(ep config.ResolvedEndpoint, basic bool, oci config.OCI) EndpointAccess {
	surface := []string{}
	for _, f := range []string{config.SurfaceFiles, config.SurfacePackages} {
		if ep.Serves(f) {
			surface = append(surface, f)
		}
	}
	types := append([]string{}, ep.TokenTypes...)
	slices.Sort(types)
	return EndpointAccess{
		Exposure: ep.Exposure, CacheFill: ep.CacheFill, Surface: surface, TokenTypes: slices.Compact(types),
		BoundTokensOnly: ep.BoundTokensOnly, Anonymous: ep.Anonymous, Basic: basic, RegistryTokenSeconds: int64(oci.TokenLifetime.Seconds()),
	}
}

// parseEndpointAccess reads recorded values; false when they do not read or miss a member.
func parseEndpointAccess(raw []byte) (EndpointAccess, bool) {
	var d struct {
		Exposure             *string   `json:"exposure"`
		CacheFill            *bool     `json:"cacheFill"`
		Surface              *[]string `json:"surface"`
		TokenTypes           *[]string `json:"tokenTypes"`
		BoundTokensOnly      *bool     `json:"boundTokensOnly"`
		Anonymous            *bool     `json:"anonymous"`
		Basic                *bool     `json:"basic"`
		RegistryTokenSeconds *int64    `json:"registryTokenSeconds"`
	}
	if json.Unmarshal(raw, &d) != nil || d.Exposure == nil || d.CacheFill == nil || d.Surface == nil || d.TokenTypes == nil ||
		d.BoundTokensOnly == nil || d.Anonymous == nil || d.Basic == nil || d.RegistryTokenSeconds == nil {
		return EndpointAccess{}, false
	}
	return EndpointAccess{
		Exposure: *d.Exposure, CacheFill: *d.CacheFill, Surface: *d.Surface, TokenTypes: *d.TokenTypes,
		BoundTokensOnly: *d.BoundTokensOnly, Anonymous: *d.Anonymous, Basic: *d.Basic, RegistryTokenSeconds: *d.RegistryTokenSeconds,
	}, true
}

// narrowedAccess says what after refuses that before did not: grants when a permission answer given under before may be wrong under
// after, settings when the handshake's anonymousReads may be. The record and the feed share it.
func narrowedAccess(before, after EndpointAccess) (grants, settings bool) {
	grants = before.Exposure != after.Exposure && after.Exposure != config.ExposureAll ||
		before.CacheFill && !after.CacheFill ||
		!before.BoundTokensOnly && after.BoundTokensOnly ||
		before.Basic && !after.Basic ||
		after.RegistryTokenSeconds < before.RegistryTokenSeconds ||
		lost(before.Surface, after.Surface) || lost(before.TokenTypes, after.TokenTypes)
	return grants, before.Anonymous && !after.Anonymous
}

// lost reports whether a value of before is not in after.
func lost(before, after []string) bool {
	return slices.ContainsFunc(before, func(v string) bool { return !slices.Contains(after, v) })
}

func (a EndpointAccess) equal(b EndpointAccess) bool {
	return a.Exposure == b.Exposure && a.CacheFill == b.CacheFill && slices.Equal(a.Surface, b.Surface) &&
		slices.Equal(a.TokenTypes, b.TokenTypes) && a.Basic == b.Basic && a.BoundTokensOnly == b.BoundTokensOnly && a.Anonymous == b.Anonymous && a.RegistryTokenSeconds == b.RegistryTokenSeconds
}

// widestAccess is the widest a configuration can say, which a recorded value that does not read counts as: every narrower replica then
// tells the Bastions.
func widestAccess() EndpointAccess {
	return EndpointAccessOf(new(config.Server).ResolveEndpoints()[0], true, config.OCI{TokenLifetime: time.Hour}) // the most oci.token_lifetime takes
}

// EndpointAccessOptions are what [EndpointAccessRecord] needs.
type EndpointAccessOptions struct {
	DB       meta.Runner
	Recorder audit.Recorder
	// Actor is the event's actor, the configuration's (system:configuration).
	Actor audit.Actor
	// Endpoint is the name of the default endpoint; Access what this replica's configuration says.
	Endpoint string
	Access   EndpointAccess
}

// EndpointAccessRecord compares one replica's values with the recorded ones, at its start and at its stop.
type EndpointAccessRecord struct {
	o EndpointAccessOptions
	// replaced are the values this replica's start found and replaced; nil when it replaced none.
	replaced *EndpointAccess
}

// NewEndpointAccessRecord returns the record of a replica.
func NewEndpointAccessRecord(o EndpointAccessOptions) *EndpointAccessRecord {
	return &EndpointAccessRecord{o: o}
}

// Start stores this replica's values when they differ from the recorded ones, with the event, and reports whether they did. The first
// start of an installation stores them without an event. The row is locked for the comparison, so replicas that start together with the
// same new values record one event.
func (r *EndpointAccessRecord) Start(ctx context.Context) (changed bool, err error) {
	own := string(mustJSON(r.o.Access))
	var found *EndpointAccess
	err = r.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		found = nil
		if n, err := qs.BastionEndpointAccessEnsure(ctx, own); err != nil || n > 0 {
			return err
		}
		raw, err := qs.BastionEndpointAccessLock(ctx)
		if err != nil {
			return err
		}
		before, reads := parseEndpointAccess([]byte(raw))
		if !reads {
			before = widestAccess()
		}
		if reads && before.equal(r.o.Access) {
			return nil
		}
		if err := qs.BastionEndpointAccessSet(ctx, own); err != nil {
			return err
		}
		if before.equal(r.o.Access) {
			return nil // a value that did not read, replaced by the widest
		}
		found = &before
		return r.event(ctx, tx, "start", before, r.o.Access)
	})
	if err != nil {
		return false, err
	}
	r.replaced = found
	return found != nil, nil
}

// Stop records that the answers this replica gave end with it, and reports whether it did: when the recorded values are narrower than
// its own, and when its own start replaced narrower ones (a replica of the old configuration that started again during a rollout). It
// stores nothing: wide values written last would make the next start record a narrowing that did not happen. It is called when the
// replica answers no request any more.
func (r *EndpointAccessRecord) Stop(ctx context.Context) (recorded bool, err error) {
	err = r.inTx(ctx, func(tx meta.Tx, qs *q.Queries) error {
		recorded = false
		raw, err := qs.BastionEndpointAccessLock(ctx)
		if postgres.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		var narrower []EndpointAccess
		if stored, reads := parseEndpointAccess([]byte(raw)); reads {
			narrower = append(narrower, stored)
		}
		if r.replaced != nil {
			narrower = append(narrower, *r.replaced)
		}
		var grants, settings bool // what an event of this stop already tells the Bastions
		for _, after := range narrower {
			g, s := narrowedAccess(r.o.Access, after)
			if (!g || grants) && (!s || settings) {
				continue
			}
			if err := r.event(ctx, tx, "stop", r.o.Access, after); err != nil {
				return err
			}
			recorded, grants, settings = true, grants || g, settings || s
		}
		return nil
	})
	return recorded && err == nil, err
}

func (r *EndpointAccessRecord) inTx(ctx context.Context, fn func(meta.Tx, *q.Queries) error) error {
	err := r.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errNotPostgres
		}
		return fn(tx, q.New(ptx))
	})
	if err != nil {
		return fmt.Errorf("bastion: the access of the default endpoint: %w", err)
	}
	return nil
}

func (r *EndpointAccessRecord) event(ctx context.Context, tx meta.Tx, phase string, before, after EndpointAccess) error {
	return r.o.Recorder.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventEndpointAccessChanged, Outcome: audit.Success, Actor: r.o.Actor,
		Details: mustJSON(map[string]any{"endpoint": r.o.Endpoint, "phase": phase, "before": before, "after": after}),
	})
}
