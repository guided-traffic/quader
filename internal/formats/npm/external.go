package npm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The external dependency rewrite (R-NPM-034, Q-NPM-111 to Q-NPM-113): a virtual repository names generic remote repositories of its
// project in npm.externalDependencies; a dependency of a served version whose spec is an http or https tarball URL that one of them
// fetches byte for byte is rewritten to <registry URL>-/external/<remote>/<rest>, which that remote serves through /files/ with its
// caching, permissions and egress, decided for the caller (Host.Files, ADR-525). Any other spec passes unchanged.

// externalPrefix is the first two segments of the external route below a registry URL.
const externalPrefix = "-/external/"

// externalFields are the members of a version entry whose specs are rewritten: the ones a consumer installs. devDependencies are
// never installed from a registry, and a write through the virtual repository (?write=true) reads the target's own document.
func externalFields() []string {
	return []string{"dependencies", "optionalDependencies", "peerDependencies"}
}

// externalRemote is one usable entry of npm.externalDependencies: a generic remote of the virtual repository's project and its
// upstream URL, the folder whose files it fetches.
type externalRemote struct {
	Key      string
	Upstream *url.URL
}

// externalRemotes reads npm.externalDependencies of the virtual repository rq addresses and keeps, in order, the keys that name a
// remote of its project the host's hand-over serves today (FileHandover.Remote: a generic remote, not being deleted, not disabled,
// not a system repository, with an http or https upstream). A write refuses a key that names no generic remote (Q-NPM-112); one whose
// remote is deleted, disabled or changed after the write contributes nothing and is logged once (Q-NPM-122): the setting is read
// against the repositories as they are now, so a later change stops the rewrite without a write to the virtual one.
func (f *Format) externalRemotes(ctx context.Context, rq *formats.Request) ([]externalRemote, error) {
	keys := settingsOf(rq.Repo.Config).ExternalDependencies
	if len(keys) == 0 || rq.Repo.Class != formats.Virtual {
		return nil, nil
	}
	out := make([]externalRemote, 0, len(keys))
	for _, k := range keys {
		u, err := rq.Host.Files().Remote(ctx, rq, k)
		if err != nil {
			if errs.KindOf(err) == errs.NotFound {
				f.externalSkipped(ctx, rq, k)
				continue
			}
			return nil, err
		}
		f.skippedExternal.Delete(skippedExternalKey(rq, k))
		out = append(out, externalRemote{Key: k, Upstream: u})
	}
	return out, nil
}

// externalSkipped logs, once per process for a virtual repository and a key, that a key of npm.externalDependencies serves no more
// (Q-NPM-122): at warning level, since the tarball URLs it named go to the internet again, which an administrator wants to hear of
// once and not at every document. The memory is f.skippedExternal; a read that finds the key served again forgets it, so a later
// loss is logged again. It holds at most the keys of the virtual repositories (32 each) whose remote went away in this process.
func (f *Format) externalSkipped(ctx context.Context, rq *formats.Request, key string) {
	if _, logged := f.skippedExternal.LoadOrStore(skippedExternalKey(rq, key), struct{}{}); logged {
		return
	}
	log := rq.Log
	if log == nil {
		log = observability.LoggerFrom(ctx)
	}
	log.WarnContext(ctx, "a key of npm.externalDependencies names no generic remote repository that serves, so the tarball URLs it would serve stay the upstream's",
		"component", "npm-external", "repo", rq.Repo.Name.String(), "remote", key)
}

// skippedExternalKey is the key of f.skippedExternal: the virtual repository's id and the key of its setting.
func skippedExternalKey(rq *formats.Request, key string) string {
	return rq.Repo.ID + "\x00" + key
}

// externalFingerprint is what the rewrite of a document is a function of besides its bytes: each usable remote's key and upstream
// URL, in order. "" when nothing is rewritten, else "+x" and a hash, so that the content of a merged document, its validator and
// its rendition change when the list or a named remote's URL does (R-NPM-013).
func externalFingerprint(remotes []externalRemote) string {
	if len(remotes) == 0 {
		return ""
	}
	h := sha256.New()
	for _, r := range remotes {
		h.Write([]byte(r.Key))
		h.Write([]byte{0})
		h.Write([]byte(r.Upstream.String()))
		h.Write([]byte{0})
	}
	return "+x" + hex.EncodeToString(h.Sum(nil)[:16])
}

// rewriteExternal rewrites the specs of every version entry of p for the virtual repository whose registry URL (ending in a slash)
// is registry. An entry that is no object, and a member that is no object of strings, pass unchanged: the rendering refuses or
// passes them as it does without the rewrite.
func rewriteExternal(p *remote.Parsed, registry string, remotes []externalRemote) {
	if len(remotes) == 0 {
		return
	}
	for v, raw := range p.Versions {
		if out, ok := rewriteEntry(raw, registry, remotes); ok {
			p.Versions[v] = out
		}
	}
}

