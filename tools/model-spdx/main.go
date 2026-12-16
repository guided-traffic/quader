// Command model-spdx writes the docs search's embedding model as an SPDX 2.3 document to standard output, from model.sums
// (internal/docssearch/granite): the Containerfile's stage docs-search-indexer writes it, and the image docs-search carries it as
// /usr/share/quader-docs-search/model.spdx.json, where the SBOM generator's syft finds it (tools/sbom-generator/scan.sh) and names the
// model in the image's SBOM (R-AGENT-017).
//
//	go run ./tools/model-spdx -created 2026-12-16T12:01:31Z   # example: the commit's time, as the build's DATE
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/guided-traffic/quader/internal/docssearch/granite"
)

func main() {
	created := flag.String("created", "", "the document's creation time, RFC 3339: the build's commit time")
	flag.Parse()
	t, err := time.Parse(time.RFC3339, *created)
	if err != nil {
		fmt.Fprintln(os.Stderr, "model-spdx: -created:", err)
		os.Exit(2)
	}
	doc, err := granite.Pinned().SPDX(t)
	if err != nil {
		fmt.Fprintln(os.Stderr, "model-spdx:", err)
		os.Exit(1)
	}
	if _, err := os.Stdout.Write(append(doc, '\n')); err != nil {
		fmt.Fprintln(os.Stderr, "model-spdx:", err)
		os.Exit(1)
	}
}
