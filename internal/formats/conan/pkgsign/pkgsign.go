// Package pkgsign reads the file a Conan 2 package signing plugin names its signatures in (pkg_sign.py of Conan 2.35.0;
// formats/conan.md R-CONAN-029, Q-CONAN-34). The plugin defines its methods, so Quader reads whose they are and verifies none:
//
//	metadata/sign/pkgsign-manifest.json      the SHA-256 of each file of the revision
//	metadata/sign/pkgsign-signatures.json    {"signatures": [{"method": …, "provider": …, "sign_artifacts": {…}}]}  ◀ read here
//	metadata/sign/…                          the plugin's own files
//
// A client wrote the file, so it is read within bounds and its names are cut to a line of printable text. It is a leaf: it imports
// internal/formats/untrusted and the standard library only.
package pkgsign

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

const (
	// File is the path of the signatures file in its revision.
	File = "metadata/sign/pkgsign-signatures.json"
	// MediaType names the file to the signature check, which has no scheme of its own for it: Quader reads whose the signatures are.
	MediaType = "application/vnd.quader.conan-pkgsign+json"
)

// The bounds of the file (R-CONAN-029): a plugin writes one signature, a revision signed by several names a few.
const (
	// MaxBytes bounds the file as it is stored.
	MaxBytes = 256 << 10
	// MaxSignatures is how many signatures of a file are read.
	MaxSignatures = 16
	maxValues     = 10_000
	maxDepth      = 16
	maxName       = 64 // characters of a method or a provider
)

// Signature is one signature of a file: the method and the provider as the plugin names them, "" for one it does not name.
type Signature struct {
	Method, Provider string
}

// String names the signature in one line: "openssl-dgst (acme)".
func (s Signature) String() string {
	switch {
	case s.Method == "":
		return s.Provider
	case s.Provider == "":
		return s.Method
	}
	return s.Method + " (" + s.Provider + ")"
}

// Parse reads the signatures of a file, at most [MaxSignatures], and how many it names.
func Parse(data []byte) (read []Signature, total int, err error) {
	if len(data) > MaxBytes {
		return nil, 0, fmt.Errorf("pkgsign: the file is larger than %d bytes", MaxBytes)
	}
	if err := untrusted.CheckJSON(data, untrusted.Limits{JSONDepth: maxDepth, JSONMembers: maxValues}); err != nil {
		return nil, 0, err
	}
	var doc struct {
		Signatures []struct {
			Method   any `json:"method"`
			Provider any `json:"provider"`
		} `json:"signatures"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, 0, fmt.Errorf("pkgsign: the file is not the JSON Conan reads: %w", err)
	}
	total = len(doc.Signatures)
	for _, s := range doc.Signatures[:min(total, MaxSignatures)] {
		read = append(read, Signature{Method: name(s.Method), Provider: name(s.Provider)})
	}
	return read, total, nil
}

// name is a value as one line of printable text, cut to maxName characters; "" for anything but a string.
func name(v any) string {
	s, _ := v.(string)
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsGraphic(r) || unicode.IsSpace(r) }), " ")
	if r := []rune(s); len(r) > maxName {
		return string(r[:maxName-1]) + "…"
	}
	return s
}
