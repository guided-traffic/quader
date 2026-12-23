package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
)

// backupKeygenCmd is quader backup keygen (R-BAK-036): it makes the key that signs backups, or prints the public half of one that
// exists. Standard output carries the public key alone, so that a script can take it; it needs no configuration.
func backupKeygenCmd(args []string, s streams) error {
	fset := flag.NewFlagSet("quader backup keygen", flag.ContinueOnError)
	fset.SetOutput(s.stderr)
	public := fset.Bool("public", false, "print the public key of an existing key file, - for standard input, and write nothing")
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usageError{err.Error()}
	}
	if fset.NArg() != 1 {
		return usageError{backupUsage}
	}
	path := fset.Arg(0)
	if *public {
		k, err := readSigningKey(path, s.stdin)
		if err != nil {
			return backup.Failf(backup.ExitUsage, backup.CodeConfig, "%s: %w (R-BAK-033)", path, err)
		}
		_, err = fmt.Fprintln(s.stdout, k.Public())
		return err
	}
	k, err := format.GenerateSigningKey()
	if err != nil {
		return err
	}
	if err := writeKeyFile(path, k.KeyFile()); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return backup.Failf(backup.ExitUsage, backup.CodeConfig, "%s exists already and is left as it is: a key that signed backups must not be lost (quader backup keygen --public %s prints its public key)", path, path)
		}
		return err
	}
	if _, err := fmt.Fprintln(s.stdout, k.Public()); err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.stderr, `wrote the signing key %s to %s, readable by you alone
  the file belongs into the pod of quader backup create and nowhere else: backup.signing.key_file (chart: backup.signing.existingSecret)
  the line on standard output is its public key: add it to backup.signing.trusted_keys of every installation that reads the backups,
  and keep a copy of it outside this installation, for the day it has to be restored
`, k.Public().ID(), path)
	return err
}

// readSigningKey reads the key file at path, or the one a pipe hands over for "-": the key of a Secret needs no file to print its public
// half.
func readSigningKey(path string, stdin io.Reader) (*format.SigningKey, error) {
	if path == "-" && stdin != nil {
		return format.ReadSigningKey(stdin)
	}
	return format.LoadSigningKey(path)
}

// writeKeyFile writes a new file only its owner can read. An existing one is never written over, and a half-written one is removed.
func writeKeyFile(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the path is the operator's argument
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(path)
	}
	return err
}
