package repository

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/vsx/sigzip"
)

// The rule of the VS Code extension format's member of a document that the schema cannot say (formats/vsx.md R-VSX-022, Q-VSX-9660): a
// remote's upstream keys are read when they are saved. A create from the preset's URL has open-vsx.org's key by then
// (applyPresetSettings); a remote without keys is allowed, and trusts the key its upstream names.

const (
	vsxFormat      = "vsx"
	vsxKeysPointer = "/vsx/upstreamKeys"
)

// validateVSX checks vsx.upstreamKeys of a remote repository: a text that holds no key, a cut block, a private key or a key other than
// Ed25519 answers invalid_value with the reason public_key, more keys than a .vsix is checked with at_most.
func validateVSX(v *validation, info catalog.Entry, d *Document) {
	if string(info.ID) != vsxFormat || d.Class != Remote || len(d.VSX) == 0 {
		return
	}
	var m struct {
		Keys string `json:"upstreamKeys"`
	}
	if json.Unmarshal(d.VSX, &m) != nil || strings.TrimSpace(m.Keys) == "" {
		return // the schema refused it, or there are none
	}
	switch _, err := sigzip.ParseKeys([]byte(m.Keys)); {
	case errors.Is(err, sigzip.ErrTooManyKeys):
		v.put(errs.AtMost(vsxKeysPointer, sigzip.MaxKeys, errs.UnitEntries))
	case err != nil:
		v.put(errs.InvalidValue(vsxKeysPointer, errs.ReasonPublicKey, err.Error()))
	}
}
