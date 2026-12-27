// Command quader-grype is the analyser of the image scanner vuln-scanner-grype (docs/spec/vulnerability-scanning.md R-VULN-057,
// ADR-371): Syft's and Grype's libraries in one program of their own module, so that their dependencies stay out of Quader's. The scanner
// of the kind grype (internal/vuln/imagescan, Grype) starts it, with an empty environment and in a process group of its own:
//
//	quader-grype version                                 the versions of the libraries, the settings and the database schema, as JSON
//	quader-grype analyse --layout <dir> --out <file>     Syft's CycloneDX analysis of one OCI image layout; no database
//	quader-grype detect --db <root>                      the detector: opens the database once, then answers one detection per
//	                                                     line of its standard input until the input ends (ADR-371)
//	quader-grype import --archive <file> --db <root>     Grype's own import of a database archive: unpack, index, write import.json
//
// Nothing of it reaches the network: no update check, no database download, no lookup of a package at its registry.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: quader-grype version | analyse --layout <dir> --out <file> | detect --db <root> | import --archive <file> --db <root>")
		return 2
	}
	var err error
	switch args[0] {
	case "version":
		err = json.NewEncoder(stdout).Encode(versions())
	case "analyse":
		err = analyseCommand(args[1:])
	case "detect":
		err = detectCommand(args[1:], stdin, stdout)
	case "import":
		err = importCommand(args[1:])
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		fmt.Fprintln(stderr, "quader-grype:", err)
		return 1
	}
	return 0
}

// Versions are the versions of the libraries the program was built with, read from the program itself, and the revision of the settings it
// analyses with. Quader records all but the schema together as the analyser's version, so that a new one of any has every stored image
// analysed again (Q-VULN-396, Q-VULN-16600).
type Versions struct {
	Grype string `json:"grype"`
	Syft  string `json:"syft"`
	// Stereoscope reads an image's layers for Syft, RPMDB the package database of an RPM distribution.
	Stereoscope string `json:"stereoscope"`
	RPMDB       string `json:"rpmdb"`
	// Settings is [analysisRevision].
	Settings string `json:"settings"`
	Schema   string `json:"schema"`
}

func versions() Versions {
	v := Versions{Settings: strconv.Itoa(analysisRevision), Schema: schemaVersion()}
	if bi, ok := debug.ReadBuildInfo(); ok {
		v.libraries(bi.Deps)
	}
	return v
}

// libraries takes the versions of the libraries that were linked: a replaced module's is its replacement's, which is what runs, and ""
// for one replaced by a directory, which has none.
func (v *Versions) libraries(deps []*debug.Module) {
	named := map[string]*string{
		"github.com/anchore/grype":       &v.Grype,
		"github.com/anchore/syft":        &v.Syft,
		"github.com/anchore/stereoscope": &v.Stereoscope,
		"github.com/anchore/go-rpmdb":    &v.RPMDB,
	}
	for _, d := range deps {
		to, ok := named[d.Path]
		if !ok {
			continue
		}
		linked := d
		if d.Replace != nil {
			linked = d.Replace
		}
		*to = strings.TrimPrefix(linked.Version, "v")
	}
}

// flagValue reads --name <value> pairs; every flag is required and none may repeat.
func flagValues(args []string, names ...string) (map[string]string, error) {
	out := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		name := strings.TrimPrefix(args[i], "--")
		if name == args[i] || i+1 >= len(args) {
			return nil, fmt.Errorf("arguments are --name value pairs, got %q", args[i])
		}
		known := false
		for _, n := range names {
			known = known || n == name
		}
		if !known {
			return nil, fmt.Errorf("unknown flag --%s", name)
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("--%s is given twice", name)
		}
		out[name] = args[i+1]
	}
	for _, n := range names {
		if out[n] == "" {
			return nil, fmt.Errorf("--%s is required", n)
		}
	}
	return out, nil
}
