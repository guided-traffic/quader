package config

import (
	"net"
	"net/url"
	"strings"
	"time"
)

// Server holds the listeners, timeouts and external addresses (R-ARCH-005,
// R-OPS-005).
type Server struct {
	Listen               string        `yaml:"listen" default:":8080" doc:"Client listener: UI, API, package protocols."`
	OpsListen            string        `yaml:"ops_listen" default:":8081" doc:"Ops listener: probes and metrics."`
	ReadHeaderTimeout    time.Duration `yaml:"read_header_timeout" default:"10s" validate:"min=1s"`
	IdleTimeout          time.Duration `yaml:"idle_timeout" default:"120s"`
	TransferStallTimeout time.Duration `yaml:"transfer_stall_timeout" default:"60s" validate:"min=1s" doc:"A write the client does not take, or a request body that does not move, for this long ends the transfer (R-ARCH-005)."`
	MaxHeaderBytes       int           `yaml:"max_header_bytes" default:"65536" validate:"min=4096"`
	MaxInFlight          int           `yaml:"max_in_flight" default:"4096" validate:"min=1" doc:"Concurrent requests per replica. The client listener holds at most four times as many connections open, fewer on a small memory limit; beyond, a new connection takes the place of an idle one or waits until one closes (Q-ARCH-1081, Q-ARCH-40690)."`
	SendBuffer           ByteSize      `yaml:"send_buffer" default:"128KiB" validate:"min=0,max=64MiB" doc:"SO_SNDBUF of every connection of the client listeners; the kernel doubles it for its bookkeeping, and the memory guard charges the doubled value to each request (Q-ARCH-500). 0 leaves the kernel's autotuning, charged at the most it may grow to (net.ipv4.tcp_wmem)."`
	ShutdownTimeout      time.Duration `yaml:"shutdown_timeout" default:"0s" validate:"min=0s" doc:"Bound for in-flight requests and running work at SIGTERM. 0 derives it: runtime.termination_grace_period minus health.shutdown_drain_delay minus 5 s, or 25 s when the grace period is unknown. An explicit value must fit the grace period."`
	TLS                  ServerTLS     `yaml:"tls" doc:"TLS of the client listener (R-ARCH-035)."`
	OpsTLS               ServerOpsTLS  `yaml:"ops_tls" doc:"TLS of the ops listener (Q-ARCH-33)."`
	// The scan listener of packages and the trust anchor of the links between quader's pods (R-ARCH-037, R-ARCH-038):
	// server_scanner.go.
	ScanListen         string            `yaml:"scan_listen" default:"" doc:"The scan listener of a packages process (and web and all): the image scanning's pull, with scan tokens only, behind a client certificate of internal_tls.ca_file (R-ARCH-037). Empty opens none; the chart sets :8082 on the main packages Deployment while the image scanning is on."`
	ScanClients        []string          `yaml:"scan_clients" default:"[]" doc:"The names of the kinds of pod the scan listener admits: a client certificate of internal_tls.ca_file must list one of them exactly among its DNS names, no wildcard standing for it (R-ARCH-038, Q-ARCH-552). Required while scan_listen is open with TLS, except in the role all, where empty lets the CA alone admit (Q-ARCH-553). The chart sets the name of every kind of scanner it renders, [<fullname>-vuln-scanner-trivy.<namespace>.svc, <fullname>-malware-scanner-clamav.<namespace>.svc]; a route of the listener may narrow it to one of them."`
	InternalTLS        ServerInternalTLS `yaml:"internal_tls" doc:"The trust anchor of the links between quader's pods (R-ARCH-038)."`
	ContentBaseURL     string            `yaml:"content_base_url" default:"" doc:"Separate content origin (P1); empty means one origin."`
	ContentURLTTL      time.Duration     `yaml:"content_url_ttl" default:"300s" doc:"Lifetime of a signed content URL."`
	DownloadGrantTTL   time.Duration     `yaml:"download_grant_ttl" default:"300s" validate:"min=1s,max=1h" doc:"Lifetime of a download grant, the query of a URL a client fetches without its credential (Terraform's archives and checksum files, R-EP-021); never longer than its token's."`
	BaseURL            string            `yaml:"base_url" default:"" doc:"Canonical external origin: http or https, a DNS name or an IP address, an optional port. An international name is written in its xn-- form. Empty is allowed for development only."`
	TrustedProxies     []string          `yaml:"trusted_proxies" default:"[]" doc:"Addresses or CIDRs of the edge that sets the forwarding header. A /0 prefix is refused."`
	ForwardedHeader    string            `yaml:"forwarded_header" default:"x-forwarded-for" validate:"oneof=x-forwarded-for|forwarded" doc:"The one header family the edge rewrites: X-Forwarded-* or Forwarded (RFC 7239). The other is never read."`
	AdditionalBaseURLs []string          `yaml:"additional_base_urls" default:"[]"`
	ReplicaHeader      string            `yaml:"replica_header" default:"authenticated" validate:"oneof=authenticated|always|never"`
	// Endpoints names the further client listeners and optionally tunes the
	// default endpoint (R-EP-001). The map is one key; in the environment it is
	// JSON (QUADER_SERVER_ENDPOINTS).
	Endpoints map[string]Endpoint `yaml:"endpoints" default:"{}" doc:"Further endpoints by name (R-EP-001): each needs listen and base_url. The entry default may set only hosts, wildcard_host, host_roots, surface, auth, exposure, cache_fill, rate_limit_class and replica_header."`
	// EndpointRateLimits are the classes an endpoint's rate_limit_class names (R-EP-015). The default external is what the profile
	// Standard gives a person on the default endpoint (R-LIM-010, limits.BuiltinProfiles; Q-EP-6670).
	EndpointRateLimits map[string]EndpointRateLimit `yaml:"endpoint_rate_limits" default:"{\"external\":{\"requests_per_second\":200,\"burst\":4000,\"key\":\"principal\"}}" doc:"Rate-limit classes by name (R-EP-015)."`
}

