package main

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

// TestFixtures runs every case of testdata/*.txtar: the files under in/ are a module, the move of args (or the path rewrite
// with -paths) is applied, and the module must equal the files under out/, build and vet clean (unless the case lists the
// problems it reports, which a hand edit fixes) and stay as it is on a second run.
func TestFixtures(t *testing.T) {
	cases, err := filepath.Glob("testdata/*.txtar")
	if err != nil || len(cases) == 0 {
		t.Fatalf("no cases: %v", err)
	}
	for _, c := range cases {
		t.Run(strings.TrimSuffix(filepath.Base(c), ".txtar"), func(t *testing.T) {
			t.Parallel()
			ar, err := txtar.ParseFile(c)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			want := map[string]string{}
			var args, problems string
			for _, f := range ar.Files {
				switch {
				case f.Name == "args":
					args = string(f.Data)
				case f.Name == "problems":
					problems = string(f.Data)
				case strings.HasPrefix(f.Name, "in/"):
					p := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(f.Name, "in/")))
					if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(p, f.Data, 0o644); err != nil {
						t.Fatal(err)
					}
				case strings.HasPrefix(f.Name, "out/"):
					want[strings.TrimPrefix(f.Name, "out/")] = string(f.Data)
				}
			}
			m, paths := parseArgs(t, args)
			apply := func() string {
				var out bytes.Buffer
				if paths {
					err = rewritePaths(dir, "example.com/m", m, &out)
				} else {
					err = run(dir, "example.com/m", m, &out)
				}
				if err != nil {
					t.Fatalf("%v\n%s", err, out.String())
				}
				return out.String()
			}
			report := apply()
			var got []string
			for _, line := range strings.Split(report, "\n") {
				if p, ok := strings.CutPrefix(line, "  needs a hand edit: "); ok {
					got = append(got, p)
				}
			}
			if g := strings.Join(got, "\n"); g != strings.TrimSpace(problems) {
				t.Fatalf("problems:\n%s\nwant:\n%s", g, strings.TrimSpace(problems))
			}
			if problems != "" {
				return
			}
			first := tree(t, dir)
			for name, w := range want {
				if first[name] != w {
					t.Errorf("%s:\n%s\nwant:\n%s", name, first[name], w)
				}
			}
			for name := range first {
				if _, ok := want[name]; !ok {
					t.Errorf("%s is not in out/", name)
				}
			}
			if !paths {
				for _, args := range [][]string{{"build", "./..."}, {"vet", "./..."}} {
					cmd := exec.Command("go", args...)
					cmd.Dir = dir
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("go %v: %v\n%s", args, err, out)
					}
				}
			}
			apply()
			second := tree(t, dir)
			for name, data := range second {
				if first[name] != data {
					t.Errorf("a second run changed %s", name)
				}
			}
		})
	}
}

func parseArgs(t *testing.T, args string) (move, bool) {
	t.Helper()
	var m move
	paths := false
	f := strings.Fields(args)
	for i := 0; i < len(f); i++ {
		next := func() string {
			i++
			if i >= len(f) {
				t.Fatalf("args: %s takes a value", f[i-1])
			}
			return f[i]
		}
		switch f[i] {
		case "-from":
			m.From = next()
		case "-to":
			m.To = next()
		case "-files":
			m.Files = list(next())
		case "-decls":
			m.Decls = list(next())
		case "-keep":
			m.Keep = pairs(next())
		case "-export":
			m.Export = pairs(next())
		case "-alias":
			m.Alias = next()
		case "-wrap":
			for field, fn := range pairs(next()) {
				i := strings.LastIndex(field, ".")
				m.Wrap = append(m.Wrap, wrap{Type: field[:i], Field: field[i+1:], Func: fn})
			}
		case "-paths":
			paths = true
		default:
			t.Fatalf("args: %s", f[i])
		}
	}
	return m, paths
}

// tree reads every file under dir, by its slash path relative to dir.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		r, err := filepath.Rel(dir, p)
		out[filepath.ToSlash(r)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGuessName(t *testing.T) {
	for in, want := range map[string]string{
		"github.com/jackc/pgx/v5": "pgx",
		"go.yaml.in/yaml/v3":      "yaml",
		"net/http":                "http",
		"github.com/a/go-thing":   "go",
	} {
		if got := guessName(in); got != want {
			t.Errorf("guessName(%q) = %q, want %q", in, got, want)
		}
	}
}
