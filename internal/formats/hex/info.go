package hex

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// What Mix asks of a package and of its caller outside the registry (R-HEX-015): `mix hex.info` reads the package or one release of it,
// `mix hex.publish` the package before a publish (a 404 is a new package) and the caller. Each answer is the caller's own view, a term,
// and no cache keeps it.

// timeLayout is a time as hex.pm writes it: ISO 8601 with microseconds.
const timeLayout = "2006-01-02T15:04:05.000000Z"

// handlePackageInfo is GET api/packages/<name> and api/repos/hexpm/packages/<name> (R-HEX-015): the releases the caller may read, newest
// first as hex.pm lists them, the metadata and the configuration snippets of the newest one that is no pre-release (the newest where
// there is no other), and the retirements.
func (f *Format) handlePackageInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := parsePath(rq.Path.Path).name
	ds, err := f.details(ctx, rq, name)
	if err != nil {
		return err
	}
	links := rq.Host.Links(rq)
	newest := newestOf(ds)
	releases, retirements := make(etf.List, 0, len(ds)), etf.Map{}
	for i := len(ds) - 1; i >= 0; i-- {
		d := ds[i]
		releases = append(releases, etf.Map{
			{Key: "version", Value: d.Version},
			{Key: "url", Value: releaseURL(links, name, d.Version)},
			{Key: "inserted_at", Value: timeOrNil(d.PublishedAt)},
			{Key: "has_docs", Value: d.HasDocs},
		})
		if d.Retired != nil {
			retirements = append(retirements, etf.Pair{Key: d.Version, Value: retirementTerm(d.Retired)})
		}
	}
	return writeTerm(w, http.StatusOK, etf.Map{
		{Key: "name", Value: name},
		{Key: "repository", Value: repoName},
		{Key: "url", Value: links.Path("api/packages/" + name)},
		{Key: "html_url", Value: orNil(releasePage(links, rq.Repo.Name.Project, name, ""))},
		{Key: "meta", Value: etf.Map{
			{Key: "description", Value: orNil(newest.Meta.Description)},
			{Key: "licenses", Value: texts(newest.Meta.Licenses)},
			{Key: "links", Value: linksTerm(newest.Meta.Links)},
		}},
		{Key: "releases", Value: releases},
		{Key: "retirements", Value: retirements},
		{Key: "configs", Value: configs(name, newest)},
		{Key: "downloads", Value: etf.Map{}},
	})
}

// handleReleaseInfo is GET api/packages/<name>/releases/<version> (R-HEX-015, Q-HEX-64): the release `mix hex.info <name> <version>`
// prints, at the address a publish and the package's information name. retirement is always there, nil for a release that is not retired:
// Mix reads a map without it as retired.
func (f *Format) handleReleaseInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l := parsePath(rq.Path.Path)
	ds, err := f.details(ctx, rq, l.name)
	if err != nil {
		return err
	}
	links := rq.Host.Links(rq)
	for _, d := range ds {
		if d.Version != l.version {
			continue
		}
		requirements, named := make(etf.Map, 0, len(d.Requirements)), make(map[string]bool, len(d.Requirements))
		for _, r := range d.Requirements {
			if named[r.Name] {
				continue // an upstream's release that names a dependency twice: a map holds it once, the first
			}
			named[r.Name] = true
			app := r.App
			if app == "" {
				app = r.Name
			}
			requirements = append(requirements, etf.Pair{Key: r.Name, Value: etf.Map{
				{Key: "app", Value: app}, {Key: "requirement", Value: r.Requirement}, {Key: "optional", Value: r.Optional},
			}})
		}
		return writeTerm(w, http.StatusOK, etf.Map{
			{Key: "version", Value: d.Version},
			{Key: "checksum", Value: hex.EncodeToString(d.OuterChecksum[:])},
			{Key: "inserted_at", Value: timeOrNil(d.PublishedAt)},
			{Key: "updated_at", Value: d.ChangedAt.UTC().Format(timeLayout)},
			{Key: "has_docs", Value: d.HasDocs},
			{Key: "retirement", Value: retirementTerm(d.Retired)},
			{Key: "url", Value: releaseURL(links, l.name, d.Version)},
			{Key: "html_url", Value: orNil(releasePage(links, rq.Repo.Name.Project, l.name, d.Version))},
			{Key: "requirements", Value: requirements},
			{Key: "configs", Value: configs(l.name, d)},
			{Key: "meta", Value: etf.Map{
				{Key: "app", Value: orNil(d.Meta.App)},
				{Key: "build_tools", Value: texts(d.Meta.BuildTools)},
				{Key: "elixir", Value: orNil(d.Meta.Elixir)},
			}},
		})
	}
	return notServed("release " + short(l.name) + " " + short(l.version) + " the caller may read")
}

