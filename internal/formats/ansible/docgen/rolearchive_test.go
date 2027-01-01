package docgen

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

type roleFile struct{ path, body string }

func readRole(files ...roleFile) rows.RoleArchive {
	r := NewRoleArchiveReader(context.Background())
	for _, f := range files {
		if r.Wants(f.path, int64(len(f.body))) {
			r.Take(f.path, []byte(f.body))
		}
	}
	out, err := r.Facts()
	if err != nil {
		panic(err)
	}
	return out
}

const roleMeta = `---
galaxy_info:
  author: acme
  license: license (BSD, MIT)
  min_ansible_version: 2.10
  platforms:
    - name: Debian
      versions: [bookworm, trixie]
    - name: EL
      versions:
        - all
        - 9
    - Fedora
dependencies: []
`

const roleSpecs = `---
argument_specs:
  main:
    short_description: Install the agent
    description: Installs and starts it.
    options:
      agent_tls:
        type: dict
        options:
          protocols: {type: list, elements: str, default: [TLSv1.3]}
  remove:
    short_description: Remove it again
`

// The facts of a role's archive, wherever its directory lies and whichever way the specs are spelled.
func TestR_ANS_056_ARoleArchiveNamesItsFacts(t *testing.T) {
	platforms := []rows.RolePlatform{{Name: "Debian", Versions: []string{"bookworm", "trixie"}}, {Name: "EL", Versions: []string{"all", "9"}}, {Name: "Fedora"}}
	for name, files := range map[string][]roleFile{
		"below a directory":         {{"ansible-role-agent-1.0/meta/main.yml", roleMeta}, {"ansible-role-agent-1.0/meta/argument_specs.yml", roleSpecs}},
		"at the root":               {{"./meta/argument_specs.yaml", roleSpecs}, {"./meta/main.yaml", roleMeta}},
		"in one file":               {{"r/meta/main.yml", roleMeta + strings.TrimPrefix(roleSpecs, "---\n")}},
		"a role below it comes 1st": {{"r/molecule/x/meta/main.yml", "galaxy_info: {license: other}"}, {"r/meta/main.yml", roleMeta}, {"r/meta/argument_specs.yml", roleSpecs}, {"r/tests/y/meta/argument_specs.yml", "argument_specs: {}"}},
	} {
		t.Run(name, func(t *testing.T) {
			a := readRole(files...)
			if a.Generator != Version || a.MinAnsibleVersion != "2.10" || !reflect.DeepEqual(a.Licenses, []string{"license (BSD, MIT)"}) || !reflect.DeepEqual(a.Platforms, platforms) {
				t.Errorf("facts = %+v", a)
			}
			var doc struct {
				Doc struct {
					EntryPoints []struct {
						Name    string `json:"name"`
						Options []struct {
							Name       string `json:"name"`
							Suboptions []struct{ Name string }
						} `json:"options"`
					} `json:"entry_points"`
				} `json:"doc"`
			}
			if err := json.Unmarshal(a.EntryPoints, &doc); err != nil {
				t.Fatal(err)
			}
			eps := doc.Doc.EntryPoints
			if len(eps) != 2 || eps[0].Name != "main" || eps[1].Name != "remove" || len(eps[0].Options) != 1 || eps[0].Options[0].Suboptions[0].Name != "protocols" {
				t.Errorf("entry points = %s", a.EntryPoints)
			}
			if a.ShortDescription != "Install the agent" || !strings.Contains(a.SearchText, "protocols") {
				t.Errorf("short %q, search %q", a.ShortDescription, a.SearchText)
			}
		})
	}
}

