import { TestBed } from '@angular/core/testing';
import { ApiError } from '../../api/problem';
import { SystemApi } from '../../api/system-api';
import { FakeSystemApi, sampleReleaseCheck } from '../../api/testing/fakes';
import { BannerStore } from '../../core/banner-store';
import { button, buttonByText, expectAccessible, renderScreen, settle, text, typeInto, unavailableReason } from '../../testing/screen';
import { GeneralSettings } from './general-settings';
import { TimeFormatStore } from '../../core/time-format-store';
import { ThemeStore } from '../../core/theme-store';
import { timeFormat } from '../../shared/time-format';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

async function render(options: { capabilities?: readonly string[]; setup?: (api: FakeSystemApi) => void } = {}) {
  const r = await renderScreen(GeneralSettings, {
    capabilities: options.capabilities,
    setup: (get) => options.setup?.(get(SystemApi) as FakeSystemApi),
  });
  return { ...r, api: r.get(SystemApi) as FakeSystemApi, notices: r.get(BannerStore) };
}

/** The section's own "Save changes" button; its accessible name carries the section (Q-UI-222). */
const save = (root: ParentNode, section: 'banner' | 'maintenance mode'): HTMLButtonElement =>
  button(root, new RegExp(`^\\s*Save changes\\s+\\(${section}\\)\\s*$`));

const checkbox = (root: ParentNode, label: string): HTMLInputElement => {
  const l = [...root.querySelectorAll('label.check-row')].find((e) => text(e).startsWith(label));
  const input = l?.querySelector('input');
  if (!input) throw new Error(`no checkbox "${label}"`);
  return input;
};

async function toggle(fixture: Parameters<typeof settle>[0], input: HTMLInputElement): Promise<void> {
  input.click();
  await settle(fixture);
}

