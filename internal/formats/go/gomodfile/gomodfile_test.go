package gomodfile

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestR_GO_005_TheFactsOfAGoModAreRead: the module path, the go and toolchain lines, the requirements with their indirect mark, the
// retractions with their rationale and the Deprecated paragraph; directives of a main module alone are passed over.
func TestR_GO_005_TheFactsOfAGoModAreRead(t *testing.T) {
	const gomod = `// Deprecated: use example.com/lib/v2 instead.
module example.com/lib

go 1.24.0

toolchain go1.27.5

godebug default=go1.21

require (
	golang.org/x/text v0.44.0
	golang.org/x/mod v0.43.0 // indirect
)

require example.com/other v1.2

replace example.com/other => ../other

exclude golang.org/x/text v0.3.0

tool golang.org/x/tools/cmd/stringer

retract (
	// The release lost a file.
	v1.0.1
	[v1.1.0, v1.1.3] // Built from the wrong branch.
)
`
	f, err := Parse([]byte(gomod))
	if err != nil {
		t.Fatal(err)
	}
	if f.Module != "example.com/lib" || f.Deprecated != "use example.com/lib/v2 instead." || f.Go != "1.24.0" || f.Toolchain != "go1.27.5" {
		t.Errorf("the module's lines: %+v", f)
	}
	wantReq := []Require{
		{"golang.org/x/text", "v0.44.0", false},
		{"golang.org/x/mod", "v0.43.0", true},
		{"example.com/other", "v1.2.0", false},
	}
	if !slices.Equal(f.Requires, wantReq) {
		t.Errorf("Requires = %+v, want %+v", f.Requires, wantReq)
	}
	wantRet := []Retract{{"v1.0.1", "v1.0.1", "The release lost a file."}, {"v1.1.0", "v1.1.3", "Built from the wrong branch."}}
	if !slices.Equal(f.Retracts, wantRet) {
		t.Errorf("Retracts = %+v, want %+v", f.Retracts, wantRet)
	}

	plain, err := Parse([]byte("module example.com/plain\n"))
	if err != nil || plain.Module != "example.com/plain" || plain.Go != "" || plain.Toolchain != "" || plain.Deprecated != "" || plain.Requires != nil {
		t.Errorf("a go.mod of one line: %+v, %v", plain, err)
	}

	for name, data := range map[string]string{
		"no module line":       "go 1.24\n",
		"a broken requirement": "module example.com/lib\nrequire example.com/other banana\n",
		"two module lines":     "module example.com/lib\nmodule example.com/two\n",
		"an unclosed block":    "module example.com/lib\nrequire (\n",
		"too large":            "module example.com/lib\n" + strings.Repeat("\n", MaxBytes),
	} {
		if f, err := Parse([]byte(data)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %+v, %v; want ErrInvalid", name, f, err)
		}
	}
}

// TestR_GO_005_TheSynthesizedModAndTheHashOfAGoMod: a module without go.mod gets the module line and a newline, quoted where the path
// needs it; a go.mod's hash is dirhash.Hash1's line over the one file go.mod.
func TestR_GO_005_TheSynthesizedModAndTheHashOfAGoMod(t *testing.T) {
	if got := string(Synthesize("example.com/lib/v3")); got != "module example.com/lib/v3\n" {
		t.Errorf("Synthesize = %q", got)
	}
	data := Synthesize("example.com/lib")
	sum := sha256.Sum256(data)
	line := sha256.Sum256(fmt.Appendf(nil, "%x  go.mod\n", sum))
	want := "h1:" + base64.StdEncoding.EncodeToString(line[:])
	if got, err := Hash(data); err != nil || got != want {
		t.Errorf("Hash = %q, %v; want %q", got, err, want)
	}
}
