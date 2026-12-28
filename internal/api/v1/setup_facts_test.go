package v1

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/rpm"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// unitsIndex is an index state that lists its units.
type unitsIndex []string

func (u unitsIndex) State(context.Context, int64) ([]IndexUnitState, error) {
	out := make([]IndexUnitState, len(u))
	for i, n := range u {
		out[i] = IndexUnitState{Unit: n, State: "current"}
	}
	return out, nil
}

func (u unitsIndex) Wait(context.Context, int64, string, int64, time.Duration) (IndexUnitState, bool, error) {
	return IndexUnitState{}, false, nil
}

func (u unitsIndex) MaxWait() time.Duration { return time.Second }

// TestR_RPM_025_TheClientSetupNamesTheFolderAskedFor: the client setup of an RPM repository offers the roots its index state lists and
// names the first, or the folder the request names with the clients' variables; a folder outside the grammar, and a folder asked of a
// format whose snippets name none, answer 400 naming root (ADR-707). Unit, milliseconds, no data.
func TestR_RPM_025_TheClientSetupNamesTheFolderAskedFor(t *testing.T) {
	s := &Server{o: Options{IndexStates: map[string]IndexStateService{"rpm": unitsIndex{"el10/x86_64", "el9/x86_64"}}}}
	local := repository.Repository{
		ID: "7", Name: qname.Repo{Project: "web", Key: "rpm-local"}, Class: repository.Local, Format: "rpm",
		Config: []byte(`{"rpm":{"depth":2}}`),
	}
	ctx := context.Background()
	str := func(v string) *string { return &v }

	facts, ok, err := s.setupFacts(ctx, rpm.New(), local, nil)
	if err != nil || !ok || facts.Root != "el10/x86_64" || !slices.Equal(facts.Roots, []string{"el10/x86_64", "el9/x86_64"}) ||
		facts.Facts["root"] != "el10/x86_64/" {
		t.Fatalf("no folder asked: %+v %v %v", facts, ok, err)
	}
	if facts, _, err := s.setupFacts(ctx, rpm.New(), local, str("/el$releasever/$basearch/")); err != nil || facts.Facts["root"] != "el$releasever/$basearch/" {
		t.Fatalf("a folder of variables: %+v %v", facts, err)
	}
	for _, root := range []string{"el10/../x", "el10/x'86"} {
		_, _, err := s.setupFacts(ctx, rpm.New(), local, str(root))
		var e *errs.Error
		if !errors.As(err, &e) || e.Kind != errs.Invalid {
			t.Errorf("%q: %v, want 400", root, err)
		}
	}
	npmLocal := repository.Repository{Name: qname.Repo{Project: "web", Key: "npm-local"}, Class: repository.Local, Format: "npm"}
	if _, ok, err := s.setupFacts(ctx, &npm.Format{}, npmLocal, nil); ok || err != nil {
		t.Errorf("npm without a folder: %v %v", ok, err)
	}
	if _, _, err := s.setupFacts(ctx, &npm.Format{}, npmLocal, str("x")); err == nil {
		t.Error("npm with a folder: no refusal")
	}
}

// uncheckedRoots is the stored upstream signatures of remotes that hold no keys: the roots that sign.
type uncheckedRoots []string

func (uncheckedRoots) Setting() string { return "/rpm/upstreamKeys" }

func (u uncheckedRoots) Unchecked(context.Context, int64, json.RawMessage) ([]string, error) {
	return u, nil
}

// TestR_RPM_025_ARemotesSetupSaysWhatItsMetadataRestsOn: the client setup of an RPM remote without upstream keys reads the roots the remote
// holds and those whose stored signature nothing checks: "unchecked" where one signs, nothing where none does, "unknown" while the remote
// holds none (Q-RPM-27620). Unit, milliseconds, no data.
func TestR_RPM_025_ARemotesSetupSaysWhatItsMetadataRestsOn(t *testing.T) {
	remote := repository.Repository{
		ID: "8", Name: qname.Repo{Project: "web", Key: "rpm-mirror"}, Class: repository.Remote, Format: "rpm", Config: []byte(`{}`),
	}
	for _, c := range []struct {
		name      string
		index     IndexStateService
		unchecked uncheckedRoots
		want      string
	}{
		{"a root signs", heldRoots{}, uncheckedRoots{"10/BaseOS/x86_64/os"}, "unchecked"},
		{"no root signs", heldRoots{}, nil, ""},
		{"nothing is stored", unitsIndex{}, nil, "unknown"},
	} {
		s := &Server{o: Options{
			IndexStates:        map[string]IndexStateService{"rpm": c.index},
			UpstreamSignatures: map[string]UpstreamSignatureService{"rpm": c.unchecked},
		}}
		facts, ok, err := s.setupFacts(t.Context(), rpm.New(), remote, nil)
		if err != nil || !ok || facts.Facts["metadata"] != c.want {
			t.Errorf("%s: metadata = %q (%v, %v), want %q", c.name, facts.Facts["metadata"], ok, err, c.want)
		}
	}
}