// details are the releases of a package the caller may read, oldest first; 404 for a package without one.
func (f *Format) details(ctx context.Context, rq *formats.Request, name string) ([]rows.Detail, error) {
	target := formats.Target{Package: name, Path: PackagePath(name), Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	if rq.RepoRef().Class == formats.Virtual {
		return f.virtualDetails(ctx, rq, st, name)
	}
	ds, err := st.PackageDetails(ctx, rq.RepoRef().ID, name)
	if err != nil {
		return nil, err
	}
	return visible(ctx, rq, name, ds, func(d rows.Detail) string { return d.Version })
}

// newestOf is the release a package's information describes: the newest that is no pre-release, else the newest. ds is in Elixir's order
// and never empty.
func newestOf(ds []rows.Detail) rows.Detail {
	for i := len(ds) - 1; i >= 0; i-- {
		if v, err := hexver.Parse(ds[i].Version); err == nil && !v.IsPreRelease() {
			return ds[i]
		}
	}
	return ds[len(ds)-1]
}

// configs are the lines a project's configuration takes for a release: mix.exs's and rebar.config's, naming the package beside its OTP
// application where the two differ. An app that is no application's name is not written (R-HEX-003); one that is no plain atom stands in
// quotes.
func configs(name string, d rows.Detail) etf.Map {
	app := d.Meta.App
	mix, rebar := "{:"+name+`, "~> `+d.Version+`"}`, "{"+name+`, "`+d.Version+`"}`
	if app != name && hexver.ValidApp(app) == nil {
		mixApp, rebarApp := app, app
		if !hexver.PlainApp(app) {
			mixApp, rebarApp = `"`+app+`"`, "'"+app+"'"
		}
		mix, rebar = "{:"+mixApp+`, "~> `+d.Version+`", hex: :`+name+"}", "{"+rebarApp+`, "`+d.Version+`", {pkg, `+name+"}}"
	}
	return etf.Map{{Key: "mix.exs", Value: mix}, {Key: "rebar.config", Value: rebar}}
}

// retirementTerm is a retirement as the API writes it, nil for none.
func retirementTerm(r *rows.Retirement) etf.Term {
	if r == nil {
		return nil
	}
	return etf.Map{{Key: "reason", Value: reasonWord(r.Reason)}, {Key: "message", Value: orNil(clientMessage(r.Message))}}
}

// linksTerm are a package's links as a map; a name twice keeps its first address.
func linksTerm(ls []rows.Link) etf.Map {
	out := make(etf.Map, 0, len(ls))
	for _, l := range ls {
		if _, ok := out.Get(l.Name); !ok {
			out = append(out, etf.Pair{Key: l.Name, Value: l.URL})
		}
	}
	return out
}

func texts(ss []string) etf.List {
	out := make(etf.List, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// timeOrNil is a publication time as hex.pm writes it, nil where the upstream named none (Q-HEX-111): the row keeps Unix time 0 for it, and
// Mix prints nil as no date where it would print 1970 of the time.
func timeOrNil(t time.Time) etf.Term {
	if t.Unix() == 0 {
		return nil
	}
	return t.UTC().Format(timeLayout)
}

// orNil is a text, nil for the empty one, which Mix prints as missing.
func orNil(s string) etf.Term {
	if s == "" {
		return nil
	}
	return s
}

// releaseURL is the API's address of a release.
func releaseURL(links formats.LinkBuilder, name, version string) string {
	return links.Path("api/packages/" + name + "/releases/" + version)
}

// releasePage is the address of a release's page in the web interface, the package's for an empty version, "" where there is none.
func releasePage(links formats.LinkBuilder, project, name, version string) string {
	p := "projects/" + url.PathEscape(project) + "/packages/" + string(ID) + "/" + url.PathEscape(name)
	if version != "" {
		p += "@" + url.PathEscape(version)
	}
	return links.Page(p)
}

// handleUsersMe is GET api/users/me (R-HEX-015): the caller's name as the platform writes it, their e-mail address where Quader knows
// one, and no organization, so that Mix does not ask whom to publish for. An anonymous caller is challenged.
func (f *Format) handleUsersMe(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Subject.Anonymous || rq.Subject.Name == "" {
		return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "Sign in with a Quader token in HEX_API_KEY.")
	}
	if _, err := readAccess(ctx, rq); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	email, err := st.CallerEmail(ctx, rq.Subject.ID)
	if err != nil {
		return err
	}
	return writeTerm(w, http.StatusOK, etf.Map{
		{Key: "username", Value: principalName(rq)}, {Key: "email", Value: orNil(email)}, {Key: "organizations", Value: etf.List{}},
	})
}

// principalName is the caller's name as R-AUTH-033 writes it: a service account's and a CI identity's with its kind.
func principalName(rq *formats.Request) string {
	switch string(rq.Subject.Kind) {
	case "service_account":
		return "sa:" + rq.Subject.Name
	case "ci":
		return "ci:" + rq.Subject.Name
	}
	return rq.Subject.Name
}

// writeTerm answers a request below <repo>/api/ with a term (R-HEX-008). The answer is the caller's own, so no cache keeps it.
func writeTerm(w http.ResponseWriter, status int, m etf.Map) error {
	body, err := etf.Encode(m)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", etf.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}
