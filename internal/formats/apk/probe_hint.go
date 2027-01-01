package apk

import (
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
)

// HintDirectoryMissing is the code of a probe that found no index at all (formats/alpine.md R-APK-017): the address ends somewhere else
// than the directories asked for suppose, so the remote's directories are to be named.
const HintDirectoryMissing = "apk_directory_missing"

var _ formats.ProbeHinter = remoteAdapter{}

// ProbeHint implements [formats.ProbeHinter]: no index was found in any directory asked.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	if a.Status != http.StatusNotFound && a.Status != http.StatusGone {
		return formats.ProbeHint{}, false
	}
	return formats.ProbeHint{Code: HintDirectoryMissing, Message: "No package index was found below this address: " + a.Address + " answered " +
		strconv.Itoa(a.Status) + ". Name the tree's directories under Advanced settings, for example v3.25/main/aarch64."}, true
}
