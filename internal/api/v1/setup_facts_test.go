package v1

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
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

	facts, ok, err := s.setupFacts(ctx, nil, rpm.New(), local, nil)
	if err != nil || !ok || facts.Root != "el10/x86_64" || !slices.Equal(facts.Roots, []string{"el10/x86_64", "el9/x86_64"}) ||
		facts.Facts["root"] != "el10/x86_64/" {
		t.Fatalf("no folder asked: %+v %v %v", facts, ok, err)
	}
	if facts, _, err := s.setupFacts(ctx, nil, rpm.New(), local, str("/el$releasever/$basearch/")); err != nil || facts.Facts["root"] != "el$releasever/$basearch/" {
		t.Fatalf("a folder of variables: %+v %v", facts, err)
	}
	for _, root := range []string{"el10/../x", "el10/x'86"} {
		_, _, err := s.setupFacts(ctx, nil, rpm.New(), local, str(root))
		var e *errs.Error
		if !errors.As(err, &e) || e.Kind != errs.Invalid {
			t.Errorf("%q: %v, want 400", root, err)
		}
	}
	npmLocal := repository.Repository{Name: qname.Repo{Project: "web", Key: "npm-local"}, Class: repository.Local, Format: "npm"}
	if _, ok, err := s.setupFacts(ctx, nil, &npm.Format{}, npmLocal, nil); ok || err != nil {
		t.Errorf("npm without a folder: %v %v", ok, err)
	}
	if _, _, err := s.setupFacts(ctx, nil, &npm.Format{}, npmLocal, str("x")); err == nil {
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
		facts, ok, err := s.setupFacts(t.Context(), nil, rpm.New(), remote, nil)
		if err != nil || !ok || facts.Facts["metadata"] != c.want {
			t.Errorf("%s: metadata = %q (%v, %v), want %q", c.name, facts.Facts["metadata"], ok, err, c.want)
		}
	}
}

// readsSome is a decision point whose caller reads the repositories of keys, or whose answer is err.
type readsSome struct {
	authz.Decider
	keys []string
	err  error
}

func (d readsSome) ReadableOn(_ context.Context, _ *authz.Index, _ authz.Subject, names []qname.Repo) ([]qname.Repo, error) {
	if d.err != nil {
		return nil, d.err
	}
	return slices.DeleteFunc(slices.Clone(names), func(n qname.Repo) bool { return !slices.Contains(d.keys, n.Key) }), nil
}

// TestR_APK_021_ASetupNamesTheDirectoriesOfReadableMembersOnly: the units a setup may name are the index's own of a local repository and
// none of a remote; of the members of a virtual repository without an index only those the caller may read count, and none where the
// question has no answer (Q-APK-37450). A virtual repository with members is test/integration/apkvirtual's. Unit, milliseconds, no data.
func TestR_APK_021_ASetupNamesTheDirectoriesOfReadableMembersOnly(t *testing.T) {
	s := &Server{o: Options{IndexStates: map[string]IndexStateService{"apk": unitsIndex{"edge/testing/x86_64", "x86_64"}}}}
	repo := func(key string, class repository.Class) repository.Repository {
		return repository.Repository{ID: "7", Name: qname.Repo{Project: "web", Key: key}, Class: class, Format: "apk"}
	}
	a, b := repo("a-local", repository.Local), repo("b-local", repository.Local)
	if got := s.setupUnits(t.Context(), nil, a); !slices.Equal(got, []string{"edge/testing/x86_64", "x86_64"}) {
		t.Errorf("a local repository's units are %v", got)
	}
	for _, r := range []repository.Repository{repo("cdn", repository.Remote), repo("all", repository.Virtual)} {
		if got := s.setupUnits(t.Context(), &edge.Access{D: readsSome{}}, r); len(got) != 0 {
			t.Errorf("%s has the units %v, want none", r.Name.Key, got)
		}
	}
	for name, c := range map[string]struct {
		acc  *edge.Access
		want []string
	}{
		"one of two": {&edge.Access{D: readsSome{keys: []string{"b-local"}}}, []string{"b-local"}},
		"none":       {&edge.Access{D: readsSome{}}, nil},
		"no answer":  {&edge.Access{D: readsSome{keys: []string{"a-local"}, err: errors.New("no index")}}, nil},
		"no caller":  {nil, nil},
	} {
		var got []string
		for _, r := range readableOf(t.Context(), c.acc, []repository.Repository{a, b}) {
			got = append(got, r.Name.Key)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// TestR_GENERIC_031_ASetupReadsTheReadableMembersOfItsFormatOnly: of a virtual repository's members a setup reads those of its own format
// that the caller may read, in their order, and none where the caller reads none or nothing answers; a repository of another class has none
// (Q-GENERIC-41860). Unit, milliseconds, no data.
func TestR_GENERIC_031_ASetupReadsTheReadableMembersOfItsFormatOnly(t *testing.T) {
	repo := func(key, format string, class repository.Class) repository.Repository {
		return repository.Repository{Name: qname.Repo{Project: "web", Key: key}, Class: class, Format: format, Config: []byte(`{"key":"` + key + `"}`)}
	}
	members := []repository.Repository{
		repo("files", "generic", repository.Local), repo("sdk", "generic", repository.Remote), repo("npm", "npm", repository.Remote), repo("hidden", "generic", repository.Remote),
	}
	all := repository.Assemble(repo("all", "generic", repository.Virtual), members, nil, 0)
	for _, c := range []struct {
		name string
		acc  *edge.Access
		of   repository.Repository
		want string
	}{
		{"a member the caller may not read, and one of another format", &edge.Access{D: readsSome{keys: []string{"sdk", "npm", "files"}}}, all, `{"key":"files"}{"key":"sdk"}`},
		{"no readable member", &edge.Access{D: readsSome{}}, all, ""},
		{"no answer", &edge.Access{D: readsSome{keys: []string{"sdk"}, err: errors.New("no index")}}, all, ""},
		{"a remote repository", &edge.Access{D: readsSome{keys: []string{"sdk"}}}, members[1], ""},
	} {
		got := ""
		for _, m := range setupMembers(t.Context(), c.acc, c.of) {
			got += string(m.Config)
		}
		if got != c.want {
			t.Errorf("%s: the setup reads %s, want %s", c.name, got, c.want)
		}
	}
}
