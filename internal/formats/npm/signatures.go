package npm

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The signatures of npm (signatures.md R-SIG-002, R-SIG-028): the registry signature of a version in the dist.signatures of a remote's
// document, the provenance bundle a local publish stores beside the tarball, and the attestations a remote stores for a version.

// AttestationsPrefix is the canonical path below which a remote keeps the attestations document of a version, as the attestations
// endpoint names it: "-/npm/v1/attestations/<name>@<version>" (R-SIG-028). The detector reads it; the endpoint stores and serves it.
const AttestationsPrefix = "-/npm/v1/attestations/"

// The predicate types of npm's attestations (read in npm's lib/utils/verify-signatures.js on 2026-11-21).
const (
	predicateSLSAPrefix = "https://slsa.dev/provenance/"
	predicatePublish    = "https://github.com/npm/attestation/tree/main/specs/publish/"
	// maxRegistrySignatures bounds the registry signatures of one version a detector names (R-SIG-013).
	maxRegistrySignatures = 8
	// maxAttestations bounds the attestations of one version a detector names.
	maxAttestations = 32
)

type signatureAdapter struct{ f *Format }

// Signatures implements formats.Format.
func (f *Format) Signatures() formats.SignatureAdapter { return signatureAdapter{f} }

// Declaration implements formats.SignatureAdapter: the row of npm in R-SIG-002.
func (signatureAdapter) Declaration() formats.SignatureDeclaration {
	return formats.SignatureDeclaration{Attests: attests, Kinds: []formats.SignatureKind{
		{
			Name: "registry signature", Schemes: []string{formats.SignatureSchemeNPMRegistry}, Role: formats.SignatureRoleRegistry,
			Location: "dist.signatures of the version in the package document", Covers: "<name>@<version>:<integrity>, and so the tarball",
			Client: "dist.signatures of the document; the keys at -/npm/v1/keys",
		},
		{
			Name: "provenance attestation", Schemes: []string{formats.SignatureSchemeSigstoreBundle}, Role: formats.SignatureRoleProvenance,
			Location: "the bundle <name>/-/<basename>-<version>.sigstore of a publish; the attestations of a remote's version",
			Covers:   "the tarball", Client: "dist.attestations and -/npm/v1/attestations/<name>@<version>",
		},
		{
			Name: "publish attestation", Schemes: []string{formats.SignatureSchemeSigstoreBundle}, Role: formats.SignatureRoleRegistry,
			Location: "the attestations of a remote's version", Covers: "the tarball",
			Client: "-/npm/v1/attestations/<name>@<version>",
		},
	}, ArtifactName: artifactName}
}

// Gate implements formats.SignatureAdapter (R-SIG-063): a version's tarball is the artifact, its provenance bundle a signature file the
// core passes while the verifier read it as a signature of a stored file, and nothing else a repository stores is an artifact of its own (the documents of a remote, its
// keys and attestations).
func (signatureAdapter) Gate(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.GateItem) ([]formats.GateSubject, error) {
	out := make([]formats.GateSubject, len(items))
	for i, it := range items {
		dir, file, ok := strings.Cut(it.Path, "/-/")
		if !ok || dir == "" || strings.Contains(file, "/") {
			continue
		}
		switch {
		case strings.HasSuffix(file, tarballSuffix):
			out[i].Kind = formats.GateArtifact
		case strings.HasSuffix(file, sigstoreSuffix):
			out[i].Kind = formats.GateSignatureFile
		}
	}
	return out, nil
}

// Detect implements formats.SignatureAdapter.
func (a signatureAdapter) Detect(_ context.Context, ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	p := ev.Path.Path
	switch {
	case strings.HasPrefix(p, AttestationsPrefix):
		return detectAttestations(ev)
	case strings.HasSuffix(p, sigstoreSuffix):
		return a.detectBundle(ev), nil
	case ev.Item.ID == 0 && ev.Repo.Class == formats.Remote:
		info := a.f.Classify(ev.Path)
		if info.Package == "" || info.Kind == formats.Content {
			return nil, nil
		}
		if doc, ok := a.f.PackageDocumentPath(info.Package); !ok || doc.Path != p {
			return nil, nil
		}
		return detectRegistrySignatures(ev, info.Package)
	}
	return nil, nil
}

