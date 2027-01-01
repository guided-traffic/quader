package repository

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
)

// The upstream test of a remote repository (R-REPO-024): the stages of a connection test (api-and-ui.md R-UI-288) through the
// client, the egress rules, the proxy and the credentials that real fetches use, then the probe of the format's resource, the
// credential and what the format reads in the answer. The probing itself is in
// internal/proxy/upstream, which imports this package; the service reaches it
// through [UpstreamProber], bound by the composition root.

// UpstreamTestRun runs an upstream test whose request is validated: the stages of R-UI-288, each handed to progress as it is
// decided. A failed stage is the result, not an error.
type UpstreamTestRun func(ctx context.Context, progress outbound.Progress) outbound.TestResult

// UnsavedProbe is a `remote` section that has not been saved, validated and
// resolved against the format's defaults. Password is the inline secret of the
// request, used once and never stored; a reference in Settings is resolved on
// this replica like a saved one. Path is the file the probe asks in place of the
// format's probe resource ([ProbePath]), "" for none.
type UnsavedProbe struct {
	Format   string
	Settings RemoteSettings
	Password *observability.Secret
	// Headers are the values of the sensitive headers given inline, by Header.Field; a reference in the settings is resolved like a
	// saved one.
	Headers HeaderValues
	Path    string
	// FormatSettings is the format's member of the section's document, which a stage of the format's own reads (Q-API-601).
	FormatSettings json.RawMessage
}

// settingsPointers points the errors of the format's member of an unsaved test's document at the request's member settings.
func settingsPointers(fields []errs.FieldError, format string) []errs.FieldError {
	prefix := "/" + format
	for i, f := range fields {
		if f.Pointer == prefix || strings.HasPrefix(f.Pointer, prefix+"/") {
			fields[i].Pointer = "/settings" + strings.TrimPrefix(f.Pointer, prefix)
		}
	}
	return fields
}

// MaxProbePathBytes bounds the file an upstream test asks in place of the format's probe resource (Q-REPO-546).
const MaxProbePathBytes = 1024

// UpstreamProber runs the test. The implementation reports every failure in the result, each stage to progress as it is decided.
type UpstreamProber interface {
	// TestSaved tests the saved configuration of r; the secrets are those of its
	// repository_secrets rows. path is the file the probe asks in place of the
	// format's probe resource ([ProbePath]), "" for none.
	TestSaved(ctx context.Context, r Repository, s RemoteSettings, path string, progress outbound.Progress) outbound.TestResult
	// TestUnsaved tests a section that is not saved.
	TestUnsaved(ctx context.Context, p UnsavedProbe, progress outbound.Progress) outbound.TestResult
}

func (s *Service) prober() (UpstreamProber, error) {
	p := s.remoteDeps().Prober
	if p == nil {
		return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "The upstream test is not available on this replica.", errs.WithRetryAfter(time.Second))
	}
	return p, nil
}

// badProbePath is the 422 of the saved test's path: the code its entry answers with, validation_failed for one that names none.
func badProbePath(bad errs.FieldError) error {
	if code := bad.Answers(); code != "" {
		return errs.E(errs.Unprocessable, code, bad.Detail+".", errs.WithFields(bad))
	}
	return errs.RefusedField(bad)
}

// ProbePath checks the file an upstream test asks in place of the format's probe resource (R-REPO-024,
// Q-REPO-546): a format without package names takes one, since its URL is a folder that many file
// servers refuse to list, and so does a format that asks a file at a place below the URL, which takes that file
// and nothing else (catalog.Facts.ProbeBelow, RPM's Q-RPM-27630, Debian's Q-DEB-76160); every other format answers
// 422 validation_failed at /path. It is a canonical path of a file below the URL, at most MaxProbePathBytes (422
// invalid_path). "" is no path.
func ProbePath(cat *catalog.Registry, format, path string) (string, *errs.FieldError) {
	if path == "" {
		return "", nil
	}
	e, ok := catalog.Or(cat).Lookup(format)
	if !ok || e.PackageNames && e.ProbeBelow == "" {
		f := errs.InvalidValue("/path", errs.ReasonNotForKind,
			"the upstream test of this format asks its probe resource and takes no other file below the URL")
		return "", &f
	}
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	c, err := CleanPath(strings.Join(segs, "/"))
	if err != nil || c.Folder || c.Path != path || len(path) > MaxProbePathBytes {
		f := errs.InvalidValue("/path", errs.ReasonPath,
			"path is the canonical path of a file below the URL: segments separated by single slashes, no leading or trailing slash, at most 1024 bytes").Answering(errs.CodeInvalidPath)
		return "", &f
	}
	if e.ProbeBelow != "" && path != e.ProbePath && !e.BelowPath(path) {
		f := errs.InvalidValue("/path", errs.ReasonPath,
			"path is "+e.ProbeBelow+" below the URL, which is all the upstream test of this format asks").Answering(errs.CodeInvalidPath)
		return "", &f
	}
	return path, nil
}