// A fact that is not there, cannot be read or passes its bound is left out; the others stay.
func TestR_ANS_056_ARoleArchivesFactsAreBounded(t *testing.T) {
	many := func(n int, line string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, line, i)
		}
		return b.String()
	}
	for name, tc := range map[string]struct {
		files []roleFile
		check func(rows.RoleArchive) bool
	}{
		"nothing named": {
			[]roleFile{{"r/meta/main.yml", "galaxy_info:\n  platforms: []\n  license:\n  min_ansible_version: ''\n"}},
			func(a rows.RoleArchive) bool { return reflect.DeepEqual(a, rows.RoleArchive{Generator: Version}) },
		},
		"no meta": {nil, func(a rows.RoleArchive) bool { return reflect.DeepEqual(a, rows.RoleArchive{Generator: Version}) }},
		"specs refused": {
			[]roleFile{{"r/meta/main.yml", roleMeta}, {"r/meta/argument_specs.yml", "argument_specs: !!python/none x"}},
			func(a rows.RoleArchive) bool {
				return a.EntryPoints == nil && a.MinAnsibleVersion == "2.10" && a.Refused == CodeYAMLRefused
			},
		},
		"meta refused": {
			[]roleFile{{"r/meta/main.yml", "galaxy_info: [\n"}, {"r/meta/argument_specs.yml", roleSpecs}},
			func(a rows.RoleArchive) bool { return a.EntryPoints != nil && a.Licenses == nil && a.Refused == "" },
		},
		"a file past its bound hides the ones behind it": {
			[]roleFile{{"r/meta/argument_specs.yml", strings.Repeat("#", 512<<10+1)}, {"r/meta/argument_specs.json", `{"argument_specs":{"main":{}}}`}, {"r/meta/main.yml", roleMeta}},
			func(a rows.RoleArchive) bool {
				return a.EntryPoints == nil && a.MinAnsibleVersion == "2.10" && a.Refused == CodeFileTooLarge
			},
		},
		"meta refused that names no specs": {
			[]roleFile{{"r/meta/main.yml", "galaxy_info: [\n"}},
			func(a rows.RoleArchive) bool { return reflect.DeepEqual(a, rows.RoleArchive{Generator: Version}) },
		},
		"lists keep their first entries": {
			[]roleFile{{"r/meta/main.yml", "galaxy_info:\n  license:\n" + many(20, "    - L%d\n") + "  platforms:\n" + many(100, "    - name: P%d\n      versions: ["+strings.Repeat("a,", 40)+"b]\n")}},
			func(a rows.RoleArchive) bool {
				return len(a.Licenses) == 8 && len(a.Platforms) == 64 && len(a.Platforms[63].Versions) == 32
			},
		},
		"a text past its bound is no fact": {
			[]roleFile{{"r/meta/main.yml", "galaxy_info:\n  min_ansible_version: '" + strings.Repeat("9", 65) + "'\n  license: [" + strings.Repeat("x", 257) + ", MIT, \"a\\nb\"]\n  platforms: [{name: " + strings.Repeat("p", 65) + "}, {versions: [1]}, 7]\n"}},
			func(a rows.RoleArchive) bool {
				return a.MinAnsibleVersion == "" && reflect.DeepEqual(a.Licenses, []string{"MIT"}) && reflect.DeepEqual(a.Platforms, []rows.RolePlatform{{Name: "7"}})
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if a := readRole(tc.files...); !tc.check(a) {
				t.Errorf("facts = %+v", a)
			}
		})
	}
}

// The text of the argument specs is bounded with every alias in it counted as the copy it stands for.
func TestR_ANS_052_TheTextOfExpandedArgumentSpecsIsBounded(t *testing.T) {
	specs := func(n int) string {
		return "x: &x " + strings.Repeat("a", 64<<10) + "\nargument_specs:\n  main:\n    description: [" + strings.TrimSuffix(strings.Repeat("*x, ", n), ", ") + "]\n"
	}
	if a := readRole(roleFile{"r/meta/argument_specs.yml", specs(4)}); a.EntryPoints == nil {
		t.Error("specs within the bound are not read")
	}
	if _, err := newRoom(context.Background()).parseYAMLExpanded(specs(32)); err == nil {
		t.Error("specs past the bound are expanded")
	}
}
