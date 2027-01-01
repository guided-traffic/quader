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
	"crypto/sha256"
	"encoding/hex"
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
// analysed again (Q-VULN-396, Q-VULN-16600, Q-VULN-64180).
type Versions struct {
	Grype string `json:"grype"`
	Syft  string `json:"syft"`
	// Stereoscope reads an image's layers for Syft, RPMDB the package database of an RPM distribution.
	Stereoscope string `json:"stereoscope"`
	RPMDB       string `json:"rpmdb"`
	// Readers is the fingerprint of the further libraries that unpack or parse an image's files ([readers]).
	Readers string `json:"readers"`
	// Settings is [analysisRevision].
	Settings string `json:"settings"`
	Schema   string `json:"schema"`
}

// readers are the modules, beside those [Versions] names, to which Syft's cataloguers and its archive reader hand an image's files: archives,
// compressions, file systems, binaries, package databases and package files. The Syft of go.mod decides them. golang.org/x, which nearly
// every release raises and of which Syft reads go.mod files with x/mod alone, is left out: a change of it that matters raises
// [analysisRevision]. So is a module that needs cgo: the image's program is built without it, so such a module is not linked and reads
// nothing (github.com/DataDog/zstd, for which go-rpmutils then takes klauspost/compress), and one named here leaves the fingerprint empty.
var readers = []string{
	"github.com/BurntSushi/toml",
	"github.com/CycloneDX/cyclonedx-go",
	"github.com/STARRY-S/zip",
	"github.com/acobaugh/osrelease",
	"github.com/anchore/ar",
	"github.com/anchore/go-lzo",
	"github.com/anchore/go-macholibre",
	"github.com/andybalholm/brotli",
	"github.com/bodgit/sevenzip",
	"github.com/deitch/magic",
	"github.com/diskfs/go-diskfs",
	"github.com/dsnet/compress",
	"github.com/elliotchance/phpserialize",
	"github.com/glebarez/go-sqlite",
	"github.com/goccy/go-yaml",
	"github.com/gpustack/gguf-parser-go",
	"github.com/hashicorp/hcl/v2",
	"github.com/kastenhq/goversion",
	"github.com/klauspost/compress",
	"github.com/klauspost/pgzip",
	"github.com/mholt/archives",
	"github.com/mikelolasagasti/xz",
	"github.com/minio/minlz",
	"github.com/nix-community/go-nix",
	"github.com/nwaples/rardecode/v2",
	"github.com/pelletier/go-toml",
	"github.com/pierrec/lz4/v4",
	"github.com/rust-secure-code/go-rustaudit",
	"github.com/saintfish/chardet",
	"github.com/sassoftware/go-rpmutils",
	"github.com/sorairolake/lzip-go",
	"github.com/spdx/tools-golang",
	"github.com/sylabs/squashfs",
	"github.com/tailscale/hujson",
	"github.com/therootcompany/xz",
	"github.com/ulikunitz/xz",
	"github.com/vbatts/go-mtree",
	"github.com/vifraa/gopom",
	"github.com/xi2/xz",
	"go.yaml.in/yaml/v3",
	"howett.net/plist",
	"modernc.org/sqlite",
}

func versions() Versions {
	v := Versions{Settings: strconv.Itoa(analysisRevision), Schema: schemaVersion()}
	if bi, ok := debug.ReadBuildInfo(); ok {
		v.libraries(bi.Deps)
	}
	return v
}

// libraries takes the versions of the libraries that were linked: a replaced module's is its replacement's, which is what runs, and ""
// for one replaced by a directory, which has none. The fingerprint of the readers is the start of the SHA-256 over their paths and versions,
// and "" when one of them has no version.
func (v *Versions) libraries(deps []*debug.Module) {
	named := map[string]*string{
		"github.com/anchore/grype":       &v.Grype,
		"github.com/anchore/syft":        &v.Syft,
		"github.com/anchore/stereoscope": &v.Stereoscope,
		"github.com/anchore/go-rpmdb":    &v.RPMDB,
	}
	linked := make(map[string]string, len(deps))
	for _, d := range deps {
		m := d
		if d.Replace != nil {
			m = d.Replace
		}
		linked[d.Path] = m.Version
		if to, ok := named[d.Path]; ok {
			*to = strings.TrimPrefix(m.Version, "v")
		}
	}
	h := sha256.New()
	for _, p := range readers {
		if linked[p] == "" {
			return
		}
		_, _ = fmt.Fprintf(h, "%s@%s\n", p, linked[p])
	}
	v.Readers = hex.EncodeToString(h.Sum(nil)[:4])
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