// UpstreamTest implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream-test: it
// checks the request and returns the test of the saved configuration of a remote repository. The state is read from PostgreSQL, so
// a configuration saved through another replica is tested at once. path is the file to ask in place of the
// format's probe resource ([ProbePath]), "" for none.
func (s *Service) UpstreamTest(ctx context.Context, name qname.Repo, path string) (UpstreamTestRun, error) {
	p, err := s.prober()
	if err != nil {
		return nil, err
	}
	st, err := s.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	switch {
	case st.Repository.Lifecycle == Deleting:
		return nil, errs.E(errs.Conflict, errs.CodeConflict, "the repository is being deleted")
	case st.Repository.Class != Remote:
		return nil, errs.E(errs.Unprocessable, errs.CodeNotApplicable, "The upstream test applies to remote repositories; this one is "+string(st.Repository.Class)+".")
	}
	rs, ok := st.Repository.Remote()
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithOp("repository.UpstreamTest"))
	}
	path, bad := ProbePath(s.cat, st.Repository.Format, path)
	if bad != nil {
		return nil, badProbePath(*bad)
	}
	return func(ctx context.Context, progress outbound.Progress) outbound.TestResult {
		return p.TestSaved(ctx, st.Repository, rs, path, progress)
	}, nil
}

// UnsavedTestRequest is the body of POST /api/v1/upstream-tests.
type UnsavedTestRequest struct {
	Format string          `json:"format"`
	Remote json.RawMessage `json:"remote"`
	// Path is the file the probe asks in place of the format's probe resource (ProbePath).
	Path string `json:"path,omitempty"`
	// Settings is the format's member of the repository document the section is for, which a stage of the format's own reads (apk's
	// upstream keys, Q-API-601). It is validated like that member at a create, its errors pointing below /settings.
	Settings json.RawMessage `json:"settings,omitempty"`
}

// UpstreamTestUnsaved implements POST /api/v1/upstream-tests: the section is
// validated like the one of a create, with the same defaults of the format, and
// the test of it returned. A secret value in it is used for the probe and not stored; the
// marker {"set": true} of a stored value has nothing to refer to here. A restricted caller
// (Caller.Restricted) is held to the rules of a create that say where a request goes, not to those of what a mirror keeps (delegated.go).
func (s *Service) UpstreamTestUnsaved(ctx context.Context, c Caller, body []byte) (UpstreamTestRun, error) {
	p, err := s.prober()
	if err != nil {
		return nil, err
	}
	var req UnsavedTestRequest
	if err := decodeStrict(body, &req); err != nil {
		return nil, err
	}
	d := Document{Key: "upstream-test", Class: Remote, Format: req.Format, Settings: Settings{Remote: emptyToNil(req.Remote), probeOnly: true}}
	member, hasMember := formatMemberOf(req.Format)
	if hasMember {
		member.write(&d.Settings, emptyToNil(req.Settings))
	}
	d.normalize()
	if err := checkRemoteShape(d.Remote); err != nil {
		return nil, err
	}
	_, v := validate(s.cat, &d, false)
	if !hasMember && len(emptyToNil(req.Settings)) > 0 {
		v.add("/settings", errs.ReasonNotForKind, "the format has no settings member")
	}
	remoteWriteRules(v, c, nil, &d)
	v.fields = settingsPointers(v.fields, req.Format)
	probe := UnsavedProbe{Format: d.Format}
	if path, bad := ProbePath(s.cat, d.Format, req.Path); bad != nil {
		v.add(bad.Pointer, bad.Reason, bad.Detail) // among the other fields: validation_failed, not the saved test's own code
	} else {
		probe.Path = path
	}
	// The certificate the section names exists and is presented to the upstream's host (R-REPO-034, Q-REPO-593), as at a save.
	if rs, err := parseStoredRemote(d.Remote); err == nil && rs.ClientCertificate != nil {
		if err := s.run.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			return checkClientCertificate(ctx, qs, v, &d)
		}); err != nil {
			return nil, err
		}
	}
	for _, ps := range d.pending {
		switch {
		case ps.op == secretSeal && ps.field == fieldRemotePassword:
			val := ps.value
			probe.Password = &val
		case ps.op == secretSeal && IsSourceSecret(ps.field):
			// The access to a module's sources is no request of the upstream's: the test sends none of it.
		case ps.op == secretSeal:
			if probe.Headers == nil {
				probe.Headers = HeaderValues{}
			}
			probe.Headers[ps.field] = ps.value
		case ps.op == secretKeep:
			v.add(ps.at(), errs.ReasonNoStoredValue, `{"set": true} refers to a stored value, and an unsaved section has none`)
		}
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	rs, err := parseStoredRemote(d.Remote)
	if err != nil {
		return nil, err
	}
	probe.Settings = *rs
	if hasMember {
		// A preset's URL has the preset's member by now (applyPresetSettings).
		probe.FormatSettings = member.read(&d.Settings)
	}
	return func(ctx context.Context, progress outbound.Progress) outbound.TestResult {
		return p.TestUnsaved(ctx, probe, progress)
	}, nil
}
