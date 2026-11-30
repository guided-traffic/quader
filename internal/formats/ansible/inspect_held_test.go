package ansible

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_ANS_031_WhatAPublishKeepsCountsAgainstTheBoundOfTheIngest: the generator of a publish keeps what the archive reader leaves of the
// bytes the inspection's limits let one read hold (R-ARCH-028), so a tightened bound tightens it: with 64 KiB left, sixteen root files of
// 4 KiB fit, the rest and the README after them are not read and warn, and the publish is still inspected. 160 KiB of archive, milliseconds.
func TestR_ANS_031_WhatAPublishKeepsCountsAgainstTheBoundOfTheIngest(t *testing.T) {
	s := collectionSpec("1.0.0")
	for i := range 40 {
		s.Files[fmt.Sprintf("NOTES_%02d.md", i)] = strings.Repeat("x", 4<<10)
	}
	lim := untrusted.DefaultLimits()
	lim.UncompressedBytes = collection.MaxManifestBytes + collection.MaxFilesBytes + collection.MaxRuntimeBytes + 64<<10
	in := formats.InspectInput{
		Path: formats.Path{Path: ArtifactPath("acme", "tools", "1.0.0")}, Body: formattest.Spool(collectiontest.Build(s)), Limits: lim,
	}
	ins, err := New().Inspect(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	docs := ins.Payload.(*inspected).docs
	exhausted := 0
	for _, w := range docs.Warnings {
		if w.Code == docgen.CodeBudgetExhausted {
			exhausted++
		}
	}
	if exhausted < 25 || docs.Readme != nil {
		t.Fatalf("%d budget warnings, README %+v", exhausted, docs.Readme)
	}
}
