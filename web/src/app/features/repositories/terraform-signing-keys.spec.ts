import { ApiError } from '../../api/problem';
import { TerraformApi } from '../../api/terraform-api';
import { FakeTerraformApi, TERRAFORM_NEXT, TERRAFORM_PRIMARY, terraformKey } from '../../api/testing/fakes-terraform';
import { LIVE_FAST_MS } from '../../core/live-refresh';
import { browserStorage, buttonByText, expectAccessible, renderScreen, settle, text, type } from '../../testing/screen';
import { formatTime } from '../../shared/time-format';
import { TerraformSigningKeys } from './terraform-signing-keys';

async function render(keys = [TERRAFORM_PRIMARY], fail?: ApiError, canManage = false) {
  const r = await renderScreen(TerraformSigningKeys, {
    inputs: { repository: 'web/tf-local', canManage },
    setup: (get) => {
      const fake = get(TerraformApi) as FakeTerraformApi;
      fake.keys = [...keys];
      fake.failure = fail ?? null;
    },
  });
  return { r, fake: r.get(TerraformApi) as FakeTerraformApi, body: r.root.ownerDocument.body };
}

const states = (root: Element) => [...root.querySelectorAll('tbody tr')].map((tr) => tr.getAttribute('data-state'));

/** Opens the folded **Key rotation**. */
async function openRotation(r: Awaited<ReturnType<typeof render>>['r']): Promise<HTMLElement> {
  const section = r.root.querySelector<HTMLElement>('[data-testid="terraform-rotation"]')!;
  section.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
  await settle(r.fixture);
  return section;
}

/** The confirm button of the open dialog. */
function dialogButton(body: HTMLElement, label: string): HTMLButtonElement {
  const found = [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === label);
  if (!found) throw new Error(`no dialog button ${label}`);
  return found;
}

