import { ComponentFixture } from '@angular/core/testing';
import { ApiError } from '../../api/problem';
import { DebApi, DebSigningKey } from '../../api/deb-api';
import { DEB_PRIMARY, FakeDebApi, debKey } from '../../api/testing/fakes-deb';
import { buttonByText, expectAccessible, renderScreen, settle, text, type } from '../../testing/screen';
import { formatTime } from '../../shared/time-format';
import { DebSigningKeys, keyErrorText } from './deb-signing-keys';

const NEXT = debKey('B7C1000000000000000000000000000000001122', 'next', { keyCreatedAt: '2026-11-05T08:00:00Z', createdAt: '2026-11-05T09:00:00Z' });
const WITHHELD = debKey('C9D2000000000000000000000000000000003344', 'withheld', { keyCreatedAt: '2026-10-20T08:00:00Z', withheldAt: '2026-11-07T09:00:00Z' });
const RETIRED = debKey('D0E3000000000000000000000000000000005566', 'retired', { retiredAt: '2026-10-01T09:00:00Z' });

async function render(keys = [DEB_PRIMARY], canManage = true, fail?: ApiError) {
  const r = await renderScreen(DebSigningKeys, {
    inputs: { key: 'web/deb-local', canManage },
    setup: (get) => {
      const fake = get(DebApi) as FakeDebApi;
      fake.keys = [...keys];
      fake.failure = fail ?? null;
    },
  });
  return { r, fake: r.get(DebApi) as FakeDebApi, body: r.root.ownerDocument.body };
}

const rows = (root: Element) => [...root.querySelectorAll('tbody tr')];
const states = (root: Element) => rows(root).map((tr) => tr.getAttribute('data-state'));

/** The menu button of a key's row, named by the key's creation as the row names it (R-UI-163, R-UI-283). */
function menuOf(root: HTMLElement, k: DebSigningKey): HTMLButtonElement {
  return root.querySelector<HTMLButtonElement>(`button[aria-label="Actions for the key created ${formatTime(k.keyCreatedAt, { part: 'date' })}"]`)!;
}

/** Opens the menu of a key's row and chooses an entry (R-UI-163). */
async function chooseFor(r: { root: HTMLElement; fixture: ComponentFixture<unknown> }, k: DebSigningKey, label: string): Promise<void> {
  menuOf(r.root, k).click();
  await settle(r.fixture);
  const item = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')].find((b) => text(b) === label);
  if (!item) throw new Error(`no menu entry ${label}`);
  item.click();
  await settle(r.fixture);
}

/** The entries of a key's menu. */
async function entriesOf(r: { root: HTMLElement; fixture: ComponentFixture<unknown> }, k: DebSigningKey): Promise<string[]> {
  const trigger = menuOf(r.root, k);
  trigger.click();
  await settle(r.fixture);
  const entries = [...document.querySelectorAll('.cdk-overlay-container .menu-item')].map((b) => text(b));
  trigger.click();
  await settle(r.fixture);
  return entries;
}

/** The confirm button of the open dialog. */
function dialogButton(body: HTMLElement, label: string): HTMLButtonElement {
  const found = [...body.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === label);
  if (!found) throw new Error(`no dialog button ${label}`);
  return found;
}

