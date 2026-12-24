package rubygems

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// A RubyGems version is yanked as a whole, with all its platforms (R-GEMS-012, Q-GEMS-14): its files leave versions, info, names and the
// specs files, its .rz answers 404, and its .gem files stay stored and served to whoever may read them, so that an unyank restores the
// version. `gem yank` and the platform's operation of yanked versions (api-and-ui.md R-API-085) are one operation: the rows, the info
// MD5, the gem's revision and package.metadata_changed, in one transaction.

var _ formats.Yanker = (*Format)(nil)

// maxYankForm bounds the form of `gem yank`: a name, a version and a platform.
const maxYankForm = 4 << 10

// The fields of the form `gem yank` sends (R-GEMS-012).
const (
	fieldGemName  = "gem_name"
	fieldVersion  = "version"
	fieldPlatform = "platform"
)

// Yank yanks, changes the reason of or unyanks one version of a local repository (R-API-085), decided as `gem yank` is.
func (f *Format) Yank(ctx context.Context, rq *formats.Request, c formats.YankChange) (*formats.Yank, bool, error) {
	return f.yank(ctx, rq, yankOf{name: c.Package, version: c.Version, yank: c.Yank})
}

// handleYank is DELETE api/v1/gems/yank (R-GEMS-012) with the form gem_name, version and optional platform: 200 with rubygems.org's
// sentence, also when the version already was yanked, whose reason it keeps.
func (f *Format) handleYank(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	form, err := yankForm(rq.Body)
	if err != nil {
		return err
	}
	y := yankOf{
		name: form.Get(fieldGemName), version: form.Get(fieldVersion), platform: form.Get(fieldPlatform), yank: &formats.Yank{}, keep: true,
	}
	if y.name == "" || y.version == "" {
		return errs.E(errs.Invalid, errs.CodeInvalid, "A yank names the gem and the version: gem yank <name> --version <version>.")
	}
	if _, _, err := f.yank(ctx, rq, y); err != nil {
		return err
	}
	label := y.version
	if y.platform != "" && y.platform != gemver.Ruby {
		label += "-" + gemver.NewPlatform(y.platform).String()
	}
	body := "Successfully deleted gem: " + y.name + " (" + label + ")"
	h := w.Header()
	h.Set("Content-Type", mediaText)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, err = io.WriteString(w, body)
	return err
}

// yankForm reads the form `gem yank` sends in the body of its DELETE, which net/http parses only for a POST, a PUT and a PATCH.
func yankForm(body io.Reader) (url.Values, error) {
	if body == nil {
		return url.Values{}, nil
	}
	b, err := io.ReadAll(io.LimitReader(body, maxYankForm+1))
	if err != nil {
		return nil, ioError(err)
	}
	if len(b) > maxYankForm {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The form of the yank is larger than 4 KiB.")
	}
	form, err := url.ParseQuery(string(b))
	if err != nil {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The form of the yank is not URL-encoded.", errs.WithCause(err))
	}
	return form, nil
}

// yankOf is one yank asked for: the gem's spelling, the version, the platform `gem yank --platform` names ("" for none), the yank to hold
// afterwards (nil to unyank) and whether a yank of a yanked version keeps its reason, as `gem yank`, which sends none, does.
type yankOf struct {
	name, version, platform string
	yank                    *formats.Yank
	keep                    bool
}

