package gomod

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// upstreamPresets is Go's one well-known upstream (R-GO-013, Q-GO-11, repositories-and-proxy.md R-REPO-062): proxy.golang.org, the go
// command's default GOPROXY, which holds every public module. Its checksum database, sum.golang.org, is the preset's second host and never
// receives the repository's account (R-REPO-024), and a remote made from the preset checks its modules against it (Q-GO-13). The preset is a
// switched-off repository of the project upstream from the release that brings the format (R-REPO-066).
func upstreamPresets() []catalog.UpstreamPreset {
	return []catalog.UpstreamPreset{{
		ID: "golang", DisplayName: "Go module mirror", URL: "https://proxy.golang.org/",
		ExtraHosts: []catalog.PresetHost{{Pattern: "sum.golang.org"}}, Default: true,
		Settings: json.RawMessage(`{"checksumDatabase":"sum.golang.org"}`),
	}}
}
