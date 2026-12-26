// Package openvsxkeys holds the public key open-vsx.org signs its extensions with (formats/vsx.md R-VSX-015, R-VSX-016): the Ed25519 key
// with the ID 14ccb407-4e79-41ed-be5a-6d608325c45a, as https://open-vsx.org/api/-/public-key/<id> served it on 2026-12-21, unchanged. The
// format gives it to its preset open-vsx as vsx.upstreamKeys (Q-VSX-9660). It embeds the file and nothing else.
//
// TestR_VSX_016_OpenVSXsKeyIsPinned of this package pins the key. A new key of open-vsx.org is a release of Quader; until then an
// administrator adds it to the remote's upstream keys.
package openvsxkeys

import _ "embed" // the key file

//go:embed open-vsx-14ccb407.pem
var openVSX string

// PEM is the key as one PEM block PUBLIC KEY: the value of vsx.upstreamKeys of the preset open-vsx.
func PEM() string { return openVSX }
