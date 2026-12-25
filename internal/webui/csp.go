package webui

import (
	"fmt"
	"net/url"
	"strings"
)

// FileCSP is the policy of every answer of the UI, the Bastion's pages and the documentation that is a file and no page (R-UI-001,
// Q-UI-3433): a file opened by itself runs and loads nothing, whatever its type. It does not touch what a page loads, because a page's own
// policy governs its scripts, styles, fonts and images. style-src keeps the styles inside an SVG.
const FileCSP = "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; sandbox"

// buildCSP returns the Content-Security-Policy of UI documents with %[1]s wherever the per-response nonce goes (R-UI-001). The nonce
// alone admits a script or a stylesheet, never the origin, because the files people upload come from this origin too (Q-UI-3432); what a
// script imports inherits its nonce. Each image origin is preceded by a space; no wildcard is ever emitted.
func buildCSP(imageOrigins []string) (string, error) {
	var img strings.Builder
	for _, origin := range imageOrigins {
		if err := validateOrigin(origin); err != nil {
			return "", fmt.Errorf("webui: image origin %q: %w", origin, err)
		}
		img.WriteString(" ")
		img.WriteString(origin)
	}
	return "default-src 'self'; script-src 'nonce-%[1]s'; style-src 'nonce-%[1]s'; " +
		"img-src 'self' data:" + img.String() + "; font-src 'self'; connect-src 'self'; " +
		"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; " +
		"require-trusted-types-for 'script'; trusted-types angular angular#bundler", nil
}

// validateOrigin accepts exactly scheme://host[:port] with an https scheme, no path, no
// wildcard and no credentials.
func validateOrigin(origin string) error {
	if strings.ContainsAny(origin, "*; ,'\"\r\n") {
		return fmt.Errorf("contains a character that is not allowed in an origin")
	}
	u, err := url.Parse(origin)
	if err != nil {
		return err
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return fmt.Errorf("must be an https origin of the form https://host[:port]")
	}
	if u.Hostname() == "" {
		return fmt.Errorf("host is empty")
	}
	return nil
}
