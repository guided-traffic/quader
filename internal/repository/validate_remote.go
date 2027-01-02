package repository

import (
	"encoding/json"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/hostpattern"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/vuln"
)

// Limits of the remote section (R-REPO-024).
const (
	maxUpstreamURL   = 2048
	maxExtraHosts    = 20
	maxUsername      = 256
	maxPasswordBytes = 8 << 10
	maxContentTypes  = 20
)

// Warning codes of the remote section (R-REPO-008, R-REPO-024).
const (
	WarnPlainHTTPUpstream   = "plain_http_upstream"
	WarnSourceNetworkSingle = "source_network_single_address"
	// WarnUnusedRetention: remote.cache.unusedRetentionHours is set, so unused cached content (files and metadata documents) is
	// removed, and what the upstream removed in the meantime is gone for good (R-REPO-046, R-STOR-045).
	WarnUnusedRetention = "unused_cache_removed"
)

// hostPatternTooWide is the detail of an extra host that receives the credential and reaches beyond one domain (R-REPO-024).
const hostPatternTooWide = "a host that receives the credential is one host, or a pattern below one domain such as *.example.com"

// The JSON pointer of the remote section's secret field, which is also the primary-key part of its repository_secrets row, and
// of its headers.
const (
	fieldRemotePassword = "/remote/password"
	fieldRemoteHeaders  = "/remote/headers"
)

var (
	// proxyName is the name of an outbound proxy (R-REPO-037, the CHECK of outbound_proxies.name).
	proxyName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	mediaType = regexp.MustCompile(`^[a-z0-9][a-z0-9!#$&^_.+-]*/[a-z0-9][a-z0-9!#$&^_.+-]*$`)
)

// secretOp is what a request wants done to a secret field.
type secretOp uint8

const (
	secretSeal      secretOp = iota // seal the new value
	secretReference                 // store the reference
	secretKeep                      // {"set": true}: the stored value stays
)

// pendingSecret is a secret field of a validated document that still has to be
// written. It travels beside the document (Settings.pending) and never into its
// JSON, which holds only the marker or the reference.
type pendingSecret struct {
	field string
	// pointer is where the field stands in the document, for an error; "" is field itself. A sensitive header's row follows its
	// name (Header.Field) and its errors its place (/remote/headers/<i>/value).
	pointer string
	op      secretOp
	value   observability.Secret
	ref     SecretRef
}

// at is the JSON pointer of the field in the document.
func (p pendingSecret) at() string {
	if p.pointer != "" {
		return p.pointer
	}
	return p.field
}

// validateRemote validates the `remote` section of a remote repository against the
// rules of R-REPO-008 and R-REPO-024, in the pass that validates the rest of the
// document. It replaces d.Remote with the canonical section and keeps the secret
// values apart in d.pending, so that what marshalConfig stores holds none.
func validateRemote(v *validation, info catalog.Entry, d *Document) {
	in, err := decodeRemote(d.Remote)
	if err != nil {
		v.put(errs.InvalidValue("/remote", errs.ReasonUnreadable, "the section cannot be read"))
		return
	}
	r := &remoteResolver{v: v, info: info, keptVersions: d.keptVersions, creating: d.creating || d.probeOnly}
	s := r.resolve(in)
	r.passThrough(&s, d)
	d.pending, d.sections = r.pending, r.sections
	raw, err := json.Marshal(s)
	if err != nil {
		v.put(errs.InvalidValue("/remote", errs.ReasonUnreadable, "the section cannot be written"))
		return
	}
	d.Remote = raw
}

// remoteResolver turns a request section into the effective settings.
type remoteResolver struct {
	v       *validation
	info    catalog.Entry
	pending []pendingSecret
	// keptVersions are the versions of the stored values by field (Settings.keptVersions).
	keptVersions map[string]int64
	// creating is true for a create and an unsaved test, whose delivery may name sections; sections are the ones it stores as rules.
	creating bool
	sections []string
}

// kept is the marker of a stored value the document keeps, with the version it was stored with.
func (r *remoteResolver) kept(field string) *SecretField {
	f := &SecretField{Set: true}
	if n, ok := r.keptVersions[field]; ok {
		f.Version = &n
	}
	return f
}

