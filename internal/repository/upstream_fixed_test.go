package repository

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_REPO_067_WhatTheProductFixesReadsBackAsDeclared: the members the product fixes on a system repository, written as a create or the
// reconcile writes them, read back equal to the declaration for each system repository of the catalog, whether its format has a
// vulnerability scanning or none; so the next plan has no step for it. Scanning that is on where the declaration fixes it off is a
// difference. Milliseconds, no data.
func TestR_REPO_067_WhatTheProductFixesReadsBackAsDeclared(t *testing.T) {
	s := &Service{cat: catalog.NewRegistry()}
	for _, e := range []catalog.Entry{
		{Facts: catalog.Facts{ID: "oci", Layout: "oci", ProtocolBasePath: "/v2/{project}/{key}/", PatternSubject: SubjectPath, Classes: []Class{Local, Remote, Virtual}}, ImageEcosystem: "oci"},
		{Facts: catalog.Facts{ID: "generic", Layout: "generic", ProtocolBasePath: "/files/{project}/{key}/", PatternSubject: SubjectPath, Classes: []Class{Local, Remote, Virtual}}},
		{Facts: catalog.Facts{ID: "clamav", Layout: "clamav", ProtocolBasePath: "/clamav/{project}/{key}/", PatternSubject: SubjectPath, Classes: []Class{Local}}},
	} {
		s.cat.Register(e)
	}
	checked := 0
	for _, decl := range wellknown.Declared(s.cat) {
		if decl.Kind != wellknown.KindSystem {
			continue
		}
		checked++
		t.Run(decl.Key, func(t *testing.T) {
			d := Document{Key: decl.Key, Class: decl.Class, Format: string(decl.Format)}
			if err := s.setFixed(&d, decl.Fixed()); err != nil {
				t.Fatal(err)
			}
			got := s.fixedOf(d)
			got.Allow = decl.Allow // rows, not a member
			if !wellknown.FixedEqual(decl.Fixed(), got) {
				t.Errorf("declared %+v, read back %+v", decl.Fixed(), got)
			}
			if d.Vulnerabilities == nil {
				return
			}
			d.Vulnerabilities.Enabled = true
			if got = s.fixedOf(d); got.ScanningOff {
				t.Errorf("read back %+v with the scanning switched on", got)
			}
		})
	}
	if checked != 3 {
		t.Errorf("%d system repositories, want scanner-trivy, scanner-grype and clamav", checked)
	}
}
