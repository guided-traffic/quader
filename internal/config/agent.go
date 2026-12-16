package config

import (
	"net/netip"
	"net/url"
	"strings"
)

// Agent is the agent section (agent.md R-AGENT-020): the address of the manual's search that the configuration declares, and the CA
// bundle its certificate is verified against. The model endpoint is the administrator's setting (Settings, Assistant), never
// configuration.
type Agent struct {
	DocsSearchURL string `yaml:"docs_search_url" default:"" doc:"The MCP endpoint of the manual's search the assistant calls (R-AGENT-020), https or http to a loopback address. Empty (the default) declares nothing: the administrator's setting applies, and without one the assistant has no docs tools. Set, it wins over the setting, which is then read-only (409 managed_by_config). Every question the assistant turns into a search goes to this address (H-3908)."`
	// DocsSearchCAFile is the trust of docs_search_url alone (Q-AGENT-45): no other client of the installation trusts it.
	DocsSearchCAFile string `yaml:"docs_search_ca_file" default:"" doc:"A PEM bundle of the CAs that verify the certificate of docs_search_url, instead of the system roots and proxy.outbound.tls.ca_files (Q-AGENT-45); only the assistant's client of that address trusts it, no other outbound client. Empty (the default): the address is verified like every outbound connection. Needs an https docs_search_url; a file that holds no PEM certificate refuses the start. The administrator's docsSearchUrl setting never uses it."`
}

// validateAgent checks agent.docs_search_url: an absolute URL with a host, https or http to a loopback address, no user information,
// query or fragment (Q-AGENT-16); and that agent.docs_search_ca_file stands only beside an https address (Q-AGENT-45). The bundle
// itself is read where the client is built, so an unreadable or empty one refuses the start there.
func (c *Config) validateAgent(r *Report) {
	raw := c.Agent.DocsSearchURL
	if c.Agent.DocsSearchCAFile != "" && !strings.HasPrefix(strings.ToLower(raw), "https://") {
		r.Add("agent.docs_search_ca_file", "is set without an https agent.docs_search_url: the bundle verifies that address only (Q-AGENT-45)")
	}
	if raw == "" {
		return
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http"):
		r.Add("agent.docs_search_url", "(%q) must be an absolute http or https URL with a host (R-AGENT-020)", raw)
	case u.User != nil || u.RawQuery != "" || u.Fragment != "":
		r.Add("agent.docs_search_url", "must carry no user information, query or fragment (R-AGENT-020)")
	case u.Scheme == "http" && !loopbackHost(u.Hostname()):
		r.Add("agent.docs_search_url", "(%q) must be https, or http to a loopback address (Q-AGENT-16)", raw)
	}
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.Unmap().IsLoopback()
}
