package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/anchore/clio"
	"github.com/anchore/grype/cmd/grype/cli/options"
	"github.com/anchore/grype/grype"
	v6 "github.com/anchore/grype/grype/db/v6"
	v6dist "github.com/anchore/grype/grype/db/v6/distribution"
	v6inst "github.com/anchore/grype/grype/db/v6/installation"
	"github.com/anchore/grype/grype/distro"
	"github.com/anchore/grype/grype/match"
	"github.com/anchore/grype/grype/matcher"
	"github.com/anchore/grype/grype/matcher/dotnet"
	"github.com/anchore/grype/grype/matcher/dpkg"
	"github.com/anchore/grype/grype/matcher/golang"
	"github.com/anchore/grype/grype/matcher/hex"
	"github.com/anchore/grype/grype/matcher/java"
	"github.com/anchore/grype/grype/matcher/javascript"
	"github.com/anchore/grype/grype/matcher/python"
	"github.com/anchore/grype/grype/matcher/rpm"
	"github.com/anchore/grype/grype/matcher/ruby"
	"github.com/anchore/grype/grype/matcher/rust"
	"github.com/anchore/grype/grype/matcher/stock"
	"github.com/anchore/grype/grype/pkg"
	jsonpresenter "github.com/anchore/grype/grype/presenter/json"
	"github.com/anchore/grype/grype/presenter/models"
	"github.com/anchore/grype/grype/vulnerability"
	"github.com/anchore/syft/syft"
	syftPkg "github.com/anchore/syft/syft/pkg"
)

// The detector (ADR-371): Grype opens its database by hashing the whole file, about 3.8 GB, in every process (measured 7 to 13 s,
// R-VULN-046), so the scanner keeps one detector per database open and sends it the detections one at a time. Each line of the standard
// input is one request; each line of the standard output one answer. The first line the detector writes says whether the database opened.

// detectRequest is one detection: the stored analysis, where the report goes, and the distribution the analysis's operating-system
// component names, which is always passed, so a document whose package URLs carry no distribution is still matched (R-VULN-057).
type detectRequest struct {
	SBOM   string `json:"sbom"`
	Out    string `json:"out"`
	Distro string `json:"distro,omitempty"`
}

// detectAnswer is one line of the detector: Ready with the database's facts once it is open, or OK with what the detection found out
// about the distribution, or Error.
type detectAnswer struct {
	Ready  bool   `json:"ready,omitempty"`
	Built  string `json:"built,omitempty"`
	Schema string `json:"schema,omitempty"`
	OK     bool   `json:"ok,omitempty"`
	// DistroCovered is false when the request named a distribution the database holds no record of: no package of it can match, so the
	// absence of findings proves nothing (R-VULN-057). DistroEOL is true when the database dates the distribution's end of life in the past.
	DistroCovered *bool  `json:"distroCovered,omitempty"`
	DistroEOL     bool   `json:"distroEol,omitempty"`
	Error         string `json:"error,omitempty"`
}

func schemaVersion() string {
	return fmt.Sprintf("v%d.%d.%d", v6.ModelVersion, v6.Revision, v6.Addition)
}

func identification() clio.Identification {
	return clio.Identification{Name: "grype", Version: versions().Grype}
}

// openDatabase opens the database below root (<root>/6/vulnerability.db) as Grype's own command does, without an update, an update check
// or an age limit: Quader decides when a database is stale (vulnerabilities.stale_after).
func openDatabase(root string) (v6.Reader, vulnerability.Provider, *vulnerability.ProviderStatus, error) {
	dist := v6dist.DefaultConfig()
	dist.ID = identification()
	dist.LatestURL = "" // never fetched: the update is off
	dist.RequireUpdateCheck = false
	client, err := v6dist.NewClient(dist)
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := v6inst.NewCurator(v6inst.Config{DBRootDir: root, ValidateAge: false, ValidateChecksum: false}, client)
	if err != nil {
		return nil, nil, nil, err
	}
	status := c.Status()
	if status.Error != nil {
		return nil, nil, nil, status.Error
	}
	rdr, err := c.Reader()
	if err != nil {
		return nil, nil, nil, err
	}
	return rdr, v6.NewVulnerabilityProvider(rdr), &status, nil
}