// detectBundle names the provenance bundle of a publish (R-NPM-006, R-SIG-028): it covers the tarball it was published with. The bundle
// is stored as a file of its own beside the tarball, the signature file the gate judges it as (GateSignatureFile), so it is attached
// sibling; upload is a signature posted through the management API, which no detector names (Q-SIG-217).
func (a signatureAdapter) detectBundle(ev formats.SignatureEvent) []formats.SignatureCandidate {
	info := a.f.Classify(ev.Path)
	n, err := name.Parse(info.Package)
	if err != nil || info.Version == "" {
		return nil
	}
	return []formats.SignatureCandidate{{
		Object:      formats.SignatureLocator{Blob: sum32(ev.Digests.SHA256), MediaType: ev.MediaType},
		SubjectPath: TarballPath(n, info.Version), Role: formats.SignatureRoleProvenance,
		SchemeHint: formats.SignatureSchemeSigstoreBundle, Source: formats.SignatureSourceSibling, Location: ev.Path.Path,
	}}
}

// registryDocument is what the detector reads of a stored package document.
type registryDocument struct {
	Versions map[string]struct {
		Dist struct {
			Integrity  string            `json:"integrity"`
			Signatures []json.RawMessage `json:"signatures"`
		} `json:"dist"`
	} `json:"versions"`
}

// detectRegistrySignatures names every registry signature of a remote's package document: the signed message is
// "<name>@<version>:<integrity>" (pacote), which is the subject; the entry {keyid, sig} is kept as bytes (Q-SIG-22, Q-SIG-50).
func detectRegistrySignatures(ev formats.SignatureEvent, pkg string) ([]formats.SignatureCandidate, error) {
	data, err := ev.Content.Bytes(untrusted.DefaultLimits().Bound())
	if err != nil {
		return nil, err
	}
	var doc registryDocument
	if err := untrusted.UnmarshalJSON(data, untrusted.Limits{}, &doc); err != nil {
		return nil, err
	}
	versions := make([]string, 0, len(doc.Versions))
	for v := range doc.Versions {
		versions = append(versions, v)
	}
	sort.Strings(versions)
	var out []formats.SignatureCandidate
	for _, v := range versions {
		dist := doc.Versions[v].Dist
		if dist.Integrity == "" {
			continue
		}
		subjectName := pkg + "@" + v
		msg := []byte(subjectName + ":" + dist.Integrity)
		for i, sig := range dist.Signatures {
			if i >= maxRegistrySignatures || len(sig) > formats.MaxSignatureRaw {
				break
			}
			out = append(out, formats.SignatureCandidate{
				Object: formats.SignatureLocator{Raw: []byte(sig), MediaType: "application/json"}, Subject: sha256.Sum256(msg),
				SubjectName: subjectName, Role: formats.SignatureRoleRegistry, SchemeHint: formats.SignatureSchemeNPMRegistry,
				Source: formats.SignatureSourceDocument, Location: ev.Path.Path + "#/versions/" + pointerToken(v) + "/dist/signatures/" + strconv.Itoa(i),
				SignedContent: formats.SignatureLocator{Raw: msg},
			})
		}
	}
	return out, nil
}

// attestationsDocument is npm's answer of -/npm/v1/attestations/<name>@<version>.
type attestationsDocument struct {
	Attestations []struct {
		PredicateType string          `json:"predicateType"`
		Bundle        json.RawMessage `json:"bundle"`
	} `json:"attestations"`
}

