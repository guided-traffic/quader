// Package apk is the format of Alpine's and OpenWrt's package manager apk (formats/alpine.md R-APK-001 to R-APK-026): packages in
// architecture directories below a free path, the indexes apk reads of each directory, and the upload of a package by PUT, which a
// pipeline sends with curl (R-APK-013).
//
//	curl -T foo.apk ─▶ PUT <repo><path>/<arch>/<name>-<version>.apk       ─▶ the package stored, its row (R-APK-013)
//	curl -T         ─▶ PUT /files/<p>/<r>/<path>/<arch>/<name>-<version>.apk ─▶ the same upload
//	apk add         ─▶ GET <repo><path>/<arch>/APKINDEX.tar.gz, Packages.adb ─▶ the indexes (R-APK-006, package APK-3)
//	                   GET <repo><path>/<arch>/<name>-<version>.apk          ─▶ the stored item
//	items API, /files/ ─▶ DELETE of a package file or a directory            ─▶ its row to the trash, its version with its last file (R-APK-014)
//
// The leaves apkfile, adb, apkindex and version read a v2 package, a v3 package, an index and a version as apk does. This package holds
// the routes, the upload, the storage hooks (hooks.go) over the data port (store.go) that internal/formatdata/apk implements, the
// exposure and the package view.
package apk

import (
	"context"
	"reflect"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// ID is the format name (Q-APK-1).
const ID formats.ID = "apk"

// Layout is the name of the format's one layout: `<path>/<arch>/<name>-<version>.apk` (R-APK-002).
const Layout = "apk"

// MaxDocumentBytes bounds an index held in memory (R-APK-001): an upstream's APKINDEX.tar.gz or Packages.adb.
const MaxDocumentBytes = dirindex.MaxIndexBytes

// Format implements formats.Format for apk.
type Format struct {
	formats.Base
	routes []formats.Route
	// port is the data port the composition root bound (Bind): the catalogue and the mirror are handed an upstream and no Host.
	port atomic.Pointer[portBox]
	// refused are the indexes of a directory the upstreams refuse while they serve another (remote.go, Q-APK-61900).
	refused formats.RefusedForms
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-APK-001 for the classes local, remote (remoteFacts) and virtual (virtualFacts).
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			// apk prints the status of a failed request and reads no body: problem details, for curl and a pipeline (Q-APK-14). No
			// route reads with a body: the upload is a write a Bastion refuses.
			Bastion:          catalog.BastionFacts{ErrorShape: catalog.ShapeProblem},
			ID:               ID,
			DisplayName:      "Alpine (apk)",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/apk/{project}/{key}/",
			PatternSubject:   formats.SubjectName,
			PackageNames:     true,
			// PackageDocumentPath reports ok false for every name, so a path pattern narrows no package (Q-AUTHZ-343).
			NoPackageDocument: "an apk repository has no document per package: the index of a directory lists every package of it",
			// apk reads the signed APKINDEX of the whole directory before any package (Q-AUTHZ-457).
			WholeIndex:      true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A local package name keeps remotes away from it: a write passes the ownership check with the name as the package
			// (R-APK-019).
			OwnershipDefault: catalog.OwnershipEnforce,
		},
		ContractVersion: formats.ContractVersion,
		Names:           names{},
		Clients:         clients(),
		PropertyPrefix:  "apk.",
		MarksUnread:     true,
		// The directory a file stands in is the file's, not its version's: one version has a file per architecture (Q-APK-26).
		FileProperties:   []string{"apk.arch", "apk.path"},
		MaxDocumentBytes: MaxDocumentBytes,
		// The control part of a v2 package and the ADB block of a v3 package (R-APK-003, R-APK-004).
		Limits:       untrusted.Limits{Entries: 1000, UncompressedBytes: 64 << 20, Ratio: 100, ManifestEntryBytes: dirindex.MaxEntryBytes},
		VersionFetch: formats.FetchAnyFile, // a version is one .apk per architecture directory (R-API-079)
		DataPort:     reflect.TypeFor[Store](),
		// Every local repository has its own RSA key, which signs both indexes; during a rotation the active and the next key co-sign
		// them, since apk has no channel to hand a client a new key (R-APK-010, R-APK-012).
		SigningKeys: &formats.SigningKeys{Kind: formats.KeyKindRSA, Rotation: formats.RotationCoSign},
		// A copy places a package into another repository's directory, whose index then lists it: it comes with the indexes (Q-APK-27).
		NoCopy: "a copy of an apk package comes with the indexes of its directories (formats/alpine.md Q-APK-27)",
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-APK-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Inspect reads the identity of a package that reached the repository by a path of its layout (R-APK-013): the file is read as
// R-APK-003 or R-APK-004 and must be the package its path names, in a directory of its architecture. A refusal is 422 content_refused.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	ap, ok := parsePath(in.Path.Path)
	if !ok || ap.kind != kindPackage {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The path "+in.Path.Path+" is no package file of the layout <path>/<arch>/<name>-<version>.apk.")
	}
	ctx, cancel := in.Limits.Context(ctx)
	defer cancel()
	rc, err := in.Body.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	work := workmem.NewMeter(ctx, workStep)
	defer work.Release()
	p, err := readPackage(readerCtx{ctx: ctx, r: rc}, in.Limits, work.Add)
	if err == nil {
		err = p.check(ap, in.Body.Size())
	}
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind != errs.Internal && e.Kind != errs.Unavailable {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	return &formats.Inspection{Package: p.info.Name, Version: p.info.Version, Properties: properties(ap, p.info)}, nil
}

// names is the format's name rule (R-APK-005): a name is compared as written, apk's names are case-sensitive, so nothing is folded; a
// string that is no package name is refused unless it holds a pattern character, which passes through as it stands.
type names struct{}

func (names) Normalize(name string) (string, bool) {
	if apkfile.ValidName(name) || hasPattern(name) {
		return name, true
	}
	return "", false
}

// hasPattern reports whether s holds one of the pattern characters of R-AUTHZ-005.
func hasPattern(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '?', '[', ']', '{', '}', ',', '!', '\\':
			return true
		}
	}
	return false
}
