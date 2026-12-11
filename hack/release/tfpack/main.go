// Command tfpack packs the executables of Quader's Terraform provider into the files of a provider release
// (docs/spec/terraform-provider.md R-TFP-002), for hack/release/terraform-provider.sh:
//
//	go run ./hack/release/tfpack -version 0.250.0 -mtime 1765400000 -out dist <staging dir>
//
// The staging directory holds one directory per platform, named <os>_<arch>, each with the one executable of that platform. The
// output is terraform-provider-quader_<version>_<os>_<arch>.zip per platform, terraform-provider-quader_<version>_manifest.json
// with the protocol version 6.0, and terraform-provider-quader_<version>_SHA256SUMS over the zips and the manifest, the files the
// provider registry protocol and the format's upload read (formats/terraform.md R-TF-006). The same executables and the same -mtime
// give the same bytes: every entry carries that time and mode 0755, so a release job that runs again uploads the same zips, which
// the upload answers with 200.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

const providerType = "quader"

// manifest is the release's manifest as the publishing guide of the public registries writes it: the provider speaks protocol 6
// only (Q-TFP-1).
const manifest = `{"version":1,"metadata":{"protocol_versions":["6.0"]}}` + "\n"

var (
	versionPattern  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	platformPattern = regexp.MustCompile(`^[a-z0-9]+_[a-z0-9]+$`)
)

func main() {
	version := flag.String("version", "", "the release's version without a leading v, e.g. 0.250.0")
	mtime := flag.Int64("mtime", 0, "the modification time of every zip entry, in seconds since the epoch (the commit's time)")
	out := flag.String("out", "", "the directory the release files are written to")
	flag.Parse()
	if err := pack(*version, time.Unix(*mtime, 0).UTC(), flag.Arg(0), *out); err != nil {
		fmt.Fprintln(os.Stderr, "tfpack:", err)
		os.Exit(1)
	}
}

func pack(version string, mtime time.Time, staging, out string) error {
	if !versionPattern.MatchString(version) {
		return fmt.Errorf("-version %q is not X.Y.Z", version)
	}
	if staging == "" || out == "" || flag.NArg() != 1 {
		return errors.New("usage: tfpack -version X.Y.Z -mtime <seconds> -out <dir> <staging dir>")
	}
	dirs, err := os.ReadDir(staging)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return err
	}
	prefix := "terraform-provider-" + providerType + "_" + version + "_"
	sums := map[string][sha256.Size]byte{}
	for _, d := range dirs {
		if !d.IsDir() || !platformPattern.MatchString(d.Name()) {
			return fmt.Errorf("%s: the staging directory holds only <os>_<arch> directories", d.Name())
		}
		name := prefix + d.Name() + ".zip"
		b, err := zipPlatform(filepath.Join(staging, d.Name()), mtime)
		if err != nil {
			return fmt.Errorf("%s: %w", d.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(out, name), b, 0o644); err != nil { //nolint:gosec // G306: release files are public
			return err
		}
		sums[name] = sha256.Sum256(b)
	}
	if len(sums) == 0 {
		return errors.New("the staging directory holds no platform")
	}
	name := prefix + "manifest.json"
	if err := os.WriteFile(filepath.Join(out, name), []byte(manifest), 0o644); err != nil { //nolint:gosec // G306: release files are public
		return err
	}
	sums[name] = sha256.Sum256([]byte(manifest))
	return os.WriteFile(filepath.Join(out, prefix+"SHA256SUMS"), sha256sums(sums), 0o644) //nolint:gosec // G306: release files are public
}

// zipPlatform is the zip of a platform: the one file of dir at the zip's root, deflated, mode 0755, dated mtime.
func zipPlatform(dir string, mtime time.Time) ([]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if len(entries) != 1 || !entries[0].Type().IsRegular() {
		return nil, errors.New("a platform's directory holds exactly the provider's executable")
	}
	f, err := os.Open(filepath.Join(dir, entries[0].Name())) //nolint:gosec // G304: the one file of the staging directory the release script wrote
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: entries[0].Name(), Method: zip.Deflate, Modified: mtime}
	h.SetMode(0o755)
	w, err := zw.CreateHeader(h)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(w, f); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// sha256sums is the SHA256SUMS of the files: "<hex>  <name>" per file, sorted by name, each line ended by LF, as sha256sum writes it.
func sha256sums(sums map[string][sha256.Size]byte) []byte {
	names := make([]string, 0, len(sums))
	for n := range sums {
		names = append(names, n)
	}
	sort.Strings(names)
	var b bytes.Buffer
	for _, n := range names {
		fmt.Fprintf(&b, "%x  %s\n", sums[n], n)
	}
	return b.Bytes()
}
