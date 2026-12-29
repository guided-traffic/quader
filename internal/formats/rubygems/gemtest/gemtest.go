// Package gemtest builds .gem files and push bodies for the format's tests and its integration tests (formats/rubygems.md R-GEMS-004,
// R-GEMS-009): a .gem of 4 KB, the blocks of a plain tar of metadata.gz, data.tar.gz and checksums.yaml.gz as `gem build` writes one, the
// multipart body of `gem push --attestation`, a Sigstore bundle of the shape a push carries, which nothing verifies, and a gem signed as
// `gem build` signs one with the key of `gem cert` (R-GEMS-027); with Lib, a gem gem and Bundler install, the e2e set's test upstream's
// (test/rubygemsstub). Nothing of the product imports it.
package gemtest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // the form RubyGems before 2.7 signed in, for the tests of its check
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"mime/multipart"
	"slices"
	"strings"
	"time"
)

// Spec is what a built .gem's specification declares.
type Spec struct {
	Name, Version string
	// Platform is the platform as the specification writes it, "" for a pure gem.
	Platform string
	// Summary is "" for a line naming the gem.
	Summary string
	// RequiredRuby is the requirement on Ruby, its constraints like ">= 3.2", none for any Ruby.
	RequiredRuby []string
	// RequiredRubyGems is the requirement on RubyGems, none for any; `gem build --content-addressable` writes ">= 4.1.0.a".
	RequiredRubyGems []string
	// Deps are the gem's dependencies.
	Deps []Dep
	// Extensions are the files that build its extensions; the .gem does not hold them.
	Extensions []string
	// Data is the content of data.tar.gz, which nothing unpacks; "" stands for a line naming the gem.
	Data string
	// Lib, when not "", makes data.tar.gz a tar of the one file lib/<name>.rb with this content, as `gem build` writes it, so that gem and
	// Bundler can install the gem; Data is then unused.
	Lib string
	// CertChain is the specification's cert_chain: PEM certificates, root first and signer last.
	CertChain []string
	// BinarySums makes checksums.yaml.gz name its algorithms and digests as !binary text, as gems of 2013 to 2018 do.
	BinarySums bool
}

// Dep is one dependency: its constraints like "~> 3.0", and development true for a development dependency.
type Dep struct {
	Name        string
	Req         []string
	Development bool
}

// mtime is the time of every entry: a .gem of the same spec has the same bytes.
var mtime = time.Date(1980, 1, 2, 0, 0, 0, 0, time.UTC)

// Full is the full name of s's file: <name>-<version>[-<platform>].
func Full(s Spec) string {
	if s.Platform == "" || s.Platform == "ruby" {
		return s.Name + "-" + s.Version
	}
	return s.Name + "-" + s.Version + "-" + s.Platform
}

// Path is the path of s's .gem in a repository: gems/<full>.gem.
func Path(s Spec) string { return "gems/" + Full(s) + ".gem" }

// Metadata is the YAML of s's specification, as `gem build` writes metadata.gz's content.
func Metadata(s Spec) string {
	var b strings.Builder
	b.WriteString("--- !ruby/object:Gem::Specification\nname: " + s.Name + "\nversion: !ruby/object:Gem::Version\n  version: " + quote(s.Version) + "\n")
	platform := s.Platform
	if platform == "" {
		platform = "ruby"
	}
	b.WriteString("platform: " + platform + "\nauthors:\n- Quader Test\nbindir: bin\n" + certChain(s.CertChain) + "date: 1980-01-02 00:00:00.000000000 Z\n")
	if len(s.Deps) == 0 {
		b.WriteString("dependencies: []\n")
	} else {
		b.WriteString("dependencies:\n")
	}
	for _, d := range s.Deps {
		typ := ":runtime"
		if d.Development {
			typ = ":development"
		}
		req := requirement(d.Req, "    ")
		b.WriteString("- !ruby/object:Gem::Dependency\n  name: " + d.Name + "\n  requirement: !ruby/object:Gem::Requirement\n" + req)
		b.WriteString("  type: " + typ + "\n  prerelease: false\n  version_requirements: !ruby/object:Gem::Requirement\n" + req)
	}
	summary := s.Summary
	if summary == "" {
		summary = "The gem " + s.Name + " of Quader's tests"
	}
	extensions := "extensions: []\n"
	if len(s.Extensions) > 0 {
		extensions = "extensions:\n- " + strings.Join(s.Extensions, "\n- ") + "\n"
	}
	b.WriteString("email:\n- dev@example.com\nexecutables: []\n" + extensions + "extra_rdoc_files: []\nfiles:\n- lib/" + s.Name + ".rb\n")
	b.WriteString("licenses:\n- MIT\nmetadata: {}\nrdoc_options: []\nrequire_paths:\n- lib\n")
	b.WriteString("required_ruby_version: !ruby/object:Gem::Requirement\n" + requirement(s.RequiredRuby, "  "))
	b.WriteString("required_rubygems_version: !ruby/object:Gem::Requirement\n" + requirement(s.RequiredRubyGems, "  "))
	b.WriteString("requirements: []\nrubygems_version: 4.0.20\nspecification_version: 4\nsummary: " + summary + "\ntest_files: []\n")
	return b.String()
}

