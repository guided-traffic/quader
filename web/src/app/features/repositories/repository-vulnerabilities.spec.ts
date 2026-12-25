import { ApiError } from '../../api/problem';
import { SessionStore } from '../../core/session-store';
import { browserStorage, helpSigns, renderScreen, settle, text } from '../../testing/screen';
import { RepositoryVulnerabilitiesSection, VULNERABILITY_DEFAULTS, weakenedMembers } from './repository-vulnerabilities';

async function render(inputs: Record<string, unknown>) {
  const r = await renderScreen(RepositoryVulnerabilitiesSection, { inputs: { canChange: true, canWeaken: true, ...inputs } });
  // The section is closed until asked for (R-UI-067); the specs read it open.
  r.root.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
  await settle(r.fixture);
  return r;
}

const boxes = (root: ParentNode): HTMLInputElement[] => [...root.querySelectorAll<HTMLInputElement>('.check-row input')];
const radio = (root: ParentNode, value: string): HTMLInputElement => root.querySelector<HTMLInputElement>(`input[type="radio"][value="${value}"]`)!;
/** The text the box's tooltip describes it with (R-UI-270). */
const reason = (el: Element): string | undefined => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent ?? undefined;

describe("The repository's vulnerability scanning (R-VULN-002)", () => {
  it('R-VULN-002 shows the defaults as values of its fields and saves the whole member the writer edited', async () => {
    const r = await render({ stored: undefined, remote: true });
    const saved = vi.spyOn(r.fixture.componentInstance.save, 'emit');
    const [enabled, malicious, missing] = boxes(r.root);
    expect([enabled!.checked, malicious!.checked, missing!.checked]).toEqual([true, true, false]);
    expect(radio(r.root, 'auto').checked).toBe(true);
    // Each choice says what it applies, the remote's auto by its upstream (R-VULN-010).
    const auto = radio(r.root, 'auto').closest('label')!;
    expect(text(auto.querySelector('.match-title')!)).toBe('Public packages');
    expect(text(auto.querySelector('.hint')!)).toBe('Checked when the upstream is a known public registry of the format. This is the default.');
    // What each box does is its help (R-UI-267).
    expect(helpSigns(r.root).map(([about]) => about)).toEqual([
      "About Check this repository's versions for vulnerabilities",
      'About Block malicious packages',
      'About Block versions that cannot be checked yet',
    ]);
    // Nothing changed: nothing to save.
    expect(r.root.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(true);
    missing!.click();
    radio(r.root, 'always').click();
    await settle(r.fixture);
    r.root.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    expect(saved.mock.calls).toEqual([[{ enabled: true, matchPublicAdvisories: 'always', blockMalicious: true, onMissingData: 'block' }]]);
  });

  it('R-VULN-002 an Owner who may not weaken it reads each loosening choice read-only with whom to ask, and may still make it stricter', async () => {
    const r = await render({ stored: { matchPublicAdvisories: 'always' }, canWeaken: false });
    const [enabled, malicious, missing] = boxes(r.root);
    expect(enabled!.getAttribute('aria-disabled')).toBe('true');
    expect(reason(enabled!)).toBe('Only an administrator or someone who triages vulnerabilities can loosen this.');
    expect(malicious!.getAttribute('aria-disabled')).toBe('true');
    expect(missing!.hasAttribute('aria-disabled')).toBe(false);
    expect([radio(r.root, 'auto').disabled, radio(r.root, 'never').disabled, radio(r.root, 'always').disabled]).toEqual([true, true, false]);
    expect(text(r.root.querySelector('fieldset.match')!)).toContain(
      'Only an administrator or someone who triages vulnerabilities can choose a value that applies fewer advisories.',
    );
    missing!.click();
    await settle(r.fixture);
    expect(r.root.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(false);
  });

  it("R-VULN-002 the server's weakening refusal stands at the fields the edit weakens, a field's 422 at its field, and nothing above them", async () => {
    const r = await render({ stored: { onMissingData: 'block' } });
    const [, malicious, missing] = boxes(r.root);
    malicious!.click();
    missing!.click();
    await settle(r.fixture);
    r.fixture.componentRef.setInput('failure', new ApiError(403, { code: 'vulnerability_weakening_refused', detail: 'The write weakens …' }, null));
    await settle(r.fixture);
    const errors = [...r.root.querySelectorAll('.field-error')].map((e) => text(e));
    expect(errors).toEqual([
      'Only an administrator or someone who triages vulnerabilities can loosen this.',
      'Only an administrator or someone who triages vulnerabilities can loosen this.',
    ]);
    expect(r.root.querySelector('quader-error-notice')).toBeNull();
    r.fixture.componentRef.setInput(
      'failure',
      new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/vulnerabilities/matchPublicAdvisories', code: 'invalid_value', detail: 'auto, always or never' }] }, null),
    );
    await settle(r.fixture);
    expect(r.root.querySelectorAll('.field-error')).toHaveLength(1);
    expect(r.root.querySelector('fieldset.match + .field-error')).not.toBeNull();
    expect(r.root.querySelector('quader-error-notice')).toBeNull();
  });

  it('R-VULN-002 a reader who may not change the settings reads the values; a repository of images says it is checked by what it holds', async () => {
    const r = await render({ stored: { enabled: false }, canChange: false, images: true });
    const [enabled] = boxes(r.root);
    expect(enabled!.checked).toBe(false);
    expect(enabled!.disabled).toBe(true);
    expect(r.root.querySelector('button[type="submit"]')).toBeNull();
    expect(text(radio(r.root, 'auto').closest('label')!)).toContain('Every image is checked by what it holds.');
  });

  it('R-VULN-010 a repository of images offers every image or none, in the words of images, keeps a stored always and has no malicious block', async () => {
    const choices = (root: ParentNode) =>
      [...root.querySelectorAll('label.match-option')].map((l) => [
        (l.querySelector('input') as HTMLInputElement).value,
        text(l.querySelector('.match-title')!),
        text(l.querySelector('.hint')!),
      ]);
    const r = await render({ stored: undefined, remote: true, images: true });
    // An image is read for what it holds: auto and always both match every image, so one choice carries them.
    expect(choices(r.root)).toEqual([
      ['auto', 'Every image', 'Every image is checked by what it holds. This is the default.'],
      ['never', 'No image', 'No image is checked against public advisories: the images are counted as not covered.'],
    ]);
    expect(text(r.root.querySelector('fieldset.match')!)).not.toContain('package');
    // The image database names no malicious package: no box that would act on nothing; the save keeps the stored value.
    expect(helpSigns(r.root).map(([about]) => about)).toEqual([
      "About Check this repository's versions for vulnerabilities",
      'About Block versions that cannot be checked yet',
    ]);
    const saved = vi.spyOn(r.fixture.componentInstance.save, 'emit');
    radio(r.root, 'never').click();
    await settle(r.fixture);
    r.root.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    expect(saved.mock.calls).toEqual([[{ enabled: true, matchPublicAdvisories: 'never', blockMalicious: true, onMissingData: 'allow' }]]);
    const always = await render({ stored: { matchPublicAdvisories: 'always' }, images: true });
    expect(choices(always.root)[0]).toEqual(['always', 'Every image', 'Every image is checked by what it holds.']);
    expect(radio(always.root, 'always').checked).toBe(true);
    // A writer who may not weaken it keeps every image; none is a weakening.
    const owner = await render({ stored: { matchPublicAdvisories: 'always' }, images: true, canWeaken: false });
    expect([radio(owner.root, 'always').disabled, radio(owner.root, 'never').disabled]).toEqual([false, true]);
  });

  it('R-VULN-002 a weakening is what the server counts as one: scanning off, fewer advisories, either block off', () => {
    const d = VULNERABILITY_DEFAULTS;
    expect(weakenedMembers(d, { ...d, enabled: false, matchPublicAdvisories: 'never', blockMalicious: false })).toEqual([
      'enabled',
      'matchPublicAdvisories',
      'blockMalicious',
    ]);
    expect(weakenedMembers({ ...d, onMissingData: 'block' }, d)).toEqual(['onMissingData']);
    expect(weakenedMembers(d, { ...d, matchPublicAdvisories: 'always', onMissingData: 'block' })).toEqual([]);
  });
});

describe('The section after a recent sign-in (R-AUTHZ-033, R-UI-042)', () => {
  it('R-UI-042 keeps its unsaved values under its own key and opens with them again, once', async () => {
    browserStorage.clear('session');
    const keys = (): string[] => browserStorage.entries('session').map(([k]) => k).filter((k) => k.startsWith('quader.draft:'));
    const r = await render({ stored: undefined });
    boxes(r.root)[1]!.click();
    radio(r.root, 'never').click();
    await settle(r.fixture);
    r.get(SessionStore).markReauthRequired();
    await settle(r.fixture);
    expect(keys()).toEqual(['quader.draft:/#vulnerabilities']);

    const again = await renderScreen(RepositoryVulnerabilitiesSection, { inputs: { canChange: true, canWeaken: true, stored: undefined } });
    expect(again.root.querySelector('quader-disclosure button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('true');
    expect(boxes(again.root).map((b) => b.checked)).toEqual([true, false, false]);
    expect(radio(again.root, 'never').checked).toBe(true);
    expect(again.root.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(false);
    expect(keys()).toEqual([]);

    // A section without an edit keeps nothing: another section's save asked for the sign-in.
    const untouched = await render({ stored: undefined });
    untouched.get(SessionStore).markReauthRequired();
    await settle(untouched.fixture);
    expect(keys()).toEqual([]);
  });
});
