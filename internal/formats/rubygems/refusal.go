package rubygems

import (
	"mime"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// ReadRefusal implements [formats.RefusalReader] (R-GEMS-015, Q-GEMS-41): rubygems.org serves the .gem files and the .rz files from an
// object store, which answers a file it does not hold with 403 and an XML error document [V-live]. Such a 403 of a .gem or a .rz is the
// file's absence: 404, remembered for the negative period. Any other 401 or 403, of these files without the XML or of any other path, is
// the upstream's refusal of the remote's account and stays the engine's (502 upstream_auth_failed).
func (remoteAdapter) ReadRefusal(p formats.Path, status int, header http.Header) formats.UpstreamRefusal {
	if status != http.StatusForbidden {
		return formats.UpstreamRefusal{}
	}
	if k := classifyRemote(p); k != pathGem && k != pathRZ {
		return formats.UpstreamRefusal{}
	}
	t, _, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err != nil || (t != "application/xml" && t != "text/xml") {
		return formats.UpstreamRefusal{}
	}
	return formats.UpstreamRefusal{Missing: true}
}
