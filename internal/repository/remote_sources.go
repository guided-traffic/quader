package repository

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
)

// RemoteSources is remote.sources (formats/terraform.md R-TF-017, Q-TF-105 to Q-TF-107): the access of a remote to the sources its
// upstream's documents name on other hosts, for a format whose catalog entry has SourceAccess (Terraform). Each credential is a secret
// field: given as a value, sealed at once, shown again only as {"set": true}. Every member is optional; without it a source is fetched
// anonymous, and an SSH host without pinned keys is not fetched at all.
type RemoteSources struct {
	SSH RemoteSSH `json:"ssh"`
	S3  RemoteS3  `json:"s3"`
	GCS RemoteGCS `json:"gcs"`
}

// RemoteSSH is remote.sources.ssh (Q-TF-105): the private key the remote signs in with over SSH, and the host keys it pins, in the form
// of OpenSSH's known_hosts. The key goes to the hosts the known hosts name and to no other; a host whose key is not pinned is not fetched.
type RemoteSSH struct {
	PrivateKey *SecretField `json:"privateKey"`
	KnownHosts string       `json:"knownHosts"`
	// AllowedRepositories are the repositories the key may read (source_lists.go); empty for every one it can.
	AllowedRepositories []string `json:"allowedRepositories"`
}

// RemoteS3 is remote.sources.s3 (Q-TF-106): an access key that signs the requests to S3's hosts (amazonaws.com) and to the extra hosts
// with sendCredentials (an S3-compatible endpoint), over https.
type RemoteS3 struct {
	AccessKeyID     string       `json:"accessKeyId"`
	SecretAccessKey *SecretField `json:"secretAccessKey"`
	// AllowedBuckets are the buckets and folders the key may read (source_lists.go); empty for every one it can.
	AllowedBuckets []string `json:"allowedBuckets"`
}

// RemoteGCS is remote.sources.gcs (Q-TF-107): the JSON key of a Google service account, whose tokens go to storage.googleapis.com and
// www.googleapis.com alone.
type RemoteGCS struct {
	ServiceAccountKey *SecretField `json:"serviceAccountKey"`
	// AllowedBuckets are the buckets and folders the account's tokens may read (source_lists.go); empty for every one they can.
	AllowedBuckets []string `json:"allowedBuckets"`
}

// The secret fields of remote.sources: the JSON pointers that key their repository_secrets rows.
const (
	FieldSourcesSSHKey    = "/remote/sources/ssh/privateKey"
	FieldSourcesS3Secret  = "/remote/sources/s3/secretAccessKey"
	FieldSourcesGCSKey    = "/remote/sources/gcs/serviceAccountKey"
	maxSourceKeyBytes     = 8 << 10
	maxKnownHostsBytes    = 64 << 10
	maxKnownHostsEntries  = 100
	maxAccessKeyIDLength  = 128
	maxSecretAccessKeyLen = 256
	// GoogleTokenURI is the one token endpoint a service-account key may name: Google's OAuth 2.0 endpoint.
	GoogleTokenURI = "https://oauth2.googleapis.com/token" //nolint:gosec // an endpoint's address, no credential
)

// IsSourceSecret reports whether field is a secret of remote.sources, which is no request header (the upstream test sends none of them).
func IsSourceSecret(field string) bool {
	return field == FieldSourcesSSHKey || field == FieldSourcesS3Secret || field == FieldSourcesGCSKey
}

// S3Domains are the domains of Amazon S3's hosts, to which the S3 key goes without sendCredentials, over https. The client that signs
// (internal/proxy/upstream) and the rule that asks for a kept key again (Q-TF-120) read them.
func S3Domains() []string { return []string{".amazonaws.com", ".amazonaws.com.cn"} }

// GoogleStorageHosts are the hosts of Google's storage JSON API, the only ones a service account's token goes to; read as S3Domains.
func GoogleStorageHosts() []string { return []string{"www.googleapis.com", "storage.googleapis.com"} }

// reachesS3 reports whether an extra host can be a host of Amazon S3: any name in Amazon's domains counts.
func reachesS3(h ExtraHost) bool {
	return slices.ContainsFunc(S3Domains(), func(d string) bool { return canEndIn(h.Pattern, d) })
}

