package terraform

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.ViewWikiFinder = Format{}

// FindWiki implements [formats.ViewWikiFinder] (R-API-029, Q-TF-82): the package search finds a provider version by the name a
// configuration writes a resource or a data source of its documentation by, aws_s3_bucket for the page resources/s3_bucket of
// hashicorp/aws, case-insensitively and as a whole name. The documentation is wiki content (R-TF-023, Q-TF-81): the core keeps a version
// only for a caller who may read its wiki. A text that is no such name finds nothing and reads nothing.
func (Format) FindWiki(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	name, slugs, ok := docNameSlugs(f.Text)
	if !ok || len(f.Repos) == 0 {
		return nil, nil
	}
	p, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := p.DocFind(ctx, f.Repos, name, slugs, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// docNameSlugs reads a search text as the name of a resource or a data source, <type>_<slug>: the name in lower case and the slugs of a
// page it can name, itself (a page whose name carries the prefix) and the part after the type. A provider's type holds no underscore
// (R-TF-003), so the type ends at the first one. ok is false for a text that is no such name: without a type or a slug, or outside the
// grammar of a type and of a page's name (providerdocs, R-TF-023).
func docNameSlugs(text string) (name string, slugs []string, ok bool) {
	name = strings.ToLower(strings.TrimSpace(text))
	typ, rest, found := strings.Cut(name, "_")
	if !found || !ValidProviderType(typ) || rest == "" || len(rest) > docSlugMax {
		return "", nil, false
	}
	for _, r := range rest {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '-' && r != '.' {
			return "", nil, false
		}
	}
	if len(name) <= docSlugMax {
		slugs = append(slugs, name)
	}
	return name, append(slugs, rest), true
}

// docSlugMax is the longest page name the reader stores (providerdocs' grammar: one character and 127 more).
const docSlugMax = 128
