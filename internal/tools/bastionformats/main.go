// Command bastionformats writes internal/bastion/settings/builtin_formats.json, the format table a Bastion replica applies before its
// first handshake when it holds no stored one (bastion.md R-BAS-095, Q-BAS-577): the handshake's table of this release's formats
// (v1.BastionFormatTable of formats.List()), which the Bastion's binary cannot build itself because it imports no format (R-BAS-001).
// `go generate ./internal/bastion/settings` runs it, `make generate-check` fails when the file no longer matches the formats, and
// TestR_BAS_095_TheBuiltInFormatTableIsTheHandshakesOfThisRelease holds the two equal. It is a developer tool, not part of the product:
//
//	go run ./internal/tools/bastionformats -out internal/bastion/settings/builtin_formats.json
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all" // registers every format the handshake names
)

func main() {
	out := flag.String("out", "", "the JSON file to write")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "bastionformats: -out is required")
		os.Exit(2)
	}
	text, err := generate()
	if err == nil {
		err = os.WriteFile(*out, text, 0o644) // #nosec G306 -- a source file of the repository
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bastionformats:", err)
		os.Exit(1)
	}
}

// generate renders the handshake's format table of the registered formats, indented, one member per line.
func generate() ([]byte, error) {
	table := v1.BastionFormatTable(formats.List())
	if err := table.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(table); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
