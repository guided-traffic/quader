package settings

import (
	"bytes"
	_ "embed" // the built-in format table
	"fmt"
	"sync"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

//go:generate go run ../../tools/bastionformats -out builtin_formats.json

// builtinFormats is the handshake's format table of this release's formats, written by internal/tools/bastionformats from their
// descriptors: the Bastion imports no format (R-BAS-001), so the table travels into its binary as data.
//
//go:embed builtin_formats.json
var builtinFormats []byte

var decodedFormats = sync.OnceValue(func() iface.HandshakeFormats {
	var t iface.HandshakeFormats
	if err := iface.DecodeStrict(bytes.NewReader(builtinFormats), &t); err != nil {
		panic(fmt.Sprintf("the built-in format table does not decode: %v", err))
	}
	if err := t.Validate(); err != nil {
		panic(fmt.Sprintf("the built-in format table is invalid: %v", err))
	}
	return t
})

// BuiltinFormats is the format table a replica applies before its first handshake when it holds no stored one (R-BAS-095,
// Q-BAS-577): the table the main installation of the same release sends in its handshake, so that a fresh replica answers each
// format's family in its error shape and knows its read routes with a body. The first handshake replaces it, as it replaces a stored
// one. The table is shared: a caller reads it and never changes it.
func BuiltinFormats() iface.HandshakeFormats { return decodedFormats() }
