package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_DEB_020_AKeyIsTakenOutOnlyWhereItsMarksGoWithIt: in a process without Debian's hook of removed keys an update that takes a Debian
// key out fails, so no release keeps the mark of a key that is gone; one that takes none out does not, and a format that keeps no mark
// needs no hook. In memory.
func TestR_DEB_020_AKeyIsTakenOutOnlyWhereItsMarksGoWithIt(t *testing.T) {
	repo := func(format string) CreatedRepo {
		return CreatedRepo{ID: 7, Name: qname.Repo{Project: "upstream", Key: "debian"}, Format: format}
	}
	run := func(format string, keys ...string) error {
		return runKeysRemovedHooks(context.Background(), nil, repo(format), keys)
	}
	if err := run("deb", "A"); err == nil || !strings.Contains(err.Error(), "the Debian data port is not composed") {
		t.Errorf("a removed Debian key without a hook: %v", err)
	}
	if err := run("deb"); err != nil {
		t.Errorf("no removed key: %v", err)
	}
	if err := run("rpm", "A"); err != nil {
		t.Errorf("a format without marks: %v", err)
	}

	var got []string
	RegisterKeysRemovedHook("deb", func(_ context.Context, _ meta.Tx, r CreatedRepo, keys []string) error {
		got = append(got, r.Name.String()+" "+strings.Join(keys, ","))
		return nil
	})
	t.Cleanup(func() { delete(keysRemovedHooks.by, "deb") })
	if err := run("deb", "A", "B"); err != nil || len(got) != 1 || got[0] != "upstream/debian A,B" {
		t.Errorf("with the hook: %v, %v", got, err)
	}
}
