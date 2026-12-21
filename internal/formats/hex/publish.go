package hex

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/formats/hex/tarball"
)

// upload travels from the publish through the item store to OnCommit as the payload of the commit.
type upload struct {
	release rows.Release
	// repoKey names the repository in the audit event, "<project>/<key>".
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// outcome is what a publish did: stored the release, or found the same tarball stored (Q-HEX-12).
type outcome struct {
	name, version string
	repeat        bool
}

// handlePublish is POST api/packages/<name>/releases with the tarball as the body, as `mix hex.publish` and rebar3_hex send it
// (R-HEX-010, Q-HEX-11): 201 with {"version", "html_url", "url"} for a stored release and for the same tarball again alike (Q-HEX-12).
// The query (replace, owner) changes nothing: a published version is never replaced, and Quader's members decide who publishes.
func (f *Format) handlePublish(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	o, err := f.publish(ctx, rq, parsePath(rq.Path.Path).name, formats.Digests{})
	if err != nil {
		return err
	}
	links := rq.Host.Links(rq)
	m := etf.Map{
		{Key: "version", Value: o.version},
		{Key: "url", Value: links.Path("api/packages/" + o.name + "/releases/" + o.version)},
	}
	if page := links.Page("projects/" + url.PathEscape(rq.Repo.Name.Project) + "/packages/" + string(ID) + "/" +
		url.PathEscape(o.name) + "@" + url.PathEscape(o.version)); page != "" {
		m = append(m, etf.Pair{Key: "html_url", Value: page})
	}
	body, err := etf.Encode(m)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", etf.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusCreated)
	_, err = w.Write(body)
	return err
}

// publish checks and stores a tarball (R-HEX-010, R-HEX-011): deploy on the path's release before the body is read for a deploy, whose
// path names the version; the body spooled within R-HEX-005's bound and read as R-HEX-005 says; the tarball held to the
// path's name (and version) and its name to hex.pm's rule for a name new to the repository (Q-HEX-52); deploy on the release's tarball;
// the version once (Q-HEX-12); the ownership and the shadowing check of a name's first release; and the commit. name is the path's
// package; version the path's version, "" for a publish. What makes the commit safe runs again in OnCommit.
func (f *Format) publish(ctx context.Context, rq *formats.Request, name string, declared formats.Digests, version ...string) (outcome, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return outcome{}, err
	}
	pathVersion := ""
	if len(version) > 0 {
		pathVersion = version[0]
	}
	if err := hexver.ValidLegacyName(name); err != nil {
		return outcome{}, refused(errs.CodeHexInvalidPackage, fieldName, short(name)+" is no name of a Hex package: "+err.Error()+".", err)
	}
	// A deploy names its release before the body is read; a publish's release is the tarball's, so deploy on it is decided after the
	// read, below the coarse check of deploy on the repository.
	if pathVersion != "" {
		first := formats.Target{Package: name, Version: pathVersion, Path: TarballPath(name, pathVersion), Actions: []formats.Action{formats.ActionDeploy}}
		if err := rq.Host.Authorize(ctx, rq, first); err != nil {
			return outcome{}, err
		}
	}
	lim := tarball.DefaultLimits()
	if rq.ContentLength > lim.Bytes {
		return outcome{}, tooLarge(lim.Bytes, rq.ContentLength)
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, &bounded{r: rq.Body, max: lim.Bytes},
		formats.IngestOptions{Expect: declared, MediaType: MediaTarball, Length: rq.ContentLength})
	if err != nil {
		return outcome{}, ioError(err)
	}
	tb, err := readSpool(ctx, sp, lim)
	if err != nil {
		return outcome{}, invalidPackage(err)
	}
	v := tb.Metadata.Version
	if pathVersion != "" {
		v = pathVersion
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, name)
	if err != nil {
		return outcome{}, err
	}
	if err := checkRelease(tb, name, v, len(live) == 0); err != nil {
		return outcome{}, err
	}
	target := formats.Target{Package: name, Version: v, Path: TarballPath(name, v), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return outcome{}, err
	}
	o := outcome{name: name, version: v}
	if o.repeat, err = admit(ctx, st, nil, repo.ID, name, v, tb.OuterChecksum); err != nil || o.repeat {
		return o, err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return outcome{}, err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, name, len(live))
	if err != nil {
		return outcome{}, err
	}
	rel, err := releaseRow(tb)
	if err != nil {
		return outcome{}, err
	}
	up := &upload{release: rel, repoKey: rq.Repo.Name.String(), shadowing: shadow, shadowSkipped: skipped}
	c := formats.Commit{
		Path: formats.Path{Path: target.Path}, MediaType: MediaTarball, CreateOnly: true, Payload: up,
		Inspection: &formats.Inspection{Package: name, Version: v},
	}
	done, err := rq.Host.Ingest().Commit(ctx, rq, sp, c)
	if err != nil {
		// A version another publish stored meanwhile is the rule of Q-HEX-12, not the refusal the item store gives a path that holds
		// other content; the same tarball is a repeat.
		repeat, terr := admit(ctx, st, nil, repo.ID, name, v, tb.OuterChecksum)
		switch {
		case terr != nil:
			return outcome{}, terr
		case repeat:
			o.repeat = true
			return o, nil
		}
		return outcome{}, err
	}
	o.repeat = done.Identical
	return o, nil
}

