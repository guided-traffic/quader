package sigstore

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"

	"github.com/guided-traffic/quader/internal/signatures"
)

// The publisher statement (signatures.md R-SIG-080, Q-SIG-450): what a format keeps, apart from the signature, about who publishes the
// subject. The integrity check holds the leaf certificate to it as its last step, after the log entries: a difference is invalid
// (publisher_mismatch), a kind not in the table below unsupported (publisher_unknown). The PyPI kinds are pypi-attestations' publisher
// policies (its _impl.py, read on 2026-12-12), so a provenance pypi.org accepted passes here too:
//
//	GitHub    issuer https://token.actions.githubusercontent.com (or claims.issuer); Source Repository URI https://<host>/<repository>;
//	          a Build Trigger other than pull_request_target and issue_comment; Build Config URI
//	          https://<host>/<repository>/.github/workflows/<workflow>@<the certificate's Source Repository Digest or Ref>
//	GitLab    issuer https://gitlab.com (or claims.issuer); Source Repository URI https://<host>/<repository>; Build Config URI
//	          https://<host>/<repository>//<workflow_filepath>@<the certificate's Source Repository Digest or Ref>
//	Google    issuer https://accounts.google.com; an e-mail alternative name equal to email
//	CircleCI  issuer https://oidc.circleci.com; Build Signer URI
//	          https://circleci.com/api/v2/projects/<project_id>/pipeline-definitions/<pipeline_definition_id>; vcs_origin, when set,
//	          equal to the Source Repository URI and vcs_ref, when set, to the Source Repository Ref
//	npm       any issuer; Source Repository URI equal to repository, case-sensitive (R-SIG-084)
//
// <host> is github.com or gitlab.com for the default issuer; for claims.issuer it is the issuer's host, without GitHub's "token.actions."
// (GitHub Enterprise Cloud's token.actions.<name>.ghe.com names <name>.ghe.com) [I]. environment and sub are not compared: no certificate
// carries them.

// The default issuers of the kinds; an upload's statement names claims.issuer only for another (internal/signatures/upload).
const (
	IssuerGitHub   = "https://token.actions.githubusercontent.com"
	IssuerGitLab   = "https://gitlab.com"
	issuerGoogle   = "https://accounts.google.com"
	issuerCircleCI = "https://oidc.circleci.com"
)

// publisher is a statement as the check reads it; the members of every kind side by side.
type publisher struct {
	Kind                 string          `json:"kind"`
	Repository           string          `json:"repository"`
	Workflow             string          `json:"workflow"`
	WorkflowFilepath     string          `json:"workflow_filepath"`
	Email                string          `json:"email"`
	ProjectID            string          `json:"project_id"`
	PipelineDefinitionID string          `json:"pipeline_definition_id"`
	VCSOrigin            *string         `json:"vcs_origin"`
	VCSRef               *string         `json:"vcs_ref"`
	Claims               json.RawMessage `json:"claims"`
}

// issuer is claims.issuer when the statement names one as text, else def.
func (p publisher) issuer(def string) string {
	var c struct {
		Issuer string `json:"issuer"`
	}
	if len(p.Claims) > 0 && json.Unmarshal(p.Claims, &c) == nil && c.Issuer != "" {
		return c.Issuer
	}
	return def
}

// words is the statement in a person's words for a detail.
func (p publisher) words() string {
	switch p.Kind {
	case "GitHub":
		return "GitHub · " + p.Repository + " · workflow " + p.Workflow
	case "GitLab":
		return "GitLab · " + p.Repository + " · " + p.WorkflowFilepath
	case "Google":
		return "Google · " + p.Email
	case "CircleCI":
		return "CircleCI · project " + p.ProjectID
	case "npm":
		return "npm · " + p.Repository
	}
	return p.Kind
}

// checkPublisher holds o's leaf certificate to the statement raw; no statement checks nothing.
func checkPublisher(o *object, raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	var p publisher
	if err := json.Unmarshal(raw, &p); err != nil {
		return unsupported(signatures.ReasonPublisherUnknown, "the publisher statement does not parse")
	}
	match, known := matcherOf(p)
	if !known {
		return unsupported(signatures.ReasonPublisherUnknown, "the publisher of the kind %q is not one Quader compares", p.Kind)
	}
	leaf := o.leaf()
	if leaf == nil {
		return invalid(signatures.ReasonPublisherMismatch, "signed with a key, not by the publisher this package names (%s)", p.words())
	}
	ext, err := certificate.ParseExtensions(leaf.Extensions)
	if err != nil {
		return invalid(signatures.ReasonPublisherMismatch, "the certificate's Fulcio extensions do not parse")
	}
	if why := match(ext, leaf.EmailAddresses); why != "" {
		return invalid(signatures.ReasonPublisherMismatch, "%s, not by the publisher this package names (%s)", why, p.words())
	}
	return nil
}

