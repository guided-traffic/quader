// Package terraformstub is the counting test upstream of quader's remote Terraform repositories (formats/terraform.md R-TF-014 to
// R-TF-018): a stub registry that speaks service discovery, the provider registry protocol (versions, download answers, SHA256SUMS and
// its signature) and the module registry protocol (versions, the download answer's X-Terraform-Get), a release host that serves the
// zips, and a codeload route of GitHub's archive shape for the modules' locations. Everything is generated in code from a small corpus
// and two OpenPGP keys of testdata/, so nothing is recorded or downloaded, and every byte is the same on every run. It answers over TLS
// only, counts every request and fails on command (Mode).
//
// Hosts, told apart by the Host header on one listener:
//
//	the registry (every name that is none of the next three)
//	  /.well-known/terraform.json                                     {"modules.v1":"/v1/modules/","providers.v1":"/v1/providers/"}
//	  /v1/providers/<ns>/<type>/versions                              the versions with protocols and platforms
//	  /v1/providers/<ns>/<type>/<version>/download/<os>/<arch>        the download answer: absolute URLs on the release host, the
//	                                                                  zip's shasum and the upstream key
//	  /v1/modules/<ns>/<name>/<system>/versions                       {"modules":[{"versions":[...]}]}
//	  /v1/modules/<ns>/<name>/<system>/<version>/download             204, X-Terraform-Get: the version's location by its module's source:
//	                                                                  git::https://<github host>/<owner>/<repo>[//<dir>]?ref=<40 hex>,
//	                                                                  https://<registry>/archives/<ns>/<name>/<system>/<version>.tar.gz or
//	                                                                  git::https://<git host>/<owner>/<repo>.git?ref=v<version>
//	  /archives/<ns>/<name>/<system>/<version>.tar.gz                 an HTTPS archive: the version's tree at the archive's root
//	the release host (Config.ReleaseHost)    /<ns>/<type>/<version>/<file>: the zips, SHA256SUMS and SHA256SUMS.<id>.sig
//	the codeload host (Config.CodeloadHost)  /<owner>/<repo>/tar.gz/<ref>: the module's archive, one top directory
//	the GitHub host (Config.GitHubHost)      /<owner>/<repo>/archive/<ref>.tar.gz: 302 to the codeload host
//	the documentation host (Config.DocsHost) /registry/docs/providers/<ns>/<type>/v<version>/…: api.opentofu.org's index and pages
//	                                         (docs.go)
//	the Git host (Config.GitHost)            POST /<owner>/<repo>.git/git-upload-pack: Git's smart HTTP, protocol version 2 (gitstub), a
//	                                         repository with a tag v<version> per version
//
// The corpus: the providers hashicorp/null (3.2.3 and 3.2.4 on darwin_arm64, linux_amd64 and linux_arm64) and acme/tiny (0.1.0 on two
// Linux platforms), the module acme/network/aws (1.0.0 and 1.1.0) at its repository's root, the module acme/subnet/aws (2.0.0) in the
// subdirectory modules/subnet of its repository (SubnetDir), the module acme/vault/aws (3.0.0) at an HTTPS archive (ArchiveModule) and
// the module acme/dns/aws (4.0.0) in a Git repository at a tag (GitModule). AddVersion and DropVersion change what a provider lists,
// DropModuleVersion what a module has.
//
// Use it in a Go test through New and Start, or as a container (cmd/terraformstub, Containerfile); a test reads what the upstream saw
// through Counts and switches the failure cases with SetMode, or over the control API (/-/stub/) when the stub runs in a container.
package terraformstub

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/test/gitstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Default host names of the stub's hosts besides the registry.
const (
	// RegistryLoopbackHost is the registry's name when the stub listens on a loopback address.
	RegistryLoopbackHost = "registry.localhost"
	DefaultReleaseHost   = "releases.localhost"
	DefaultCodeloadHost  = "codeload.localhost"
	DefaultGitHubHost    = "github.localhost"
	DefaultDocsHost      = "docs.localhost"
	DefaultGitHost       = "git.localhost"
)

// Config configures a Server; the zero value serves the default corpus without a control API.
type Config struct {
	// ReleaseHost, CodeloadHost and GitHubHost are the host names (without port) of the three other hosts; empty means the Default
	// constants. The listener's certificate has to carry them, and a remote repository may reach the release host only as an extra
	// host.
	ReleaseHost  string
	CodeloadHost string
	GitHubHost   string
	// DocsHost is the name of the documentation host; empty means DefaultDocsHost.
	DocsHost string
	// GitHost is the name of the Git host; empty means DefaultGitHost.
	GitHost string
	// ControlToken enables the control API under /-/stub/ for requests with this bearer token; empty: there is none.
	ControlToken string
	// Logger receives one line per request; nil discards.
	Logger *slog.Logger
}

