package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/netip"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
)

// The settings of a remote repository (R-REPO-024) live in the `remote` section of
// the configuration document. The section is stored in repositories.config in its
// canonical form: every member present, the defaults of the format catalog
// applied, the URL normalized, and every secret field reduced to the marker
// {"set": true} or to its reference. The secret values themselves are in
// repository_secrets, sealed (R-REPO-033, secrets_store.go).

// The values of the enumerated members.
const (
	AuthNone   = "none"
	AuthBasic  = "basic"
	AuthBearer = "bearer"

	// FillRead and FillDeploy are the values of cacheFillAction: the action a
	// caller needs to make the repository fetch from the upstream (R-AUTHZ-008).
	FillRead   = "read"
	FillDeploy = "deploy"

	ChecksumVerifyIfAvailable = "verify-if-available"
	ChecksumRequire           = "require"
	ChecksumIgnore            = "ignore"
	ChecksumPassThrough       = "pass-through"

	AvailabilityOnline  = "online"
	AvailabilityOffline = "offline"

	ProxyDefault = "default"
	ProxyDirect  = "direct"
	ProxyNamed   = "named"

	// ModePullThrough and ModeMirror are the values of remote.mode (R-REPO-050): pull-through is the default; a
	// mirror adds the background passes of R-REPO-053.
	ModePullThrough = "pullThrough"
	ModeMirror      = "mirror"

	// The values of remote.mirror.discovery (R-REPO-051): auto tries feed, listing and names in that order.
	DiscoveryAuto    = "auto"
	DiscoveryFeed    = "feed"
	DiscoveryListing = "listing"
	DiscoveryNames   = "names"
)

// RemoteSettings is the effective `remote` section of a remote repository: what
// the stored document holds, parsed once per snapshot entry (Repository.Remote).
// The JSON form is the stored and the returned one, so a secret field never
// carries its value in it.
type RemoteSettings struct {
	URL        string      `json:"url"`
	ExtraHosts []ExtraHost `json:"extraHosts"`
	AuthMode   string      `json:"authMode"`
	Username   string      `json:"username"`
	// Password is nil when unset. In the stored form it is {"set": true} or a
	// reference; the value of a request that carries one is only in Value.
	Password *SecretField `json:"password"`
	// ClientCertificate names a client certificate of Settings › Client certificates (R-REPO-034); nil for none.
	ClientCertificate *string `json:"clientCertificate"`
	// Headers are the custom request headers of the upstream (R-REPO-036), in the order given.
	Headers               []Header        `json:"headers"`
	ForwardAuthOnRedirect bool            `json:"forwardAuthOnRedirect"`
	OutboundProxy         OutboundProxy   `json:"outboundProxy"`
	ConnectTimeoutMs      int             `json:"connectTimeoutMs"`
	ReadTimeoutMs         int             `json:"readTimeoutMs"`
	SourceNetwork         *netip.Prefix   `json:"sourceNetwork"`
	CacheFillAction       string          `json:"cacheFillAction"`
	Cache                 RemoteCache     `json:"cache"`
	Integrity             RemoteIntegrity `json:"integrity"`
	Availability          Availability    `json:"availability"`
	Limits                RemoteLimits    `json:"limits"`
	// Mode is pullThrough or mirror (R-REPO-050). A stored section written before the member existed reads as
	// pullThrough (parseStoredRemote, Q-REPO-130).
	Mode string `json:"mode"`
	// Mirror holds the settings of the mirror mode; present in both modes, in effect in mode mirror only.
	Mirror MirrorSettings `json:"mirror"`
	// DownloadOnProbe: a request that names exactly one version or file without fetching its content starts the background
	// download of that version (R-REPO-065); true by default. A stored section written before the member existed reads as true
	// (parseStoredRemote).
	DownloadOnProbe bool `json:"downloadOnProbe"`
	// Delivery is remote.delivery: the delivery mode and the switches of the curation (remote-curation.md R-CUR-001, R-CUR-020). The
	// rules themselves are rows (remote_delivery_rules), not members of the document.
	Delivery DeliverySettings `json:"delivery"`
	// Syncs is remote.syncs: the interval, the pause and the byte bound of the repository's downloads kept in sync
	// (remote-curation.md R-CUR-027, R-CUR-020). The syncs themselves are rows (remote_download_syncs), not members of the document.
	Syncs SyncSettings `json:"syncs"`
	// PrivateAddresses is remote.privateAddresses (formats/generic.md R-GENERIC-033): whether a remote of a format without
	// package names may connect to the private ranges. Such a format stores false or true, false by default; nil is every other
	// format's, whose remote reaches them as R-REPO-038 says ([RemoteSettings.PrivateAddressesDenied]).
	PrivateAddresses *bool `json:"privateAddresses"`
	// Sources is remote.sources (formats/terraform.md R-TF-017): the access to the sources the upstream's documents name on other hosts,
	// for a format whose catalog entry has SourceAccess; nil for every other format.
	Sources *RemoteSources `json:"sources"`
}

