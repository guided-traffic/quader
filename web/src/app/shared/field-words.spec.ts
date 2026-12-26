import { describe, expect, it } from 'vitest';
import { FieldProblem } from '../api/problem';
import { fieldMessage } from './field-errors';
import { knownReasons, reasonWords } from './field-words';

const DETAIL = 'an English sentence of the server';
const problem = (p: Partial<FieldProblem>): FieldProblem => ({ pointer: '/x', code: 'invalid_value', detail: DETAIL, ...p });

describe('The words of a refused field (R-UI-044)', () => {
  it('R-UI-044 R-API-009 says each worded code from its members and never shows the English detail', () => {
    const cases: [Partial<FieldProblem>, string][] = [
      [{ code: 'required' }, 'Fill in this field.'],
      [{ code: 'duplicate' }, 'This value is there already. Remove the second one.'],
      [{ code: 'not_one_of', allowed: ['private', 'internal', 'public'] }, 'Choose one of these values: private, internal, public.'],
      [{ code: 'not_one_of', allowed: ['a', 'b', 'c', 'd', 'e', 'f', 'g'] }, 'Choose one of the values offered.'],
      [{ code: 'out_of_range', min: 1, max: 64, unit: 'characters' }, 'Enter 1 to 64\u00a0characters.'],
      [{ code: 'out_of_range', max: 1, unit: 'entries' }, 'Enter at most 1\u00a0entry.'],
      [{ code: 'out_of_range', min: 1048576, unit: 'bytes' }, 'Enter at least 1.0\u00a0MiB.'],
      [{ code: 'out_of_range', min: 1048576, max: 1099511627776, unit: 'bytes' }, 'Enter 1.0\u00a0MiB to 1.0\u00a0TiB.'],
      [{ code: 'out_of_range', min: 1, max: 1000000, unit: 'number' }, 'Enter a number from 1 to 1,000,000.'],
      [{ code: 'out_of_range', max: 100, unit: 'percent' }, 'Enter at most 100\u00a0%.'],
      [{ code: 'invalid_value', reason: 'url' }, 'Enter a full address that starts with https:// or http://.'],
      [{ code: 'invalid_value', reason: 'expired' }, 'This has expired. Use one that is still valid.'],
      [
        { code: 'invalid_value', reason: 'expired', names: ['Vendor 2020 <keys@example.com>'] },
        "This key has expired: Vendor 2020 <keys@example.com>. Paste the distribution's current key: a distribution often publishes the same key again with a later expiry.",
      ],
      [
        { code: 'invalid_value', reason: 'expired', names: ['Vendor 2020', 'Vendor 2022'] },
        "These keys have expired: Vendor 2020, Vendor 2022. Paste the distribution's current key: a distribution often publishes the same key again with a later expiry.",
      ],
      [
        { pointer: '/rpm/upstreamKeys', code: 'invalid_value', reason: 'expired', names: ['Vendor 2020'] },
        `This key has expired: Vendor 2020. Paste the distribution's current key: a distribution often publishes the same key again with a later expiry. For an archive that no longer changes, switch on “Accept signatures of expired keys” in the advanced settings.`,
      ],
      [{ code: 'invalid_value', reason: 'signing_validity' }, 'The certificate is not valid now.'],
    ];
    for (const [p, want] of cases) {
      const said = fieldMessage(problem(p));
      expect(said, JSON.stringify(p)).toBe(want);
      expect(said).not.toContain(DETAIL);
    }
  });

  it('R-UI-044 a code or a reason the screen does not know is a translated sentence, never the server detail', () => {
    // A server newer than the screen may send a code or a reason the screen's types do not name yet.
    const unknown = [{ code: 'some_new_code' }, { code: 'invalid_value', reason: 'a_new_reason' }] as unknown as Partial<FieldProblem>[];
    for (const p of [...unknown, { code: 'invalid_value' }, { code: 'out_of_range' }] as Partial<FieldProblem>[]) {
      expect(fieldMessage(problem(p))).toBe('This value is not accepted. Check it and try again.');
    }
  });

  it('R-UI-044 has words for each reason of the API, each its own', () => {
    // The German of each is held by `make web-i18n-check`, which refuses a unit without its target: loading the whole German file here
    // would cost the test 1.5 s.
    const words = knownReasons().map((r) => reasonWords(r));
    expect(words.every((w) => !!w)).toBe(true);
    expect(new Set(words).size).toBe(words.length);
  });
});
