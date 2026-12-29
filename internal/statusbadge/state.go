package statusbadge

import "strconv"

// Check is what a badge shows the state of (R-VULN-055, R-MAL-043, R-SIG-079).
type Check string

// The checks, as the badge's address names them.
const (
	CheckVulnerabilities Check = "vulnerabilities"
	CheckMalware         Check = "malware"
	CheckSignature       Check = "signature"
)

// Checks are the checks in the order the address and the documentation list them.
func Checks() []Check { return []Check{CheckVulnerabilities, CheckMalware, CheckSignature} }

// Valid reports whether c is a check.
func (c Check) Valid() bool {
	return c == CheckVulnerabilities || c == CheckMalware || c == CheckSignature
}

// Tone is the colour of a state's symbol, the tone the web gives the state: green for a positive status only, never alone.
type Tone string

// The tones.
const (
	ToneOK   Tone = "ok"
	ToneWarn Tone = "warn"
	ToneBad  Tone = "bad"
	ToneText Tone = "text"
)

// State is what a badge says, and all it says: the check, the crest of a grade or the glyph of a state in its tone (or no symbol), and
// the words. It names no image, tag or repository, so two packages in the same state have the same picture, byte for byte. It is
// comparable: a picture is kept by its state.
type State struct {
	Check Check
	// Grade is the crest's letter of the vulnerabilities (S, A to E, N/A); empty for the other checks.
	Grade string
	// Glyph is the icon font's glyph of the state and Tone its colour; empty for a state the product draws no symbol for.
	Glyph string
	Tone  Tone
	// Words are the message.
	Words string
}

// Found reports whether the state is the one every refusal answers (NotFound).
func (s State) Found() bool { return s.Words != looks.NotFound }

// NotFound is the state of an address that names nothing an anonymous visitor may read: an unknown repository or package, one that is not
// public, one an exposure rule hides, an endpoint that is closed to anonymous callers. Neutral, without a symbol, the same for all.
func NotFound(c Check) State { return State{Check: c, Words: looks.NotFound} }

// Counts are the open findings of a grade by severity (VulnerabilityGrade.open).
type Counts struct {
	Critical, High, Medium, Low, None, Unknown int
}

// The kinds of an end of life that caps a grade (VulnerabilityGrade.endOfLife.kind, R-VULN-038).
const (
	EndOfLifeOS      = "os"
	EndOfLifeRuntime = "runtime"
)

// Grade is the vulnerabilities' state of a version as an anonymous caller reads it (VulnerabilityGrade): the server's grade, the open
// findings, the kind of the end of life that caps it (VulnerabilityGrade.endOfLife.kind: "os" for an image's operating system, "runtime"
// for a package's runtime, "" for none) and the public state of the check.
type Grade struct {
	Letter    string
	Open      Counts
	EndOfLife string
	State     string
}

// Vulnerabilities is the badge of a grade: the crest of its letter and the words of grade-words.ts gradeText ("E · 13 Critical",
// "C · OS end of life", "C · runtime end of life", "S · no known vulnerabilities", and for N/A the word of its public state, "N/A · Not checked yet").
func Vulnerabilities(g Grade) State {
	return State{Check: CheckVulnerabilities, Grade: g.Letter, Words: g.Letter + " · " + basisText(g)}
}

// basisText is gradeBasisText of grade-words.ts: the count that decides the grade and what it counts, or the words of S, of a C made by
// the end of life, of N/A.
func basisText(g Grade) string {
	c := g.Open
	low := c.Low + c.None + c.Unknown
	switch g.Letter {
	case "E", "D":
		return strconv.Itoa(c.Critical) + " " + looks.Grade.Critical
	case "C":
		if g.EndOfLife != "" && c.High == 0 && c.Critical == 0 {
			if g.EndOfLife == EndOfLifeRuntime {
				return looks.Grade.RuntimeEol
			}
			return looks.Grade.Eosl
		}
		return strconv.Itoa(c.High) + " " + looks.Grade.High
	case "B":
		if c.Medium > 0 {
			return strconv.Itoa(c.Medium) + " " + looks.Grade.Medium
		}
		return strconv.Itoa(low) + " " + lowWord(c)
	case "A":
		return strconv.Itoa(low) + " " + lowWord(c)
	case "S":
		return looks.Grade.Clean
	}
	return checkWord(g.State)
}

