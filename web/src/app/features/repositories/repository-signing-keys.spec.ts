import { ComponentFixture } from '@angular/core/testing';
import { ApiError } from '../../api/problem';
import { KeyRotation, SigningKey, SigningKeysApi } from '../../api/signing-keys-api';
import { DEB_FORMAT } from '../../api/testing/fakes-catalog';
import { FakeSigningKeysApi, PRIMARY_KEY, signingKey } from '../../api/testing/fakes-signing-keys';
import { browserStorage, buttonByText, expectAccessible, renderScreen, settle, text, type } from '../../testing/screen';
import { formatTime } from '../../shared/time-format';
import { RepositorySigningKeys, keyErrorText, keyRefetchCommand, rotationSpanText } from './repository-signing-keys';

const NEXT = signingKey('B7C1000000000000000000000000000000001122', 'next', { keyCreatedAt: '2026-11-05T08:00:00Z', createdAt: '2026-11-05T09:00:00Z' });
const WITHHELD = signingKey('C9D2000000000000000000000000000000003344', 'withheld', { keyCreatedAt: '2026-10-20T08:00:00Z', withheldAt: '2026-11-07T09:00:00Z' });
const RETIRED = signingKey('D0E3000000000000000000000000000000005566', 'retired', { retiredAt: '2026-10-01T09:00:00Z' });

/** The address a repository's clients use, as the server names it. */
const addressOf = (format: string, ref: string, host = 'https://quader.example.net'): string => `${host}/api/${format}/${ref}/`;

async function render(keys = [PRIMARY_KEY], canManage = true, fail?: ApiError, rotation: KeyRotation = 'co-sign', address: string | null = addressOf('deb', 'web/deb-local')) {
  const r = await renderScreen(RepositorySigningKeys, {
    inputs: { key: 'web/deb-local', canManage, format: DEB_FORMAT, address },
    setup: (get) => {
      const fake = get(SigningKeysApi) as FakeSigningKeysApi;
      fake.keys = [...keys];
      fake.rotation = rotation;
      fake.failure = fail ?? null;
    },
  });
  return { r, fake: r.get(SigningKeysApi) as FakeSigningKeysApi, body: r.root.ownerDocument.body };
}

const rows = (root: Element) => [...root.querySelectorAll('tbody tr')];
const states = (root: Element) => rows(root).map((tr) => tr.getAttribute('data-state'));

/** The menu button of a key's row, named by the key's creation as the row names it (R-UI-163, R-UI-283). */
function menuOf(root: HTMLElement, k: SigningKey): HTMLButtonElement {
  return root.querySelector<HTMLButtonElement>(`button[aria-label="Actions for the key created ${formatTime(k.keyCreatedAt, { part: 'date' })}"]`)!;
}

/** Opens the menu of a key's row and chooses an entry (R-UI-163). */
async function chooseFor(r: { root: HTMLElement; fixture: ComponentFixture<unknown> }, k: SigningKey, label: string): Promise<void> {
  menuOf(r.root, k).click();
  await settle(r.fixture);
  const item = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')].find((b) => text(b) === label);
  if (!item) throw new Error(`no menu entry ${label}`);
  item.click();
  await settle(r.fixture);
}

