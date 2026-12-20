import { IdentityApi } from '../../api/identity-api';
import { PreferencesApi } from '../../api/preferences-api';
import { SessionsApi } from '../../api/sessions-api';
import { TokensApi } from '../../api/tokens-api';
import {
  FakeIdentityApi,
  FakeSessionsApi,
  FakeTokensApi,
  SECRET_VALUE,
  problem,
  sampleToken,
  sampleUser,
} from '../../api/testing/access-fakes';
import { FakePreferencesApi, FakeSessionApi } from '../../api/testing/fakes';
import { SessionApi } from '../../api/session-api';
import { answerOf, buttonByText, renderScreen, settle, text, typeInto, browserStorage, storedText } from '../../testing/screen';
import { seriousViolations } from '../../testing/axe';
import { Profile } from './profile';
import { Preferences } from './preferences';
import { PreferencesStore } from '../../core/preferences-store';
import { ThemeStore } from '../../core/theme-store';
import { timeFormat } from '../../shared/time-format';
import { ProfileSessions } from './profile-sessions';
import { ProfileTokens } from './profile-tokens';
import { SCOPE_CHECK_DEBOUNCE_MS } from '../../shared/access/token-form';

const scopeLabels = (form: HTMLElement): (string | undefined)[] =>
  Array.from(form.querySelectorAll('.scope > .radio')).map((l) => l.textContent?.trim());

function chooseScope(form: HTMLElement, label: string): void {
  const option = Array.from(form.querySelectorAll('.scope > .radio')).find((l) => l.textContent?.includes(label));
  option!.querySelector('input')!.dispatchEvent(new Event('change'));
}

function noAdministrator(get: <A>(token: abstract new (...args: never[]) => A) => A): void {
  (get(SessionApi) as FakeSessionApi).meResult = { roles: [], capabilities: [] };
}

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

describe('Profile (R-UI-029)', () => {
  beforeEach(() => {
    browserStorage.clear('local');
    browserStorage.clear('session');
  });

  it('R-UI-029 shows identity, groups with source and roles; it has no password, unlock or editable email', async () => {
    const { root } = await renderScreen(Profile);
    const t = text(root);
    expect(root.querySelector<HTMLInputElement>('input[name="displayName"]')?.value).toBe('Alice Example');
    expect(t).toContain('team-web');
    expect(t).toContain('oidc:corp');
    expect(t).toContain('admin');
    expect(root.querySelector('input[type="password"]')).toBeNull();
    expect(t).not.toContain('Unlock');
    // The email is a read-only field: it comes from the identity provider (Q-UI-333).
    expect(root.querySelector<HTMLInputElement>('input[name="email"]')?.readOnly).toBe(true);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-029 the profile is one column: identity as read-only fields, then quiet sections, Groups open only with a claim notice', async () => {
    const { root } = await renderScreen(Profile);
    expect(root.querySelector('section.card, dl.facts')).toBeNull();
    const sections = [...root.querySelectorAll('quader-disclosure')].map((d) => ({
      heading: d.querySelector('.heading')?.textContent?.replace('chevron_right', '').trim(),
      open: d.querySelector('.toggle')?.getAttribute('aria-expanded'),
    }));
    // The preferences are a page of their own in the user settings.
    expect(sections).toEqual([
      { heading: 'Groups', open: 'false' },
      { heading: 'System roles', open: 'false' },
    ]);
    expect(root.querySelector('select, form')).toBeNull();
    expect(root.querySelector('.tab-nav')).toBeNull();
    expect(root.querySelector<HTMLInputElement>('input[name="username"]')?.readOnly).toBe(true);
  });

  it('R-AUTH-008 a missing group claim is a status notice that names the provider and the reason', async () => {
    const { root } = await renderScreen(Profile, {
      setup: (get) =>
        ((get(IdentityApi) as FakeIdentityApi).meResult = sampleUser({
          groupClaimMissing: { provider: 'corp', reason: 'absent', since: '2026-11-18T09:12:00Z', onMissingClaim: 'clear' },
        })),
    });
    const notice = root.querySelector('p[role="status"]') as HTMLElement;
    expect(text(notice)).toContain('corp');
    expect(text(notice)).toContain('carried no group claim');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTH-008 no notice without the missing claim', async () => {
    const { root } = await renderScreen(Profile);
    expect(root.querySelector('p[role="status"]')).toBeNull();
  });

  it('R-UI-252 while nothing of the page is read, the whole page loads in its middle, and no section stands beside it', async () => {
    const never = <T>(): Promise<T> => new Promise<T>(() => undefined);
    const { root } = await renderScreen(Profile, {
      loading: true,
      setup: (get) => {
        (get(IdentityApi) as FakeIdentityApi).me = never;
      },
    });
    const loading = root.querySelector('quader-loading');
    expect(loading?.classList).toContain('quader-loading-page');
    expect(text(loading!)).toBe('Loading your account.');
    expect(root.querySelector('quader-disclosure')).toBeNull();
  });
});