func detectCommand(args []string, stdin io.Reader, stdout io.Writer) error {
	f, err := flagValues(args, "db")
	if err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	if err := notDumpable(); err != nil {
		_ = enc.Encode(detectAnswer{Error: "the detector cannot make itself not dumpable: " + err.Error()})
		return err
	}
	rdr, vp, status, err := openDatabase(f["db"])
	if err != nil {
		_ = enc.Encode(detectAnswer{Error: "the database does not open: " + err.Error()})
		return err
	}
	defer func() { _ = vp.Close() }()
	if err := enc.Encode(detectAnswer{Ready: true, Built: status.Built.UTC().Format(time.RFC3339), Schema: status.SchemaVersion}); err != nil {
		return err
	}
	d := detector{rdr: rdr, vp: vp, status: status, opts: options.DefaultGrype(identification())}
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 64<<10), 64<<10)
	for sc.Scan() {
		var req detectRequest
		ans := detectAnswer{OK: true}
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil || req.SBOM == "" || req.Out == "" {
			ans = detectAnswer{Error: "the request is no detection"}
		} else if facts, err := d.detect(context.Background(), req); err != nil {
			ans = detectAnswer{Error: err.Error()}
		} else {
			ans.DistroCovered, ans.DistroEOL = facts.covered, facts.eol
		}
		if err := enc.Encode(ans); err != nil {
			return err
		}
	}
	return sc.Err()
}

type detector struct {
	rdr    v6.Reader
	vp     vulnerability.Provider
	status *vulnerability.ProviderStatus
	opts   *options.Grype
}

// ignoreKernelHeaders are Grype's own defaults: the headers of a kernel are not the kernel (its command adds them unless told otherwise).
var ignoreKernelHeaders = []match.IgnoreRule{
	{Package: match.IgnoreRulePackage{Name: "kernel-headers", UpstreamName: "kernel", Type: string(syftPkg.RpmPkg)}, MatchType: match.ExactIndirectMatch},
	{Package: match.IgnoreRulePackage{Name: "linux(-.*)?-headers-.*", UpstreamName: "linux.*", Type: string(syftPkg.DebPkg)}, MatchType: match.ExactIndirectMatch},
	{Package: match.IgnoreRulePackage{Name: "linux-libc-dev", UpstreamName: "linux", Type: string(syftPkg.DebPkg)}, MatchType: match.ExactIndirectMatch},
}

// distroFacts is what a detection found out about the distribution the request named.
type distroFacts struct {
	covered *bool
	eol     bool
}

// detect matches one stored analysis and writes Grype's JSON report. The identifiers are normalized to the CVE where Grype knows one
// (its option --by-cve), so a finding keeps its advisory when an installation switches between the tools (R-VULN-057).
func (d detector) detect(ctx context.Context, req detectRequest) (distroFacts, error) {
	var facts distroFacts
	packages, pctx, s, err := pkg.Provide("sbom:"+req.SBOM, d.providerConfig(req.Distro))
	if err != nil {
		return facts, fmt.Errorf("the analysis does not read: %w", err)
	}
	if req.Distro != "" && pctx.Distro != nil {
		facts = d.distroFacts(pctx.Distro)
	}
	m := grype.VulnerabilityMatcher{
		VulnerabilityProvider: d.vp,
		IgnoreRules:           ignoreKernelHeaders,
		NormalizeByCVE:        true,
		Matchers:              matcher.NewDefaultMatchers(d.matcherConfig()),
	}
	remaining, ignored, err := m.FindMatchesContext(ctx, packages, pctx)
	if err != nil {
		return facts, fmt.Errorf("the matching: %w", err)
	}
	doc, err := models.NewDocument(identification(), packages, pctx, *remaining, ignored, d.vp, nil, d.dbInfo(),
		models.SortStrategy(d.opts.SortBy.Criteria), false, nil)
	if err != nil {
		return facts, fmt.Errorf("the report: %w", err)
	}
	out, err := os.OpenFile(req.Out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return facts, err
	}
	err = jsonpresenter.NewPresenter(models.PresenterConfig{ID: identification(), Document: doc, SBOM: s}).Present(out)
	return facts, errors.Join(err, out.Close())
}

