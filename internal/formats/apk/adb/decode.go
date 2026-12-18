package adb

import (
	"crypto"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Package is what the reading of a v3 package yields (R-APK-004).
type Package struct {
	// Info is the package info; its Hash is the identity, the SHA-256 of the ADB block, and FileSize the bytes of the file.
	apkfile.Info
	// Scripts are the names of the scripts the package carries; Triggers its trigger globs.
	Scripts  []string
	Triggers []string
	// Signatures are the package's signature blocks, recorded and not checked (R-APK-004).
	Signatures []Signature
	// DataBlocks is the number of DATA blocks, streamed and not kept.
	DataBlocks int
}

// ReadPackage reads a v3 package from r in one pass: the ADB block whole within lim (UncompressedBytes and Ratio; a compressed file
// inflates to at most StreamBytes in all), the DATA blocks streamed and dropped. Every refusal is 422 apk_package_invalid; a crossed
// bound is 413; a failure of r is returned as it is.
func ReadPackage(r io.Reader, lim untrusted.Limits) (*Package, error) {
	f, err := readFile(r, SchemaPackage, readData, lim)
	if err != nil {
		return nil, refuse(err, apkfile.Invalid)
	}
	d := newDoc(f.adb)
	root, err := d.root()
	if err != nil {
		return nil, apkfile.Invalid(err.Error())
	}
	p := &Package{Signatures: f.signatures, DataBlocks: f.dataBlocks}
	if field(root, pkgInfo) == 0 {
		return nil, apkfile.Invalid("the package has no package info")
	}
	if err := p.decode(d, root); err != nil {
		return nil, apkfile.Invalid(err.Error())
	}
	p.Hash, p.FileSize = f.sha256, f.size
	if err := p.Check(); err != nil {
		return nil, apkfile.Invalid(err.Error())
	}
	return p, nil
}

// ReadPackageSignatures reads a v3 package's signature blocks and stops at its first DATA block, within the default bounds: what a
// detector names without reading the data (formats/alpine.md R-APK-024). Every refusal is 422 apk_package_invalid; a crossed bound is 413.
func ReadPackageSignatures(r io.Reader) ([]Signature, error) {
	f, err := readFile(r, SchemaPackage, headOnly, untrusted.Limits{})
	if err != nil {
		return nil, refuse(err, apkfile.Invalid)
	}
	return f.signatures, nil
}

func (p *Package) decode(d *doc, root []uint32) error {
	info, err := d.info(field(root, pkgInfo))
	if err != nil {
		return err
	}
	p.Info = info
	if v := field(root, pkgScripts); v != 0 {
		scripts, err := d.slots(v, "object")
		if err != nil {
			return err
		}
		for i, s := range scripts {
			if s != 0 && i < len(scriptNames) {
				p.Scripts = append(p.Scripts, scriptNames[i])
			}
		}
	}
	p.Triggers, err = d.strings(field(root, pkgTriggers))
	return err
}

// Index is what the reading of a v3 index yields.
type Index struct {
	Description string
	PkgnameSpec string
	Packages    []apkfile.Info
	Signatures  []Signature
	f           *file
}

// ReadIndex reads a v3 index (Packages.adb) from r within lim, as ReadPackage reads a package; an index holds no DATA block. Every
// package must have a valid name, version and architecture (R-APK-005). A refusal is 422 content_refused (apkfile.InvalidIndex), a
// crossed bound 413. Verification is Verify's.
func ReadIndex(r io.Reader, lim untrusted.Limits) (*Index, error) {
	f, err := readFile(r, SchemaIndex, noData, lim)
	if err != nil {
		return nil, refuse(err, apkfile.InvalidIndex)
	}
	d := newDoc(f.adb)
	root, err := d.root()
	if err != nil {
		return nil, apkfile.InvalidIndex(err.Error())
	}
	ix := &Index{Signatures: f.signatures, f: f}
	if ix.Description, err = d.blob(field(root, ndxDescription)); err != nil {
		return nil, apkfile.InvalidIndex(err.Error())
	}
	if ix.PkgnameSpec, err = d.blob(field(root, ndxPkgnameSpec)); err != nil {
		return nil, apkfile.InvalidIndex(err.Error())
	}
	if v := field(root, ndxPackages); v != 0 {
		pkgs, err := d.slots(v, "array")
		if err != nil {
			return nil, apkfile.InvalidIndex(err.Error())
		}
		ix.Packages = make([]apkfile.Info, 0, len(pkgs))
		for _, pv := range pkgs {
			info, err := d.info(pv)
			if err != nil {
				return nil, apkfile.InvalidIndex(err.Error())
			}
			if err := info.Check(); err != nil {
				return nil, apkfile.InvalidIndex(err.Error())
			}
			ix.Packages = append(ix.Packages, info)
		}
	}
	return ix, nil
}

// Verify checks the index's signature with a set of public keys, RSA or ECDSA P-256: the first signature block whose key id names a
// key of the set decides (R-APK-012, R-APK-016). It returns the index in keys of the key that verified, or ErrNoTrustedSignature.
func (ix *Index) Verify(keys []crypto.PublicKey) (int, error) { return ix.f.verify(keys) }

// root returns the slots of the root object.
func (d *doc) root() ([]uint32, error) {
	return d.slots(binary.LittleEndian.Uint32(d.p[4:8]), "object")
}

// info decodes a package info object.
func (d *doc) info(v uint32) (apkfile.Info, error) {
	var i apkfile.Info
	obj, err := d.slots(v, "object")
	if err != nil {
		return i, err
	}
	blobs := []struct {
		field int
		to    *string
	}{
		{piName, &i.Name},
		{piVersion, &i.Version},
		{piDescription, &i.Description},
		{piArch, &i.Arch},
		{piLicense, &i.License},
		{piOrigin, &i.Origin},
		{piMaintainer, &i.Maintainer},
		{piURL, &i.URL},
	}
	for _, b := range blobs {
		if *b.to, err = d.blob(field(obj, b.field)); err != nil {
			return i, err
		}
	}
	hashes, err := d.blob(field(obj, piHashes))
	if err != nil {
		return i, err
	}
	if hashes != "" {
		i.Hash = []byte(hashes)
	}
	commit, err := d.blob(field(obj, piRepoCommit))
	if err != nil {
		return i, err
	}
	i.Commit = hex.EncodeToString([]byte(commit))
	ints := []struct {
		field int
		to    *int64
	}{
		{piBuildTime, &i.BuildTime},
		{piInstalledSize, &i.InstalledSize},
		{piFileSize, &i.FileSize},
		{piProviderPriority, &i.ProviderPriority},
		{piLayer, &i.Layer},
	}
	for _, n := range ints {
		if *n.to, err = d.integer(field(obj, n.field)); err != nil {
			return i, err
		}
	}
	lists := []struct {
		field int
		to    *[]version.Dependency
	}{
		{piDepends, &i.Depends},
		{piProvides, &i.Provides},
		{piReplaces, &i.Replaces},
		{piInstallIf, &i.InstallIf},
		{piRecommends, &i.Recommends},
	}
	for _, l := range lists {
		if *l.to, err = d.dependencies(field(obj, l.field)); err != nil {
			return i, err
		}
	}
	i.Tags, err = d.strings(field(obj, piTags))
	return i, err
}

// dependencies decodes an array of dependency objects; null is none.
func (d *doc) dependencies(v uint32) ([]version.Dependency, error) {
	if v == 0 {
		return nil, nil
	}
	items, err := d.slots(v, "array")
	if err != nil {
		return nil, err
	}
	out := make([]version.Dependency, 0, len(items))
	for _, item := range items {
		obj, err := d.slots(item, "object")
		if err != nil {
			return nil, err
		}
		name, err := d.blob(field(obj, depName))
		if err != nil {
			return nil, err
		}
		ver, err := d.blob(field(obj, depVersion))
		if err != nil {
			return nil, err
		}
		mv := field(obj, depMatch)
		match, err := d.integer(mv)
		if err != nil {
			return nil, err
		}
		if match < 0 || match > 0xff {
			return nil, fmt.Errorf("a dependency %q is not one apk writes", name)
		}
		dep, err := version.FromMatch(name, ver, uint32(match), mv != 0)
		if err != nil {
			return nil, fmt.Errorf("a dependency %q is not one apk writes", name)
		}
		out = append(out, dep)
	}
	return out, nil
}

// strings decodes an array of blobs; null is none.
func (d *doc) strings(v uint32) ([]string, error) {
	if v == 0 {
		return nil, nil
	}
	items, err := d.slots(v, "array")
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, err := d.blob(item)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
