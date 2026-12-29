import looksTable from '../../../../internal/statusbadge/looks.json';
import gradeTable from './vulnerability/grade-text.cases.json';
import { MalwareAge, MalwareState } from '../api/malware-api';
import { malwareSummary } from '../api/testing/fakes-malware';
import { sampleEndOfLife, sampleGrade } from '../api/testing/fakes-vulnerabilities';
import { SignatureBadgeState, SignatureUntrustedReason } from '../api/signatures-api';
import { VulnerabilityGrade, VulnerabilitySeverityCounts } from '../api/vulnerabilities-api';
import { signatureBadge } from '../views/signatures/signature-words';
import { malwareMarkLook } from './malware/malware-mark';
import { gradeText } from './vulnerability/grade-words';

/*
 * The status badges of the main installation and the Bastion are drawn in Go (internal/statusbadge) from a table of words and symbols,
 * looks.json. This spec holds that table to the web's own functions: a word, a glyph or a tone changed here fails until the badge
 * follows (R-VULN-055, R-MAL-043, R-SIG-079), but for the malware scan's words, which keep the owner's approved sheet (below). The Go
 * tests hold the same table to the translation source.
 */

interface LookRow {
  readonly state: string;
  readonly words: string;
  readonly glyph: string;
  readonly tone: 'ok' | 'warn' | 'bad' | 'text';
}

const looks = looksTable as unknown as { malware: LookRow[]; signature: LookRow[] };

interface GradeCase {
  readonly grade: VulnerabilityGrade['grade'];
  readonly open: Partial<VulnerabilitySeverityCounts>;
  readonly endOfLife: '' | 'os' | 'runtime';
  readonly state: VulnerabilityGrade['state'];
  readonly text: string;
}

const gradeCases = gradeTable.cases as unknown as GradeCase[];

/** The member of a unit in the state a row of the table names. */
function memberOf(state: string) {
  const clean = (age: MalwareAge | null) => malwareSummary({ state: 'clean', age });
  switch (state) {
    case 'checked-current':
    case 'checked-older':
    case 'checked-due':
    case 'checked-overdue':
      return clean(state.slice('checked-'.length) as MalwareAge);
    case 'checked':
      return clean(null);
    case 'malware':
      return malwareSummary({ state: 'infected' as MalwareState });
    case 'not-checkable':
      return malwareSummary({ state: 'failed' as MalwareState });
    case 'released':
      return malwareSummary({ state: 'infected' as MalwareState, released: true });
    default:
      return malwareSummary({ state: 'pending' as MalwareState, age: null, waiting: null });
  }
}

describe('The status badges speak as the web does (R-VULN-055)', () => {
  it.each(gradeCases.map((c) => [c.text, c] as const))('R-VULN-055 R-VULN-038 the grade reads %s', (_, c) => {
    // The screen keeps a count with its word by a no-break space (R-UI-045); the badge is one drawn line that never breaks.
    expect(gradeText(sampleGrade(c.grade, c.open, { ...(c.endOfLife ? sampleEndOfLife(c.endOfLife) : {}), state: c.state })).replaceAll('\u00a0', ' ')).toBe(c.text);
  });

  // The malware scan's badge draws the state's glyph and tone of the mark. Its words are the short ones of the sheet the owner approved
  // on 2026-12-01 beside the label "Malware scan", which names the subject; the mark of a list and a page names it itself ("No malware",
  // the owner's "Option A" of 2026-12-06, Q-UI-1708), and the badge keeps its approved words (render_test.go holds them byte for byte).
  it.each(looks.malware.map((r) => [r.state, r] as const))('R-MAL-043 R-UI-255 the malware scan in the state %s', (_, r) => {
    const look = malwareMarkLook(memberOf(r.state));
    expect({ glyph: look.glyph, tone: look.tone || 'text' }).toEqual({ glyph: r.glyph, tone: r.tone });
  });

  it.each(looks.signature.map((r) => [r.state, r] as const))('R-SIG-079 R-SIG-009 the signature in the state %s', (_, r) => {
    // A row of an untrusted state with a reason of its own is named by both (state.go signatureKey, Q-SIG-8370).
    const [state, reason] = r.state.split('-') as [SignatureBadgeState, SignatureUntrustedReason?];
    const badge = signatureBadge(state === 'none' ? null : state, reason);
    if (r.state === 'none') {
      expect(badge).toBeNull();
      expect(r.glyph).toBe('');
      return;
    }
    expect({ words: badge!.words, glyph: badge!.icon, tone: badge!.tone === 'neutral' ? 'text' : badge!.tone }).toEqual({
      words: r.words,
      glyph: r.glyph,
      tone: r.tone,
    });
  });
});
