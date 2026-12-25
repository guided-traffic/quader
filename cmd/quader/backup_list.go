package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing"
	"github.com/guided-traffic/quader/internal/termtext"
)

// encryptionText is the encryption column of the listing: the server-side mode, "none" included (R-BAK-026), and the
// client-side layer when there is one (R-BAK-027).
func encryptionText(e *format.Encryption) string {
	if e == nil {
		return "unknown"
	}
	out := e.SSE
	if e.ClientSide != nil {
		out += "+" + *e.ClientSide
	}
	return out
}

// signatureText is the signature column of the listing (R-BAK-034): what the reader knows of who wrote the backup.
func signatureText(l backup.Listing) string {
	if l.SignatureKeyID == "" {
		return string(l.Signature)
	}
	return string(l.Signature) + " " + l.SignatureKeyID
}

func remoteCachesText(o *format.Options) string {
	if o != nil && o.ExcludeRemoteCaches {
		return "  excludes-remote-caches"
	}
	return ""
}

// backupListCmd is quader backup list (R-BAK-018). Owned by the target work package: it replaces newLister.
func backupListCmd(args []string, s streams) error {
	c, asJSON := newBackupFlags("list", s)
	all := c.fs.Bool("all", false, "include incomplete backup directories, which have no manifest")
	_, flags, names, err := parseBackup(c, args, 0)
	if err != nil {
		return err
	}
	env, err := openBackupEnv(c, s, flags, names)
	if err != nil {
		return err
	}
	env.json = *asJSON
	lister, err := newLister(env)
	if err != nil {
		return err
	}
	ctx, stop := env.context()
	defer stop()
	list, err := lister.List(ctx, backup.ListOptions{All: *all})
	if err != nil {
		return err
	}
	if env.json {
		if list == nil {
			list = []backup.Listing{}
		}
		return env.printJSON(list)
	}
	for _, l := range list {
		if err := writeListing(s.stdout, l); err != nil {
			return err
		}
	}
	return nil
}

// writeListing prints one backup as one line. The manifest's fields are whatever the target holds.
func writeListing(w io.Writer, l backup.Listing) error {
	if !l.Complete {
		state := "incomplete"
		if l.Refused != "" {
			state = "refused  " + termtext.Quote(l.Refused)
		}
		_, err := fmt.Fprintf(w, "%s  %s\n", l.BackupID, state)
		return err
	}
	_, err := fmt.Fprintf(w, "%s  complete  %s  quader %s  step %d  db %d B  blobs %d (%d B)  copied %d  damaged %t  keys %s  incarnation %s  encryption %s  signature %s%s\n",
		l.BackupID, l.SnapshotAt.UTC().Format("2006-01-02T15:04:05Z"), termtext.Quote(l.QuaderVersion), l.SchemaStep, l.DatabaseBytes, l.BlobCount, l.BlobBytes,
		l.BlobsCopied, l.Damaged, termtext.Quote(strings.Join(l.KeyIDs, ",")), termtext.Quote(l.Incarnation), termtext.Quote(encryptionText(l.Encryption)),
		termtext.Quote(signatureText(l)), remoteCachesText(l.Options))
	return err
}

// newLister builds the Lister over the target.
func newLister(env *backupEnv) (backup.Lister, error) {
	ctx, stop := env.context()
	defer stop()
	t, layout, err := openTarget(ctx, env)
	if err != nil {
		return nil, err
	}
	return &listing.Lister{Store: t, Layout: layout, Trusted: env.trusted}, nil
}