describe('Terraform signing keys panel', () => {
  it('R-TF-013 R-UI-283 lists the keys primary first, each named by its creation, its fingerprint and key ID behind its button; a retired key offers no public key', async () => {
    const retired = terraformKey('D0E3000000000000000000000000000000005566', 'retired', { keyCreatedAt: '2026-09-14T08:00:00Z' });
    const { r } = await render([retired, TERRAFORM_PRIMARY]);
    expect(states(r.root)).toEqual(['primary', 'retired']);
    expect([...r.root.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, ''))).toEqual(['Key created', 'State', 'Type']);
    // A generated key is dated an hour before Quader made it (Q-DEB-30): the column's help says why (Q-UI-2574).
    expect(r.root.querySelector('thead th quader-help button')?.getAttribute('aria-label')).toBe('About the column Key created');
    const [primary, old] = [...r.root.querySelectorAll('tbody tr')];
    expect(text(primary!)).toContain('Primary');
    // A hash is a detail (R-UI-283, Q-UI-1967): neither the fingerprint nor the key ID stands in the row.
    expect(text(r.root.querySelector('tbody')!)).not.toMatch(/[0-9A-F]{12}/);
    const button = primary!.querySelector<HTMLButtonElement>('th quader-hash-details button')!;
    expect(button.getAttribute('aria-label')).toBe(`Fingerprints of the key created ${formatTime(TERRAFORM_PRIMARY.keyCreatedAt, { part: 'date' })}`);
    expect(old!.querySelector('quader-hash-details button')!.getAttribute('aria-label')).toContain(formatTime(retired.keyCreatedAt, { part: 'date' }));
    button.focus();
    await settle(r.fixture);
    const card = document.querySelector('quader-detail-popover-panel')!;
    expect(text(card)).toContain('Fingerprint' + TERRAFORM_PRIMARY.fingerprint);
    expect(text(card)).toContain('Key ID' + TERRAFORM_PRIMARY.keyId);
    expect([...card.querySelectorAll('quader-copy-button button')].map((b) => b.getAttribute('aria-label'))).toEqual(['Copy fingerprint', 'Copy key ID']);
    button.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle(r.fixture);
    // The public key stands below the table at its full width (Q-UI-2062): one fold, the primary's; a retired key offers none.
    const folds = [...r.root.querySelectorAll<HTMLElement>('quader-public-keys quader-disclosure')];
    expect(folds).toHaveLength(1);
    expect(text(folds[0]!.querySelector('button.inline-toggle')!)).toBe('chevron_rightPublic key');
    expect(folds[0]!.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy public key');
    expect(r.root.querySelector('tbody quader-disclosure')).toBeNull();
  });

  it('R-TF-008 the type names the curve of a generated key and the bits of an imported RSA key', async () => {
    const { r } = await render([TERRAFORM_PRIMARY, { ...TERRAFORM_NEXT, origin: 'imported', algorithm: 'rsa', bits: 3072 }]);
    expect([...r.root.querySelectorAll('tbody tr')].map((tr) => text(tr.querySelector('td:last-child')!))).toEqual(['ECDSA P-256', 'RSA 3072']);
  });

  it('R-TF-013 R-UI-216 a failed read shows the error with a retry, which reads the keys again', async () => {
    const { r, fake } = await render([TERRAFORM_PRIMARY], new ApiError(503, { code: 'unavailable', detail: 'down' }, null));
    expect(r.root.querySelector('[data-testid="error-notice"]')).not.toBeNull();
    expect(states(r.root)).toEqual([]);
    buttonByText(r.root, 'Retry').click();
    await settle(r.fixture);
    expect(fake.reads).toBe(2);
    expect(states(r.root)).toEqual(['primary']);
  });

  it('R-TF-021 R-UI-067 a reader sees the list alone; a manager finds the rotation folded below it', async () => {
    const reader = await render([TERRAFORM_PRIMARY, TERRAFORM_NEXT]);
    expect(states(reader.r.root)).toEqual(['primary', 'next']);
    expect(reader.r.root.querySelector('[data-testid="terraform-rotation"]')).toBeNull();
    expect([...reader.r.root.querySelectorAll('button')].map((b) => text(b)).filter((t) => /Promote|Remove|Generate|Import|Sign/.test(t))).toEqual([]);

    const manager = await render([TERRAFORM_PRIMARY], undefined, true);
    expect(manager.r.root.querySelector('[data-testid="terraform-rotation"]')).not.toBeNull();
    expect(manager.r.root.querySelector('[data-testid="terraform-rotation"] button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('false');
    const section = await openRotation(manager.r);
    expect(text(section)).toContain('installs go on working');
    await expectAccessible(manager.r.root);
  });

  it('R-TF-021 generating the next key shows what is left to sign; the promotion waits for the re-signing', async () => {
    const { r, fake } = await render([TERRAFORM_PRIMARY], undefined, true);
    await openRotation(r);
    buttonByText(r.root, 'Generate a next key').click();
    await settle(r.fixture);
    expect(fake.calls).toEqual(['generate']);
    expect(states(r.root)).toEqual(['primary', 'next']);
    expect(text(r.root.querySelector('[data-testid="terraform-rotation-state"]')!)).toContain('has not signed 3 provider versions yet');
    expect(r.root.querySelector<HTMLButtonElement>('[data-testid="terraform-promote"]')!.disabled).toBe(true);

    buttonByText(r.root, 'Sign every version with the next key').click();
    await settle(r.fixture);
    expect(fake.calls).toEqual(['generate', 'resign']);
    expect(text(r.root.querySelector('[data-testid="terraform-rotation-state"]')!)).toContain('has signed every provider version');
    expect(r.root.querySelector('[data-testid="terraform-resign"]')).toBeNull();
    expect(r.root.querySelector<HTMLButtonElement>('[data-testid="terraform-promote"]')!.disabled).toBe(false);
  });

  describe('live', () => {
    // The panel's reads run on the test's clock, stepped to the millisecond, at the real intervals (as package-reindex.spec.ts does).
    beforeEach(() => void vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
    afterEach(() => void vi.useRealTimers());
    const elapse = async (r: { fixture: Parameters<typeof settle>[0] }, ms: number): Promise<void> => {
      await vi.advanceTimersByTimeAsync(ms);
      await settle(r.fixture);
    };

    it('R-TF-021 R-UI-213 while the next key has versions left to sign, the list reads itself again, and stops when it has signed them', async () => {
      const { r, fake } = await render([TERRAFORM_PRIMARY, TERRAFORM_NEXT], undefined, true);
      const before = fake.reads;
      fake.keys = [TERRAFORM_PRIMARY, { ...TERRAFORM_NEXT, unsignedVersions: 1 }];
      await elapse(r, LIVE_FAST_MS);
      expect(fake.reads).toBe(before + 1);
      await openRotation(r);
      expect(text(r.root.querySelector('[data-testid="terraform-rotation-state"]')!)).toContain('has not signed 1 provider version yet');
      fake.keys = [TERRAFORM_PRIMARY, { ...TERRAFORM_NEXT, unsignedVersions: 0 }];
      await elapse(r, LIVE_FAST_MS);
      const settled = fake.reads;
      await elapse(r, 10 * LIVE_FAST_MS);
      expect(fake.reads).toBe(settled);
    });
  });

  it('R-UI-042 R-UI-043 an import that needs a recent sign-in keeps the way chosen alone, and the rotation is open at it again after it', async () => {
    browserStorage.clear('session');
    const { r, fake } = await render([TERRAFORM_PRIMARY], undefined, true);
    await openRotation(r);
    buttonByText(r.root, 'Import a key').click();
    await settle(r.fixture);
    type(r.root.querySelector<HTMLTextAreaElement>('#terraform-import-key')!, 'SECRET KEY MATERIAL');
    type(r.root.querySelector<HTMLInputElement>('#terraform-import-pass')!, 'correct horse');
    await settle(r.fixture);
    fake.actionFailure = new ApiError(401, { code: 'reauthentication_required' }, 'r');
    buttonByText(r.root, 'Import as next key').click();
    await settle(r.fixture);
    expect(browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:')).map(([, v]) => v)).toEqual(['{"choice":"import"}']);

    const again = await render([TERRAFORM_PRIMARY], undefined, true);
    const field = again.r.root.querySelector<HTMLTextAreaElement>('#terraform-import-key')!;
    expect(field.value).toBe('');
    expect(text(again.r.root.querySelector('form.import quader-not-kept')!)).toContain('was not kept while you signed in again');
    type(field, 'SECRET KEY MATERIAL');
    await settle(again.r.fixture);
    expect(again.r.root.querySelector('quader-not-kept')).toBeNull();
    expect(browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:'))).toEqual([]);
  });

  it('R-TF-021 promoting asks first and says what clients see; the old key is retired', async () => {
    const { r, fake, body } = await render([TERRAFORM_PRIMARY, { ...TERRAFORM_NEXT, unsignedVersions: 0 }], undefined, true);
    await openRotation(r);
    buttonByText(r.root, 'Promote the next key').click();
    await settle(r.fixture);
    expect(text(body)).toContain('every download answer names it');
    expect(text(body)).toContain('lock files keep their checksums');
    expect(fake.calls).toEqual([]);
    dialogButton(body, 'Promote').click();
    await settle(r.fixture);
    expect(fake.calls).toEqual(['promote']);
    expect(states(r.root)).toEqual(['primary', 'retired']);
    expect(r.root.querySelector('[data-testid="terraform-generate"]')).not.toBeNull();
  });

  it('R-TF-021 removing the next key asks first; cancelling changes nothing', async () => {
    const { r, fake, body } = await render([TERRAFORM_PRIMARY, TERRAFORM_NEXT], undefined, true);
    await openRotation(r);
    buttonByText(r.root, 'Remove the next key').click();
    await settle(r.fixture);
    buttonByText(body, 'Cancel').click();
    await settle(r.fixture);
    expect(fake.calls).toEqual([]);
    buttonByText(r.root, 'Remove the next key').click();
    await settle(r.fixture);
    dialogButton(body, 'Remove the key').click();
    await settle(r.fixture);
    expect(fake.calls).toEqual([`retire ${TERRAFORM_NEXT.fingerprint}`]);
    expect(states(r.root)).toEqual(['primary', 'retired']);
  });

  it('R-TF-021 an imported key is sent once and leaves the form, also when the server refuses it, which the panel says in words', async () => {
    const { r, fake } = await render([TERRAFORM_PRIMARY], undefined, true);
    await openRotation(r);
    buttonByText(r.root, 'Import a key').click();
    await settle(r.fixture);
    type(r.root.querySelector<HTMLTextAreaElement>('#terraform-import-key')!, 'ARMORED');
    type(r.root.querySelector<HTMLInputElement>('#terraform-import-pass')!, 'hunter2');
    await settle(r.fixture);
    fake.actionFailure = new ApiError(422, { code: 'terraform_key_unsupported', detail: 'an EdDSA key' }, null);
    buttonByText(r.root, 'Import as next key').click();
    await settle(r.fixture);
    expect(fake.calls).toEqual(['import']);
    expect(text(r.root.querySelector('[data-testid="terraform-key-error"]')!)).toContain('an ECDSA key (P-256, P-384 or P-521) or an RSA key of at least 3072');
    expect(r.root.querySelector<HTMLTextAreaElement>('#terraform-import-key')!.value).toBe('');
    expect(r.root.querySelector<HTMLInputElement>('#terraform-import-pass')!.value).toBe('');
    expect(states(r.root)).toEqual(['primary']);
  });
});
