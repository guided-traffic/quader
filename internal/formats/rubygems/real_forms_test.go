package rubygems

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/marshal"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// TestR_GEMS_017_AGemOfAnOlderWriterHasItsVersion: a remote reads a gem whose platform is empty at the pure gem's path, and one whose
// checksums are !binary text; both have their version and no gem.unread. Unit, under a millisecond, two gems of 4 KB.
func TestR_GEMS_017_AGemOfAnOlderWriterHasItsVersion(t *testing.T) {
	for what, body := range map[string][]byte{
		"an empty platform":         acme(`""`),
		"checksums in !binary text": gemtest.Gem(gemtest.Spec{Name: "acme", Version: "1.0", BinarySums: true}),
	} {
		ins, err := remoteAdapter{f: New()}.InspectFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: acmePath("")}, formattest.Spool(body))
		if err != nil {
			t.Errorf("%s: %v", what, err)
			continue
		}
		if g, ok := ins.Payload.(*filledGem); !ok || g.unread != "" || ins.Package != "acme" || ins.Version != "1.0" {
			t.Errorf("%s: %s %s, %+v", what, ins.Package, ins.Version, g)
		}
	}
}

// TestR_GEMS_006_AnAuthorWithoutAnAddressKeepsHisPlace: the nil among a gem's addresses is in the specification a row keeps and so in the
// .rz written of it; the version's page lists the addresses alone. Unit, under a millisecond, the gem of testdata.
func TestR_GEMS_006_AnAuthorWithoutAnAddressKeepsHisPlace(t *testing.T) {
	f, err := os.Open("gemfile/testdata/quaderdemo-0.3.0.gem")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gemfile.Read(context.Background(), f, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	row, err := json.Marshal(g.Spec)
	if err != nil {
		t.Fatal(err)
	}
	var kept gemfile.Spec
	if err := json.Unmarshal(storedtext.JSON(row), &kept); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(marshal.DumpSpec(kept), marshal.DumpSpec(g.Spec)) {
		t.Error("the .rz of the kept specification is not the gem's")
	}
	if got := gemOf(kept).Email; !slices.Equal(got, []string{"dev@example.com"}) {
		t.Errorf("the page lists %q", got)
	}
}
