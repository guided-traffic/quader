package rpm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.PathExposer = (*Format)(nil)

// Unexposed implements [formats.PathExposer] for the raw files and the items operations (R-RPM-029, R-EP-014, Q-EP-78360): the name of a
// package file carries no epoch, so the file is exposed by the name and the `<EVR>` its row gives, as the metadata and the package route
// decide it. A path a remote names in several roots is exposed when each of its rows is, and a package it stores and its lists name no
// longer by the version it was stored with (Q-RPM-114800). A package file without either, and every file that is none, is not exposed: a root's metadata name every version, and the protocol serves them cut. A remote addressed itself is
// exposed whole (Q-RPM-92). One statement answers the page.
func (f *Format) Unexposed(ctx context.Context, h formats.Host, q formats.ExposureQuery, paths []string) ([]bool, error) {
	class := q.Repo.Class
	if q.Addressed != q.Repo.Name {
		class = formats.Virtual // its rules decide what its members store
	}
	if _, whole := f.Exposure().Dimensions().Whole[class]; whole {
		return make([]bool, len(paths)), nil
	}
	var files []string
	for _, p := range paths {
		if f.Classify(formats.Path{Path: p}).Version != "" {
			files = append(files, p)
		}
	}
	exposed := map[string]bool{}
	if len(files) > 0 {
		st, err := hostPort(h)
		if err != nil {
			return nil, err
		}
		vs, err := st.PathVersions(ctx, q.Repo.ID, files)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			before, seen := exposed[v.Path]
			exposed[v.Path] = (before || !seen) && q.View.Version(v.Name, v.EVR)
		}
	}
	out := make([]bool, len(paths))
	for i, p := range paths {
		out[i] = !exposed[p]
	}
	return out, nil
}
