package settings

import (
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/metrics"
)

// TestR_BAS_138_TwoDeploymentsHalveTheCeilingTheSlotsAndTheThroughput: a replica applies the registration's anonymous ceiling,
// slots and throughput divided by its live deployments (Q-BAS-540), rounded down and at least 1 where the figure is above 0;
// an unlimited figure stays unlimited, and the anonymous shares, the queue time and the flood figures stay the registration's
// (Q-BAS-541). One deployment applies the figures as they are.
func TestR_BAS_138_TwoDeploymentsHalveTheCeilingTheSlotsAndTheThroughput(t *testing.T) {
	c := Builtin() // slots 64, ceiling 100/s with a burst of 2,000 and 36,000 an hour, throughput 200 MB/s, no hourly volume
	signedIn, catalogue := int64(1), int64(7)
	c.Limits.Throughput.BytesPerHour.SignedIn, c.Limits.Throughput.BytesPerHour.Catalogue = &signedIn, &catalogue
	one, err := FromConfiguration(c, SourceMain)
	if err != nil {
		t.Fatal(err)
	}
	c.Deployments = 2
	two, err := FromConfiguration(c, SourceMain)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		name     string
		one, two int64
		wantOne  int64
		wantTwo  int64
	}{
		{"slots", int64(one.Slots.MaxConcurrent), int64(two.Slots.MaxConcurrent), 64, 32},
		{"ceiling per second", one.Ceiling.PerSecond, two.Ceiling.PerSecond, 100, 50},
		{"ceiling burst", one.Ceiling.Burst, two.Ceiling.Burst, 2000, 1000},
		{"ceiling per hour", one.Ceiling.PerHour, two.Ceiling.PerHour, 36000, 18000},
		{"throughput", one.Throughput.BytesPerSecond, two.Throughput.BytesPerSecond, 200_000_000, 100_000_000},
		{"anonymous hour (unlimited)", one.Throughput.Hour.Anonymous, two.Throughput.Hour.Anonymous, 0, 0},
		{"signed-in hour (floor 1)", one.Throughput.Hour.SignedIn, two.Throughput.Hour.SignedIn, 1, 1},
		{"catalogue hour (rounded down)", one.Throughput.Hour.Catalogue, two.Throughput.Hour.Catalogue, 7, 3},
	} {
		if f.one != f.wantOne || f.two != f.wantTwo {
			t.Errorf("%s: one deployment %d, two %d; want %d and %d", f.name, f.one, f.two, f.wantOne, f.wantTwo)
		}
	}
	if two.Slots.AnonymousShare != one.Slots.AnonymousShare || two.Throughput.AnonymousShare != one.Throughput.AnonymousShare ||
		two.Slots.QueueTimeout != one.Slots.QueueTimeout || two.Flood.Anonymous != one.Flood.Anonymous || two.Flood.Blocking != one.Flood.Blocking {
		t.Fatal("a share, the queue time or a flood figure was divided")
	}
	if *two.Configuration.Limits.Throughput.BytesPerSecond != 200_000_000 || two.Configuration.Deployments != 2 {
		t.Fatal("the applied configuration does not keep the registration's figures and its count")
	}
}

// TestR_BAS_138_TheStoredConfigurationKeepsTheCount: the configuration a replica stores keeps the registration's figures and the
// count, so a replica restarted while the main installation cannot be reached applies the same share; quader_bastion_deployments
// shows the count.
func TestR_BAS_138_TheStoredConfigurationKeepsTheCount(t *testing.T) {
	st := &memStore{}
	c := Builtin()
	c.Revision, c.Deployments = 5, 3
	if _, err := New(Options{Store: st}).Apply(ctx, c, nil); err != nil {
		t.Fatal(err)
	}
	m, err := metrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	restarted := New(Options{Store: st, Metrics: m})
	if gauge(t, m.Deployments) != 1 {
		t.Fatalf("the built-in configuration counts %v deployments", gauge(t, m.Deployments))
	}
	if _, ok := restarted.LoadStored(ctx); !ok {
		t.Fatal("the stored configuration was not applied")
	}
	a := restarted.Current()
	if a.Configuration.Deployments != 3 || a.Slots.MaxConcurrent != 21 || a.Ceiling.Burst != 666 {
		t.Fatalf("after the restart: %d deployments, %d slots, a burst of %d; want 3, 21, 666", a.Configuration.Deployments, a.Slots.MaxConcurrent, a.Ceiling.Burst)
	}
	if gauge(t, m.Deployments) != 3 {
		t.Fatalf("quader_bastion_deployments is %v", gauge(t, m.Deployments))
	}
}
