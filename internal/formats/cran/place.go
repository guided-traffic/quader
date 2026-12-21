package cran

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
)

// placed holds a read package file to the path it was uploaded to (R-CRAN-010, R-CRAN-011, Q-CRAN-14), in this order: a path below a
// subdirectory of src/contrib/ (Archive/ or a remote's Path) takes no upload; a source package belongs below src/contrib/ and a binary
// below bin/; a binary's archive is its tree's; its directory is its Built's R minor version, OS type and platform; the file's name is
// the DESCRIPTION's <Package>_<Version>. Each refusal is 422 cran_wrong_path with the sentence that says where the file belongs.
func placed(loc location, p *pkgfile.Package) error {
	name, v := p.Name, p.Version.String()
	source := name + "_" + v + pkgfile.TarGz.String()
	switch {
	case loc.kind != kindFile && p.Built == nil:
		return wrongPath(name + " " + v + " belongs at " + dirSources + "/" + source + "; upload it there.")
	case loc.kind != kindFile:
		return wrongPath(name + " " + v + " is a binary built for R " + p.Built.Minor() + "; upload it below " + binaryHome(p.Built) + ".")
	case loc.dir.binary() && p.Built == nil:
		return wrongPath(name + " " + v + " is a source package; upload it to " + dirSources + "/" + source + ".")
	case !loc.dir.binary() && p.Built != nil:
		return wrongPath(name + " " + v + " is a binary built for R " + p.Built.Minor() + "; upload it below " + binaryHome(p.Built) + ".")
	case loc.dir.binary():
		if err := builtFits(loc.dir, name+" "+v, p); err != nil {
			return err
		}
	}
	if want, ok := fileFits(loc, p); !ok {
		return wrongPath("The file is " + name + " " + v + "; upload it to " + loc.dir.String() + "/" + want + ".")
	}
	return nil
}

// builtFits holds a binary to its directory (Q-CRAN-14): the archive of the tree, the R minor version, the OS type and, where Built names
// one, the platform.
func builtFits(d contribDir, what string, p *pkgfile.Package) error {
	b := p.Built
	switch {
	case !archiveFits(d, p.Archive):
		return wrongPath(what + " is a " + p.Archive.String() + " file, which R does not read below " + d.String() + "/; upload it below " +
			archiveHome(p.Archive, b.Minor()) + ".")
	case b.Minor() != d.minor:
		r := d
		r.minor = b.Minor()
		return wrongPath(what + " was built for R " + b.Minor() + "; upload it below " + r.String() + "/.")
	case (d.kind == dirWindows) != (b.OSType == "windows"):
		return wrongPath(what + " was built for " + b.OSType + "; upload it below " + binaryHome(b) + ".")
	case b.Platform != "" && !platformFits(d, b.Platform):
		return wrongPath(what + " was built for " + short(b.Platform) + ", which " + d.String() + "/ does not hold; upload it below " +
			"the directory of that platform.")
	}
	return nil
}

// archiveFits reports the archive a tree's binaries are: a zip for Windows, a .tgz for macOS, a tar of R 4.6 for the other systems.
func archiveFits(d contribDir, a pkgfile.Archive) bool {
	switch d.kind {
	case dirWindows:
		return a == pkgfile.Zip
	case dirMacOS:
		return a == pkgfile.Tgz
	}
	return a != pkgfile.Zip && a != pkgfile.Tgz
}

// platformFits reports a platform a directory holds (Q-CRAN-14): mingw32 or w64 below bin/windows/, apple-darwin below bin/macosx/,
// and the architecture of a build that ends in arm64, aarch64 or x86_64.
func platformFits(d contribDir, platform string) bool {
	switch {
	case d.kind == dirWindows && !strings.Contains(platform, "mingw32") && !strings.Contains(platform, "w64"):
		return false
	case d.kind == dirMacOS && !strings.Contains(platform, "apple-darwin"):
		return false
	}
	arch, _, _ := strings.Cut(platform, "-")
	switch {
	case strings.HasSuffix(d.build, "arm64"), strings.HasSuffix(d.build, "aarch64"):
		return arch == "aarch64" || arch == "arm64"
	case strings.HasSuffix(d.build, "x86_64"):
		return arch == "x86_64"
	}
	return true
}

// binaryHome names where a binary of its Built belongs, for a sentence.
func binaryHome(b *pkgfile.Built) string {
	if b.OSType == "windows" {
		return "bin/windows/contrib/" + b.Minor() + "/"
	}
	if strings.Contains(b.Platform, "apple-darwin") {
		return "the bin/macosx/ directory of its build for R " + b.Minor()
	}
	return "the contrib/" + b.Minor() + "/ directory of its platform below bin/"
}

// archiveHome names the tree of an archive, for a sentence.
func archiveHome(a pkgfile.Archive, minor string) string {
	switch a {
	case pkgfile.Zip:
		return "bin/windows/contrib/" + minor + "/"
	case pkgfile.Tgz:
		return "the bin/macosx/ directory of its build for R " + minor
	}
	return "the contrib/" + minor + "/ directory of its platform below bin/"
}

// fileFits holds the file's name to the DESCRIPTION's Package and Version: <Package>_<Version> and its tree's extension, and for R 4.6's
// trees whatever R writes after a "_" (`<pkg>_<ver>_R_<system>-<build>.tar.xz`). want is the name the file belongs at.
func fileFits(loc location, p *pkgfile.Package) (want string, ok bool) {
	stem := p.Name + "_" + p.Version.String()
	switch loc.dir.kind {
	case dirSource:
		want = stem + pkgfile.TarGz.String()
	case dirWindows:
		want = stem + pkgfile.Zip.String()
	case dirMacOS:
		want = stem + pkgfile.Tgz.String()
	default:
		got, ext, _, _ := splitExt(loc.file)
		want = stem + ext
		return want, got == stem || strings.HasPrefix(got, stem+"_")
	}
	return want, loc.file == want
}