// Validate checks the cross-field rules of the section.
func (s *Server) Validate(r *Report) {
	s.validateTLS(r)
	for _, h := range []string{s.Listen, s.OpsListen} {
		if _, _, err := net.SplitHostPort(h); err != nil {
			r.Add("listen", "%q is not a host:port address", h)
		}
	}
	if s.Listen == s.OpsListen && !kernelPort(s.Listen) {
		r.Add("ops_listen", "must differ from listen")
	}
	if s.BaseURL != "" {
		checkOrigin(r, "base_url", s.BaseURL)
	}
	for _, u := range s.AdditionalBaseURLs {
		checkOrigin(r, "additional_base_urls", u)
	}
	if s.ShutdownTimeout != 0 && s.ShutdownTimeout < time.Second {
		r.Add("shutdown_timeout", "must be 0 (derived) or at least 1s")
	}
	checkTrustedProxies(r, "trusted_proxies", s.TrustedProxies)
	s.validateEndpoints(r)
	s.validateLinks(r)
}

// checkTrustedProxies requires every entry to be an address or a CIDR and refuses a /0 prefix, which would
// trust every peer (R-ARCH-006).
func checkTrustedProxies(r *Report, key string, list []string) {
	for _, c := range list {
		_, n, err := net.ParseCIDR(c)
		switch {
		case err != nil && net.ParseIP(c) == nil:
			r.Add(key, "%q is neither an address nor a CIDR", c)
		case err == nil:
			if ones, _ := n.Mask.Size(); ones == 0 {
				r.Add(key, "%q covers every address and would trust every peer; list the edge's own addresses", c)
			}
		}
	}
}

// checkOrigin enforces R-OPS-005: scheme, host and optional port, nothing else. The host is a DNS name or an IP address without a
// zone, so it holds no character a shell or a client's file reads: the client setup writes base URLs unquoted (Q-OPS-600).
func checkOrigin(r *Report, key, raw string) {
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		r.Add(key, "%q is not a URL", redactUserinfo(raw))
	case u.Scheme != "http" && u.Scheme != "https":
		r.Add(key, "%q must use the scheme http or https", redactUserinfo(raw))
	case u.Host == "":
		r.Add(key, "%q has no host", redactUserinfo(raw))
	case u.User != nil:
		r.Add(key, "%q must not carry user information", redactUserinfo(raw))
	case u.Path != "" && u.Path != "/":
		r.Add(key, "%q must be an origin: its path %q is not allowed", redactUserinfo(raw), u.Path)
	case u.RawQuery != "" || u.ForceQuery:
		r.Add(key, "%q must not carry a query", redactUserinfo(raw))
	case u.Fragment != "":
		r.Add(key, "%q must not carry a fragment", redactUserinfo(raw))
	case !ValidHostName(strings.ToLower(u.Hostname())) && net.ParseIP(u.Hostname()) == nil:
		r.Add(key, "%q has the host %q, which is neither a DNS name nor an IP address: a DNS name has letters, digits and hyphens between its dots, no dot at its end, and its xn-- form where it is international", raw, u.Hostname())
	}
}