// rewriteEntry is the rewrite of one version entry; ok is false when nothing changed.
func rewriteEntry(raw json.RawMessage, registry string, remotes []externalRemote) (json.RawMessage, bool) {
	if !strings.Contains(string(raw), "http") {
		return nil, false
	}
	var entry map[string]json.RawMessage
	if json.Unmarshal(raw, &entry) != nil || entry == nil {
		return nil, false
	}
	changed := false
	for _, field := range externalFields() {
		deps, ok := entry[field]
		if !ok {
			continue
		}
		var specs map[string]json.RawMessage
		if json.Unmarshal(deps, &specs) != nil || specs == nil {
			continue
		}
		touched := false
		for dep, spec := range specs {
			var s string
			if json.Unmarshal(spec, &s) != nil {
				continue
			}
			if to, ok := externalURL(s, registry, remotes); ok {
				specs[dep], _ = json.Marshal(to)
				touched = true
			}
		}
		if touched {
			entry[field], _ = json.Marshal(specs)
			changed = true
		}
	}
	if !changed {
		return nil, false
	}
	out, err := json.Marshal(entry)
	return out, err == nil
}

// externalURL is the rewritten spec of a dependency, false when it stays (Q-NPM-113): an http or https URL without user information,
// query or fragment, whose scheme and host are those of a remote's upstream URL and whose path lies below the upstream's path, and
// that the remote would fetch exactly as written, so the client gets the bytes it would have fetched itself and its integrity holds.
// Of several remotes the one with the longest upstream path serves, the first in the list on a tie.
func externalURL(spec, registry string, remotes []externalRemote) (string, bool) {
	if !strings.HasPrefix(spec, "http://") && !strings.HasPrefix(spec, "https://") {
		return "", false
	}
	u, err := url.Parse(spec)
	if err != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(spec, "#") || u.Opaque != "" {
		return "", false
	}
	best, bestLen, bestRest := "", -1, ""
	for _, r := range remotes {
		rest, ok := externalRest(u, r.Upstream)
		if !ok {
			continue
		}
		if n := len(r.Upstream.EscapedPath()); n > bestLen {
			best, bestLen, bestRest = r.Key, n, rest
		}
	}
	if best == "" {
		return "", false
	}
	return registry + externalPrefix + best + "/" + bestRest, true
}

// externalRest is the escaped path of u below upstream, false when u is not one of upstream's files or would not be fetched as
// written: the canonical path the route reads from the rest, joined to upstream the way the remote joins it, must give u's path.
func externalRest(u, upstream *url.URL) (string, bool) {
	if u.Scheme != upstream.Scheme || hostOf(u) != hostOf(upstream) {
		return "", false
	}
	dir := strings.TrimSuffix(upstream.EscapedPath(), "/") + "/"
	rest, ok := strings.CutPrefix(u.EscapedPath(), dir)
	if !ok || rest == "" {
		return "", false
	}
	cleaned, err := formats.CleanPath(rest)
	if err != nil || cleaned.Folder || cleaned.Path == "" {
		return "", false
	}
	fetched, err := upstreamurl.Path(upstream, cleaned.Path)
	if err != nil || fetched.EscapedPath() != u.EscapedPath() {
		return "", false
	}
	return rest, true
}

// hostOf is the host of u as a client compares it: lower case, without the scheme's default port.
func hostOf(u *url.URL) string {
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if port == "" || (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		return host
	}
	return host + ":" + port
}

// handleExternal is GET -/external/{remote}/{path} (R-NPM-034): a virtual repository hands the request to the generic remote its
// npm.externalDependencies names, which serves the file for the caller with its own decision (ADR-525). Any other class, and a
// remote the setting does not name or that no longer serves, answers 404.
func (f *Format) handleExternal(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class != formats.Virtual {
		return notFound()
	}
	key, rest := rq.Params["remote"], rq.Params["path"]
	remotes, err := f.externalRemotes(ctx, rq)
	if err != nil {
		return err
	}
	for _, r := range remotes {
		if r.Key == key {
			return rq.Host.Files().ServeFile(w, rq, key, rest)
		}
	}
	return notFound()
}

// matchExternal matches "-/external/{remote}/{path...}": a remote key and a path of at least one segment, kept escaped as received.
func matchExternal(escaped string) (formats.Params, bool) {
	tail, ok := strings.CutPrefix(strings.TrimPrefix(escaped, "/"), externalPrefix)
	if !ok {
		return nil, false
	}
	key, rest, ok := strings.Cut(tail, "/")
	if !ok || key == "" || rest == "" || strings.Contains(key, "%") {
		return nil, false
	}
	return formats.Params{"remote": key, "path": rest}, true
}
