package terraform

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"sort"
)

// h1File is one regular file of an unpacked provider zip: its path with "/" as the separator and the SHA-256 of its content.
type h1File struct {
	Name   string
	SHA256 [sha256.Size]byte
}

// h1Hash is the "h1:" hash Terraform records for a provider package (R-TF-006): the version 1 hash of golang.org/x/mod's dirhash
// (Hash1) over the package's unpacked directory, as Terraform's PackageHashV1 computes it for an installed provider. The files are
// sorted by name; each adds the line "<hex SHA-256>  <name>\n" to a SHA-256 whose sum, in standard base64, follows "h1:". Directories
// are not files and add nothing: Terraform hashes the unpacked directory, not the entries of the zip, so a zip's directory entries do
// not change the hash (the vector of h1_test.go, computed by Terraform itself, holds one). Names are those providerEntryName
// accepted, so none holds the newline Hash1 refuses.
func h1Hash(files []h1File) string {
	sorted := append([]h1File(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	h := sha256.New()
	for _, f := range sorted {
		fmt.Fprintf(h, "%x  %s\n", f.SHA256, f.Name)
	}
	return "h1:" + base64.StdEncoding.EncodeToString(h.Sum(nil))
}
