package main

import (
	"crypto/sha256"
	"encoding/hex"
	"go/scanner"
	"go/token"
	"os"
	"runtime/debug"
	"testing"
)

// R-VULN-057, Q-VULN-396, Q-VULN-16600: the program names the Grype, the Syft, the reader of layers and the reader of an RPM database it was
// linked with, a replaced module by its replacement.
func TestR_VULN_057_TheProgramNamesTheLibrariesItWasLinkedWith(t *testing.T) {
	const path = "github.com/anchore/"
	deps := func(change ...*debug.Module) []*debug.Module {
		all := []*debug.Module{
			{Path: path + "grype", Version: "v0.124.0"},
			{Path: path + "syft", Version: "v1.58.0"},
			{Path: path + "stereoscope", Version: "v0.4.3"},
			{Path: path + "go-rpmdb", Version: "v0.2.2"},
			{Path: "example.org/other", Version: "v1.0.0"},
		}
		for _, c := range change {
			for i, d := range all {
				if d.Path == c.Path {
					all[i] = c
				}
			}
		}
		return all
	}
	for name, tc := range map[string]struct {
		deps []*debug.Module
		want Versions
	}{
		"all as required": {deps(), Versions{Grype: "0.124.0", Syft: "1.58.0", Stereoscope: "0.4.3", RPMDB: "0.2.2"}},
		"one replaced by another version": {
			deps(&debug.Module{Path: path + "stereoscope", Version: "v0.4.3", Replace: &debug.Module{Path: "example.org/stereoscope", Version: "v0.4.4"}}),
			Versions{Grype: "0.124.0", Syft: "1.58.0", Stereoscope: "0.4.4", RPMDB: "0.2.2"},
		},
		"one replaced by a directory": {
			deps(&debug.Module{Path: path + "syft", Version: "v1.58.0", Replace: &debug.Module{Path: "../syft"}}),
			Versions{Grype: "0.124.0", Stereoscope: "0.4.3", RPMDB: "0.2.2"},
		},
		"none linked": {[]*debug.Module{{Path: "example.org/other", Version: "v1.0.0"}}, Versions{}},
	} {
		var got Versions
		if got.libraries(tc.deps); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

// R-VULN-057, Q-VULN-16600: the analysis's code and settings stand under their revision. The fingerprint is that of analyse.go, the
// revision included, without its comments and its layout. Unit tier, microseconds, one source file.
func TestR_VULN_057_AnotherAnalysisHasAnotherRevision(t *testing.T) {
	const fingerprint = "7b1fb1e1dd6a6e8c8cd9232f4169cc415c9c38d2cc2c0133a02f11628644ac89"
	src, err := os.ReadFile("analyse.go")
	if err != nil {
		t.Fatal(err)
	}
	var s scanner.Scanner
	s.Init(token.NewFileSet().AddFile("analyse.go", -1, len(src)), src, nil, 0)
	h := sha256.New()
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON {
			lit = "" // written or put in by the line's end
		}
		_, _ = h.Write([]byte(tok.String() + " " + lit + "\n"))
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != fingerprint {
		t.Errorf("analyse.go changed (fingerprint %s, analysisRevision %d). Raise analysisRevision by one if an image could now yield another "+
			"package list, else keep it; then set the fingerprint of this test to the new one", got, analysisRevision)
	}
}
