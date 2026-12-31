package config

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"
)

// Proxy holds the remote-fetch settings: the outbound client factory
// (proxy.outbound, R-ARCH-022) and the keys of the pull-through engine of M2
// (R-REPO-020 to R-REPO-042). The per-repository settings of a remote repository
// (timeouts, cache periods, limits) are in the repository document; the values
// here are the system-wide defaults and bounds.
type Proxy struct {
	Outbound Outbound `yaml:"outbound"`

	// >>> M2 proxy

	// LockPollIntervalMs and the other integer keys keep the unit in their name
	// because the specification and its acceptance criteria name them so
	// (Q-REPO-85); LockPollInterval and the other methods return them as durations.
	LockPollIntervalMs       int         `yaml:"lock_poll_interval_ms" default:"1000" validate:"min=50,max=60000" doc:"How long a waiter for a flight lock waits for the outcome message before it checks the lock key again (R-REPO-026 step 4)."`
	FetchWaitTimeoutSeconds  int         `yaml:"fetch_wait_timeout_seconds" default:"120" validate:"min=1,max=3600" doc:"How long a request waits for another replica's fetch of the same path before it fetches without the cross-replica lock. A replica whose fetch of a file will take longer says so, and a request for the whole file then fetches it without waiting for the rest of this time, and one for a part that begins at or after storage.uploads.part_size waits on while that fetch moves and no client slows it (R-REPO-026)."`
	NegativeL1Entries        int         `yaml:"negative_l1_entries" default:"100000" validate:"min=1,max=10000000" doc:"Per replica: entries of the in-process copy of the negative cache of remote repositories (R-REPO-028); about 100 bytes each."`
	MaxRedirects             int         `yaml:"max_redirects" default:"5" validate:"min=0,max=20" doc:"Redirect hops followed per upstream request; one more answers 502 too_many_redirects (R-REPO-039)."`
	MaxArtifactBytes         ByteSize    `yaml:"max_artifact_bytes" default:"10GiB" validate:"min=1KiB" doc:"System value of limits.maxArtifactBytes, which applies where a repository sets none: a larger upstream artifact is refused with 502 upstream_item_too_large (R-REPO-040)."`
	MaxMetadataBytes         ByteSize    `yaml:"max_metadata_bytes" default:"256MiB" validate:"min=1KiB" doc:"The most of a metadata document of an upstream a remote takes: a repository's limits.maxMetadataBytes and the format's own bound apply where they are smaller, never above it; a larger document is refused with 502 upstream_item_too_large (R-REPO-040)."`
	MaxConcurrentFetches     int         `yaml:"max_concurrent_fetches" default:"256" validate:"min=1,max=100000" doc:"Per replica: upstream fetches in flight over all remote repositories; one repository takes at most a quarter of them (R-REPO-040)."`
	MaxCallerFetchPercent    int         `yaml:"max_caller_fetch_percent" default:"75" validate:"min=1,max=100" doc:"Share of the fetches a remote repository runs at its upstream on a replica, and of the replica's max_concurrent_fetches, that the requests of one caller hold (a user, a service account, a CI job, an anonymous client's address), at least one; a further one waits as at a full share; 100 sets no share (R-REPO-040)."`
	QueueTimeoutSeconds      int         `yaml:"queue_timeout_seconds" default:"10" validate:"min=0,max=600" doc:"How long a fetch waits in the line for a free slot before it answers 503 with Retry-After: 5; 0 refuses at once (R-REPO-040)."`
	GlobalOffline            bool        `yaml:"global_offline" default:"false" doc:"No remote repository contacts its upstream; the runtime switch cannot lift it (R-REPO-031)."`
	BlockedContentTypes      []string    `yaml:"blocked_content_types" default:"[\"text/html\",\"application/xhtml+xml\"]" doc:"Media types an upstream answer may not have where integrity.blockUnexpectedContentTypes is true (R-REPO-042); lower-case type/subtype without parameters."`
	MetadataCacheBytes       ByteSize    `yaml:"metadata_cache_bytes" default:"128MiB" validate:"min=0" doc:"Per replica: the bytes of recently served metadata documents of remote repositories by blob digest, so a fresh hit costs no object-store round trip (R-REPO-025); a document above an eighth of it is not kept; 0 turns the cache off."`
	MergedMetadataCacheBytes ByteSize    `yaml:"merged_metadata_cache_bytes" default:"256MiB" validate:"min=0" doc:"Per replica: merged package documents of virtual repositories (R-REPO-020); 0 turns the cache off."`
	QueryCacheBytes          ByteSize    `yaml:"query_cache_bytes" default:"8MiB" validate:"min=0" doc:"Per replica: the answers of pass-through queries to the upstreams of remote repositories, such as a package search (R-ARCH-013 step 6); an answer above the whole budget is not kept; 0 turns the cache off."`
	Claims                   ProxyClaims `yaml:"claims"`

	// <<< M2 proxy

	// The curation of a remote repository (remote-curation.md R-CUR-020), remote_curation.go.
	Delivery  ProxyDelivery  `yaml:"delivery"`
	Catalogue ProxyCatalogue `yaml:"catalogue"`
	Downloads ProxyDownloads `yaml:"downloads"`

	// The overview of the downloads from upstreams (operations-and-observability.md R-OPS-052).
	UpstreamDownloads ProxyUpstreamDownloads `yaml:"upstream_downloads"`

	// The bound on the fills a replica stages in the object store (storage.md R-STOR-118, Q-STOR-716).
	StagedFills ProxyStagedFills `yaml:"staged_fills"`
}