// certChain writes cert_chain as Psych writes it: a list of literal blocks.
func certChain(pems []string) string {
	if len(pems) == 0 {
		return "cert_chain: []\n"
	}
	var b strings.Builder
	b.WriteString("cert_chain:\n")
	for _, p := range pems {
		b.WriteString("- |\n")
		for line := range strings.SplitSeq(strings.TrimRight(p, "\n"), "\n") {
			b.WriteString("  " + line + "\n")
		}
	}
	return b.String()
}

// requirement writes a Gem::Requirement's requirements at the indent, ">= 0" for none.
func requirement(cs []string, indent string) string {
	if len(cs) == 0 {
		cs = []string{">= 0"}
	}
	var b strings.Builder
	b.WriteString(indent + "requirements:\n")
	for _, c := range cs {
		op, v, _ := strings.Cut(c, " ")
		b.WriteString(indent + "- - \"" + op + "\"\n" + indent + "  - !ruby/object:Gem::Version\n" + indent + "    version: " + quote(v) + "\n")
	}
	return b.String()
}

// quote writes a version as YAML's single-quoted scalar, as Psych writes one that would read as a number.
func quote(v string) string { return "'" + v + "'" }

// Gem is the .gem of s: metadata.gz, data.tar.gz and checksums.yaml.gz with the SHA256 and SHA512 of the two.
func Gem(s Spec) []byte { return Signed(s, Signing{}) }

// Signing signs a gem as `gem build` does with the key and certificate of `gem cert`: each entry's <entry>.sig is the key's signature,
// SHA-256, over the entry's SHA-256 digest (Gem::Security::Signer#sign hands the digest to OpenSSL::PKey#sign, which hashes it again).
type Signing struct {
	// Key signs; nil leaves the gem unsigned.
	Key crypto.Signer
	// Chain is the specification's cert_chain, PEM, root first and signer last.
	Chain []string
	// Unsigned names entries the signer leaves without their .sig, a gem RubyGems refuses.
	Unsigned []string
	// SHA1 signs as RubyGems before 2.7 did: every entry over SHA-1 of its SHA-1 digest, and checksums.yaml.gz names SHA1 and SHA512.
	SHA1 bool
}

// binaryText is s as Psych writes a string it holds as bytes.
func binaryText(s string) string {
	return `!binary "` + base64.StdEncoding.EncodeToString([]byte(s)) + `"`
}

// Signed is the .gem of s signed by sg, each <entry>.sig behind its entry as the tar writer of RubyGems places it.
func Signed(s Spec, sg Signing) []byte {
	data := s.Data
	if data == "" {
		data = "lib/" + s.Name + ".rb of " + Full(s)
	}
	if sg.Key != nil && s.CertChain == nil {
		s.CertChain = sg.Chain
	}
	meta, body := gz(Metadata(s)), gz(data)
	if s.Lib != "" {
		body = gz(string(tarOf("lib/"+s.Name+".rb", []byte(s.Lib))))
	}
	text := func(s string) string { return s }
	if s.BinarySums {
		text = binaryText
	}
	sign, short, sum := Sign, "SHA256", sum256
	if sg.SHA1 {
		sign, short, sum = SignSHA1, "SHA1", sum1
	}
	sums := "---\n" + text(short) + ":\n  metadata.gz: " + text(sum(meta)) + "\n  data.tar.gz: " + text(sum(body)) + "\n" +
		text("SHA512") + ":\n  metadata.gz: " + text(sum512(meta)) + "\n  data.tar.gz: " + text(sum512(body)) + "\n"
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	add := func(name string, body []byte) {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o444, Size: int64(len(body)), ModTime: mtime, Typeflag: tar.TypeReg})
		_, _ = tw.Write(body)
	}
	for _, e := range []struct {
		name string
		body []byte
	}{{"metadata.gz", meta}, {"data.tar.gz", body}, {"checksums.yaml.gz", gz(sums)}} {
		add(e.name, e.body)
		if sg.Key != nil && !slices.Contains(sg.Unsigned, e.name) {
			add(e.name+".sig", sign(sg.Key, e.body))
		}
	}
	_ = tw.Close()
	return b.Bytes()
}

