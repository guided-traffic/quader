package repository

import (
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
)

// The rules of the Hex format's member of a document that the schema cannot say (formats/hex.md R-HEX-016, Q-HEX-72): a remote needs a
// key of its upstream, and each key is read when it is saved. A create from the preset's URL has hex.pm's root keys by then
// (applyPresetSettings).

const (
	hexFormat           = "hex"
	hexRootKeysPointer  = "/hex/upstreamRootKeys"
	hexPublicKeyPointer = "/hex/upstreamPublicKey"
	// hexMinRSABits and hexMaxRSABits are the smallest and the largest key of an upstream with one public key.
	hexMinRSABits = 2048
	hexMaxRSABits = 8192
	hexRSABits    = "an RSA key of 2048 to 8192 bits"
	// hexMaxRootKeys is the most root keys a remote is set up with: hex.pm has three.
	hexMaxRootKeys = 16
)

// validateHex checks the keys of a remote repository (R-HEX-016): neither set answers hex_upstream_key_required at the public key's
// pointer, one that does not read invalid_value at its own with the reason.
func validateHex(v *validation, info catalog.Entry, d *Document) {
	if string(info.ID) != hexFormat || d.Class != Remote {
		return
	}
	var m struct {
		RootKeys  string `json:"upstreamRootKeys"`
		PublicKey string `json:"upstreamPublicKey"`
	}
	if len(d.Hex) > 0 && json.Unmarshal(d.Hex, &m) != nil {
		return // the schema refused it
	}
	root, public := strings.TrimSpace(m.RootKeys), strings.TrimSpace(m.PublicKey)
	if root == "" && public == "" {
		if !d.probeOnly {
			v.put(errs.Refused(hexPublicKeyPointer, errs.CodeHexUpstreamKeyRequired, "is required: a Hex remote reads only what a key of the upstream signed; paste the "+
				"upstream's public key as PEM, the file it serves at public_key"))
		}
		return
	}
	if root != "" {
		keys, err := registry.RootKeysOf([]byte(root))
		switch {
		case err != nil:
			v.put(errs.InvalidValue(hexRootKeysPointer, errs.ReasonPublicKey, plainKeyError(err)))
		case len(keys.Keys) > hexMaxRootKeys:
			v.put(errs.AtMost(hexRootKeysPointer, hexMaxRootKeys, errs.UnitEntries))
		}
	}
	if public != "" {
		key, err := registry.ParseRSAPublicKey([]byte(public))
		switch {
		case err != nil:
			v.put(errs.InvalidValue(hexPublicKeyPointer, errs.ReasonPublicKey, plainKeyError(err)))
		case key.N.BitLen() < hexMinRSABits:
			v.put(errs.InvalidValue(hexPublicKeyPointer, errs.ReasonWeakKey, hexRSABits))
		case key.N.BitLen() > hexMaxRSABits:
			v.put(errs.InvalidValue(hexPublicKeyPointer, errs.ReasonPublicKey, hexRSABits))
		}
	}
}

// plainKeyError is a key's error without the package that read it.
func plainKeyError(err error) string { return strings.TrimPrefix(err.Error(), "hex registry: ") }
