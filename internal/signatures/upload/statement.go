package upload

import (
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore"
	"github.com/guided-traffic/quader/internal/signatures/store"
)

// The publisher of an upload (signatures.md R-SIG-082, Q-SIG-451): Quader writes the statement from the CI job whose token made the
// upload, so an attestation is held to the job that uploaded it, as pypi.org holds it to the Trusted Publisher that uploaded it. Only the
// kinds whose certificates the statement's table compares (R-SIG-080) name one:
//
//	github  {"kind": "GitHub", "repository": <repository>, "workflow": <the file name in workflow_ref>, "environment": <or "">, "claims": {}}
//	gitlab  {"kind": "GitLab", "repository": <project path>, "workflow_filepath": <the path in ci_config_ref_uri>, "environment": <or "">,
//	        "claims": {}}
//
// claims holds "issuer" when the job's issuer is not the kind's default. A job of the kind bitbucket or generic, and a token without an
// issuance record, names none.

// githubStatement and gitlabStatement are the statements in PEP 740's member order.
type githubStatement struct {
	Kind        string            `json:"kind"`
	Repository  string            `json:"repository"`
	Workflow    string            `json:"workflow"`
	Environment string            `json:"environment"`
	Claims      map[string]string `json:"claims"`
}

type gitlabStatement struct {
	Kind             string            `json:"kind"`
	Repository       string            `json:"repository"`
	WorkflowFilepath string            `json:"workflow_filepath"`
	Environment      string            `json:"environment"`
	Claims           map[string]string `json:"claims"`
}

// Statement is the publisher statement of a CI job, compact JSON; nil when the job names no publisher Quader compares: a kind other
// than github and gitlab, or a job without a repository or a workflow it can read.
func Statement(j store.UploadJob) []byte {
	var v any
	switch j.IssuerKind {
	case "github":
		wf := githubWorkflow(j.Workflow)
		if j.Repository == "" || wf == "" {
			return nil
		}
		v = githubStatement{Kind: "GitHub", Repository: j.Repository, Workflow: wf, Environment: j.Environment, Claims: issuerClaims(j.Issuer, sigstore.IssuerGitHub)}
	case "gitlab":
		fp := gitlabFilepath(j.Workflow)
		if j.Repository == "" || fp == "" {
			return nil
		}
		v = gitlabStatement{Kind: "GitLab", Repository: j.Repository, WorkflowFilepath: fp, Environment: j.Environment, Claims: issuerClaims(j.Issuer, sigstore.IssuerGitLab)}
	default:
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

// issuerClaims is {} for the kind's default issuer, else {"issuer": issuer}.
func issuerClaims(issuer, def string) map[string]string {
	if issuer == "" || issuer == def {
		return map[string]string{}
	}
	return map[string]string{"issuer": issuer}
}

// githubWorkflow is the file name of a workflow_ref ("acme/tools/.github/workflows/release.yml@refs/heads/main" → "release.yml").
func githubWorkflow(ref string) string {
	path := withoutRef(ref)
	_, file, ok := strings.Cut(path, "/.github/workflows/")
	if !ok {
		return ""
	}
	return file
}

// gitlabFilepath is the path of a ci_config_ref_uri ("gitlab.com/group/tools//.gitlab-ci.yml@refs/heads/main" → ".gitlab-ci.yml").
func gitlabFilepath(uri string) string {
	_, file, ok := strings.Cut(strings.TrimPrefix(withoutRef(uri), "https://"), "//")
	if !ok {
		return ""
	}
	return file
}

// withoutRef cuts the last "@<ref>" of a workflow reference.
func withoutRef(s string) string {
	if i := strings.LastIndex(s, "@"); i >= 0 {
		return s[:i]
	}
	return s
}