// detectAttestations names the bundles of a remote's attestations document; each covers the version's tarball.
func detectAttestations(ev formats.SignatureEvent) ([]formats.SignatureCandidate, error) {
	spec := strings.TrimPrefix(ev.Path.Path, AttestationsPrefix)
	at := strings.LastIndex(spec, "@")
	if at <= 0 {
		return nil, nil
	}
	n, nameErr := name.Parse(spec[:at])
	version, ok := canonicalVersion(spec[at+1:])
	if nameErr != nil || !ok {
		return nil, nil //nolint:nilerr // a path that names no version of a package carries no attestations of one
	}
	data, err := ev.Content.Bytes(untrusted.DefaultLimits().Bound())
	if err != nil {
		return nil, err
	}
	var doc attestationsDocument
	if err := untrusted.UnmarshalJSON(data, untrusted.Limits{}, &doc); err != nil {
		return nil, err
	}
	var out []formats.SignatureCandidate
	for i, a := range doc.Attestations {
		if i >= maxAttestations {
			break
		}
		if len(a.Bundle) == 0 || len(a.Bundle) > formats.MaxSignatureRaw {
			continue
		}
		role := formats.SignatureRoleAttestation
		switch {
		case strings.HasPrefix(a.PredicateType, predicateSLSAPrefix):
			role = formats.SignatureRoleProvenance
		case strings.HasPrefix(a.PredicateType, predicatePublish):
			role = formats.SignatureRoleRegistry
		}
		out = append(out, formats.SignatureCandidate{
			Object:      formats.SignatureLocator{Raw: []byte(a.Bundle), MediaType: "application/json"},
			SubjectPath: TarballPath(n, version), Role: role, SchemeHint: formats.SignatureSchemeSigstoreBundle,
			Source: formats.SignatureSourceDocument, Location: ev.Path.Path + "#/attestations/" + strconv.Itoa(i),
		})
	}
	return out, nil
}

