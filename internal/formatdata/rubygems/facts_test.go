package rubygems

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// specOf is the kept specification of a file of acme 1.0 for platform that requires the Ruby ruby ("" for none) and has the
// dependencies deps, each "type name requirement".
func specOf(t *testing.T, platform, ruby string, deps ...[3]string) []byte {
	t.Helper()
	s := gemfile.Spec{Name: "acme", Version: gemver.MustParse("1.0"), Platform: platform}
	if ruby != "" {
		r, err := gemver.ParseRequirement(ruby, ", ")
		if err != nil {
			t.Fatal(err)
		}
		s.RequiredRuby = r
	}
	for _, d := range deps {
		r, err := gemver.ParseRequirement(d[2], ", ")
		if err != nil {
			t.Fatal(err)
		}
		s.Dependencies = append(s.Dependencies, gemfile.Dependency{Type: d[0], Name: d[1], Requirement: r})
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_GEMS_025_TheDependenciesOfAVersionAreTheRuntimeDependenciesOfItsFiles: a version's rows are the runtime dependencies of all its
// live files, each once, with the requirement as a gemspec writes it; a development dependency and a name RubyGems refuses are none.
func TestR_GEMS_025_TheDependenciesOfAVersionAreTheRuntimeDependenciesOfItsFiles(t *testing.T) {
	ruby := specOf(t, "ruby", "",
		[3]string{gemfile.Runtime, "racc", "~> 1.4"},
		[3]string{gemfile.Development, "rake", ">= 13"},
		[3]string{gemfile.Runtime, "mini_portile2", "~> 2.8.2"})
	native := specOf(t, "x86_64-linux", "",
		[3]string{gemfile.Runtime, "racc", "~> 1.4"},
		[3]string{gemfile.Runtime, "Bad Name", ">= 0"},
		[3]string{gemfile.Runtime, "json", ""})
	got := Dependencies([][]byte{ruby, native, []byte("not json")})
	want := []dependents.Dependency{
		{Name: "racc", Kind: "runtime", Range: "~> 1.4"},
		{Name: "mini_portile2", Kind: "runtime", Range: "~> 2.8.2"},
		{Name: "json", Kind: "runtime", Range: ">= 0"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Dependencies = %v, want %v", got, want)
	}
	if got := Dependencies(nil); got != nil {
		t.Errorf("no files: %v", got)
	}
}

// TestR_VULN_038_AGemVersionDeclaresTheRubyOfItsFiles: the runtime a gem version declares is each file's required_ruby_version, one need
// per distinct requirement; a version one of whose files runs on any Ruby declares none, and so does one with more needs than the table
// keeps.
func TestR_VULN_038_AGemVersionDeclaresTheRubyOfItsFiles(t *testing.T) {
	need := func(declared ...string) []runtimes.Need {
		out := make([]runtimes.Need, len(declared))
		for i, d := range declared {
			out[i] = runtimes.Need{Product: "ruby", Declared: d}
		}
		return out
	}
	span := ">= 2.7, < 3.4"
	for _, c := range []struct {
		name  string
		specs [][]byte
		want  []runtimes.Need
	}{
		{"one file", [][]byte{specOf(t, "ruby", ">= 3.1")}, need(">= 3.1")},
		{"two platforms, one requirement", [][]byte{specOf(t, "ruby", span), specOf(t, "x86_64-linux", span)}, need(span)},
		{"two requirements", [][]byte{specOf(t, "ruby", ">= 3.1"), specOf(t, "x64-mingw-ucrt", "~> 3.3")}, need(">= 3.1", "~> 3.3")},
		{"no requirement", [][]byte{specOf(t, "ruby", "")}, nil},
		{"the default", [][]byte{specOf(t, "ruby", ">= 0")}, nil},
		{"one file on any Ruby", [][]byte{specOf(t, "x86_64-linux", "~> 2.7"), specOf(t, "ruby", "")}, nil},
		{"no specification", nil, nil},
	} {
		if got := Runtimes(c.specs); !slices.Equal(got, c.want) {
			t.Errorf("%s: Runtimes = %v, want %v", c.name, got, c.want)
		}
	}
	many := make([][]byte, 0, maxNeeds+1)
	for i := range maxNeeds + 1 {
		many = append(many, specOf(t, fmt.Sprintf("x86_64-linux-%d", i), fmt.Sprintf(">= 3.%d", i)))
	}
	if got := Runtimes(many); got != nil {
		t.Errorf("more needs than the table keeps: %v", got)
	}
}