describe('Preferences (R-UI-029, R-API-021)', () => {
  beforeEach(() => {
    browserStorage.clear('local');
    browserStorage.clear('session');
  });
  afterEach(() => {
    document.documentElement.removeAttribute('data-scheme');
    document.documentElement.removeAttribute('data-theme');
  });

  const modes = (root: HTMLElement): HTMLButtonElement[] => [...root.querySelectorAll<HTMLButtonElement>('[data-testid="preferences-mode"] button')];
  const mode = (root: HTMLElement, name: string): HTMLButtonElement => modes(root).find((b) => b.textContent?.includes(name))!;
  const words = (b: HTMLElement): string => {
    const copy = b.cloneNode(true) as HTMLElement;
    copy.querySelectorAll('[aria-hidden="true"]').forEach((n) => n.remove());
    return copy.textContent?.trim() ?? '';
  };

  it('R-UI-029 the mode is three buttons Light, Dark and System under Mode, System pressed by default', async () => {
    const { root } = await renderScreen(Preferences);
    expect(root.querySelector('h1')?.textContent?.trim()).toBe('Preferences');
    const group = root.querySelector<HTMLElement>('[data-testid="preferences-mode"]')!;
    expect(group.getAttribute('role')).toBe('group');
    expect(group.classList).toContain('segmented');
    expect(root.querySelector(`#${group.getAttribute('aria-labelledby')}`)?.textContent?.trim()).toBe('Mode');
    expect(modes(root).map(words)).toEqual(['Light', 'Dark', 'System']);
    expect(modes(root).map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'false', 'true']);
    expect(root.querySelector('.tab-nav')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
  });

  const themes = (root: HTMLElement): HTMLButtonElement[] => [...root.querySelectorAll<HTMLButtonElement>('[data-testid="preferences-theme"] button')];

  it('R-UI-293 the theme is three buttons Cold, Warm and the installation default under Theme, which names the theme it is now', async () => {
    const { root } = await renderScreen(Preferences);
    const group = root.querySelector<HTMLElement>('[data-testid="preferences-theme"]')!;
    expect(group.classList).toContain('segmented');
    expect(root.querySelector(`#${group.getAttribute('aria-labelledby')}`)?.textContent?.trim()).toBe('Theme');
    expect(themes(root).map(words)).toEqual(['Cold', 'Warm', 'Default (Warm)']);
    expect(themes(root).map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'false', 'true']);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-293 saves the theme, which the view shows at once; the installation default follows the installation\'s theme', async () => {
    const { fixture, root, get } = await renderScreen(Preferences);
    const prefs = get(PreferencesApi) as FakePreferencesApi;
    themes(root)[0]!.click();
    await settle(fixture);
    // Nothing applies before Save preferences.
    expect(get(ThemeStore).theme()).toBe('warm');
    buttonByText(root, 'Save preferences').click();
    await settle(fixture);
    expect(prefs.stored.theme).toBe('cold');
    expect(prefs.stored.scheme).toBeNull();
    expect(document.documentElement.getAttribute('data-theme')).toBe('cold');
    get(ThemeStore).adoptInstallation('cold');
    themes(root)[2]!.click();
    await settle(fixture);
    expect(words(themes(root)[2]!)).toBe('Default (Cold)');
    buttonByText(root, 'Save preferences').click();
    await settle(fixture);
    expect(prefs.stored.theme).toBeNull();
    expect(document.documentElement.getAttribute('data-theme')).toBe('cold');
    get(ThemeStore).adoptInstallation('warm');
    await settle(fixture);
    expect(document.documentElement.getAttribute('data-theme')).toBe('warm');
  });

  it('R-UI-085 the Language and Time format selects take one field width, whatever their options say', async () => {
    const { root } = await renderScreen(Preferences);
    const widths = [...root.querySelectorAll('quader-select-field select')].map((s) => [...s.classList].filter((c) => c.startsWith('field-w-')));
    expect(widths).toEqual([['field-w-name'], ['field-w-name']]);
  });

  it('R-API-012 saves the mode with the loaded ETag, and the view shows it at once, also after a toggle of the top bar', async () => {
    const { fixture, root, get } = await renderScreen(Preferences);
    // The top bar's toggle switched the view to dark for now (R-UI-002).
    get(PreferencesStore).toggleScheme();
    expect(document.documentElement.getAttribute('data-scheme')).toBe('dark');
    mode(root, 'Light').click();
    await settle(fixture);
    expect(modes(root).map((b) => b.getAttribute('aria-pressed'))).toEqual(['true', 'false', 'false']);
    // Nothing is stored before Save preferences.
    const prefs = get(PreferencesApi) as FakePreferencesApi;
    expect(prefs.stored.revision).toBe(1);
    buttonByText(root, 'Save preferences').click();
    await settle(fixture);
    expect(prefs.stored.scheme).toBe('light');
    expect(prefs.stored.revision).toBe(2);
    expect(document.documentElement.getAttribute('data-scheme')).toBe('light');
    mode(root, 'System').click();
    await settle(fixture);
    buttonByText(root, 'Save preferences').click();
    await settle(fixture);
    expect(prefs.stored.scheme).toBeNull();
    expect(document.documentElement.hasAttribute('data-scheme')).toBe(false);
  });

  it('R-UI-250 the time format is a preference: saved with the account, in force at once, and reset to the installation default', async () => {
    const { fixture, root, get } = await renderScreen(Preferences);
    const prefs = get(PreferencesApi) as FakePreferencesApi;
    const select = root.querySelector<HTMLSelectElement>('select[name="timeFormat"]')!;
    // The installation's default first, then every form with today's time as its example.
    expect([...select.options].map((o) => o.value)).toEqual(['', 'dmy-weekday', 'dmy', 'iso', 'dmy-slash', 'mdy', 'locale']);
    expect(select.options[0]!.textContent).toMatch(/^\d\d\.\d\d\.\d{4} \d\d:\d\d:\d\d \(\w{3}\.\) — Installation default$/);
    expect(select.options[3]!.textContent).toMatch(/^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d — ISO 8601$/);
    typeInto(root, 'Time format', 'iso');
    await settle(fixture);
    buttonByText(root, 'Save preferences').click();
    await settle(fixture);
    expect(prefs.stored.timeFormat).toBe('iso');
    expect(timeFormat()).toBe('iso');
    typeInto(root, 'Time format', '');
    await settle(fixture);
    buttonByText(root, 'Save preferences').click();
    await settle(fixture);
    expect(prefs.stored.timeFormat).toBeNull();
    expect(timeFormat()).toBe('dmy-weekday');
  });

  it('R-UI-252 while the preferences are read, the page loads in its middle', async () => {
    const never = <T>(): Promise<T> => new Promise<T>(() => undefined);
    const { root } = await renderScreen(Preferences, {
      loading: true,
      setup: (get) => {
        (get(PreferencesApi) as FakePreferencesApi).load = never;
      },
    });
    const loading = root.querySelector('quader-loading');
    expect(loading?.classList).toContain('quader-loading-page');
    expect(text(loading!)).toBe('Loading your preferences.');
    expect(root.querySelector('form')).toBeNull();
  });

  it('R-UI-042 a 412 on the preferences opens the conflict dialog and Overwrite stores mine', async () => {
    const { fixture, root, get } = await renderScreen(Preferences);
    const prefs = get(PreferencesApi) as FakePreferencesApi;
    // Someone else saved in between.
    await prefs.patch({ keyboardShortcuts: true }, '"1"');
    mode(root, 'Light').click();
    await settle(fixture);
    buttonByText(root, 'Save preferences').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-conflict-dialog') as HTMLElement;
    expect(dialog).toBeTruthy();
    expect(text(dialog)).toContain('Changed by someone else');
    await answerOf(fixture, () => buttonByText(dialog, 'Overwrite').click());
    expect(prefs.stored.scheme).toBe('light');
    expect(prefs.stored.revision).toBe(3);
  });
});

