package vuln

import (
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// Enforcement is the installation-wide `vulnerabilities.enforcement` (R-VULN-015).
type Enforcement string

// The enforcement modes.
const (
	// EnforceBlocks refuses downloads.
	EnforceBlocks Enforcement = "enforce"
	// EnforceReport refuses nothing: would-be blocks are counted and recorded with enforced false.
	EnforceReport Enforcement = "report"
)

// Policy is what the download path needs of the scanning for one repository: the repository member joined with the
// installation's enforcement mode, resolved for the repository's format. It is a value: repository.Repository carries it
// (Repository.VulnerabilityPolicy), read from the replica's snapshot, so a download costs no query for it (R-VULN-015).
type Policy struct {
	// Ecosystem is the OSV ecosystem of the repository's format; empty for a format without the adapter, which makes
	// the policy disabled.
	Ecosystem string
	// Enabled is true when the repository is scanned: its member says enabled, its format has the adapter and the
	// installation has vulnerabilities.enabled. A disabled policy blocks nothing and is the zero value's.
	Enabled bool
	// Enforcement is the installation's mode.
	Enforcement Enforcement
	// BlockMalicious and OnMissingData are the repository's members.
	BlockMalicious bool
	OnMissingData  OnMissingData
	// Covered is true when versions of the repository can be in scope of public advisories, as the repository's settings and
	// upstream alone say (R-VULN-010), and the installation imports the advisory data of its ecosystem (Imported). Only a covered
	// policy can be pending data: a repository whose versions are never evaluated (a remote whose upstream is not public, a local
	// one with matchPublicAdvisories never, an ecosystem whose data the installation does not import) is never refused for missing
	// data (R-VULN-015, Q-VULN-75, Q-VULN-344). The enforcer fills it; a policy built elsewhere leaves it false.
	Covered bool
	// ClaimFormat is the format of a repository whose versions' scope the namespace claims decide by name (a local repository
	// with matchPublicAdvisories auto, R-VULN-010): a claimed name is internal and needs no advisory data. Empty when the
	// repository alone decides. The enforcer fills it.
	ClaimFormat string
	// ClaimRepository is that repository's id: only a claim in effect there makes a name internal. 0 where ClaimFormat is empty.
	ClaimRepository int64
}

// Imports is the data the installation imports to check its versions (R-VULN-003, R-VULN-044, Q-VULN-344): the OSV ecosystems of
// vulnerabilities.sources.osv.ecosystems (config VulnerabilityOSV.EffectiveEcosystems) and the image scanning's database, which
// vulnerabilities.images.enabled switches. It is read once at the start: the one value the report, the gate and the evaluation of a
// replica decide by, so that they never disagree. The zero value is the configuration's default, every ecosystem and the database of
// images.
type Imports struct {
	ecosystems []string
	noImages   bool
}

// ImportsOf is the import of the OSV ecosystems (empty: every ecosystem) and, with images, of the image scanning's database.
func ImportsOf(ecosystems []string, images bool) Imports {
	return Imports{ecosystems: ecosystems, noImages: !images}
}

// Ecosystems are the OSV ecosystems imported; empty imports every ecosystem.
func (i Imports) Ecosystems() []string { return i.ecosystems }

// Images says whether the image scanning is on (vulnerabilities.images.enabled), which imports its database.
func (i Imports) Images() bool { return !i.noImages }

// Imported reports whether the installation imports the data the versions of the ecosystem are checked against: for images the image
// scanning's database (R-VULN-035), else the OSV source's advisory data of the ecosystem. A version of an ecosystem that is not imported
// is not covered: its data never comes, so the missing-data rule never holds it (R-VULN-015, Q-VULN-344).
func (i Imports) Imported(ecosystem string) bool {
	if ecosystem == advisory.EcosystemOCI {
		return i.Images()
	}
	return len(i.ecosystems) == 0 || slices.Contains(i.ecosystems, ecosystem)
}

// PolicyFor resolves the repository's member for its format's ecosystem and the installation's switches.
// installationEnabled is vulnerabilities.enabled, enforcement vulnerabilities.enforcement.
func PolicyFor(s Settings, ecosystem string, installationEnabled bool, enforcement Enforcement) Policy {
	return Policy{
		Ecosystem:      ecosystem,
		Enabled:        installationEnabled && s.Enabled && ecosystem != "",
		Enforcement:    enforcement,
		BlockMalicious: s.BlockMalicious,
		OnMissingData:  s.OnMissingData,
	}
}

// QueryEnforce is the `enforce` parameter of the lateral join of R-VULN-015: the join reads the blocking finding of the
// version while the repository is scanned. In the mode report it still reads it, so that the would-be block can be
// counted; [Verdict] applies the mode.
func (p Policy) QueryEnforce() bool { return p.Enabled }

// QueryBlockMalicious is the `block_malicious` parameter of the same join.
func (p Policy) QueryBlockMalicious() bool { return p.Enabled && p.BlockMalicious }

// BlockReasonOf applies the rule of R-VULN-015 to one finding: it blocks when its status is blocked (reason triage), or
// when it is open and of kind malicious while blockMalicious is on (reason malicious). A malicious finding that is
// blocked reports malicious while blockMalicious is on, as the join's ORDER BY prefers it. A dismissed or resolved
// finding never blocks. The API computes blocked and blockReason with this function, so the report and the download agree.
func (p Policy) BlockReasonOf(kind advisory.Kind, status Status) (BlockReason, bool) {
	if !p.Enabled || !status.Open() {
		return "", false
	}
	if kind == advisory.KindMalicious && p.BlockMalicious {
		return BlockMalicious, true
	}
	if status == StatusBlocked {
		return BlockTriage, true
	}
	return "", false
}

// BlockRow is the row of the lateral join of R-VULN-015, the finding that blocks the version in the repository. The zero
// value (no FindingID) is no row.
type BlockRow struct {
	FindingID  string
	AdvisoryID string
	Kind       advisory.Kind
	Status     Status
}

// Block is the verdict on one download.
type Block struct {
	// Reason is empty when nothing blocks.
	Reason BlockReason
	// FindingID and AdvisoryID name the blocking finding and its canonical advisory; empty for missing_data.
	FindingID  string
	AdvisoryID string
	// Missing is what a missing_data block is missing, and ScanError the code of R-VULN-034 of an image's failed scan; both empty for
	// every other reason.
	Missing   MissingCause
	ScanError string
	// RetrySoon says of a failed scan that is tried again (MissingImageScanRetried) that a quick attempt is left and is
	// minutes away (R-VULN-034).
	RetrySoon bool
	// Enforced is false in the mode report: the condition holds and nothing is refused.
	Enforced bool
	// Provisional is a remote miss's alone (Evaluator.EvaluateMiss): the version was compared under a name its file may replace, so the
	// answer stands only once the stored file was judged (formats/alpine.md Q-APK-11880).
	Provisional bool
	// Assumed is a remote miss's alone: a finding of the version its file name says blocks, and the file may state a later one
	// (formats/rpm.md Q-RPM-9830). Nothing is refused on it before the fetch; the stored file is judged.
	Assumed bool
	// Package and Version are a remote miss's alone: what the repository's row of the path names, "" where none was read: the version the
	// block is of, where the file's name says another or none.
	Package, Version string
}

// Active reports whether a blocking condition holds, enforced or not. The metrics and the audit event count it.
func (b Block) Active() bool { return b.Reason != "" }

// Refused reports whether the download is refused.
func (b Block) Refused() bool { return b.Reason != "" && b.Enforced }

// AwaitsScan reports whether the block is a missing-data block of an image that its scan ends (Q-VULN-3850): the refusal tells the client
// to try again, so what the scan reads has to be on its way. A terminal cause ends by an administrator's act, a package's by an import.
func (b Block) AwaitsScan() bool {
	return b.Reason == BlockMissingData && (b.Missing == MissingImageNotScanned || b.Missing == MissingImageScanRetried || b.Missing == MissingImageDatabase)
}

// Code is the problem code of the refusal (R-VULN-016): vulnerability_data_missing for missing_data, else
// vulnerability_blocked.
func (b Block) Code() string {
	if b.Reason == BlockMissingData {
		return errs.CodeVulnerabilityDataMissing
	}
	return errs.CodeVulnerabilityBlocked
}

// Verdict decides one download from the policy of the repository, the blocking row the item lookup returned (the zero
// BlockRow when none) and the state of the version's ecosystem (R-VULN-015):
//
//  1. a policy that is not Enabled blocks nothing;
//  2. a blocking row decides, with the reason [Policy.BlockReasonOf] gives;
//  3. else, with onMissingData block and an ecosystem whose data is not complete, the reason is missing_data (stale data
//     does not count as missing), missing the advisory data or, for images, the database; the gate of an image names the state of its
//     scan instead ([ImageMissingCause]);
//  4. in the mode report the verdict is returned with Enforced false.
//
// data is the state of Policy.Ecosystem as States answers it; the caller does not look it up for a version without a
// scanned format.
func Verdict(p Policy, row BlockRow, data advisory.DataState) Block {
	if !p.Enabled {
		return Block{}
	}
	enforced := p.Enforcement != EnforceReport
	if row.FindingID != "" {
		if reason, ok := p.BlockReasonOf(row.Kind, row.Status); ok {
			return Block{Reason: reason, FindingID: row.FindingID, AdvisoryID: row.AdvisoryID, Enforced: enforced}
		}
	}
	if p.OnMissingData == MissingBlock && !data.Complete {
		return Block{Reason: BlockMissingData, Missing: dataCause(p.Ecosystem), Enforced: enforced}
	}
	return Block{}
}
