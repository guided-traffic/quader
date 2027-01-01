package report

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// readsAll is a ReadScope that reads every repository whole.
type readsAll struct{}

func (readsAll) Shape(qname.Repo) authz.ReadShape            { return authz.ReadAll }
func (readsAll) MayRead(qname.Repo, string, string) bool     { return true }
func (readsAll) MayReadWiki(qname.Repo, string, string) bool { return true }

// withholdFixture is a report over npm-remote (21, remote), npm-local (22, local) and oci-remote (23, remote) whose requests' examinations
// withhold, in npm-remote, the package "whole" (its one stored version is not delivered) and the version 2.0.0-RC.1 of "part", stored in
// two spellings (1.0.0 is delivered), and in oci-remote the tag "rc" of "app" ("latest" is delivered). asked records the repositories the reader was asked for.
func withholdFixture(asked *[]int64, readErr error) (*Service, *Snapshot) {
	repos := []repository.Repository{
		{ID: "21", Name: qr("npm-remote"), Class: repository.Remote, Format: "npm"},
		{ID: "22", Name: qr("npm-local"), Class: repository.Local, Format: "npm"},
		{ID: "23", Name: qr("oci-remote"), Class: repository.Remote, Format: "oci"},
	}
	delivered := map[string]bool{"part 1.0.0": true, "app latest": true}
	deliver := func(name, version string) bool { return delivered[name+" "+version] }
	reader := func(_ context.Context, ids []int64) (map[int64]rc.Withheld, error) {
		*asked = append(*asked, ids...)
		if readErr != nil {
			return nil, readErr
		}
		return map[int64]rc.Withheld{
			21: rc.NewWithheld([]string{"whole", "part"}, map[string][]string{"whole": {"1.0.0"}, "part": {"1.0.0", "2.0.0-RC.1", "2.0.0-rc.1"}}, deliver),
			23: rc.NewWithheld([]string{"app"}, map[string][]string{"app": {"latest", "rc"}}, deliver),
		}, nil
	}
	return &Service{cfg: Config{MaxScopeRows: 1000}, withheld: reader}, newSnapshot(repos)
}

// digestsOf answers the manifest only the tag rc of app stands for.
func digestsOf(calls *int) imageDigests {
	return func(_ context.Context, repoID int64, tags []store.NameVersion) ([]store.NameVersion, error) {
		*calls++
		if repoID != 23 || !slices.Equal(tags, []store.NameVersion{{Name: "app", Version: "rc"}}) {
			return nil, errors.New("asked for the digests of other tags")
		}
		return []store.NameVersion{{Name: "app", Version: "sha256:abc"}}, nil
	}
}

