package conda

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_CONDA_023_AVersionTellsWhatItsNewestFileWithFactsTells: a version's facts are those of the file stored last of its live files
// whose about.json has any (Q-CONDA-52490): a file without facts changes none, a removal of the file they came from, to the trash or for
// good, gives those of the one stored before it, one that leaves files without facts alone leaves none, and a restore brings a file's
// back unless a newer one has its own. Unit tier, the twin, packages under a kilobyte, milliseconds.
func TestR_CONDA_023_AVersionTellsWhatItsNewestFileWithFactsTells(t *testing.T) {
	h, _ := newHost(t)
	spec := func(build, about string) condatest.Spec {
		return condatest.Spec{Name: "acme-lib", Version: "1.0", Build: build, Subdir: "linux-64", About: about}
	}
	bare, old, last := spec("h0_0", `{}`), spec("h1_0", `{"summary":"old"}`), spec("h2_0", `{"summary":"last","home":"https://acme.example/"}`)
	path := func(s condatest.Spec) string { return s.Subdir + "/" + condatest.FileName(s) }
	upload := func(s condatest.Spec) func() error { return func() error { return uploaded(s)(h) } }
	remove := func(reason string, s condatest.Spec) func() error {
		return func() error {
			rq, err := h.NewRequest(context.Background(), http.MethodGet, path(s), nil)
			if err != nil {
				return err
			}
			return h.Remove(context.Background(), rq, reason, path(s))
		}
	}
	restore := func(s condatest.Spec) func() error {
		return func() error { return h.Restore(context.Background(), nil, path(s)) }
	}
	const (
		oldFacts  = `{"summary":"old","license":"MIT"}`
		lastFacts = `{"summary":"last","license":"MIT","home":"https://acme.example/"}`
	)
	for _, step := range []struct {
		name, want string
		do         func() error
	}{
		{"the upload of the first file with facts", oldFacts, upload(old)},
		{"the upload of a second", lastFacts, upload(last)},
		{"the upload of a file without facts", lastFacts, upload(bare)},
		{"the newest file with facts goes to the trash", oldFacts, remove("trash", last)},
		{"the other goes too", "", remove("trash", old)},
		{"the newest comes back", lastFacts, restore(last)},
		{"the older comes back", lastFacts, restore(old)},
		{"the newest is removed for good", oldFacts, remove("delete", last)},
	} {
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := factsOf(h); got != step.want {
			t.Errorf("%s: the version's facts are %s, want %s", step.name, got, step.want)
		}
	}
}

// factsOf is the attributes of the one live version of a host.
func factsOf(h *formattest.Host) string {
	vs := h.StoredVersions()
	if len(vs) != 1 {
		return "of no single version"
	}
	return string(vs[0].Attributes)
}
