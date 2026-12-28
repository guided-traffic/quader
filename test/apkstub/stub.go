// Package apkstub is a counting upstream apk tree for the integration tests of an apk remote (formats/alpine.md R-APK-015 to R-APK-017):
// two architecture directories of Alpine's layout with three packages of a few hundred bytes, each directory's APKINDEX.tar.gz and
// Packages.adb signed with the stub's key a, and latest-stable/main as a copy of v3.25/main, which the format's probe path asks. Every
// request is counted. A test turns the stub to sign with its key b, or to serve a package whose bytes differ from what its index lists.
// OpenWrt adds a feed of OpenWrt's layout: its one index packages.adb, signed with the stub's ECDSA P-256 key e, the detached
// packages.adb.asc beside it, the v3 package the test hands in and a package whose version carries a commit hash. The keys are made
// when the stub is, so no key is kept in the repository. NewFor serves Alpine's tree for another architecture than x86_64 (the e2e set
// apk on an arm64 host): its directories and packages name that architecture instead.
//
//	/v3.25/main/x86_64/APKINDEX.tar.gz, Packages.adb       libfoo 1.0-r0, libbar 1.0-r0
//	/v3.25/main/x86_64/libfoo-1.0-r0.apk, libbar-1.0-r0.apk
//	/v3.25/community/x86_64/APKINDEX.tar.gz, Packages.adb  tool 2.0-r0, tool-doc 2.0-r0
//	/v3.25/community/x86_64/tool-2.0-r0.apk, tool-doc-2.0-r0.apk
//	/latest-stable/main/x86_64/…                          the same as /v3.25/main/x86_64/
//	/releases/25.12.6/packages/x86_64/base/packages.adb, packages.adb.asc   (OpenWrt) the v3 package, adb 5.0.2~6fe92d1a-r5
//	/releases/25.12.6/packages/x86_64/base/<v3 package>.apk, adb-5.0.2~6fe92d1a-r5.apk
package apkstub

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"slices"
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
	// OpenWrtDir is an OpenWrt feed: its last directory names the feed, not an architecture.
	OpenWrtDir = "releases/25.12.6/packages/x86_64/base"
	// OpenWrtIndex is the feed's one index, OpenWrtSignature its detached OpenPGP signature, which apk does not read.
	OpenWrtIndex     = OpenWrtDir + "/packages.adb"
	OpenWrtSignature = OpenWrtIndex + ".asc"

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
	{CommunityDir, "tool-doc", "2.0-r0"},
}

// OpenWrtHashed is the feed's package whose version carries a commit hash, as OpenWrt's versions do (`~<hash>`).
var OpenWrtHashed = Package{OpenWrtDir, "adb", "5.0.2~6fe92d1a-r5"}

// Server is the stub. Its zero value is not usable: New makes one.
type Server struct {
	arch    string // the architecture of Alpine's tree: its directories' last element and its packages' arch
	keys    map[string]*rsa.PrivateKey
	ecKey   *ecdsa.PrivateKey // the key e, which signs OpenWrt's feed
	counter stubkit.Counter

	mu      sync.Mutex
	signer  string // the key the indexes are signed with
	forged  bool   // the packages' bytes differ from what the indexes list
	openwrt []byte // the feed's v3 package, nil before OpenWrt
	added   []added
	repeats int // how often the index of CommunityDir lists its first package beside the once
	files   map[string][]byte
}

// New makes the stub with its keys a and b, which it signs Alpine's tree with (a first), and its ECDSA key e.
func New() (*Server, error) { return NewFor("x86_64") }

// NewFor is New for Alpine's tree of the architecture arch: MainDir, CommunityDir and LatestDir end in arch instead of x86_64.
func NewFor(arch string) (*Server, error) {
	s := &Server{arch: arch, keys: map[string]*rsa.PrivateKey{}, signer: "a"}
	for _, n := range []string{"a", "b"} {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, err
		}
		s.keys[n] = k
	}
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	s.ecKey = ec
	if err := s.build(); err != nil {
		return nil, err
	}
	return s, nil
}