// PrivateAddressesDenied reports whether the remote's connections refuse the private ranges: a format without package names
// whose remote.privateAddresses is off (R-GENERIC-033).
func (s RemoteSettings) PrivateAddressesDenied() bool {
	return s.PrivateAddresses != nil && !*s.PrivateAddresses
}

// SyncSettings is remote.syncs (remote-curation.md R-CUR-020, R-CUR-027): configuration of the repository, which only
// repositories:write-config and the project's Owner set (R-CUR-005); the syncs are set up by the holders of manage.
type SyncSettings struct {
	// IntervalSeconds is the time from one run of a sync to its next, the same for every sync of the repository (Q-CUR-242).
	IntervalSeconds int `json:"intervalSeconds"`
	// Paused: no sync of the repository starts a run; a run in progress goes on.
	Paused bool `json:"paused"`
	// MaxBytes is the repository's folded bytes at which its syncs start no run; nil: no bound of their own (Q-CUR-246).
	MaxBytes *int64 `json:"maxBytes"`
}

// The bounds and the default of remote.syncs (R-CUR-020): an hour by default, as the mirror's interval; five minutes to 30 days.
const (
	DefaultSyncIntervalSeconds = 3600
	minSyncInterval            = 300
	maxSyncInterval            = 2592000
)

// DefaultSyncSettings are the defaults of remote.syncs.
func DefaultSyncSettings() SyncSettings {
	return SyncSettings{IntervalSeconds: DefaultSyncIntervalSeconds}
}

// DeliverySettings is remote.delivery (remote-curation.md R-CUR-001, R-CUR-020): configuration of the repository, which only
// repositories:write-config and the project's Owner set (R-CUR-005, Q-CUR-11).
type DeliverySettings struct {
	// Mode is allExceptBlocked (the default) or onlyAllowed.
	Mode string `json:"mode"`
	// ExamineOnRequest: a new request entry starts a download for examination (R-CUR-015, Q-CUR-23).
	ExamineOnRequest bool `json:"examineOnRequest"`
	// ExaminedRetentionDays is the age after which what was fetched for examination and is still not delivered is removed (R-CUR-016),
	// 1 to 365.
	ExaminedRetentionDays int `json:"examinedRetentionDays"`
}

// The bounds and defaults of remote.delivery (R-CUR-020).
const (
	DefaultExaminedRetentionDays = 30
	maxExaminedRetentionDays     = 365
)

// DefaultDeliverySettings are the defaults of remote.delivery of a format with package names; one without them does not examine on a
// request (deliveryDefaults).
func DefaultDeliverySettings() DeliverySettings {
	return DeliverySettings{Mode: string(rc.AllExceptBlocked), ExamineOnRequest: true, ExaminedRetentionDays: DefaultExaminedRetentionDays}
}

