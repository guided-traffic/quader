package archtest

import (
	"go/ast"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/packages"
)

var (
	typedOnce sync.Once
	typedPkgs []*packages.Package
	typedErr  error
)

// realTyped is the module's own tree with types, loaded once for every check of the package that needs it: a load costs some seconds,
// and the checks only read it.
func realTyped(t *testing.T) (module string, pkgs []*packages.Package) {
	t.Helper()
	root, module, _ := realTree(t)
	typedOnce.Do(func() { typedPkgs, typedErr = LoadTyped(root) })
	if typedErr != nil {
		t.Fatal(typedErr)
	}
	return module, typedPkgs
}

// untrustedFixture is the fixture module of the checks below, loaded once.
var (
	fixtureOnce sync.Once
	fixturePkgs []*packages.Package
	fixtureErr  error
)

func untrustedFixture(t *testing.T) []*packages.Package {
	t.Helper()
	fixtureOnce.Do(func() { fixturePkgs, fixtureErr = LoadTyped(fixtureDir(t, "untrusted")) })
	if fixtureErr != nil {
		t.Fatal(fixtureErr)
	}
	return fixturePkgs
}

// named renders the violations as "<From> <To>", sorted.
func named(vs []Violation) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, strings.TrimSpace(v.From+" "+v.To))
	}
	slices.Sort(out)
	return out
}

func wantNamed(t *testing.T, vs []Violation, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := named(vs); !slices.Equal(got, want) {
		t.Fatalf("violations:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// R-AUTH-023: a secret a caller presents is compared in constant time or looked up by its SHA-256. The check names every comparison of
// two strings or byte slices, neither a constant, one named like a secret, outside the constant-time functions. Source parse with types
// of the tree, shared with the other typed checks; a fixture module of a few files.
func TestR_AUTH_023_EverySecretIsComparedInConstantTime(t *testing.T) {
	t.Run("R-AUTH-023 the fixture: ==, != and bytes.Equal on a token, a MAC, a hashed token and a derived key are named; constants, "+
		"repository keys, the constant-time functions, tools, test doubles and the allowed are not", func(t *testing.T) {
		allowed := map[string]string{
			"internal/auth/auth.go Allowed": "a signature's name",
			"internal/auth/gone.go Old":     "names nothing any more",
		}
		wantNamed(t, CheckConstantTime("example.test/fix", untrustedFixture(t), allowed),
			"internal/auth/auth.go DerivedKey bytes.Equal key",
			"internal/auth/auth.go Equal == token",
			"internal/auth/auth.go Hashed != token",
			"internal/auth/auth.go MAC bytes.Equal mac",
			"internal/auth/gone.go Old",
		)
	})
	t.Run("R-AUTH-023 the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckConstantTime(module, pkgs, ConstantTimeAllowed))
	})
}

// R-VULN-036: the image analyser is the one process the product starts. The check names every package of the binary but the analyser's
// runner that imports os/exec or calls a function that starts a process. Source parse with types, shared; a fixture module.
func TestR_VULN_036_OnlyTheAnalysersRunnerStartsAProcess(t *testing.T) {
	t.Run("R-VULN-036 the fixture: os/exec and os.StartProcess outside the runner are named, the runner and the tools are not", func(t *testing.T) {
		wantNamed(t, CheckProcesses("example.test/fix", untrustedFixture(t), ProcessStarters),
			"internal/run os/exec",
			"internal/run/run.go os.StartProcess",
		)
	})
	t.Run("R-VULN-036 the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckProcesses(module, pkgs, ProcessStarters))
	})
}

// R-ARCH-028: an archive's entry name or a client's name is never a file-system path. The product writes files in the packages of
// FileWritesAllowed only, each under names it makes itself or its operator gave; a new place that writes a file fails until its names are
// written down there. Source parse with types, shared; a fixture module.
func TestR_ARCH_028_FilesAreWrittenOnlyWhereTheirNamesAreTheProductsOwn(t *testing.T) {
	t.Run("R-ARCH-028 the fixture: os.WriteFile of an entry's name and a write below an os.Root are named, the allowed package, a read, "+
		"tools and test doubles are not, and a stale allowance is", func(t *testing.T) {
		allowed := map[string]string{
			"internal/spool":          "generated names",
			"internal/vuln/imagescan": "digests",
			"internal/gone":           "writes nothing any more",
		}
		wantNamed(t, CheckFileWrites("example.test/fix", untrustedFixture(t), allowed),
			"internal/gone",
			"internal/unpack internal/unpack/unpack.go os.WriteFile",
		)
	})
	t.Run("R-ARCH-028 the fixture: a write below an os.Root is a write", func(t *testing.T) {
		vs := CheckFileWrites("example.test/fix", untrustedFixture(t), map[string]string{
			"internal/spool": "", "internal/vuln/imagescan": "",
		})
		if len(vs) != 1 || vs[0].From != "internal/unpack" {
			t.Fatalf("%v", Strings(vs))
		}
		if !strings.Contains(fileWritesOf(t, "internal/unpack"), "(*os.Root).Create") {
			t.Fatal("the write below an os.Root is not seen")
		}
	})
	t.Run("R-ARCH-028 the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckFileWrites(module, pkgs, FileWritesAllowed))
	})
}