// TestR_VULN_019_TheFindingsOfAnExaminationAreTheDecidersAlone: the scope of a findings list, count, grade and export takes away what a
// request's examination withholds from a caller who does not decide the remote's requests (remote-curation.md R-CUR-015, Q-CUR-283), read
// by the package view's reader for the remotes the caller reads: a package withheld whole by its name, a withheld version by its name and
// each stored spelling of the version (the statements compare exactly, R-HA-013), and of an image the manifest only withheld tags stand for. A decider of the remote, the anonymous subject and a
// report without a reader are told apart; a package view loses the withheld version as a holder. Milliseconds, no database.
func TestR_VULN_019_TheFindingsOfAnExaminationAreTheDecidersAlone(t *testing.T) {
	cands := []store.Candidate{
		{RepoID: 21, Package: "part", Version: "1.0.0"},
		{RepoID: 21, Package: "part", Version: "2.0.0-RC.1"},
		{RepoID: 22, Package: "part", Version: "2.0.0-RC.1"},
		{RepoID: 21, Package: "whole", Version: "1.0.0"},
	}
	scope := func(t *testing.T, c Caller, withWhole bool, readErr error) (Scope, []int64, int, error) {
		t.Helper()
		var asked []int64
		var calls int
		s, sn := withholdFixture(&asked, readErr)
		c.Reads = readsAll{}
		sc, err := s.build(sn, c, nil, withWhole, func([]int64, int) ([]store.Candidate, error) { return cands, nil }, nil)
		if err != nil {
			t.Fatal(err)
		}
		err = s.withhold(context.Background(), &sc, c, digestsOf(&calls), nil)
		return sc, asked, calls, err
	}
	wantRows := []string{"21\x1fpart\x1f2.0.0-RC.1", "21\x1fpart\x1f2.0.0-rc.1", "23\x1fapp\x1frc", "23\x1fapp\x1fsha256:abc"}

	t.Run("R-VULN-019 a reader who decides nothing reads no finding of what the examinations withhold", func(t *testing.T) {
		sc, asked, calls, err := scope(t, Caller{}, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(asked, []int64{21, 23}) {
			t.Errorf("the reader was asked for %v, want the two remotes only", asked)
		}
		if !slices.Equal(sc.WithheldPackages, []string{"21\x1fwhole"}) {
			t.Errorf("withheld packages %q, want the package withheld whole", sc.WithheldPackages)
		}
		if !slices.Equal(sc.WithheldRows, wantRows) {
			t.Errorf("withheld rows %q, want %q", sc.WithheldRows, wantRows)
		}
		if calls != 1 {
			t.Errorf("the digests were read %d times, want once for the image remote", calls)
		}
		if len(sc.Whole) != 3 {
			t.Errorf("whole %v: the withholding takes away in the statements, it does not change what is read whole", sc.Whole)
		}
	})
	t.Run("R-VULN-019 a decider of npm-remote reads its findings, not those oci-remote withholds", func(t *testing.T) {
		sc, asked, _, err := scope(t, Caller{Decides: func(id int64) bool { return id == 21 }}, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(asked, []int64{23}) || len(sc.WithheldPackages) != 0 || !slices.Equal(sc.WithheldRows, wantRows[2:]) {
			t.Errorf("asked %v, packages %q, rows %q", asked, sc.WithheldPackages, sc.WithheldRows)
		}
	})
	t.Run("R-VULN-019 an administrator decides every remote and the reader is not asked", func(t *testing.T) {
		sc, asked, calls, err := scope(t, Caller{Decides: func(int64) bool { return true }}, false, nil)
		if err != nil || len(asked) != 0 || calls != 0 || len(sc.WithheldRows)+len(sc.WithheldPackages) != 0 {
			t.Errorf("asked %v, digests %d, scope %+v, err %v", asked, calls, sc.Scope, err)
		}
	})
	t.Run("R-VULN-019 the anonymous subject decides nothing", func(t *testing.T) {
		sc, _, _, err := scope(t, Caller{Anonymous: true, Decides: func(int64) bool { return true }}, false, nil)
		if err != nil || !slices.Equal(sc.WithheldRows, wantRows) || len(sc.WithheldPackages) != 1 {
			t.Errorf("scope %+v, err %v", sc.Scope, err)
		}
	})
	t.Run("R-VULN-019 a package view loses the withheld versions as holders, not the same version of another repository", func(t *testing.T) {
		sc, _, _, err := scope(t, Caller{}, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := []store.Candidate{{RepoID: 21, Package: "part", Version: "1.0.0"}, {RepoID: 22, Package: "part", Version: "2.0.0-RC.1"}}
		if !slices.Equal(sc.Holders, want) {
			t.Errorf("holders %+v, want %+v", sc.Holders, want)
		}
	})
	t.Run("R-VULN-019 a report without the reader withholds nothing, and a reader's error fails the scope", func(t *testing.T) {
		var asked []int64
		s, sn := withholdFixture(&asked, nil)
		s.withheld = nil
		sc := Scope{snap: sn, Readable: []int64{21, 22, 23}, Holders: cands}
		if err := s.withhold(context.Background(), &sc, Caller{}, nil, nil); err != nil || len(sc.Holders) != len(cands) || len(sc.WithheldRows) != 0 {
			t.Errorf("scope %+v, err %v", sc, err)
		}
		if _, _, _, err := scope(t, Caller{}, false, errors.New("down")); err == nil {
			t.Error("a reader's error was swallowed: the list would show what it withholds")
		}
	})
}

// acmeClaimed is a claim of @acme/* that a pin rule of npm-pins leaves @acme/pinned to the remote of. asked are the remotes it was asked for.
type acmeClaimed struct {
	asked []string
	err   error
}

func (c *acmeClaimed) RefusedNames(_ context.Context, remote repository.Repository, through []repository.Repository) (repository.RefusedNames, error) {
	c.asked = append(c.asked, remote.Name.Key)
	factor := []rowfilter.Set{{NameExclude: "^@acme/"}}
	if slices.ContainsFunc(through, func(v repository.Repository) bool { return v.Name == qr("npm-pins") }) {
		factor = append(factor, rowfilter.Set{NameInclude: "^@acme/pinned$"})
	}
	return repository.RefusedNames{Factors: [][]rowfilter.Set{factor}, Prefixes: []repository.NameRange{{Low: "@acme/", High: "@acme0"}}}, c.err
}

// TestR_VULN_019_AClaimedNameOfARemoteIsWithheld: of a name a global claim covers, the scope of a findings list, count, grade and export
// takes away what the remote stored, and a package view its versions as holders, by the rule of the package view
// (repositories-and-proxy.md R-REPO-023, Q-REPO-18850): from every caller who does not decide the remote, but for the name a pin rule of
// a virtual repository the caller reads leaves to it. A local repository's name stays. Milliseconds, no database.
func TestR_VULN_019_AClaimedNameOfARemoteIsWithheld(t *testing.T) {
	npm := func(id, key string, class repository.Class) repository.Repository {
		return repository.Repository{ID: id, Name: qr(key), Class: class, Format: "npm"}
	}
	remote, local := npm("21", "npm-remote", repository.Remote), npm("22", "npm-local", repository.Local)
	pins := repository.Assemble(npm("30", "npm-pins", repository.Virtual), []repository.Repository{remote}, nil, 0)
	sn := newSnapshot([]repository.Repository{remote, local, pins})
	var stored []store.Candidate
	var pairs []store.Pair
	for _, id := range []int64{21, 22} {
		for _, n := range []string{"@acme/pinned", "@acme/x", "free"} {
			stored = append(stored, store.Candidate{RepoID: id, Package: n, Version: "1.0.0"})
		}
	}
	for _, n := range []string{"@acme/pinned", "@acme/x", "@acmes"} {
		pairs = append(pairs, store.Pair{RepoID: 21, Package: n})
	}
	const x, pinned = "21\x1f@acme/x", "21\x1f@acme/pinned"
	manages := func(int64) bool { return true }
	for name, c := range map[string]struct {
		caller Caller
		want   []string
		asked  int
	}{
		"R-VULN-019 a reader of the remote":                                  {Caller{}, []string{pinned, x}, 1},
		"R-VULN-019 a reader of the virtual repository that pins the name":   {Caller{VirtualReadable: []int64{30}}, []string{x}, 1},
		"R-VULN-019 who manages the remote reads all":                        {Caller{Decides: manages}, nil, 0},
		"R-VULN-019 the anonymous caller manages nothing":                    {Caller{Anonymous: true, Decides: manages}, []string{pinned, x}, 1},
		"R-VULN-019 an anonymous reader of the virtual repository that pins": {Caller{Anonymous: true, VirtualReadable: []int64{30}}, []string{x}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			claims := &acmeClaimed{}
			s := &Service{cfg: Config{MaxScopeRows: 1000}, claims: claims}
			c.caller.Reads = readsAll{}
			sc, err := s.build(sn, c.caller, nil, true, func([]int64, int) ([]store.Candidate, error) { return stored, nil }, nil)
			if err != nil {
				t.Fatal(err)
			}
			err = s.withhold(context.Background(), &sc, c.caller, nil, func(_ context.Context, refused map[int64]repository.RefusedNames) ([]store.Pair, error) {
				if len(refused) != 1 {
					t.Errorf("the packages of %d repositories were asked for, want the remote's", len(refused))
				}
				return pairs, nil
			})
			if err != nil || !slices.Equal(sc.WithheldPackages, c.want) || len(sc.WithheldRows) != 0 {
				t.Errorf("withheld packages %q, rows %q, err %v, want %q", sc.WithheldPackages, sc.WithheldRows, err, c.want)
			}
			if len(claims.asked) != c.asked {
				t.Errorf("the claims were asked for %v, want %d remotes", claims.asked, c.asked)
			}
			var gone []string
			for _, h := range stored {
				if !slices.Contains(sc.Holders, h) {
					gone = append(gone, store.PackageEntry(h.RepoID, h.Package))
				}
			}
			if !slices.Equal(gone, c.want) {
				t.Errorf("the package view lost the holders %q, want %q", gone, c.want)
			}
		})
	}
	t.Run("R-VULN-019 a finding's page names the virtual repositories that do not refuse its package's name", func(t *testing.T) {
		plain := repository.Assemble(npm("31", "npm-plain", repository.Virtual), []repository.Repository{remote, local}, nil, 0)
		s := &Service{claims: &acmeClaimed{}}
		sc := Scope{snap: newSnapshot([]repository.Repository{remote, local, pins, plain}), virtual: map[int64]bool{30: true, 31: true}}
		for _, c := range []struct {
			repo int64
			name string
			want []qname.Repo
		}{
			{21, "@acme/x", nil},
			{21, "@acme/pinned", []qname.Repo{qr("npm-pins")}},
			{21, "free", []qname.Repo{qr("npm-pins"), qr("npm-plain")}},
			{22, "@acme/x", []qname.Repo{qr("npm-plain")}},
		} {
			if got, err := s.virtualsOf(context.Background(), sc, c.repo, c.name); err != nil || !slices.Equal(got, c.want) {
				t.Errorf("%s of %d is shown in %v, %v, want %v", c.name, c.repo, got, err, c.want)
			}
		}
		s.claims = &acmeClaimed{err: errors.New("down")}
		if _, err := s.virtualsOf(context.Background(), sc, 21, "@acme/x"); err == nil {
			t.Error("the error was swallowed: the page would name a repository that refuses the package")
		}
	})
	t.Run("R-VULN-019 claims that cannot be read fail the scope", func(t *testing.T) {
		s := &Service{claims: &acmeClaimed{err: errors.New("down")}}
		if err := s.withhold(context.Background(), &Scope{snap: sn, Readable: []int64{21}}, Caller{}, nil, nil); err == nil {
			t.Error("the error was swallowed: the list would show a claimed name")
		}
	})
}
