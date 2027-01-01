import { sigstoreEntry } from '../../api/testing/fakes-signatures';
import { entrySentence, receiptIntegrityWords, receiptVulnerabilityWords, unsupportedWords } from './signature-words';

/** A signature the check did not accept, for one reason of the closed list (R-SIG-006). */
const refused = (state: 'unsupported' | 'malformed', reason: string | null) =>
  sigstoreEntry({ scheme: 'gem-x509', state, reason, trust: null, ...(reason === 'publisher_unknown' ? { publisher: { kind: 'ActiveState' } } : {}) });

/** Every pair of state and reason a check that did not accept a signature ends in, with the words of the artifact's state. */
const REFUSED: readonly (readonly ['unsupported' | 'malformed', string | null, string])[] = [
  ['unsupported', null, 'Scheme not supported'],
  ['unsupported', 'scheme_unknown', 'Scheme not supported'],
  ['unsupported', 'version_unsupported', 'Not verified: unknown version'],
  ['unsupported', 'limits_exceeded', 'Not verified: too large'],
  ['unsupported', 'weak_algorithm', 'Weak signature algorithm'],
  ['unsupported', 'content_uncovered', 'Not verified: files without a signature'],
  ['unsupported', 'publisher_unknown', 'Publisher not compared'],
  ['malformed', 'limits_exceeded', 'Not verified: too large'],
  ['malformed', 'content_unreadable', 'Signature could not be read'],
];

describe('What a signature that was not accepted reads as (R-SIG-009, R-SIG-035)', () => {
  it('R-SIG-009 blames the scheme only where Quader does not read it, at the artifact and at the signature', () => {
    for (const [state, reason, word] of REFUSED) {
      const at = `${state} ${reason}`;
      const e = refused(state, reason);
      const words = unsupportedWords([e]);
      expect(words.word, at).toBe(word);
      if (reason === null || reason === 'scheme_unknown') {
        expect(entrySentence(e), at).toBe('Scheme not supported.');
        continue;
      }
      expect(words.sentence, at).not.toContain('scheme Quader does not read');
      expect(entrySentence(e), at).not.toContain('Scheme not supported');
    }
  });

  it('R-SIG-035 names a bound of Quader and an unread version at the signature, and keeps a mix of reasons general', () => {
    for (const state of ['unsupported', 'malformed'] as const) {
      expect(entrySentence(refused(state, 'limits_exceeded'))).toBe('Not checked: the signature, or the artifact it signs, is larger than Quader reads.');
    }
    const version = refused('unsupported', 'version_unsupported');
    expect(entrySentence(version)).toBe('Not checked: a version of the scheme that Quader does not read.');
    expect(unsupportedWords([version, refused('unsupported', 'limits_exceeded')]).word).toBe('Scheme not supported');
  });

  it('R-SIG-051 a receipt says that a signature was not accepted, without a reason, which its statement does not hold', () => {
    expect(receiptIntegrityWords('unsupported')).toBe('not accepted');
  });

  it('R-SIG-051 a receipt of an image in which the scan found no package says so, not that nothing was open', () => {
    const counts = { critical: 0, high: 0, medium: 0, low: 0, unknown: 0 };
    expect(receiptVulnerabilityWords({ state: 'evaluated', grade: 'N/A', counts })).toBe('No packages found');
    expect(receiptVulnerabilityWords({ state: 'evaluated', grade: 'S', counts })).toBe('Grade S, no open finding');
  });
});
