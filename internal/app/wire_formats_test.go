package app

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all" // the formats the replica registers
	"github.com/guided-traffic/quader/internal/formats/catalog"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	ollamaformat "github.com/guided-traffic/quader/internal/formats/ollama"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	rubygemsformat "github.com/guided-traffic/quader/internal/formats/rubygems"
	terraformformat "github.com/guided-traffic/quader/internal/formats/terraform"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// noRunner is a transaction runner that runs nothing: the data ports are built, not used.
type noRunner struct{}

func (noRunner) InTx(context.Context, func(meta.Tx) error) error { return nil }

type portStore interface{ Name() string }

type portImpl struct{}

func (portImpl) Name() string { return "p" }

// sidecar is a format that declares a data port.
type sidecar struct {
	formats.Base
}

func (sidecar) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts:           catalog.Facts{ID: "sidecar", Classes: []formats.Class{formats.Local}, Layout: "x", PatternSubject: formats.SubjectPath},
		ContractVersion: formats.ContractVersion, DataPort: reflect.TypeFor[portStore](),
	}
}
func (sidecar) Routes() []formats.Route { return nil }
func (sidecar) Match(m, p string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(nil, m, p)
}

func (sidecar) Classify(formats.Path) formats.PathInfo {
	return formats.PathInfo{Kind: formats.Content}
}

func (sidecar) PackageDocumentPath(string) (formats.Path, bool) {
	return formats.Path{}, false
}

// TestR_ARCH_009_AMissingDataPortBindingIsAStartupError: the composition root binds
// the data port of every format that declares one; the replica does not start with
// a binding missing or wrong (typed wiring).
func TestR_ARCH_009_AMissingDataPortBindingIsAStartupError(t *testing.T) {
	t.Run("the formats of this build pass with the bindings the root makes", func(t *testing.T) {
		ports, _, err := formatPorts(noRunner{}, audit.Nop{}, nil, jobs.NewQueue(jobs.QueueOptions{}), nil, formatConfigs{}, signaturePorts{}, slog.New(slog.DiscardHandler), nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := bindFormatPorts(formats.List(), ports); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a format with a data port and no binding stops the start-up and names the format", func(t *testing.T) {
		_, err := bindFormatPorts([]formats.Format{sidecar{}}, nil)
		if err == nil || !strings.Contains(err.Error(), `"sidecar"`) || !strings.Contains(err.Error(), "none is bound") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a binding that does not implement the port stops the start-up", func(t *testing.T) {
		_, err := bindFormatPorts([]formats.Format{sidecar{}}, map[formats.ID]any{"sidecar": struct{}{}})
		if err == nil || !strings.Contains(err.Error(), "does not implement") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a binding that fits passes", func(t *testing.T) {
		if _, err := bindFormatPorts([]formats.Format{sidecar{}}, map[formats.ID]any{"sidecar": portImpl{}}); err != nil {
			t.Fatal(err)
		}
	})
}

// TestR_REPO_067_PortsComposedForATaskTakeOverNoHookOfTheProcess: the data ports `quader migrate` composes to drop a remote's documents
// (migrationDocuments, Q-REPO-720) hold no key ring; the creation hooks of the signing keys, Terraform and Ollama, Debian's, RPM's
// and RubyGems' hooks keep following the ports a replica bound (bindProcessHooks), so a repository with keys that the same run creates
// after the drop is created as before. The reconcile's own bindings of the last three leave a replica's ports too. Milliseconds; ports over
// a runner that runs nothing.
func TestR_REPO_067_PortsComposedForATaskTakeOverNoHookOfTheProcess(t *testing.T) {
	compose := func() (map[formats.ID]any, *repokeys.Custody) {
		t.Helper()
		ports, custody, err := formatPorts(noRunner{}, audit.Nop{}, nil, jobs.NewQueue(jobs.QueueOptions{}), nil, formatConfigs{}, signaturePorts{},
			slog.New(slog.DiscardHandler), nil)
		if err != nil {
			t.Fatal(err)
		}
		return ports, custody
	}
	followed := func() []any {
		return []any{repokeys.Last(), debHook.store.Load(), terraformHook.store.Load(), ollamaHook.store.Load(), rpmHook.store.Load(), rubygemsHook.store.Load()}
	}
	ports, custody := compose()
	if err := bindProcessHooks(ports, custody); err != nil {
		t.Fatal(err)
	}
	bound := followed()
	if bound[0] != custody || bound[1] != ports[debformat.ID] || bound[2] != ports[terraformformat.ID] || bound[3] != ports[ollamaformat.ID] ||
		bound[4] != ports[rpmformat.ID] || bound[5] != ports[rubygemsformat.ID] {
		t.Fatalf("the hooks follow %v, want the bound ports and custody", bound)
	}
	compose() // as migrationDocuments does
	if err := errors.Join(bindMigrationDebHooks(noRunner{}, audit.Nop{}), bindMigrationRPMHooks(noRunner{}, audit.Nop{}), bindMigrationRubyGemsHooks(noRunner{})); err != nil {
		t.Fatal(err)
	}
	for i, got := range followed() {
		if got != bound[i] { // the same pointer, not an equal value
			t.Errorf("a composition for a task took over hook %d: %p, want %p", i, got, bound[i])
		}
	}
}

// TestR_REPO_067_TheReconcileRunsEveryHookThatBuildsWhatClientsRead: the reconcile of `quader migrate` runs each of the hooks a replica's
// repository service queues the builds of an index with. Microseconds; no data.
func TestR_REPO_067_TheReconcileRunsEveryHookThatBuildsWhatClientsRead(t *testing.T) {
	serving := servingHooks()
	if len(serving) == 0 {
		t.Fatal("no hook builds what clients read")
	}
	held := reconcileHooks(audit.Nop{})
	for _, h := range serving {
		if !slices.Contains(held, h) {
			t.Errorf("the reconcile does not run %T", h)
		}
	}
}