// MirrorSettings is remote.mirror (R-REPO-050 to R-REPO-055). The members are present in the canonical section of every
// remote repository, with the defaults of [DefaultMirrorSettings] where a request omitted them.
type MirrorSettings struct {
	// Paused: no pass starts, and a running pass stops before its next package (R-REPO-053, Q-REPO-141).
	Paused bool `json:"paused"`
	// IntervalSeconds is the time from the start of one pass to the start of the next (R-REPO-053).
	IntervalSeconds int `json:"intervalSeconds"`
	// FullPassIntervalSeconds is the age of the last full pass after which the next pass is full; 0: only when an
	// incremental pass cannot run (R-REPO-051).
	FullPassIntervalSeconds int `json:"fullPassIntervalSeconds"`
	// Discovery is auto, feed, listing or names (R-REPO-051).
	Discovery string `json:"discovery"`
	// Concurrency is the ceiling of the pass's concurrent background fetches (R-REPO-054, R-REPO-055).
	Concurrency int `json:"concurrency"`
	// MaxVersionsPerPackage is the number of newest versions a pass stores per package; 0: all (R-REPO-051).
	MaxVersionsPerPackage int `json:"maxVersionsPerPackage"`
	// IncludePrereleases: whether a pass stores prerelease versions (R-REPO-051).
	IncludePrereleases bool `json:"includePrereleases"`
	// MaxBytes is the byte bound of the repository's stored content beyond which a pass adds nothing; nil: no bound of
	// its own (R-REPO-052).
	MaxBytes *int64 `json:"maxBytes"`
	// Include is the mirror's scope (remote-curation.md R-CUR-017, Q-CUR-5): name patterns of R-AUTHZ-005 folded by the format's name
	// rule, at most 100; empty is everything the rules deliver. A pass stores what the scope and the delivery rules both admit.
	Include []string `json:"include"`
}

// DefaultMirrorSettings are the defaults of remote.mirror (R-REPO-050).
func DefaultMirrorSettings() MirrorSettings {
	return MirrorSettings{
		IntervalSeconds: 3600, FullPassIntervalSeconds: 604800, Discovery: DiscoveryAuto, Concurrency: 4,
		IncludePrereleases: true, Include: []string{},
	}
}

// Mirrored reports whether the remote runs in mode mirror (R-REPO-050).
func (s RemoteSettings) Mirrored() bool { return s.Mode == ModeMirror }

// ExtraHost is an entry of remote.extraHosts: a host name pattern (path.Match
// syntax over the lower-case host, for example "*.nuget.org") that upstream
// metadata or redirects may point to (R-REPO-043). SendCredentials lets the
// upstream credentials go there too (R-REPO-033).
type ExtraHost struct {
	Pattern         string `json:"pattern"`
	SendCredentials bool   `json:"sendCredentials"`
}

// Header is a custom upstream request header of the stored section (R-REPO-036). The value of a header that is not sensitive is
// stored as it is; a sensitive one is a secret field (R-REPO-033) whose value is in repository_secrets under [Header.Field], and the
// section holds {"set": true} or the reference.
type Header struct {
	Name string
	// Value is the value of a header that is not sensitive.
	Value string
	// Secret is the value of a sensitive header: the marker or the reference.
	Secret    *SecretField
	Sensitive bool
}

// headerJSON is the JSON form of a header: value is a string, or a secret field when sensitive.
type headerJSON struct {
	Name      string          `json:"name"`
	Value     json.RawMessage `json:"value"`
	Sensitive bool            `json:"sensitive"`
}

