package main

import (
	"strings"
	"testing"
)

// `quader serve --role bastion` stays until the Bastion's image ships (W99-B): the chart quader-bastion runs the product image with
// it. The Bastion's own command, cmd/quader-bastion, holds the tests of the entry; this one shows that the role still reaches the
// Bastion's tree and is deleted with the role.
func TestServeBastion(t *testing.T) {
	t.Run("R-BAS-001 serve --role bastion still loads the Bastion's tree, which refuses database.host naming the role", func(t *testing.T) {
		cfg := writeConfig(t, "server:\n  base_url: https://packages.example.com\nbastion:\n  main:\n    url: https://quader.example.com\n    token_file: /t\ndatabase:\n  host: db.example\n")
		code, _, stderr := runCmd(t, nil, "serve", "--role", "bastion", "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "database.host") || !strings.Contains(stderr, "role bastion") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
}
