// Package dirindex renders the two indexes of an apk architecture directory from the rows of its packages (formats/alpine.md
// R-APK-006 to R-APK-008, R-APK-012): APKINDEX.tar.gz of the v2 packages and Packages.adb of every package, both signed by every
// signer in their order. It reads no package file. A leaf over the writers of apkindex and adb, so that the index build of the data port
// renders as the format's tests do.
package dirindex

import (
	"bytes"
	"crypto"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
)

// The file names of the two indexes in an architecture directory (R-APK-006).
const (
	FileV2 = "APKINDEX.tar.gz"
	FileV3 = "Packages.adb"
)

// The media types the indexes are served with.
const (
	MediaV2 = "application/gzip"
	MediaV3 = "application/octet-stream"
)

// Signer is a key that signs the indexes: the file name of its public key in /etc/apk/keys (R-APK-010, R-APK-011) and the key as the
// data port hands it out, a crypto.Signer that signs and shows its public part and is no key type (Q-ARCH-1503).
type Signer struct {
	KeyName string
	Key     crypto.Signer
}

// Indexes are the two rendered files of a directory.
type Indexes struct {
	V2, V3 []byte
}

// Description is what both indexes describe a directory with (R-APK-007, Q-APK-31): "<project>/<repository> <path>", where path is
// the directories above the architecture directory, or the repository alone for a directory at the top.
func Description(repo, dir string) string {
	if i := strings.LastIndexByte(dir, '/'); i >= 0 {
		return repo + " " + dir[:i]
	}
	return repo
}

// Arch is the architecture of a directory: its last segment.
func Arch(dir string) string {
	return dir[strings.LastIndexByte(dir, '/')+1:]
}

// Render renders the indexes of the directory dir from its live packages, signed by signers, the active key first (R-APK-012).
func Render(description, dir string, pkgs []rows.Package, signers []Signer) (Indexes, error) {
	arch := Arch(dir)
	var v2, all []apkfile.Info
	for _, p := range pkgs {
		info, err := Info(p)
		if err != nil {
			return Indexes{}, err
		}
		all = append(all, info)
		if p.Format == rows.FormatV2 {
			v2 = append(v2, info)
		}
	}
	v2Signers := make([]apkindex.Signer, len(signers))
	v3Signers := make([]crypto.Signer, len(signers))
	for i, s := range signers {
		v2Signers[i] = apkindex.Signer{KeyName: s.KeyName, Key: s.Key}
		v3Signers[i] = s.Key
	}
	var out Indexes
	var b2 bytes.Buffer
	if err := apkindex.Write(&b2, description, arch, v2, v2Signers, nil); err != nil {
		return Indexes{}, fmt.Errorf("apk: render %s/%s: %w", dir, FileV2, err)
	}
	out.V2 = b2.Bytes()
	var b3 bytes.Buffer
	doc := adb.IndexDoc{Description: description, PkgnameSpec: arch + "/${name}-${version}.apk", Packages: all}
	if err := adb.WriteIndex(&b3, doc, v3Signers); err != nil {
		return Indexes{}, fmt.Errorf("apk: render %s/%s: %w", dir, FileV3, err)
	}
	out.V3 = b3.Bytes()
	return out, nil
}

// Info is a row as an index lists it: the package keeps its own architecture (a v2 index writes the directory's, R-APK-007), its
// identity and the relations as the upload read them.
func Info(p rows.Package) (apkfile.Info, error) {
	i := apkfile.Info{
		Name: p.Name, Version: p.Version, Hash: p.Identity, Description: p.Description, Arch: p.PackageArch, License: p.License,
		Origin: p.Origin, Maintainer: p.Maintainer, URL: p.URL, Commit: p.Commit, BuildTime: p.BuildTime, InstalledSize: p.InstalledSize,
		FileSize: p.Size, ProviderPriority: p.ProviderPriority,
	}
	var err error
	for _, rel := range []struct {
		to   *[]version.Dependency
		from []string
	}{{&i.Depends, p.Depends}, {&i.Provides, p.Provides}, {&i.InstallIf, p.InstallIf}, {&i.Replaces, p.Replaces}} {
		if *rel.to, err = dependencies(rel.from); err != nil {
			return apkfile.Info{}, fmt.Errorf("apk: the row of %s-%s: %w", p.Name, p.Version, err)
		}
	}
	return i, nil
}

func dependencies(texts []string) ([]version.Dependency, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	out := make([]version.Dependency, len(texts))
	for k, t := range texts {
		d, err := version.ParseDependency(t)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", t, err)
		}
		out[k] = d
	}
	return out, nil
}
