// Command sigstorefixtures writes the fixtures of a virtual Sigstore (signatures.md R-SIG-080) that an integration area commits so that it
// imports no Sigstore package: the trusted root of one fresh virtual Sigstore and, signed by it for a GitHub Actions job, the attestations
// and bundles of files the caller names. It is run once and its output committed beside the test that reads it, for example:
//
//	go run ./internal/tools/sigstorefixtures -root testdata/trusted_root.json \
//	  -make out=testdata/acme_tools-1.0-py3-none-any.whl.attestation,form=attestation,file=testdata/acme_tools-1.0-py3-none-any.whl,repo=acme/tools,workflow=release.yml \
//	  -make out=testdata/acme-tools-1.0.0.tgz.sigstore,form=bundle,file=testdata/acme-tools-1.0.0.tgz,name=pkg:npm/acme-tools@1.0.0,repo=acme/tools,workflow=release.yml
//
// A -make names its output (out), the form (attestation: a PEP 740 attestation object of the predicate publish/v1 over the file's sha256;
// provenance: a PEP 740 provenance object of one bundle that holds such an attestation and the GitHub publisher statement of repo and
// workflow; bundle: a Sigstore bundle of version 0.3 of an SLSA provenance v1 statement over the file's sha512, as npm publishes it), the
// file whose digest the statement names, the subject name (name, by default the file's base name), and the job (repo, workflow, and
// trigger, "push" by default). Every signature is made at -at, a fixed time, so a rerun differs only in its keys. All outputs of one run
// share one root; a fixture of another run does not verify under it. It is a developer tool, never part of the product.
package main

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore/sigstoretest"
)

// makes is the repeated -make flag.
type makes []string

func (m *makes) String() string     { return strings.Join(*m, " ") }
func (m *makes) Set(v string) error { *m = append(*m, v); return nil }

// spec is one parsed -make.
type spec struct {
	out, form, file, name, repo, workflow, trigger string
}

func main() {
	var ms makes
	rootOut := flag.String("root", "", "where the trusted_root.json of the run's virtual Sigstore is written (required)")
	at := flag.String("at", "2026-12-01T12:00:00Z", "the time every certificate is issued and every entry logged, RFC 3339")
	flag.Var(&ms, "make", "out=<path>,form=attestation|provenance|bundle,file=<path>,repo=<owner/name>,workflow=<file>[,name=<subject>][,trigger=<event>]; repeatable")
	flag.Parse()
	if err := run(*rootOut, *at, ms); err != nil {
		fmt.Fprintln(os.Stderr, "sigstorefixtures:", err)
		os.Exit(1)
	}
}

func run(rootOut, at string, ms []string) error {
	if rootOut == "" {
		return errors.New("-root is required")
	}
	when, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return fmt.Errorf("-at: %w", err)
	}
	specs := make([]spec, 0, len(ms))
	for _, m := range ms {
		sp, err := parse(m)
		if err != nil {
			return fmt.Errorf("-make %q: %w", m, err)
		}
		specs = append(specs, sp)
	}
	vs, err := sigstoretest.New()
	if err != nil {
		return err
	}
	tr, err := vs.TrustedRoot()
	if err != nil {
		return err
	}
	if err := write(rootOut, tr); err != nil {
		return err
	}
	for _, sp := range specs {
		out, err := sign(vs, sp, when)
		if err != nil {
			return fmt.Errorf("%s: %w", sp.out, err)
		}
		if err := write(sp.out, out); err != nil {
			return err
		}
	}
	return nil
}

// parse reads one -make's comma-separated key=value pairs.
func parse(m string) (spec, error) {
	sp := spec{trigger: "push"}
	fields := map[string]*string{
		"out": &sp.out, "form": &sp.form, "file": &sp.file, "name": &sp.name, "repo": &sp.repo, "workflow": &sp.workflow, "trigger": &sp.trigger,
	}
	for _, kv := range strings.Split(m, ",") {
		k, v, ok := strings.Cut(kv, "=")
		p := fields[k]
		if !ok || p == nil || v == "" {
			return spec{}, fmt.Errorf("%q is not one of out, form, file, name, repo, workflow, trigger with a value", kv)
		}
		*p = v
	}
	for k, v := range map[string]string{"out": sp.out, "form": sp.form, "file": sp.file, "repo": sp.repo, "workflow": sp.workflow} {
		if v == "" {
			return spec{}, fmt.Errorf("%s is required", k)
		}
	}
	if sp.name == "" {
		sp.name = filepath.Base(sp.file)
	}
	return sp, nil
}

// sign makes the fixture sp names.
func sign(vs *sigstoretest.Sigstore, sp spec, at time.Time) ([]byte, error) {
	data, err := os.ReadFile(sp.file)
	if err != nil {
		return nil, err
	}
	id := sigstoretest.GitHub(sp.repo, sp.workflow, sp.trigger)
	switch sp.form {
	case "attestation", "provenance":
		sum := sha256.Sum256(data)
		sg, err := vs.Sign(id, sigstoretest.Statement(sigstoretest.PredicatePublish, sp.name, "sha256", sum[:]), at)
		if err != nil {
			return nil, err
		}
		att, err := sg.Attestation()
		if err != nil || sp.form == "attestation" {
			return att, err
		}
		pub, err := json.Marshal(map[string]any{"kind": "GitHub", "repository": sp.repo, "workflow": sp.workflow, "environment": nil})
		if err != nil {
			return nil, err
		}
		return sigstoretest.Provenance(sigstoretest.ProvenanceBundle{Publisher: pub, Attestations: []json.RawMessage{att}})
	case "bundle":
		sum := sha512.Sum512(data)
		sg, err := vs.Sign(id, sigstoretest.Statement(sigstoretest.PredicateSLSA, sp.name, "sha512", sum[:]), at)
		if err != nil {
			return nil, err
		}
		return sg.Bundle()
	}
	return nil, fmt.Errorf("form %q is not attestation, provenance or bundle", sp.form)
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