// reachesGoogleStorage reports whether an extra host can be a host of Google's storage.
func reachesGoogleStorage(h ExtraHost) bool {
	return slices.ContainsFunc(GoogleStorageHosts(), func(host string) bool {
		ok, err := path.Match(h.Pattern, host)
		return ok || err != nil
	})
}

// canEndIn reports whether a host pattern matches some name that ends in suffix. It walks both from their ends: up to the pattern's last
// * every character stands for itself and ? for any one, and a * takes whatever is left of the suffix.
func canEndIn(pattern, suffix string) bool {
	for i := 1; i <= len(suffix); i++ {
		if i > len(pattern) {
			return false
		}
		switch c := pattern[len(pattern)-i]; c {
		case '*':
			return true
		case '?', suffix[len(suffix)-i]:
		default:
			return false
		}
	}
	return true
}

type sourcesInput struct {
	SSH *struct {
		PrivateKey          *SecretField `json:"privateKey"`
		KnownHosts          *string      `json:"knownHosts"`
		AllowedRepositories []string     `json:"allowedRepositories"`
	} `json:"ssh"`
	S3 *struct {
		AccessKeyID     *string      `json:"accessKeyId"`
		SecretAccessKey *SecretField `json:"secretAccessKey"`
		AllowedBuckets  []string     `json:"allowedBuckets"`
	} `json:"s3"`
	GCS *struct {
		ServiceAccountKey *SecretField `json:"serviceAccountKey"`
		AllowedBuckets    []string     `json:"allowedBuckets"`
	} `json:"gcs"`
}

// sources resolves remote.sources: present, every member, for a format with SourceAccess; not applicable for every other.
func (r *remoteResolver) sources(s *RemoteSettings, in remoteInput) {
	if !r.info.SourceAccess {
		if in.Sources != nil {
			r.notApplicable("/remote/sources", "the "+string(r.info.ID)+" format's upstream names no sources on other hosts")
		}
		return
	}
	out := RemoteSources{
		SSH: RemoteSSH{AllowedRepositories: []string{}}, S3: RemoteS3{AllowedBuckets: []string{}}, GCS: RemoteGCS{AllowedBuckets: []string{}},
	}
	if in.Sources != nil {
		if x := in.Sources.SSH; x != nil {
			out.SSH.KnownHosts = r.knownHosts(stringOr(x.KnownHosts, ""))
			out.SSH.PrivateKey = r.sourceSecret(FieldSourcesSSHKey, x.PrivateKey, checkSSHKey)
			if out.SSH.PrivateKey != nil && out.SSH.KnownHosts == "" {
				r.v.put(errs.Required("/remote/sources/ssh/knownHosts", "an SSH key needs the host keys of the hosts it is used for"))
			}
			out.SSH.AllowedRepositories = r.sourceList(fieldAllowedRepositories, x.AllowedRepositories, repositoryEntry(out.SSH.KnownHosts))
		}
		if x := in.Sources.S3; x != nil {
			out.S3.AccessKeyID = strings.TrimSpace(stringOr(x.AccessKeyID, ""))
			out.S3.SecretAccessKey = r.sourceSecret(FieldSourcesS3Secret, x.SecretAccessKey, checkS3Secret)
			switch {
			case len(out.S3.AccessKeyID) > maxAccessKeyIDLength || strings.IndexFunc(out.S3.AccessKeyID, notPrintable) >= 0:
				r.v.put(errs.InvalidValue("/remote/sources/s3/accessKeyId", errs.ReasonSyntax, "at most 128 printable characters without spaces"))
			case out.S3.AccessKeyID == "" && out.S3.SecretAccessKey != nil:
				r.v.put(errs.Required("/remote/sources/s3/accessKeyId", "a secret access key needs its access key ID"))
			case out.S3.AccessKeyID != "" && out.S3.SecretAccessKey == nil:
				r.v.add(FieldSourcesS3Secret, errs.ReasonNeedsOther, "an access key ID needs its secret access key")
			}
			out.S3.AllowedBuckets = r.sourceList(fieldAllowedS3Buckets, x.AllowedBuckets, bucketEntry)
		}
		if x := in.Sources.GCS; x != nil {
			out.GCS.ServiceAccountKey = r.sourceSecret(FieldSourcesGCSKey, x.ServiceAccountKey, checkServiceAccountKey)
			out.GCS.AllowedBuckets = r.sourceList(fieldAllowedGCSBuckets, x.AllowedBuckets, bucketEntry)
		}
	}
	s.Sources = &out
}

