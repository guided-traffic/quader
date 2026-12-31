package v1

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The preset repositories a setup may point a client at (formats.SetupData.UpstreamOn, formats/conda.md R-CONDA-021, Q-CONDA-73): a
// snippet that sends a client to a preset of the project upstream works only while that preset is switched on, and a new installation
// has every preset off (repositories-and-proxy.md R-REPO-068). The page names a preset only when it serves and the client the snippets
// set up may read it, so the snippet works and tells a reader nothing of a preset the reader could not list.

// upstreamOnField is the name a template or a guide section reads the presets by; only a format whose text names it has them read.
const upstreamOnField = ".UpstreamOn"

// readsUpstreamOn reports whether a template or a guide section of the format names [upstreamOnField].
func readsUpstreamOn(templates []formats.SetupTemplate, guide []formats.GuideSection) bool {
	for _, t := range templates {
		if strings.Contains(t.Template, upstreamOnField) {
			return true
		}
	}
	for _, g := range guide {
		if strings.Contains(g.Markdown, upstreamOnField) {
			return true
		}
	}
	return false
}

// presetOn reports whether a repository of the project upstream is a preset repository that is switched on and serves: not a
// placeholder (R-REPO-068), not being deleted, and not closed (upstreamServes).
func presetOn(r repository.Repository) bool {
	return r.Upstream != nil && r.Upstream.Kind == wellknown.KindPreset && !r.Placeholder() && upstreamServes(r)
}

// setupUpstreamOn reads the preset repositories of the format that are on and that the snippets' client may read: the reader when the
// snippets send the reader's credential (the repository requires one and the snippets are not without one), an anonymous caller of the
// clients' endpoint otherwise. Nil for a format whose text names none, for a Bastion, without a decision point, and when a read fails: the
// snippets then point no client at a preset.
func setupUpstreamOn(ctx context.Context, reader repository.Reader, acc *edge.Access, host clientsHost, format string,
	bastion, requiresAuth, withoutCredential bool, templates []formats.SetupTemplate, guide []formats.GuideSection,
) map[string]bool {
	if bastion || host.none || reader == nil || acc == nil || !readsUpstreamOn(templates, guide) {
		return nil
	}
	all, err := reader.ListProject(ctx, wellknown.ProjectKey)
	if err != nil {
		return nil
	}
	var on []qname.Repo
	for _, r := range all {
		if r.Format == format && presetOn(r) {
			on = append(on, r.Name)
		}
	}
	if len(on) == 0 {
		return nil
	}
	readable := host.readableAnonymously
	if requiresAuth && !withoutCredential {
		readable = host.readable
	}
	keys, err := readable(ctx, acc, on)
	if err != nil || len(keys) == 0 {
		return nil
	}
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k.Key] = true
	}
	return out
}
