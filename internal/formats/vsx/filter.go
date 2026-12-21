package vsx

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// delivered is the one filter every version a remote offers goes through before a byte of it is fetched or an answer names it
// (R-VSX-021, R-VSX-022). In this version it keeps every version: the delivery rules over IDs and publishers, the decisions of packs and
// dependencies and the minimum release age of vsx.minimumReleaseAge are VSX-7's, which changes this file alone. The engine applies the
// repository's delivery rules to the .vsix itself meanwhile (R-CUR-003).
func delivered(_ *formats.Request, _ rows.Version) bool { return true }
