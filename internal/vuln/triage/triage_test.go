package triage

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

func codeOf(t *testing.T, err error) string {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) {
		t.Fatalf("not an *errs.Error: %v", err)
	}
	return e.Code
}

var now = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) *time.Time {
	t := now.Add(d)
	return &t
}

// TestR_VULN_013_Validate: the checks that do not depend on the finding.
func TestR_VULN_013_Validate(t *testing.T) {
	for _, c := range []struct {
		name string
		req  Request
		want string
	}{
		{"a settable status", Request{Status: vuln.StatusConfirmed}, ""},
		{"blocked is a status a person sets", Request{Status: vuln.StatusBlocked}, ""},
		{"resolved is quader's", Request{Status: vuln.StatusResolved}, errs.CodeStatusNotSettable},
		{"no such status", Request{Status: "fixed"}, errs.CodeValidation},
		{"a comment of 4000 characters", Request{HasComment: true, Comment: strings.Repeat("ä", 4000)}, ""},
		{"a comment of 4001 characters", Request{HasComment: true, Comment: strings.Repeat("ä", 4001)}, errs.CodeValidation},
		{"an unknown reason", Request{HasReason: true, DismissalReason: "meh"}, errs.CodeValidation},
		{"a known reason", Request{HasReason: true, DismissalReason: "mitigated"}, ""},
		{"an end with a dismissal", Request{Status: vuln.StatusDismissed, HasUntil: true, DismissedUntil: at(90 * 24 * time.Hour)}, ""},
		{"an end without a status", Request{HasUntil: true, DismissedUntil: at(time.Hour)}, ""},
		{"an end 365 days ahead", Request{Status: vuln.StatusDismissed, HasUntil: true, DismissedUntil: at(MaxDismissal)}, ""},
		{"an end with another status", Request{Status: vuln.StatusConfirmed, HasUntil: true, DismissedUntil: at(time.Hour)}, errs.CodeValidation},
		{"an end in the past", Request{Status: vuln.StatusDismissed, HasUntil: true, DismissedUntil: at(-time.Second)}, errs.CodeValidation},
		{"an end now", Request{Status: vuln.StatusDismissed, HasUntil: true, DismissedUntil: at(0)}, errs.CodeValidation},
		{"an end beyond 365 days", Request{Status: vuln.StatusDismissed, HasUntil: true, DismissedUntil: at(MaxDismissal + clockSkew + time.Second)}, errs.CodeValidation},
		{"a browser's clock a minute ahead", Request{Status: vuln.StatusDismissed, HasUntil: true, DismissedUntil: at(MaxDismissal + time.Minute)}, ""},
		{"no end with another status", Request{Status: vuln.StatusConfirmed, HasUntil: true}, ""},
	} {
		err := c.req.Validate(false, now)
		if c.want == "" && err != nil || c.want != "" && (err == nil || codeOf(t, err) != c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	if err := (Request{}).Validate(true, now); err == nil {
		t.Error("a bulk change without a status")
	}
}

// TestR_VULN_013_ValidateBulk: a bulk change has no stored reason to fall back on.
func TestR_VULN_013_ValidateBulk(t *testing.T) {
	if err := (Request{Status: vuln.StatusDismissed}).ValidateBulk(now); err == nil {
		t.Error("a bulk dismissal without a reason")
	}
	if err := (Request{Status: vuln.StatusDismissed, HasReason: true, DismissalReason: "test_only"}).ValidateBulk(now); err != nil {
		t.Errorf("a bulk dismissal: %v", err)
	}
	if err := (Request{Status: vuln.StatusConfirmed, HasReason: true, DismissalReason: "test_only"}).ValidateBulk(now); err == nil {
		t.Error("a reason with another status")
	}
	risk := Request{Status: vuln.StatusDismissed, HasReason: true, DismissalReason: "risk_accepted", HasUntil: true, DismissedUntil: at(90 * 24 * time.Hour)}
	if err := risk.ValidateBulk(now); err != nil {
		t.Errorf("a bulk dismissal with an end: %v", err)
	}
	if err := (Request{Status: vuln.StatusConfirmed, HasUntil: true, DismissedUntil: at(time.Hour)}).ValidateBulk(now); err == nil || pointerOf(t, err) != "/dismissedUntil" {
		t.Errorf("an end with another status: %v", err)
	}
}

func pointerOf(t *testing.T, err error) string {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) || len(e.Fields) != 1 {
		t.Fatalf("not one field error: %v", err)
	}
	return e.Fields[0].Pointer
}

// TestR_VULN_031_Target: the end of a dismissal a request leaves a finding with; a change of the end alone is a change.
func TestR_VULN_031_Target(t *testing.T) {
	end := at(30 * 24 * time.Hour)
	other := at(90 * 24 * time.Hour)
	dismissed := store.Locked{Status: vuln.StatusDismissed, DismissalReason: "risk_accepted", DismissedUntil: end}
	open := store.Locked{Status: vuln.StatusConfirmed}
	for _, c := range []struct {
		name  string
		l     store.Locked
		req   Request
		until *time.Time
		fail  bool
	}{
		{"a comment keeps the end", dismissed, Request{HasComment: true, Comment: "x"}, end, false},
		{"a new end replaces it", dismissed, Request{HasUntil: true, DismissedUntil: other}, other, false},
		{"null makes the dismissal permanent", dismissed, Request{HasUntil: true}, nil, false},
		{"leaving the dismissal clears it", dismissed, Request{Status: vuln.StatusConfirmed}, nil, false},
		{"a dismissal without an end has none", open, Request{Status: vuln.StatusDismissed, HasReason: true, DismissalReason: "test_only"}, nil, false},
		{"a dismissal with an end", open, Request{Status: vuln.StatusDismissed, HasReason: true, DismissalReason: "risk_accepted", HasUntil: true, DismissedUntil: end}, end, false},
		{"an end for an open finding that stays open", open, Request{HasUntil: true, DismissedUntil: end}, nil, true},
	} {
		o, err := target(c.l, c.req)
		if c.fail != (err != nil) {
			t.Errorf("%s: err = %v", c.name, err)
			continue
		}
		if !c.fail && !sameTime(o.until, c.until) {
			t.Errorf("%s: until %v, want %v", c.name, o.until, c.until)
		}
	}
	if sameTime(end, other) || !sameTime(nil, nil) || sameTime(end, nil) {
		t.Error("sameTime")
	}
}

// TestR_VULN_031_TheStatusAfterADismissal (owner 2026-12-06): a finding returns to the status it had before it was dismissed, so a
// block set in triage returns with it; a malicious finding that returns to an open status blocks again by the policy.
func TestR_VULN_031_TheStatusAfterADismissal(t *testing.T) {
	on := vuln.PolicyFor(vuln.DefaultSettings(), "npm", true, vuln.EnforceBlocks)
	for _, c := range []struct {
		name   string
		before vuln.Status
		kind   advisory.Kind
		to     vuln.Status
		block  string
	}{
		{"a block set in triage returns", vuln.StatusBlocked, advisory.KindVulnerability, vuln.StatusBlocked, BlockSet},
		{"a confirmed finding returns confirmed", vuln.StatusConfirmed, advisory.KindVulnerability, vuln.StatusConfirmed, ""},
		{"a finding that needed triage needs it again", vuln.StatusNeedsTriage, advisory.KindVulnerability, vuln.StatusNeedsTriage, ""},
		{"an unknown earlier status needs triage", "", advisory.KindVulnerability, vuln.StatusNeedsTriage, ""},
		{"a malicious finding blocks again", vuln.StatusNeedsTriage, advisory.KindMalicious, vuln.StatusNeedsTriage, BlockSet},
	} {
		to := vuln.StatusAfterDismissal(c.before)
		l := store.Locked{ID: "f", Kind: c.kind, Status: vuln.StatusDismissed, BeforeDismissal: c.before}
		if to != c.to || blockChange(on, l, to) != c.block {
			t.Errorf("%s: %s %q, want %s %q", c.name, to, blockChange(on, l, to), c.to, c.block)
		}
	}
}

// TestR_VULN_013_Target: the status and the reason a request leaves a finding with.
func TestR_VULN_013_Target(t *testing.T) {
	dismissed := store.Locked{Status: vuln.StatusDismissed, DismissalReason: "mitigated"}
	open := store.Locked{Status: vuln.StatusNeedsTriage}
	for _, c := range []struct {
		name       string
		l          store.Locked
		req        Request
		to         vuln.Status
		reason     string
		wantReason bool
		fail       bool
	}{
		{"a comment keeps the status and the reason", dismissed, Request{HasComment: true}, vuln.StatusDismissed, "mitigated", true, false},
		{"a new reason replaces the stored one", dismissed, Request{Status: vuln.StatusDismissed, HasReason: true, DismissalReason: "test_only"}, vuln.StatusDismissed, "test_only", true, false},
		{"leaving the dismissal clears the reason", dismissed, Request{Status: vuln.StatusConfirmed}, vuln.StatusConfirmed, "", false, false},
		{"a dismissal needs a reason", open, Request{Status: vuln.StatusDismissed}, vuln.StatusDismissed, "", false, true},
		{"a reason with another status", open, Request{Status: vuln.StatusConfirmed, HasReason: true, DismissalReason: "mitigated"}, vuln.StatusConfirmed, "", false, true},
		{"a null reason with another status is none", open, Request{Status: vuln.StatusConfirmed, HasReason: true}, vuln.StatusConfirmed, "", false, false},
	} {
		o, err := target(c.l, c.req)
		if c.fail != (err != nil) {
			t.Errorf("%s: err = %v", c.name, err)
			continue
		}
		if !c.fail && (o.to != c.to || o.reason != c.reason) {
			t.Errorf("%s: %s %q, want %s %q", c.name, o.to, o.reason, c.to, c.reason)
		}
	}
}

// TestR_VULN_013_BlockChange: a change sets or lifts a download block under the repository's current policy, by the rule of
// the download (R-VULN-012, R-VULN-015).
func TestR_VULN_013_BlockChange(t *testing.T) {
	on := vuln.PolicyFor(vuln.DefaultSettings(), "npm", true, vuln.EnforceBlocks)
	noMalicious := on
	noMalicious.BlockMalicious = false
	off := vuln.PolicyFor(vuln.Settings{Enabled: false}, "npm", true, vuln.EnforceBlocks)
	report := vuln.PolicyFor(vuln.DefaultSettings(), "npm", true, vuln.EnforceReport)
	vulnerability := store.Locked{ID: "f1", Kind: advisory.KindVulnerability, Status: vuln.StatusConfirmed}
	malicious := store.Locked{ID: "f2", Kind: advisory.KindMalicious, Status: vuln.StatusNeedsTriage}
	blocked := store.Locked{ID: "f3", Kind: advisory.KindVulnerability, Status: vuln.StatusBlocked}
	for _, c := range []struct {
		name string
		p    vuln.Policy
		l    store.Locked
		to   vuln.Status
		want string
	}{
		{"confirmed to blocked sets", on, vulnerability, vuln.StatusBlocked, BlockSet},
		{"blocked to confirmed lifts", on, blocked, vuln.StatusConfirmed, BlockLifted},
		{"blocked to dismissed lifts", on, blocked, vuln.StatusDismissed, BlockLifted},
		{"confirmed to dismissed touches none", on, vulnerability, vuln.StatusDismissed, ""},
		{"a malicious finding dismissed lifts the malicious block", on, malicious, vuln.StatusDismissed, BlockLifted},
		{"a malicious finding confirmed again keeps it", on, malicious, vuln.StatusConfirmed, ""},
		{"a dismissed malicious finding back to needs_triage sets it", on, store.Locked{ID: "f4", Kind: advisory.KindMalicious, Status: vuln.StatusDismissed}, vuln.StatusNeedsTriage, BlockSet},
		{"without blockMalicious a malicious dismissal touches none", noMalicious, malicious, vuln.StatusDismissed, ""},
		{"a block of triage applies whatever blockMalicious says", noMalicious, blocked, vuln.StatusConfirmed, BlockLifted},
		{"a repository with the scanning off blocks nothing", off, vulnerability, vuln.StatusBlocked, ""},
		{"the mode report still names the block the policy decides", report, vulnerability, vuln.StatusBlocked, BlockSet},
	} {
		if got := blockChange(c.p, c.l, c.to); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDedupe(t *testing.T) {
	got := dedupe([]string{"a", "b", "a", "c", "b"})
	if strings.Join(got, "") != "abc" {
		t.Errorf("%v", got)
	}
}