describe('General settings (R-UI-033)', () => {
  it('R-UI-033 shows the public base URL with its source, the banner and the maintenance mode, and passes axe', async () => {
    const { root, api } = await render();
    expect(text(root.querySelector('h1')!)).toBe('General settings');
    const baseUrl = root.querySelector<HTMLInputElement>('input[name="baseUrl"]')!;
    expect(baseUrl.value).toBe((await api.info()).baseUrl);
    expect(baseUrl.readOnly).toBe(true);
    expect(text(root.querySelector('[data-testid="base-url-source"]')!)).toContain('Set in the Helm configuration (config.server.base_url).');
    expect(text(root)).toContain('Banner');
    expect(text(root.querySelector('[data-testid="mode-state"]')!)).toContain('Normal mode');
    await expectAccessible(root);
  });

  it("R-UI-251 an administrator sets the installation's time format, which every reader without a choice of their own reads at once", async () => {
    const { fixture, root, api, get } = await render();
    const times = get(TimeFormatStore);
    times.adoptOwn(null);
    const select = root.querySelector<HTMLSelectElement>('select[name="timeFormat"]')!;
    expect(select.value).toBe('dmy-weekday');
    const saveTimes = button(root, /^\s*Save changes\s+\(time format\)\s*$/);
    expect(saveTimes.disabled).toBe(true);
    typeInto(root, 'Default time format', 'mdy');
    await settle(fixture);
    saveTimes.click();
    await settle(fixture);
    expect(api.timeFormatWrites).toEqual([{ timeFormat: 'mdy' }]);
    expect(timeFormat()).toBe('mdy');
    // A reader's own choice wins over the installation's.
    times.adoptOwn('iso');
    expect(timeFormat()).toBe('iso');
    times.adoptOwn(null);
    expect(timeFormat()).toBe('mdy');
    times.adoptInstallation('dmy-weekday');
    expect(timeFormat()).toBe('dmy-weekday');
  });

  it("R-UI-294 an administrator sets the installation's theme, which every reader without a choice of their own sees at once", async () => {
    const { fixture, root, api, get } = await render();
    const themes = get(ThemeStore);
    themes.adoptOwn(null);
    const choices = [...root.querySelectorAll<HTMLButtonElement>('[data-testid="general-theme"] button')];
    expect(choices.map((b) => b.querySelector('.material-icons + span')!.textContent)).toEqual(['Cold', 'Warm']);
    expect(choices.map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'true']);
    const saveTheme = button(root, /^\s*Save changes\s+\(theme\)\s*$/);
    expect(saveTheme.disabled).toBe(true);
    expect(root.querySelector('[data-testid="managed-by-note"]')).toBeNull();
    choices[0]!.click();
    await settle(fixture);
    saveTheme.click();
    await settle(fixture);
    expect(api.themeWrites).toEqual([{ theme: 'cold' }]);
    expect(themes.theme()).toBe('cold');
    // A reader's own choice wins over the installation's.
    themes.adoptOwn('warm');
    expect(themes.theme()).toBe('warm');
  });

  it('R-TFP-013 a theme a pipeline set names the pipeline and stays editable', async () => {
    const managedBy = { principal: 'ci:gitlab-com/provisioning:platform', lastWrite: '2026-12-28T09:00:00Z' };
    const { root } = await render({ setup: (a) => (a.themeResult = { theme: 'cold', declared: false, managedBy }) });
    const form = root.querySelector('form[data-agent-form="putSystemTheme"]')!;
    expect(text(form.querySelector('[data-testid="managed-by-note"]')!)).toContain('Managed by platform');
    expect([...form.querySelectorAll('[data-testid="general-theme"] button')].map(unavailableReason)).toEqual([null, null]);
  });

  it('R-UI-294 a theme the Helm configuration declares is read-only, names its key and has no save button', async () => {
    const { fixture, root, api } = await render({ setup: (a) => (a.themeResult = { theme: 'cold', declared: true }) });
    const choices = [...root.querySelectorAll<HTMLButtonElement>('[data-testid="general-theme"] button')];
    expect(choices.map((b) => b.getAttribute('aria-pressed'))).toEqual(['true', 'false']);
    expect(choices.every((b) => b.getAttribute('aria-disabled') === 'true')).toBe(true);
    expect(unavailableReason(choices[1]!)).toBe('Set in the Helm configuration (config.ui.default_theme).');
    choices[1]!.click();
    await settle(fixture);
    expect(choices[0]!.getAttribute('aria-pressed')).toBe('true');
    expect([...root.querySelectorAll('button[type="submit"]')].map(text).join('|')).not.toMatch(/\(theme\)/);
    expect(api.themeWrites).toEqual([]);
  });

  it('R-OPS-1080 an administrator turns the check for newer versions off, and the request names the switch alone', async () => {
    const { fixture, root, api } = await render();
    const saveCheck = button(root, /^\s*Save changes\s+\(check for newer versions\)\s*$/);
    expect(checkbox(root, 'Look for a newer version').checked).toBe(true);
    expect(saveCheck.disabled).toBe(true);
    await toggle(fixture, checkbox(root, 'Look for a newer version'));
    saveCheck.click();
    await settle(fixture);
    expect(api.releaseWrites).toEqual([{ enabled: false }]);
    expect(checkbox(root, 'Look for a newer version').checked).toBe(false);
    expect(saveCheck.disabled).toBe(true);
  });

  it('R-OPS-1080 a check the Helm configuration declares is read-only, names its key and has no save button', async () => {
    const { root } = await render({ setup: (a) => (a.releaseResult = sampleReleaseCheck({ declared: true })) });
    expect(unavailableReason(checkbox(root, 'Look for a newer version'))).toBe('Set in the Helm configuration (config.system.release_check).');
    expect([...root.querySelectorAll('button[type="submit"]')].map(text).join('|')).not.toMatch(/\(check for newer versions\)/);
  });

  it('R-REPO-11280 an administrator sets the contact address, and the section names the registries that receive it', async () => {
    const { fixture, root, api } = await render();
    const form = root.querySelector<HTMLFormElement>('form[data-agent-form="putUpstreamContact"]')!;
    const field = form.querySelector<HTMLInputElement>('input[name="upstreamContact"]')!;
    const saveContact = button(root, /^\s*Save changes\s+\(contact address\)\s*$/);
    expect(field.value).toBe('');
    expect(field.placeholder).toBe('');
    expect(text(form)).toContain('to these registries and to no other: Packagist.');
    expect(text(root)).toContain('Not set');
    expect(saveContact.disabled).toBe(true);
    typeInto(root, 'Contact address', ' ops@acme.example ');
    await settle(fixture);
    saveContact.click();
    await settle(fixture);
    expect(api.contactWrites).toEqual([{ address: 'ops@acme.example' }]);
    expect(field.value).toBe('ops@acme.example');
    expect(text(root)).not.toContain('Not set');
    expect(saveContact.disabled).toBe(true);
    await expectAccessible(root);
  });

  it('R-REPO-11280 a refused contact address is named at its field and stays in it', async () => {
    const { fixture, root, api } = await render();
    const form = root.querySelector<HTMLFormElement>('form[data-agent-form="putUpstreamContact"]')!;
    api.writeError = new ApiError(
      422,
      { code: 'validation_failed', errors: [{ pointer: '/address', code: 'invalid_value', reason: 'email', detail: 'Enter an e-mail address.' }] },
      null,
    );
    typeInto(root, 'Contact address', 'ops');
    await settle(fixture);
    button(root, /^\s*Save changes\s+\(contact address\)\s*$/).click();
    await settle(fixture);
    expect(text(form.querySelector('.field-error')!)).toBe('Enter an e-mail address.');
    expect(form.querySelector('quader-error-notice')).toBeNull();
    expect(form.querySelector<HTMLInputElement>('input[name="upstreamContact"]')!.value).toBe('ops');
  });

  it('R-UI-033 names a base URL that was derived from the request as development only', async () => {
    const { root } = await render({
      setup: (api) => {
        api.infoResult = { ...api.infoResult, baseUrlSource: 'request' };
      },
    });
    expect(text(root.querySelector('[data-testid="base-url-source"]')!)).toContain('development only');
  });

  it('R-UI-033 saves an enabled banner with its severity, title and message, and shows it at once', async () => {
    const { fixture, root, api, notices } = await render();
    expect(save(root, 'banner').disabled).toBe(true);
    await toggle(fixture, checkbox(root, 'Show the banner'));
    const severity = root.querySelector<HTMLSelectElement>('select[name="severity"]')!;
    severity.value = 'warning';
    severity.dispatchEvent(new Event('change', { bubbles: true }));
    typeInto(root, 'Title', 'Planned downtime');
    typeInto(root, 'Banner message', 'Read-only on Saturday, see [status](https://status.example.com/).');
    await settle(fixture);
    save(root, 'banner').click();
    await settle(fixture);
    expect(api.bannerWrites).toEqual([
      {
        enabled: true,
        severity: 'warning',
        title: 'Planned downtime',
        message: 'Read-only on Saturday, see [status](https://status.example.com/).',
      },
    ]);
    expect(notices.notices().map((n) => [n.kind, n.severity, n.title])).toEqual([['banner', 'warning', 'Planned downtime']]);
    expect(save(root, 'banner').disabled).toBe(true);
  });

  it('R-OPS-025 previews the message with https links only: a javascript link stays text', async () => {
    const { fixture, root } = await render();
    typeInto(root, 'Banner message', 'see [a](https://example.com/) and [b](javascript:alert(1))');
    await settle(fixture);
    const preview = root.querySelector('[data-testid="banner-preview"]')!;
    expect([...preview.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['https://example.com/']);
    expect(text(preview)).toContain('[b](javascript:alert(1))');
  });

  it('R-UI-033 shows the stored banner, switches it off and keeps its text', async () => {
    const { fixture, root, api } = await render({
      setup: (api) => {
        api.bannerResult = { enabled: true, severity: 'critical', title: 'Outage', message: 'Pushes fail.' };
      },
    });
    expect(checkbox(root, 'Show the banner').checked).toBe(true);
    expect(root.querySelector<HTMLSelectElement>('select[name="severity"]')!.value).toBe('critical');
    await toggle(fixture, checkbox(root, 'Show the banner'));
    save(root, 'banner').click();
    await settle(fixture);
    expect(api.bannerWrites[0]).toMatchObject({ enabled: false, severity: 'critical', message: 'Pushes fail.' });
  });

  it('R-UI-033 a refused banner puts the API\'s text next to the field and keeps the entries', async () => {
    const { fixture, root, api } = await render();
    await toggle(fixture, checkbox(root, 'Show the banner'));
    api.writeError = new ApiError(
      422,
      { code: 'validation_failed', errors: [{ pointer: '/message', code: 'required', detail: 'An enabled banner needs a message.' }] },
      null,
    );
    typeInto(root, 'Banner message', 'x');
    await settle(fixture);
    save(root, 'banner').click();
    await settle(fixture);
    expect(text(root.querySelector('.field-error')!)).toBe('Fill in this field.');
    expect(checkbox(root, 'Show the banner').checked).toBe(true);
    expect((root.querySelector('textarea[name="message"]') as HTMLTextAreaElement).value).toBe('x');
  });

  it('R-UI-033 R-OPS-024 switching the maintenance mode on asks first, then sends the message, cache-fill switch and retry hint', async () => {
    const { fixture, root, api, notices } = await render();
    await toggle(fixture, checkbox(root, 'Read-only maintenance mode'));
    typeInto(root, 'Maintenance message', 'Storage migration until 14:00 UTC');
    await settle(fixture);
    await toggle(fixture, checkbox(root, 'Remote repositories keep filling'));
    typeInto(root, 'Retry after (seconds)', '120');
    await settle(fixture);
    save(root, 'maintenance mode').click();
    await settle(fixture);
    expect(api.maintenanceWrites).toEqual([]);
    expect(text(overlay())).toContain('Switch to read-only maintenance mode?');
    buttonByText(overlay(), 'Switch on').click();
    await settle(fixture);
    expect(api.maintenanceWrites).toEqual([
      { mode: 'read_only', message: 'Storage migration until 14:00 UTC', cacheFill: false, retryAfterSeconds: 120 },
    ]);
    expect(text(root.querySelector('[data-testid="mode-state"]')!)).toContain('Read-only mode is on.');
    expect(notices.notices().map((n) => n.kind)).toEqual(['maintenance']);
  });

  it('R-OPS-024 declining the confirmation sends nothing', async () => {
    const { fixture, root, api } = await render();
    await toggle(fixture, checkbox(root, 'Read-only maintenance mode'));
    save(root, 'maintenance mode').click();
    await settle(fixture);
    buttonByText(overlay(), 'Cancel').click();
    await settle(fixture);
    expect(api.maintenanceWrites).toEqual([]);
    expect(checkbox(root, 'Read-only maintenance mode').checked).toBe(true);
  });

  it('R-OPS-024 switching the mode off needs no confirmation and sends mode normal', async () => {
    const { fixture, root, api } = await render({
      setup: (api) => {
        api.maintenanceResult = { mode: 'read_only', cacheFill: true, message: 'Frozen', retryAfterSeconds: 300, since: '2026-11-09T12:00:00Z', by: 'alice' };
      },
    });
    expect(text(root.querySelector('[data-testid="mode-state"]')!)).toContain('Read-only mode is on. Since');
    expect(text(root.querySelector('[data-testid="mode-state"]')!)).toContain('by alice');
    await toggle(fixture, checkbox(root, 'Read-only maintenance mode'));
    save(root, 'maintenance mode').click();
    await settle(fixture);
    expect(api.maintenanceWrites).toEqual([{ mode: 'normal' }]);
    expect(text(root.querySelector('[data-testid="mode-state"]')!)).toContain('Normal mode');
  });

  it('R-OPS-024 the mode says since when, and by whom only where the answer names the account', async () => {
    const on = { mode: 'read_only', cacheFill: false, since: '2026-11-09T12:00:00Z' } as const;
    for (const [by, end] of [['alice', /\) by alice\.$/], [undefined, /\)\.$/]] as const) {
      TestBed.resetTestingModule();
      const { root } = await render({ setup: (api) => (api.maintenanceResult = by ? { ...on, by } : on) });
      expect(text(root.querySelector('[data-testid="mode-state"]')!)).toMatch(end);
    }
  });

  it('R-UI-033 a caller without settings:write sees the values read-only and no save button', async () => {
    const { root } = await render({ capabilities: ['settings:read'] });
    expect(text(root)).toContain('Read only: changing this needs the permission settings:write');
    expect(root.querySelector('fieldset')!.disabled).toBe(true);
    expect([...root.querySelectorAll('button')].map((b) => text(b)).filter((t) => t.startsWith('Save changes'))).toEqual([]);
  });

  it('R-UI-033 a load failure is shown with a retry', async () => {
    const { root } = await render({
      setup: (api) => {
        api.bannerResult = new ApiError(503, { code: 'unavailable', detail: 'The system settings are not available.' }, null);
      },
    });
    expect(root.querySelector('quader-error-notice')).toBeTruthy();
  });
});