// fileWritesOf lists every file-writing call of the fixture package at rel.
func fileWritesOf(t *testing.T, rel string) string {
	t.Helper()
	var out []string
	for _, p := range untrustedFixture(t) {
		if p.PkgPath != "example.test/fix/"+rel {
			continue
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if w := fileWriter(p, call); w != "" {
						out = append(out, w)
					}
				}
				return true
			})
		}
	}
	return strings.Join(out, " ")
}

// R-MAL-013: no download gate reads a header the client sends. The packages that decide the malware gate, the signature gate, the
// vulnerability block and the delivery rules import neither net/http nor the server's request helpers, so their inputs are the values
// the serve point builds from the item and the caller's subject. The package graph of go list, shared; under a millisecond.
func TestR_MAL_013_NoGateReadsTheClientsRequest(t *testing.T) {
	t.Run("R-MAL-013 the fixture: net/http and the server's helpers in a gate are named, a gate that is gone too", func(t *testing.T) {
		vs := CheckGateImports(mod, []Package{
			pkg("internal/malware/gate", "net/http", "internal/errs"),
			pkg("internal/signatures/gate/store", "internal/httpserver"),
			pkg("internal/vuln/enforce", "internal/api/edge"),
			pkg("internal/formathost", "net/http"), // a serve point, no gate
		}, []string{"internal/malware/gate", "internal/signatures/gate", "internal/vuln/enforce", "internal/remotecuration/rules"})
		wantNamed(t, vs,
			"internal/malware/gate net/http",
			"internal/signatures/gate/store "+mod+"/internal/httpserver",
			"internal/vuln/enforce "+mod+"/internal/api/edge",
			"internal/remotecuration/rules",
		)
	})
	t.Run("R-MAL-013 the current tree", func(t *testing.T) {
		_, module, pkgs := realTree(t)
		wantClean(t, CheckGateImports(module, pkgs, GatePackages))
	})
}

// R-API-030: a template is the code's own text; stored and package content only ever enters one as data. The check names every Parse of
// anything but a constant, an embedded file or a template field of the format contract, every ParseFiles, ParseGlob and ParseFS of a
// file system that is not embedded, and every write of a template field outside the formats. Source parse with types, shared; a fixture
// module.
func TestR_API_030_TemplatesAreParsedFromTheCodesOwnTextOnly(t *testing.T) {
	t.Run("R-API-030 the fixture", func(t *testing.T) {
		vs := CheckTemplates("example.test/fix", untrustedFixture(t))
		wantNamed(t, vs,
			"internal/api/render.go Parse",
			"internal/api/render.go ParseFiles",
			"internal/api/render.go ParseGlob",
			"internal/api/render.go ParseFS",
			"internal/api/render.go internal/formats.GuideSection.Markdown",
		)
	})
	t.Run("R-API-030 the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckTemplates(module, pkgs))
	})
}

// R-ARCH-028: what a foreign document holds is counted before it is taken apart. The check names every Split and SplitAfter at a line's
// end in the formats, their data ports and their host that is not allowed with its reason, and an allowance that names none any more.
// Source parse with types, shared; a fixture module.
func TestR_ARCH_028_AWholeTextIsNotSplitBeforeItIsCounted(t *testing.T) {
	t.Run("R-ARCH-028 the fixture: a split into lines, paragraphs and CRLF lines is named; the Seq forms, SplitN, another separator and "+
		"a package outside the trees are not", func(t *testing.T) {
		allowed := map[string]string{
			"internal/formats/f/split.go Kept": "needs the slice",
			"internal/formats/f/gone.go Old":   "splits nothing any more",
		}
		wantNamed(t, CheckWholeSplits("example.test/fix", untrustedFixture(t), WholeSplitTrees, allowed),
			"internal/formats/f/split.go Lines strings.Split",
			"internal/formats/f/split.go Paragraphs bytes.SplitAfter",
			"internal/formats/f/gone.go Old",
		)
		if vs := CheckWholeSplits("example.test/fix", untrustedFixture(t), []string{"internal/api"}, nil); len(vs) != 0 {
			t.Errorf("outside the trees: %v", Strings(vs))
		}
	})
	t.Run("R-ARCH-028 the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckWholeSplits(module, pkgs, WholeSplitTrees, WholeSplitAllowed))
	})
}
