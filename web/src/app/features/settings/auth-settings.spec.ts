import { TestBed } from '@angular/core/testing';
import { AuthSettingsApi } from '../../api/auth-settings-api';
import { FakeAuthSettingsApi, FakeIdentityApi, problem, sampleAuthSettings } from '../../api/testing/access-fakes';
import { IdentityApi } from '../../api/identity-api';
import { answerOf, browserStorage, button, buttonByText, helpSigns, renderScreen, settle, text, typeInto } from '../../testing/screen';
import { seriousViolations } from '../../testing/axe';
import { AuthSettings } from './auth-settings';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

/** The "Save changes" button of one group; its accessible name carries the group (Q-UI-222). */
const saveButton = (root: ParentNode, group: string): HTMLButtonElement =>
  button(root, new RegExp(`^\\s*Save changes\\s+\\(${group}\\)\\s*$`));
const saveTokens = (root: ParentNode): HTMLButtonElement => saveButton(root, 'token lifetimes');

describe('Authentication settings (R-UI-031)', () => {
  beforeEach(() => browserStorage.clear('session'));

  it('R-UI-031 shows the runtime values with their ceilings and the read-only status, and passes axe', async () => {
    const { root } = await renderScreen(AuthSettings);
    const t = text(root);
    // R-AUTH-044: no setting for new users; a group or the user's own flag makes a person external.
    expect(t).not.toContain('New users are external');
    expect(root.querySelector('quader-checkbox')).toBeNull();
    expect(t).not.toContain('without a credential');
    expect(t).toContain('Ceiling from the Helm configuration: 365 days');
    expect(t).toContain('Corporate SSO');
    expect(t).toContain('discovery document loaded');
    expect(t).toContain('Idle timeout');
    expect(t).toContain('1 hour');
    expect(t).toContain('HTTP Basic');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTH-040 the break-glass status names a missing, unusable or replaced password instead of saying only Enabled', async () => {
    const withPassword = (passwordStatus: 'ok' | 'not_configured' | 'unusable' | 'superseded' | 'not_applicable', enabled = true) => ({
      setup: (get: <A>(token: abstract new (...args: never[]) => A) => A) => {
        const api = get(AuthSettingsApi) as FakeAuthSettingsApi;
        const s = sampleAuthSettings();
        api.stored = {
          ...s,
          settings: {
            ...s.settings,
            status: { ...s.settings.status, breakGlass: { ...s.settings.status.breakGlass, enabled, passwordStatus, lockedUntil: null, rpId: null, securityKeys: [] } },
          },
        };
      },
    });
    const ok = await renderScreen(AuthSettings, withPassword('ok'));
    expect(text(ok.root)).toContain('Enabled.');
    expect(text(ok.root)).not.toContain('No password');

    const missing = await renderScreen(AuthSettings, withPassword('not_configured'));
    expect(text(missing.root)).toContain('No password is configured');
    // The key as the Helm configuration has it (R-UI-268): the chart sets the password file from this Secret.
    expect(text(missing.root)).toContain('secrets.breakGlass of the Helm configuration names no Secret');
    expect(text(missing.root)).toContain('Every local sign-in is refused');

    const unusable = await renderScreen(AuthSettings, withPassword('unusable'));
    expect(text(unusable.root)).toContain('password file is not usable');
    expect(text(unusable.root)).toContain('Every local sign-in is refused');

    // R-AUTH-014 Q-AUTH-610: the replica that answered holds a password another replica's newer one replaced.
    const superseded = await renderScreen(AuthSettings, withPassword('superseded'));
    expect(text(superseded.root)).toContain('This replica still holds a replaced password.');
    expect(text(superseded.root)).toContain('Every local sign-in here is refused until the rotated Secret reaches it');
    expect(helpSigns(superseded.root)).toContainEqual([
      'About Replaced password of the local administrator',
      'Kubernetes brings a rotated Secret to each pod within about two minutes. If this stays, restart the pod of this replica.',
    ]);
    expect(await seriousViolations(superseded.root)).toEqual([]);

    const off = await renderScreen(AuthSettings, withPassword('not_applicable', false));
    expect(text(off.root)).toContain('Disabled.');
    expect(text(off.root)).not.toContain('Every local sign-in is refused');
  });

  it('R-AUTH-048 the declared keys of the local administrator are listed read-only from the Helm configuration, with the way to another', async () => {
    const withKeys = (securityKeys: { name: string; credentialId: string; algorithm: 'ES256' | 'EdDSA' | 'RS256' }[], rpId: string | null) => ({
      setup: (get: <A>(token: abstract new (...args: never[]) => A) => A) => {
        const api = get(AuthSettingsApi) as FakeAuthSettingsApi;
        const s = sampleAuthSettings();
        api.stored = {
          ...s,
          settings: {
            ...s.settings,
            status: { ...s.settings.status, breakGlass: { ...s.settings.status.breakGlass, enabled: true, passwordStatus: 'ok', lockedUntil: null, rpId, securityKeys } },
          },
        };
      },
    });
    const two = await renderScreen(
      AuthSettings,
      withKeys(
        [
          { name: 'safe-a', credentialId: 'Xk3vQ2bN8sWm1pLr7tYc0A', algorithm: 'ES256' },
          { name: 'team-passkey', credentialId: 'pQ9w', algorithm: 'EdDSA' },
        ],
        location.hostname,
      ),
    );
    const rows = [...two.root.querySelectorAll('quader-data-table.security-keys tbody tr')].map((tr) =>
      [...tr.querySelectorAll('th, td')].map((c) => text(c)).join(' '),
    );
    expect(rows).toEqual(['safe-a ES256 Xk3vQ2bN8sWm1pLr7tYc0A', 'team-passkey EdDSA pQ9w']);
    expect(text(two.root)).toContain('config.auth.break_glass.security_keys of the Helm configuration');
    expect(text(two.root)).toContain(`Security keys answer at ${location.hostname}`);
    expect(text(two.root)).not.toContain('where no key signs in');
    const another = [...two.root.querySelectorAll('a')].find((a) => text(a) === 'Register another security key');
    expect(another?.getAttribute('href')).toBe('/login/security-key');
    expect(await seriousViolations(two.root)).toEqual([]);

    // Without a key the password alone signs in (Q-AUTH-616): said as a warning, with the way to the first key.
    const none = await renderScreen(AuthSettings, withKeys([], 'quader.example.com'));
    expect(none.root.querySelector('quader-data-table.security-keys')).toBeNull();
    expect(text(none.root)).toContain('The password alone signs in: no security key is declared.');
    // A page open at another host than the relying party ID: a key registered here would not sign in (H-2587).
    expect(text(none.root)).toContain(`This page is open at ${location.hostname}, where no key signs in: register and sign in at quader.example.com.`);
  });

  it('R-AUTH-040 the status section opens by itself while the break-glass account cannot sign in, and otherwise stays as it is left', async () => {
    type PasswordStatus = 'ok' | 'not_configured' | 'unusable' | 'superseded' | 'not_applicable';
    const withPassword = (passwordStatus: PasswordStatus, enabled = true) => ({
      setup: (get: <A>(token: abstract new (...args: never[]) => A) => A) => {
        const api = get(AuthSettingsApi) as FakeAuthSettingsApi;
        const s = sampleAuthSettings();
        api.stored = {
          ...s,
          settings: { ...s.settings, status: { ...s.settings.status, breakGlass: { ...s.settings.status.breakGlass, enabled, passwordStatus, lockedUntil: null, rpId: null, securityKeys: [] } } },
        };
      },
    });
    const statusToggle = (root: ParentNode): HTMLButtonElement =>
      [...root.querySelectorAll<HTMLButtonElement>('button[aria-expanded]')].find((b) => text(b).endsWith('Status'))!;

    for (const passwordStatus of ['not_configured', 'unusable', 'superseded'] as const) {
      const { root } = await renderScreen(AuthSettings, withPassword(passwordStatus));
      expect(statusToggle(root).getAttribute('aria-expanded'), passwordStatus).toBe('true');
    }
    for (const [passwordStatus, enabled] of [['ok', true], ['not_applicable', false]] as const) {
      const { root } = await renderScreen(AuthSettings, withPassword(passwordStatus, enabled));
      expect(statusToggle(root).getAttribute('aria-expanded'), passwordStatus).toBe('false');
    }

    // Opened by itself, closed by the person: it stays closed.
    const { fixture, root } = await renderScreen(AuthSettings, withPassword('superseded'));
    statusToggle(root).click();
    await settle(fixture);
    expect(statusToggle(root).getAttribute('aria-expanded')).toBe('false');
    // Opened by the person while nothing is wrong: it stays open.
    const ok = await renderScreen(AuthSettings, withPassword('ok'));
    statusToggle(ok.root).click();
    await settle(ok.fixture);
    expect(statusToggle(ok.root).getAttribute('aria-expanded')).toBe('true');
  });

  it('R-API-013 saves a merge patch of the changed members with the loaded ETag', async () => {
    const { fixture, root, get } = await renderScreen(AuthSettings);
    typeInto(root, 'Default lifetime (days)', '30');
    await settle(fixture);
    saveTokens(root).click();
    await settle(fixture);
    const api = get(AuthSettingsApi) as FakeAuthSettingsApi;
    expect(api.patches).toHaveLength(1);
    expect(api.patches[0]).toEqual({ patch: { tokens: { pat: { defaultTTLSeconds: 2_592_000 } } }, etag: '"100"' });
    expect(api.stored.etag).toBe('"101"');
  });

  it('R-UI-031 the token lifetimes are open from the start and Save changes waits for an edit', async () => {
    const { fixture, root } = await renderScreen(AuthSettings);
    expect(root.querySelector('quader-disclosure [aria-expanded]')?.getAttribute('aria-expanded')).toBe('true');
    expect(saveTokens(root).disabled).toBe(true);
    typeInto(root, 'Default lifetime (days)', '30');
    await settle(fixture);
    expect(saveTokens(root).disabled).toBe(false);
  });

  it('R-AUTH-040 without settings:write the lifetimes are shown but cannot be changed', async () => {
    const { root } = await renderScreen(AuthSettings, { capabilities: ['settings:read'] });
    expect(root.querySelector<HTMLInputElement>('input[name="patDefault"]')!.readOnly).toBe(true);
    expect(() => saveTokens(root)).toThrow();
  });

  it('R-UI-042 a 412 opens the conflict dialog; Overwrite sends my patch with the ETag read now', async () => {
    const { fixture, root, get } = await renderScreen(AuthSettings);
    const api = get(AuthSettingsApi) as FakeAuthSettingsApi;
    // Someone else changed the settings after this screen loaded.
    await api.patch({ tokens: { expiryNoticeSeconds: 86_400 } }, '"100"');
    typeInto(root, 'Default lifetime (days)', '30');
    await settle(fixture);
    saveTokens(root).click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-conflict-dialog') as HTMLElement;
    expect(dialog).toBeTruthy();
    await answerOf(fixture, () => buttonByText(dialog, 'Overwrite').click());
    expect(api.stored.settings.tokens.pat.defaultTTLSeconds).toBe(2_592_000);
    expect(api.stored.etag).toBe('"102"');
  });

  it('R-UI-042 a field problem of the answer shows next to the field', async () => {
    const { fixture, root, get } = await renderScreen(AuthSettings);
    (get(AuthSettingsApi) as FakeAuthSettingsApi).failure = problem(400, 'exceeds_ceiling', {
      errors: [{ pointer: '/tokens/pat/maxTTLSeconds', code: 'out_of_range', min: 60, max: 31_536_000, unit: 'seconds' }],
    });
    typeInto(root, 'Maximum lifetime (days)', '9999');
    await settle(fixture);
    saveTokens(root).click();
    await settle(fixture);
    expect(text(root.querySelector('.field-error')!)).toContain('Enter a lifetime from 1 minute to 365 days.');
  });

  it('R-UI-042 recent authentication keeps the entries as a draft and restores them after sign-in', async () => {
    const { fixture, root, get } = await renderScreen(AuthSettings);
    (get(AuthSettingsApi) as FakeAuthSettingsApi).failure = problem(401, 'reauthentication_required');
    typeInto(root, 'Default lifetime (days)', '30');
    await settle(fixture);
    saveTokens(root).click();
    await settle(fixture);
    const drafts = browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:'));
    expect(drafts).toHaveLength(1);

    // The sign-in returns to the same route: a new instance picks the draft up.
    const again = await renderScreen(AuthSettings);
    expect(
      again.root.querySelector<HTMLInputElement>('input[name="patDefault"]')!.value,
    ).toBe('30');
    expect(text(again.root)).toBeDefined();
  });

  it('R-UI-005 without settings:write the values are read only and there is no save button', async () => {
    const { root } = await renderScreen(AuthSettings, { capabilities: ['settings:read'] });
    expect(root.textContent).not.toContain('Save changes');
    expect(root.querySelector<HTMLInputElement>('input[name="patDefault"]')!.readOnly).toBe(true);
  });
  it('R-UI-032 a locked local administrator opens the status with its lockout rule and Unlock for an administrator; the identity provider owns the rest', async () => {
    const locked = {
      setup: (get: <A>(token: abstract new (...args: never[]) => A) => A) => {
        const api = get(AuthSettingsApi) as FakeAuthSettingsApi;
        const s = sampleAuthSettings();
        const breakGlass = { ...s.settings.status.breakGlass, lockedUntil: '2026-12-14T10:15:00Z' };
        api.stored = { ...s, settings: { ...s.settings, status: { ...s.settings.status, breakGlass } } };
      },
    };
    const { fixture, root } = await renderScreen(AuthSettings, locked);
    const t = text(root);
    expect(t).toContain('Multi-factor authentication, password expiry and password rules are set at your identity provider');
    expect(t).toContain('Locked until');
    expect(t).toContain('Locks for 15 minutes after 5 failed sign-ins within 15 minutes.');
    expect(root.querySelector('a[href$="/admin/settings/general"]')).not.toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
    const identity = TestBed.inject(IdentityApi) as FakeIdentityApi;
    buttonByText(root, 'Unlock').click();
    await settle(fixture);
    expect(identity.calls).toContain('unlockUser admin');

    // Only an administrator unlocks (`role: admin` of the operation).
    const reader = await renderScreen(AuthSettings, { ...locked, capabilities: ['settings:read'] });
    expect(text(reader.root)).toContain('Locked until');
    expect([...reader.root.querySelectorAll('button')].some((b) => text(b) === 'Unlock')).toBe(false);
  });
});
