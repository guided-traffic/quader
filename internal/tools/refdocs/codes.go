package main

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// problemCode is one code of the problem catalog with the status it is answered with.
type problemCode struct {
	Code   string
	Status int
	Title  string
	Detail string
}

// errorCodesPage is the page of every problem code, by status.
func errorCodesPage(codes []problemCode) ([]byte, error) {
	if len(codes) == 0 {
		return nil, fmt.Errorf("no problem code")
	}
	sorted := append([]problemCode(nil), codes...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Status != sorted[j].Status {
			return sorted[i].Status < sorted[j].Status
		}
		return sorted[i].Code < sorted[j].Code
	})
	d := newDoc("Error codes",
		"Every problem code of this version with the HTTP status it comes with and what it means.")
	d.para("An error answer of Quader is `application/problem+json`; its member `code` is one of the codes below, and " +
		"`GET /api/v1/problems/<code>` answers the same text without sign-in. What to do about the common ones: " +
		"[Errors and troubleshooting](../operate/troubleshooting.md).")
	for i := 0; i < len(sorted); {
		j := i
		for j < len(sorted) && sorted[j].Status == sorted[i].Status {
			j++
		}
		status := sorted[i].Status
		text := http.StatusText(status)
		if text == "" {
			return nil, fmt.Errorf("the status %d of %s has no name", status, sorted[i].Code)
		}
		d.heading(fmt.Sprintf("%d %s", status, text))
		d.open(count(j-i, "code", "codes"))
		rows := make([][]string, 0, j-i)
		for _, c := range sorted[i:j] {
			rows = append(rows, []string{code(c.Code), "**" + cell(c.Title) + ".** " + cell(c.Detail)})
		}
		d.table([]string{"Code", "Title and meaning"}, rows)
		d.close()
		i = j
	}
	return d.done("the problem catalog of `internal/errs/codes.go`"), nil
}

// auditEvent is one event type of the audit log.
type auditEvent struct {
	Name, Category, Mode string
	// Data are the top-level members of the event's details.
	Data []string
}

// recordedText is how an event of a mode reaches the audit log, "" for a mode whose events are not stored.
func recordedText(mode string) (string, error) {
	switch mode {
	case "transactional":
		return "with the change", nil
	case "async":
		return "after the request", nil
	case "none":
		return "", nil
	}
	return "", fmt.Errorf("the audit mode %q is not described", mode)
}

// auditEventsPage is the page of every event type the audit log stores, by category in the order of the log's filter.
func auditEventsPage(categories []string, events []auditEvent) ([]byte, error) {
	byCategory := map[string][]auditEvent{}
	for _, e := range events {
		if !containsString(categories, e.Category) {
			return nil, fmt.Errorf("the event %s has the category %q, which is not listed", e.Name, e.Category)
		}
		byCategory[e.Category] = append(byCategory[e.Category], e)
	}
	d := newDoc("Audit events",
		"Every event type the audit log of this version stores, by category, with the details each event carries.")
	d.para("The log is under **Admin area › System › Audit log** (the capability `audit:read`); " +
		"[Monitor](../operate/operations.md#the-audit-log) says how to filter and export it. An event names its actor, outcome, source and " +
		"target beside the details listed here.")
	d.table([]string{"Recorded", "Meaning"}, [][]string{
		{"with the change", "In the transaction of the change: the change and its event are stored together or not at all"},
		{"after the request", "Through a buffer of the replica; while the buffer is full, the event reaches only the log stream, as the log `audit`"},
	})
	d.para("`artifact.downloaded` is recorded only while `audit.record_downloads` is on, and `authz.denied` of an anonymous caller only " +
		"while `audit.record_anonymous_denials` is on ([Configuration keys](configuration.md#audit)).")
	for _, c := range categories {
		var rows [][]string
		for _, e := range byCategory[c] {
			rec, err := recordedText(e.Mode)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", e.Name, err)
			}
			if rec == "" {
				continue
			}
			data := make([]string, 0, len(e.Data))
			for _, f := range e.Data {
				data = append(data, code(f))
			}
			rows = append(rows, []string{code(e.Name), rec, strings.Join(data, ", ")})
		}
		if len(rows) == 0 {
			continue
		}
		d.heading(code(c))
		d.open(count(len(rows), "event", "events"))
		d.table([]string{"Event", "Recorded", "Details"}, rows)
		d.close()
	}
	return d.done("the event registry of `internal/audit`"), nil
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