// sourceSecret resolves a secret field of remote.sources: a value is checked and sealed, {"set": true} keeps the stored one. A secretRef
// is not taken: the remote's source credentials are values the repository holds. check answers why it refuses a value, "" for one it takes,
// and the reason that goes with it.
func (r *remoteResolver) sourceSecret(field string, f *SecretField, check func(string) (errs.Reason, string)) *SecretField {
	switch {
	case f == nil:
		return nil
	case f.badSet:
		r.v.add(field, errs.ReasonSecret, `"set" is the marker of a stored value and is only ever true`)
	case f.Ref != nil:
		r.v.add(field+"/secretRef", errs.ReasonValueNeeded, "a source credential is given as a value")
	case !r.secretVersion(f, field):
	case f.Value != nil:
		if reason, why := check(f.Value.Reveal()); why != "" {
			r.v.add(field+"/value", reason, why)
			return nil
		}
		r.pending = append(r.pending, pendingSecret{field: field, op: secretSeal, value: *f.Value})
		return &SecretField{Set: true, Version: f.Version}
	case f.Set:
		r.pending = append(r.pending, pendingSecret{field: field, op: secretKeep})
		return r.kept(field)
	default:
		r.v.add(field, errs.ReasonSecret, `must hold "value"`)
	}
	return nil
}

func notPrintable(r rune) bool { return r <= ' ' || r == 0x7f || !unicode.IsPrint(r) }

// checkSSHKey: an unencrypted private key OpenSSH reads, at most 8 KiB.
func checkSSHKey(v string) (errs.Reason, string) {
	if len(v) == 0 || len(v) > maxSourceKeyBytes {
		return errs.ReasonSecret, "must be a private key of at most 8 KiB"
	}
	_, err := outbound.ParseSSHKey([]byte(v))
	switch {
	case errors.Is(err, outbound.ErrSSHKeyWeak):
		return errs.ReasonWeakKey, err.Error()
	case err != nil:
		return errs.ReasonSecret, err.Error()
	}
	return errs.ReasonSecret, ""
}

func checkS3Secret(v string) (errs.Reason, string) {
	if v == "" || len(v) > maxSecretAccessKeyLen || strings.IndexFunc(v, notPrintable) >= 0 {
		return errs.ReasonSecret, "must be at most 256 printable characters without spaces"
	}
	return errs.ReasonSecret, ""
}

// ServiceAccountKey is the part of a Google service account's JSON key that Quader reads.
type ServiceAccountKey struct {
	Type         string `json:"type"`
	ClientEmail  string `json:"client_email"`
	PrivateKeyID string `json:"private_key_id"`
	PrivateKey   string `json:"private_key"`
	TokenURI     string `json:"token_uri"`
	// RSA is PrivateKey read: Google's service-account keys are RSA keys, and the token's JWT is signed with RS256.
	RSA *rsa.PrivateKey `json:"-"`
}

// ParseServiceAccountKey reads a service account's JSON key: of the type service_account, with its email and an RSA key in PKCS #8, and
// with Google's token endpoint or none.
func ParseServiceAccountKey(v string) (ServiceAccountKey, string) {
	var k ServiceAccountKey
	if len(v) == 0 || len(v) > maxSourceKeyBytes || json.Unmarshal([]byte(v), &k) != nil {
		return k, "must be the JSON key of a service account, at most 8 KiB"
	}
	if k.Type != "service_account" || k.ClientEmail == "" {
		return k, `must be a key of the type "service_account" with its client_email`
	}
	if k.TokenURI != "" && k.TokenURI != GoogleTokenURI {
		return k, "names the token endpoint " + strconv.Quote(k.TokenURI) + ": Quader asks " + GoogleTokenURI + " alone"
	}
	b, _ := pem.Decode([]byte(k.PrivateKey))
	if b == nil {
		return k, "holds no private key in PEM"
	}
	key, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		return k, "holds a private key that is not PKCS #8"
	}
	rk, ok := key.(*rsa.PrivateKey)
	if !ok {
		return k, "holds a private key that is not an RSA key"
	}
	k.RSA = rk
	return k, ""
}