// secretVersion refuses a version the secret field may not carry (R-REPO-033) and reports whether it stands.
func (r *remoteResolver) secretVersion(f *SecretField, at string) bool {
	if why := f.versionProblem(); why != "" {
		r.v.add(at+"/version", errs.ReasonSecret, why)
		return false
	}
	return true
}

func (r *remoteResolver) warn(code, pointer, detail string) {
	r.v.warnings = append(r.v.warnings, Warning{Code: code, Pointer: pointer, Detail: detail})
}

func intOr(p *int, def int) int {
	if p != nil {
		return *p
	}
	return def
}

func boolOr(p *bool, def bool) bool {
	if p != nil {
		return *p
	}
	return def
}

func stringOr(p *string, def string) string {
	if p != nil {
		return *p
	}
	return def
}

// ptrOr is the catalog default of a period: the format's value, or 0 for a format
// without one (the period does not exist for it, Facts.DefaultMetadataTTLSeconds).
func ptrOr(p *int) int {
	if p != nil {
		return *p
	}
	return 0
}

func (r *remoteResolver) rng(pointer string, n, lo, hi int, unit errs.Unit) {
	if n < lo || n > hi {
		r.v.put(errs.Between(pointer, int64(lo), int64(hi), unit))
	}
}

func (r *remoteResolver) oneOf(pointer, got string, allowed ...string) {
	for _, a := range allowed {
		if got == a {
			return
		}
	}
	r.v.put(errs.NotOneOf(pointer, allowed...))
}

func (r *remoteResolver) notApplicable(pointer, why string) {
	r.v.add(pointer, errs.ReasonNotForKind, why)
}

func (r *remoteResolver) resolve(in remoteInput) RemoteSettings {
	s := RemoteSettings{
		AuthMode:              stringOr(in.AuthMode, AuthNone),
		Username:              stringOr(in.Username, ""),
		ForwardAuthOnRedirect: boolOr(in.ForwardAuthOnRedirect, false),
		OutboundProxy:         OutboundProxy{Mode: ProxyDefault},
		ConnectTimeoutMs:      intOr(in.ConnectTimeoutMs, 10000),
		ReadTimeoutMs:         intOr(in.ReadTimeoutMs, 15000),
		CacheFillAction:       stringOr(in.CacheFillAction, FillRead),
		DownloadOnProbe:       boolOr(in.DownloadOnProbe, true),
	}
	r.url(&s, in)
	r.credentials(&s, in)
	r.clientCertificate(&s, in)
	r.headers(&s, in)
	r.proxy(&s, in)
	r.rng("/remote/connectTimeoutMs", s.ConnectTimeoutMs, 1000, 120000, errs.UnitMilliseconds)
	r.rng("/remote/readTimeoutMs", s.ReadTimeoutMs, 1000, 600000, errs.UnitMilliseconds)
	r.sourceNetwork(&s, in)
	r.privateAddresses(&s, in)
	r.sources(&s, in)
	r.oneOf("/remote/cacheFillAction", s.CacheFillAction, FillRead, FillDeploy)
	r.cache(&s, in)
	r.integrity(&s, in)
	r.availability(&s, in)
	r.limits(&s, in)
	r.mirror(&s, in)
	r.delivery(&s, in)
	r.syncs(&s, in)
	return s
}

