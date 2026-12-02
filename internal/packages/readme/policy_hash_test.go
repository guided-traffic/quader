package readme

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestR_UI_008_ThePolicyHashNamesMoreThanTheVersionConstant: the policy hash keys what a renderer's output is kept under beyond the
// replica's memory: the salt of a Bastion's public catalogue (bastionmain/catalogue builder.go), which renders a package's README again
// only when the salt changes, and the ETag of a README answer. Were it the SHA-256 of the constant Version and the image origins alone,
// an upgrade of a rendering library that changes what a text renders to (a sanitizer's fix) would leave every document a Bastion keeps
// as the old libraries rendered it, until someone raised Version by hand. Microseconds, no data.
func TestR_UI_008_ThePolicyHashNamesMoreThanTheVersionConstant(t *testing.T) {
	r := renderer(t, "https://img.example.com")
	sum := sha256.Sum256([]byte(fmt.Sprintf("renderer %d\norigins\n", Version) + "https://img.example.com"))
	if r.PolicyHash() == hex.EncodeToString(sum[:8]) {
		t.Fatalf("PolicyHash %s is the renderer version %d and the image origins alone: the versions of the libraries that render are no input", r.PolicyHash(), Version)
	}
	lines := strings.Split(libraries(), "\n")
	for i, p := range renderingModules() {
		if !strings.HasPrefix(lines[i], p+" ") || strings.HasSuffix(lines[i], " unknown") || !strings.Contains(lines[i], "@v") {
			t.Errorf("the key names %q for %s, not the version the binary was built with", lines[i], p)
		}
	}
	if lines[len(lines)-1] != runtime.Version() {
		t.Errorf("the key ends with %q, not the Go version", lines[len(lines)-1])
	}
}

// TestR_UI_008_EveryLibraryOfTheRendererIsInTheKey: the modules of the key are exactly the modules outside Quader that the renderer's
// package is built from, so a library that enters the renderer enters the key, and one that leaves it leaves it. One go list, about a
// second, no data.
func TestR_UI_008_EveryLibraryOfTheRendererIsInTheKey(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{.Path}}{{end}}", ".").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	var got []string
	for m := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if m != "" && m != "github.com/guided-traffic/quader" && !slices.Contains(got, m) {
			got = append(got, m)
		}
	}
	slices.Sort(got)
	want := slices.Sorted(slices.Values(renderingModules()))
	if !slices.Equal(got, want) {
		t.Fatalf("the renderer is built from %v, the key names %v", got, want)
	}
}
