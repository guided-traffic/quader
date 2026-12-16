package terraform

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

var _ formats.ViewRefresher = remoteAdapter{}

// ViewPages implements [formats.ViewRefresher] (repositories-and-proxy.md Q-REPO-627): a module's and a provider's version list name every
// version the registry offers, and a module version's stored download answer whether the registry still has it (R-REPO-079); a screen of
// the module or the provider renews them past their period. The registry protocols carry no deprecation or yank of a version.
//
// What the package is reads off its address, not off an order of guesses: a remote's provider is "<hostname>/<ns>/<type>" (R-TF-019),
// whose hostname holds a "." or a ":", and a module "<ns>/<name>/<system>", whose namespace may hold neither (ValidModulePart), so no
// name is both. A provider "<ns>/<type>" is a local repository's; a remote holds none.
func (remoteAdapter) ViewPages(pkg, ver string) []formats.PageRef {
	first, _, _ := strings.Cut(pkg, "/")
	if strings.ContainsAny(first, ".:") {
		if _, ok := SplitMirrorProvider(pkg); ok {
			return []formats.PageRef{{Path: formats.Path{Path: MirrorVersionsPath(pkg)}}}
		}
		return nil
	}
	if _, ok := SplitPackage(pkg); !ok {
		return nil
	}
	pages := []formats.PageRef{{Path: formats.Path{Path: VersionsDocumentPath(pkg)}}}
	if ver != "" && version.Valid(ver) {
		pages = append(pages, formats.PageRef{Path: formats.Path{Path: LocationPath(pkg, ver)}})
	}
	return pages
}

// RefreshPage implements [formats.ViewRefresher]: the page alone.
func (remoteAdapter) RefreshPage(ctx context.Context, r formats.PageRefresh) error {
	return formats.RefreshDocument(ctx, r)
}