// matcher compares a certificate's extensions and e-mail names with a statement: "" for a match, else what the certificate names.
type matcher func(ext certificate.Extensions, emails []string) string

// matcherOf is the comparison of a statement's kind; known is false for a kind not in the table.
func matcherOf(p publisher) (m matcher, known bool) {
	switch p.Kind {
	case "GitHub":
		return p.github, true
	case "GitLab":
		return p.gitlab, true
	case "Google":
		return p.google, true
	case "CircleCI":
		return p.circleci, true
	case "npm":
		return p.npm, true
	}
	return nil, false
}

func (p publisher) github(ext certificate.Extensions, _ []string) string {
	iss := p.issuer(IssuerGitHub)
	host := "github.com"
	// GitHub Enterprise Cloud's issuer of an enterprise is the default's with the enterprise's slug as its path
	// (token.actions.githubusercontent.com/<slug>), and its repositories are github.com's.
	if iss != IssuerGitHub && !strings.HasPrefix(iss, IssuerGitHub+"/") {
		host = hostOf(iss)
	}
	repo := "https://" + host + "/" + p.Repository
	switch {
	case ext.Issuer != iss:
		return issuedBy(ext.Issuer)
	case ext.SourceRepositoryURI != repo:
		return "signed in the repository " + quoted(ext.SourceRepositoryURI)
	case ext.BuildTrigger == "", ext.BuildTrigger == "pull_request_target", ext.BuildTrigger == "issue_comment":
		return "signed by a workflow run on the trigger " + quoted(ext.BuildTrigger)
	}
	if !configAt(ext, repo+"/.github/workflows/"+p.Workflow+"@") {
		return "signed by the workflow " + quoted(ext.BuildConfigURI)
	}
	return ""
}

func (p publisher) gitlab(ext certificate.Extensions, _ []string) string {
	iss := p.issuer(IssuerGitLab)
	repo := "https://" + hostOf(iss) + "/" + p.Repository
	switch {
	case ext.Issuer != iss:
		return issuedBy(ext.Issuer)
	case ext.SourceRepositoryURI != repo:
		return "signed in the repository " + quoted(ext.SourceRepositoryURI)
	case !configAt(ext, repo+"//"+p.WorkflowFilepath+"@"):
		return "signed by the pipeline " + quoted(ext.BuildConfigURI)
	}
	return ""
}

func (p publisher) google(ext certificate.Extensions, emails []string) string {
	switch {
	case ext.Issuer != issuerGoogle:
		return issuedBy(ext.Issuer)
	case p.Email == "" || !slices.Contains(emails, p.Email):
		return "signed by " + quoted(strings.Join(emails, ", "))
	}
	return ""
}

func (p publisher) circleci(ext certificate.Extensions, _ []string) string {
	signer := "https://circleci.com/api/v2/projects/" + p.ProjectID + "/pipeline-definitions/" + p.PipelineDefinitionID
	switch {
	case ext.Issuer != issuerCircleCI:
		return issuedBy(ext.Issuer)
	case p.ProjectID == "" || p.PipelineDefinitionID == "" || ext.BuildSignerURI != signer:
		return "signed by the pipeline " + quoted(ext.BuildSignerURI)
	case p.VCSOrigin != nil && ext.SourceRepositoryURI != *p.VCSOrigin:
		return "signed in the repository " + quoted(ext.SourceRepositoryURI)
	case p.VCSRef != nil && ext.SourceRepositoryRef != *p.VCSRef:
		return "signed on the ref " + quoted(ext.SourceRepositoryRef)
	}
	return ""
}

func (p publisher) npm(ext certificate.Extensions, _ []string) string {
	if p.Repository == "" || ext.SourceRepositoryURI != p.Repository {
		return "signed in the repository " + quoted(ext.SourceRepositoryURI)
	}
	return ""
}

// configAt reports whether the certificate's Build Config URI is prefix followed by its own Source Repository Digest or Ref: the ref the
// statement cannot name, taken from the certificate (pypi-attestations' expected URIs).
func configAt(ext certificate.Extensions, prefix string) bool {
	for _, suffix := range []string{ext.SourceRepositoryDigest, ext.SourceRepositoryRef} {
		if suffix != "" && ext.BuildConfigURI == prefix+suffix {
			return true
		}
	}
	return false
}

// hostOf is the forge's host of an OIDC issuer: its URL's host without GitHub's "token.actions." prefix.
func hostOf(issuer string) string {
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" {
		return issuer
	}
	return strings.TrimPrefix(u.Host, "token.actions.")
}

func issuedBy(issuer string) string { return "signed with a token of " + quoted(issuer) }

func quoted(s string) string {
	if s == "" {
		return "(none)"
	}
	return fmt.Sprintf("%q", s)
}