// Mode holds the failure switches. A list names providers ("<ns>/<type>"), or modules ("<ns>/<name>/<system>") where it says so, and
// applies to every version of each.
type Mode struct {
	// AlteredZip serves zips whose bytes differ from the SHA256SUMS line and the download answer's shasum.
	AlteredZip []string `json:"alteredZip,omitempty"`
	// AlteredSums serves a SHA256SUMS with a line more than the signature covers, so the signature does not verify.
	AlteredSums []string `json:"alteredSums,omitempty"`
	// UnknownKey signs SHA256SUMS with the stray key, which no download answer returns.
	UnknownKey []string `json:"unknownKey,omitempty"`
	// OtherKey signs SHA256SUMS with the stray key and returns that key alone, as an upstream that changed its key does.
	OtherKey []string `json:"otherKey,omitempty"`
	// NoKeys returns no key in the download answers, as an upstream that signs nothing does (registry.opentofu.org for some
	// providers); SHA256SUMS and its signature are still served.
	NoKeys []string `json:"noKeys,omitempty"`
	// LooseArchive names modules whose codeload archive has a file at its root beside the top directory, which no GitHub archive has.
	LooseArchive []string `json:"looseArchive,omitempty"`
	// DocsFail answers 500 for every documentation page of a provider but its overview.
	DocsFail []string `json:"docsFail,omitempty"`
	// DocsRefuse answers 403 for every documentation page of a provider but its overview: a refusal no retry changes.
	DocsRefuse []string `json:"docsRefuse,omitempty"`
	// DocsWithheld answers the documentation index of a provider as one whose source has no OSI-approved licence.
	DocsWithheld []string `json:"docsWithheld,omitempty"`
	// Down answers 503 to every request but the control API's.
	Down bool `json:"down,omitempty"`
}

func (m Mode) clone() Mode {
	return Mode{
		AlteredZip: slices.Clone(m.AlteredZip), AlteredSums: slices.Clone(m.AlteredSums), UnknownKey: slices.Clone(m.UnknownKey),
		OtherKey: slices.Clone(m.OtherKey), NoKeys: slices.Clone(m.NoKeys), LooseArchive: slices.Clone(m.LooseArchive), DocsFail: slices.Clone(m.DocsFail),
		DocsRefuse: slices.Clone(m.DocsRefuse), DocsWithheld: slices.Clone(m.DocsWithheld), Down: m.Down,
	}
}

// Server is the stub. It is safe for concurrent use.
type Server struct {
	cfg      Config
	upstream signer
	stray    signer
	counter  stubkit.Counter

	mu        sync.Mutex
	mode      Mode
	providers []*providerDef
	modules   []*moduleDef
	releases  map[string]*Release
	git       *gitstub.Server
	// locations are the locations SetModuleLocation set, by "<module>@<version>".
	locations map[string]string
}

// SetModuleLocation makes the download answer of a module version name loc, a source on another host (formats/terraform.md R-TF-017:
// SSH, S3, GCS, Mercurial, HTTP, credentials in the address); "" answers the corpus's location again.
func (s *Server) SetModuleLocation(module, ver, loc string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locations == nil {
		s.locations = map[string]string{}
	}
	if loc == "" {
		delete(s.locations, module+"@"+ver)
		return
	}
	s.locations[module+"@"+ver] = loc
}

func (s *Server) locationOf(module, ver string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	loc, ok := s.locations[module+"@"+ver]
	return loc, ok
}

// ErrUnknown reports a provider or a version the stub does not have.
var ErrUnknown = errors.New("no such provider or version")

// New creates a Server.
func New(cfg Config) (*Server, error) {
	for _, d := range []struct {
		field *string
		def   string
	}{
		{&cfg.ReleaseHost, DefaultReleaseHost},
		{&cfg.CodeloadHost, DefaultCodeloadHost},
		{&cfg.GitHubHost, DefaultGitHubHost},
		{&cfg.DocsHost, DefaultDocsHost},
		{&cfg.GitHost, DefaultGitHost},
	} {
		if *d.field == "" {
			*d.field = d.def
		}
		*d.field = strings.ToLower(*d.field)
	}
	if names := []string{cfg.ReleaseHost, cfg.CodeloadHost, cfg.GitHubHost, cfg.DocsHost, cfg.GitHost}; len(slices.Compact(slices.Sorted(slices.Values(names)))) != len(names) {
		return nil, errors.New("terraformstub: the release, codeload, GitHub, documentation and Git hosts need five names")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	s := &Server{cfg: cfg}
	var err error
	if s.upstream, err = loadSigner("upstream"); err != nil {
		return nil, err
	}
	if s.stray, err = loadSigner("stray"); err != nil {
		return nil, err
	}
	s.resetAllLocked()
	return s, nil
}

func (s *Server) resetAllLocked() {
	s.mode = Mode{}
	s.providers, s.modules = defaultCorpus()
	s.releases = map[string]*Release{}
	s.git = &gitstub.Server{}
	s.locations = nil
	for _, m := range s.modules {
		s.putGitLocked(m)
	}
	s.counter.Reset()
}

// putGitLocked serves the Git repository of a module of the Git source: a tag v<version> per version, each a commit of the version's
// tree; a module without a version has no repository.
func (s *Server) putGitLocked(m *moduleDef) {
	if m.source != sourceGit {
		return
	}
	if len(m.versions) == 0 {
		s.git.Put(m.gitPath(), nil)
		return
	}
	repo := gitstub.NewRepo(gitFiles(m, m.versions[len(m.versions)-1]))
	for _, v := range m.versions {
		commit, objs := gitstub.Commit(gitFiles(m, v), m.path()+" "+v)
		repo.AddTag("v"+v, commit, objs)
	}
	s.git.Put(m.gitPath(), repo)
}

// Counts returns a snapshot of the request counters. The control API is not counted.
func (s *Server) Counts() stubkit.Counts { return s.counter.Snapshot() }

// Reset zeroes the request counters; the mode and the corpus stay.
func (s *Server) Reset() { s.counter.Reset() }

// ResetAll returns the stub to its start: counters zero, no switch, the corpus as generated.
func (s *Server) ResetAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetAllLocked()
}