// pointerToken escapes a key for a JSON pointer (RFC 6901).
func pointerToken(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

func sum32(b []byte) [32]byte {
	var d [32]byte
	copy(d[:], b)
	return d
}

// artifactName names a tarball as npm does (Q-SIG-213): "<name>@<version>".
func artifactName(_ string, info formats.PathInfo) string {
	if info.Package == "" || info.Version == "" {
		return ""
	}
	return info.Package + "@" + info.Version
}

// attests is what Quader's receipt attestation is about in an npm repository (signatures.md R-SIG-044).
const attests = "every tarball"

// AttestationSubjects implements formats.SignatureAdapter (R-SIG-044): a version's tarball is attested under its package and version;
// its provenance bundle, the documents and what a remote stores of keys and attestations are not.
func (a signatureAdapter) AttestationSubjects(_ context.Context, _ formats.Host, _ formats.RepoRef, items []formats.AttestationItem) ([]formats.AttestationSubject, error) {
	out := make([]formats.AttestationSubject, len(items))
	for i, it := range items {
		dir, file, ok := strings.Cut(it.Path, "/-/")
		if !ok || dir == "" || strings.Contains(file, "/") || !strings.HasSuffix(file, tarballSuffix) {
			continue
		}
		info := a.f.Classify(formats.Path{Path: it.Path})
		if info.Kind != formats.Content || info.Package == "" || info.Version == "" {
			continue
		}
		out[i] = formats.AttestationSubject{Attested: true, Name: info.Package, Version: info.Version}
	}
	return out, nil
}

var _ formats.SignaturePublishers = (*Format)(nil)

// Publishers implements formats.SignaturePublishers (signatures.md R-SIG-084, Q-SIG-455): the provenance bundle a local repository keeps
// beside a tarball is held to the repository its version's stored manifest names, the statement {"kind": "npm", "repository": <URL>}
// whose URL the integrity check compares with the certificate's Source Repository URI. A manifest without a repository it reads gives
// the URL "", which no certificate names. npm's publish attestation is the registry's own and is held to nothing; a remote's
// attestations are its upstream's and are not held here (H-3318).
func (f *Format) Publishers(ctx context.Context, tx formats.Tx, data any, ev formats.SignatureEvent, cands []formats.SignatureCandidate) error {
	if ev.Repo.Class != formats.Local {
		return nil
	}
	held := map[int]rows.NameVersion{}
	var asked []rows.NameVersion
	for i, c := range cands {
		if c.Role != formats.SignatureRoleProvenance || c.SubjectPath == "" {
			continue
		}
		info := f.Classify(formats.Path{Path: c.SubjectPath})
		if info.Kind != formats.Content || info.Package == "" || info.Version == "" {
			continue
		}
		nv := rows.NameVersion{Name: info.Package, Version: info.Version}
		held[i] = nv
		asked = append(asked, nv)
	}
	if len(asked) == 0 {
		return nil
	}
	st, err := storeOf(data)
	if err != nil {
		return nil //nolint:nilerr // a host without the bound data port (the conformance kit's) keeps no manifest to hold a bundle to
	}
	got, err := st.Repositories(ctx, tx, ev.Repo.ID, asked)
	if err != nil {
		return err
	}
	statements := make(map[rows.NameVersion][]byte, len(got))
	for _, r := range got {
		statements[r.NameVersion] = repositoryStatement(r.Repository)
	}
	for i, nv := range held {
		cands[i].Publisher = statements[nv]
	}
	return nil
}

// repositoryStatement is the publisher statement of a version's repository member (R-SIG-084).
func repositoryStatement(raw []byte) []byte {
	b, _ := json.Marshal(struct {
		Kind       string `json:"kind"`
		Repository string `json:"repository"`
	}{Kind: "npm", Repository: repositoryURL(raw)})
	return b
}

// maxRepositoryURL bounds a repository URL the statement takes; a longer one names no repository.
const maxRepositoryURL = 2048

// shorthandRepository is npm's "<owner>/<repo>", which names a GitHub repository.
var shorthandRepository = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// scpRepository is git's "git@<host>:<path>".
var scpRepository = regexp.MustCompile(`^git@([A-Za-z0-9.-]+):([^/].*)$`)

// repositoryURL normalizes a version's repository member, a string or an object with url, to the https URL a Sigstore certificate names as
// its Source Repository URI (signatures.md R-SIG-084), as npm reads the spellings package.json allows: "git+" dropped, "git://",
// "ssh://git@" and "git@<host>:" made https, "github:o/r" and "o/r" GitHub's, "gitlab:g/p" GitLab's, a trailing ".git" or "/" and a
// "#<committish>" dropped, the host lower-cased. "" for a member that names no repository so read: none, another JSON type, another
// scheme or shorthand (file:, bitbucket:), credentials in an https URL, a query, or no path.
func repositoryURL(raw []byte) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		var o struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(raw, &o) != nil {
			return ""
		}
		s = o.URL
	}
	s = strings.TrimSpace(s)
	if len(s) > maxRepositoryURL {
		return ""
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	switch {
	case strings.HasPrefix(s, "github:"):
		s = "https://github.com/" + strings.TrimPrefix(s, "github:")
	case strings.HasPrefix(s, "gitlab:"):
		s = "https://gitlab.com/" + strings.TrimPrefix(s, "gitlab:")
	case shorthandRepository.MatchString(s):
		s = "https://github.com/" + s
	}
	s = strings.TrimPrefix(s, "git+")
	if m := scpRepository.FindStringSubmatch(s); m != nil {
		s = "https://" + m[1] + "/" + m[2]
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.RawQuery != "" || u.Opaque != "" {
		return ""
	}
	host := strings.ToLower(u.Host)
	switch {
	case u.Scheme == "https" || u.Scheme == "http":
		if u.User != nil {
			return ""
		}
	case u.Scheme == "git" && u.User == nil, u.Scheme == "ssh" && u.User != nil && u.User.String() == "git":
		host = strings.ToLower(u.Hostname())
	default:
		return ""
	}
	p := strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git")
	if strings.Trim(p, "/") == "" {
		return ""
	}
	return "https://" + host + p
}
