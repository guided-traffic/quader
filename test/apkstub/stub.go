// Package apkstub is a counting upstream apk tree for the integration tests of an apk remote (formats/alpine.md R-APK-015 to R-APK-017):
// two architecture directories of Alpine's layout with three packages of a few hundred bytes, each directory's APKINDEX.tar.gz and
// Packages.adb signed with the stub's key a, and latest-stable/main as a copy of v3.25/main, which the format's probe path asks. Every
// request is counted. A test turns the stub to sign with its key b, or to serve a package whose bytes differ from what its index lists.
// The keys are made when the stub is, so no key is kept in the repository.
//
//	/v3.25/main/x86_64/APKINDEX.tar.gz, Packages.adb       libfoo 1.0-r0, libbar 1.0-r0
//	/v3.25/main/x86_64/libfoo-1.0-r0.apk, libbar-1.0-r0.apk
//	/v3.25/community/x86_64/APKINDEX.tar.gz, Packages.adb  tool 2.0-r0
//	/v3.25/community/x86_64/tool-2.0-r0.apk
//	/latest-stable/main/x86_64/…                          the same as /v3.25/main/x86_64/
package apkstub

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The directories of the tree and the kinds the counter sorts requests into.
const (
	MainDir      = "v3.25/main/x86_64"
	CommunityDir = "v3.25/community/x86_64"
	LatestDir    = "latest-stable/main/x86_64"

	KindIndex   = "index"
	KindPackage = "package"
	KindOther   = "other"
)

// Package is a package of the tree.
type Package struct {
	Dir, Name, Version string
}

// File is the package's path below the tree's root.
func (p Package) File() string { return p.Dir + "/" + p.Name + "-" + p.Version + ".apk" }

// Packages are the tree's packages.
var Packages = []Package{
	{MainDir, "libfoo", "1.0-r0"},
	{MainDir, "libbar", "1.0-r0"},
	{CommunityDir, "tool", "2.0-r0"},
}

// Server is the stub. Its zero value is not usable: New makes one.
type Server struct {
	keys    map[string]*rsa.PrivateKey
	counter stubkit.Counter

	mu     sync.Mutex
	signer string // the key the indexes are signed with
	forged bool   // the packages' bytes differ from what the indexes list
	files  map[string][]byte
}

// New makes the stub with its keys a and b; it signs with a.
func New() (*Server, error) {
	s := &Server{keys: map[string]*rsa.PrivateKey{}, signer: "a"}
	for _, n := range []string{"a", "b"} {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, err
		}
		s.keys[n] = k
	}
	if err := s.build(); err != nil {
		return nil, err
	}
	return s, nil
}

// KeyPEM is the public key of a stub key in PEM, as apk.upstreamKeys holds it.
func (s *Server) KeyPEM(name string) string {
	k := s.keys[name]
	if k == nil {
		return ""
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		return ""
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// SignWith signs the indexes with the stub key name from now on.
func (s *Server) SignWith(name string) error {
	s.mu.Lock()
	s.signer = name
	s.mu.Unlock()
	return s.build()
}

// Forge serves packages whose bytes differ from what the indexes list (on), or the listed ones (off).
func (s *Server) Forge(on bool) error {
	s.mu.Lock()
	s.forged = on
	s.mu.Unlock()
	return s.build()
}

// File is the stub's current bytes of a path below the root, nil for none.
func (s *Server) File(path string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.files[strings.TrimPrefix(path, "/")]
}

// Counts is a snapshot of the requests; ResetCounts zeroes them.
func (s *Server) Counts() stubkit.Counts { return s.counter.Snapshot() }
func (s *Server) ResetCounts()           { s.counter.Reset() }

// build writes the tree: the listed packages, the indexes of them signed by the current key, and the served packages.
func (s *Server) build() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.keys[s.signer]
	files := map[string][]byte{}
	byDir := map[string][]apkfile.Info{}
	for _, p := range Packages {
		listed := apktest.Package(p.Name, p.Version, "x86_64")
		info, err := infoOf(listed)
		if err != nil {
			return err
		}
		byDir[p.Dir] = append(byDir[p.Dir], info)
		files[p.File()] = listed
		if s.forged {
			files[p.File()] = apktest.Build(apktest.Spec{Name: p.Name, Version: p.Version, Arch: "x86_64", Data: "forged " + p.Name + "\n"})
		}
	}
	for dir, infos := range byDir {
		var v2, v3 bytes.Buffer
		if err := apkindex.Write(&v2, "apkstub "+dir, "x86_64", infos, []apkindex.Signer{{KeyName: "apkstub-" + s.signer + ".rsa.pub", Key: key}}); err != nil {
			return err
		}
		if err := adb.WriteIndex(&v3, adb.IndexDoc{Description: "apkstub " + dir, Packages: infos}, []crypto.Signer{key}); err != nil {
			return err
		}
		files[dir+"/APKINDEX.tar.gz"], files[dir+"/Packages.adb"] = v2.Bytes(), v3.Bytes()
	}
	for p, b := range files {
		if rest, ok := strings.CutPrefix(p, MainDir+"/"); ok {
			files[LatestDir+"/"+rest] = b
		}
	}
	s.files = files
	return nil
}

// infoOf is what an index lists of a package: its .PKGINFO, its identity and its size.
func infoOf(pkg []byte) (apkfile.Info, error) {
	p, err := apkfile.Read(bytes.NewReader(pkg), untrusted.DefaultLimits())
	if err != nil {
		return apkfile.Info{}, fmt.Errorf("apkstub: the package does not read: %w", err)
	}
	info := p.Info
	info.FileSize = int64(len(pkg))
	return info, nil
}

// ServeHTTP answers GET and HEAD of the tree's files; anything else is 404.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	kind := KindOther
	switch {
	case strings.HasSuffix(path, ".apk"):
		kind = KindPackage
	case strings.HasSuffix(path, "/APKINDEX.tar.gz"), strings.HasSuffix(path, "/Packages.adb"):
		kind = KindIndex
	}
	w, done := s.counter.Record(w, r, kind)
	defer done()
	body := s.File(path)
	if body == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprint(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(body)
	}
}
