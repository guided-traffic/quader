package terraform

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// codeChecksumsMismatch is the 422 of an uploaded SHA256SUMS that does not describe the uploaded files (R-TF-006).
const codeChecksumsMismatch = "checksums_mismatch"

// renderSHA256SUMS renders a provider version's SHA256SUMS from Quader's own digests (R-TF-007, storage.md Q-STOR-640): one line
// "<hex>  <file>" per zip, sorted by file name, each ended by LF, as the release tooling of the public registries writes it. sums maps a
// zip's file name to its SHA-256.
func renderSHA256SUMS(sums map[string][]byte) []byte {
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

// checkUploadedSums compares a SHA256SUMS the publisher uploaded with the uploaded files (R-TF-006): every line names an uploaded
// file and carries that file's SHA-256, no file is named twice, and every zip has its line, so that the publisher's signature over it
// covers every platform Quader serves. digests maps each uploaded file (the zips and the manifest) to its SHA-256; zips lists the zips.
// A line is "<hex>  <file>" or "<hex> *<file>" (the binary mark of sha256sum), hex in either case, ended by LF or CRLF. Anything
// else answers 422 checksums_mismatch naming the first fault.
func checkUploadedSums(uploaded []byte, digests map[string][]byte, zips []string) error {
	listed := map[string]bool{}
	text := strings.TrimSuffix(string(uploaded), "\n")
	if text == "" {
		return sumsMismatch("The uploaded SHA256SUMS is empty.")
	}
	for i, line := range strings.Split(text, "\n") {
		sum, file, err := sumsLine(strings.TrimSuffix(line, "\r"))
		if err != nil {
			return sumsMismatch(fmt.Sprintf("Line %d of the uploaded SHA256SUMS is not \"<sha256>  <file>\".", i+1))
		}
		want, ok := digests[file]
		switch {
		case !ok:
			return sumsMismatch(fmt.Sprintf("The uploaded SHA256SUMS names %q, which is not uploaded.", shortName(file)))
		case listed[file]:
			return sumsMismatch(fmt.Sprintf("The uploaded SHA256SUMS names %q twice.", shortName(file)))
		case !bytes.Equal(sum, want):
			return sumsMismatch(fmt.Sprintf("The uploaded SHA256SUMS gives %q another SHA-256 than its uploaded bytes have.", shortName(file)))
		}
		listed[file] = true
	}
	for _, z := range zips {
		if !listed[z] {
			return sumsMismatch(fmt.Sprintf("The uploaded SHA256SUMS does not name the uploaded %q.", shortName(z)))
		}
	}
	return nil
}

func sumsLine(line string) (sum []byte, file string, err error) {
	if len(line) < 2*32+3 || line[64] != ' ' || (line[65] != ' ' && line[65] != '*') {
		return nil, "", fmt.Errorf("not a line of SHA256SUMS")
	}
	sum, err = hex.DecodeString(line[:64])
	return sum, line[66:], err
}

func sumsMismatch(detail string) error {
	return errs.E(errs.Unprocessable, codeChecksumsMismatch, detail)
}
