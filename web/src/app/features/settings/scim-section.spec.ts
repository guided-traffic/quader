import { AuthSettingsApi, AuthSettingsScim } from '../../api/auth-settings-api';
import { FakeAuthSettingsApi, authSettingsWithScim, problem, sampleScim } from '../../api/testing/access-fakes';
import { LIVE_IDLE_MS } from '../../core/live-refresh';
import { seriousViolations } from '../../testing/axe';
import { browserStorage, buttonByText, helpSigns, renderScreen, settle, storedText, text, typeInto, unavailableReason } from '../../testing/screen';
import { AuthSettings } from './auth-settings';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const section = (root: ParentNode): HTMLElement => root.querySelector('quader-scim-section') as HTMLElement;
const issueButton = (root: ParentNode): HTMLButtonElement => section(root).querySelector('[data-testid="scim-issue"]') as HTMLButtonElement;

/** The page with SCIM's status as given, and its section opened. */
async function withScim(scim: AuthSettingsScim, capabilities?: readonly string[]) {
  const screen = await renderScreen(AuthSettings, {
    capabilities,
    setup: (get) => ((get(AuthSettingsApi) as FakeAuthSettingsApi).stored = authSettingsWithScim(scim)),
  });
  const toggle = section(screen.root).querySelector<HTMLButtonElement>('button[aria-expanded]')!;
  toggle.click();
  await settle(screen.fixture);
  return { ...screen, api: screen.get(AuthSettingsApi) as FakeAuthSettingsApi };
}

