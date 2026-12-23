package listing_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing"
	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
)

func TestR_BAK_034_ListShowsWhoSignedABackupAndNothingOfARefusedOne(t *testing.T) {
	mem, l, lister := setup(t)
	mine, trusted := fixture.SigningKey(t)
	theirs, _ := fixture.SigningKey(t)
	fixture.Put(t, mem, l, fixture.Spec{ID: fixture.ID(1), SigningKey: mine})
	fixture.Put(t, mem, l, fixture.Spec{ID: fixture.ID(2)})
	fixture.Put(t, mem, l, fixture.Spec{ID: fixture.ID(3), SigningKey: theirs})
	fixture.Put(t, mem, l, fixture.Spec{ID: fixture.ID(4), SigningKey: mine})
	// A manifest that does not even decode is refused by its signature first, and stops the list of nobody.
	mem.Set(l.Manifest(fixture.ID(4)), []byte("{"))

	states := func() string {
		out, err := lister.List(context.Background(), backup.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, b := range out {
			if (b.Refused != "") == b.Complete || (b.QuaderVersion != "") != b.Complete {
				t.Errorf("%s: complete %v, refused %q, Quader %q", b.BackupID, b.Complete, b.Refused, b.QuaderVersion)
			}
			s = append(s, string(b.Signature)+" "+b.SignatureKeyID)
		}
		return strings.Join(s, "\n")
	}
	lister.Trusted = trusted
	want := strings.Join([]string{
		"invalid " + mine.Public().ID(), "unknown_key " + theirs.Public().ID(), "unsigned ", "verified " + mine.Public().ID(),
	}, "\n")
	if got := states(); got != want {
		t.Fatalf("with a trusted key:\n%s\nwant\n%s", got, want)
	}

	// Without a trusted key every backup is read as it is, and a signature says only which key it names.
	lister.Trusted = nil
	mem.Remove(l.Manifest(fixture.ID(4)))
	want = strings.Join([]string{"not_checked " + theirs.Public().ID(), "unsigned ", "not_checked " + mine.Public().ID()}, "\n")
	if got := states(); got != want {
		t.Fatalf("without a trusted key:\n%s\nwant\n%s", got, want)
	}
}

// The sweep reads a blob list twice, to check it and to walk it: a list written in between is not the one that was checked.
func TestR_BAK_017_ABlobListWrittenAfterItsCheckIsNotOpened(t *testing.T) {
	mem, l, _ := setup(t)
	b := fixture.Put(t, mem, l, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a"}})
	checked, err := listing.CheckBlobList(context.Background(), mem, l, b.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := format.EncodeBlobList(nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	mem.Set(l.BlobList(fixture.ID(1)), empty)
	if _, err := listing.OpenBlobList(context.Background(), mem, l, checked); !errors.Is(err, listing.ErrBlobList) {
		t.Fatalf("err = %v", err)
	}
}
