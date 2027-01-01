package app

import (
	"context"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/auth/principal"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	rubygemsformat "github.com/guided-traffic/quader/internal/formats/rubygems"
	"github.com/guided-traffic/quader/internal/meta"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules/store"
	"github.com/guided-traffic/quader/internal/repository"
)

// The wiring of the delivery rules of a remote repository (remote-curation.md R-CUR-001 to R-CUR-006, docs/developer/remote-curation.md
// package R2): the rules' store behind the management API, the record of a client's refusal (the event, the metric and the count in the
// request list) for the format host and /files/, and the decider over the replica's snapshot, which replaces the stub of the
// contracts' package.

// AreaDeliveryRules is the delivery rules' part of every process.
const AreaDeliveryRules Area = "delivery rules"

// deliveryRulesArea is what the area builds.
type deliveryRulesArea struct {
	store    *store.Store
	recorder *store.Recorder
	decider  rc.Decider
}

// wireDeliveryRules builds the store, the recorder (whose summed counts a component writes until the process stops) and the decider.
func (a *App) wireDeliveryRules(ctx context.Context, in infra, repo repositoryArea) (deliveryRulesArea, error) {
	if err := requireInputs(AreaDeliveryRules, given("database", in.db), given("audit recorder", in.rec),
		given("change log", in.changes), given("repository reader", repo.reader), given("repository service", repo.service)); err != nil {
		return deliveryRulesArea{}, err
	}
	rs, err := store.NewStore(store.Options{
		Runner: in.db, Recorder: in.rec, Notifier: in.changes, Compile: repository.CompileSection, MaxRules: a.cfg.Proxy.Delivery.MaxRules,
		OnChange: buildsOnRules,
	})
	if err != nil {
		return deliveryRulesArea{}, err
	}
	repo.service.BindSectionAllower(allowsSection(rs))
	repos := a.tele.metrics.Repos()
	refusals := a.tele.metrics.NewCounterVec("quader_remote_delivery_refusals_total",
		"Refusals of clients by the delivery rules of a remote repository (R-CUR-004).", "repo", "reason", "kind")
	repos.DeleteOnForget(refusals)
	rec := store.NewRecorder(store.RecorderOptions{
		Runner: in.db, Audit: in.rec, Refusals: refusals, MaxClientEntries: a.cfg.Proxy.Delivery.MaxClientEntries,
		Label: func(name string) string { return repos.Value("quader_remote_delivery_refusals_total", name) },
		Log:   a.log.With("component", "delivery-rules"),
	})
	if err := a.startComponent(ctx, &refusalComponent{rec: rec}); err != nil {
		return deliveryRulesArea{}, err
	}
	return deliveryRulesArea{store: rs, recorder: rec, decider: repository.Decider{Reader: repo.reader}}, nil
}

// allowsSection is the write of a rule a create of a repository brings (repositories-and-proxy.md R-REPO-062), by the store rs.
func allowsSection(rs *store.Store) repository.SectionAllower {
	return func(ctx context.Context, tx meta.Tx, c repository.Caller, r repository.Repository, pattern string) error {
		t := store.Target{ID: r.NumericID(), Name: r.Name, Format: r.Format, Mode: rc.OnlyAllowed, Spelling: r.Spellings}
		by := store.Caller{Actor: c.Actor, Source: c.Source, PrincipalID: principal.IDOrEmpty(c.Actor.ID)}
		_, err := rs.PutTx(ctx, tx, t, by, store.Input{Kind: rc.KindSection, Pattern: pattern, Effect: rc.Allow})
		return err
	}
}

// buildsOnRules enqueues the index builds a change of a remote's rules calls for: of the virtual Debian and RPM repositories that list it
// (R-DEB-036, R-RPM-021), of a RubyGems remote, whose own index leaves out what the rules refuse, and of the virtual ones that contain it (R-GEMS-020).
func buildsOnRules(ctx context.Context, tx meta.Tx, t store.Target) error {
	switch t.Format {
	case "deb":
		return debdata.EnqueueVirtualBuilds(ctx, tx, t.ID)
	case string(rpmformat.ID):
		return enqueueRPMVirtuals(ctx, tx, t.ID, false)
	case string(rubygemsformat.ID):
		return rubygemsChanged(ctx, tx, t.ID, true)
	}
	return nil
}

// refusalComponent writes the recorder's summed counts until the process stops, and once more then.
type refusalComponent struct {
	rec    *store.Recorder
	cancel context.CancelFunc
	done   chan struct{}
}

func (c *refusalComponent) Name() string { return "delivery refusals" }

func (c *refusalComponent) Start(context.Context) error {
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel, c.done = cancel, make(chan struct{})
	go func() {
		defer close(c.done)
		c.rec.Run(ctx)
	}()
	return nil
}

func (c *refusalComponent) Stop(ctx context.Context) error {
	c.cancel()
	select {
	case <-c.done:
	case <-ctx.Done():
	}
	return nil
}

// deliveryRulesAPI is the services of the rules' operations; a process without the area answers them with 503.
func (a *App) deliveryRulesAPI() v1.DeliveryRulesServices {
	d := part[deliveryRulesArea](a.parts)
	r := part[repositoryArea](a.parts)
	return v1.DeliveryRulesServices{Store: d.store, Reader: r.reader}
}

// deliveryRecorder is the record of a client's refusal; nil in a process without the area.
func (a *App) deliveryRecorder() *store.Recorder { return part[deliveryRulesArea](a.parts).recorder }
