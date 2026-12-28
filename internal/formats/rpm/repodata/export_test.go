package repodata

import "github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"

// RenderWithin is Render with its limits lowered for a test, so that a bound is shown with kilobytes instead of megabytes.
func RenderWithin(p *rpmfile.Package, f Facts, lim Limits) (Entries, error) {
	return render(p, f, lim, Primary, Filelists, Other)
}
