package rubygems

import (
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// gemFiles is a gem of the listed files with the files the caller may read, and whether those are all of them.
type gemFiles struct {
	fold, name, md5 string
	files           []rows.Listed
	whole           bool
}

// listedGems reads the files the repository lists and keeps, per gem in the byte order of the names, those the caller may read
// (readable): what versions, names and the specs files are rendered from. A gem of which the caller reads no file is left out.
func listedGems(ctx context.Context, rq *formats.Request) ([]gemFiles, error) {
	all, err := readAccess(ctx, rq)
	if err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	ls, err := st.Listed(ctx, rq.RepoRef().ID)
	if err != nil {
		return nil, err
	}
	if err := chargeListed(ctx, ls); err != nil {
		return nil, err
	}
	cand := make([]listed, len(ls))
	for i, l := range ls {
		cand[i] = listed{name: l.Name, version: l.Version, platform: l.Platform}
	}
	ok, err := readable(ctx, rq, cand, all)
	if err != nil {
		return nil, err
	}
	var out []gemFiles
	for i, l := range ls {
		if len(out) == 0 || out[len(out)-1].fold != l.Fold {
			out = append(out, gemFiles{fold: l.Fold, name: l.Name, md5: l.InfoMD5, whole: true})
		}
		g := &out[len(out)-1]
		if ok[i] {
			g.files = append(g.files, l)
		} else {
			g.whole = false
		}
	}
	kept := out[:0]
	for _, g := range out {
		if len(g.files) > 0 {
			kept = append(kept, g)
		}
	}
	return kept, nil
}

// handleVersions is GET and HEAD of versions (R-GEMS-005): the header with the repository's creation time, then the gems the
// caller may read in the byte order of the names, each with a line, or several where its entries take more than a piece (linesOf): its
// listed files in RubyGems' order and the MD5 of its info as this caller is served it. The MD5 kept with the gem is that of a caller who
// reads every file; for a caller who reads fewer, the info is rendered and summed. A remote's is the upstream's (handleRemoteIndex).
func (f *Format) handleVersions(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if builds(rq) {
		return f.handleBuilt(ctx, rq, w, mediaText)
	}
	if rq.Repo.Class == formats.Remote {
		return f.handleRemoteIndex(ctx, rq, w, mediaText)
	}
	gems, err := listedGems(ctx, rq)
	if err != nil {
		return err
	}
	body, err := versionsDoc(rq.Repo.CreatedAt, gems, func(g gemFiles) (string, error) { return partialMD5(ctx, rq, g) })
	if err != nil {
		return err
	}
	return writeDoc(w, rq, mediaText, body, index.MD5(body))
}

// versionsDoc is the versions file of a local repository's gems; partial is the MD5 of the info of a gem the caller reads only some files of.
func versionsDoc(createdAt time.Time, gems []gemFiles, partial func(gemFiles) (string, error)) ([]byte, error) {
	doc := index.Versions{CreatedAt: createdAt.UTC().Format(time.RFC3339)}
	for _, g := range gems {
		md5 := g.md5
		if !g.whole {
			var err error
			if md5, err = partial(g); err != nil {
				return nil, err
			}
		}
		doc.Lines = append(doc.Lines, linesOf(index.VersionsLine{Name: g.name, Versions: entries(g.files), MD5: md5})...)
	}
	return doc.Render(), nil
}

// entries are a gem's files as its versions line lists them: in RubyGems' order, a platform file as <version>-<platform>.
func entries(files []rows.Listed) []index.Entry {
	lines := make([]index.InfoLine, len(files))
	for i, f := range files {
		lines[i] = index.InfoLine{Version: f.Version, Platform: indexPlatform(f.Platform)}
	}
	index.SortInfo(lines)
	out := make([]index.Entry, len(lines))
	for i, l := range lines {
		out[i] = index.Entry{Version: l.Version, Platform: l.Platform}
	}
	return out
}

// partialMD5 is the MD5 of the info file a caller who reads only some files of a gem is served (handleInfo).
func partialMD5(ctx context.Context, rq *formats.Request, g gemFiles) (string, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return "", err
	}
	files, err := st.Files(ctx, nil, rq.RepoRef().ID, g.fold)
	if err != nil {
		return "", err
	}
	type key struct{ version, platform string }
	shown := map[key]bool{}
	for _, l := range g.files {
		shown[key{l.Version, l.Platform}] = true
	}
	kept := files[:0]
	for _, f := range listedFiles(files) {
		if shown[key{f.Version, f.Platform}] {
			kept = append(kept, f)
		}
	}
	body, err := index.RenderKept(rows.IndexLines(kept))
	if err != nil {
		return "", err
	}
	return index.MD5(body), nil
}

// handleNames is GET and HEAD of names (R-GEMS-005): `---` and the names versions lists for the caller; a remote's is the upstream's.
func (f *Format) handleNames(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if builds(rq) {
		return f.handleBuilt(ctx, rq, w, mediaText)
	}
	if rq.Repo.Class == formats.Remote {
		return f.handleRemoteIndex(ctx, rq, w, mediaText)
	}
	gems, err := listedGems(ctx, rq)
	if err != nil {
		return err
	}
	list := make([]string, len(gems))
	for i, g := range gems {
		list[i] = g.name
	}
	body := index.RenderNames(list)
	return writeDoc(w, rq, mediaText, body, index.MD5(body))
}