// url resolves url and extraHosts. An omitted url takes the format's default
// preset; an omitted extraHosts takes the hosts of the preset whose URL the
// upstream is, and none for any other URL (R-REPO-062, Q-REPO-322).
func (r *remoteResolver) url(s *RemoteSettings, in remoteInput) {
	def, _ := r.info.DefaultPreset()
	raw := stringOr(in.URL, def.URL)
	if raw == "" {
		r.v.put(errs.Required("/remote/url", "is required: the "+string(r.info.ID)+" format has no default upstream"))
	} else if norm, f := upstreamURLField("/remote/url", raw); f != nil {
		r.v.put(*f)
	} else {
		s.URL = norm
		if strings.HasPrefix(norm, "http://") {
			r.warn(WarnPlainHTTPUpstream, "/remote/url", "the upstream is reached over plain http: credentials and content cross the network unprotected")
		}
	}
	hosts := in.ExtraHosts
	if hosts == nil {
		hosts = []ExtraHost{}
		if preset, ok := r.info.PresetFor(s.URL); ok && s.URL != "" {
			for _, h := range preset.ExtraHosts {
				// A host the preset names as holding the upstream's token service receives the repository's credential
				// (R-OCI-021, R-REPO-033).
				hosts = append(hosts, ExtraHost{Pattern: h.Pattern, SendCredentials: h.SendCredentials})
			}
		}
	}
	if len(hosts) > maxExtraHosts {
		r.v.put(errs.AtMost("/remote/extraHosts", maxExtraHosts, errs.UnitEntries))
	}
	for i, h := range hosts {
		hosts[i].Pattern = hostpattern.Normalize(h.Pattern)
		if why := hostpattern.Check(hosts[i].Pattern); why != "" {
			r.v.add("/remote/extraHosts/"+strconv.Itoa(i)+"/pattern", errs.ReasonHost, why)
		} else if h.SendCredentials && !hostpattern.Confined(hosts[i].Pattern) {
			r.v.add("/remote/extraHosts/"+strconv.Itoa(i)+"/pattern", errs.ReasonCredentialPattern, hostPatternTooWide)
		}
	}
	s.ExtraHosts = hosts
}

// NormalizeUpstreamURL checks the upstream URL and returns it normalized: scheme
// and host in lower case, the default port removed, an empty path "/" (R-REPO-024);
// user information, a query and a fragment are refused.
// The reason is empty when the URL is valid. The import tooling applies the same
// rule to the source it copies from (R-IMP-002).
func NormalizeUpstreamURL(raw string) (norm, why string) {
	norm, why, _ = normalizeUpstreamURL(raw)
	return norm, why
}

// upstreamURLRule is the rule an upstream URL breaks, which its field error names (R-API-009).
type upstreamURLRule int

const (
	urlForm     upstreamURLRule = iota // not an absolute http or https URL with a host
	urlTooLong                         // longer than maxUpstreamURL
	urlUserinfo                        // user information, a query or a fragment
)

// upstreamURLField checks the upstream URL at pointer: the normalized URL, or the field error that says the rule it breaks.
func upstreamURLField(pointer, raw string) (string, *errs.FieldError) {
	norm, why, rule := normalizeUpstreamURL(raw)
	if why == "" {
		return norm, nil
	}
	f := errs.InvalidValue(pointer, errs.ReasonURL, why)
	switch rule {
	case urlTooLong:
		f = errs.AtMost(pointer, maxUpstreamURL, errs.UnitCharacters)
	case urlUserinfo:
		f = errs.InvalidValue(pointer, errs.ReasonURLNoUserinfo, why)
	}
	return "", &f
}

