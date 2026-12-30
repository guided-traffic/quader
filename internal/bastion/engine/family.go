package engine

import (
	"strings"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
)

// classify reads the family, the format, the repository and the format's facts of an escaped path (R-BAS-018 step 3) with the one
// function both sides judge a forward by ([forwardable.Path]), over the link's state: its format table and the binding of the host.
func (e *engine) classify(p string) (forwardable.Class, bool) {
	st := e.d.Link.State()
	return forwardable.Path(p, st.Handshaken, st.Formats, forwardable.Bind(st.BoundRepository, st.BoundFormat, st.Formats))
}

// registryChallenge is the WWW-Authenticate value of a 401 below the registry root (R-OCI-004 step 1, R-BAS-051): the
// realm of the token service and the service on the Bastion's own base URL, as the main installation renders them for
// the host it answers for (R-BAS-017), the scope of a read of the path's name when it has one ([registryScope]), and
// error="invalid_token" for a credential the Bastion refused, in the main installation's order (Q-BAS-564).
func (e *engine) registryChallenge(scope string, rejected bool) string {
	var b strings.Builder
	b.WriteString(`Bearer realm="`)
	b.WriteString(e.realm)
	b.WriteString(`",service="`)
	b.WriteString(e.service)
	b.WriteString(`"`)
	if scope != "" {
		b.WriteString(`,scope="`)
		b.WriteString(scope)
		b.WriteString(`"`)
	}
	if rejected {
		b.WriteString(`,error="invalid_token"`)
	}
	return b.String()
}

// The read routes of the distribution specification below /v2/<name>/ (formats/oci.md R-OCI-001): the name is what stands
// before the last of them.
const (
	registryManifests = "/manifests/"
	registryBlobs     = "/blobs/"
	registryReferrers = "/referrers/"
)

// registryTagsList is the tag list's route, which ends the path.
const registryTagsList = "/tags/list"

// registryScope is the scope a read of an escaped path below /v2/ needs, "repository:<name>:pull", as the main installation's
// challenge names it (Q-BAS-564): the name is the path after /v2/ up to its read route, which is the image name on a bound host
// and "<projectKey>/<repoKey>/<image>" by path, the scope's name in both cases (formats/oci.md R-OCI-004). A client that takes the
// scope from the challenge alone (Ollama, formats/ollama.md R-OLL-006) asks the token service for it. A core route, a path
// without a read route and a name outside the distribution's characters name no scope; the client then asks for the scope of the
// operation it runs, and the main installation's challenge names it.
func registryScope(p string) string {
	rest, ok := strings.CutPrefix(p, forwardable.RegistryPrefix)
	if !ok || forwardable.CoreRoute(p) != "" {
		return ""
	}
	end := -1
	if strings.HasSuffix(rest, registryTagsList) {
		end = len(rest) - len(registryTagsList)
	}
	for _, r := range [...]string{registryManifests, registryBlobs, registryReferrers} {
		end = max(end, strings.LastIndex(rest, r))
	}
	if end <= 0 || !scopeName(rest[:end]) {
		return ""
	}
	return "repository:" + rest[:end] + ":pull"
}

// scopeName reports whether a name has only the characters of the distribution's names, slashes and the "~" of a cache view's
// key (qname.CacheSuffix), and neither starts nor ends with a slash: the characters the main installation's scope spells
// unescaped.
func scopeName(n string) bool {
	if strings.HasPrefix(n, "/") || strings.HasSuffix(n, "/") {
		return false
	}
	for i := range len(n) {
		c := n[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '.', c == '_', c == '-', c == '/', c == '~':
		default:
			return false
		}
	}
	return true
}

// The answers of the distribution specification (formats/oci.md R-OCI-003, R-OCI-008) that a Bastion gives itself below
// the registry root (Q-BAS-169).
const (
	distributionVersionHeader = "Docker-Distribution-Api-Version"
	distributionVersion       = "registry/2.0"
)

// registryCode maps a refusal onto the code of the distribution specification, as the format of the main installation
// maps its own (the table of R-OCI-008).
func registryCode(e *errs.Error) string {
	switch e.Kind {
	case errs.Unauthenticated:
		return "UNAUTHORIZED"
	case errs.Forbidden:
		return "DENIED"
	case errs.NotFound:
		return "NAME_UNKNOWN"
	case errs.MethodNotAllowed, errs.Misdirected:
		return "UNSUPPORTED"
	case errs.TooLarge:
		return "SIZE_INVALID"
	case errs.RangeNotSatisfiable:
		return "BLOB_UPLOAD_INVALID"
	case errs.RateLimited:
		return "TOOMANYREQUESTS"
	case errs.Unavailable:
		switch e.Code {
		case iface.CodeRateLimited, iface.CodeAddressBlocked, iface.CodeAuthTimeout:
			return "TOOMANYREQUESTS"
		}
		return "UNAVAILABLE"
	case errs.UpstreamFailed, errs.UpstreamTimeout:
		return "UNAVAILABLE"
	}
	return "UNKNOWN"
}

// registryErrorBody is one entry of the distribution's error list; detail carries the Bastion's own code (R-BAS-029,
// Q-BAS-169).
type registryErrorBody struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Detail  quaderProblem `json:"detail"`
}

// quaderProblem is the detail of an entry: the code of R-BAS-029.
type quaderProblem struct {
	Code string `json:"code"`
}
