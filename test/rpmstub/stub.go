// Package rpmstub is a counting upstream RPM tree for the integration tests of an rpm remote (formats/rpm.md R-RPM-015 to R-RPM-017):
// one root of Rocky Linux's layout with three packages of a few hundred bytes, its repodata/ as createrepo_c writes it (primary,
// filelists and other as zstd, named by their SHA-256, an advisory and a module file), repomd.xml signed with the stub's key a in
// repomd.xml.asc, the signing key's public part in repomd.xml.key, as openSUSE's trees publish it (formats/rpm.md Q-RPM-95), a
// .treeinfo and a file no client of the format reads.
// Every request is counted. A test turns the stub to sign with its key b or with none, to serve packages whose bytes differ from what
// primary lists, or to publish a new repomd.xml that lists a fourth package. The keys are made when the stub is, so no key is kept in the
// repository.
//
//	/10/BaseOS/x86_64/os/repodata/repomd.xml, repomd.xml.asc, repomd.xml.key, <sha256>-primary.xml.zst, …
//	/10/BaseOS/x86_64/os/Packages/libfoo-1.0-1.el10.x86_64.rpm, libbar-1.0-1.el10.x86_64.rpm, tool-2.0-1.el10.noarch.rpm
//	/10/BaseOS/x86_64/os/.treeinfo, images/boot.iso
//
// [NewE2E] is the stub of the e2e set rpm (cmd/rpmstub): one root, [E2ERoot], with the one installable package of e2e.go, and the
// control API of control.go.
package rpmstub

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Root is the tree's one root; the kinds the counter sorts requests into.
const (
	Root = "10/BaseOS/x86_64/os"
	// Image is a file of the tree no remote serves (Q-RPM-680), below the root.
	Image = "images/boot.iso"

	KindRepoMD   = "repomd"
	KindMetadata = "metadata"
	KindPackage  = "package"
	KindOther    = "other"
)

// Advisory is the id of the root's one advisory; Module the name of its one module stream (formats/rpm.md R-RPM-020).
const (
	Advisory = "RLSA-STUB:0001"
	Module   = "stubmod"
)

// attached are the root's advisory and module files.
func attached() []build.Attached {
	updateinfo := `<?xml version="1.0" encoding="UTF-8"?>
<updates><update from="stub" status="final" type="security" version="2"><id>` + Advisory + `</id><title>libfoo</title></update></updates>
`
	modules := "---\ndocument: modulemd\nversion: 2\ndata:\n  name: " + Module + "\n  stream: \"1\"\n  version: 1\n  context: abc\n  arch: x86_64\n...\n"
	return []build.Attached{{Name: repodata.NameUpdateinfo, Body: []byte(updateinfo)}, {Name: repodata.NameModules, Body: []byte(modules)}}
}

// Package is a package of the root.
type Package struct {
	Name, Version, Release, Arch string
}

// File is the package's path below the tree's top.
func (p Package) File() string {
	return Root + "/Packages/" + p.Name + "-" + p.Version + "-" + p.Release + "." + p.Arch + ".rpm"
}

// EVR is the package's version as Quader writes it.
func (p Package) EVR() string { return p.Version + "-" + p.Release }

// Packages are the root's packages; Added the one a new repomd.xml lists as well (Publish).
var (
	Packages = []Package{
		{"libfoo", "1.0", "1.el10", "x86_64"},
		{"libbar", "1.0", "1.el10", "x86_64"},
		{"tool", "2.0", "1.el10", "noarch"},
	}
	Added = Package{"libnew", "1.0", "1.el10", "x86_64"}
)

// Server is the stub. Its zero value is not usable: New makes one.
type Server struct {
	keys    map[string]stubKey
	counter stubkit.Counter

	mu        sync.Mutex
	root      string            // the tree's one root
	served    []rpmtree.Package // the root's packages in place of Packages (NewE2E), nil for Packages
	control   string            // the bearer token of the control API; empty turns it off
	signer    string            // the key repomd.xml is signed with; empty for none
	forged    bool              // the packages' bytes differ from what primary lists
	published bool              // repomd.xml lists Added as well
	files     map[string][]byte
}

type stubKey struct {
	key    *openpgp.Key
	public []byte
	fp     string
}

// New makes the stub with its keys a and b; it signs with a.
func New() (*Server, error) { return newServer(Root, nil, "") }

// newServer makes a stub of the root, its packages (nil for Packages) and the control token.
func newServer(root string, served []rpmtree.Package, control string) (*Server, error) {
	s := &Server{keys: map[string]stubKey{}, root: root, served: served, control: control, signer: "a"}
	for _, n := range []string{"a", "b"} {
		secret, public, fp, err := openpgp.Generate(UserID(n), time.Now().Add(-time.Hour))
		if err != nil {
			return nil, err
		}
		k, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.DefaultLimits())
		if err != nil {
			return nil, err
		}
		s.keys[n] = stubKey{key: k, public: public, fp: fp}
	}
	if err := s.build(); err != nil {
		return nil, err
	}
	return s, nil
}