// normalizeUpstreamURL returns the one spelling an upstream address is stored in (R-REPO-024). The address is compared as text wherever a
// document is bound to it (Q-REPO-85600), so the spelling is the one url.URL gives back when it reads the stored text, and an address
// that has none is refused.
func normalizeUpstreamURL(raw string) (norm, why string, rule upstreamURLRule) {
	if raw == "" {
		return "", "is empty", urlForm
	}
	if len(raw) > maxUpstreamURL {
		return "", "at most " + strconv.Itoa(maxUpstreamURL) + " characters", urlTooLong
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "is not a valid URL", urlForm
	}
	u.Scheme = strings.ToLower(u.Scheme)
	switch {
	case u.Scheme != "http" && u.Scheme != "https", u.Hostname() == "":
		return "", "must be an absolute http or https URL with a host", urlForm
	case u.User != nil:
		return "", "must not carry user information: credentials belong in authMode, username and password", urlUserinfo
	case u.RawQuery != "" || u.ForceQuery:
		// Every reader of the configuration sees the url as written (Q-REPO-195).
		return "", "must not carry a query, not even a lone '?': a credential belongs in authMode, username and password, which are never shown", urlUserinfo
	case u.Fragment != "" || strings.Contains(raw, "#"):
		return "", "must not carry a fragment", urlUserinfo
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port == "" || (port == "80" && u.Scheme == "http") || (port == "443" && u.Scheme == "https") {
		u.Host = host
	} else {
		u.Host = host + ":" + port
	}
	if u.Path == "" && u.RawPath == "" {
		u.Path = "/"
	}
	norm = u.String()
	if again, err := url.Parse(norm); err != nil || again.String() != norm {
		return "", "is not a valid URL", urlForm
	}
	return norm, "", urlForm
}

// credentials resolves authMode, username and password.
func (r *remoteResolver) credentials(s *RemoteSettings, in remoteInput) {
	r.oneOf("/remote/authMode", s.AuthMode, AuthNone, AuthBasic, AuthBearer)
	if utf8.RuneCountInString(s.Username) > maxUsername {
		r.v.put(errs.AtMost("/remote/username", maxUsername, errs.UnitCharacters))
	}
	if strings.ContainsAny(s.Username, ":\r\n\x00") {
		r.v.put(errs.InvalidValue("/remote/username", errs.ReasonHeaderValue, "must not contain ':' or control characters (RFC 7617)"))
	}
	f := in.Password
	if f == nil {
		switch {
		case s.AuthMode == AuthBearer:
			r.v.add(fieldRemotePassword, errs.ReasonNeedsOther, "authMode bearer needs the token as the password")
		case s.AuthMode == AuthBasic && s.Username == "":
			r.v.add(fieldRemotePassword, errs.ReasonOneOfTwo, "authMode basic needs a username or a password")
		}
		return
	}
	switch {
	case f.badSet:
		r.v.add(fieldRemotePassword, errs.ReasonSecret, `"set" is the marker of a stored value and is only ever true`)
	case f.Value != nil && f.Ref != nil:
		r.v.add(fieldRemotePassword, errs.ReasonSecret, "give either value or secretRef, not both")
	case !r.secretVersion(f, fieldRemotePassword):
	case f.Value != nil:
		r.sealValue(s, f)
	case f.Ref != nil:
		if why := f.Ref.Valid(); why != "" {
			r.v.add(fieldRemotePassword+"/secretRef", errs.ReasonSecret, why)
			break
		}
		ref := *f.Ref
		r.bound(s, ref, fieldRemotePassword+"/secretRef")
		s.Password = &SecretField{Ref: &ref}
		r.pending = append(r.pending, pendingSecret{field: fieldRemotePassword, op: secretReference, ref: ref})
	case f.Set:
		s.Password = r.kept(fieldRemotePassword)
		r.pending = append(r.pending, pendingSecret{field: fieldRemotePassword, op: secretKeep})
	default:
		r.v.add(fieldRemotePassword, errs.ReasonSecret, `must hold "value" or "secretRef"`)
	}
}

// bound refuses a reference whose folder does not bind every host the credential goes to by the hop policy (Q-REPO-493): the
// upstream's host and the extraHosts entries with sendCredentials; and a reference that would travel there in clear text (Q-REPO-810).
// A redirect target and the scheme of an extra host are checked at the hop, where they are known.
func (r *remoteResolver) bound(s *RemoteSettings, ref SecretRef, pointer string) {
	rule := "is bound to the domain " + ref.Domain() + " by its folder and goes only to that host or one below it"
	if u, err := url.Parse(s.URL); err == nil && s.URL != "" {
		if !ref.BindsHost(u.Hostname()) {
			r.v.add(pointer, errs.ReasonCredentialHost, "the reference "+ref.File+" "+rule+"; the upstream host "+u.Hostname()+" is neither")
		}
		if !Confidential(u) {
			r.v.add(pointer, errs.ReasonHTTPS, "a mounted secret is sent over https only (http only to a loopback address), and the upstream "+
				u.Hostname()+" is reached over plain http; give the upstream an https URL, or give the secret as a value")
		}
	}
	for _, h := range s.ExtraHosts {
		if h.SendCredentials && !ref.BindsPattern(h.Pattern) {
			r.v.add(pointer, errs.ReasonCredentialHost, "the reference "+ref.File+" "+rule+"; the extra host "+h.Pattern+
				" receives credentials and can match a host outside it")
		}
	}
}

func (r *remoteResolver) sealValue(s *RemoteSettings, f *SecretField) {
	val := f.Value.Reveal()
	switch {
	case val == "":
		r.v.put(errs.Required(fieldRemotePassword+"/value", "must not be empty"))
	case len(val) > maxPasswordBytes:
		r.v.put(errs.AtMost(fieldRemotePassword+"/value", maxPasswordBytes, errs.UnitBytes))
	case strings.ContainsAny(val, "\r\n\x00"):
		r.v.add(fieldRemotePassword+"/value", errs.ReasonHeaderValue, "must not contain line breaks or NUL: it travels in a request header")
	default:
		s.Password = &SecretField{Set: true, Version: f.Version}
		r.pending = append(r.pending, pendingSecret{field: fieldRemotePassword, op: secretSeal, value: *f.Value})
	}
}

// proxy resolves outboundProxy (R-REPO-037): default and direct take no name, named takes the name of a definition, which the
// write's transaction checks (checkOutboundProxy).
func (r *remoteResolver) proxy(s *RemoteSettings, in remoteInput) {
	p := in.OutboundProxy
	if p == nil {
		return
	}
	s.OutboundProxy.Mode = stringOr(p.Mode, ProxyDefault)
	r.oneOf("/remote/outboundProxy/mode", s.OutboundProxy.Mode, ProxyDefault, ProxyDirect, ProxyNamed)
	switch {
	case s.OutboundProxy.Mode == ProxyNamed && (p.Name == nil || *p.Name == ""):
		r.v.put(errs.Required("/remote/outboundProxy/name", "the mode named takes the name of an outbound proxy"))
	case s.OutboundProxy.Mode == ProxyNamed && !proxyName.MatchString(*p.Name):
		r.v.add("/remote/outboundProxy/name", errs.ReasonUnknown, "no outbound proxy is named "+quoteName(*p.Name))
	case s.OutboundProxy.Mode == ProxyNamed:
		name := *p.Name
		s.OutboundProxy.Name = &name
	case p.Name != nil:
		r.v.put(errs.InvalidValue("/remote/outboundProxy/name", errs.ReasonNotForKind, "only the mode named takes a name"))
	}
}

// sourceNetwork resolves the prefix a replica takes its local address from
// (R-REPO-024, Q-REPO-9). A single-address prefix is accepted with a warning.
func (r *remoteResolver) sourceNetwork(s *RemoteSettings, in remoteInput) {
	if in.SourceNetwork == nil {
		return
	}
	p, err := netip.ParsePrefix(strings.TrimSpace(*in.SourceNetwork))
	if err != nil {
		r.v.add("/remote/sourceNetwork", errs.ReasonNetwork, "must be an IPv4 or IPv6 CIDR prefix such as 10.99.0.0/24; a single address cannot fit every replica")
		return
	}
	p = p.Masked()
	s.SourceNetwork = &p
	if p.Bits() == p.Addr().BitLen() {
		r.warn(WarnSourceNetworkSingle, "/remote/sourceNetwork",
			"the prefix holds a single address, which fits one replica at most; name the network the replicas' addresses come from")
	}
}

// privateAddresses resolves remote.privateAddresses (formats/generic.md R-GENERIC-033): a format without package names reads any
// path a reader names and keeps the raw answer, so its remote reaches the private ranges only when the flag says so, false by
// default. Every other format asks only its protocol's paths: the member is not applicable and stays null.
func (r *remoteResolver) privateAddresses(s *RemoteSettings, in remoteInput) {
	if r.info.PackageNames {
		if in.PrivateAddresses != nil {
			r.notApplicable("/remote/privateAddresses", "the "+string(r.info.ID)+
				" format asks only its protocol's paths, so its remote reaches the private ranges as every remote does (R-REPO-038)")
		}
		return
	}
	v := boolOr(in.PrivateAddresses, false)
	s.PrivateAddresses = &v
}

func (r *remoteResolver) cache(s *RemoteSettings, in remoteInput) {
	var c remoteCacheInput
	if in.Cache != nil {
		c = *in.Cache
	}
	s.Cache = RemoteCache{
		StoreArtifacts:                boolOr(c.StoreArtifacts, true),
		MetadataTTLSeconds:            intOr(c.MetadataTTLSeconds, ptrOr(r.info.DefaultMetadataTTLSeconds)),
		MetadataRefreshTimeoutSeconds: intOr(c.MetadataRefreshTimeoutSeconds, 60),
		NotFoundTTLSeconds:            intOr(c.NotFoundTTLSeconds, ptrOr(r.info.DefaultNotFoundTTLSeconds)),
		MaxStaleSeconds:               intOr(c.MaxStaleSeconds, 0),
		UnusedRetentionHours:          intOr(c.UnusedRetentionHours, 0),
	}
	r.rng("/remote/cache/metadataTtlSeconds", s.Cache.MetadataTTLSeconds, 0, 2592000, errs.UnitSeconds)
	r.rng("/remote/cache/metadataRefreshTimeoutSeconds", s.Cache.MetadataRefreshTimeoutSeconds, 1, 600, errs.UnitSeconds)
	r.rng("/remote/cache/notFoundTtlSeconds", s.Cache.NotFoundTTLSeconds, 0, 86400, errs.UnitSeconds)
	r.rng("/remote/cache/maxStaleSeconds", s.Cache.MaxStaleSeconds, 0, 31536000, errs.UnitSeconds)
	r.rng("/remote/cache/unusedRetentionHours", s.Cache.UnusedRetentionHours, 0, 87600, errs.UnitHours)
	if h := s.Cache.UnusedRetentionHours; h > 0 && h <= 87600 {
		// The task remote-cache-cleanup removes cached content no client used for this period, files and metadata documents (storage.md
		// R-STOR-045). What the upstream no longer has does not come back: a remote otherwise keeps it (D11).
		r.warn(WarnUnusedRetention, "/remote/cache/unusedRetentionHours",
			"cached content no client used for this period is removed by the task remote-cache-cleanup; what the upstream no longer has cannot be fetched again")
	}
}

// passThrough holds cache.storeArtifacts false, pass-through (R-REPO-044), to where it can hold: a format that declares it
// (catalog.Facts.PassThrough; the refusal gives the reason of one that does not, NoPassThrough), a remote that is no mirror, and a repository whose own malware, signature and image gates need no stored
// copy (Q-REPO-595, Q-REPO-617): an artifact that is never stored is never checked, and a gate that let it through would be no gate.
func (r *remoteResolver) passThrough(s *RemoteSettings, d *Document) {
	if s.Cache.StoreArtifacts {
		return
	}
	const at = "/remote/cache/storeArtifacts"
	if !r.info.PassThrough {
		r.notApplicable(at, "a remote repository of the "+string(r.info.ID)+" format cannot pass artifacts through: "+r.info.NoPassThrough)
	}
	if s.Mode == ModeMirror {
		r.notApplicable(at, "a mirror stores every artifact it discovers, so it cannot pass artifacts through")
	}
	if malwareOnlyChecked(d.Malware) {
		r.notApplicable(at, "malware.onlyChecked serves only checked artifacts, and an artifact that is passed through is never stored to be checked")
	}
	if signatureGateOf(d.Signatures).OnlyVerified {
		r.notApplicable(at, "signatures.onlyVerified serves only artifacts with a verified signature, and an artifact that is passed through is never stored to be verified")
	}
	if v := d.Vulnerabilities; r.info.ImageEcosystem != "" && v != nil && v.Enabled && v.OnMissingData == vuln.MissingBlock {
		r.notApplicable(at, "vulnerabilities.onMissingData block serves only scanned images, and an image whose layers are passed through is never stored to be scanned")
	}
}

func (r *remoteResolver) integrity(s *RemoteSettings, in remoteInput) {
	var i remoteIntegrityInput
	if in.Integrity != nil {
		i = *in.Integrity
	}
	s.Integrity = RemoteIntegrity{
		ChecksumPolicy:              stringOr(i.ChecksumPolicy, ChecksumVerifyIfAvailable),
		BlockUnexpectedContentTypes: boolOr(i.BlockUnexpectedContentTypes, true),
		AllowedContentTypes:         i.AllowedContentTypes,
	}
	if s.Integrity.AllowedContentTypes == nil {
		s.Integrity.AllowedContentTypes = []string{}
	}
	r.oneOf("/remote/integrity/checksumPolicy", s.Integrity.ChecksumPolicy,
		ChecksumVerifyIfAvailable, ChecksumRequire, ChecksumIgnore, ChecksumPassThrough)
	if s.Integrity.ChecksumPolicy == ChecksumRequire && r.info.ChecksumRequireUnsupported {
		r.notApplicable("/remote/integrity/checksumPolicy",
			"the "+string(r.info.ID)+" format's upstream announces no digest to verify against, so \"require\" would refuse every artifact")
	}
	if r.info.ChecksumAlwaysVerified && (s.Integrity.ChecksumPolicy == ChecksumIgnore || s.Integrity.ChecksumPolicy == ChecksumPassThrough) {
		r.notApplicable("/remote/integrity/checksumPolicy",
			"the "+string(r.info.ID)+" format always verifies the digest its package document announces, so \""+s.Integrity.ChecksumPolicy+"\" would change nothing")
	}
	if len(s.Integrity.AllowedContentTypes) > maxContentTypes {
		r.v.put(errs.AtMost("/remote/integrity/allowedContentTypes", maxContentTypes, errs.UnitEntries))
	}
	for k, t := range s.Integrity.AllowedContentTypes {
		if !mediaType.MatchString(t) {
			r.v.put(errs.InvalidValue("/remote/integrity/allowedContentTypes/"+strconv.Itoa(k), errs.ReasonMediaType,
				"must be a lower-case media type such as text/html, without parameters"))
		}
	}
}

func (r *remoteResolver) availability(s *RemoteSettings, in remoteInput) {
	var a availabilityInput
	if in.Availability != nil {
		a = *in.Availability
	}
	s.Availability = Availability{
		Mode:               stringOr(a.Mode, AvailabilityOnline),
		FailureThreshold:   intOr(a.FailureThreshold, 5),
		CircuitOpenSeconds: intOr(a.CircuitOpenSeconds, 300),
	}
	r.oneOf("/remote/availability/mode", s.Availability.Mode, AvailabilityOnline, AvailabilityOffline)
	r.rng("/remote/availability/failureThreshold", s.Availability.FailureThreshold, 1, 100, errs.UnitNumber)
	r.rng("/remote/availability/circuitOpenSeconds", s.Availability.CircuitOpenSeconds, 0, 86400, errs.UnitSeconds)
}

func (r *remoteResolver) limits(s *RemoteSettings, in remoteInput) {
	var l remoteLimitsInput
	if in.Limits != nil {
		l = *in.Limits
	}
	s.Limits = RemoteLimits{
		MaxArtifactBytes: l.MaxArtifactBytes.v, MaxMetadataBytes: l.MaxMetadataBytes,
		MaxConcurrentFetches: intOr(l.MaxConcurrentFetches, 64), MaxUpstreamRequestsPerMinute: l.MaxUpstreamRequestsPerMinute.v,
	}
	if n := r.info.PresetPace(s.URL); !l.MaxUpstreamRequestsPerMinute.set && n > 0 {
		s.Limits.MaxUpstreamRequestsPerMinute = &n
	}
	if !l.MaxArtifactBytes.set && r.info.DefaultMaxArtifactBytes != nil {
		// The format's limit is stored as the value in the field (Q-HF-11); an explicit null keeps the system value.
		v := *r.info.DefaultMaxArtifactBytes
		s.Limits.MaxArtifactBytes = &v
	}
	for _, b := range []struct {
		pointer string
		v       *int64
	}{{"/remote/limits/maxArtifactBytes", s.Limits.MaxArtifactBytes}, {"/remote/limits/maxMetadataBytes", s.Limits.MaxMetadataBytes}} {
		if b.v != nil && *b.v < 1 {
			r.v.put(errs.AtLeast(b.pointer, 1, errs.UnitBytes))
		}
	}
	r.rng("/remote/limits/maxConcurrentFetches", s.Limits.MaxConcurrentFetches, 1, 4096, errs.UnitNumber)
	if n := s.Limits.MaxUpstreamRequestsPerMinute; n != nil {
		r.rng("/remote/limits/maxUpstreamRequestsPerMinute", *n, 1, catalog.MaxUpstreamRequestsPerMinute, errs.UnitNumber)
	}
}
