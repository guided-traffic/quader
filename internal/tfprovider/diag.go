package tfprovider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// The codes of a value the installation's Helm values declare (Q-TFP-11): the provider names the values and does not retry.
func valuesCodes() []string {
	return []string{"issuer_managed_by_configuration", "role_binding_managed_by_configuration", "managed_by_config"}
}

// attrs maps the JSON pointer of a problem's errors[] entry, a member of the request body, to the resource's attribute.
type attrs map[string]path.Path

// wholeValue is the JSON pointer of the whole body: the attribute under it gets the 409 of a value the Helm values declare, where a
// resource is one value.
const wholeValue = ""

// answer is what a diagnostic is made of: the operation, the status and the body of the server's answer.
type answer struct {
	op     string // what the provider did, for example "create the project web"
	method string
	path   string
	status int
	body   []byte
	resent bool // the request was sent before without an answer (Q-TFP-7810)
}

// stale reports whether the answer is the 412 of an ETag that is no longer the object's.
func (a answer) stale() bool {
	var p gen.Problem
	return a.status == http.StatusPreconditionFailed && json.Unmarshal(a.body, &p) == nil && p.Code == "precondition_failed"
}

// own reports whether the 412 may answer the provider's own write: the request was sent before, and the lost answer may have been a
// success that changed the ETag. The write then reads the object again and has succeeded when it is as planned (Q-TFP-7810).
func (a answer) own() bool { return a.resent && a.stale() }

// answerOf builds an answer from a response of the generated client.
func answerOf(op string, res *http.Response, body []byte) answer {
	a := answer{op: op, body: body, resent: resent(res)}
	if res != nil {
		a.status = res.StatusCode
		if res.Request != nil {
			a.method, a.path = res.Request.Method, res.Request.URL.Path
		}
	}
	return a
}

// diagnose turns an answer that is no success into diagnostics (R-TFP-003, R-TFP-004): a problem's title, detail and code
// become the diagnostic, and each errors[] entry an error on the attribute its pointer names. A 401, a 403
// ci_token_restricted, a 412 and a 409 of a value the Helm values declare get the sentences the specification gives them.
func diagnose(diags *diag.Diagnostics, a answer, fields attrs) {
	var p gen.Problem
	if err := json.Unmarshal(a.body, &p); err != nil || p.Code == "" {
		diags.AddError(fmt.Sprintf("Quader answered %d to %s", a.status, a.op), excerpt(a.body))
		return
	}
	detail := deref(p.Detail)
	switch {
	case a.status == http.StatusUnauthorized:
		var ext struct {
			TokenID string `json:"tokenId"`
		}
		_ = json.Unmarshal(a.body, &ext)
		msg := "The server refused the token (" + p.Code + "). " + detail
		if ext.TokenID != "" {
			msg = "The server refused the token " + ext.TokenID + " (" + p.Code + "). " + detail
		}
		diags.AddError("The Quader token is not valid or has expired",
			strings.TrimSpace(msg)+"\nA CI token lives as long as its exchange gave it (ttl); a pipeline whose apply runs longer asks for a longer ttl.")
		return
	case a.status == http.StatusForbidden && p.Code == "ci_token_restricted":
		diags.AddError("The provisioning token may not call this operation",
			fmt.Sprintf("%s %s (to %s) is not open to a CI token: %s", a.method, a.path, a.op, detail))
		return
	case a.stale():
		text := fmt.Sprintf("Quader refused to %s: the object changed since Terraform read it (current ETag %s). ", a.op, deref(p.CurrentEtag))
		if a.resent {
			text += "The request was sent again after no answer came, so its first sending may have taken effect before the object changed; the next plan shows what is left."
		} else {
			text += "Nothing was changed."
		}
		diags.AddError("Changed outside Terraform since the last refresh; run plan again", text)
		return
	case a.status == http.StatusConflict && p.Code == "shadowing_unconfirmed":
		diags.AddError("Local packages would shadow names; confirm them with confirm_shadowing", shadowing(a))
		return
	case a.status == http.StatusForbidden && p.Code == "shadowing_withheld":
		diags.AddError("The change moves names of repositories the token is not shown", withheld(a, detail))
		return
	case a.status == http.StatusConflict && slices.Contains(valuesCodes(), p.Code):
		const title = "Declared in the installation's Helm values"
		text := fmt.Sprintf("Quader refused to %s (%s): the Helm values declare it, and what they declare is changed there, not by Terraform. %s",
			a.op, p.Code, detail)
		if at, ok := fields[wholeValue]; ok {
			diags.AddAttributeError(at, title, text)
			return
		}
		diags.AddError(title, text)
		return
	}
	summary := fmt.Sprintf("%s (%s)", p.Title, p.Code)
	text := fmt.Sprintf("Quader answered %d to %s. %s", a.status, a.op, detail)
	if p.Errors == nil || len(*p.Errors) == 0 {
		diags.AddError(summary, strings.TrimSpace(text))
		return
	}
	for _, e := range *p.Errors {
		if at, ok := fields[e.Pointer]; ok {
			diags.AddAttributeError(at, summary, fmt.Sprintf("%s (%s)", e.Detail, e.Code))
			continue
		}
		diags.AddError(summary, fmt.Sprintf("%s %s: %s (%s)", strings.TrimSpace(text), e.Pointer, e.Detail, e.Code))
	}
}

