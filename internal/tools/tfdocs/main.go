// Command tfdocs writes the provider's documentation, terraform/provider/docs, in the layout of the Terraform registry
// (docs/spec/terraform-provider.md R-TFP-002, Q-TFP-37). It asks the provider for its schema in process, writes the schema in the
// form of `terraform providers schema -json` to a temporary file and runs the pinned tfplugindocs (the `tool` directive of go.mod)
// with it, so the documentation needs no Terraform binary and no network. `make generate-check` fails when the committed pages
// differ.
//
//go:generate go run . -dir ../../../terraform/provider
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/guided-traffic/quader/internal/tfprovider"
)

func main() {
	dir := flag.String("dir", "", "the provider's documentation directory: examples/ and templates/ are read, docs/ is written")
	flag.Parse()
	if err := run(context.Background(), *dir); err != nil {
		fmt.Fprintln(os.Stderr, "tfdocs:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir string) error {
	if dir == "" {
		return errors.New("-dir is required")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	doc, err := providerSchemas(ctx)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "quader-tfdocs-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	schemaFile := filepath.Join(tmp, "schema.json")
	if err := os.WriteFile(schemaFile, doc, 0o600); err != nil {
		return err
	}
	// The temporary website directory is the run's own: tfplugindocs would otherwise make one in the system's temp directory and
	// leave nothing behind either, but this keeps every file of the run in one place.
	cmd := exec.CommandContext(ctx, "go", "tool", "tfplugindocs", "generate", //nolint:gosec // G204: fixed program, paths of this run
		"--provider-dir", abs,
		"--provider-name", "quader",
		"--rendered-provider-name", "Quader",
		"--providers-schema", schemaFile,
		"--website-temp-dir", filepath.Join(tmp, "website"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("tfplugindocs: %w\n%s", err, out)
	}
	return nil
}

// providerSchemas is the provider's schema as `terraform providers schema -json` prints it (format version 1.0), under the
// provider's short name, which tfplugindocs looks up. The version of the provider does not reach a schema.
func providerSchemas(ctx context.Context) ([]byte, error) {
	srv, err := providerserver.NewProtocol6WithError(tfprovider.New("docs")())()
	if err != nil {
		return nil, err
	}
	resp, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		return nil, err
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			return nil, fmt.Errorf("the provider's schema: %s: %s", d.Summary, d.Detail)
		}
	}
	ps, err := convertProvider(resp)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(jsonSchemas{FormatVersion: "1.0", Schemas: map[string]jsonProvider{"quader": ps}}, "", "  ")
}
