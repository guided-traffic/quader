import { signatureAnchor } from '../../api/testing/fakes-signatures';
import { expectAccessible, renderScreen, text } from '../../testing/screen';
import { AnchorTable } from './anchor-table';

describe('The table of trust anchors (R-SIG-036, R-SIG-037)', () => {
  it('R-SIG-041 R-UI-300 an anchor a restore suspended says so under its name and what to compare; one that is merely off does not; passes axe', async () => {
    const off = { enabled: false, applied: false };
    const { root } = await renderScreen(AnchorTable, {
      inputs: {
        caption: 'Trust anchors',
        anchors: [
          signatureAnchor({ id: 1, title: 'Suspended', suspendedAt: '2026-12-31T08:00:00Z', ...off }),
          signatureAnchor({ id: 2, title: 'Off', ...off }),
          signatureAnchor({ id: 3, title: 'On' }),
          signatureAnchor({ id: 4, title: 'A project\'s', scope: 'project', project: 'web', suspendedAt: '2026-12-31T08:00:00Z', ...off }),
        ],
      },
    });
    const lines = [...root.querySelectorAll('tbody tr')].map((tr) => tr.querySelector('[data-testid="anchor-suspended"]'));
    expect(lines.map((l) => (l ? text(l) : null))).toEqual(['Switched off by a restore', null, null, 'Switched off by a restore']);
    // A project's anchor that is off itself does not blame the switch of the project anchors, which is on here.
    expect(root.querySelector('[data-testid="anchor-not-applied"]')).toBeNull();
    const tip = (el: Element | null | undefined): string => document.getElementById(el?.getAttribute('aria-describedby') ?? '')?.textContent ?? '';
    expect(tip(lines[0])).toBe(
      "A later change of this anchor could not be compared with the backup's state. Check its certificates, keys and restrictions before you switch it on.",
    );
    expect(tip(lines[3])).toContain('before you rely on it; remove it and add it anew if it is wrong.');
    await expectAccessible(root);
  });
});