// yank sets the yank of a version: deploy on the gem's document and the gem's ownership (R-AUTHZ-018), the gem's lock, a version the
// repository does not hold live answered as missing, a platform that is not the version's only one refused, then the rows, the info MD5
// and the gem's revision in one transaction. A change that changes nothing writes and records nothing.
func (f *Format) yank(ctx context.Context, rq *formats.Request, y yankOf) (*formats.Yank, bool, error) {
	if names.Valid(y.name) != nil {
		return nil, false, notFound("gem " + y.name)
	}
	v, err := gemver.Parse(y.version)
	if err != nil {
		return nil, false, notFound("version " + y.version + " of " + y.name)
	}
	version, fold := v.String(), names.Fold(y.name)
	target := formats.Target{Package: y.name, Version: version, Path: names.InfoPath(y.name), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, mayNotDeploy(err, rq.Repo.Name)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef()
	if _, err := yankable(ctx, st, nil, repo.ID, fold, y, version); err != nil {
		return nil, false, err
	}
	var held *formats.Yank
	changed := false
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		changed = false
		pkg, _, err := pw.EnsureLocked(ctx, repo, y.name, y.name)
		if err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		if _, err := st.LockGem(ctx, tx, repo.ID, fold, y.name); err != nil {
			return err
		}
		files, err := yankable(ctx, st, tx, repo.ID, fold, y, version)
		if err != nil {
			return err
		}
		c := rows.YankChange{
			RepoID: repo.ID, RepoKey: rq.Repo.Name.String(), Fold: fold, Name: y.name, Version: version, Yanked: y.yank != nil,
			Actor: rq.Subject.ID,
		}
		switch {
		case y.yank != nil && y.keep && files[0].Yanked:
			c.Reason = files[0].YankReason
		case y.yank != nil:
			c.Reason = y.yank.Reason
		}
		if c.Yanked {
			held = &formats.Yank{Reason: c.Reason}
		}
		if changed, err = st.SetYank(ctx, tx, c); err != nil || !changed {
			return err
		}
		if err := refreshInfo(ctx, st, tx, repo.ID, fold); err != nil {
			return err
		}
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return held, changed, nil
}

// yankable reads the live files of the version a yank names: 404 for a gem the repository holds in no such spelling or a version of no
// live file, and for a platform the version holds no file of; 422 for a platform beside which the version holds another one, since a
// version is yanked with all its platforms (H-4237).
func yankable(ctx context.Context, st Store, tx formats.Tx, repoID int64, fold string, y yankOf, version string) ([]rows.File, error) {
	g, found, err := st.Gem(ctx, tx, repoID, fold)
	switch {
	case err != nil:
		return nil, err
	case !found || g.Name != y.name:
		return nil, notFound("gem " + y.name)
	}
	files, err := st.Files(ctx, tx, repoID, fold)
	if err != nil {
		return nil, err
	}
	live := files[:0]
	for _, f := range files {
		if f.Version == version && f.State == rows.StateLive {
			live = append(live, f)
		}
	}
	if len(live) == 0 {
		return nil, notFound("version " + version + " of " + y.name)
	}
	if y.platform == "" {
		return live, nil
	}
	platform := canonicalPlatform(y.platform)
	holds := false
	for _, f := range live {
		holds = holds || canonicalPlatform(builtFor(f)) == platform
	}
	switch {
	case !holds:
		return nil, notFound("file of " + y.name + " " + version + " for the platform " + y.platform)
	case len(live) > 1:
		return nil, errs.E(errs.Unprocessable, errs.CodeRubyGemsYankPlatform,
			"Quader yanks a version with all its platforms; run gem yank without --platform, or delete the one file.")
	}
	return live, nil
}

// canonicalPlatform is a platform as RubyGems renames it, Ruby for a pure gem.
func canonicalPlatform(p string) string {
	if p == gemver.Ruby {
		return p
	}
	return gemver.NewPlatform(p).String()
}

// builtFor is the platform a file was built for: the last part of its file name and, for a content address, its line's key platform. A
// copy from a remote's cache puts such a file into a local repository.
func builtFor(f rows.File) string {
	if !names.Address(f.Platform) {
		return f.Platform
	}
	l, _ := index.ParseInfoLine(f.Line)
	return platformName(f.Platform, l.BuiltFor)
}

// versionYank is the yank a new file of a version takes: the yank of the version's live files, so that a version stays yanked as a
// whole (R-GEMS-012).
func versionYank(files []rows.File, version string) (yanked bool, reason string) {
	for _, f := range files {
		if f.Version == version && f.State == rows.StateLive {
			return f.Yanked, f.YankReason
		}
	}
	return false, ""
}