// The two wordings of the server's refusal the provider reads (shadowingUnconfirmed of internal/repository): where its request parameter
// begins, and the change of an upstream's address, whose sentence says itself how to have the names asked about.
const (
	shadowingResend  = "Nothing was stored; send the request again"
	shadowingAddress = "another upstream address"
)

// shadowing is the detail of a 409 shadowing_unconfirmed (R-REPO-048): what the change would do in the server's words, the names, why
// some were not checked and what helps, and the confirmation that covers them and those confirmed before, as the argument
// confirm_shadowing of the resource takes it (R-TFP-007).
func shadowing(a answer) string {
	var ext struct {
		Detail           string   `json:"detail"`
		Confirmation     string   `json:"confirmation"`
		Shadowed         []string `json:"shadowed"`
		Unchecked        []string `json:"unchecked"`
		UncheckedLate    int      `json:"uncheckedLate"`
		UncheckedUnsaved int      `json:"uncheckedUnsaved"`
	}
	_ = json.Unmarshal(a.body, &ext)
	why, _, ok := strings.Cut(ext.Detail, shadowingResend)
	if why = strings.TrimSpace(why); !ok || why == "" {
		why = "In a virtual repository, local packages would serve names in front of a remote member or another repository's claim."
	}
	text := fmt.Sprintf("Quader refused to %s. %s Nothing was changed.", a.op, why) + listedNames(ext.Shadowed, ext.Unchecked)
	if n := ext.UncheckedLate; n > 0 {
		text += fmt.Sprintf("\n%d of them %s not checked because a remote did not answer in time; applying again in a moment may check them.",
			n, oneOr(n, "was", "were"))
	}
	if n := ext.UncheckedUnsaved; n > 0 && !strings.Contains(why, shadowingAddress) {
		text += fmt.Sprintf("\n%d of them %s to a remote whose upstream settings this change also changes. Apply those settings alone first, "+
			"then the rest.", n, oneOr(n, "belongs", "belong"))
	}
	return text + fmt.Sprintf("\nTo confirm these names, beside those confirmed before, set confirm_shadowing = %q and apply again.", ext.Confirmation)
}

// withheld is the detail of a 403 shadowing_withheld (R-REPO-048): who can make the change, in the server's words, and the names the token's
// principal is told. No confirmation makes it, so confirm_shadowing is not named.
func withheld(a answer, detail string) string {
	var ext struct {
		Shadowed  []string `json:"shadowed"`
		Unchecked []string `json:"unchecked"`
	}
	_ = json.Unmarshal(a.body, &ext)
	return strings.TrimSpace(fmt.Sprintf("Quader refused to %s. %s", a.op, detail)) + listedNames(ext.Shadowed, ext.Unchecked)
}

// listedNames are the lines of the two lists of names of a refusal, each only where it has one.
func listedNames(shadowed, unchecked []string) string {
	text := ""
	if len(shadowed) > 0 {
		text += "\nShadowed: " + strings.Join(shadowed, ", ")
	}
	if len(unchecked) > 0 {
		text += "\nNot checked: " + strings.Join(unchecked, ", ")
	}
	return text
}

func oneOr(n int, one, more string) string {
	if n == 1 {
		return one
	}
	return more
}

// excerpt is the start of a body that is no problem, for a diagnostic.
func excerpt(body []byte) string {
	const n = 512
	s := strings.TrimSpace(string(body))
	if len(s) > n {
		s = s[:n] + "…"
	}
	if s == "" {
		return "The answer had no body."
	}
	return s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
