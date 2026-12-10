// Command terraform-provider-quader is Quader's Terraform provider `quader` (docs/spec/terraform-provider.md R-TFP-001):
// Terraform and OpenTofu start it and speak plugin protocol 6 with it. Its version is Quader's (Q-TFP-3), set by the release
// build like the server's (internal/buildinfo).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/tfprovider"
)

func main() {
	debug := flag.Bool("debug", false, "run the provider for a debugger: it prints the TF_REATTACH_PROVIDERS value the CLI is started with")
	// The CLI names the provider by the source address of the configuration when it starts it; the address here is the one
	// a debug session reattaches under, so it has to be that source address (for example quader.example.com/platform/quader).
	address := flag.String("address", "terraform.local/quader/quader", "the provider's source address, for -debug")
	flag.Parse()
	err := providerserver.Serve(context.Background(), tfprovider.New(buildinfo.Get().Version), providerserver.ServeOpts{
		Address: *address,
		Debug:   *debug,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "terraform-provider-quader:", err)
		os.Exit(1)
	}
}