describe('Debian signing keys panel', () => {
  it('R-DEB-015 R-UI-283 lists every key by its creation with its state, type, origin, its fingerprint behind its button and its public certificate, primary first, and never a private key', async () => {
    const { r } = await render([RETIRED, NEXT, DEB_PRIMARY, WITHHELD]);
    expect(states(r.root)).toEqual(['primary', 'next', 'withheld', 'retired']);
    expect([...r.root.querySelectorAll('thead th')].map((th) => text(th))).toEqual(['Key created', 'State', 'Type', 'Origin', 'In this state since', 'Actions']);
    const first = rows(r.root)[0]!;
    expect(first.querySelector('th time')?.getAttribute('datetime')).toBe(DEB_PRIMARY.keyCreatedAt);
    expect(text(first)).toContain('Primary');
    expect(text(first)).toContain('EdDSA Ed25519');
    expect(text(first)).toContain('Generated');
    // A hash is a detail (R-UI-283): the fingerprint stands whole behind the row's button, to compare through a second channel (R-DEB-018).
    expect(text(r.root.querySelector('tbody')!)).not.toMatch(/[0-9A-F]{12}/);
    const button = first.querySelector<HTMLButtonElement>('th quader-hash-details button')!;
    expect(button.getAttribute('aria-label')).toBe(`Fingerprint of the key created ${formatTime(DEB_PRIMARY.keyCreatedAt, { part: 'date' })}`);
    button.focus();
    await settle(r.fixture);
    const card = document.querySelector('quader-detail-popover-panel')!;
    expect(text(card)).toContain('Fingerprint' + DEB_PRIMARY.fingerprint);
    expect(card.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy fingerprint');
    button.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle(r.fixture);
    expect(r.root.textContent).not.toContain('PRIVATE KEY');
    // The certificates stand below the table at its full width (Q-UI-2062), one fold per key named by its state; a retired key keeps
    // its record but offers no certificate to install.
    const folds = [...r.root.querySelectorAll<HTMLElement>('quader-public-keys quader-disclosure')];
    expect(folds.map((f) => text(f.querySelector('button.inline-toggle')!))).toEqual([
      'chevron_rightPublic certificatePrimary',
      'chevron_rightPublic certificateNext',
      'chevron_rightPublic certificateWithheld',
    ]);
    expect(text(folds[0]!)).toContain('BEGIN PGP PUBLIC KEY BLOCK');
    expect(folds[0]!.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy public certificate');
    expect(r.root.querySelector('tbody quader-disclosure')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-DEB-015 without manage the list is read-only: no action, no creation, no import', async () => {
    const { r } = await render([DEB_PRIMARY, NEXT, WITHHELD], false);
    expect(states(r.root)).toEqual(['primary', 'next', 'withheld']);
    expect([...r.root.querySelectorAll('button')].map((b) => text(b)).filter((t) => /Promote|Remove|Reinstate|Confirm|Generate|Import/.test(t))).toEqual([]);
    expect(r.root.querySelector('button[aria-label^="Actions for"]')).toBeNull();
    expect(r.root.querySelector('textarea')).toBeNull();
  });

  it('R-UI-163 a next and a withheld key put their two actions into the row\'s menu; the primary and a retired key have none', async () => {
    const { r } = await render([DEB_PRIMARY, NEXT, WITHHELD, RETIRED]);
    const menus = [...r.root.querySelectorAll('tbody tr')].map((tr) => tr.querySelector('button[aria-label^="Actions for"]') !== null);
    expect(menus).toEqual([false, true, true, false]);
    expect(r.root.querySelectorAll('td.actions .btn:not(.btn-icon)')).toHaveLength(0);
    expect(await entriesOf(r, NEXT)).toEqual(['Promote', 'Remove']);
    expect(await entriesOf(r, WITHHELD)).toEqual(['Reinstate', 'Confirm retirement']);
    await expectAccessible(r.root);
  });

  it('R-DEB-017 generating the next key starts the overlap and says since when both keys sign', async () => {
    const { r, fake } = await render();
    expect(r.root.querySelector('[data-testid="deb-overlap"]')).toBeNull();
    buttonByText(r.root, 'Generate a next key').click();
    await settle(r.fixture);
    expect(fake.calls).toContain('create:generate');
    expect(states(r.root)).toEqual(['primary', 'next']);
    expect(text(r.root.querySelector('[data-testid="deb-overlap"]')!)).toContain('Both keys sign since');
    expect(r.root.querySelector('[data-testid="deb-generate"]')).toBeNull();
    expect(text(r.root)).toContain('A next key exists');
  });

  it('R-DEB-015 an imported key is sent once with its passphrase and leaves the form, also when the server refuses it', async () => {
    const { r, fake } = await render();
    buttonByText(r.root, 'Import a key').click();
    await settle(r.fixture);
    const secret = r.root.querySelector<HTMLTextAreaElement>('#deb-import-key')!;
    const pass = r.root.querySelector<HTMLInputElement>('#deb-import-pass')!;
    expect(pass.type).toBe('password');
    type(secret, '-----BEGIN PGP PRIVATE KEY BLOCK-----\nabc\n-----END PGP PRIVATE KEY BLOCK-----');
    type(pass, 'hunter2');
    await settle(r.fixture);

    const sent: unknown[] = [];
    fake.createSigningKey = async (_ref, body) => {
      sent.push(body);
      throw new ApiError(409, { code: 'deb_key_in_use', detail: 'known' }, null);
    };
    buttonByText(r.root, 'Import as next key').click();
    await settle(r.fixture);
    expect(sent).toEqual([
      { privateKey: '-----BEGIN PGP PRIVATE KEY BLOCK-----\nabc\n-----END PGP PRIVATE KEY BLOCK-----', passphrase: 'hunter2' },
    ]);
    expect(text(r.root.querySelector('[data-testid="deb-key-error"]')!)).toContain('already known to Quader');
    expect(r.root.querySelector<HTMLTextAreaElement>('#deb-import-key')!.value).toBe('');
    expect(r.root.querySelector<HTMLInputElement>('#deb-import-pass')!.value).toBe('');
    expect(states(r.root)).toEqual(['primary']);
  });

  it('R-DEB-015 an accepted import becomes the next key and closes the form; an empty passphrase is not sent', async () => {
    const { r, fake } = await render();
    buttonByText(r.root, 'Import a key').click();
    await settle(r.fixture);
    expect((buttonByText(r.root, 'Import as next key') as HTMLButtonElement).disabled).toBe(true);
    type(r.root.querySelector<HTMLTextAreaElement>('#deb-import-key')!, 'ARMORED');
    await settle(r.fixture);
    const bodies: unknown[] = [];
    const create = fake.createSigningKey.bind(fake);
    fake.createSigningKey = (ref, body) => {
      bodies.push(body);
      return create(ref, body);
    };
    buttonByText(r.root, 'Import as next key').click();
    await settle(r.fixture);
    expect(bodies).toEqual([{ privateKey: 'ARMORED' }]);
    expect(states(r.root)).toEqual(['primary', 'next']);
    expect(rows(r.root)[1]!.textContent).toContain('Imported');
    expect(r.root.querySelector('[data-testid="deb-import"]')).toBeNull();
  });

  it('R-DEB-017 promoting the next key asks first, names what the promotion does, and retires the old primary', async () => {
    const { r, fake, body } = await render([DEB_PRIMARY, NEXT]);
    await chooseFor(r, NEXT, 'Promote');
    expect(text(body)).toContain('its private key is erased');
    expect(text(body)).toContain('fails to update');
    // The dialog names the key by its creation, never by its fingerprint (R-UI-283).
    expect(text(body)).toContain(`The next key, created ${formatTime(NEXT.keyCreatedAt, { part: 'date' })}, becomes the primary key.`);
    expect(text(body.querySelector('[role="dialog"]')!)).not.toContain('B7C1');
    expect(fake.calls).not.toContain('promote');
    dialogButton(body, 'Promote').click();
    await settle(r.fixture);
    expect(fake.calls).toContain('promote');
    expect(states(r.root)).toEqual(['primary', 'retired']);
    expect(rows(r.root)[0]!.querySelector('th time')?.getAttribute('datetime')).toBe(NEXT.keyCreatedAt);
  });

  it('R-DEB-017 cancelling the dialog changes nothing, and removing the next key retires it', async () => {
    const { r, fake, body } = await render([DEB_PRIMARY, NEXT]);
    await chooseFor(r, NEXT, 'Remove');
    buttonByText(body, 'Cancel').click();
    await settle(r.fixture);
    expect(fake.calls).not.toContain(`retire:${NEXT.fingerprint}`);
    await chooseFor(r, NEXT, 'Remove');
    dialogButton(body, 'Remove the key').click();
    await settle(r.fixture);
    expect(fake.calls).toContain(`retire:${NEXT.fingerprint}`);
    expect(states(r.root)).toEqual(['primary', 'retired']);
  });

  it('R-DEB-032 a withheld key is explained and can be reinstated; a repository without a primary says its builds publish nothing', async () => {
    const { r, fake } = await render([WITHHELD]);
    expect(r.root.querySelector('[data-testid="deb-withheld-note"]')).not.toBeNull();
    expect(text(r.root.querySelector('[data-testid="deb-no-primary"]')!)).toContain('builds publish nothing');
    await chooseFor(r, WITHHELD, 'Reinstate');
    expect(fake.calls).toContain(`reinstate:${WITHHELD.fingerprint}`);
    expect(states(r.root)).toEqual(['primary']);
    expect(r.root.querySelector('[data-testid="deb-no-primary"]')).toBeNull();
    expect(r.root.querySelector('[data-testid="deb-withheld-note"]')).toBeNull();
  });

  it('R-DEB-032 confirming the retirement of a withheld key says it cannot be undone and erases the key only after the answer', async () => {
    const { r, fake, body } = await render([DEB_PRIMARY, WITHHELD]);
    await chooseFor(r, WITHHELD, 'Confirm retirement');
    expect(text(body)).toContain('This cannot be undone');
    expect(fake.calls).not.toContain(`retire:${WITHHELD.fingerprint}`);
    dialogButton(body, 'Retire the key').click();
    await settle(r.fixture);
    expect(fake.calls).toContain(`retire:${WITHHELD.fingerprint}`);
    expect(states(r.root)).toEqual(['primary', 'retired']);
  });

  it('R-DEB-032 a reinstate the server refuses is shown in words and the list is read again', async () => {
    const { r, fake } = await render([DEB_PRIMARY, NEXT, WITHHELD]);
    fake.failure = new ApiError(409, { code: 'deb_key_state', detail: 'x' }, null);
    await chooseFor(r, WITHHELD, 'Reinstate');
    expect(text(r.root.querySelector('[data-testid="deb-key-error"]')!)).toContain('not in a state that allows this');
    expect(fake.calls.filter((c) => c === 'signingKeys').length).toBe(2);
  });

  it('R-DEB-015 R-UI-216 a failed read shows the error with a retry, which keeps it in place while it reads again', async () => {
    const { r } = await render([DEB_PRIMARY], true, new ApiError(503, { code: 'unavailable', detail: 'down' }, null));
    expect(r.root.querySelector('[role="alert"]')).not.toBeNull();
    expect(rows(r.root)).toEqual([]);
    buttonByText(r.root, 'Retry').click();
    r.fixture.detectChanges();
    expect(r.root.querySelector('[data-testid="error-notice"]')?.textContent).toContain('Trying again.');
    await settle(r.fixture);
    expect(states(r.root)).toEqual(['primary']);
  });

  it('R-DEB-015 the refusals of the key operations have a sentence each; others have none', () => {
    const e = (code: string) => new ApiError(409, { code, detail: '' }, null);
    expect(keyErrorText(e('deb_key_in_use'))).toContain('already known');
    expect(keyErrorText(e('deb_key_unsupported'))).toContain('3072');
    expect(keyErrorText(e('deb_key_state'))).toContain('Reload');
    expect(keyErrorText(e('deb_no_next_key'))).toContain('no next key');
    expect(keyErrorText(e('internal'))).toBeNull();
  });
});