// MarshalJSON writes the stored and the returned form: a sensitive value is never written.
func (h Header) MarshalJSON() ([]byte, error) {
	var v any = h.Value
	if h.Sensitive {
		f := SecretField{Set: true}
		if h.Secret != nil {
			f = *h.Secret
		}
		v = f
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.Marshal(headerJSON{Name: h.Name, Value: raw, Sensitive: h.Sensitive})
}

// UnmarshalJSON reads the stored form.
func (h *Header) UnmarshalJSON(b []byte) error {
	var w headerJSON
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*h = Header{Name: w.Name, Sensitive: w.Sensitive}
	if w.Sensitive {
		var f SecretField
		if err := json.Unmarshal(w.Value, &f); err != nil {
			return err
		}
		h.Secret = &f
		return nil
	}
	return json.Unmarshal(w.Value, &h.Value)
}

// Field is the key of a sensitive header's row in repository_secrets: /remote/headers/<name in lower case>/value. The row follows the
// header's name, not its place in the list, so a reordered list sent back with {"set": true} keeps every value with its header
// (Q-REPO-584); a name holds no "/" (an RFC 9110 token), and "~" is escaped as in a JSON pointer.
func (h Header) Field() string { return HeaderField(h.Name) }

// HeaderField is [Header.Field] of a header's name.
func HeaderField(name string) string {
	return fieldRemoteHeaders + "/" + strings.ReplaceAll(strings.ToLower(name), "~", "~0") + "/value"
}

// headerInput is the request form of a header: the value is read by the validation, as a string or a secret field.
type headerInput struct {
	Name      *string         `json:"name"`
	Value     json.RawMessage `json:"value"`
	Sensitive *bool           `json:"sensitive"`
}

// OutboundProxy selects the outbound proxy of the repository (R-REPO-037): default
// resolves per request, direct uses none. Named proxies are P1.
type OutboundProxy struct {
	Mode string  `json:"mode"`
	Name *string `json:"name,omitempty"`
}

// RemoteCache is remote.cache (R-REPO-027 to R-REPO-029, R-REPO-044, R-REPO-046).
type RemoteCache struct {
	StoreArtifacts                bool `json:"storeArtifacts"`
	MetadataTTLSeconds            int  `json:"metadataTtlSeconds"`
	MetadataRefreshTimeoutSeconds int  `json:"metadataRefreshTimeoutSeconds"`
	NotFoundTTLSeconds            int  `json:"notFoundTtlSeconds"`
	MaxStaleSeconds               int  `json:"maxStaleSeconds"`
	UnusedRetentionHours          int  `json:"unusedRetentionHours"`
}

// RemoteIntegrity is remote.integrity (R-REPO-041, R-REPO-042).
type RemoteIntegrity struct {
	ChecksumPolicy              string   `json:"checksumPolicy"`
	BlockUnexpectedContentTypes bool     `json:"blockUnexpectedContentTypes"`
	AllowedContentTypes         []string `json:"allowedContentTypes"`
}

// Availability is remote.availability (R-REPO-029, R-REPO-030).
type Availability struct {
	Mode               string `json:"mode"`
	FailureThreshold   int    `json:"failureThreshold"`
	CircuitOpenSeconds int    `json:"circuitOpenSeconds"`
}

// RemoteLimits is remote.limits (R-REPO-040). A nil size limit means the system
// value (proxy.max_artifact_bytes, proxy.max_metadata_bytes).
type RemoteLimits struct {
	MaxArtifactBytes     *int64 `json:"maxArtifactBytes"`
	MaxMetadataBytes     *int64 `json:"maxMetadataBytes"`
	MaxConcurrentFetches int    `json:"maxConcurrentFetches"`
	// MaxUpstreamRequestsPerMinute is the pace of the remote's upstream requests, shared by the remotes of its upstream host
	// (R-REPO-3270); nil for none.
	MaxUpstreamRequestsPerMinute *int `json:"maxUpstreamRequestsPerMinute"`
}

// SecretField is a secret member of the document (R-REPO-033). A request carries
// either {"value": …}, which is sealed at once, or {"secretRef": …}; a read shows
// {"set": true} for a sealed value and the reference itself. A client that sends
// back what it read therefore keeps the secret and neither blanks nor leaks it.
//
// A value may come with a version, a number of the writer's own: the stored marker keeps it, {"set": true, "version": n}, and a read
// answers it, so the writer sees that the stored value is still the one it sent. A value that comes without one replaces the version
// with none; a kept value keeps its version, whatever the request says of it ([Settings.keptVersions]).
type SecretField struct {
	// Value is the plaintext of a request. It is never part of the JSON form.
	Value *observability.Secret
	Ref   *SecretRef
	// Set is the read form of a sealed value, and the request form that keeps the
	// stored one.
	Set bool
	// Version is the version of the sealed value, nil for none.
	Version *int64

	// badSet records "set": false or a request with several forms, which the
	// validation reports as invalid_secret.
	badSet bool
}

// MarshalJSON renders the read form; the plaintext is never written.
func (f SecretField) MarshalJSON() ([]byte, error) {
	if f.Ref != nil {
		return json.Marshal(struct {
			SecretRef *SecretRef `json:"secretRef"`
		}{f.Ref})
	}
	return json.Marshal(struct {
		Set     bool   `json:"set"`
		Version *int64 `json:"version,omitempty"`
	}{true, f.Version})
}

// UnmarshalJSON reads a request or a stored form. Unknown members are errors.
func (f *SecretField) UnmarshalJSON(b []byte) error {
	var w struct {
		Value     *string    `json:"value"`
		SecretRef *SecretRef `json:"secretRef"`
		Set       *bool      `json:"set"`
		Version   *int64     `json:"version"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&w); err != nil {
		return err
	}
	*f = SecretField{Ref: w.SecretRef, Version: w.Version}
	if w.Value != nil {
		v := observability.Secret(*w.Value)
		f.Value = &v
	}
	if w.Set != nil {
		if !*w.Set {
			f.badSet = true
		}
		f.Set = *w.Set
	}
	return nil
}

// remoteInput is the request form of the `remote` section: every member a
// pointer or a nil-able slice, so that an omitted member takes its default. The
// shape is checked strictly when a document is decoded (checkRemoteShape); the
// values are checked by validateRemote.
type remoteInput struct {
	URL                   *string               `json:"url"`
	ExtraHosts            []ExtraHost           `json:"extraHosts"`
	AuthMode              *string               `json:"authMode"`
	Username              *string               `json:"username"`
	Password              *SecretField          `json:"password"`
	ClientCertificate     *string               `json:"clientCertificate"`
	Headers               []headerInput         `json:"headers"`
	ForwardAuthOnRedirect *bool                 `json:"forwardAuthOnRedirect"`
	OutboundProxy         *outboundProxyInput   `json:"outboundProxy"`
	ConnectTimeoutMs      *int                  `json:"connectTimeoutMs"`
	ReadTimeoutMs         *int                  `json:"readTimeoutMs"`
	SourceNetwork         *string               `json:"sourceNetwork"`
	PrivateAddresses      *bool                 `json:"privateAddresses"`
	CacheFillAction       *string               `json:"cacheFillAction"`
	Cache                 *remoteCacheInput     `json:"cache"`
	Integrity             *remoteIntegrityInput `json:"integrity"`
	Availability          *availabilityInput    `json:"availability"`
	Limits                *remoteLimitsInput    `json:"limits"`
	Mode                  *string               `json:"mode"`
	Mirror                *mirrorInput          `json:"mirror"`
	DownloadOnProbe       *bool                 `json:"downloadOnProbe"`
	Delivery              *deliveryInput        `json:"delivery"`
	Syncs                 *syncsInput           `json:"syncs"`
	Sources               *sourcesInput         `json:"sources"`
}

type syncsInput struct {
	IntervalSeconds *int   `json:"intervalSeconds"`
	Paused          *bool  `json:"paused"`
	MaxBytes        *int64 `json:"maxBytes"`
}

type deliveryInput struct {
	Mode                  *string `json:"mode"`
	ExamineOnRequest      *bool   `json:"examineOnRequest"`
	ExaminedRetentionDays *int    `json:"examinedRetentionDays"`
	// AllowSections are the sections a create allows, each a delivery rule (allowSections); no stored member.
	AllowSections []string `json:"allowSections"`
}

type mirrorInput struct {
	Paused                  *bool    `json:"paused"`
	IntervalSeconds         *int     `json:"intervalSeconds"`
	FullPassIntervalSeconds *int     `json:"fullPassIntervalSeconds"`
	Discovery               *string  `json:"discovery"`
	Concurrency             *int     `json:"concurrency"`
	MaxVersionsPerPackage   *int     `json:"maxVersionsPerPackage"`
	IncludePrereleases      *bool    `json:"includePrereleases"`
	MaxBytes                *int64   `json:"maxBytes"`
	Include                 []string `json:"include"`
}

type outboundProxyInput struct {
	Mode *string `json:"mode"`
	Name *string `json:"name"`
}

type remoteCacheInput struct {
	StoreArtifacts                *bool `json:"storeArtifacts"`
	MetadataTTLSeconds            *int  `json:"metadataTtlSeconds"`
	MetadataRefreshTimeoutSeconds *int  `json:"metadataRefreshTimeoutSeconds"`
	NotFoundTTLSeconds            *int  `json:"notFoundTtlSeconds"`
	MaxStaleSeconds               *int  `json:"maxStaleSeconds"`
	UnusedRetentionHours          *int  `json:"unusedRetentionHours"`
}

type remoteIntegrityInput struct {
	ChecksumPolicy              *string  `json:"checksumPolicy"`
	BlockUnexpectedContentTypes *bool    `json:"blockUnexpectedContentTypes"`
	AllowedContentTypes         []string `json:"allowedContentTypes"`
}

type availabilityInput struct {
	Mode               *string `json:"mode"`
	FailureThreshold   *int    `json:"failureThreshold"`
	CircuitOpenSeconds *int    `json:"circuitOpenSeconds"`
}

type remoteLimitsInput struct {
	MaxArtifactBytes             present[int64] `json:"maxArtifactBytes"`
	MaxMetadataBytes             *int64         `json:"maxMetadataBytes"`
	MaxConcurrentFetches         *int           `json:"maxConcurrentFetches"`
	MaxUpstreamRequestsPerMinute present[int]   `json:"maxUpstreamRequestsPerMinute"`
}

// present is a nullable member whose absence differs from its null: an omitted maxArtifactBytes takes the format's default
// (catalog.Facts.DefaultMaxArtifactBytes), an explicit null the system value (R-REPO-040, Q-HF-11); an omitted
// maxUpstreamRequestsPerMinute takes the pace of the preset on the upstream's host, an explicit null none (R-REPO-3270).
type present[T any] struct {
	set bool
	v   *T
}

// UnmarshalJSON runs only for a member the request holds, null included.
func (p *present[T]) UnmarshalJSON(b []byte) error {
	p.set = true
	return json.Unmarshal(b, &p.v)
}

// decodeRemote reads the `remote` section strictly: an object without a duplicate
// or an unknown member (R-REPO-008). An absent section is the empty one.
func decodeRemote(raw json.RawMessage) (remoteInput, error) {
	var in remoteInput
	if len(raw) == 0 {
		return in, nil
	}
	if err := decodeStrict(raw, &in); err != nil {
		return remoteInput{}, err
	}
	return in, nil
}

// checkRemoteShape is the 400 half of the validation of a remote section: its
// members are known and typed. The values follow in validate.
func checkRemoteShape(raw json.RawMessage) error {
	_, err := decodeRemote(raw)
	if e, ok := errs.As(err); ok {
		return invalidDocument("the remote section: %s", e.Detail)
	}
	return err
}

// Remote returns the parsed `remote` section of a remote repository: the effective
// settings, every member present. It is false for a repository of another class
// and for one whose stored section does not load (such a repository is disabled).
func (r Repository) Remote() (RemoteSettings, bool) {
	if r.remote == nil {
		return RemoteSettings{}, false
	}
	return *r.remote, true
}

// parseStoredRemote reads the canonical section of a stored document. The members of the mirror mode, downloadOnProbe and
// cache.storeArtifacts take their defaults first, so that a section stored before they existed, or written without them, reads back
// with them (R-REPO-050, Q-REPO-130, R-REPO-065, R-REPO-044); a member the stored section holds overwrites its default. A missing
// storeArtifacts is a remote that keeps its copies: pass-through is only what a section says.
func parseStoredRemote(raw json.RawMessage) (*RemoteSettings, error) {
	s := RemoteSettings{
		Mode: ModePullThrough, Mirror: DefaultMirrorSettings(), DownloadOnProbe: true, Delivery: DefaultDeliverySettings(), Syncs: DefaultSyncSettings(),
		Cache: RemoteCache{StoreArtifacts: true},
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if s.Mirror.Include == nil {
		s.Mirror.Include = []string{}
	}
	if _, err := url.Parse(s.URL); err != nil {
		return nil, err
	}
	return &s, nil
}

// maxSecretVersion is the largest version of a secret value: the largest integer every JSON reader holds exactly.
const maxSecretVersion = 1<<53 - 1

// versionProblem is why a request's secret field may not carry its version; "" when it may. A version names a value: a reference has
// none.
func (f SecretField) versionProblem() string {
	switch {
	case f.Version == nil:
		return ""
	case f.Ref != nil:
		return "a version belongs to a value, not to a secretRef"
	case *f.Version < 0 || *f.Version > maxSecretVersion:
		return "a version is a number from 0 to " + strconv.Itoa(maxSecretVersion)
	}
	return ""
}

// sealedMarkers are the markers of the sealed values of a parsed section, by the key of their rows (pendingSecret.field).
func (s *RemoteSettings) sealedMarkers() map[string]*SecretField {
	all := map[string]*SecretField{fieldRemotePassword: s.Password}
	for _, h := range s.Headers {
		if h.Sensitive {
			all[h.Field()] = h.Secret
		}
	}
	if s.Sources != nil {
		all[FieldSourcesSSHKey] = s.Sources.SSH.PrivateKey
		all[FieldSourcesS3Secret] = s.Sources.S3.SecretAccessKey
		all[FieldSourcesGCSKey] = s.Sources.GCS.ServiceAccountKey
	}
	maps.DeleteFunc(all, func(_ string, f *SecretField) bool { return f == nil || !f.Set })
	return all
}

// secretVersions are the versions of the sealed values of a stored remote section, by the key of their rows; a value without a
// version has no entry, and a section that does not load has none.
func secretVersions(raw json.RawMessage) map[string]int64 {
	out := map[string]int64{}
	if len(raw) == 0 {
		return out
	}
	s, err := parseStoredRemote(raw)
	if err != nil {
		return out
	}
	for field, f := range s.sealedMarkers() {
		if f.Version != nil {
			out[field] = *f.Version
		}
	}
	return out
}

// withoutSecretVersions is a stored remote section without the versions of its sealed values; a section that holds none as it is.
func withoutSecretVersions(raw json.RawMessage) (json.RawMessage, error) {
	if len(secretVersions(raw)) == 0 {
		return raw, nil
	}
	s, err := parseStoredRemote(raw)
	if err != nil {
		return nil, err
	}
	for _, f := range s.sealedMarkers() {
		f.Version = nil
	}
	return json.Marshal(s)
}

// upstreamIdentityChanged reports whether an update changed what the cached
// answers of a remote repository are evidence of (R-REPO-011): the upstream, the
// hosts it may point to, or the credentials it is asked with.
func upstreamIdentityChanged(before, after Document, secretWritten bool) bool {
	if secretWritten {
		return true
	}
	b, errB := parseStoredRemote(before.Remote)
	a, errA := parseStoredRemote(after.Remote)
	if errB != nil || errA != nil {
		return true // what cannot be compared is treated as changed
	}
	return b.URL != a.URL || b.AuthMode != a.AuthMode || b.Username != a.Username ||
		!reflect.DeepEqual(b.ExtraHosts, a.ExtraHosts) || !reflect.DeepEqual(b.ClientCertificate, a.ClientCertificate) ||
		!reflect.DeepEqual(b.Headers, a.Headers) || !reflect.DeepEqual(b.Password, a.Password)
}

// upstreamAddressChanged reports whether an update changed remote.url: what cannot be compared is treated as changed.
func upstreamAddressChanged(before, after Document) bool {
	b, errB := parseStoredRemote(before.Remote)
	a, errA := parseStoredRemote(after.Remote)
	return errB != nil || errA != nil || b.URL != a.URL
}

// upstreamEvidenceChanged reports whether an update changed a setting of the format's member that what the remote stored of its upstream
// was checked with (R-REPO-011, Q-REPO-720): a key or the name an upstream's signed files must carry, as the format declares them
// (catalog.Facts.UpstreamEvidence).
func (s *Service) upstreamEvidenceChanged(before, after Document) bool {
	e, known := s.cat.Lookup(after.Format)
	m, member := formatMemberOf(after.Format)
	if !known || !member {
		return false
	}
	return e.UpstreamEvidenceChanged(m.read(&before.Settings), m.read(&after.Settings))
}

// remoteUpdated writes what an update of a remote changes beside its row: its secrets, what is cached of its upstream and the ceiling
// it starts with. It returns the stored credentials the update replaced or removed, with the time of the write.
func (s *Service) remoteUpdated(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, id int64, before, after Document, repo Repository) (map[string]time.Time, error) {
	fields, err := s.replacedCredentials(ctx, qs, id, after.pending)
	if err != nil {
		return nil, err
	}
	if len(fields) > 0 || carriesCredentialValue(after.pending) {
		tx.SetValue(credentialReplacedKey{id}, true)
	}
	if before.Disabled && !after.Disabled {
		tx.SetValue(enabledKey{id}, true)
	}
	if err := s.writeSecrets(ctx, tx, id, after.pending); err != nil {
		return nil, err
	}
	replaced, err := credentialTimes(ctx, qs, id, fields, after.pending)
	if err != nil {
		return nil, err
	}
	if err := s.upstreamChanged(ctx, tx, c, before, after, repo); err != nil {
		return nil, err
	}
	if err := s.upstreamKeysChanged(ctx, tx, id, before, after); err != nil {
		return nil, err
	}
	return replaced, s.startCeiling(ctx, tx, qs, c, id, repo.Name, &before, after)
}

// upstreamKeysChanged calls the hook of changed upstream keys inside the transaction of an update.
func (s *Service) upstreamKeysChanged(ctx context.Context, tx meta.Tx, id int64, before, after Document) error {
	hook := s.remoteDeps().OnUpstreamKeysChanged
	now := upstreamKeysOf(&after)
	if hook == nil || now == upstreamKeysOf(&before) {
		return nil
	}
	return hook(ctx, tx, id, now == "")
}

// upstreamChanged calls the invalidation hook inside the transaction of an update.
func (s *Service) upstreamChanged(ctx context.Context, tx meta.Tx, c Caller, before, after Document, repo Repository) error {
	hook := s.remoteDeps().OnUpstreamChanged
	if hook == nil {
		return nil
	}
	change := UpstreamChange{Evidence: s.upstreamEvidenceChanged(before, after), Address: upstreamAddressChanged(before, after)}
	if c.product.account == nil && !change.Evidence && !upstreamIdentityChanged(before, after, hasUpstreamSecretWrites(after.pending)) {
		return nil
	}
	return hook(ctx, tx, c, repo, change)
}