// KeyArmored is the public key of a stub key, armoured, as rpm.upstreamKeys holds it.
func (s *Server) KeyArmored(name string) string { return string(s.keys[name].public) }

// UserID is the user ID of the stub key name, the name a connection test shows for the key that verified (R-RPM-018).
func UserID(name string) string { return "rpmstub " + name }

// Fingerprint is the fingerprint of a stub key, as Quader names it.
func (s *Server) Fingerprint(name string) string { return s.keys[name].fp }

// SignWith signs repomd.xml with the stub key name from now on; "" serves it unsigned, without repomd.xml.asc.
func (s *Server) SignWith(name string) error {
	if _, ok := s.keys[name]; !ok && name != "" {
		return fmt.Errorf("rpmstub: no key %q", name)
	}
	s.mu.Lock()
	s.signer = name
	s.mu.Unlock()
	return s.build()
}

// Forge serves packages whose bytes differ from what primary lists (on), or the listed ones (off).
func (s *Server) Forge(on bool) error {
	s.mu.Lock()
	s.forged = on
	s.mu.Unlock()
	return s.build()
}

// Publish publishes a new repomd.xml whose primary lists Added as well (on), or the first one again (off).
func (s *Server) Publish(on bool) error {
	s.mu.Lock()
	s.published = on
	s.mu.Unlock()
	return s.build()
}

// File is the stub's current bytes of a path below the top, nil for none.
func (s *Server) File(path string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.files[strings.TrimPrefix(path, "/")]
}

// Counts is a snapshot of the requests; ResetCounts zeroes them.
func (s *Server) Counts() stubkit.Counts { return s.counter.Snapshot() }
func (s *Server) ResetCounts()           { s.counter.Reset() }

// body is the bytes of a package; a forged package carries another payload.
func body(p Package, forged bool) []byte {
	spec := rpmtest.Spec{Name: p.Name, Version: p.Version, Release: p.Release, Arch: p.Arch, Summary: "an rpmstub package"}
	if forged {
		spec.Payload = []byte("forged " + p.Name + "\n")
	}
	return rpmtest.Build(spec)
}

// build writes the tree: the root's packages, its metadata of the listed bytes, signed by the current key, and the served packages.
func (s *Server) build() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	in, listed, at := s.packages()
	var extra []build.Attached
	if s.served == nil {
		extra = attached()
	}
	var sign func([]byte) ([]byte, error)
	if key, ok := s.keys[s.signer]; ok {
		sign = func(b []byte) ([]byte, error) {
			return openpgp.DetachSign(b, []*openpgp.Key{key.key}, time.Now().Add(-time.Minute))
		}
	}
	r, err := rpmtree.Build(in, extra, at, sign, func(href string) []byte { return listed[href] })
	if err != nil {
		return fmt.Errorf("rpmstub: %w", err)
	}
	files := map[string][]byte{
		s.root + "/.treeinfo": []byte("[general]\nfamily = rpmstub\nversion = 10\n"),
		s.root + "/" + Image:  []byte("no boot image\n"),
	}
	for p, b := range r.Files {
		files[s.root+"/"+p] = b
	}
	// The integration stub publishes the signing key beside the signature; the e2e set's clients never read it.
	if key, ok := s.keys[s.signer]; ok && s.served == nil {
		files[s.root+"/repodata/repomd.xml.key"] = key.public
	}
	s.files = files
	return nil
}

// packages are the root's packages, the bytes primary lists of each, and the time of the metadata. The caller holds s.mu.
func (s *Server) packages() (in []rpmtree.Package, listed map[string][]byte, at time.Time) {
	at = time.Unix(1765000000, 0)
	if s.served != nil {
		return s.served, nil, at
	}
	pkgs := append([]Package(nil), Packages...)
	if s.published {
		pkgs, at = append(pkgs, Added), at.Add(time.Hour)
	}
	in = make([]rpmtree.Package, len(pkgs))
	listed = map[string][]byte{}
	for i, p := range pkgs {
		href := strings.TrimPrefix(p.File(), Root+"/")
		in[i] = rpmtree.Package{Href: href, Body: body(p, s.forged)}
		listed[href] = body(p, false)
	}
	return in, listed, at
}

// ServeHTTP answers GET and HEAD of the tree's files and, below /-/stub/, the control API; anything else is 404.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, controlPrefix) {
		s.serveControl(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	kind := KindOther
	switch {
	case strings.HasSuffix(path, ".rpm"):
		kind = KindPackage
	case strings.HasSuffix(path, "/repomd.xml"), strings.HasSuffix(path, "/repomd.xml.asc"):
		kind = KindRepoMD
	case strings.Contains(path, "/repodata/"):
		kind = KindMetadata
	}
	w, done := s.counter.Record(w, r, kind)
	defer done()
	b := s.File(path)
	if b == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprint(len(b)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(b)
	}
}