// SetMode replaces the switches.
func (s *Server) SetMode(m Mode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = m.clone()
}

// Mode returns the switches.
func (s *Server) Mode() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode.clone()
}

// AddVersion makes the upstream publish a version of a provider of the corpus or of a new one, on the platforms given (none: the
// DefaultPlatforms).
func (s *Server) AddVersion(provider, ver string, platforms ...Platform) error {
	ns, typ, ok := strings.Cut(provider, "/")
	if !ok || ns == "" || typ == "" || strings.Contains(typ, "/") {
		return fmt.Errorf("provider %q: want <namespace>/<type>", provider)
	}
	if !version.Valid(ver) {
		return fmt.Errorf("version %q is no semantic version", ver)
	}
	if len(platforms) == 0 {
		platforms = DefaultPlatforms
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.providers, func(p *providerDef) bool { return p.name() == provider })
	p := &providerDef{ns: ns, typ: typ}
	if i >= 0 {
		p = s.providers[i].clone()
	}
	if p.find(ver) != nil {
		return fmt.Errorf("%s %s: the version exists", provider, ver)
	}
	p.versions = append(p.versions, providerVersion{version: ver, platforms: slices.Clone(platforms)})
	slices.SortStableFunc(p.versions, func(a, b providerVersion) int { return version.Compare(a.version, b.version) })
	if i >= 0 {
		s.providers[i] = p
	} else {
		s.providers = append(s.providers, p)
	}
	return nil
}

// DropVersion makes the upstream remove a version of a provider: its list leaves it out, and its download answers and files answer
// 404 from now on.
func (s *Server) DropVersion(provider, ver string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.providers {
		if p.name() != provider || p.find(ver) == nil {
			continue
		}
		n := p.clone()
		n.versions = slices.DeleteFunc(n.versions, func(v providerVersion) bool { return v.version == ver })
		s.providers[i] = n
		delete(s.releases, provider+"@"+ver)
		return nil
	}
	return fmt.Errorf("%s %s: %w", provider, ver, ErrUnknown)
}

// DropModuleVersion makes the upstream forget a version of a module (<namespace>/<name>/<system>): its list leaves it out, its download
// answer, archive and Git tag answer as unknown from now on.
func (s *Server) DropModuleVersion(module, ver string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, m := range s.modules {
		if m.path() != module || !slices.Contains(m.versions, ver) {
			continue
		}
		n := *m
		n.versions = slices.DeleteFunc(slices.Clone(m.versions), func(v string) bool { return v == ver })
		s.modules[i] = &n
		s.putGitLocked(&n)
		return nil
	}
	return fmt.Errorf("%s %s: %w", module, ver, ErrUnknown)
}

// lookup returns a provider and a version of it; v is nil for a version the provider does not list.
func (s *Server) lookup(ns, typ, ver string) (*providerDef, *providerVersion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.providers {
		if strings.EqualFold(p.ns, ns) && strings.EqualFold(p.typ, typ) {
			if ver == "" {
				return p, nil
			}
			return p, p.find(ver)
		}
	}
	return nil, nil
}

func (s *Server) module(ns, name, system string) *moduleDef {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.modules {
		if strings.EqualFold(m.ns, ns) && strings.EqualFold(m.name, name) && m.system == system {
			return m
		}
	}
	return nil
}

// Release returns the original files of a provider version, as the stub serves them without a switch.
func (s *Server) Release(provider, ver string) (*Release, error) {
	ns, typ, _ := strings.Cut(provider, "/")
	p, v := s.lookup(ns, typ, ver)
	if v == nil {
		return nil, fmt.Errorf("%s %s: %w", provider, ver, ErrUnknown)
	}
	return s.release(p, v)
}

func (s *Server) release(p *providerDef, v *providerVersion) (*Release, error) {
	key := p.name() + "@" + v.version
	s.mu.Lock()
	r := s.releases[key]
	s.mu.Unlock()
	if r != nil {
		return r, nil
	}
	r, err := buildRelease(p, v, s.upstream)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.releases[key] = r
	return r, nil
}

// UpstreamPublicKey is the armored public key the download answers return.
func (s *Server) UpstreamPublicKey() string { return s.upstream.publicArm }

// listed reports whether a list of Mode names the provider.
func listed(list []string, provider string) bool {
	return slices.ContainsFunc(list, func(n string) bool { return strings.EqualFold(n, provider) })
}
