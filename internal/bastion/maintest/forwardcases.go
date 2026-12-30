package maintest

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
)

// ForwardCase is one line of internal/bastion/forwardable/testdata/refused.txt: a request, and whether a Bastion forwards it.
type ForwardCase struct {
	// Method, Path (escaped), Headers and Bound are the line's first four columns: Headers names headers with commas between them, a
	// cookie as "Cookie=<name>"; Bound is the format the host is bound to a repository of. "-" is none.
	Method, Path, Headers, Bound string
	// Verdict is "served" or the forwardable.Reason.
	Verdict string
}

// ForwardServed is the verdict of a request a Bastion forwards.
const ForwardServed = "served"

// BoundRepository is the repository a case's bound host names.
const BoundRepository = "team/bound"

// ForwardCases reads the cases of a file and the interface version of its first line. The tests of the package, of the Bastion's
// engine and of the main installation's recognition run over the one file.
func ForwardCases(t testing.TB, file string) (version int, cases []ForwardCase) {
	t.Helper()
	raw, err := os.ReadFile(file) //nolint:gosec // G304: the test names its own fixture
	if err != nil {
		t.Fatal(err)
	}
	head, rest, _ := strings.Cut(string(raw), "\n")
	if version, err = strconv.Atoi(strings.TrimPrefix(head, "interface version ")); err != nil {
		t.Fatalf("%s: the first line is %q", file, head)
	}
	for line := range strings.Lines(rest) {
		f := strings.Fields(line)
		if len(f) != 5 {
			t.Fatalf("%s: %q has not five columns", file, line)
		}
		cases = append(cases, ForwardCase{Method: f[0], Path: f[1], Headers: f[2], Bound: f[3], Verdict: f[4]})
	}
	return version, cases
}

// Name names the case in a test's output.
func (c ForwardCase) Name() string {
	return strings.Join([]string{c.Method, c.Path, c.Headers, c.Bound}, " ")
}

// Header is the header of the case's request.
func (c ForwardCase) Header() http.Header {
	h := http.Header{}
	if c.Headers == "-" {
		return h
	}
	for name := range strings.SplitSeq(c.Headers, ",") {
		if cookie, ok := strings.CutPrefix(name, "Cookie="); ok {
			h.Add("Cookie", cookie+"=v")
			continue
		}
		h.Add(name, "v")
	}
	return h
}

// Binding is the binding of the case's host, over the format table of [Formats].
func (c ForwardCase) Binding() forwardable.Binding {
	if c.Bound == "-" {
		return forwardable.Binding{}
	}
	return forwardable.Bind(BoundRepository, c.Bound, Formats())
}
