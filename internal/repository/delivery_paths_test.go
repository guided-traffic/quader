package repository

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// TestR_CUR_001_AFormatWithoutPackageNamesDecidesByPath holds the rules of a remote of a format without package names to the table of
// R-GENERIC-024 (R-CUR-001, Q-REPO-545): a section's pattern is a path pattern of R-AUTHZ-005, matched on the canonical path with the
// one matcher, a block wins among the sections, and the mode decides a path no section matches. A package or version rule does not
// compile there, and the refusal names the path and no place to ask.
func TestR_CUR_001_AFormatWithoutPackageNamesDecidesByPath(t *testing.T) {
	cat := catalog.NewRegistry()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "pathfmt", Classes: []catalog.Class{catalog.Local, catalog.Remote}, Layout: "pathfmt", ProtocolBasePath: catalog.FilesBasePath,
		PatternSubject: catalog.SubjectPath,
	}})
	canon := DeliveryCanon(cat, "pathfmt")
	if !canon.Paths || DeliveryCanon(cat, "unknown").Paths {
		t.Fatalf("Paths = %v for a format without package names, %v for one the catalog does not know", canon.Paths, DeliveryCanon(cat, "unknown").Paths)
	}
	const ok, refused = "delivered", "refused"
	paths := []string{"v1.2/tool.tar.gz", "v1.2/tool.tar.gz.sha256", "nightly/tool.tar.gz", "v1.2/sub/deep.bin", "tool.tar.gz"}
	for _, c := range []struct {
		name  string
		mode  rc.Mode
		rules []rules.Rule
		want  []string
	}{
		{"no rule", rc.AllExceptBlocked, nil, []string{ok, ok, ok, ok, ok}},
		{"section nightly/** block", rc.AllExceptBlocked, []rules.Rule{section("nightly/**", rc.Block)}, []string{ok, ok, refused, ok, ok}},
		{"section v*/** allow in onlyAllowed", rc.OnlyAllowed, []rules.Rule{section("v*/**", rc.Allow)}, []string{ok, ok, refused, ok, refused}},
		// A path pattern's * stays within a segment: *.gz matches no file in a folder.
		{"section *.gz block", rc.AllExceptBlocked, []rules.Rule{section("*.gz", rc.Block)}, []string{ok, ok, ok, ok, refused}},
		{
			"a block wins over an allow of the same path", rc.OnlyAllowed,
			[]rules.Rule{section("v*/**", rc.Allow), section("v1.2/sub/**", rc.Block)},
			[]string{ok, ok, refused, refused, refused},
		},
		{"onlyAllowed without a rule", rc.OnlyAllowed, nil, []string{refused, refused, refused, refused, refused}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, err := WithRules(Repository{Class: Remote, Format: "pathfmt"}, c.mode, c.rules, canon)
			if err != nil {
				t.Fatal(err)
			}
			set := r.Delivery()
			if !set.ByPath() && set != nil {
				t.Fatal("the set of a format without package names does not decide by path")
			}
			for i, p := range paths {
				got := refused
				if set.Path(p).Delivered {
					got = ok
				}
				if got != c.want[i] {
					t.Errorf("%s is %s, want %s (%+v)", p, got, c.want[i], set.Path(p))
				}
			}
		})
	}
	t.Run("a package or a version rule does not compile", func(t *testing.T) {
		for _, r := range []rules.Rule{{Kind: rc.KindPackage, Name: "tool", Effect: rc.Allow}, {Kind: rc.KindVersion, Name: "tool", Version: "1", Effect: rc.Block}} {
			if _, err := WithRules(Repository{Class: Remote, Format: "pathfmt"}, rc.AllExceptBlocked, []rules.Rule{r}, canon); err == nil {
				t.Errorf("a %s rule compiled for a format without package names", r.Kind)
			}
		}
	})
	t.Run("the refusal names the path and no place to ask", func(t *testing.T) {
		rf := &rules.Refusal{Repo: qname.Repo{Project: "it", Key: "files"}, Reason: rc.ReasonNotAllowed, Kind: rules.KindArtifact, Path: "nightly/tool.tar.gz"}
		text := rf.Text("https://quader.example")
		if text != "nightly/tool.tar.gz is not allowed in it/files: this repository delivers only what is allowed." || strings.Contains(text, "Ask") {
			t.Errorf("text = %q", text)
		}
	})
}

func section(pattern string, e rc.Effect) rules.Rule {
	return rules.Rule{Kind: rc.KindSection, Pattern: pattern, Effect: e}
}