// ProxyStagedFills bounds the bytes of the remote fills one replica stages in the object store at once, in total and per caller (storage.md
// R-STOR-118, Q-STOR-716): a fill reserves its announced length before its first byte, one of unknown length the parts it has received and one
// ahead (Q-STOR-28720). ReadWindow is what the spool keeps of such a fill for its readers (Q-REPO-77140), StageMaxAge how long a cut fill can
// be continued (Q-STOR-852).
type ProxyStagedFills struct {
	MaxBytes         ByteSize `yaml:"max_bytes" default:"1TiB" validate:"min=1MiB" doc:"Per replica: the bytes of the remote fills it stages in the object store at once, an announced length whole, a file of unknown length as it arrives; a fill beyond it answers 503 with Retry-After, a mirror's waits (R-STOR-118)."`
	MaxCallerPercent int      `yaml:"max_caller_percent" default:"25" validate:"min=1,max=100" doc:"Share of max_bytes the fills one caller leads may hold on a replica (a user, a token, a CI project, an anonymous client's address); a fill larger than the share is refused with 502 upstream_item_too_large (R-STOR-118)."`

	ReadWindow ByteSize `yaml:"read_window" default:"256MiB" validate:"min=0" doc:"Of a fill staged for a client: how many of its newest bytes the replica keeps in its spool until the file is stored, so that a GET of the file or of one part of it whose next byte is among them reads it while it arrives. A larger window lets the fetch of a large file run further ahead of a slow first client. On the spool's budget and the shares of the callers that fetch and read it, and without it when the spool has no room; 0 keeps none, else at least 1MiB (R-STOR-118)."`

	StageMaxAge time.Duration `yaml:"stage_max_age" default:"20h" validate:"min=1m" doc:"How long, from its first byte, a remote fill that was cut stays in the object store so that the next fetch of the file continues it; below storage.orphans.multipart_max_age and the bucket's own rule for unfinished uploads (R-STOR-118)."`
}

// Share is the most bytes the staged fills of one caller hold on a replica: max_caller_percent of max_bytes.
func (s ProxyStagedFills) Share() int64 {
	m := int64(s.MaxBytes)
	return m/100*int64(s.MaxCallerPercent) + m%100*int64(s.MaxCallerPercent)/100 // exact, without overflowing a large bound
}

