package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// R-ARCH-028: every format's kit test runs in make test-kit-bounds, without the race detector, so its time bounds are held for the
// code as it ships (Q-ARCH-1396). The fixture's sources (a few lines each) name a kit test the pattern does not select, one behind an
// alias import, a call from a helper, a kit test outside the target's packages and a pattern that selects subtests, and pass both
// names the pattern selects, the kit's own package, a dot import and a file that only names the kit's package. The current tree reads
// the Makefile and every test file that names formattest: 0.3 to 0.9 s.
func TestR_ARCH_028_EveryFormatsKitTestRunsInTheKitsTimeBounds(t *testing.T) {
	const (
		imp = "import (\n\t\"testing\"\n\tformattest \"example.test/fix/internal/formats/formattest\"\n)\n"
		run = `TestR_ARCH_010|_Conformance$`
	)
	src := map[string]string{
		"internal/formats/a/conformance_test.go": "package a\n" + imp +
			"func TestR_ARCH_010_Conformance(t *testing.T) { formattest.Run(t, nil, fx()) }\n",
		"internal/formats/b/conformance_test.go": "package b\n" + imp +
			"func TestR_B_001_Conformance(t *testing.T) { t.Run(\"local\", func(t *testing.T) { formattest.Run(t, nil, fx()) }) }\n",
		"internal/formats/c/kit_test.go": "package c\n" + imp +
			"func TestR_C_001_TheKit(t *testing.T) { formattest.Run(t, nil, fx()) }\n",
		"internal/formats/d/kit_test.go": "package d\nimport (\n\t\"testing\"\n\tft \"example.test/fix/internal/formats/formattest\"\n)\n" +
			"func TestR_D_001_Kit(t *testing.T) { ft.Run(t, nil, fx()) }\n",
		"internal/formats/e/kit_test.go": "package e\n" + imp +
			"func runKit(t *testing.T) { formattest.Run(t, nil, fx()) }\nfunc TestR_ARCH_010_Conformance(t *testing.T) { runKit(t) }\n",
		"internal/formats/f/dot_test.go": "package f\nimport (\n\t\"testing\"\n\t. \"example.test/fix/internal/formats/formattest\"\n)\n" +
			"func TestR_F_002_Conformance(t *testing.T) { Run(t, nil, fx()) }\n",
		"internal/formats/formattest/own_test.go": "package formattest\nimport \"testing\"\n" +
			"func TestR_ARCH_010_KitSkips(t *testing.T) { Run(t, nil, Fixture{}) }\n",
		"internal/formats/g/fuzz_test.go": "package g\n" + imp +
			"func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, nil) }\n",
		"internal/other/conformance_test.go": "package other\n" + imp +
			"func TestR_ARCH_010_Conformance(t *testing.T) { formattest.Run(t, nil, fx()) }\n",
	}
	var tests []KitTest
	for file, s := range src {
		found, err := kitTestsIn(file, []byte(s))
		if err != nil {
			t.Fatal(err)
		}
		tests = append(tests, found...)
	}

	t.Run("the fixture", func(t *testing.T) {
		if len(tests) != 8 {
			t.Fatalf("found %d kit tests, want the 8 calls of Run: %v", len(tests), tests)
		}
		var got []string
		for _, v := range CheckKitBounds(tests, run, []string{"./internal/formats/..."}) {
			if v.Rule != kitBoundsRule {
				t.Errorf("violation %s", v)
			}
			got = append(got, v.From+" "+v.To)
		}
		want := []string{
			"internal/formats/c/kit_test.go TestR_C_001_TheKit", "internal/formats/d/kit_test.go TestR_D_001_Kit",
			"internal/formats/e/kit_test.go runKit", "internal/other/conformance_test.go TestR_ARCH_010_Conformance",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("violations:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("a pattern that selects subtests is named", func(t *testing.T) {
		vs := CheckKitBounds(tests, `TestR_ARCH_010/check 6`, []string{"./internal/formats/..."})
		if len(vs) != 1 || vs[0].From != "Makefile" {
			t.Fatalf("want the Makefile's pattern named, got %v", Strings(vs))
		}
	})
	t.Run("the Makefile's go test line", func(t *testing.T) {
		mk := "x: y\n\tgo test ./...\n\ntest-kit-bounds: ## the bounds\n\t$(UNIT_ENV) CGO_ENABLED=0 go test -trimpath -count=1 -run 'A|B$$' ./internal/formats/... ./cmd/x\n"
		r, pkgs, err := KitBoundsRun([]byte(mk))
		if err != nil || r != "A|B$" || strings.Join(pkgs, " ") != "./internal/formats/... ./cmd/x" {
			t.Fatalf("read %q %v %v", r, pkgs, err)
		}
		if _, _, err := KitBoundsRun([]byte("test-kit-bounds:\n\tgo test ./...\n")); err == nil {
			t.Fatal("a go test line without -run must fail")
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		mk, err := os.ReadFile(filepath.Join(root, "Makefile"))
		if err != nil {
			t.Fatal(err)
		}
		r, pkgs, err := KitBoundsRun(mk)
		if err != nil {
			t.Fatal(err)
		}
		kits, err := KitTests(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(kits) < 20 {
			t.Fatalf("found %d kit tests, fewer than the formats that run the kit: %v", len(kits), kits)
		}
		wantClean(t, CheckKitBounds(kits, r, pkgs))
	})
}