// lowWord is what the Low, None and Unknown findings are called: Low, Unknown, or both.
func lowWord(c Counts) string {
	low := c.Low+c.None > 0
	switch {
	case low && c.Unknown > 0:
		return looks.Grade.LowOrUnknown
	case c.Unknown > 0:
		return looks.Grade.Unknown
	}
	return looks.Grade.Low
}

// checkWord is the word of a check's public state (checkWord of grade-words.ts for the states an anonymous caller is told, Q-VULN-280):
// the caller passes the state as the anonymous answer carries it, so a badge never names a cause of the installation. Any other state
// reads as the web's default does, Not scanned.
func checkWord(state string) string {
	if w, ok := looks.Grade.States[state]; ok {
		return w
	}
	return looks.Grade.States["format_not_scanned"]
}

// Malware is the malware member of a unit as an anonymous caller reads it (MalwareSummary, MalwareStatus): the state of its worst part
// (pending, clean, infected, unscannable, failed), how many parts it has (1 for a file), whether a release decides it, and the class of a
// clean check ("" where none is known; at a Bastion AgeBySignatures).
type Malware struct {
	State    string
	Files    int
	Released bool
	Age      string
}

// MalwareScan is the badge of a malware member: the state, word, glyph and tone of malware-mark.ts malwareMarkLook. A unit that waits says
// Unchecked with the hourglass whatever it waits for: the web's link_off and cloud_off say what the installation lacks, which a badge
// does not tell a foreign page (Q-MAL-140).
func MalwareScan(m Malware) State {
	return lookOf(CheckMalware, looks.Malware, malwareKey(m))
}

// malwareKey is the row of looks.json a member reads as (malwareMarkState of malware-mark.ts, then the class of a clean check).
func malwareKey(m Malware) string {
	switch {
	case m.Released:
		return "released"
	case m.Files == 0:
		return "unchecked"
	}
	switch m.State {
	case "clean":
		if m.Age == "" {
			return "checked"
		}
		return "checked-" + m.Age
	case "infected":
		return "malware"
	case "unscannable", "failed":
		return "not-checkable"
	}
	return "unchecked"
}

// Signature is the badge of a version's signature state and, for untrusted, its reason (SignatureStatus.state and untrustedReason): the
// badge words, glyph and tone of signature-words.ts signatureBadge, and No signature without a symbol where the product draws none.
func Signature(state, untrustedReason string) State {
	return lookOf(CheckSignature, looks.Signature, signatureKey(state, untrustedReason))
}

// signatureKey is the row of looks.json a signature state reads as: a blocked signer and an expired signature have one of their own
// (Q-SIG-8370).
func signatureKey(state, untrustedReason string) string {
	if state == "untrusted" && (untrustedReason == "signer_blocked" || untrustedReason == "expired") {
		return state + "-" + untrustedReason
	}
	return state
}

// lookOf is the row of a state, the last row (no symbol) for a state the table does not name.
func lookOf(c Check, rows []lookRow, state string) State {
	row := rows[len(rows)-1]
	for _, r := range rows {
		if r.State == state {
			row = r
			break
		}
	}
	if c == CheckMalware && row.State != state {
		row = rowNamed(rows, "unchecked")
	}
	return State{Check: c, Glyph: row.Glyph, Tone: row.Tone, Words: row.Words}
}

// rowNamed is the row of a state.
func rowNamed(rows []lookRow, state string) lookRow {
	for _, r := range rows {
		if r.State == state {
			return r
		}
	}
	return lookRow{}
}

// Label is the check's name on the badge's left field.
func (c Check) Label() string { return looks.Labels[c] }