describe('Personal tokens (R-UI-029)', () => {
  beforeEach(() => {
    browserStorage.clear('local');
    browserStorage.clear('session');
  });

  it('R-UI-029 lists own tokens and marks the ones that expire within seven days', async () => {
    const soon = new Date(Date.now() + 3 * 86_400_000).toISOString();
    const { root } = await renderScreen(ProfileTokens, {
      setup: (get) => {
        (get(TokensApi) as FakeTokensApi).tokenList = [sampleToken({ description: 'laptop', expiresAt: soon })];
      },
    });
    expect(text(root)).toContain('laptop');
    expect(text(root)).toContain('Expires soon');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-029 revoking all tokens is a danger button last on the page, in a closed section Advanced, and asks first', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    // Not in the toolbar above the list: a destructive bulk action comes last (ui-style-guide.md).
    expect([...root.querySelectorAll('.toolbar button')].map((b) => b.textContent?.trim())).not.toContain('Revoke all tokens');
    const advanced = [...root.querySelectorAll('quader-disclosure')].at(-1)!;
    expect(text(advanced)).toContain('Advanced');
    const revoke = [...advanced.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Revoke all tokens')!;
    expect(revoke.classList.contains('btn-danger')).toBe(true);
    expect(text(advanced)).toContain('This cannot be undone.');
    revoke.click();
    await settle(fixture);
    const confirm = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(confirm.textContent).toContain('Revoke all tokens?');
    await answerOf(fixture, () => buttonByText(confirm, 'Revoke all').click());
    expect((get(TokensApi) as FakeTokensApi).calls).toContain('revokeAllOwn');
  });

  it('R-EP-011 the personal token form offers only the endpoints that accept personal tokens', async () => {
    // The fake "customers" endpoint accepts service-account tokens only (Q-EP-10): a personal token bound
    // to it would work nowhere, and the server refuses it with 400 invalid_scope.
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    const form = root.querySelector('quader-token-form') as HTMLElement;
    const names = Array.from(form.querySelectorAll('.endpoints quader-checkbox')).map((e) => e.textContent?.trim());
    expect(names).toEqual(['default']);
    typeInto(form, 'Description', 'bound pat');
    form.querySelector<HTMLInputElement>('.endpoints input[type="checkbox"]')!.click();
    await settle(fixture);
    buttonByText(form, 'Create token').click();
    await settle(fixture);
    expect((get(TokensApi) as FakeTokensApi).lastRequest?.scope).toEqual({ inherit: true, endpoints: ['default'] });
  });

  it('R-UI-029 creates a token, shows its value once with copy and warning, and keeps it out of storage', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    expect(await seriousViolations(root)).toEqual([]);
    typeInto(root.querySelector('quader-token-form')!, 'Description', 'laptop npm');
    buttonByText(root.querySelector('quader-token-form')!, 'Create token').click();
    await settle(fixture);
    const tokens = get(TokensApi) as FakeTokensApi;
    expect(tokens.calls).toContain('create laptop npm');
    expect(tokens.lastRequest?.scope).toEqual({ inherit: true });
    expect(tokens.keys[0]).toMatch(/^[0-9a-f-]{36}$/);

    const secret = root.querySelector('quader-token-secret') as HTMLElement;
    const input = secret.querySelector('input') as HTMLInputElement;
    expect(input.type).toBe('password');
    expect(input.getAttribute('autocomplete')).toBe('off');
    expect(input.getAttribute('spellcheck')).toBe('false');
    expect(input.value).toBe(SECRET_VALUE);
    expect(text(secret)).toContain('cannot be retrieved again');
    expect(await seriousViolations(root)).toEqual([]);

    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    buttonByText(secret, 'Copy').click();
    await settle(fixture);
    expect(writeText).toHaveBeenCalledWith(SECRET_VALUE);

    expect(storedText()).not.toContain('qdr_');
    buttonByText(secret, 'I have copied it').click();
    await settle(fixture);
    expect(root.innerHTML).not.toContain(SECRET_VALUE);
  });

  it('R-AUTHZ-045 a token whose scope reads a Debian repository by package shows beside its value that its clients get no index', async () => {
    const { fixture, root } = await renderScreen(ProfileTokens, {
      setup: (get) => {
        (get(TokensApi) as FakeTokensApi).warnings = [
          { code: 'package_patterns_hide_index', pointer: '/scope/repositories/0', detail: 'the API sentence' },
        ];
      },
    });
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    typeInto(root.querySelector('quader-token-form')!, 'Description', 'apt mirror');
    buttonByText(root.querySelector('quader-token-form')!, 'Create token').click();
    await settle(fixture);
    const secret = text(root.querySelector('quader-token-secret')!);
    expect(secret).toContain('The scope reads a Debian, RPM or Alpine repository by package: APT, dnf and apk get no index of it');
    expect(secret).not.toContain('the API sentence');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-AUTHZ-045 the form says before Create that a scope reading a Debian repository by package leaves its clients without an index', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    const api = get(TokensApi) as FakeTokensApi;
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    const form = root.querySelector('quader-token-form') as HTMLElement;
    const warning = 'This scope reads a Debian, RPM or Alpine repository by package: APT, dnf and apk would get no index of it';
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      // The change schedules the check, the pause lets it ask, and the answer is rendered.
      const pause = async (): Promise<void> => {
        await settle(fixture);
        await vi.advanceTimersByTimeAsync(SCOPE_CHECK_DEBOUNCE_MS);
        await settle(fixture);
      };
      chooseScope(form, 'Only the repositories');
      await settle(fixture);
      typeInto(form, 'Repositories', 'it/deb-internal');
      await pause();
      expect(api.validated).toEqual([]);
      typeInto(form, 'Package patterns (optional)', 'acme-*');
      await pause();
      expect(api.validated).toEqual([{ repositories: [{ repositories: ['it/deb-internal'], packages: { include: ['acme-*'] }, actions: ['read'] }] }]);
      expect(text(form)).toContain(warning);
      expect(api.validatedFor).toEqual([null]);
      typeInto(form, 'Repositories', 'it/npm-internal');
      await pause();
      expect(text(form)).not.toContain(warning);
      typeInto(form, 'Repositories', 'it/deb-internal');
      await pause();
      typeInto(form, 'Package patterns (optional)', '');
      await pause();
      expect(text(form)).not.toContain(warning);
      typeInto(form, 'Package patterns (optional)', 'acme-*');
      await pause();
      expect(api.validated).toHaveLength(4);
    } finally {
      vi.useRealTimers();
    }
    expect(text(form)).toContain(warning);
    expect(api.calls).toHaveLength(0);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-029 R-AUTH-024 an administrator chooses administrator rights, and the default stays without them', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    const form = root.querySelector('quader-token-form') as HTMLElement;
    expect(scopeLabels(form)).toEqual([
      'Administrator: everything on this installation',
      'All repository permissions of the owner, without administration',
      'Only the repositories and actions below',
    ]);
    expect(form.querySelectorAll<HTMLInputElement>('.scope > .radio input')[1]!.checked).toBe(true);
    typeInto(form, 'Description', 'docker');
    chooseScope(form, 'Administrator');
    await settle(fixture);
    buttonByText(form, 'Create token').click();
    await settle(fixture);
    expect((get(TokensApi) as FakeTokensApi).lastRequest?.scope).toEqual({ inherit: true, admin: true });
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-029 R-AUTH-024 a caller without the administrator role is not offered administrator rights', async () => {
    const { fixture, root } = await renderScreen(ProfileTokens, { setup: noAdministrator });
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    expect(scopeLabels(root.querySelector('quader-token-form') as HTMLElement)).toEqual([
      'All repository permissions of the owner, without administration',
      'Only the repositories and actions below',
    ]);
  });

  it('R-UI-029 R-AUTH-024 an admin token of an owner who lost the role says that its administrator rights are inactive', async () => {
    const admin = sampleToken({ description: 'old admin', scope: { inherit: true, admin: true, repositories: [], system: [] } });
    const { root } = await renderScreen(ProfileTokens, {
      setup: (get) => {
        noAdministrator(get);
        (get(TokensApi) as FakeTokensApi).tokenList = [admin];
      },
    });
    expect(text(root)).toContain('Administrator rights inactive');
  });

  it('R-UI-029 an administrator\'s own admin token shows no such notice', async () => {
    const admin = sampleToken({ description: 'admin', ownerIsAdmin: true, scope: { inherit: true, admin: true, repositories: [], system: [] } });
    const { root } = await renderScreen(ProfileTokens, {
      setup: (get) => {
        (get(TokensApi) as FakeTokensApi).tokenList = [admin];
      },
    });
    expect(text(root)).toContain('Administrator: everything on this installation');
    expect(text(root)).not.toContain('Administrator rights inactive');
  });

  it('R-UI-171 R-UI-029 a token\'s system capabilities follow its grants as a list of identifiers, one piece each with its comma', async () => {
    const t = sampleToken({ description: 'audit', scope: { inherit: false, repositories: [], system: ['audit:read', 'policies:read'] } });
    const { root } = await renderScreen(ProfileTokens, {
      setup: (get) => {
        (get(TokensApi) as FakeTokensApi).tokenList = [t];
      },
    });
    const list = root.querySelector('tbody quader-id-list')!;
    expect([...list.querySelectorAll('.id-item')].map((i) => i.textContent)).toEqual(['audit:read,', 'policies:read']);
    expect(text(list.closest('td')!)).toContain('No repository access; system: audit:read, policies:read');
  });

  it('R-UI-029 a restricted scope sends the repositories and actions', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    const form = root.querySelector('quader-token-form') as HTMLElement;
    typeInto(form, 'Description', 'ci');
    chooseScope(form, 'Only the repositories');
    await settle(fixture);
    typeInto(form, 'Repositories', 'npm-internal\nnpm-team-*');
    await settle(fixture);
    (form.querySelectorAll('quader-checkbox input')[2] as HTMLInputElement).click();
    await settle(fixture);
    buttonByText(form, 'Create token').click();
    await settle(fixture);
    const scope = (get(TokensApi) as FakeTokensApi).lastRequest?.scope;
    expect(scope?.repositories?.[0]?.repositories).toEqual(['npm-internal', 'npm-team-*']);
    expect(scope?.repositories?.[0]?.actions).toContain('read');
  });

  it('R-UI-029 refuses to submit without a description', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    buttonByText(root.querySelector('quader-token-form')!, 'Create token').click();
    await settle(fixture);
    expect(text(root)).toContain('Enter a description');
    expect((get(TokensApi) as FakeTokensApi).calls).toHaveLength(0);
  });

  it('R-UI-042 recent authentication keeps the non-secret entries as a draft, never a token', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    (get(TokensApi) as FakeTokensApi).failure = problem(401, 'reauthentication_required');
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    typeInto(root.querySelector('quader-token-form')!, 'Description', 'laptop npm');
    buttonByText(root.querySelector('quader-token-form')!, 'Create token').click();
    await settle(fixture);
    const stored = browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:'));
    expect(stored).toHaveLength(1);
    expect(stored[0]![1]).toContain('laptop npm');
    expect(storedText()).not.toContain('qdr_');
  });

  it('R-UI-042 a retried create that answers token_already_issued revokes the lost token and creates again', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    const tokens = get(TokensApi) as FakeTokensApi;
    tokens.failure = problem(409, 'token_already_issued', { tokenId: 'lost-id' });
    buttonByText(root, 'Create token').click();
    await settle(fixture);
    typeInto(root.querySelector('quader-token-form')!, 'Description', 'laptop npm');
    buttonByText(root.querySelector('quader-token-form')!, 'Create token').click();
    await settle(fixture);
    expect(tokens.calls).toContain('revoke lost-id');
    expect(tokens.keys).toHaveLength(1);
    expect(root.querySelector('quader-token-secret')).toBeTruthy();
  });

  it('R-UI-029 an owner\'s token list shows token, scope, expiry, last use, created (narrow) and the row\'s actions; no created via', async () => {
    const { root } = await renderScreen(ProfileTokens);
    const table = root.querySelector('quader-token-table quader-data-table')!;
    const heads = [...table.querySelectorAll<HTMLElement>('thead th')];
    expect(heads.map((th) => text(th).replace(/info$/, ''))).toEqual(['Token', 'Scope', 'Expires', 'Last used', 'Created', 'Actions']);
    expect(heads.map((th) => th.classList.contains('narrow-drop'))).toEqual([false, false, false, false, true, false]);
    // No column is pinned: the token and the scope wrap and share the room the others leave by their content; the times and the
    // actions are as wide as their values (Q-UI-563).
    expect(heads.map((th) => th.style.inlineSize)).toEqual(['', '', '', '', '', '']);
    expect(heads.map((th) => th.style.minInlineSize)).toEqual(['10rem', '9rem', '', '', '', '']);
    // Check access (R-UI-028), Rotate and Revoke are one pattern: quiet buttons with their words, named for the row; a time is relative,
    // its title the time.
    const row = table.querySelector('tbody tr')!;
    const actions = [...row.querySelectorAll<HTMLButtonElement>('td.actions button')];
    expect(actions.map((b) => [...b.classList].includes('btn-icon'))).toEqual([false, false, false]);
    expect(actions.map((b) => text(b).split(' ')[0])).toEqual(['Check', 'Rotate', 'Revoke']);
    expect(text(actions[0]!)).toMatch(/^Check access /);
    expect(row.querySelector('td time')?.getAttribute('title')).toBeTruthy();
  });

  it('R-UI-029 revokes a token after confirmation', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    buttonByText(root.querySelector('quader-token-table')!, 'Revoke').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-confirm-dialog') as HTMLElement, 'Revoke').click());
    expect((get(TokensApi) as FakeTokensApi).calls[0]).toMatch(/^revoke /);
  });

  it('R-UI-029 rotates a token, asks for the overlap and shows the new value once', async () => {
    const { fixture, root, get } = await renderScreen(ProfileTokens);
    buttonByText(root.querySelector('quader-token-table')!, 'Rotate').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-rotate-dialog') as HTMLElement;
    expect(await seriousViolations(dialog)).toEqual([]);
    await answerOf(fixture, () => buttonByText(dialog, 'Rotate').click());
    expect((get(TokensApi) as FakeTokensApi).calls.some((c) => c.startsWith('rotate') && c.endsWith('overlap=0'))).toBe(true);
    expect(root.querySelector('quader-token-secret')).toBeTruthy();
  });
});

describe('Sessions (R-UI-029)', () => {
  it('R-UI-029 lists sessions, marks this one and ends another', async () => {
    const { fixture, root, get } = await renderScreen(ProfileSessions);
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(2);
    expect(text(rows[0]!)).toContain('This session');
    expect(rows[0]!.querySelector('button')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
    rows[1]!.querySelector('button')!.click();
    await settle(fixture);
    expect((get(SessionsApi) as FakeSessionsApi).calls[0]).toMatch(/^endOwn /);
    expect(root.querySelectorAll('tbody tr')).toHaveLength(1);
  });

  it('R-UI-029 ends all other sessions after confirmation and keeps the current one', async () => {
    const { fixture, root, get } = await renderScreen(ProfileSessions);
    buttonByText(root, 'End all other sessions').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-confirm-dialog') as HTMLElement, 'End other sessions').click());
    expect((get(SessionsApi) as FakeSessionsApi).calls).toContain('endOwnAll keepCurrent=true');
    expect(root.textContent).not.toContain('End all other sessions');
  });
});