// ProxyUpstreamDownloads configures the overview of the downloads from the upstreams of remote repositories (R-OPS-050, Q-OPS-424). The
// length of the finished list is the owner's number, 100, and not a key.
type ProxyUpstreamDownloads struct {
	PublishInterval time.Duration `yaml:"publish_interval" default:"2s" validate:"min=1s,max=30s" doc:"How often a replica writes its running downloads from upstreams to PostgreSQL, and how often an open overview reads them again (R-OPS-050, R-OPS-052)."`
}

// ProxyClaims holds the system-wide switch of the namespace-claim rule for remote
// repositories (R-REPO-023, Q-REPO-4).
type ProxyClaims struct {
	RemoteRefusal bool `yaml:"remote_refusal" default:"true" doc:"A remote repository refuses a name that a global claim covers, also when addressed directly."`
}

// Outbound configures the outbound HTTP client factory (R-ARCH-022, R-REPO-035
// to R-REPO-038). Every outbound request of the process is made by a client
// built from these settings.
type Outbound struct {
	TLS OutboundTLS `yaml:"tls"`
	// ProxyFromEnvironment makes a client without a named proxy and without a default of its scope (R-REPO-037) use HTTPS_PROXY,
	// HTTP_PROXY and NO_PROXY of the process.
	ProxyFromEnvironment bool                  `yaml:"proxy_from_environment" default:"false"`
	AddressPolicy        OutboundAddressPolicy `yaml:"address_policy"`
}

// OutboundTLS is the trust store of outbound clients: system roots plus
// configured CA bundles, with no switch to disable verification.
type OutboundTLS struct {
	UseSystemRoots bool     `yaml:"use_system_roots" default:"true" doc:"Starts the trust store from the platform's own roots (R-REPO-035): on Linux the files SSL_CERT_FILE and SSL_CERT_DIR name, else the distribution's bundle (in the image its base's); on macOS and Windows the platform's verifier, which those variables do not replace."`
	CAFiles        []string `yaml:"ca_files" default:"[]"`
	MinVersion     string   `yaml:"min_version" default:"1.2" validate:"oneof=1.2|1.3"`
}

// OutboundAddressPolicy is the egress address policy, checked at connect time.
// Independent of the lists, internal/outbound refuses zoned IPv6 addresses,
// checks IPv4-mapped addresses as IPv4 and checks an address of a NAT64 prefix
// of nat64_prefixes as the IPv4 address it embeds as well; an address of the
// local-use NAT64 range 64:ff9b:1::/48 in no such prefix is refused. The default deny
// list holds loopback, unspecified, link-local (with 169.254.169.254), the IPv6
// metadata address of one cloud, the metadata addresses of two others
// (100.100.100.200, 168.63.129.16), the IPv6 ranges that carry an IPv4 address
// elsewhere (the deprecated IPv4-compatible ::/96, 6to4 2002::/16, Teredo 2001::/32,
// IPv4-translated ::ffff:0:0:0/96), multicast and broadcast.
type OutboundAddressPolicy struct {
	DenyCIDRs  []string `yaml:"deny_cidrs" default:"[\"127.0.0.0/8\",\"::1/128\",\"0.0.0.0/8\",\"::/128\",\"::/96\",\"2002::/16\",\"2001::/32\",\"::ffff:0:0:0/96\",\"169.254.0.0/16\",\"fe80::/10\",\"fd00:ec2::254/128\",\"100.100.100.200/32\",\"168.63.129.16/32\",\"224.0.0.0/4\",\"ff00::/8\",\"255.255.255.255/32\"]"`
	AllowCIDRs []string `yaml:"allow_cidrs" default:"[]"`
	// NAT64Prefixes are the prefixes the cluster's NAT64 gateway translates: the well-known one of RFC 6052 and a
	// network-specific one of the cluster's DNS64, of a length RFC 6052 defines.
	NAT64Prefixes []string `yaml:"nat64_prefixes" default:"[\"64:ff9b::/96\"]" doc:"The IPv6 prefixes the cluster's NAT64 gateway translates, each /32, /40, /48, /56, /64 or /96 (RFC 6052): an address of one is checked as the IPv4 address it embeds as well (R-REPO-038)."`
}

