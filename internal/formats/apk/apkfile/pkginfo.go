package apkfile

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/apk/version"
)

// pkgInfo is what .PKGINFO says beyond Info, with the scripts beside it in the control member.
type pkgInfo struct {
	Info
	dataHash []byte
	packager string
	triggers []string
	scripts  ScriptSet
}

// single tells the keys of .PKGINFO that may stand once; the lists (depend, provides, replaces) may repeat. Every other key is
// ignored, as apk ignores keys it does not know.
func single(key string) bool {
	switch key {
	case "pkgname", "pkgver", "pkgdesc", "url", "builddate", "packager", "size", "arch", "origin", "commit", "maintainer", "license",
		"install_if", "provider_priority", "triggers", "datahash":
		return true
	}
	return false
}

// parsePkgInfo reads the lines `key = value` of .PKGINFO (apk-v2(5)); a line starting with # is a comment. pkgname, pkgver, arch
// and datahash are required (R-APK-003).
func parsePkgInfo(b []byte) (*pkgInfo, error) {
	p := &pkgInfo{}
	seen := map[string]bool{}
	n := 0
	for line := range bytes.SplitSeq(b, []byte("\n")) {
		n++
		l := strings.TrimSuffix(string(line), "\r")
		if l == "" || l[0] == '#' {
			continue
		}
		key, val, ok := strings.Cut(l, " = ")
		if !ok || key == "" {
			return nil, fmt.Errorf("line %d of .PKGINFO is not `key = value`", n)
		}
		if single(key) {
			if seen[key] {
				return nil, fmt.Errorf(".PKGINFO names %s twice", key)
			}
			seen[key] = true
		}
		if err := p.set(key, val); err != nil {
			return nil, fmt.Errorf(".PKGINFO's %s: %w", key, err)
		}
	}
	for _, k := range []string{"pkgname", "pkgver", "arch", "datahash"} {
		if !seen[k] {
			return nil, fmt.Errorf(".PKGINFO names no %s", k)
		}
	}
	if err := p.Check(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *pkgInfo) set(key, val string) error {
	var err error
	switch key {
	case "pkgname":
		p.Name = val
	case "pkgver":
		p.Version = val
	case "pkgdesc":
		p.Description = val
	case "url":
		p.URL = val
	case "builddate":
		p.BuildTime, err = count(val)
	case "packager":
		p.packager = val
	case "size":
		p.InstalledSize, err = count(val)
	case "arch":
		p.Arch = val
	case "origin":
		p.Origin = val
	case "commit":
		p.Commit = val
	case "maintainer":
		p.Maintainer = val
	case "license":
		p.License = val
	case "provider_priority":
		p.ProviderPriority, err = count(val)
	case "depend":
		err = appendDeps(&p.Depends, val)
	case "provides":
		err = appendDeps(&p.Provides, val)
	case "replaces":
		err = appendDeps(&p.Replaces, val)
	case "install_if":
		err = appendDeps(&p.InstallIf, val)
	case "triggers":
		p.triggers = strings.Fields(val)
	case "datahash":
		p.dataHash, err = hex.DecodeString(val)
		if err == nil && len(p.dataHash) != 32 {
			err = fmt.Errorf("not a SHA-256")
		}
	}
	return err
}

func count(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q is not a number", shorten(s))
	}
	return n, nil
}

// appendDeps adds the space-separated dependencies of one value: a depend line may hold several, install_if always does.
func appendDeps(to *[]version.Dependency, val string) error {
	for _, f := range strings.Fields(val) {
		d, err := version.ParseDependency(f)
		if err != nil {
			return fmt.Errorf("%q is not a dependency", shorten(f))
		}
		*to = append(*to, d)
	}
	return nil
}
