package main

import (
	"context"
	"fmt"
	"os"

	"github.com/anchore/syft/syft"
	"github.com/anchore/syft/syft/format/cyclonedxjson"
	"github.com/anchore/syft/syft/sbom"
)

// analysisRevision is the revision of what Quader itself decides of an analysis: the code and the settings of this file, and a library that
// neither a version of [Versions] nor its fingerprint of the [readers] names. It is raised by one with every change of them after which an
// image could yield another package list; every stored image is then analysed again at its next detection (Q-VULN-16600).
// TestR_VULN_057_AnotherAnalysisHasAnotherRevision asks for it.
const analysisRevision = 1

// analyseCommand writes Syft's CycloneDX analysis of the OCI image layout the scanner built from the checked blobs (R-VULN-036). Java
// archives are catalogued: Grype matches them against its own database, so nothing is left out of the analysis (H-810 does not apply).
func analyseCommand(args []string) error {
	f, err := flagValues(args, "layout", "out")
	if err != nil {
		return err
	}
	s, err := analyse(context.Background(), f["layout"])
	if err != nil {
		return err
	}
	enc, err := cyclonedxjson.NewFormatEncoderWithConfig(cyclonedxjson.DefaultEncoderConfig())
	if err != nil {
		return err
	}
	out, err := os.OpenFile(f["out"], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := enc.Encode(out, *s); err != nil {
		_ = out.Close()
		return fmt.Errorf("the analysis's document: %w", err)
	}
	return out.Close()
}

// analyse is Syft's analysis of the layout with Syft's defaults for an image: the catalogers of installed packages, so a Debian
// package archive (.deb) the image merely holds is not read: it is no installed package.
func analyse(ctx context.Context, layout string) (*sbom.SBOM, error) {
	// The one source is the layout on the disk: no registry, no daemon, so nothing is pulled from anywhere.
	src, err := syft.GetSource(ctx, layout, syft.DefaultGetSourceConfig().WithSources("oci-dir"))
	if err != nil {
		return nil, fmt.Errorf("the image layout: %w", err)
	}
	defer func() { _ = src.Close() }()
	s, err := syft.CreateSBOM(ctx, src, syft.DefaultCreateSBOMConfig())
	if err != nil {
		return nil, fmt.Errorf("the analysis: %w", err)
	}
	return s, nil
}
