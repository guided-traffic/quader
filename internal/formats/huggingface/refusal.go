package huggingface

import (
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

var (
	_ formats.RefusalReader   = remoteAdapter{}
	_ formats.DigestAddressed = remoteAdapter{}
)

// codeGatedRepo is the Hub's X-Error-Code of a gated model or dataset the account has not accepted (R-HF-010, R-HF-043).
const codeGatedRepo = "GatedRepo"

// msgBadCredential is the Hub's X-Error-Message of a 401 to a credential it does not know; huggingface_hub reads a 401 without
// X-Error-Code as a missing repository unless it carries this message (hf_raise_for_status).
const msgBadCredential = "Invalid credentials in Authorization header" //nolint:gosec // G101: the Hub's message of a refusal, not a credential

// ReadRefusal reads the Hub's 401 and 403 (R-HF-010, repositories-and-proxy.md R-REPO-078 rule 3). GatedRepo, with either status, is the
// format's own 403 GatedRepo. A 401 with RepoNotFound, or with the Hub's X-Error-Message and no X-Error-Code (the Hub's answer to an
// anonymous request for an unknown model, "Invalid username or password.", seen on 2026-12-11), is the upstream's 404, with a negative
// entry. Every other 401 or 403, the Hub's 401 of a credential it does not know and a 401 without the Hub's headers among them, is the
// engine's 502 upstream_auth_failed: a refused credential is the administrator's to fix. The upstream's message only tells the two 401
// apart; no upstream text reaches a client.
func (remoteAdapter) ReadRefusal(p formats.Path, status int, header http.Header) formats.UpstreamRefusal {
	switch strings.TrimSpace(header.Get(headerErrorCode)) {
	case codeGatedRepo:
		return formats.UpstreamRefusal{Err: gatedRepo(packageOf(p))}
	case codeRepoNotFound:
		if status == http.StatusUnauthorized {
			return formats.UpstreamRefusal{Missing: true}
		}
	case "":
		if msg := strings.TrimSpace(header.Get(headerErrorMessage)); status == http.StatusUnauthorized && msg != "" && msg != msgBadCredential {
			return formats.UpstreamRefusal{Missing: true}
		}
	}
	return formats.UpstreamRefusal{}
}

// AddressedByDigest reports whether p is a stored file (R-HF-006, R-HF-011): its path names the commit, whose listing fixes the SHA-256
// of an LFS file, so the withheld tail of a verified body leaves before the commit (R-REPO-078 rule 2). A file in git announces no
// SHA-256 and keeps its tail until the commit; a document of a revision can change while its path stays and is not one.
func (remoteAdapter) AddressedByDigest(p formats.Path) bool {
	s, ok := parseStored(p.Path)
	return ok && s.kind == kindFile
}

// packageOf is the package a stored path names, a model's ID or a dataset's datasets/{id}, "" for a path of no package.
func packageOf(p formats.Path) string {
	s, ok := parseStored(p.Path)
	if !ok {
		return ""
	}
	return s.id
}

// gatedRepo is the 403 of a gated model or dataset the remote's Hub account has not accepted (R-HF-010, R-HF-043, Q-HF-15), named by
// its type: what to do is the administrator's, on the Hub. The Hub says so with a status and its code (ReadRefusal), and in a listing
// with masked digests (pageBody).
func gatedRepo(pkg string) *errs.Error {
	what := "this model or dataset"
	if pkg != "" {
		what = named(pkg)
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden,
		"Access to "+what+" is restricted: the Hub account of this remote repository must accept its conditions on the Hub.",
		errs.WithHeader(headerErrorCode, codeGatedRepo))
}

// isGated reports whether err is the refusal gatedRepo.
func isGated(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.Forbidden && e.Headers[headerErrorCode] == codeGatedRepo
}