func checkServiceAccountKey(v string) (errs.Reason, string) {
	_, why := ParseServiceAccountKey(v)
	return errs.ReasonSecret, why
}

// knownHosts checks remote.sources.ssh.knownHosts and returns it canonical: one entry per line, comments and blank lines dropped. An entry
// names its hosts in plain (a name, an address, or [host]:port); hashed names, wildcards, negations and the markers @cert-authority and
// @revoked are refused, so that the list says which hosts the key goes to.
func (r *remoteResolver) knownHosts(raw string) string {
	const at = "/remote/sources/ssh/knownHosts"
	if len(raw) > maxKnownHostsBytes {
		r.v.put(errs.AtMost(at, maxKnownHostsBytes, errs.UnitBytes))
		return ""
	}
	var lines []string
	for i, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if why := checkKnownHost(line); why != "" {
			r.v.put(errs.InvalidValue(at, errs.ReasonSyntax, "line "+strconv.Itoa(i+1)+" "+why))
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) > maxKnownHostsEntries {
		r.v.put(errs.AtMost(at, maxKnownHostsEntries, errs.UnitEntries))
	}
	return strings.Join(lines, "\n")
}

func checkKnownHost(line string) string {
	marker, hosts, _, _, _, err := ssh.ParseKnownHosts([]byte(line))
	switch {
	case err != nil:
		return "is no known_hosts entry (<host>[,<host>…] <key type> <base64 key>)"
	case marker != "":
		return "has the marker @" + marker + ": only plain host keys are pinned"
	}
	for _, h := range hosts {
		if _, _, ok := KnownHost(h); !ok {
			return "names the host " + strconv.Quote(h) + ": a host is named in plain, as a name, an address or [host]:port"
		}
	}
	return ""
}

// KnownHost reads one host of a known_hosts entry: a name or an address, or [host]:port; the port is 22 without one.
func KnownHost(h string) (host string, port int, ok bool) {
	port = 22
	if strings.HasPrefix(h, "[") {
		end := strings.Index(h, "]:")
		if end < 0 {
			return "", 0, false
		}
		p, err := strconv.Atoi(h[end+2:])
		if err != nil || p < 1 || p > 65535 {
			return "", 0, false
		}
		h, port = h[1:end], p
	}
	if h == "" || strings.ContainsAny(h, "*?!|[] ") {
		return "", 0, false
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.String(), port, true
	}
	return strings.ToLower(h), port, true
}

// knownHostNames are the hosts a known_hosts text names, each as host:port.
func knownHostNames(knownHosts string) []string {
	var out []string
	for _, line := range strings.Split(knownHosts, "\n") {
		_, hosts, _, _, _, err := ssh.ParseKnownHosts([]byte(line))
		if err != nil {
			continue
		}
		for _, h := range hosts {
			if name, p, ok := KnownHost(h); ok {
				out = append(out, net.JoinHostPort(name, strconv.Itoa(p)))
			}
		}
	}
	return out
}

// PinnedKeys are the host keys knownHosts pins for host and port.
func PinnedKeys(knownHosts, host string, port int) []ssh.PublicKey {
	host = strings.ToLower(host)
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	var out []ssh.PublicKey
	for _, line := range strings.Split(knownHosts, "\n") {
		_, hosts, key, _, _, err := ssh.ParseKnownHosts([]byte(line))
		if err != nil {
			continue
		}
		for _, h := range hosts {
			if name, p, ok := KnownHost(h); ok && name == host && p == port {
				out = append(out, key)
				break
			}
		}
	}
	return out
}
