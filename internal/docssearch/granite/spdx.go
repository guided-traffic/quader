package granite

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// PURL is the model's package URL: the Hub repository at the pinned revision.
func (p Pin) PURL() string { return "pkg:huggingface/" + p.Repository + "@" + p.Revision }

// CPE is the model's CPE 2.3 name: the Hub owner as the vendor, the repository's name as the product, the revision as the version.
// The document names it so that syft takes it and guesses none: for this package without a CPE, syft's sbom-cataloger made up 22 from
// the name's parts (vendors such as ibm and ibm-granite/granite), on which a scanner can match another product's advisories.
func (p Pin) CPE() string {
	owner, name, _ := strings.Cut(p.Repository, "/")
	return "cpe:2.3:a:" + strings.ToLower(owner) + ":" + strings.ToLower(name) + ":" + p.Revision + ":*:*:*:*:*:*:*"
}

// spdxDocument and its parts are the fields of SPDX 2.3 that the model's document fills.
type spdxDocument struct {
	SPDXVersion       string             `json:"spdxVersion"`
	DataLicense       string             `json:"dataLicense"`
	SPDXID            string             `json:"SPDXID"`
	Name              string             `json:"name"`
	DocumentNamespace string             `json:"documentNamespace"`
	CreationInfo      spdxCreationInfo   `json:"creationInfo"`
	Packages          []spdxPackage      `json:"packages"`
	Files             []spdxFile         `json:"files"`
	Relationships     []spdxRelationship `json:"relationships"`
}

type spdxCreationInfo struct {
	Created  string   `json:"created"`
	Creators []string `json:"creators"`
}

type spdxPackage struct {
	Name             string            `json:"name"`
	SPDXID           string            `json:"SPDXID"`
	VersionInfo      string            `json:"versionInfo"`
	Supplier         string            `json:"supplier"`
	DownloadLocation string            `json:"downloadLocation"`
	FilesAnalyzed    bool              `json:"filesAnalyzed"`
	LicenseConcluded string            `json:"licenseConcluded"`
	LicenseDeclared  string            `json:"licenseDeclared"`
	CopyrightText    string            `json:"copyrightText"`
	PrimaryPurpose   string            `json:"primaryPackagePurpose"`
	ExternalRefs     []spdxExternalRef `json:"externalRefs"`
}

type spdxExternalRef struct {
	Category string `json:"referenceCategory"`
	Type     string `json:"referenceType"`
	Locator  string `json:"referenceLocator"`
}

type spdxFile struct {
	FileName         string         `json:"fileName"`
	SPDXID           string         `json:"SPDXID"`
	Checksums        []spdxChecksum `json:"checksums"`
	LicenseConcluded string         `json:"licenseConcluded"`
	CopyrightText    string         `json:"copyrightText"`
}

type spdxChecksum struct {
	Algorithm string `json:"algorithm"`
	Value     string `json:"checksumValue"`
}

type spdxRelationship struct {
	Element string `json:"spdxElementId"`
	Type    string `json:"relationshipType"`
	Related string `json:"relatedSpdxElement"`
}

// SPDX is the model as an SPDX 2.3 document, created at created (the build's commit time, so a commit writes the same document): one
// package (the repository at the pinned revision, its licence, its CPE, its package URL, and the Hub's address of that revision) and
// the pinned files with their SHA-256, each described by the document. The package does not list the files as its own: SPDX would
// then need a verification code of SHA-1 sums, which model.sums does not hold.
func (p Pin) SPDX(created time.Time) ([]byte, error) {
	const pkgID = "SPDXRef-Package-model"
	doc := spdxDocument{
		SPDXVersion:       "SPDX-2.3",
		DataLicense:       "CC0-1.0",
		SPDXID:            "SPDXRef-DOCUMENT",
		Name:              p.Repository + "@" + p.Revision,
		DocumentNamespace: "https://github.com/guided-traffic/quader/spdx/docs-search-model/" + p.Repository + "/" + p.Revision,
		CreationInfo: spdxCreationInfo{
			Created:  created.UTC().Format(time.RFC3339),
			Creators: []string{"Organization: Guided Traffic", "Tool: quader-model-spdx"},
		},
		Packages: []spdxPackage{{
			Name:             p.Repository,
			SPDXID:           pkgID,
			VersionInfo:      p.Revision,
			Supplier:         "Organization: " + strings.SplitN(p.Repository, "/", 2)[0],
			DownloadLocation: "https://huggingface.co/" + p.Repository + "/tree/" + p.Revision,
			LicenseConcluded: p.License,
			LicenseDeclared:  p.License,
			CopyrightText:    "NOASSERTION",
			PrimaryPurpose:   "OTHER",
			ExternalRefs: []spdxExternalRef{
				{Category: "SECURITY", Type: "cpe23Type", Locator: p.CPE()},
				{Category: "PACKAGE-MANAGER", Type: "purl", Locator: p.PURL()},
			},
		}},
		Relationships: []spdxRelationship{{Element: "SPDXRef-DOCUMENT", Type: "DESCRIBES", Related: pkgID}},
	}
	for i, f := range p.Files {
		id := fmt.Sprintf("SPDXRef-File-%02d", i+1)
		doc.Files = append(doc.Files, spdxFile{
			FileName:         "./model/" + f.Path,
			SPDXID:           id,
			Checksums:        []spdxChecksum{{Algorithm: "SHA256", Value: f.SHA256}},
			LicenseConcluded: "NOASSERTION",
			CopyrightText:    "NOASSERTION",
		})
		doc.Relationships = append(doc.Relationships, spdxRelationship{Element: "SPDXRef-DOCUMENT", Type: "DESCRIBES", Related: id})
	}
	return json.MarshalIndent(doc, "", "  ")
}