/** The entries of a key's menu. */
async function entriesOf(r: { root: HTMLElement; fixture: ComponentFixture<unknown> }, k: SigningKey): Promise<string[]> {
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

describe('Signing keys panel', () => {
  it('R-UI-042 R-UI-043 a creation that needs a recent sign-in keeps the way chosen alone, and the panel is open at it again after it', async () => {
    browserStorage.clear('session');
    const drafts = (): string[] => browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:')).map(([, v]) => v);
    const { r, fake } = await render();
    buttonByText(r.root, 'Import a key').click();
    await settle(r.fixture);
    type(r.root.querySelector<HTMLTextAreaElement>('#signing-import-key')!, 'SECRET KEY MATERIAL');
    type(r.root.querySelector<HTMLInputElement>('#signing-import-pass')!, 'correct horse');
    await settle(r.fixture);
    fake.failure = new ApiError(401, { code: 'reauthentication_required' }, 'r');
    buttonByText(r.root, 'Import as next key').click();
    await settle(r.fixture);
    expect(drafts()).toEqual(['{"choice":"import"}']);
    const again = await render();
    expect(again.r.root.querySelector<HTMLTextAreaElement>('#signing-import-key')!.value).toBe('');
    expect(text(again.r.root.querySelector('form.import quader-not-kept')!)).toContain('was not kept while you signed in again');
    expect(drafts()).toEqual([]);

    again.fake.failure = new ApiError(401, { code: 'reauthentication_required' }, 'r');
    buttonByText(again.r.root, 'Generate a next key').click();
    await settle(again.r.fixture);
    expect(drafts()).toEqual(['{"choice":"generate"}']);
    expect((await render()).r.root.querySelector('#signing-import-key')).toBeNull();
  });

  it('R-UI-290 R-UI-283 lists every key by its creation with its state, type, origin, its fingerprint behind its button and its public certificate, primary first, and never a private key', async () => {
    const { r } = await render([RETIRED, NEXT, PRIMARY_KEY, WITHHELD]);
    expect(states(r.root)).toEqual(['primary', 'next', 'withheld', 'retired']);
    expect([...r.root.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, ''))).toEqual(['Key created', 'State', 'Type', 'Origin', 'In this state since', 'Actions']);
    const first = rows(r.root)[0]!;
    expect(first.querySelector('th time')?.getAttribute('datetime')).toBe(PRIMARY_KEY.keyCreatedAt);
    // A generated key is dated an hour before Quader made it (Q-DEB-30): Key created reads an hour before In this state since, and the
    // column's help says why (Q-UI-2574).
    expect(Date.parse(PRIMARY_KEY.createdAt) - Date.parse(PRIMARY_KEY.keyCreatedAt)).toBe(3_600_000);
    const help = r.root.querySelector('thead th quader-help button')!;
    expect(help.getAttribute('aria-label')).toBe('About the column Key created');
    const described = (help.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent ?? '');
    expect(described.join(' ')).toContain('Quader dates a key it generates one hour before it makes it');
    expect(text(first)).toContain('Primary');
    expect(text(first)).toContain('EdDSA Ed25519');
    expect(text(first)).toContain('Generated');
    // A hash is a detail (R-UI-283): the fingerprint stands whole behind the row's button, to compare through a second channel (R-DEB-018).
    expect(text(r.root.querySelector('tbody')!)).not.toMatch(/[0-9A-F]{12}/);
    const button = first.querySelector<HTMLButtonElement>('th quader-hash-details button')!;
    expect(button.getAttribute('aria-label')).toBe(`Fingerprint of the key created ${formatTime(PRIMARY_KEY.keyCreatedAt, { part: 'date' })}`);
    button.focus();
    await settle(r.fixture);
    const card = document.querySelector('quader-detail-popover-panel')!;
    expect(text(card)).toContain('Fingerprint' + PRIMARY_KEY.fingerprint);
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

  it('R-UI-290 without manage the list is read-only: no action, no creation, no import', async () => {
    const { r } = await render([PRIMARY_KEY, NEXT, WITHHELD], false);
    expect(states(r.root)).toEqual(['primary', 'next', 'withheld']);
    expect([...r.root.querySelectorAll('button')].map((b) => text(b)).filter((t) => /Promote|Remove|Reinstate|Confirm|Generate|Import/.test(t))).toEqual([]);
    expect(r.root.querySelector('button[aria-label^="Actions for"]')).toBeNull();
    expect(r.root.querySelector('textarea')).toBeNull();
  });

  it('R-UI-163 a next and a withheld key put their two actions into the row\'s menu; the primary and a retired key have none', async () => {
    const { r } = await render([PRIMARY_KEY, NEXT, WITHHELD, RETIRED]);
    const menus = [...r.root.querySelectorAll('tbody tr')].map((tr) => tr.querySelector('button[aria-label^="Actions for"]') !== null);
    expect(menus).toEqual([false, true, true, false]);
    expect(r.root.querySelectorAll('td.actions .btn:not(.btn-icon)')).toHaveLength(0);
    expect(await entriesOf(r, NEXT)).toEqual(['Promote', 'Remove']);
    expect(await entriesOf(r, WITHHELD)).toEqual(['Reinstate', 'Confirm retirement']);
    await expectAccessible(r.root);
  });

  it('R-UI-290 R-DEB-017 under co-sign generating the next key starts the overlap and says since when both keys sign', async () => {
    const { r, fake } = await render();
    expect(r.root.querySelector('[data-testid="signing-overlap"]')).toBeNull();
    buttonByText(r.root, 'Generate a next key').click();
    await settle(r.fixture);
    expect(fake.calls).toContain('create:generate');
    expect(states(r.root)).toEqual(['primary', 'next']);
    expect(text(r.root.querySelector('[data-testid="signing-overlap"]')!)).toContain('Both keys sign since');
    expect(r.root.querySelector('[data-testid="signing-generate"]')).toBeNull();
    expect(text(r.root)).toContain('A next key exists');
  });

  it('R-UI-290 an imported key is sent once with its passphrase and leaves the form, also when the server refuses it', async () => {
    const { r, fake } = await render();
    buttonByText(r.root, 'Import a key').click();
    await settle(r.fixture);
    const secret = r.root.querySelector<HTMLTextAreaElement>('#signing-import-key')!;
    const pass = r.root.querySelector<HTMLInputElement>('#signing-import-pass')!;
    expect(pass.type).toBe('password');
    type(secret, '-----BEGIN PGP PRIVATE KEY BLOCK-----\nabc\n-----END PGP PRIVATE KEY BLOCK-----');
    type(pass, 'hunter2');
    await settle(r.fixture);

    const sent: unknown[] = [];
    fake.createNext = async (_ref, body) => {
      sent.push(body);
      throw new ApiError(409, { code: 'signing_key_known', detail: 'known' }, null);
    };
    buttonByText(r.root, 'Import as next key').click();
    await settle(r.fixture);
    expect(sent).toEqual([
      { privateKey: '-----BEGIN PGP PRIVATE KEY BLOCK-----\nabc\n-----END PGP PRIVATE KEY BLOCK-----', passphrase: 'hunter2' },
    ]);
    expect(text(r.root.querySelector('[data-testid="signing-key-error"]')!)).toContain('already known to Quader');
    expect(r.root.querySelector<HTMLTextAreaElement>('#signing-import-key')!.value).toBe('');
    expect(r.root.querySelector<HTMLInputElement>('#signing-import-pass')!.value).toBe('');
    expect(states(r.root)).toEqual(['primary']);
  });

  it('R-UI-290 an accepted import becomes the next key and closes the form; an empty passphrase is not sent', async () => {
    const { r, fake } = await render();
    buttonByText(r.root, 'Import a key').click();
    await settle(r.fixture);
    expect((buttonByText(r.root, 'Import as next key') as HTMLButtonElement).disabled).toBe(true);
    type(r.root.querySelector<HTMLTextAreaElement>('#signing-import-key')!, 'ARMORED');
    await settle(r.fixture);
    const bodies: unknown[] = [];
    const create = fake.createNext.bind(fake);
    fake.createNext = (ref, body) => {
      bodies.push(body);
      return create(ref, body);
    };
    buttonByText(r.root, 'Import as next key').click();
    await settle(r.fixture);
    expect(bodies).toEqual([{ privateKey: 'ARMORED' }]);
    expect(states(r.root)).toEqual(['primary', 'next']);
    expect(rows(r.root)[1]!.textContent).toContain('Imported');
    expect(r.root.querySelector('[data-testid="signing-import"]')).toBeNull();
  });

  it('R-UI-290 promoting the next key asks first, names what the promotion does, and retires the old primary', async () => {
    const { r, fake, body } = await render([PRIMARY_KEY, NEXT]);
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

  it('R-RPM-008 R-UI-290 the promotion of an announced key says for how many days the key file has served it, counted from its announcement and not from the key\'s own creation', async () => {
    const announced = signingKey(NEXT.fingerprint, 'next', {
      keyCreatedAt: '2024-03-01T08:00:00Z',
      createdAt: new Date(Date.now() - 12.5 * 86_400_000).toISOString(),
    });
    const { r, body } = await render([PRIMARY_KEY, announced], true, undefined, 'announce');
    await chooseFor(r, announced, 'Promote');
    const dialog = text(body.querySelector('[role="dialog"]')!);
    expect(dialog).toContain('The key file has announced the next key for 12 days.');
    expect(dialog).toContain(`The next key, created ${formatTime(announced.keyCreatedAt, { part: 'date' })}, becomes the primary key.`);
  });

  it('R-RPM-008 R-UI-290 the span of the rotation is in whole days, in the words of the format\'s model', () => {
    const since = '2026-12-01T10:00:00Z';
    const at = (days: number) => Date.parse(since) + days * 86_400_000;
    expect(rotationSpanText('announce', since, at(0.9))).toBe('The key file has announced the next key for less than a day.');
    expect(rotationSpanText('announce', since, at(1.2))).toBe('The key file has announced the next key for 1\u00a0day.');
    expect(rotationSpanText('announce', since, at(30))).toBe('The key file has announced the next key for 30\u00a0days.');
    expect(rotationSpanText('co-sign', since, at(0))).toBe('Both keys have signed for less than a day.');
    expect(rotationSpanText('co-sign', since, at(2.99))).toBe('Both keys have signed for 2\u00a0days.');
    // A clock behind the announcement reads as less than a day, never as a negative span.
    expect(rotationSpanText('announce', since, at(-1))).toBe('The key file has announced the next key for less than a day.');
  });

  it('R-UI-290 cancelling the dialog changes nothing, and removing the next key retires it', async () => {
    const { r, fake, body } = await render([PRIMARY_KEY, NEXT]);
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

  it('R-UI-290 R-REPO-080 a withheld key is explained and can be reinstated; a repository without a primary says its builds publish nothing', async () => {
    const { r, fake } = await render([WITHHELD]);
    expect(r.root.querySelector('[data-testid="signing-withheld-note"]')).not.toBeNull();
    expect(text(r.root.querySelector('[data-testid="signing-no-primary"]')!)).toContain('builds publish nothing');
    await chooseFor(r, WITHHELD, 'Reinstate');
    expect(fake.calls).toContain(`reinstate:${WITHHELD.fingerprint}`);
    expect(states(r.root)).toEqual(['primary']);
    expect(r.root.querySelector('[data-testid="signing-no-primary"]')).toBeNull();
    expect(r.root.querySelector('[data-testid="signing-withheld-note"]')).toBeNull();
  });

  it('R-UI-290 confirming the retirement of a withheld key says it cannot be undone and erases the key only after the answer', async () => {
    const { r, fake, body } = await render([PRIMARY_KEY, WITHHELD]);
    await chooseFor(r, WITHHELD, 'Confirm retirement');
    expect(text(body)).toContain('This cannot be undone');
    expect(fake.calls).not.toContain(`retire:${WITHHELD.fingerprint}`);
    dialogButton(body, 'Retire the key').click();
    await settle(r.fixture);
    expect(fake.calls).toContain(`retire:${WITHHELD.fingerprint}`);
    expect(states(r.root)).toEqual(['primary', 'retired']);
  });

  it('R-UI-290 a reinstate the server refuses is shown in words and the list is read again', async () => {
    const { r, fake } = await render([PRIMARY_KEY, NEXT, WITHHELD]);
    fake.failure = new ApiError(409, { code: 'signing_key_state', detail: 'x' }, null);
    await chooseFor(r, WITHHELD, 'Reinstate');
    expect(text(r.root.querySelector('[data-testid="signing-key-error"]')!)).toContain('not in a state that allows this');
    expect(fake.calls.filter((c) => c === 'list').length).toBe(2);
  });

  it('R-UI-290 R-UI-216 a failed read shows the error with a retry, which keeps it in place while it reads again', async () => {
    const { r } = await render([PRIMARY_KEY], true, new ApiError(503, { code: 'unavailable', detail: 'down' }, null));
    expect(r.root.querySelector('[role="alert"]')).not.toBeNull();
    expect(rows(r.root)).toEqual([]);
    buttonByText(r.root, 'Retry').click();
    r.fixture.detectChanges();
    expect(r.root.querySelector('[data-testid="error-notice"]')?.textContent).toContain('Trying again.');
    await settle(r.fixture);
    expect(states(r.root)).toEqual(['primary']);
  });

  it('R-API-089 the refusals of the key operations have a sentence each; others have none', () => {
    const e = (code: string) => new ApiError(409, { code, detail: '' }, null);
    expect(keyErrorText(e('signing_key_known'))).toContain('already known');
    expect(keyErrorText(e('signing_key_unsupported'))).toContain('3072');
    expect(keyErrorText(e('signing_key_state'))).toContain('no next key to promote');
    expect(keyErrorText(e('internal'))).toBeNull();
  });

  it('R-UI-290 R-RPM-008 under announce the panel says the next key is announced and signs nothing, and since when', async () => {
    const next = signingKey('B7C1000000000000000000000000000000001122', 'next', { createdAt: '2026-11-05T09:00:00Z' });
    const { r } = await render([PRIMARY_KEY, next], true, undefined, 'announce');
    expect(text(r.root)).toContain('signed by its primary key alone');
    expect(text(r.root)).not.toContain('Both keys sign');
    const overlap = r.root.querySelector('[data-testid="signing-overlap"]')!;
    expect(text(overlap)).toContain('The next key is announced since');
    expect(overlap.querySelector('time')?.getAttribute('datetime')).toBe(next.createdAt);
    expect(rows(r.root)[1]!.querySelector('.badge')?.getAttribute('title')).toContain('signs nothing');
    await expectAccessible(r.root);
  });

  it('R-UI-290 R-RPM-008 an RPM client fetches the key file again to the path the setup wrote it to, its token off the command line', () => {
    const url = 'https://quader.example.net/api/rpm/web/rpm-local/signing-key.asc';
    const lines = keyRefetchCommand('rpm', 'web/rpm-local', url)!.split('\n');
    expect(lines[0]).toBe(
      `printf 'user = "%s:%s"\\n' quader "\${QUADER_TOKEN}" | sudo curl -fsS --config - -o /etc/pki/rpm-gpg/RPM-GPG-KEY-quader-web-rpm-local ${url}`,
    );
    expect(lines[1]).toBe(
      'sudo rpm --import /etc/pki/rpm-gpg/RPM-GPG-KEY-quader-web-rpm-local  # zypper',
    );
    expect(keyRefetchCommand('deb', 'web/deb-local', url)).toBeNull();
    expect(keyRefetchCommand('rpm', 'web/rpm-local', null)).toBeNull();
  });

  it('R-UI-290 names the key file clients fetch by its address, with a copy action', async () => {
    const { r } = await render();
    const file = r.root.querySelector('[data-testid="signing-key-file"]')!;
    expect(file.querySelector('code')?.textContent).toBe('https://quader.example.net/api/deb/web/deb-local/signing-key.asc');
    expect(file.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe("Copy the key file's address");
  });

  it('R-EP-005 R-UI-290 the key file stands on the host the repository\'s clients use, and none is named without one', async () => {
    const { r } = await render(undefined, true, undefined, undefined, addressOf('deb', 'web/deb-local', 'https://clients.example.com:8443'));
    expect(r.root.querySelector('[data-testid="signing-key-file"] code')?.textContent).toBe('https://clients.example.com:8443/api/deb/web/deb-local/signing-key.asc');
    const none = await render(undefined, true, undefined, undefined, null);
    expect(states(none.r.root)).toEqual(['primary']);
    expect(none.r.root.querySelector('[data-testid="signing-key-file"]')).toBeNull();
  });

  it('R-UI-290 R-APK-011 an apk repository names one key file per served key, its public keys, the key id beside the fingerprint, and the rules of its RSA key', async () => {
    const id = 'a1b2c3d4'.repeat(4);
    const primary = signingKey('ab'.repeat(32), 'primary', { kind: 'rsa', algorithm: 1, bits: 4096, keyName: 'alpine-local-a1b2c3d4.rsa.pub', keyId: id, boundSince: null });
    const next = signingKey('cd'.repeat(32), 'next', { kind: 'rsa', algorithm: 1, bits: 4096, keyName: 'alpine-local-0f0e0d0c.rsa.pub', keyId: '0f0e0d0c'.repeat(4), boundSince: null, keyCreatedAt: '2026-11-05T08:00:00Z' });
    const retired = signingKey('ef'.repeat(32), 'retired', { kind: 'rsa', algorithm: 1, bits: 4096, keyName: 'alpine-local-99999999.rsa.pub', keyId: '9'.repeat(32), boundSince: null });
    const apk = (keys: SigningKey[]) =>
      renderScreen(RepositorySigningKeys, {
        inputs: { key: 'web/alpine-local', canManage: true, address: addressOf('apk', 'web/alpine-local'), format: { ...DEB_FORMAT, name: 'apk', protocolBasePath: DEB_FORMAT.protocolBasePath.replace('deb', 'apk'), signingKeys: { kind: 'rsa', rotation: 'co-sign', remotes: false } } },
        setup: (get) => {
          const fake = get(SigningKeysApi) as FakeSigningKeysApi;
          fake.keys = keys;
          fake.kind = 'rsa';
        },
      });
    const r = await apk([primary, next, retired]);
    const files = [...r.root.querySelectorAll('[data-testid="signing-key-file"]')];
    expect(files.map((f) => f.querySelector('code')?.textContent)).toEqual([
      'https://quader.example.net/api/apk/web/alpine-local/-/keys/alpine-local-a1b2c3d4.rsa.pub',
      'https://quader.example.net/api/apk/web/alpine-local/-/keys/alpine-local-0f0e0d0c.rsa.pub',
    ]);
    expect(text(files[0]!)).toContain('Key file of the primary key');
    expect(text(files[1]!)).toContain('Key file of the next key');
    expect(text(rows(r.root)[0]!)).toContain('RSA 4096');
    // An RSA key is a public key, not an OpenPGP certificate.
    const folds = [...r.root.querySelectorAll<HTMLElement>('quader-public-keys quader-disclosure')];
    expect(folds.map((f) => text(f.querySelector('button.inline-toggle')!))).toEqual(['chevron_rightPublic keyPrimary', 'chevron_rightPublic keyNext']);
    expect(folds[0]!.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy public key');
    rows(r.root)[0]!.querySelector<HTMLButtonElement>('th quader-hash-details button')!.focus();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-detail-popover-panel')!)).toContain('Key ID' + id);
    await expectAccessible(r.root);
    r.fixture.destroy();
    // Without a next key the import is offered; it asks for apk's PEM key, and a refusal names its rules.
    const alone = await apk([primary]);
    buttonByText(alone.root, 'Import a key').click();
    await settle(alone.fixture);
    expect(text(alone.root.querySelector('label[for="signing-import-key"]')!)).toBe('PEM private key');
    expect(keyErrorText(new ApiError(422, { code: 'signing_key_unsupported', detail: '' }, null), 'rsa')).toContain('2048 to 8192');
  });

  it('R-UI-290 R-HEX-006 a Hex repository names its one public_key file and, as a detail, the fingerprint Mix prints', async () => {
    const mix = 'SHA256:O1LOYhHFW4kcrblKAxROaDEzLD8bn1seWbe5tq8TRsk';
    const primary = signingKey('ab'.repeat(32), 'primary', { kind: 'rsa', algorithm: 1, bits: 2048, sshFingerprint: mix, boundSince: null });
    const next = signingKey('cd'.repeat(32), 'next', { kind: 'rsa', algorithm: 1, bits: 2048, sshFingerprint: null, boundSince: null });
    const hex = (keys: SigningKey[]) =>
      renderScreen(RepositorySigningKeys, {
        inputs: { key: 'web/hex-local', canManage: true, address: addressOf('hex', 'web/hex-local'), format: { ...DEB_FORMAT, name: 'hex', protocolBasePath: DEB_FORMAT.protocolBasePath.replace('deb', 'hex'), signingKeys: { kind: 'rsa', rotation: 'announce', remotes: true } } },
        setup: (get) => {
          const fake = get(SigningKeysApi) as FakeSigningKeysApi;
          fake.keys = keys;
          fake.kind = 'rsa';
        },
      });
    const r = await hex([primary, next]);
    const files = [...r.root.querySelectorAll('[data-testid="signing-key-file"]')];
    // The client holds one key: the file is the primary's alone, also while a next key waits.
    expect(files.map((f) => f.querySelector('code')?.textContent)).toEqual(['https://quader.example.net/api/hex/web/hex-local/public_key']);
    expect(text(files[0]!)).toContain('Public key file');
    // The fingerprint stands in the key's details, never in its row's text (R-UI-283).
    expect(text(rows(r.root)[0]!)).not.toContain(mix);
    rows(r.root)[0]!.querySelector<HTMLButtonElement>('th quader-hash-details button')!.focus();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-detail-popover-panel')!)).toContain('Fingerprint in Mix' + mix);
    await expectAccessible(r.root);
  });
});
