package app

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
)

func TestMirrorEngineArea(t *testing.T) {
	t.Run("R-ARCH-001 the worker, all and the roles of the management API build the area, the role packages does not", func(t *testing.T) {
		for role, want := range map[string]bool{"worker": true, "all": true, "web": true, "packages": false, "api": true} {
			sub, err := SubsystemsFor(role)
			if err != nil {
				t.Fatal(err)
			}
			if sub.Has(AreaMirrorEngine) != want {
				t.Errorf("%s: area %v, want %v", role, sub.Has(AreaMirrorEngine), want)
			}
		}
	})
	t.Run("R-REPO-055 the caches of the worker's engine are sized for background use", func(t *testing.T) {
		got := backgroundProxyConfig(config.Proxy{MetadataCacheBytes: 128 << 20, NegativeL1Entries: 100000, QueryCacheBytes: 8 << 20})
		if got.MetadataCacheBytes != backgroundMetadataCacheBytes || got.NegativeL1Entries != backgroundNegativeL1Entries || got.QueryCacheBytes != 0 {
			t.Fatalf("%+v", got)
		}
		small := backgroundProxyConfig(config.Proxy{MetadataCacheBytes: 1 << 20, NegativeL1Entries: 50})
		if small.MetadataCacheBytes != 1<<20 || small.NegativeL1Entries != 50 {
			t.Fatalf("an operator's smaller value was raised: %+v", small)
		}
	})
	t.Run("R-ARCH-001 a host that cannot be built answers every Ready with its error, and a later call tries again without panicking", func(t *testing.T) {
		env := baseEnv(t, nil)
		a, err := New(Options{Loaded: loadCfg(t, "worker", env), Role: "worker", Environ: env, SkipInfrastructure: true})
		if err != nil {
			t.Fatal(err)
		}
		// A builder with nothing wired fails the same way twice: no state of a failed attempt is kept that would make the next one
		// build a second engine (a cache registered twice panics) or answer with a stale success.
		a.parts.put(reflect.ValueOf(mirrorEngineArea{b: &mirrorHostBuilder{a: a}}))
		h := a.mirrorHost()
		e1, e2 := h.Ready(t.Context()), h.Ready(t.Context())
		if e1 == nil || e2 == nil || errors.Is(e1, mirror.ErrShuttingDown) {
			t.Fatalf("%v %v", e1, e2)
		}
	})
}

// gatedStore is the signature gate's store in a test whose decision ends before it is read.
type gatedStore struct{ sgate.Store }

// TestR_ARCH_001_EveryRoleThatClaimsJobsHasAHostForTheirCaller: a copy, a move, a restore and the attestations of the signing run
// wherever jobs are claimed and ask the process's one format host (Q-ARCH-26810). A role that claims jobs builds the client path's host, or
// its mirror-engine area is the host; a host that cannot be built answers each question with its cause, so that the attempt fails and the
// next one builds again (Q-ARCH-312), and the signature gate refuses with it. No infrastructure, milliseconds.
func TestR_ARCH_001_EveryRoleThatClaimsJobsHasAHostForTheirCaller(t *testing.T) {
	wire := func(t *testing.T, role string, sg signaturesArea) *App {
		t.Helper()
		a := appFor(t, role)
		area, err := a.wireMirrorEngine(t.Context(), infra{}, proxyArea{}, invalidationArea{}, filesArea{}, virtualArea{}, vulnArea{}, malwareArea{}, sg,
			formatsArea{}, repositoryArea{}, proxyEngineArea{}, formatHostArea{})
		if err != nil {
			t.Fatal(err)
		}
		a.parts.put(reflect.ValueOf(area))
		return a
	}
	for role := range roleTable() {
		sub, err := SubsystemsFor(role)
		if err != nil {
			t.Fatal(err)
		}
		if !sub.Has(AreaMirrorEngine) {
			if sub.JobLoops {
				t.Errorf("%s claims jobs without the area of their host", role)
			}
			continue
		}
		own := part[mirrorEngineArea](wire(t, role, signaturesArea{}).parts).b.forJobs
		if want := sub.JobLoops && !sub.Has(AreaFormatHost); own != want {
			t.Errorf("%s: the builder's host is the process's: %v, want %v", role, own, want)
		}
	}

	gate := sgate.New(sgate.Options{Store: gatedStore{}, Enabled: true})
	a := wire(t, "worker", signaturesArea{gate: gate})
	cause := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "which this process has not wired") {
			t.Errorf("%s: %v, want the cause the host cannot be built for", what, err)
		}
	}
	for range 2 {
		_, err := a.seamHost()
		cause("the files layer's question", err)
		_, err = (&attestFormats{a: a}).host()
		cause("the attestations", err)
	}
	cause("the copy job", a.runCopyJob(t.Context(), func(context.Context, *jobs.Run) error {
		t.Error("the copy ran without a host")
		return nil
	}, &jobs.Run{}))
	gated := sgate.Repo{ID: 1, Format: "npm", Setting: sgate.Setting{OnlyVerified: true}}
	_, err := gate.Decide(t.Context(), sgate.Download{Addressed: gated, Holder: gated, Path: "a/-/a-1.0.0.tgz"})
	cause("the signature gate", err)

	if _, err := appFor(t, "packages").seamHost(); err == nil || !strings.Contains(err.Error(), "no host") {
		t.Errorf("a process with neither host: %v", err)
	}
}
