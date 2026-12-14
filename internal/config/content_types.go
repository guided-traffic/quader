package config

import (
	"mime"
	"strings"
)

// ContentTypes is the table of content types of raw downloads (operations-and-observability.md R-OPS-034).
type ContentTypes struct {
	Overrides map[string]string `yaml:"overrides" default:"{}" doc:"Content types by file-name suffix, added to and replacing Quader's own table of raw downloads, e.g. {\".mjs\":\"text/javascript\",\".sbom.json\":\"application/json\"}. A key starts with a dot and is compared without case; the longest suffix of a name wins. Every raw download stays an attachment with nosniff and the sandboxing policy whatever its type (R-OPS-034, R-ARCH-007). As an environment variable the map is JSON."`
}

// Validate checks the overrides: a suffix of a dot and at least one character without a slash or a space, and a media type that
// parses.
func (c *ContentTypes) Validate(r *Report) {
	for suffix, typ := range c.Overrides {
		if len(suffix) < 2 || suffix[0] != '.' || strings.ContainsAny(suffix, "/\\ \t") {
			r.Add("overrides", "key %q must be a file-name suffix: a dot and at least one character, no slash and no space", suffix)
		}
		if mt, _, err := mime.ParseMediaType(typ); err != nil || !strings.Contains(mt, "/") {
			r.Add("overrides", "the type %q of %q is no media type", typ, suffix)
		}
	}
}
