package rows

import "strings"

// LicenseDeprecationNotice is the licenseUrl a pack writes beside a licence of the type file (LicenseFileDeprecationUrl of
// NuGet.Packaging's LicenseMetadata): a page saying that licenseUrl is deprecated, never a package's licence.
const LicenseDeprecationNotice = "https://aka.ms/deprecateLicenseUrl"

// LicenseLink is the one rule of the address a NuGet licence links to where Quader names no file of its own: on a stored version's page,
// on the tab Upstream (formats/nuget.md Q-NUGET-196, Q-NUGET-197), and in the registration and the search beside no licence file
// (LicenseURL). It is "" for none: never NuGet's deprecation notice, and nothing beside a licence file (file true), which the version
// page offers itself or names in its details. Beside an expression it is the address the package wrote (a pack writes
// https://licenses.nuget.org/<expression>); alone it is an older package's only licence information. A registration leaf of an upstream
// names no licence file (its catalog entry has no license element), so the tab asks with file false and keeps the address a feed links a
// licence file to (nuget.org's licence page, another installation's flat container), but never the notice.
func LicenseLink(address string, file bool) string {
	u := strings.TrimSpace(address)
	if u == "" || file || strings.EqualFold(u, LicenseDeprecationNotice) {
		return ""
	}
	return u
}

// VersionPages builds the address of a version's page in Quader's web interface by its lowered ID and URL-form version (api-and-ui.md
// R-UI-111), on the origin of the web interface (formats.LinkBuilder.Page).
type VersionPages func(lowerID, lowerVersion string) string

// LicenseURL is the licenseUrl the registration and the search send for a version whose metadata object is metadata and whose package
// wrote address (R-NUGET-024, Q-NUGET-199): served, the flat container's address of the licence file, for a file the reading of the
// package found within its limits (LinkedOf); page, the version's page in Quader, for a licence file the package names and Quader does
// not link (outside its limits, or not checked), which that page names in its details; LicenseLink of address for every other.
// A client is so never linked to NuGet's deprecation notice, and never outside Quader for a licence file.
func LicenseURL(metadata []byte, address, served, page string) string {
	switch {
	case LinkedOf(metadata).License != "":
		return served
	case EmbeddedOf(metadata).License != "":
		return page
	}
	return LicenseLink(address, false)
}