// LockPollInterval is proxy.lock_poll_interval_ms as a duration.
func (p *Proxy) LockPollInterval() time.Duration {
	return time.Duration(p.LockPollIntervalMs) * time.Millisecond
}

// FetchWaitTimeout is proxy.fetch_wait_timeout_seconds as a duration.
func (p *Proxy) FetchWaitTimeout() time.Duration {
	return time.Duration(p.FetchWaitTimeoutSeconds) * time.Second
}

// QueueTimeout is proxy.queue_timeout_seconds as a duration.
func (p *Proxy) QueueTimeout() time.Duration {
	return time.Duration(p.QueueTimeoutSeconds) * time.Second
}

// Validate checks the rules across the keys of the section: a waiter polls more
// often than its wait ends, and a blocked content type is a bare media type.
func (p *Proxy) Validate(r *Report) {
	if p.LockPollInterval() >= p.FetchWaitTimeout() {
		r.Add("lock_poll_interval_ms", "(%s) must be below fetch_wait_timeout_seconds (%s): a waiter polls the lock at least once before its wait ends",
			p.LockPollInterval(), p.FetchWaitTimeout())
	}
	for _, t := range p.BlockedContentTypes {
		if !validMediaType(t) {
			r.Add("blocked_content_types", "%q must be a lower-case media type such as text/html, without parameters", t)
		}
	}
}

// validMediaType reports whether s is type/subtype in lower case, the form the
// engine compares a response's parsed media type with.
func validMediaType(s string) bool {
	typ, sub, ok := strings.Cut(s, "/")
	if !ok || typ == "" || sub == "" || strings.Contains(sub, "/") {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '/', c == '.', c == '+', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// Validate checks that every CIDR parses and that the trust store is not empty.
func (o *Outbound) Validate(r *Report) {
	if !o.TLS.UseSystemRoots && len(o.TLS.CAFiles) == 0 {
		r.Add("tls.use_system_roots", "is false and tls.ca_files is empty: no upstream certificate could verify")
	}
	for _, list := range []struct {
		key   string
		cidrs []string
	}{{"address_policy.deny_cidrs", o.AddressPolicy.DenyCIDRs}, {"address_policy.allow_cidrs", o.AddressPolicy.AllowCIDRs}} {
		for _, c := range list.cidrs {
			if !validCIDR(c) {
				r.Add(list.key, "%q is not a CIDR", c)
			}
		}
	}
	for _, c := range o.AddressPolicy.NAT64Prefixes {
		if _, err := NAT64Prefix(c); err != nil {
			r.Add("address_policy.nat64_prefixes", "%v", err)
		}
	}
}

// NAT64Prefix reads one entry of nat64_prefixes: an IPv6 prefix of a length RFC 6052 section 2.2 defines, each of which embeds the IPv4
// address at a place of its own.
func NAT64Prefix(c string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(c)
	if err != nil || !p.Addr().Is6() || p.Addr().Is4In6() {
		return netip.Prefix{}, fmt.Errorf("%q is not an IPv6 prefix", c)
	}
	switch p.Bits() {
	case 32, 40, 48, 56, 64, 96:
		return p.Masked(), nil
	}
	return netip.Prefix{}, fmt.Errorf("%q has no NAT64 prefix length: RFC 6052 defines /32, /40, /48, /56, /64 and /96", c)
}

func validCIDR(c string) bool {
	_, _, err := net.ParseCIDR(c)
	return err == nil
}
