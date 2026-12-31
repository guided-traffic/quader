package adb

import (
	"crypto"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Package is what the reading of a v3 package yields (R-APK-004).
type Package struct {
	// Info is the package info; its Hash is the identity, the SHA-256 of the ADB block, and FileSize the bytes of the file.
	apkfile.Info
	// Triggers are the folders the script trigger watches, as patterns.
	Triggers []string
	// Scripts are the scripts apk runs as root, as a page shows them (R-APK-11560); ScriptsRead is false where they do not fit together, and
	// nothing is known of them then. Quader runs none.
	Scripts     []scripttext.Script
	ScriptsRead bool
	// Signatures are the package's signature blocks, recorded and not checked (R-APK-004).
	Signatures []Signature
	// DataBlocks is the number of DATA blocks, each the content of a file the package lists, checked and not kept.
	DataBlocks int
}

// ReadPackage reads a v3 package from r in one pass: the ADB block whole within lim (UncompressedBytes and Ratio; a compressed file
// inflates to at most StreamBytes in all), the DATA blocks streamed, each held to the size and the hash the ADB block's file list names for
// its file (fileList), and dropped; what it builds is at most apkfile.MaxDecodedBytes. The ADB block and what is built of it are charged with
// charge before they are held, where that is not nil. Every refusal is 422 apk_package_invalid; a crossed bound is 413; an error of charge
// or of r is returned as it is.
func ReadPackage(r io.Reader, lim untrusted.Limits, charge func(n int64) error) (*Package, error) {
	f, err := readFile(r, SchemaPackage, readData, lim, charge)
	if err != nil {
		return nil, refuse(err, apkfile.Invalid)
	}
	budget := apkfile.NewBudget(apkfile.MaxDecodedBytes, charge)
	d, err := newDoc(f.adb, budget)
	if err != nil {
		return nil, err
	}
	root, err := d.root()
	if err != nil {
		return nil, budget.Refusal(err, apkfile.Invalid)
	}
	p := &Package{Signatures: f.signatures, DataBlocks: f.dataBlocks}
	if field(root, pkgInfo) == 0 {
		return nil, apkfile.Invalid("the package has no package info")
	}
	if err := p.decode(d, root); err != nil {
		return nil, budget.Refusal(err, apkfile.Invalid)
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
	f, err := readFile(r, SchemaPackage, headOnly, untrusted.Limits{}, nil)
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
	scripts, err := d.scripts(field(root, pkgScripts))
	if err != nil {
		return err
	}
	if p.Triggers, err = d.strings(field(root, pkgTriggers)); err != nil {
		return err
	}
	p.Scripts, p.ScriptsRead = scripts.Scripts(p.Triggers)
	return nil
}

// scripts reads a package's scripts object; null is none. A script that is no blob of the document leaves them unread.
func (d *doc) scripts(v uint32) (set apkfile.ScriptSet, err error) {
	if v == 0 {
		return set, nil
	}
	slots, err := d.slots(v, "object")
	if err != nil {
		return set, err
	}
	for i, s := range slots {
		if s == 0 {
			continue
		}
		if i >= len(scriptNames) { // a script of a later apk, which a page could not name
			set.Unread()
			return set, nil
		}
		text, err := d.blob(s)
		if err != nil {
			set.Unread()
			return set, nil //nolint:nilerr // a value outside the document leaves the scripts unread and refuses no package
		}
		if len(text) <= scripttext.Max {
			if err := d.budget.Charge(scriptCost * int64(len(text))); err != nil {
				return set, err
			}
		}
		if err := set.Add(scriptNames[i], true, int64(len(text)), strings.NewReader(text)); err != nil {
			return set, err
		}
	}
	return set, nil
}

// scriptCost is what a script's text takes at most of memory, by its bytes: the text as it is read beside the kept one, which is up to twice
// as long where it is not UTF-8.
const scriptCost = 4

// Frame is a v3 index (Packages.adb) whose blocks and signatures were read and of whose values nothing was: what a signature is verified
// over, and what is signed again (Resign).
type Frame struct {
	Signatures []Signature
	f          *file
}

// Index is a v3 index whose values are decoded, with the frame it came in.
type Index struct {
	*Frame
	Description string
	PkgnameSpec string
	Packages    []apkfile.Info
	// Skipped are the entries that do not read, which Packages leaves out.
	Skipped apkfile.Skipped
}

// OpenIndex reads the frame of a v3 index from r within lim, as ReadPackage reads a package's, but for two things: an index holds no DATA
// block, and it is held to its sizes and to no compression ratio, whoever wrote it (formats/alpine.md Q-APK-16630). It charges
// the ADB block it keeps with charge, where that is not nil. A refusal is 422 content_refused (apkfile.InvalidIndex), a crossed bound 413,
// an error of charge or of r is returned as it is.
func OpenIndex(r io.Reader, lim untrusted.Limits, charge func(n int64) error) (*Frame, error) {
	f, err := readFile(r, SchemaIndex, noData, lim, charge)
	if err != nil {
		return nil, refuse(err, apkfile.InvalidIndex)
	}
	return &Frame{Signatures: f.signatures, f: f}, nil
}

// Verify checks the index's signature with a set of public keys, RSA or ECDSA P-256: the first signature block whose key id names a
// key of the set decides (R-APK-012, R-APK-016). It returns the index in keys of the key that verified, or ErrNoTrustedSignature.
func (x *Frame) Verify(keys []crypto.PublicKey) (int, error) { return x.f.verify(keys) }

// Decode decodes the index's values, spending what it builds from b: a caller that got the index from an upstream verifies it first
// (Q-APK-81). Every package has a valid name, version and architecture (R-APK-005); an entry that does not read is left out, alone, and
// counted in Skipped (Q-APK-8170). A refusal, of an index with entries of which none reads among them, is 422 content_refused, a spent
// budget 413.
func (x *Frame) Decode(b *apkfile.Budget) (*Index, error) {
	d, err := newDoc(x.f.adb, b)
	if err != nil {
		return nil, err
	}
	ix := &Index{Frame: x}
	if err := ix.decode(d); err != nil {
		return nil, b.Refusal(err, apkfile.InvalidIndex)
	}
	return ix, nil
}

func (ix *Index) decode(d *doc) error {
	root, err := d.root()
	if err != nil {
		return err
	}
	if ix.Description, err = d.blob(field(root, ndxDescription)); err != nil {
		return err
	}
	if ix.PkgnameSpec, err = d.blob(field(root, ndxPkgnameSpec)); err != nil {
		return err
	}
	v := field(root, ndxPackages)
	if v == 0 {
		return nil
	}
	pkgs, err := d.slots(v, "array")
	if err != nil {
		return err
	}
	// The list grows with the packages decoded: the file declares its length for nothing.
	for n, pv := range pkgs {
		info, err := d.info(pv)
		if err == nil {
			err = info.Check()
		}
		switch {
		case d.budget.Err() != nil:
			return d.budget.Err()
		case errors.Is(err, errTooOften):
			return err
		case err != nil:
			ix.Skipped.Skip(n+1, err)
		default:
			ix.Packages = append(ix.Packages, info)
		}
	}
	return ix.Skipped.Refusal(len(ix.Packages))
}

// root returns the slots of the root object.
func (d *doc) root() ([]uint32, error) {
	return d.slots(binary.LittleEndian.Uint32(d.p[4:8]), "object")
}

// errNoInfo is the error of a null among an index's packages. It is made once: a list may hold very many.
var errNoInfo = errors.New("a null stands where a package info is expected")

// info decodes a package info object. Its bytes are spent before it is read, so that a long list of values that are none meets
// the budget as well.
func (d *doc) info(v uint32) (apkfile.Info, error) {
	var i apkfile.Info
	if err := d.budget.Spend(apkfile.InfoBytes); err != nil {
		return i, err
	}
	if v == 0 {
		return i, errNoInfo
	}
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
	hashes, err := d.digest(field(obj, piHashes), "an identity")
	if err != nil {
		return i, err
	}
	if hashes != "" {
		i.Hash = []byte(hashes)
	}
	commit, err := d.digest(field(obj, piRepoCommit), "a commit")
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
	var out []version.Dependency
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
			return nil, fmt.Errorf("a dependency %.64q is not one apk writes", name)
		}
		dep, err := version.FromMatch(name, ver, uint32(match), mv != 0)
		if err != nil {
			return nil, fmt.Errorf("a dependency %.64q is not one apk writes", name)
		}
		if err := d.budget.Spend(apkfile.DependencyBytes); err != nil {
			return nil, err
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
	var out []string
	for _, item := range items {
		s, err := d.blob(item)
		if err != nil {
			return nil, err
		}
		if err := d.budget.Spend(apkfile.TextBytes); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