// Sign is key's signature of an entry as RubyGems makes it: over SHA-256 of the entry's SHA-256 digest.
func Sign(key crypto.Signer, entry []byte) []byte {
	d := sha256.Sum256(entry)
	dd := sha256.Sum256(d[:])
	sig, err := key.Sign(rand.Reader, dd[:], crypto.SHA256)
	if err != nil {
		panic(err)
	}
	return sig
}

// SignSHA1 is key's signature of an entry as RubyGems before 2.7 made it: over SHA-1 of the entry's SHA-1 digest.
func SignSHA1(key crypto.Signer, entry []byte) []byte {
	d := sha1.Sum(entry) //nolint:gosec // see the import
	dd := sha1.Sum(d[:]) //nolint:gosec // see the import
	sig, err := key.Sign(rand.Reader, dd[:], crypto.SHA1)
	if err != nil {
		panic(err)
	}
	return sig
}

// Certificate is a certificate as `gem cert --build` makes it, self-signed by key, PEM: CA:FALSE, digitalSignature, keyEncipherment and
// dataEncipherment, the e-mail as subject and alternative name, no extended key use. ca makes it an issuer of a longer chain (CA:TRUE);
// issuer, when not nil, signs it in place of key.
func Certificate(key crypto.Signer, email string, ca bool, issuer *x509.Certificate, issuerKey crypto.Signer) (string, *x509.Certificate) {
	name := pkix.Name{CommonName: strings.Split(email, "@")[0], ExtraNames: []pkix.AttributeTypeAndValue{
		{Type: []int{0, 9, 2342, 19200300, 100, 1, 25}, Value: "example"}, {Type: []int{0, 9, 2342, 19200300, 100, 1, 25}, Value: "com"},
	}}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tmpl := &x509.Certificate{
		SerialNumber: serial, Subject: name, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0),
		BasicConstraintsValid: true, IsCA: ca,
		KeyUsage:       x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageDataEncipherment,
		EmailAddresses: []string{email},
	}
	parent, signer := tmpl, key
	if issuer != nil {
		parent, signer = issuer, issuerKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, key.Public(), signer)
	if err != nil {
		panic(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), c
}

// Bundle is a Sigstore bundle of the shape `gem push --attestation` sends: its media type, verification material and a DSSE envelope.
// Nothing verifies it; subject names what it says it attests.
func Bundle(subject string) string {
	return `{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","verificationMaterial":{"certificate":{"rawBytes":"MAo="},` +
		`"tlogEntries":[]},"dsseEnvelope":{"payload":"` + hex.EncodeToString([]byte(subject)) + `","payloadType":"application/vnd.in-toto+json",` +
		`"signatures":[{"sig":"MAo="}]}}`
}

// Multipart is the body of `gem push --attestation`: the part gem with the .gem and, when attestations is not "", the part attestations
// with the JSON array. It returns the body and its Content-Type.
func Multipart(gem []byte, attestations string) ([]byte, string) {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	w, _ := mw.CreateFormFile("gem", "gem.gem")
	_, _ = w.Write(gem)
	if attestations != "" {
		_ = mw.WriteField("attestations", attestations)
	}
	_ = mw.Close()
	return b.Bytes(), mw.FormDataContentType()
}

// tarOf is a tar of one regular file, as the inner tar of data.tar.gz.
func tarOf(name string, body []byte) []byte {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), ModTime: mtime, Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	return b.Bytes()
}

func gz(s string) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write([]byte(s))
	_ = zw.Close()
	return b.Bytes()
}

func sum1(b []byte) string {
	s := sha1.Sum(b) //nolint:gosec // see the import
	return hex.EncodeToString(s[:])
}

func sum256(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func sum512(b []byte) string {
	s := sha512.Sum512(b)
	return hex.EncodeToString(s[:])
}
