package app

import (
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/packages/readme"
)

// CacheRenderings names the replica's cache of finished renderings of the README renderer (R-UI-008).
const CacheRenderings = "readme_renderings"

const (
	// renderingsBytes bounds the cache: thousands of typical READMEs, and at least 32 at the HTML limit of 1 MiB.
	renderingsBytes = 32 << 20
	// renderingsTTL bounds an entry's age. The key names the input's digest and the policy, so an entry never goes stale; the time bounds
	// how long the fallback of a rendering that ran over its time is served when its own result never replaced it.
	renderingsTTL = 15 * time.Minute
)

// renderings is the Store of the replica's renderers: a registered cache, size-weighted.
type renderings struct {
	c *cache.Cache[string, readme.Result]
}

func (s renderings) Get(k string) (readme.Result, bool) { return s.c.Get(k) }
func (s renderings) Set(k string, r readme.Result)      { s.c.Set(k, r) }

// markupWork is the one Work of the replica's renderers (the README operation, the guides, the formats' documentation): the slots of the
// renderings that run at once and the cache of finished ones, registered in reg the first time it is asked for.
func (a *App) markupWork(reg *cache.Registry) *readme.Work {
	a.markupOnce.Do(func() {
		var store readme.Store
		if reg != nil {
			store = renderings{c: cache.Register(reg, CacheRenderings, cache.Options[string, readme.Result]{
				MaxBytes: renderingsBytes, SafetyTTL: renderingsTTL,
				Weigh: func(k string, r readme.Result) int64 { return int64(len(k) + len(r.HTML) + 32) },
			})}
		}
		a.markup = readme.NewWork(readme.WorkOptions{Store: store, Log: a.log.With("component", "markup")})
	})
	return a.markup
}

// readmeMarkup is the Host's Markup (ADR-196): the README renderer of the installation, with the operator's image origins, so a format's
// documentation is rendered and sanitized under the one policy of R-UI-008.
type readmeMarkup struct{ r *readme.Renderer }

var _ formats.Markup = readmeMarkup{}

// Markdown implements [formats.Markup].
func (m readmeMarkup) Markdown(src string) (string, bool) {
	res := m.r.Render(src)
	return res.HTML, res.Truncated
}

// SanitizeHTML implements [formats.Markup].
func (m readmeMarkup) SanitizeHTML(html string) string { return m.r.SanitizeHTML(html) }

// Policy implements [formats.Markup]: the renderer's PolicyHash.
func (m readmeMarkup) Policy() string { return m.r.PolicyHash() }

// hostMarkup builds the Markup of a Host from the ui.readme keys, as the README operation reads them. A configuration the renderer
// refuses stops the start-up: the same keys stop wirePackagesAPI.
func (a *App) hostMarkup() (formats.Markup, error) {
	rd, err := readme.New(readme.Options{
		MaxSourceBytes: int(a.cfg.UI.Readme.MaxSourceBytes),
		ImageOrigins:   a.cfg.UI.Readme.ExternalImageOrigins,
		OwnOrigins:     a.ownOrigins(),
		Work:           a.markupWork(a.Caches()),
	})
	if err != nil {
		return nil, fmt.Errorf("the documentation renderer of the format host: %w", err)
	}
	return readmeMarkup{r: rd}, nil
}