// distroFacts asks the database whether it holds the distribution, as the matchers ask it (aliases and the fallback to the major version
// included), and whether its end of life has passed (exactly that release, as Grype's own warning reads it).
func (d detector) distroFacts(dist *distro.Distro) distroFacts {
	spec := v6.OSSpecifier{
		Name: dist.Name(), MajorVersion: dist.MajorVersion(), MinorVersion: dist.MinorVersion(),
		RemainingVersion: dist.RemainingVersion(), LabelVersion: dist.LabelVersion(),
	}
	oses, err := d.rdr.GetOperatingSystems(spec)
	covered := err == nil && len(oses) > 0
	facts := distroFacts{covered: &covered}
	if eol, ok := d.vp.(interface {
		GetOperatingSystemEOL(*distro.Distro) (*time.Time, *time.Time, error)
	}); ok {
		if end, _, err := eol.GetOperatingSystemEOL(dist); err == nil && end != nil && end.Before(time.Now()) {
			facts.eol = true
		}
	}
	return facts
}

func (d detector) dbInfo() any {
	return struct {
		Status *vulnerability.ProviderStatus `json:"status"`
	}{Status: d.status}
}

// providerConfig is Grype's own for an SBOM, with the distribution as an override when the analysis names one.
func (d detector) providerConfig(hint string) pkg.ProviderConfig {
	var override *distro.Distro
	if hint != "" {
		name, version := distro.ParseDistroString(hint)
		override = distro.NewFromNameVersion(name, version)
	}
	return pkg.ProviderConfig{
		SyftProviderConfig: pkg.SyftProviderConfig{SBOMOptions: syft.DefaultCreateSBOMConfig()},
		SynthesisConfig: pkg.SynthesisConfig{
			GenerateMissingCPEs: d.opts.GenerateMissingCPEs,
			Distro:              pkg.DistroConfig{Override: override, FixChannels: distro.DefaultFixChannels()},
		},
	}
}

// matcherConfig maps the defaults of Grype's command onto the matchers, as its command does.
func (d detector) matcherConfig() matcher.Config {
	o := d.opts.Match
	return matcher.Config{
		Java:       java.MatcherConfig{ExternalSearchConfig: d.opts.ExternalSources.ToJavaMatcherConfig(), UseCPEs: o.Java.UseCPEs},
		Ruby:       ruby.MatcherConfig(o.Ruby),
		Python:     python.MatcherConfig(o.Python),
		Dotnet:     dotnet.MatcherConfig(o.Dotnet),
		Javascript: javascript.MatcherConfig(o.Javascript),
		Golang: golang.MatcherConfig{
			UseCPEs: o.Golang.UseCPEs, AlwaysUseCPEForStdlib: o.Golang.AlwaysUseCPEForStdlib,
			AllowMainModulePseudoVersionComparison: o.Golang.AllowMainModulePseudoVersionComparison,
		},
		Rust:  rust.MatcherConfig(o.Rust),
		Hex:   hex.MatcherConfig(o.Hex),
		Stock: stock.MatcherConfig(o.Stock),
		Dpkg:  dpkg.MatcherConfig{MissingEpochStrategy: o.Dpkg.MissingEpochStrategy, UseCPEsForEOL: o.Dpkg.UseCPEsForEOL, UseCPEs: o.Dpkg.UseCPEs},
		Rpm:   rpm.MatcherConfig{MissingEpochStrategy: o.Rpm.MissingEpochStrategy, UseCPEsForEOL: o.Rpm.UseCPEsForEOL, UseCPEs: o.Rpm.UseCPEs},
	}
}

// importCommand imports an archive as Grype's own `grype db import` does: unpack, build the indexes, write import.json, and move the
// database to <root>/6. The loader of the kind grype-db has checked the archive's SHA-256 before (R-VULN-049).
func importCommand(args []string) error {
	f, err := flagValues(args, "archive", "db")
	if err != nil {
		return err
	}
	dist := v6dist.DefaultConfig()
	dist.ID = identification()
	dist.LatestURL = ""
	client, err := v6dist.NewClient(dist)
	if err != nil {
		return err
	}
	c, err := v6inst.NewCurator(v6inst.Config{DBRootDir: f["db"]}, client)
	if err != nil {
		return err
	}
	if err := c.Import(f["archive"]); err != nil {
		return err
	}
	// The imported database opens as a detection opens it, and its facts are the one line of the output: what the loader records of it.
	status := c.Status()
	if status.Error != nil {
		return status.Error
	}
	return json.NewEncoder(os.Stdout).Encode(detectAnswer{Ready: true, Built: status.Built.UTC().Format(time.RFC3339), Schema: status.SchemaVersion})
}