// KeyPEM is the public key of a stub key (a, b or e) in PEM, as apk.upstreamKeys holds it.
func (s *Server) KeyPEM(name string) string {
	var pub crypto.PublicKey
	switch k := s.keys[name]; {
	case k != nil:
		pub = &k.PublicKey
	case name == "e":
		pub = &s.ecKey.PublicKey
	default:
		return ""
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return ""
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// OpenWrt serves the feed of OpenWrtDir from now on, with the v3 package v3 (OpenWrt's own 464xlat-13.apk in the tests) and
// OpenWrtHashed in its index.
func (s *Server) OpenWrt(v3 []byte) error {
	s.mu.Lock()
	s.openwrt = v3
	s.mu.Unlock()
	return s.build()
}

// added is a package a test brought: its bytes, and whether the indexes name the origin it has.
type added struct {
	Package
	body   []byte
	origin bool
}

// Add serves the package p with the bytes pkg from now on and lists it in the indexes of its directory, one Packages lists something in;
// origin false leaves its origin out of them, as an index tool that knows none does.
func (s *Server) Add(p Package, pkg []byte, origin bool) error {
	s.mu.Lock()
	s.added = append(s.added, added{p, pkg, origin})
	s.mu.Unlock()
	return s.build()
}

// Repeat lists the first package of CommunityDir n times more in its indexes from now on, with a description of 4 KB: an index
// that compresses better than a package may.
func (s *Server) Repeat(n int) error {
	s.mu.Lock()
	s.repeats = n
	s.mu.Unlock()
	return s.build()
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
		p.Dir = s.dirOf(p.Dir)
		listed := apktest.Package(p.Name, p.Version, s.arch)
		info, err := infoOf(listed)
		if err != nil {
			return err
		}
		byDir[p.Dir] = append(byDir[p.Dir], info)
		files[p.File()] = listed
		if s.forged {
			files[p.File()] = apktest.Build(apktest.Spec{Name: p.Name, Version: p.Version, Arch: s.arch, Data: "forged " + p.Name + "\n"})
		}
	}
	for _, a := range s.added {
		info, err := infoOf(a.body)
		if err != nil {
			return err
		}
		if !a.origin {
			info.Origin = ""
		}
		a.Dir = s.dirOf(a.Dir)
		byDir[a.Dir] = append(byDir[a.Dir], info)
		files[a.File()] = a.body
	}
	if s.repeats > 0 {
		dir := s.dirOf(CommunityDir)
		again := byDir[dir][0]
		again.Description = strings.Repeat("d", 4<<10)
		byDir[dir] = append(byDir[dir], slices.Repeat([]apkfile.Info{again}, s.repeats)...)
	}
	for dir, infos := range byDir {
		var v2, v3 bytes.Buffer
		if err := apkindex.Write(&v2, "apkstub "+dir, s.arch, infos, []apkindex.Signer{{KeyName: "apkstub-" + s.signer + ".rsa.pub", Key: key}}, nil); err != nil {
			return err
		}
		if err := adb.WriteIndex(&v3, adb.IndexDoc{Description: "apkstub " + dir, Packages: infos}, []crypto.Signer{key}); err != nil {
			return err
		}
		files[dir+"/APKINDEX.tar.gz"], files[dir+"/Packages.adb"] = v2.Bytes(), v3.Bytes()
	}
	for p, b := range files {
		if rest, ok := strings.CutPrefix(p, s.dirOf(MainDir)+"/"); ok {
			files[s.dirOf(LatestDir)+"/"+rest] = b
		}
	}
	if s.openwrt != nil {
		if err := s.buildOpenWrt(files); err != nil {
			return err
		}
	}
	s.files = files
	return nil
}

// dirOf is a directory of Alpine's tree for the stub's architecture.
func (s *Server) dirOf(dir string) string { return strings.TrimSuffix(dir, "/x86_64") + "/" + s.arch }

// buildOpenWrt writes the feed: its two packages, their packages.adb signed by the key e, and the detached signature beside it.
func (s *Server) buildOpenWrt(files map[string][]byte) error {
	p, err := adb.ReadPackage(bytes.NewReader(s.openwrt), untrusted.DefaultLimits(), nil)
	if err != nil {
		return fmt.Errorf("apkstub: the OpenWrt package does not read: %w", err)
	}
	v3 := p.Info
	v3.FileSize = int64(len(s.openwrt))
	hashed := apktest.Package(OpenWrtHashed.Name, OpenWrtHashed.Version, "x86_64")
	v2, err := infoOf(hashed)
	if err != nil {
		return err
	}
	var ix bytes.Buffer
	if err := adb.WriteIndex(&ix, adb.IndexDoc{Description: "apkstub OpenWrt base", Packages: []apkfile.Info{v3, v2}}, []crypto.Signer{s.ecKey}); err != nil {
		return err
	}
	files[OpenWrtIndex] = ix.Bytes()
	files[OpenWrtSignature] = []byte("-----BEGIN PGP SIGNATURE-----\n\napkstub\n-----END PGP SIGNATURE-----\n")
	files[OpenWrtDir+"/"+v3.Name+"-"+v3.Version+".apk"] = s.openwrt
	files[OpenWrtHashed.File()] = hashed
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
	case strings.HasSuffix(path, "/APKINDEX.tar.gz"), strings.HasSuffix(path, "/Packages.adb"), strings.HasSuffix(path, "/packages.adb"):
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
