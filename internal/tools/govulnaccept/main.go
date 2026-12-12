// Command govulnaccept is the gate of govulncheck over a module of the repository other than the main one: it reads govulncheck's
// JSON output (-format json, which exits 0 whatever it finds) and the advisories accepted for that module in
// <module>/govulncheck-accepted.yaml, and fails as govulncheck would, on an advisory whose vulnerable code is called, unless the advisory is
// accepted there. An accepted advisory fails the gate again once govulncheck names a fixed version, and an entry that no longer matches a
// called advisory fails it too, so the list never outlives its reason. `make vuln` runs it for cmd/quader-grype:
//
//	govulncheck -C cmd/quader-grype -format json ./... > .out/govulncheck-quader-grype.json
//	go run ./internal/tools/govulnaccept -module cmd/quader-grype -findings .out/govulncheck-quader-grype.json
//
// An entry names one advisory, the gap of a security page that says what it means for Quader (its H-<n> heading must exist), and why it
// is accepted. It is for an advisory without a fix only: one with a fix is fixed, never accepted.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// AcceptedFile is the name of the list in a module's directory.
const AcceptedFile = "govulncheck-accepted.yaml"

// Entry is one accepted advisory.
type Entry struct {
	// ID is the advisory of the Go vulnerability database, GO-<year>-<n>.
	ID string `yaml:"id"`
	// Gap is the H-<n> of the gap that describes it, and Page the security page that holds its heading.
	Gap  string `yaml:"gap"`
	Page string `yaml:"page"`
	// Statement says why it is accepted while it has no fix.
	Statement string `yaml:"statement"`
}

type list struct {
	Accepted []Entry `yaml:"accepted"`
}

// finding is the part of govulncheck's finding message the gate reads: trace[0] is the vulnerable module, package or symbol, and a
// finding at the symbol level (trace[0].function set) is one whose vulnerable code is called, the level govulncheck fails on.
type finding struct {
	OSV          string `json:"osv"`
	FixedVersion string `json:"fixed_version"`
	Trace        []struct {
		Module   string `json:"module"`
		Version  string `json:"version"`
		Function string `json:"function"`
	} `json:"trace"`
}

type message struct {
	Config *struct {
		ScannerName string `json:"scanner_name"`
		ScanLevel   string `json:"scan_level"`
	} `json:"config"`
	Finding *finding `json:"finding"`
}

var (
	idPattern  = regexp.MustCompile(`^GO-\d{4}-\d+$`)
	gapPattern = regexp.MustCompile(`^H-\d+$`)
)

func main() {
	module := flag.String("module", "", "the module's directory, relative to the repository root (holds "+AcceptedFile+")")
	findings := flag.String("findings", "", "govulncheck's -format json output for the module")
	root := flag.String("root", ".", "the repository root")
	flag.Parse()
	if *module == "" || *findings == "" {
		fmt.Fprintln(os.Stderr, "usage: govulnaccept -module <dir> -findings <file> [-root <dir>]")
		os.Exit(2)
	}
	f, err := os.Open(*findings) //nolint:gosec // G304: the make target's own output file
	if err != nil {
		fmt.Fprintln(os.Stderr, "govulnaccept:", err)
		os.Exit(2)
	}
	defer func() { _ = f.Close() }()
	accepted, problems, err := Check(*root, *module, f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "govulnaccept:", err)
		os.Exit(2)
	}
	for _, line := range accepted {
		fmt.Println(line)
	}
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, p)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
	fmt.Printf("govulnaccept: %s: no called advisory beyond the %d accepted\n", *module, len(accepted))
}

