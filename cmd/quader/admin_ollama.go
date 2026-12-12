package main

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formatdata/ollama"
	ollamaformat "github.com/guided-traffic/quader/internal/formats/ollama"
)

const ollamaAdminUsage = "usage: quader admin ollama reinstate <projectKey>/<repoKey> <namespace>/<model>@<digest> [--config <file>]"

// ollamaAdminCmd is quader admin ollama <command> (R-OLL-020).
func ollamaAdminCmd(args []string, s streams) error {
	if len(args) == 0 || args[0] != "reinstate" {
		return usageError{ollamaAdminUsage}
	}
	return ollamaReinstate(args[1:], s)
}

// ollamaReinstate reverses the withdrawal of a manifest that a journal replay withheld (R-OLL-020): it removes the mark only while the
// manifest's row and an item with that digest are stored, increments rev_seq and writes ollama.reinstate (not journaled). The name is
// folded as Ollama compares it (R-OLL-002). It runs in the transaction of the data port, as the administrator's command.
func ollamaReinstate(args []string, s streams) error {
	c := newFlags("admin ollama reinstate", s)
	repo, rest := positional(args)
	nameDigest, rest := positional(rest)
	project, repoKey, ok := strings.Cut(repo, "/")
	spelled, digest, okAt := strings.Cut(nameDigest, "@")
	if !ok || project == "" || repoKey == "" || strings.Contains(repoKey, "/") || !okAt {
		return usageError{ollamaAdminUsage}
	}
	name, okName := ollamaformat.FoldName(spelled)
	d, okDigest := ollamaformat.ParseDigest(digest)
	if !okName || !okDigest {
		return usageError{ollamaAdminUsage}
	}
	ctx, done := adminContext()
	defer done()
	env, closeDB, err := openAdmin(ctx, c, s, rest)
	if err != nil {
		return err
	}
	defer closeDB()
	if c.fs.NArg() > 0 {
		return usageError{ollamaAdminUsage}
	}
	// The reinstate notifies the change area ollama_tombstones, so every running replica serves the model again at once.
	store, err := ollama.New(ollama.Options{DB: env.db, Recorder: env.recorder, Notifier: env.changes})
	if err != nil {
		return err
	}
	got, err := store.Reinstate(ctx, ollama.ReinstateInput{Project: project, Repository: repoKey, Name: name, Digest: d, Actor: env.actor})
	if err != nil {
		return fmt.Errorf("admin ollama reinstate: %w", err)
	}
	_, err = fmt.Fprintf(s.stdout, "reinstated %s@%s in %s/%s (revision %d)\n", name, ollamaformat.DigestText(d), project, repoKey, got.Revision)
	return err
}
