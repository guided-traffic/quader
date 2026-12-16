import { seriousViolations } from './axe';

/** Puts `html` into the document, as a screen's elements are, and checks it. */
async function check(html: string): Promise<string[]> {
  const root = document.createElement('div');
  root.innerHTML = html;
  document.body.append(root);
  try {
    return await seriousViolations(root);
  } finally {
    root.remove();
  }
}

// The canvas of test-setup.ts: without it axe's label-content-name-mismatch failed with an error and judged nothing.
describe('The accessibility check of the unit tests (R-UI-044, R-UI-047)', () => {
  it('R-UI-047 a button whose name does not hold the words it shows is a violation', async () => {
    expect(await check('<button type="button" aria-label="Run task gc now">Run now</button>')).toEqual([
      expect.stringMatching(/^label-content-name-mismatch \(serious\)/),
    ]);
    expect(await check('<button type="button" aria-label="Run now: task gc">Run now</button>')).toEqual([]);
  });

  it("R-UI-047 an icon's ligature is no word the button shows", async () => {
    expect(await check('<button type="button" aria-label="Close"><span class="material-icons" aria-hidden="true">close_fullscreen</span></button>')).toEqual([]);
  });
});
