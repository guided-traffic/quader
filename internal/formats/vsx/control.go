package vsx

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The control manifest (R-VSX-023): GET vscode/control, the extensionsControlManifest VS Code's code reads at the gallery's controlUrl
// [V-doc]. VSCodium and code-server, set up with the control URL (R-VSX-024), refuse to install an extension it names in malicious and
// remove one installed; an entry without a dot names a publisher, whose every extension goes.
//
//	the remote's rule set ─▶ BlockedNames ─┬▶ a package rule that blocks <id>, the package not delivered by a version's allow ─▶ "<id>"
//	                                       └▶ a section that blocks <ns>.*, no allow below <ns>. (Set.Names)             ─▶ "<ns>"
//	                                       ─▶ {"malicious": [...], "learnMoreLinks": {entry: the Upstream tab}, "deprecated": {}, "search": []}
//
// A version's block, another section's pattern and the mode name nothing here (Q-VSX-20, Q-VSX-60): an editor removes what the manifest
// names whole, so it names only what the repository delivers nothing of. The manifest is computed per request from the rules of the
// replica's snapshot and read by whoever may read the repository, the anonymous subject included.

// controlCacheControl lets an editor keep the manifest five minutes, privately, as whether it may read it is the repository's policies'.
const controlCacheControl = "private, max-age=300"

// controlManifest is the manifest's JSON. Deprecated and search are VS Code's members Quader writes empty.
type controlManifest struct {
	Malicious      []string          `json:"malicious"`
	LearnMoreLinks map[string]string `json:"learnMoreLinks"`
	Deprecated     map[string]any    `json:"deprecated"`
	Search         []any             `json:"search"`
}

// handleControl is GET vscode/control: the manifest of the repository's delivery rules; a repository that is no remote has none and
// answers an empty one (R-VSX-023).
func (f *Format) handleControl(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: pathControl, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	var set *rules.Set
	if rq.RepoRef().Class == formats.Remote {
		set = formats.Delivery(rq)
	}
	repo := rq.RepoRef().Name
	links := rq.Host.Links(rq)
	m := manifestOf(set, func(entry string, publisher bool) string {
		q := url.Values{"name": {entry}}
		if publisher {
			q = url.Values{"q": {entry}}
		}
		return links.Page("projects/" + url.PathEscape(repo.Project) + "/repositories/" + url.PathEscape(repo.Key) + "/upstream?" + q.Encode())
	})
	return writeAnswer(rq, w, m, controlCacheControl)
}

// manifestOf is the manifest of a rule set (Q-VSX-20, Q-VSX-60): every extension a package rule blocks that no version's allow delivers,
// and every publisher <ns> a section <ns>.* blocks under which no package's or version's allow delivers a name, sorted; link builds the
// page an entry links to, "" for none. A nil set names nothing.
func manifestOf(set *rules.Set, link func(entry string, publisher bool) string) controlManifest {
	m := controlManifest{Malicious: []string{}, LearnMoreLinks: map[string]string{}, Deprecated: map[string]any{}, Search: []any{}}
	pkgs, sections := set.BlockedNames()
	allowed := set.Names()
	add := func(entry string, publisher bool) {
		m.Malicious = append(m.Malicious, entry)
		if l := link(entry, publisher); l != "" {
			m.LearnMoreLinks[entry] = l
		}
	}
	for _, p := range pkgs {
		if _, err := names.ParseID(p); err == nil && !set.Package(p).Delivered {
			add(p, false)
		}
	}
	for _, s := range sections {
		ns, ok := strings.CutSuffix(s, ".*")
		if !ok || names.ValidNamespace(ns) != nil || slices.ContainsFunc(allowed, func(n string) bool { return strings.HasPrefix(n, ns+".") }) {
			continue
		}
		add(ns, true)
	}
	slices.Sort(m.Malicious)
	m.Malicious = slices.Compact(m.Malicious)
	return m
}
