import { SignatureAnchor } from '../../api/signatures-api';
import { signatureAnchor } from '../../api/testing/fakes-signatures';
import { expectAccessible, renderScreen, text } from '../../testing/screen';
import { anchorExpiry, expiredAnchorTip, expiredMembersText, expiredMembersTip } from './anchor-expiry';
import { AnchorTable } from './anchor-table';

/** An anchor whose members end at `ends`; null has no expiry. */
const holding = (ends: readonly (string | null)[], over: Partial<SignatureAnchor> = {}): SignatureAnchor =>
  signatureAnchor({ fingerprints: ends.map((notAfter, i) => ({ kind: 'sha256', value: String(i).padEnd(64, '0'), subject: `CN=Signer ${i}, O=Example`, ...(notAfter ? { notAfter } : {}) })), ...over });

describe('The expiry of a trust anchor (R-SIG-036)', () => {
  const now = Date.parse('2026-12-26T12:00:00Z');

  it.each([
    ['one valid member without an expiry', [null], { at: null, allExpired: false, expired: 0, members: 1 }],
    ['one valid member with a date', ['2031-01-01T00:00:00Z'], { at: '2031-01-01T00:00:00Z', allExpired: false, expired: 0, members: 1 }],
    ['one expired member', ['2025-01-01T00:00:00Z'], { at: '2025-01-01T00:00:00Z', allExpired: true, expired: 1, members: 1 }],
    ['one expired and one valid without an expiry, as npm\'s keys', ['2025-01-29T00:00:00Z', null], { at: null, allExpired: false, expired: 1, members: 2 }],
    [
      'two expired and one valid with a date, as nuget.org\'s certificates',
      ['2021-04-14T12:00:00Z', '2024-05-07T23:59:59Z', '2027-05-18T23:59:59Z'],
      { at: '2027-05-18T23:59:59Z', allExpired: false, expired: 2, members: 3 },
    ],
    ['every member expired: the last expiry', ['2024-05-07T00:00:00Z', '2025-05-07T00:00:00Z', '2021-04-14T00:00:00Z'], { at: '2025-05-07T00:00:00Z', allExpired: true, expired: 3, members: 3 }],
    ['valid members of different dates: the next', ['2031-01-01T00:00:00Z', '2027-05-18T00:00:00Z', null], { at: '2027-05-18T00:00:00Z', allExpired: false, expired: 0, members: 3 }],
    ['no member with an expiry', [null, null], { at: null, allExpired: false, expired: 0, members: 2 }],
    ['no member told', [], { at: null, allExpired: false, expired: 0, members: 0 }],
  ])('R-SIG-036 %s', (_, ends, want) => {
    expect(anchorExpiry(holding(ends), now)).toEqual(want);
  });

  it('R-UI-045 R-UI-300 the sentences name the members by the anchor\'s kind, in the form of their number', () => {
    const e = (expired: number, members: number) => ({ at: null, allExpired: false, expired, members });
    expect(expiredMembersText(e(1, 2))).toBe('1 of 2 expired, kept for older signatures');
    expect(expiredMembersTip('public-key', e(1, 2))).toBe('1 of 2\u00a0keys has expired. It is kept so that older signatures still verify.');
    expect(expiredMembersTip('openpgp', e(2, 3))).toBe('2 of 3\u00a0keys have expired. They are kept so that older signatures still verify.');
    expect(expiredMembersTip('ca', e(1, 3))).toBe('1 of 3\u00a0certificates has expired. It is kept so that older signatures still verify.');
    expect(expiredMembersTip('ca', e(2, 3))).toBe('2 of 3\u00a0certificates have expired. They are kept so that older signatures still verify.');
    expect(expiredAnchorTip(holding([]))).toBe('This anchor has expired: it verifies no signature made since.');
    expect(expiredAnchorTip(holding([], { ca: { certificates: '…', use: 'timestamping' } }))).toBe('This anchor has expired: it confirms no timestamp made since.');
  });

  it('R-SIG-036 R-UI-300 the table warns only of an anchor whose every member has expired; the others say how many are kept; passes axe', async () => {
    const past = '2021-04-14T12:00:00Z';
    const ahead = '2199-01-01T00:00:00Z';
    const { root } = await renderScreen(AnchorTable, {
      inputs: {
        caption: 'Trust anchors',
        anchors: [
          holding([past, past, ahead], { id: 1, title: 'Mixed with a date' }),
          holding([past, null], { id: 2, title: 'Mixed without a date', kind: 'public-key', ca: undefined }),
          holding([ahead], { id: 3, title: 'All valid' }),
          holding([past, past], { id: 4, title: 'All expired' }),
        ],
      },
    });
    const cells = [...root.querySelectorAll('tbody tr')].map((tr) => tr.querySelector('td')!);
    expect(cells.map((c) => c.querySelector('.warn') !== null)).toEqual([false, false, false, true]);
    expect(cells.map((c) => c.querySelector('time')?.getAttribute('datetime') ?? null)).toEqual([ahead, null, ahead, past]);
    expect(cells[1]!.querySelector('quader-no-value')).not.toBeNull();
    const lines = cells.map((c) => c.querySelector('.expiry-note'));
    expect(lines.map((l) => (l ? text(l) : null))).toEqual([
      '2 of 3 expired, kept for older signatures',
      '1 of 2 expired, kept for older signatures',
      null,
      'expired',
    ]);
    const described = (el: Element | null | undefined): string | undefined => document.getElementById(el?.getAttribute('aria-describedby') ?? '')?.textContent ?? undefined;
    expect(described(lines[0])).toBe('2 of 3\u00a0certificates have expired. They are kept so that older signatures still verify.');
    expect(described(lines[1])).toBe('1 of 2\u00a0keys has expired. It is kept so that older signatures still verify.');
    expect(described(lines[3])).toBe('This anchor has expired: it verifies no signature made since.');
    await expectAccessible(root);
  });
});