describe('SCIM provisioning on the authentication settings (R-UI-031, R-AUTH-039)', () => {
  beforeEach(() => browserStorage.clear('session'));

  it('R-UI-031 while SCIM is off the section says Off and how to switch it on, and offers nothing to do', async () => {
    const { root } = await renderScreen(AuthSettings);
    const s = section(root);
    expect(text(s.querySelector('button[aria-expanded] .note')!)).toBe('Off');
    expect(text(s.querySelector('[data-testid="scim-off"]')!)).toBe(
      'config.auth.scim.enabled of the Helm configuration is false. Switch on SCIM provisioning',
    );
    expect(s.querySelector('[data-testid="scim-off"] a')?.getAttribute('href')).toBe('/docs/administer/scim-provisioning#switch-it-on');
    expect(s.querySelector('[data-testid="scim-issue"]')).toBeNull();
    expect(s.querySelector('[data-testid="scim-endpoint"]')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-031 while SCIM is on it shows the base URL with Copy, the Helm configuration\'s provider and rule, the last request and the counts as links', async () => {
    const { root } = await withScim(sampleScim('issued'));
    const s = section(root);
    expect(text(s.querySelector('button[aria-expanded] .note')!)).toBe('On');
    expect(text(s.querySelector('[data-testid="scim-endpoint"]')!)).toBe('https://quader.example.com/api/v1/scim/v2');
    expect(s.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy the base URL');
    const t = text(s);
    expect(t).toContain('Corporate SSO (corp)');
    expect(t).toContain('The username');
    expect(s.querySelectorAll('.badge.helm')).toHaveLength(2);
    const links = [...s.querySelectorAll<HTMLAnchorElement>('[data-testid="scim-counts"] a')];
    expect(links.map((a) => [text(a), a.getAttribute('href')])).toEqual([
      ['412 users', '/admin/users?origin=scim'],
      ['37 groups', '/admin/groups?origin=scim'],
    ]);
    // Help behind the sign only (R-UI-267): every row names what it is for there, not in a paragraph.
    expect(helpSigns(s).map(([about]) => about)).toEqual([
      'About SCIM provisioning',
      'About Base URL',
      'About Token',
      'About Login provider',
      'About Link rule',
      'About Last request',
      'About Provisioned',
    ]);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-031 with no token yet: Never, and Issue token shows the value once with Copy, then reads the status at once', async () => {
    const { root, fixture, api } = await withScim(sampleScim('none'));
    expect(text(section(root).querySelector('[data-testid="scim-token-none"]')!)).toBe('None yet: the identity provider cannot call.');
    expect(text(section(root).querySelector('[data-testid="scim-never"]')!)).toBe('Never');
    const loads = api.loads;
    expect(text(issueButton(root))).toBe('Issue token');
    issueButton(root).click();
    await settle(fixture);
    // No question for the first token: nothing is replaced.
    expect(document.querySelector('.cdk-overlay-container quader-confirm-dialog')).toBeNull();
    expect(api.issues).toBe(1);
    const secret = section(root).querySelector('quader-token-secret')!;
    expect((secret.querySelector('input') as HTMLInputElement).value).toMatch(/^qdr_sat_n{44}1$/);
    expect(text(secret)).toContain('Copy the token now. It is shown only once');
    expect(api.loads).toBe(loads + 1);
    expect(text(section(root))).toContain('qdr_sat_…nn1');
    // The value is in no storage (R-UI-043) and leaves the page with "I have copied it".
    expect(storedText()).not.toContain('qdr_sat_n');
    buttonByText(secret as HTMLElement, 'I have copied it').click();
    await settle(fixture);
    expect(section(root).querySelector('quader-token-secret')).toBeNull();
    expect(text(issueButton(root))).toBe('Issue new token');
  });

  it('R-UI-031 with an issued token, Issue new token asks first: Cancel issues nothing, the answer replaces it', async () => {
    const { root, fixture, api } = await withScim(sampleScim('issued'));
    expect(text(section(root))).toContain('qdr_sat_…Xy3');
    issueButton(root).click();
    await settle(fixture);
    let confirm = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(confirm)).toContain('Issue a new SCIM token?');
    expect(text(confirm)).toContain('The current token stops working at once');
    buttonByText(confirm, 'Cancel').click();
    await settle(fixture);
    expect(api.issues).toBe(0);
    issueButton(root).click();
    await settle(fixture);
    confirm = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    buttonByText(confirm, 'Issue new token').click();
    await settle(fixture);
    expect(api.issues).toBe(1);
    expect(section(root).querySelector('quader-token-secret')).not.toBeNull();
  });

  it('R-UI-031 R-UI-270 a declared token is named with its Secret; Issue new token is unavailable with the key and does nothing', async () => {
    const { root, fixture, api } = await withScim(sampleScim('declared'));
    const s = section(root);
    expect(text(s.querySelector('[data-testid="scim-token-declared"]')!)).toBe('Token of the Helm configuration');
    expect(text(s)).toContain('Secret quader-scim-token');
    expect(text(s)).toContain('Never expires');
    expect(s.querySelectorAll('.badge.helm')).toHaveLength(3);
    const issue = issueButton(root);
    expect(issue.getAttribute('aria-disabled')).toBe('true');
    expect(unavailableReason(issue)).toBe(
      'Set in scim.token.existingSecret of the Helm configuration: put a new value into its Secret and roll out.',
    );
    issue.click();
    await settle(fixture);
    expect(document.querySelector('.cdk-overlay-container quader-confirm-dialog')).toBeNull();
    expect(api.issues).toBe(0);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-216 a refused issue shows everything the answer carried, and the section stays', async () => {
    const { root, fixture, api } = await withScim(sampleScim('none'));
    api.issueFailure = problem(409, 'conflict', { detail: 'The SCIM connector does not exist yet: run quader migrate.' });
    issueButton(root).click();
    await settle(fixture);
    const notice = section(root).querySelector('quader-error-notice')!;
    expect(text(notice)).toContain('The SCIM connector does not exist yet: run quader migrate.');
    expect(text(notice)).toContain('req-1');
    expect(section(root).querySelector('quader-token-secret')).toBeNull();
  });

  it('R-UI-005 without settings:write the section reads the same and offers no issue', async () => {
    const { root } = await withScim(sampleScim('issued'), ['settings:read']);
    expect(section(root).querySelector('[data-testid="scim-issue"]')).toBeNull();
    expect(text(section(root))).toContain('qdr_sat_…Xy3');
  });

  it('R-UI-213 the status is read again while the page is seen; a lifetime being typed and the ETag of the load stay', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, api } = await withScim(sampleScim('none'));
      typeInto(root, 'Default lifetime (days)', '30');
      await settle(fixture);
      const loads = api.loads;
      api.stored = authSettingsWithScim(sampleScim('issued', { users: 413, lastRequestAt: '2026-12-06T10:05:00Z' }));
      api.stored = { ...api.stored, etag: '"200"' };
      vi.advanceTimersByTime(LIVE_IDLE_MS);
      await settle(fixture);
      expect(api.loads).toBe(loads + 1);
      expect(text(section(root))).toContain('413 users');
      expect(text(section(root))).not.toContain('Never');
      const field = root.querySelector<HTMLInputElement>('input[name="patDefault"]')!;
      expect(field.value).toBe('30');
      // The save still sends the ETag it loaded with, so another administrator's save meets the conflict dialog (R-API-012).
      buttonByText(root, 'Save changes').click();
      await settle(fixture);
      expect(api.patches.at(-1)?.etag).toBe('"100"');
      const conflict = overlay().querySelector('quader-conflict-dialog') as HTMLElement;
      expect(text(conflict)).toContain('Changed by someone else since you opened it');
      buttonByText(conflict, 'Reload (discard mine)').click();
      await settle(fixture);
    } finally {
      vi.useRealTimers();
    }
  });
});