// readSpool reads the spooled tarball as R-HEX-005 says.
func readSpool(ctx context.Context, sp formats.Spooled, lim tarball.Limits) (*tarball.Tarball, error) {
	r, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return tarball.Read(ctx, r, lim)
}

// releaseRow is the data port's row of a read tarball, without the repository and the item the commit gives it.
func releaseRow(tb *tarball.Tarball) (rows.Release, error) {
	md := tb.Metadata
	v, err := hexver.Parse(md.Version)
	if err != nil {
		return rows.Release{}, err
	}
	r := rows.Release{
		Name: md.Name, Version: md.Version, Precedence: hexver.Precedence(v), InnerChecksum: tb.InnerChecksum,
		OuterChecksum: tb.OuterChecksum,
		Meta: rows.Meta{
			App: md.App, Description: md.Description, Licenses: md.Licenses, BuildTools: md.BuildTools, Elixir: md.Elixir,
		},
	}
	for _, l := range md.Links {
		r.Meta.Links = append(r.Meta.Links, rows.Link{Name: l.Name, URL: l.URL})
	}
	for _, q := range md.Requirements {
		// A dependency's repository is not written (Q-HEX-7): every dependency resolves through the one repository the client asks.
		r.Requirements = append(r.Requirements, rows.Requirement{Name: q.Name, Requirement: q.Requirement, Optional: q.Optional, App: q.App})
	}
	if tb.Readme != nil {
		r.Readme = rows.Readme{Name: tb.Readme.Name, Text: tb.Readme.Text, Cut: tb.Readme.Truncated}
	}
	return r, nil
}

// admit applies Q-HEX-12 to a release: a version the repository holds no tarball of passes; the same tarball live again is a repeat;
// other bytes and a tarball in the trash are 422 hex_version_exists.
func admit(ctx context.Context, st Store, tx formats.Tx, repoID int64, name, version string, outer [32]byte) (repeat bool, err error) {
	held, found, err := st.Release(ctx, tx, repoID, name, version)
	switch {
	case err != nil || !found || !held.Stored:
		return false, err
	case held.Trashed:
		return false, versionTrashed(name, version)
	case held.OuterChecksum == outer:
		return true, nil
	}
	return false, versionExists(name, version)
}

// bounded is a request's body held to the tarball's bound (R-HEX-005): the byte past it ends the read with the 413 of the bound, so
// that the spool never holds more than a tarball may be.
type bounded struct {
	r   io.Reader
	n   int64
	max int64
}

func (b *bounded) Read(p []byte) (int, error) {
	if int64(len(p)) > b.max-b.n+1 {
		p = p[:b.max-b.n+1]
	}
	n, err := b.r.Read(p)
	b.n += int64(n)
	if b.n > b.max {
		return 0, tooLarge(b.max, b.n)
	}
	return n, err
}

// tooLarge is the 413 of a tarball past its bound (R-HEX-005), marked with the bound as the reader marks it.
func tooLarge(limit, n int64) error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, "The tarball is larger than "+strconv.FormatInt(limit, 10)+" bytes.",
		errs.WithBound(errs.BoundHexTarballBytes, limit, n))
}

// shadowing is what the shadowing check found of a name's first release, for the audit event of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// shadowCheck is the shadowing check of a name's first release (R-REPO-048). It runs with no transaction open. skipped says that the
// repository held a live version, so nothing was asked: the commit must not find the publish to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, name string, live int) (found shadowing, skipped bool, err error) {
	if live > 0 {
		return shadowing{}, true, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, name)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether a remote repository serves "+name+" could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}

// retryLater is the 503 of a publish whose name lost its last version while it ran: the shadowing check was not asked.
func retryLater(name string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		name+" lost its last version while this publish ran; try again.", errs.WithRetryAfter(time.Second))
}