// Check reads the module's accepted list and govulncheck's output and returns a line per accepted advisory and a line per problem. An
// error is a list or an output that cannot be read.
func Check(root, module string, findings io.Reader) (accepted, problems []string, err error) {
	entries, problems, err := readList(root, module)
	if err != nil {
		return nil, nil, err
	}
	called, fixed, err := readFindings(findings)
	if err != nil {
		return nil, nil, err
	}
	byID := map[string]Entry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	for _, id := range sortedKeys(called) {
		e, ok := byID[id]
		switch {
		case !ok && fixed[id] != "":
			problems = append(problems, fmt.Sprintf("%s: %s is called in %s; it is fixed in %s: take that version", module, id, called[id], fixed[id]))
		case !ok:
			problems = append(problems, fmt.Sprintf("%s: %s is called in %s and has no fix: fix it in Quader's code, or describe the gap on a security page "+
				"and accept it in %s", module, id, called[id], filepath.Join(module, AcceptedFile)))
		case fixed[id] != "":
			problems = append(problems, fmt.Sprintf("%s: the accepted %s (%s) has a fix now, %s: take it and remove the entry", module, id, e.Gap, fixed[id]))
		default:
			accepted = append(accepted, fmt.Sprintf("%s: %s is called in %s, has no fix and is accepted (%s)", module, id, called[id], e.Gap))
		}
	}
	for _, e := range entries {
		if _, ok := called[e.ID]; !ok {
			problems = append(problems, fmt.Sprintf("%s: %s is accepted (%s) but govulncheck no longer finds it called: remove the entry and update %s",
				module, e.ID, e.Gap, e.Gap))
		}
	}
	return accepted, problems, nil
}

// readList reads and checks the module's list; a module without one accepts nothing.
func readList(root, module string) ([]Entry, []string, error) {
	name := filepath.Join(root, module, AcceptedFile)
	b, err := os.ReadFile(name) //nolint:gosec // G304: a file of the repository named by the make target
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var l list
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&l); err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, fmt.Errorf("%s: %w", name, err)
	}
	var problems []string
	seen := map[string]bool{}
	for i, e := range l.Accepted {
		where := fmt.Sprintf("%s: entry %d (%s)", name, i+1, e.ID)
		switch {
		case !idPattern.MatchString(e.ID):
			problems = append(problems, where+": id is no advisory of the Go vulnerability database (GO-<year>-<n>)")
		case seen[e.ID]:
			problems = append(problems, where+": the advisory is listed twice")
		case !gapPattern.MatchString(e.Gap) || e.Page == "":
			problems = append(problems, where+": gap (H-<n>) and page (the security page that describes it) are required")
		case strings.TrimSpace(e.Statement) == "":
			problems = append(problems, where+": statement (why it is accepted while it has no fix) is required")
		default:
			if p := checkHeading(root, e); p != "" {
				problems = append(problems, where+": "+p)
			}
		}
		seen[e.ID] = true
	}
	return l.Accepted, problems, nil
}

// checkHeading reports a page that holds no heading of the gap.
func checkHeading(root string, e Entry) string {
	f, err := os.Open(filepath.Join(root, e.Page)) //nolint:gosec // G304: a page of the repository the list names
	if err != nil {
		return "the page " + e.Page + " does not open"
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "### "+e.Gap+" · ") {
			return ""
		}
	}
	return fmt.Sprintf("the page %s has no heading of %s", e.Page, e.Gap)
}

// readFindings returns the advisories whose code is called, with the first module that holds it, and the fixed version govulncheck names
// for an advisory, if any. An output without govulncheck's configuration message, or of a scan below the symbol level, is refused: an
// empty or a truncated file must not pass for a clean scan.
func readFindings(r io.Reader) (called, fixed map[string]string, err error) {
	called, fixed = map[string]string{}, map[string]string{}
	dec := json.NewDecoder(r)
	configured := false
	for {
		var m message
		if err := dec.Decode(&m); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, nil, fmt.Errorf("govulncheck's output: %w", err)
		}
		if m.Config != nil {
			if m.Config.ScannerName != "govulncheck" || m.Config.ScanLevel != "symbol" {
				return nil, nil, fmt.Errorf("govulncheck's output is of %q at the level %q, want govulncheck at the level symbol", m.Config.ScannerName, m.Config.ScanLevel)
			}
			configured = true
		}
		f := m.Finding
		if f == nil || f.OSV == "" || len(f.Trace) == 0 {
			continue
		}
		if f.FixedVersion != "" {
			fixed[f.OSV] = f.Trace[0].Module + "@" + f.FixedVersion
		}
		if f.Trace[0].Function != "" && called[f.OSV] == "" {
			called[f.OSV] = f.Trace[0].Module + "@" + f.Trace[0].Version
		}
	}
	if !configured {
		return nil, nil, errors.New("govulncheck's output has no configuration message: it is no complete output of govulncheck -format json")
	}
	return called, fixed, nil
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
