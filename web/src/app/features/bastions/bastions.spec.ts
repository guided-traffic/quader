import { TestBed } from '@angular/core/testing';
import { Bastion, BastionsApi } from '../../api/bastions-api';
import { LimitsApi } from '../../api/limits-api';
import { FakeLimitsApi, sampleBastionProfiles, sampleProfiles } from '../../api/testing/fakes-limits';
import { DownloadLinkConnection, DownloadLinksApi } from '../../api/download-links-api';
import { ApiError } from '../../api/problem';
import { FakeDownloadLinksApi, downloadLinkSettings, linkConnection } from '../../api/testing/fakes-download-links';
import {
  BASTION_SECRET,
  FakeBastionsApi,
  handoverSwitches,
  inDays,
  sampleBastion,
  sampleBastionReport,
  sampleSharedState,
  sampleBastionContact,
  sampleBastionToken,
} from '../../api/testing/fakes-bastions';
import { helpFor } from '../../core/help-topics';
import { Navigation, areaItems } from '../../core/navigation';
import { SessionStore } from '../../core/session-store';
import { seriousViolations } from '../../testing/axe';
import { DraftStore } from '../../shared/drafts';
import { answerOf, browserStorage, button, buttonByText, renderScreen, settle, storedText, text, type, typeAndLeave, typeInto, unavailableReason } from '../../testing/screen';
import { ADDRESS_MARKS, breakParts } from '../../shared/break-parts';
import { BASTION_TOKEN_WARN_DAYS, contactHealth, deployments, headHosts, hostOf, reportedBlocks, tokenExpiry, tokenHealth, tokenReplicas, tokenUseLines, tokenUseText } from './bastion-state';
import { BastionState, bastionState, stateLines } from './bastion-shared-state';
import { handoverRows } from './bastion-handover';
import { formatTime } from '../../shared/time-format';
import { plainText } from '../../shared/value-list';
import { inNetworks, unlistedContacts } from './egress';
import { headWarnings } from './bastion-fold';
import { BastionList } from './bastion-list';
import { AuthSettingsApi } from '../../api/auth-settings-api';
import { FakeAuthSettingsApi } from '../../api/testing/access-fakes';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const card = (root: HTMLElement, name: string): HTMLElement =>
  [...root.querySelectorAll<HTMLElement>('quader-bastion-card')].find((c) => c.querySelector('[data-testid="bastion-name"]')?.textContent?.trim() === name)!;
/** The sentence an element is described by (a help sign's, through the tooltip's hidden description). */
const described = (el: Element): string =>
  (el.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .map((id) => document.getElementById(id)?.textContent?.trim() ?? '')
    .join(' ')
    .trim();
/** What a replica reported a minute ago with how it counts its limits (R-BAS-137), its other figures zero. */
const sharedReport = (
  replica: string,
  state: Bastion['status'][number]['sharedState']['state'],
  replicas = 2,
  reportedAt = inDays(-1 / 1440),
): Bastion['status'][number] =>
  sampleBastionReport(replica, {
    presence: Date.now() - Date.parse(reportedAt) > 5 * 60_000 ? 'silent' : 'running',
    reportedAt,
    sharedState: sampleSharedState({ state, replicas }),
  });
/** The help signs of an element: each one's name and sentence. */
const signs = (el: Element): [string, string][] =>
  [...el.querySelectorAll('button.help-sign')].map((b) => [b.getAttribute('aria-label') ?? '', described(b)]);

describe('Bastions screen (R-BAS-007)', () => {
  it('R-BAS-007 lists the registrations with the last contact of every replica, and passes axe', async () => {
    const { fixture, root } = await renderScreen(BastionList);
    expect(root.querySelector('h1')?.textContent).toContain('Bastions');
    const partners = card(root, 'partners');
    expect(text(partners.querySelector('[data-testid="bastion-state"]')!)).toBe('check_circleConnected');
    expect(text(partners)).toContain('The partner network');
    // Healthy, the section Replicas is closed and one line (Q-UI-1622); its table opens with it.
    const toggle = partners.querySelector<HTMLButtonElement>('[data-testid="bastion-replicas"] button[aria-expanded]')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(text(toggle)).toMatch(/^chevron_rightReplicas 2Last contact (1 minute ago|now) · version 0\.15\.0$/);
    toggle.click();
    await settle(fixture);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    const rows = partners.querySelectorAll('table')[0]!.querySelectorAll('tbody tr');
    expect(rows).toHaveLength(2);
    // By name (R-UI-240): m8v2j stands before x2k4q.
    const first = text(rows[1]!);
    for (const part of ['quader-bastion-7d9c-x2k4q', '198.51.100.20', '0.15.0']) {
      expect(first).toContain(part);
    }
    // Q-UI-959: two columns; the address and the version stand under the replica's name (no interface version, which every
    // recorded contact shares), the time is relative with its date and time as the title. The base URL is the deployment's: the head
    // names its host, and one deployment has no group row (Q-UI-1643).
    expect([...partners.querySelectorAll('table')[0]!.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, '').trim())).toEqual([
      'Replica',
      'Last contact',
    ]);
    expect(partners.querySelector('tr.group-row')).toBeNull();
    const facts = rows[1]!.querySelector('th [data-testid="bastion-contact-facts"]')!;
    expect([...facts.children].map((c) => text(c))).toEqual(['198.51.100.20', 'Version 0.15.0']);
    expect(partners.querySelector('table caption')?.textContent?.trim()).toBe('Replicas of partners');
    const time = rows[0]!.querySelector('td time')!;
    expect(text(time)).toMatch(/minutes? ago|now/);
    expect(time.getAttribute('title')).toMatch(/\d{4}/);
    const standby = card(root, 'standby');
    expect(text(standby.querySelector('[data-testid="bastion-state"]')!)).toBe('warningDisable not confirmed');
    // Without a contact and a token, each section is its plain line, the token's with the act that fills it.
    expect(text(standby.querySelector('[data-testid="bastion-replicas"]')!)).toMatch(/^Replicas\s*No replica has made contact yet\.$/);
    expect(text(standby.querySelector('[data-testid="bastion-tokens"]')!)).toMatch(/^Tokens\s*No token yet\.\s*Issue token standby$/);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 W-41 the head holds the fold, the name, the host, the state and its own acts; the description under it, Created the last of Details', async () => {
    const { root } = await renderScreen(BastionList);
    const partners = card(root, 'partners');
    const head = partners.querySelector('.head')!;
    // The heading is the name and the host in grey; the fold's button and the region are named by the Bastion alone (Q-UI-1641).
    expect(text(head.querySelector('h2')!)).toBe('chevron_rightpartnerspackages.example.com');
    expect(text(head.querySelector('h2 button')!)).toBe('chevron_rightpartners');
    expect(text(head.querySelector('[data-testid="bastion-hosts"]')!)).toBe('packages.example.com');
    expect(document.getElementById(partners.querySelector('section')!.getAttribute('aria-labelledby')!)!.textContent).toBe('partners');
    expect(text(head)).toContain('Connected');
    // The token's acts are no longer the head's (Q-UI-1642).
    expect([...head.querySelectorAll('.row-actions button')].map((b) => text(b))).toEqual(['Disable… partners', 'Delete partners']);
    expect(text(partners.querySelector('[data-testid="bastion-description"]')!)).toBe('The partner network');
    // No term for the obvious: no Status, no Description, no facts' list.
    expect(partners.querySelector('dl.facts')).toBeNull();
    const details = partners.querySelector('quader-bastion-limits quader-disclosure.details')!;
    const created = details.querySelector('[data-testid="bastion-created"]')!;
    expect(text(created)).toMatch(/^Created \d+ months ago$/);
    expect(created.parentElement!.lastElementChild).toBe(created);
  });

  it('R-UI-240 W-39 the page says what a Bastion is in the header, one sentence', async () => {
    const { root } = await renderScreen(BastionList);
    expect(text(root.querySelector('quader-page-header .page-header-description')!)).toBe(
      'A read-only cache of this installation for clients outside your network.',
    );
    expect(text(root)).not.toContain('Register it here');
  });

  it('R-BAS-007 marks a token that expires in less than 30 days and a token that has expired, and no other', async () => {
    const { root } = await renderScreen(BastionList, {
      setup: (get) => {
        (get(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({
            tokens: [
              sampleBastionToken({ id: 't-soon', description: 'twenty days', expiresAt: inDays(20) }),
              sampleBastionToken({ id: 't-far', description: 'far away', expiresAt: inDays(31) }),
              sampleBastionToken({ id: 't-gone', description: 'gone', expiresAt: inDays(-1) }),
            ],
          }),
        ];
      },
    });
    const rows = [...card(root, 'partners').querySelectorAll('table')[1]!.querySelectorAll('tbody tr')];
    // A row by its token's description, the first text of its row header ("gone" is also in "5 months ago" + "next month").
    const byName = (n: string) => text(rows.find((r) => text(r.querySelector('th')!).startsWith(n))!);
    // One number for one expiry (Q-UI-1623): the cell's relative time, and the mark without a number.
    expect(byName('twenty days')).toMatch(/in 2 weeks\s*(schedule)?Expires soon/);
    expect(byName('twenty days')).not.toMatch(/\d+ days/);
    expect(byName('far away')).not.toContain('Expires soon');
    expect(byName('far away')).not.toContain('Expired');
    expect(byName('gone')).toContain('Expired');
    expect(card(root, 'partners').querySelectorAll('table .badge.warn')).toHaveLength(1);
    // The expired token comes first in the section's line, which is a warning, and the section opened by itself.
    const toggle = card(root, 'partners').querySelector('[data-testid="bastion-tokens"] button[aria-expanded]')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(text(toggle.querySelector('.note.warning')!)).toBe('warning“gone” has expired.');
    // Q-UI-959: the hint and the creation under the description; the expiry relative, its date and time as the title.
    expect(byName('far away')).toMatch(/qdr_bst_3kQ9\s*Created 5 months ago/);
    expect(byName('far away')).toContain('next month');
  });

  it('R-BAS-007 a URL and an address break only after a dot, a slash or a colon, and every character stays', () => {
    // The card's marks with the shared helper (break-parts.ts), which the card's PartsText shows piece by piece.
    const card = { breakParts: (value: string) => breakParts(value, ADDRESS_MARKS) };
    expect(card.breakParts('https://packages.frankfurt.example.com:8443/bastion/')).toEqual([
      'https://',
      'packages.',
      'frankfurt.',
      'example.',
      'com:',
      '8443/',
      'bastion/',
    ]);
    expect(card.breakParts('2001:0db8:85a3::8a2e:0370:7334')).toEqual(['2001:', '0db8:', '85a3::', '8a2e:', '0370:', '7334']);
    expect(card.breakParts('https://x').join('')).toBe('https://x');
  });

  it('R-BAS-007 the warning window is 30 days to the millisecond', () => {
    const now = Date.parse('2026-11-03T00:00:00Z');
    const at = (ms: number) => ({ expiresAt: new Date(now + ms).toISOString() });
    const day = 86_400_000;
    expect(BASTION_TOKEN_WARN_DAYS).toBe(30);
    expect(tokenExpiry(at(30 * day - 1), now)).toBe('soon');
    expect(tokenExpiry(at(30 * day), now)).toBe('ok');
    expect(tokenExpiry(at(0), now)).toBe('expired');
    expect(tokenExpiry(at(-day), now)).toBe('expired');
  });

  it('R-BAS-007 shows the last use of a token, or that it was not used yet', async () => {
    const { root } = await renderScreen(BastionList, {
      setup: (get) => {
        (get(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ tokens: [sampleBastionToken({ lastUsedAt: null, description: 'the new one' })] }),
        ];
      },
    });
    expect(text(card(root, 'partners'))).toContain('Not used yet');
  });

  it('R-BAS-004 creates a registration with an idempotency key and lists it', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    buttonByText(root, 'New Bastion').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-create-dialog') as HTMLElement;
    typeAndLeave(dialog, 'Name', 'Partners');
    await settle(fixture);
    expect(text(dialog)).toContain('must start with a lower-case letter');
    typeInto(dialog, 'Name', 'newcomer');
    typeInto(dialog, 'Description', 'A new network');
    await answerOf(fixture, () => buttonByText(dialog, 'Create Bastion').click());
    const api = get(BastionsApi) as FakeBastionsApi;
    expect(api.calls).toContain('create newcomer');
    expect(api.keys).toHaveLength(1);
    expect(card(root, 'newcomer')).toBeTruthy();
  });

  it('R-BAS-004 a refused creation keeps the dialog and shows the error', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    buttonByText(root, 'New Bastion').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-create-dialog') as HTMLElement;
    typeInto(dialog, 'Name', 'partners');
    buttonByText(dialog, 'Create Bastion').click();
    await settle(fixture);
    expect((get(BastionsApi) as FakeBastionsApi).calls).toContain('create partners');
    expect(overlay().querySelector('quader-bastion-create-dialog')).toBeTruthy();
    expect(text(overlay())).toContain('conflict');
  });

  it('R-BAS-004 issues a token, shows it once and never stores it', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const partners = card(root, 'partners');
    buttonByText(partners, 'Rotate token').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-token-dialog') as HTMLElement;
    typeInto(dialog, 'Description', 'partners 2027');
    typeInto(dialog, 'Lifetime in days', '365');
    await answerOf(fixture, () => buttonByText(dialog, 'Rotate token').click());
    const api = get(BastionsApi) as FakeBastionsApi;
    expect(api.calls).toContain('createToken partners partners 2027 31536000');
    expect(api.keys).toHaveLength(1);
    const secret = card(root, 'partners').querySelector('quader-token-secret') as HTMLElement;
    expect(secret).toBeTruthy();
    expect((secret.querySelector('input') as HTMLInputElement).value).toBe(BASTION_SECRET);
    expect(text(secret)).toContain('shown only once');
    // R-UI-043: the value is in the component only, and no other card shows it.
    expect(storedText()).not.toContain('qdr_');
    expect(card(root, 'standby').querySelector('quader-token-secret')).toBeNull();
    // The list was read again and shows the new token by its hint, not by its value.
    expect(text(card(root, 'partners'))).toContain('qdr_bst_Zz09');
    expect(await seriousViolations(root)).toEqual([]);
    buttonByText(secret, 'I have copied it').click();
    await settle(fixture);
    expect(root.querySelector('quader-token-secret')).toBeNull();
    expect(root.innerHTML).not.toContain(BASTION_SECRET);
  });

  it('R-BAS-004 the lifetime starts with the installation\'s default, and one that is no number, empty or above the maximum is refused before the request', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const settings = (get(AuthSettingsApi) as FakeAuthSettingsApi).stored.settings.status;
    settings.bastionTokens = { defaultTTLSeconds: 180 * 86_400, maxTTLSeconds: 200 * 86_400 };
    buttonByText(card(root, 'partners'), 'Rotate token').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-token-dialog') as HTMLElement;
    // A default is a value in the field (CLAUDE.md), and the hint names the maximum (Q-AUTH-691).
    expect((dialog.querySelector('input[name="days"]') as HTMLInputElement).value).toBe('180');
    expect(text(dialog)).toContain('At most 200 days.');
    const api = get(BastionsApi) as FakeBastionsApi;
    for (const [entry, refusal] of [['0', 'greater than zero'], ['', 'greater than zero'], ['201', 'Enter at most 200 days.']]) {
      typeInto(dialog, 'Lifetime in days', entry!);
      buttonByText(dialog, 'Rotate token').click();
      await settle(fixture);
      expect(api.calls.filter((c) => c.startsWith('createToken'))).toEqual([]);
      expect(text(dialog)).toContain(refusal!);
    }
    typeInto(dialog, 'Lifetime in days', '180');
    await answerOf(fixture, () => buttonByText(dialog, 'Rotate token').click());
    expect(api.lastTokenRequest).toEqual({ description: '', ttlSeconds: 180 * 86_400 });
  });

  it('R-BAS-004 R-UI-216 a failed read of the lifetime stands in the dialog with Retry, and the token waits for it', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const settings = get(AuthSettingsApi) as FakeAuthSettingsApi;
    settings.loadFailure = new ApiError(503, { code: 'unavailable' }, 'req-1');
    buttonByText(card(root, 'partners'), 'Rotate token').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-token-dialog') as HTMLElement;
    expect(dialog.querySelector('input[name="days"]')).toBeNull();
    expect((buttonByText(dialog, 'Rotate token') as HTMLButtonElement).disabled).toBe(true);
    settings.loadFailure = null;
    buttonByText(dialog, 'Retry').click();
    await settle(fixture);
    expect((dialog.querySelector('input[name="days"]') as HTMLInputElement).value).toBe('365');
    expect((buttonByText(dialog, 'Rotate token') as HTMLButtonElement).disabled).toBe(false);
  });

  it('R-BAS-004 a registration at its token limit answers token_limit_reached and keeps the dialog', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    (get(BastionsApi) as FakeBastionsApi).tokenLimit = 1;
    buttonByText(card(root, 'partners'), 'Rotate token').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-token-dialog') as HTMLElement;
    buttonByText(dialog, 'Rotate token').click();
    await settle(fixture);
    expect(overlay().querySelector('quader-bastion-token-dialog')).toBeTruthy();
    expect(root.querySelector('quader-token-secret')).toBeNull();
  });

  it('R-UI-042 a repeated issue whose first answer was lost revokes the lost token and issues again with a new key', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const api = get(BastionsApi) as FakeBastionsApi;
    api.failure = new ApiError(409, { code: 'token_already_issued', tokenId: 't-lost' }, 'req-1');
    api.bastions = [sampleBastion({ tokens: [sampleBastionToken({ id: 't-lost', description: 'lost' })] })];
    buttonByText(card(root, 'partners'), 'Rotate token').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-bastion-token-dialog') as HTMLElement, 'Rotate token').click());
    expect(api.calls.filter((c) => c.startsWith('invalidateToken'))).toEqual(['invalidateToken partners t-lost']);
    expect(api.keys).toHaveLength(1);
    expect(root.querySelector('quader-token-secret')).toBeTruthy();
  });

  it('R-API-007 R-UI-042 issuing a token with a session whose sign-in is not recent keeps the non-secret entries as a draft, never a token', async () => {
    browserStorage.clear('session');
    const { fixture, root, get } = await renderScreen(BastionList);
    const api = get(BastionsApi) as FakeBastionsApi;
    api.failure = new ApiError(401, { code: 'reauthentication_required' }, 'req-1');
    buttonByText(card(root, 'partners'), 'Rotate token').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-token-dialog') as HTMLElement;
    typeInto(dialog, 'Description', 'partners 2027');
    typeInto(dialog, 'Lifetime in days', '365');
    buttonByText(dialog, 'Rotate token').click();
    await settle(fixture);
    const stored = browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:'));
    expect(stored).toHaveLength(1);
    expect(JSON.parse(stored[0]![1])).toEqual({ bastion: 'partners', description: 'partners 2027', days: '365' });
    expect(storedText()).not.toContain('qdr_');
    expect(root.querySelector('quader-token-secret')).toBeNull();
    browserStorage.clear('session');
  });

  it('R-API-007 R-UI-042 after the sign-in the draft reopens the token dialog of its registration, once, and the token is issued', async () => {
    browserStorage.clear('session');
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (get) => {
        get(DraftStore).keep({ bastion: 'partners', description: 'partners 2027', days: '365' });
      },
    });
    await settle(fixture);
    const dialogs = overlay().querySelectorAll('quader-bastion-token-dialog');
    expect(dialogs).toHaveLength(1);
    const dialog = dialogs[0] as HTMLElement;
    expect(text(dialog)).toContain('partners');
    expect((dialog.querySelector('input[name="description"]') as HTMLInputElement).value).toBe('partners 2027');
    expect((dialog.querySelector('input[name="days"]') as HTMLInputElement).value).toBe('365');
    expect(browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:'))).toHaveLength(0);
    await answerOf(fixture, () => buttonByText(dialog, 'Rotate token').click());
    expect((get(BastionsApi) as FakeBastionsApi).calls).toContain('createToken partners partners 2027 31536000');
    expect(card(root, 'partners').querySelector('quader-token-secret')).toBeTruthy();
    expect(overlay().querySelectorAll('quader-bastion-token-dialog')).toHaveLength(0);
  });

  it('R-BAS-133 Disable… asks soft or hard with the ETag it read, the badge says Disabling, and Enable enables it again', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const api = get(BastionsApi) as FakeBastionsApi;
    buttonByText(card(root, 'partners'), 'Disable…').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-disable-dialog') as HTMLElement;
    expect(text(dialog.querySelector('h2')!)).toBe('Disable partners?');
    // The two ways, soft chosen, each with its sentence as the radio's description.
    const radios = [...dialog.querySelectorAll<HTMLInputElement>('input[type="radio"]')];
    expect(radios.map((r) => [r.value, r.checked, described(r)])).toEqual([
      ['soft', true, 'No new requests. Downloads that have started finish.'],
      ['hard', false, 'No new requests, and running downloads are cut.'],
    ]);
    expect(text(dialog)).toContain('Clients get 503 Service Unavailable until you enable it again.');
    expect(await seriousViolations(dialog)).toEqual([]);
    await answerOf(fixture, () => buttonByText(dialog, 'Disable').click());
    expect(api.calls).toContain('setDisabled partners soft');
    expect(api.ifMatch).toEqual(['"1"']);
    const partners = card(root, 'partners');
    expect(text(partners.querySelector('[data-testid="bastion-state"]')!)).toBe('pause_circleDisabling');
    // Enable is the primary act while it is disabled; Disable hard… stands while the soft disable drains.
    expect([...partners.querySelectorAll('.head .row-actions button')].map((b) => text(b))).toEqual([
      'Enable partners',
      'Disable hard… partners',
      'Delete partners',
    ]);
    await answerOf(fixture, () => buttonByText(partners, 'Enable').click());
    expect(api.calls).toContain('setDisabled partners null');
    expect(api.ifMatch).toEqual(['"1"', '"2"']);
    expect(text(card(root, 'partners').querySelector('[data-testid="bastion-state"]')!)).toBe('check_circleConnected');
  });

  it('R-BAS-133 the hard way: chosen in the dialog, or Disable hard… while a soft disable lets downloads finish', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const api = get(BastionsApi) as FakeBastionsApi;
    buttonByText(card(root, 'partners'), 'Disable…').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-disable-dialog') as HTMLElement;
    dialog.querySelectorAll<HTMLInputElement>('input[type="radio"]')[1]!.click();
    await answerOf(fixture, () => buttonByText(dialog, 'Disable').click());
    expect(api.calls).toContain('setDisabled partners hard');
    void fixture;
  });

  it('R-BAS-133 Disable hard… while a soft disable lets three downloads finish names what it cuts', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (get) => {
        (get(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ disabled: { mode: 'soft', at: inDays(-1 / 1440) }, state: 'disabling', running: 3 }),
        ];
      },
    });
    const partners = card(root, 'partners');
    expect(text(partners.querySelector('[data-testid="bastion-running"]')!)).toBe('3 downloads still running');
    buttonByText(partners, 'Disable hard…').click();
    await settle(fixture);
    const confirm = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(confirm)).toContain('Disable partners hard?');
    expect(text(confirm)).toContain('3 running downloads are cut.');
    await answerOf(fixture, () => buttonByText(confirm, 'Disable hard').click());
    expect((get(BastionsApi) as FakeBastionsApi).calls).toContain('setDisabled partners hard');
  });

  it('R-BAS-133 each state is one badge with its tone and its tooltip; green only while connected', async () => {
    const at = inDays(-2 / 1440);
    const { root } = await renderScreen(BastionList, {
      setup: (get) => {
        (get(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ name: 'a-connected' }),
          sampleBastion({ name: 'b-new', state: 'noContact', contacts: [] }),
          sampleBastion({ name: 'c-lost', state: 'contactLost', contacts: [sampleBastionContact({ contactAt: inDays(-20 / 1440) })] }),
          sampleBastion({ name: 'd-draining', state: 'disabling', running: 1, disabled: { mode: 'soft', at } }),
          sampleBastion({ name: 'e-off', state: 'disabled', disabled: { mode: 'hard', at } }),
          sampleBastion({ name: 'f-unconfirmed', state: 'disableUnconfirmed', disabled: { mode: 'soft', at } }),
        ];
      },
    });
    const badge = (name: string): HTMLElement => card(root, name).querySelector<HTMLElement>('[data-testid="bastion-state"]')!;
    const look = (name: string): [string, string, string] => [text(badge(name)), [...badge(name).classList].sort().join(' '), described(badge(name))];
    expect(look('a-connected')).toEqual(['check_circleConnected', 'badge ok state', '']);
    expect(look('b-new')).toEqual(['scheduleNo contact yet', 'badge state', '']);
    expect(look('c-lost')).toEqual(['warningContact lost', 'badge state warn', 'No replica has made contact for 20 minutes.']);
    expect(look('d-draining')[0]).toBe('pause_circleDisabling');
    expect(look('d-draining')[2]).toMatch(/^Soft, since \d/);
    expect(text(card(root, 'd-draining').querySelector('[data-testid="bastion-running"]')!)).toBe('1 download still running');
    expect(look('e-off').slice(0, 2)).toEqual(['blockDisabled', 'badge state']);
    expect(look('e-off')[2]).toMatch(/^Hard, since \d/);
    expect(card(root, 'e-off').querySelector('[data-testid="bastion-running"]')).toBeNull();
    expect(look('f-unconfirmed')).toEqual([
      'warningDisable not confirmed',
      'badge state warn',
      'Not every replica has confirmed it. The main installation refuses the Bastion\'s requests; a replica that has not learned of the disable serves from its cache until its next contact, at most for its grace period.',
    ]);
    // A badge with a tooltip is reached by the keyboard; one without is not.
    expect(badge('c-lost').getAttribute('tabindex')).toBe('0');
    expect(badge('a-connected').getAttribute('tabindex')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-BAS-004 a change made by someone else in between is a 412 and is shown', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const api = get(BastionsApi) as FakeBastionsApi;
    const read = api.get.bind(api);
    api.get = async (name) => {
      const answer = await read(name);
      api.bumpRevision(name);
      return answer;
    };
    await answerOf(fixture, () => buttonByText(card(root, 'standby'), 'Enable').click());
    expect(text(card(root, 'standby').querySelector('[data-testid="bastion-state"]')!)).toBe('warningDisable not confirmed');
    expect(text(card(root, 'standby'))).toContain('Changed by someone else');
  });

  it('R-BAS-004 deleting asks for the name and removes the registration', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    buttonByText(card(root, 'partners'), 'Delete').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect((buttonByText(dialog, 'Delete') as HTMLButtonElement).disabled).toBe(true);
    type(dialog.querySelector<HTMLInputElement>('#confirm-name')!, 'partners');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(dialog, 'Delete').click());
    expect((get(BastionsApi) as FakeBastionsApi).calls).toContain('delete partners');
    expect(card(root, 'partners')).toBeUndefined();
    expect(card(root, 'standby')).toBeTruthy();
  });

  it('R-BAS-006 R-BAS-133 invalidates a token after a confirmation; then the section offers Issue token', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    buttonByText(card(root, 'partners'), 'Invalidate').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(dialog)).toContain('Invalidate this token?');
    expect(text(dialog)).toContain('“partners 2026” stops working at once on every replica, for good.');
    await answerOf(fixture, () => buttonByText(dialog, 'Invalidate').click());
    expect((get(BastionsApi) as FakeBastionsApi).calls).toContain('invalidateToken partners 0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e41');
    expect(text(card(root, 'partners').querySelector('[data-testid="bastion-tokens"]')!)).toMatch(/^Tokens\s*No token yet\.\s*Issue token partners$/);
  });

  it('R-BAS-007 Issue token while there is none, Rotate token once there is one: the dialog says the new one works beside the old', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (get) => {
        (get(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion({ tokens: [] }), sampleBastion({ name: 'standby', description: '' })];
      },
    });
    buttonByText(card(root, 'partners'), 'Issue token').click();
    await settle(fixture);
    let dialog = overlay().querySelector('quader-bastion-token-dialog') as HTMLElement;
    expect(text(dialog.querySelector('h2')!)).toBe('Issue a token for the Bastion');
    await answerOf(fixture, () => buttonByText(dialog, 'Issue token').click());
    expect((get(BastionsApi) as FakeBastionsApi).calls.filter((c) => c.startsWith('createToken'))).toHaveLength(1);
    // With a token the act is Rotate token, inside Tokens; the head holds none of the token's acts.
    expect([...card(root, 'partners').querySelectorAll('.head button')].map((b) => text(b)).some((t) => t.includes('token'))).toBe(false);
    buttonByText(card(root, 'standby'), 'Rotate token').click();
    await settle(fixture);
    dialog = overlay().querySelector('quader-bastion-token-dialog') as HTMLElement;
    expect(text(dialog.querySelector('h2')!)).toBe('Rotate the token of standby');
    expect(text(dialog)).toContain('The new token works beside the old one.');
    expect(buttonByText(dialog, 'Rotate token')).toBeTruthy();
  });

  it('R-BAS-004 endpoints:read alone shows the list and offers no action', async () => {
    const { root } = await renderScreen(BastionList, { capabilities: ['endpoints:read'] });
    expect(card(root, 'partners')).toBeTruthy();
    // The fold of a card's Details is no action (R-UI-240).
    expect([...root.querySelectorAll('button')].map((b) => text(b)).filter((t) => !/^New Bastion|^info$|^chevron_right/.test(t))).toEqual([]);
    const create = buttonByText(root, 'New Bastion') as HTMLButtonElement;
    expect(create.disabled).toBe(true);
    expect(text(root)).toContain('endpoints:write');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-BAS-004 tokens:revoke alone may revoke a token and nothing else', async () => {
    const { root } = await renderScreen(BastionList, { capabilities: ['endpoints:read', 'tokens:revoke'] });
    const partners = card(root, 'partners');
    expect(buttonByText(partners, 'Invalidate')).toBeTruthy();
    expect([...partners.querySelectorAll('button')].map((b) => text(b)).filter((t) => !/^info$|^chevron_right/.test(t))).toEqual(['Invalidate partners 2026']);
  });

  it('R-BAS-007 shows the empty state, the loading failure with a retry, and recovers', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (get) => {
        (get(BastionsApi) as FakeBastionsApi).bastions = [];
      },
    });
    expect(text(root)).toContain('There is no Bastion yet.');
    // The action that fills the list stands once, in the header (Q-UI-565).
    expect([...root.querySelectorAll('button')].filter((b) => b.textContent?.trim() === 'New Bastion')).toHaveLength(1);
    expect(root.querySelector('quader-empty-state button')).toBeNull();
    const api = get(BastionsApi) as FakeBastionsApi;
    api.listFailure = new ApiError(503, { code: 'unavailable' }, 'req-1');
    api.bastions = [sampleBastion()];
    const again = await renderScreen(BastionList, {
      setup: (g) => {
        (g(BastionsApi) as FakeBastionsApi).listFailure = new ApiError(503, { code: 'unavailable' }, 'req-1');
      },
    });
    expect(again.root.querySelector('quader-error-notice')).toBeTruthy();
    expect(again.root.querySelector('quader-bastion-card')).toBeNull();
    (again.get(BastionsApi) as FakeBastionsApi).listFailure = null;
    buttonByText(again.root, 'Retry').click();
    await settle(again.fixture);
    expect(again.root.querySelector('quader-bastion-card')).toBeTruthy();
    void fixture;
  });
});

describe('Direct reads from the object store on a Bastion card (R-BAS-071)', () => {
  const toggle = (root: HTMLElement, name: string): HTMLButtonElement | null =>
    card(root, name).querySelector<HTMLButtonElement>('[data-testid="bastion-handover-row"] button[role="switch"]');
  const reasons = (root: HTMLElement, name: string): Element | null =>
    card(root, name).querySelector('[data-testid="bastion-handover-reasons"]');
  /** The lines of the reasons without the glyph names of their icons. */
  const lines = (el: Element): string[] =>
    [...el.querySelectorAll('p.warn')].map((p) => {
      const copy = p.cloneNode(true) as Element;
      copy.querySelectorAll('.material-icons').forEach((i) => i.remove());
      return text(copy);
    });
  /** One connection a Bastion can read, one whose address is plain http, and an encrypted one. */
  const mixed = (links: FakeDownloadLinksApi): void => {
    links.current = downloadLinkSettings({
      connections: [
        linkConnection(),
        linkConnection({
          name: 'eu-backup',
          endpoint: 'http://seaweedfs.quader.svc:8333',
          usable: false,
          reasons: [{ code: 'not_https', detail: null }],
          handoverUsable: false,
          handoverReasons: [{ code: 'not_https', detail: null }],
        }),
        linkConnection({ name: 'archive', encrypted: true, usable: false, reasons: [{ code: 'encrypted', detail: null }] }),
      ],
    });
  };

  /** Counts the reads of the download link settings. */
  const counted = (links: FakeDownloadLinksApi): { reads: number } => {
    const count = { reads: 0 };
    const read = links.settings.bind(links);
    links.settings = async () => {
      count.reads++;
      return read();
    };
    return count;
  };

  it('R-BAS-071 a new registration shows the switch off in its row with the help behind the info sign, and no line of the connections', async () => {
    let count = { reads: 0 };
    const { root } = await renderScreen(BastionList, { setup: (g) => void (count = counted(g(DownloadLinksApi) as FakeDownloadLinksApi)) });
    const sw = toggle(root, 'partners')!;
    expect(sw.getAttribute('aria-checked')).toBe('false');
    expect(sw.getAttribute('aria-label')).toBe('Direct reads from the object store for partners');
    const row = card(root, 'partners').querySelector('[data-testid="bastion-handover-row"]')!;
    expect(row.contains(sw)).toBe(true);
    const sign = row.querySelector('button.help-sign')!;
    expect(sign.getAttribute('aria-label')).toBe('About Direct reads from the object store');
    expect(described(sign)).toBe('Large files go from the object store to this Bastion by a link per file. The main installation still decides and counts every download.');
    expect(text(card(root, 'partners'))).not.toContain('Large files go');
    // Only a plain connection: no key leaves for the DMZ, so no line says so.
    expect(row.querySelector('[data-testid="bastion-handover-keys"]')).toBeNull();
    expect(reasons(root, 'partners')).toBeNull();
    // The connections are read once for the cards, also while every switch is off (the key line is read before switching on).
    expect(count.reads).toBe(1);
  });

  it('R-BAS-071 the line that a Bastion is handed each file\'s key shows only while an encrypted connection exists, before the switch is on too', async () => {
    const { root } = await renderScreen(BastionList, { setup: (g) => mixed(g(DownloadLinksApi) as FakeDownloadLinksApi) });
    const row = card(root, 'partners').querySelector('[data-testid="bastion-handover-row"]')!;
    const keys = row.querySelector('[data-testid="bastion-handover-keys"]')!;
    expect(text(keys)).toBe('Hands this Bastion the key of each file it reads from an encrypted connection.');
    expect(toggle(root, 'partners')!.getAttribute('aria-describedby')).toBe(keys.id);
    expect(reasons(root, 'partners')).toBeNull();
  });

  it('R-BAS-071 switching on sends the merge patch with the ETag it read; once on, a connection a Bastion cannot read names its reason and the link to the storage settings', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (g) => mixed(g(DownloadLinksApi) as FakeDownloadLinksApi),
    });
    const api = get(BastionsApi) as FakeBastionsApi;
    await answerOf(fixture, () => toggle(root, 'partners')!.click());
    expect(api.calls).toContain('setHandover partners true');
    expect(api.ifMatch).toEqual(['"1"']);
    expect(toggle(root, 'partners')!.getAttribute('aria-checked')).toBe('true');
    const why = reasons(root, 'partners')!;
    // archive is encrypted and its address and link check let a Bastion read it with each file's key: no line (Q-BAS-300).
    expect(lines(why)).toEqual(['Files of eu-backup still come through the main installation: its address does not use https.']);
    const link = why.querySelector<HTMLAnchorElement>('a')!;
    expect(text(link)).toBe('Public addresses in the storage settings');
    expect(link.getAttribute('href')).toBe('/admin/settings/storage#details');
    // The other card is off and says nothing of the connections.
    expect(reasons(root, 'standby')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
    // Off again, and the reasons go.
    await answerOf(fixture, () => toggle(root, 'partners')!.click());
    expect(api.calls).toContain('setHandover partners false');
    expect(reasons(root, 'partners')).toBeNull();
  });

  /** A replica's report with its direct reads per connection (R-BAS-075). */
  const reported = (replica: string, handovers: NonNullable<Bastion['status'][number]['handovers']>): Bastion['status'][number] => ({
    ...sharedReport(replica, 'shared'),
    handovers,
  });
  /** Every line under the row, warning or not, without the glyph names of their icons. */
  const allLines = (el: Element): string[] =>
    [...el.querySelectorAll('[data-testid="bastion-handover-line"]')].map((p) => {
      const copy = p.cloneNode(true) as Element;
      copy.querySelectorAll('.material-icons').forEach((i) => i.remove());
      return text(copy);
    });
  const kinds = (el: Element): (string | null)[] => [...el.querySelectorAll('[data-testid="bastion-handover-line"]')].map((p) => p.getAttribute('data-kind'));

  it('R-BAS-075 each connection a Bastion can read says what its replicas read: working with the last read, failing with the store\'s answer, or not read yet', async () => {
    // Every instant once: the fixture and the expected sentences format the same ones, so the test holds at any time of day (an
    // instant taken again for the expectation crossed midnight between the two reads of the clock and named another day). The
    // clock starts 15 ms before the local midnight and runs on, so every run crosses it while the screen renders.
    const today = new Date();
    vi.useFakeTimers({ toFake: ['Date'], shouldAdvanceTime: true, now: new Date(today.getFullYear(), today.getMonth(), today.getDate(), 23, 59, 59, 985) });
    onTestFinished(() => void vi.useRealTimers());
    const read = inDays(-1 / 24);
    const failed = inDays(-1 / 1440);
    const readBefore = inDays(-1);
    const failedBefore = inDays(-2);
    const { root } = await renderScreen(BastionList, {
      setup: (g) => {
        (g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({
            switches: handoverSwitches(true),
            status: [
              reported('quader-bastion-7d9c-x2k4q', [
                { connection: 'default', lastRead: read, failure: null },
                { connection: 'eu-backup', lastRead: readBefore, failure: { outcome: 'fallback', at: failedBefore, status: 503, reason: 'the store answered 503' } },
              ]),
              // The newest failure of any replica wins over an older read of another.
              reported('quader-bastion-7d9c-m8v2j', [
                { connection: 'eu-backup', lastRead: null, failure: { outcome: 'fallback', at: failed, status: 403, reason: 'the store answered 403' } },
              ]),
            ],
          }),
        ];
        (g(DownloadLinksApi) as FakeDownloadLinksApi).current = downloadLinkSettings({
          connections: [linkConnection(), linkConnection({ name: 'eu-backup' }), linkConnection({ name: 'archive' })],
        });
      },
    });
    const why = reasons(root, 'partners')!;
    expect(kinds(why)).toEqual(['working', 'failing', 'untried']);
    expect(allLines(why)).toEqual([
      `Files of default come from the object store. Last read at ${formatTime(read, { part: 'datetime' })}.`,
      `Files of eu-backup came through the main installation on quader-bastion-7d9c-m8v2j at ${formatTime(failed, { part: 'datetime' })}: the store answered 403. Last read from the object store at ${formatTime(readBefore, { part: 'datetime' })}.`,
      'Files of archive have not been read from the object store yet.',
    ]);
    // Only the failing line warns, and the link to the storage settings follows it.
    expect(lines(why)).toHaveLength(1);
    expect(why.querySelector<HTMLAnchorElement>('a')!.getAttribute('href')).toBe('/admin/settings/storage#details');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-BAS-075 on while no replica read anything, every connection reads "not read yet", never as working, and no link is offered', async () => {
    const { root } = await renderScreen(BastionList, {
      setup: (g) => {
        (g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion({ switches: handoverSwitches(true) })];
      },
    });
    expect(toggle(root, 'partners')!.getAttribute('aria-checked')).toBe('true');
    const why = reasons(root, 'partners')!;
    expect(allLines(why)).toEqual(['Files of default have not been read from the object store yet.']);
    expect(lines(why)).toEqual([]);
    expect(why.querySelector('a')).toBeNull();
  });

  it('R-BAS-075 a read that broke off and bytes that were refused name their outcome, and a connection without a read says so', () => {
    const at = inDays(-1 / 1440);
    const rows = handoverRows(
      [
        reported('quader-bastion-0', [
          { connection: 'default', lastRead: null, failure: { outcome: 'continued', at, status: null, reason: 'the read broke off after 131072 of 196608 bytes: unexpected EOF' } },
          { connection: 'vault', lastRead: null, failure: { outcome: 'refused', at, status: null, reason: 'the bytes read are not the blob\'s digest' } },
        ]),
      ],
      [linkConnection(), linkConnection({ name: 'vault' })],
    );
    const when = formatTime(at, { part: 'datetime' });
    expect(rows.map((r) => [r.kind, r.warn, plainText(r.text)])).toEqual([
      [
        'failing',
        true,
        `A read of default from the object store broke off on quader-bastion-0 at ${when} and finished through the main installation: the read broke off after 131072 of 196608 bytes: unexpected EOF. No read from the object store yet.`,
      ],
      ['failing', true, `A read of vault from the object store was refused on quader-bastion-0 at ${when}: the bytes read are not the blob's digest. No read from the object store yet.`],
    ]);
    // A read after the failure is working again.
    expect(
      handoverRows([reported('quader-bastion-0', [{ connection: 'default', lastRead: inDays(0), failure: { outcome: 'fallback', at, status: 403, reason: 'the store answered 403' } }])], [linkConnection()]).map(
        (r) => r.kind,
      ),
    ).toEqual(['working']);
  });

  it('R-BAS-071 an encrypted connection is judged by its handover reasons like a plain one: one a Bastion can read shows nothing, one it cannot names its reason and the link', async () => {
    const encrypted = (name: string, over: Partial<DownloadLinkConnection> = {}): DownloadLinkConnection =>
      linkConnection({ name, encrypted: true, usable: false, reasons: [{ code: 'encrypted', detail: null }], ...over });
    const { root } = await renderScreen(BastionList, {
      setup: (g) => {
        (g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion({ switches: handoverSwitches(true) })];
        (g(DownloadLinksApi) as FakeDownloadLinksApi).current = downloadLinkSettings({
          connections: [
            linkConnection(),
            encrypted('archive'),
            encrypted('vault', {
              handoverUsable: false,
              handoverReasons: [{ code: 'link_check_failed', detail: 'the link answered 403 with 0 bytes', check: { outcome: 'unexpected_answer', status: 403, bytes: 0, expectedStatus: 200, expectedBytes: 2048 } }],
            }),
          ],
        });
      },
    });
    const why = reasons(root, 'partners')!;
    expect(lines(why)).toEqual([
      'Files of vault still come through the main installation: its object store did not answer a test link as expected (the test link answered with status 403 and 0 bytes instead of status 200 and 2,048 bytes).',
    ]);
    expect(why.querySelector<HTMLAnchorElement>('a')!.getAttribute('href')).toBe('/admin/settings/storage#details');
  });

  it('R-BAS-071 each reason of R-STOR-096 has its clause, and the reasons of one connection share its line', () => {
    expect(
      handoverRows(
        [],
        [
          linkConnection({
            name: 'default',
            handoverUsable: false,
            handoverReasons: [
              { code: 'quader_host', detail: 'quader.example.com' },
              { code: 'link_check_failed', detail: 'the link answered 403 with 0 bytes', check: { outcome: 'override_ignored', header: 'Content-Disposition', value: '', expectedValue: 'attachment' } },
            ],
          }),
        ],
      ).map((l) => [l.kind, plainText(l.text)]),
    ).toEqual([
      [
        'unusable',
        'Files of default still come through the main installation: its address lies under quader.example.com, an address of Quader; its object store did not answer a test link as expected (its answer carries no Content-Disposition instead of “attachment”).',
      ],
    ]);
    expect(handoverRows([], [linkConnection(), linkConnection({ name: 'b', handoverUsable: true })]).filter((r) => r.warn)).toEqual([]);
  });

  it('R-BAS-071 a change made in between is a 412 that stands under the row, and the switch keeps the state the server has', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const api = get(BastionsApi) as FakeBastionsApi;
    const read = api.get.bind(api);
    api.get = async (name) => {
      const answer = await read(name);
      api.bumpRevision(name);
      return answer;
    };
    await answerOf(fixture, () => toggle(root, 'partners')!.click());
    const block = card(root, 'partners').querySelector('quader-bastion-handover')!;
    expect(text(block)).toContain('Changed by someone else');
    expect(toggle(root, 'partners')!.getAttribute('aria-checked')).toBe('false');
    expect(toggle(root, 'partners')!.getAttribute('aria-busy')).toBeNull();
  });

  it('R-BAS-071 a refusal of the server stands under the row', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    (get(BastionsApi) as FakeBastionsApi).failure = new ApiError(403, { code: 'forbidden', detail: 'The caller lacks endpoints:write.' }, 'req-9');
    await answerOf(fixture, () => toggle(root, 'partners')!.click());
    const block = card(root, 'partners').querySelector('quader-bastion-handover')!;
    expect(block.querySelector('quader-error-notice')).toBeTruthy();
    expect(toggle(root, 'partners')!.getAttribute('aria-checked')).toBe('false');
  });

  it('R-BAS-071 who may only read sees the word On or Off in the row, the help and the reasons, and is offered no switch', async () => {
    const { root } = await renderScreen(BastionList, {
      capabilities: ['endpoints:read', 'settings:read'],
      setup: (g) => {
        (g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion({ switches: handoverSwitches(true) }), sampleBastion({ id: 'b-2', name: 'standby', switches: handoverSwitches(false) })];
        mixed(g(DownloadLinksApi) as FakeDownloadLinksApi);
      },
    });
    expect(toggle(root, 'partners')).toBeNull();
    expect(text(card(root, 'partners').querySelector('[data-testid="bastion-handover-state"]')!)).toBe('On');
    expect(text(card(root, 'standby').querySelector('[data-testid="bastion-handover-state"]')!)).toBe('Off');
    expect(signs(card(root, 'partners').querySelector('[data-testid="bastion-handover-row"]')!).map(([name]) => name)).toEqual([
      'About Direct reads from the object store',
    ]);
    // eu-backup's address; the encrypted archive can be read with each file's key and has no line (Q-BAS-300).
    expect(lines(reasons(root, 'partners')!)).toHaveLength(1);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-BAS-071 without settings:read the connections are not read: the card names what the replicas reported, or that nothing was read yet', async () => {
    let count = { reads: 0 };
    const failed = inDays(-1 / 1440);
    const { root } = await renderScreen(BastionList, {
      capabilities: ['endpoints:read', 'endpoints:write'],
      setup: (g) => {
        (g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ switches: handoverSwitches(true) }),
          sampleBastion({
            id: 'b-2',
            name: 'standby',
            switches: handoverSwitches(true),
            status: [reported('quader-bastion-0', [{ connection: 'default', lastRead: null, failure: { outcome: 'fallback', at: failed, status: null, reason: 'the store could not be reached' } }])],
          }),
        ];
        mixed(g(DownloadLinksApi) as FakeDownloadLinksApi);
        count = counted(g(DownloadLinksApi) as FakeDownloadLinksApi);
      },
    });
    expect(toggle(root, 'partners')!.getAttribute('aria-checked')).toBe('true');
    expect(allLines(reasons(root, 'partners')!)).toEqual(['No replica of this Bastion has read a file from the object store yet.']);
    expect(allLines(reasons(root, 'standby')!)).toEqual([
      `Files of default came through the main installation on quader-bastion-0 at ${formatTime(failed, { part: 'datetime' })}: the store could not be reached. No read from the object store yet.`,
    ]);
    expect(count.reads).toBe(0);
  });

  it('R-BAS-071 connections that cannot be read leave the switch with the replicas\' word alone in its row', async () => {
    const { root } = await renderScreen(BastionList, {
      setup: (g) => {
        (g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion({ switches: handoverSwitches(true) })];
        (g(DownloadLinksApi) as FakeDownloadLinksApi).settings = () => Promise.reject(new ApiError(503, { code: 'unavailable' }, 'req-2'));
      },
    });
    expect(toggle(root, 'partners')!.getAttribute('aria-checked')).toBe('true');
    expect(allLines(reasons(root, 'partners')!)).toEqual(['No replica of this Bastion has read a file from the object store yet.']);
    expect(root.querySelector('quader-error-notice')).toBeNull();
  });
});

describe('The addresses a Bastion connects from (R-UI-243)', () => {
  // The list stands in the card's Details, the warnings in plain view on the card (Q-UI-1483, R-UI-240).
  const section = (root: HTMLElement, name: string): HTMLElement => card(root, name).querySelector<HTMLElement>('quader-bastion-egress[part="list"]')!;
  const warnings = (root: HTMLElement, name: string): HTMLElement =>
    card(root, name).querySelector<HTMLElement>('quader-bastion-egress[part="warnings"]')!;
  const lineText = (el: Element): string => {
    const copy = el.cloneNode(true) as Element;
    copy.querySelectorAll('.material-icons, button').forEach((i) => i.remove());
    return text(copy);
  };
  const fields = (el: HTMLElement): HTMLInputElement[] => [...el.querySelectorAll<HTMLInputElement>('input')];
  /** A registration with no network, whose two replicas made contact from one address and an IPv6 one. */
  const unconfigured = () =>
    sampleBastion({
      egress: [],
      contacts: [
        sampleBastionContact({ clientAddress: '198.51.100.21' }),
        sampleBastionContact({ replica: 'quader-bastion-7d9c-m8v2j', clientAddress: '2001:db8:4::7', contactAt: inDays(-0.02) }),
        sampleBastionContact({ replica: 'quader-bastion-7d9c-q1w2e', clientAddress: '198.51.100.21', contactAt: inDays(-0.03) }),
      ],
    });

  it('R-UI-243 each address a replica came from is offered once with its consequence, and Add sends one PATCH with the list and that address', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [unconfigured()]),
    });
    const api = get(BastionsApi) as FakeBastionsApi;
    const egress = section(root, 'partners');
    const warn = warnings(root, 'partners');
    expect(text(egress.querySelector('h4')!).replace(/info$/, '').trim()).toBe('Addresses this Bastion connects from');
    expect(egress.closest('quader-disclosure')).not.toBeNull();
    expect(warn.closest('quader-disclosure')).toBeNull();
    // The list's help stands behind the sign beside its heading (R-UI-267), and names the group of fields.
    expect(signs(egress.querySelector('h4')!)).toEqual([
      [
        'About Addresses this Bastion connects from',
        "The main installation believes the caller's address a Bastion forwards only from these addresses. While none is listed, all callers count as the Bastion's own address.",
      ],
    ]);
    expect(text(egress)).not.toContain('The main installation believes');
    // The offers say what the empty list means: the empty list's own warning would say it twice (Q-UI-1624).
    expect(warn.querySelector('[data-testid="bastion-egress-empty"]')).toBeNull();
    const offers = [...warn.querySelectorAll('[data-testid="bastion-egress-unlisted"]')];
    expect(offers.map(lineText)).toEqual([
      'Its last contact came from 198.51.100.21, which is not listed: callers through it share one budget and one block.',
      'Its last contact came from 2001:db8:4::7, which is not listed: callers through it share one budget and one block.',
    ]);
    // The default of a new registration, the empty list, is one empty field, as wide as a host.
    expect(fields(egress).map((f) => f.value)).toEqual(['']);
    expect(fields(egress)[0]!.classList).toContain('field-w-name');
    expect(fields(egress)[0]!.getAttribute('aria-label')).toBe('Address or network 1 of partners');
    expect(button(egress, 'Save changes').disabled).toBe(true);
    expect(await seriousViolations(root)).toEqual([]);

    await answerOf(fixture, () => buttonByText(offers[0]!, 'Add 198.51.100.21').click());
    expect(api.calls).toEqual(['setEgress partners 198.51.100.21']);
    expect(api.ifMatch).toEqual(['"1"']);
    expect(warn.querySelector('[data-testid="bastion-egress-empty"]')).toBeNull();
    expect([...warn.querySelectorAll('[data-testid="bastion-egress-unlisted"]')].map(lineText)).toEqual([
      'Its last contact came from 2001:db8:4::7, which is not listed: callers through it share one budget and one block.',
    ]);
    expect(fields(egress).map((f) => f.value)).toEqual(['198.51.100.21/32']);
  });

  it('R-UI-243 the empty list warns only after a contact that no offer covers, never before a contact', async () => {
    const { root } = await renderScreen(BastionList, {
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ egress: [], contacts: [sampleBastionContact({ clientAddress: null })] }),
          sampleBastion({ id: 'b-2', name: 'standby', egress: [], contacts: [] }),
        ]),
    });
    expect(lineText(warnings(root, 'partners').querySelector('[data-testid="bastion-egress-empty"]')!)).toBe(
      'No address this Bastion connects from is listed: all its callers share one budget and one block.',
    );
    expect(warnings(root, 'standby').querySelector('[data-testid="bastion-egress-empty"]')).toBeNull();
  });

  it('R-UI-243 the list is edited field by field and saved with the ETag it read; a refusal stands under its field and the entries stay', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const api = get(BastionsApi) as FakeBastionsApi;
    const egress = section(root, 'partners');
    expect(fields(egress).map((f) => f.value)).toEqual(['198.51.100.16/28']);
    expect(warnings(root, 'partners').querySelector('[data-testid="bastion-egress-empty"]')).toBeNull();
    expect(warnings(root, 'partners').querySelector('[data-testid="bastion-egress-unlisted"]')).toBeNull();
    button(egress, 'Add address').click();
    await settle(fixture);
    type(fields(egress)[1]!, '0.0.0.0/0');
    await settle(fixture);
    await answerOf(fixture, () => button(egress, 'Save changes').click());
    expect(api.calls).toEqual(['setEgress partners 198.51.100.16/28 0.0.0.0/0']);
    expect(text(egress.querySelector('.field-error')!)).toContain('A network of every address, such as 0.0.0.0/0, is not allowed. List the addresses that are meant.');
    expect(fields(egress)[1]!.getAttribute('aria-invalid')).toBe('true');
    expect(fields(egress).map((f) => f.value)).toEqual(['198.51.100.16/28', '0.0.0.0/0']);
    // A refusal of entries alone stands at them, with no notice besides.
    expect(egress.querySelector('quader-error-notice')).toBeNull();

    // The corrected entry's error leaves at once (R-UI-044), before the next save.
    type(fields(egress)[1]!, '2001:db8:4::/64');
    await settle(fixture);
    expect(egress.querySelector('.field-error')).toBeNull();
    expect(fields(egress)[1]!.getAttribute('aria-invalid')).toBeNull();
    await answerOf(fixture, () => button(egress, 'Save changes').click());
    expect(api.calls.at(-1)).toBe('setEgress partners 198.51.100.16/28 2001:db8:4::/64');
    expect(egress.querySelector('.field-error')).toBeNull();
    // Removing every network leaves one empty field, and the empty list is saved as [].
    for (const b of [...egress.querySelectorAll<HTMLButtonElement>('.row button')]) b.click();
    await settle(fixture);
    expect(fields(egress).map((f) => f.value)).toEqual(['']);
    await answerOf(fixture, () => button(egress, 'Save changes').click());
    expect(api.calls.at(-1)).toBe('setEgress partners ');
    expect(warnings(root, 'partners').querySelectorAll('[data-testid="bastion-egress-unlisted"]')).toHaveLength(2);
  });

  it('R-UI-243 a refusal stays at its entry when another field leaves, and leaves with its own entry', async () => {
    const { fixture, root } = await renderScreen(BastionList);
    const egress = section(root, 'partners');
    button(egress, 'Add address').click();
    await settle(fixture);
    type(fields(egress)[1]!, '0.0.0.0/0');
    await settle(fixture);
    await answerOf(fixture, () => button(egress, 'Save changes').click());
    expect(fields(egress)[1]!.getAttribute('aria-invalid')).toBe('true');
    // The first entry leaves: the refused one moves up, and its error with it.
    egress.querySelectorAll<HTMLButtonElement>('.row button')[0]!.click();
    await settle(fixture);
    expect(fields(egress).map((f) => f.value)).toEqual(['0.0.0.0/0']);
    expect(fields(egress)[0]!.getAttribute('aria-invalid')).toBe('true');
    expect(egress.querySelectorAll('.field-error')).toHaveLength(1);
    egress.querySelectorAll<HTMLButtonElement>('.row button')[0]!.click();
    await settle(fixture);
    expect(egress.querySelector('.field-error')).toBeNull();
  });

  it('R-UI-243 who may only read sees the networks as text and the warnings, and is offered no field and no Add', async () => {
    const { root } = await renderScreen(BastionList, {
      capabilities: ['endpoints:read'],
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ egress: ['198.51.100.16/28', '2001:db8:4::/64'], contacts: [sampleBastionContact({ clientAddress: '192.0.2.9' })] }),
          { ...unconfigured(), id: 'b-2', name: 'standby' },
        ]),
    });
    const partners = section(root, 'partners');
    expect(text(partners.querySelector('[data-testid="bastion-egress-list"]')!)).toBe('198.51.100.16/28, 2001:db8:4::/64');
    expect(fields(partners)).toHaveLength(0);
    const partnersWarn = warnings(root, 'partners');
    expect(lineText(partnersWarn.querySelector('[data-testid="bastion-egress-unlisted"]')!)).toBe(
      'Its last contact came from 192.0.2.9, which is not listed: callers through it share one budget and one block.',
    );
    expect(partnersWarn.querySelector('[data-testid="bastion-egress-unlisted"] button')).toBeNull();
    expect(warnings(root, 'standby').querySelectorAll('[data-testid="bastion-egress-unlisted"]')).toHaveLength(2);
    // The reader gets the same help sign beside the list's heading.
    expect(signs(section(root, 'partners').querySelector('h4')!)).toHaveLength(1);
    expect(text(section(root, 'standby').querySelector('[data-testid="bastion-egress-list"]')!)).toBe('No address is listed.');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-243 an address lies in a network of its own family, an IPv4 address in IPv6 form as the IPv4 one', () => {
    expect(inNetworks('198.51.100.20', ['198.51.100.16/28'])).toBe(true);
    expect(inNetworks('198.51.100.32', ['198.51.100.16/28'])).toBe(false);
    expect(inNetworks('::ffff:198.51.100.20', ['198.51.100.20/32'])).toBe(true);
    expect(inNetworks('2001:db8:4::7', ['2001:db8:4::/64'])).toBe(true);
    expect(inNetworks('2001:db8:5::7', ['2001:db8:4::/64'])).toBe(false);
    expect(inNetworks('2001:0db8:0004:0000:0000:0000:0000:0007', ['2001:db8:4::7/128'])).toBe(true);
    expect(inNetworks('198.51.100.20', ['::/0'])).toBe(false);
    expect(inNetworks('not an address', ['0.0.0.0/1'])).toBe(false);
    expect(
      unlistedContacts(
        sampleBastion({
          egress: ['10.0.0.0/8'],
          contacts: [
            sampleBastionContact({ clientAddress: '10.1.2.3' }),
            sampleBastionContact({ presence: 'unlisted', clientAddress: null }),
            sampleBastionContact({ presence: 'unlisted', clientAddress: '192.0.2.1' }),
          ],
        }),
      ),
    ).toEqual(['192.0.2.1']);
  });
});

describe('A registration the configuration declares (R-BAS-127)', () => {
  const declared = () =>
    sampleBastion({
      declared: { since: inDays(-2), secretName: 'quader-bastion-token' },
      egress: ['10.252.0.0/16'],
      tokens: [
        sampleBastionToken({ id: 't-declared', description: 'Bastion partners (declared in the configuration)', expiresAt: null, declared: true }),
        sampleBastionToken({ id: 't-issued', description: 'partners 2026' }),
      ],
    });

  it('R-BAS-127 R-UI-270 the card shows Helm configuration in its head with its help; Delete, Rotate token and Invalidate of the declared token stand unavailable with their reasons; an issued token is invalidated', async () => {
    const { root } = await renderScreen(BastionList, {
      setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [declared()]),
    });
    const partners = card(root, 'partners');
    // A lock and two words in the head (Q-UI-1629); what they mean behind its sign.
    const source = partners.querySelector('.head [data-testid="bastion-declared"]')!;
    expect(text(source).replace(/^lock|info$/g, '').trim()).toBe('Helm configuration');
    expect(signs(source)).toEqual([
      [
        'About Helm configuration',
        'Its description, its addresses and its token are set in bastions.declared of the Helm configuration and changed there.',
      ],
    ]);
    // The owner: "Der Button gehört zurückgeholt, ausgegraut und mit diesem Tooltip versehen" (R-UI-270, Q-UI-1636).
    const remove = partners.querySelector<HTMLButtonElement>('[data-testid="bastion-delete"]')!;
    expect(unavailableReason(remove)).toBe('Set in bastions.declared of the Helm configuration: remove it there first, then delete it here.');
    const rotate = partners.querySelector<HTMLButtonElement>('[data-testid="bastion-rotate"]')!;
    expect(unavailableReason(rotate)).toBe('Its token is set in bastions.declared of the Helm configuration: put a new value into its Secret.');
    const buttons = [...partners.querySelectorAll('button')].map((b) => text(b)).filter((t) => !/^info$/.test(t));
    expect(buttons.filter((b) => b.startsWith('Invalidate'))).toEqual(['Invalidate Token of the Helm configuration', 'Invalidate partners 2026']);
    // The values file rules the declared token (Q-BAS-517): its Invalidate stays, unavailable, with the reason of Rotate token.
    const [helmInvalidate, issuedInvalidate] = [...partners.querySelectorAll<HTMLButtonElement>('button')].filter((b) => text(b).startsWith('Invalidate'));
    expect(unavailableReason(helmInvalidate!)).toBe('Its token is set in bastions.declared of the Helm configuration: put a new value into its Secret.');
    expect(issuedInvalidate!.getAttribute('aria-disabled')).toBeNull();
    const rows = partners.querySelectorAll('table')[1]!.querySelectorAll('tbody tr');
    expect(text(rows[0]!)).toContain('Never');
    // The networks are the configuration's (R-UI-270): their field and Add address unavailable with where they are set, no Remove,
    // no Save, and no sentence beside them.
    const fixed = 'Set in bastions.declared of the Helm configuration.';
    const inputs = [...partners.querySelectorAll<HTMLInputElement>('quader-bastion-egress input')];
    expect(inputs.map((i) => [i.value, i.readOnly, unavailableReason(i)])).toEqual([['10.252.0.0/16', true, fixed]]);
    const list = partners.querySelector<HTMLElement>('quader-bastion-egress:has(h4)')!;
    expect(unavailableReason(buttonByText(list, 'Add address'))).toBe(fixed);
    expect([...list.querySelectorAll('button')].map((b) => text(b))).not.toContain('Save changes');
    expect(list.querySelector('.row button')).toBeNull();
    expect(partners.querySelector('[data-testid="bastion-egress-list"]')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-BAS-127 R-UI-270 Delete, Rotate token and the declared token\'s Invalidate act on nothing; a tap pins the reason', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [declared()]),
    });
    const partners = card(root, 'partners');
    await answerOf(fixture, () => {
      partners.querySelector<HTMLButtonElement>('[data-testid="bastion-delete"]')!.click();
      partners.querySelector<HTMLButtonElement>('[data-testid="bastion-rotate"]')!.click();
      buttonByText(partners, 'Invalidate Token of the Helm configuration').click();
    });
    expect(overlay().querySelector('quader-confirm-dialog, quader-bastion-token-dialog')).toBeNull();
    expect((get(BastionsApi) as FakeBastionsApi).calls.filter((c) => /^(delete|createToken|invalidateToken)/.test(c))).toEqual([]);
    expect(overlay().querySelector('quader-tooltip')).toBeTruthy();
  });

  it('R-BAS-127 R-UI-270 the offer of a contact\'s address on a declared registration stays, unavailable, and sends nothing', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [{ ...declared(), contacts: [sampleBastionContact({ clientAddress: '198.51.100.21' })] }]),
    });
    const offer = buttonByText(card(root, 'partners').querySelector<HTMLElement>('[data-testid="bastion-egress-unlisted"]')!, 'Add 198.51.100.21');
    expect(unavailableReason(offer)).toBe('Set in bastions.declared of the Helm configuration.');
    await answerOf(fixture, () => offer.click());
    expect((get(BastionsApi) as FakeBastionsApi).calls.some((c) => c.startsWith('setEgress'))).toBe(false);
  });

  it('R-BAS-127 who may only read a declared registration gets its networks as text with their source', async () => {
    const { root } = await renderScreen(BastionList, {
      capabilities: ['endpoints:read'],
      setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [declared()]),
    });
    expect(text(card(root, 'partners').querySelector('[data-testid="bastion-egress-list"]')!)).toBe('10.252.0.0/16 · from the Helm configuration');
  });

  it('R-BAS-127 the declared token is named by the screen whatever the server stored, with its Secret, and never expires', async () => {
    const { root } = await renderScreen(BastionList, {
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          declared(),
          { ...declared(), id: 'b-2', name: 'standby', declared: { since: inDays(-2), secretName: '' } },
        ]),
    });
    const row = card(root, 'partners').querySelectorAll('table')[1]!.querySelector('tbody tr')!;
    const name = row.querySelector('th')!;
    expect(text(name.querySelector('[data-testid="bastion-token-declared"]')!)).toBe('Token of the Helm configuration');
    expect(text(name)).not.toContain('declared in the configuration');
    expect([...name.querySelectorAll('.dot-separated > *')].map((e) => text(e))).toEqual([
      'qdr_bst_3kQ9',
      'Secret quader-bastion-token',
      'Created 5 months ago',
    ]);
    // Without a Secret's name the row names none.
    expect(text(card(root, 'standby').querySelectorAll('table')[1]!.querySelector('tbody tr th')!)).not.toContain('Secret');
    expect(tokenExpiry({ expiresAt: null }, Date.now())).toBe('ok');
  });
});

describe("A Bastion's limits, throughput, switches and state on its card (R-UI-240)", () => {
  /** An administrator of the registrations and of the download limits. */
  const ADMIN = ['endpoints:read', 'endpoints:write', 'limits:read', 'limits:write'];
  const limitsOf = (root: HTMLElement, name: string): HTMLElement => card(root, name).querySelector<HTMLElement>('quader-bastion-limits')!;
  const details = (root: HTMLElement, name: string): HTMLElement => limitsOf(root, name).querySelector<HTMLElement>('quader-disclosure.details')!;
  /** The section **Web interface** of a card, in its plain view (Q-UI-1616). */
  const switchesOf = (root: HTMLElement, name: string): HTMLElement => card(root, name).querySelector<HTMLElement>('quader-bastion-switches')!;
  const presetButtons = (el: HTMLElement): HTMLButtonElement[] => [...el.querySelectorAll<HTMLButtonElement>('.presets button')];
  /** The mode's segmented control (Q-UI-1664): its two states and which is pressed. */
  const modeButtons = (el: HTMLElement): HTMLButtonElement[] => [...el.querySelectorAll<HTMLButtonElement>('[data-testid="bastion-mode"] button')];
  const pressedMode = (el: HTMLElement): string => text(modeButtons(el).find((b) => b.getAttribute('aria-pressed') === 'true')!);
  const fieldNamed = (el: ParentNode, name: string): HTMLInputElement => el.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
  /** What a replica reported a minute ago (R-LIM-045): half of the state line's figures, a block, two callers limited. */
  const report = (replica: string, over: Partial<Bastion['status'][number]> = {}): Bastion['status'][number] =>
    sampleBastionReport(replica, {
      cache: { shared: true, bytes: 7e9, capacityBytes: 10e9, hits: 970, misses: 30, evictions: 4, protectedBytes: 4.5e9 },
      throughput: { limited: false, shareBytesPerSecond: 200e6, bytesPerSecondByClass: { anonymous: 10e6, signedIn: 10.5e6, catalogue: 0 } },
      limited: 2,
      blocked: 1,
      blocks: [{ address: '203.0.113.9/32', until: inDays(0.01), reason: 'refusals' }],
      sharedState: sampleSharedState({ blocked: 1, limited: 3 }),
      ...over,
    });
  const withProfiles = (g: <A>(token: abstract new (...args: never[]) => A) => A): void => {
    (g(LimitsApi) as FakeLimitsApi).profileList = [...sampleProfiles(), ...sampleBastionProfiles()];
  };

  it('R-UI-240 a new registration shows its web interface in plain view, Internet, Enforce and 200 MB/s, the details closed, and no report; passes axe', async () => {
    const { root } = await renderScreen(BastionList, { capabilities: ADMIN });
    const limits = limitsOf(root, 'partners');
    expect(text(limits.querySelector('h3')!)).toBe('Limits');
    expect(presetButtons(limits).map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([
      ['Internet', 'true'],
      ['Partner network', 'false'],
      ['Internal', 'false'],
    ]);
    // The segmented control is named by its row's name.
    const group = limits.querySelector('.presets[role="group"]')!;
    expect(text(document.getElementById(group.getAttribute('aria-labelledby')!)!)).toBe('Preset');
    expect(limits.querySelector('[data-testid="bastion-preset-custom"]')).toBeNull();
    // Both controls are the design system's segmented control (Q-UI-1663); the mode's states are its two segments, named by its row
    // (Q-UI-1664), so it never reads as a fourth preset.
    expect(group.classList).toContain('segmented');
    const modes = limits.querySelector('[data-testid="bastion-mode"]')!;
    expect(modes.classList).toContain('segmented');
    expect(text(document.getElementById(modes.getAttribute('aria-labelledby')!)!)).toBe('Mode');
    expect(modeButtons(limits).map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([
      ['Enforce', 'true'],
      ['Audit', 'false'],
    ]);
    // A default is a value in the field (Q-BAS-455), as wide as five digits; the row's name is its label, its accessible name says
    // whose and the unit, which stands after it unheard.
    const throughput = fieldNamed(limits, 'throughput');
    expect(throughput.value).toBe('200');
    expect(throughput.classList).toContain('field-w-number');
    expect(text(limits.querySelector(`label[for="${throughput.id}"]`)!)).toBe('Maximum throughput');
    expect(throughput.getAttribute('aria-label')).toBe('Maximum throughput of partners in MB/s');
    expect(text(throughput.parentElement!.querySelector('.unit[aria-hidden="true"]')!)).toBe('MB/s');
    // The field, its unit and its save are one line (Q-UI-1662): one form, the save a word short enough for 1,024 px in German.
    expect([...throughput.parentElement!.children].map((c) => c.localName)).toEqual(['input', 'span', 'button']);
    expect(text(throughput.parentElement!.querySelector('button[type="submit"]')!)).toBe('Save');
    expect(details(root, 'partners').querySelector('button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('false');
    expect(text(details(root, 'partners').querySelector('button[aria-expanded]')!)).toContain('Web interface, flood protection, addresses, rules');
    // The main settings first, the web interface's rows before the direct reads', then the limits; never in Details (Q-UI-1616, Q-UI-1620).
    const sections = [...card(root, 'partners').querySelectorAll('quader-bastion-handover, quader-bastion-switches, quader-bastion-limits')];
    expect(sections.map((s) => s.localName)).toEqual(['quader-bastion-switches', 'quader-bastion-handover', 'quader-bastion-limits', 'quader-bastion-switches']);
    expect(switchesOf(root, 'partners').querySelector('[role="switch"][aria-label="Web interface of partners"]')).not.toBeNull();
    // Details holds only the web interface's expert setting, first (R-BAS-131).
    expect(details(root, 'partners').querySelector('[data-testid="bastion-gui-row"], [data-testid="bastion-docs-row"]')).toBeNull();
    expect(details(root, 'partners').querySelector('.body > quader-bastion-switches:first-child [data-testid="bastion-hide-row"]')).not.toBeNull();
    expect(text(limits.querySelector('[data-testid="bastion-no-report"]')!)).toBe('No report in the last 5 minutes');
    expect(limits.querySelector('[data-testid="bastion-edge-warning"]')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 W-39 the main settings are rows with a help sign and no paragraph under them', async () => {
    const { root } = await renderScreen(BastionList, { capabilities: ADMIN });
    const partners = card(root, 'partners');
    const rows = [...partners.querySelectorAll('quader-setting')];
    expect(rows.map((r) => text(r.querySelector('.setting-name')!))).toEqual([
      'Web interface',
      'Documentation',
      'Direct reads from the object store',
      'Preset',
      'Mode',
      'Maximum throughput',
      'Now',
      'Hide repositories',
    ]);
    expect(rows.map((r) => signs(r)[0]?.[0])).toEqual([
      'About Web interface',
      'About Documentation',
      'About Direct reads from the object store',
      'About Preset',
      'About Mode',
      'About Maximum throughput',
      'About Now',
      'About Hide repositories',
    ]);
    const help = Object.fromEntries(rows.map((r) => signs(r)[0]!));
    // What a remote's page lists is the web interface's help now (W-41 D26): the choice to send it out is the repository's.
    expect(help['About Web interface']).toBe(
      "A read-only web interface of this Bastion that shows anyone the packages of the public repositories distributed through it, without signing in; a remote's page lists what your builds fetched through it. Off, its pages answer “not found” within seconds.",
    );
    expect(help['About Hide repositories']).toBe(
      "Visitors see the projects and their packages, not the repositories that hold them. Commands and download addresses still name a repository's key: clients need it.",
    );
    expect(help['About Preset']).toBe(
      "Internet: strict limits, administrators too. Partner network: the installation's own profiles. Internal: no limits, everything counted. A choice first shows what it replaces.",
    );
    expect(help['About Now']).toBe("What the Bastion's running replicas reported in the last 5\u00a0minutes.");
    // Nothing that explains a setting is a paragraph: the web interface's row has no line under it.
    expect(rows[0]!.querySelector('[below]')).toBeNull();
    const body = text(partners);
    for (const moved of ['Strict limits', 'Set this to', 'Takes effect only', 'Limits are counted, not applied', 'Large files go']) {
      expect(body).not.toContain(moved);
    }
    // The details' groups carry their help beside their heading, the exempt field its format as the hint and its meaning as help.
    const d = details(root, 'partners');
    expect(signs(d).map(([name]) => name)).toEqual([
      'About Hide repositories',
      'About Networks without flood protection',
      'About Slots to the main installation',
      'About Anonymous ceiling',
      'About Throughput by class',
      'About Addresses this Bastion connects from',
    ]);
    expect(text(d)).toContain('Addresses or networks, separated by commas');
    expect(text(d)).not.toContain('no flood figure, timeout or block applies');
  });

  it('R-UI-240 W-39 the read rate stands in the row Now only where no maximum is set: the meter under the field says it', async () => {
    const live = [report('quader-bastion-7d9c-x2k4q')];
    const { root } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) => {
        const b = sampleBastion({ status: live });
        (g(BastionsApi) as FakeBastionsApi).bastions = [
          b,
          { ...b, id: 'b-2', name: 'standby', limits: { ...b.limits, throughput: { ...b.limits.throughput, bytesPerSecond: null } } },
        ];
      },
    });
    const parts = (name: string): string[] =>
      [...limitsOf(root, name).querySelectorAll('[data-testid="bastion-now"] .state-line')[0]!.querySelectorAll(':scope > span')].map((s) => text(s));
    expect(parts('partners')).not.toContain('21 MB/s from the main installation');
    expect(text(limitsOf(root, 'partners').querySelector('[data-testid="bastion-throughput-row"]')!)).toContain('21 of 200 MB/s');
    expect(parts('standby')).toContain('21 MB/s from the main installation');
    expect(limitsOf(root, 'standby').querySelector('[role="meter"]')).toBeNull();
  });

  it("R-UI-240 on the volume backend the state line names the fullest replica's cache, and that it is one replica's", async () => {
    const own = (replica: string, bytes: number): Bastion['status'][number] =>
      report(replica, { cache: { shared: false, bytes, capacityBytes: 10e9, hits: 970, misses: 30, evictions: 4, protectedBytes: 2e9 } });
    const { root } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ status: [own('quader-bastion-7d9c-x2k4q', 5e9), own('quader-bastion-7d9c-m8v2j', 7e9)] }),
        ]),
    });
    const state = limitsOf(root, 'partners').querySelector('[data-testid="bastion-now"]')!;
    // One line of parts (W-41 D27): the callers are its last part, no second line.
    expect(state.querySelectorAll('.state-line')).toHaveLength(1);
    expect([...state.querySelector('.state-line')!.querySelectorAll(':scope > span')].map((s) => text(s))).toEqual([
      'Cache 7.0 of 10.0 GB at one replica',
      '97 % hits',
      '2.0 GB protected',
      '3 callers limited · 1 address blocked',
    ]);
  });

  it("R-UI-240 on the bucket backend the state line takes the cache once, adds up the reads of the last five minutes and names what the replicas count together, with the meter and the link to the blocks", async () => {
    const { root } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ status: [report('quader-bastion-7d9c-x2k4q'), report('quader-bastion-7d9c-m8v2j')] }),
          sampleBastion({ id: 'b-2', name: 'standby', status: [report('quader-bastion-7d9c-old', { presence: 'silent', reportedAt: inDays(-10 / 1440) })] }),
        ]),
    });
    const state = limitsOf(root, 'partners').querySelector('[data-testid="bastion-now"]')!;
    expect([...state.querySelector('.state-line')!.querySelectorAll(':scope > span')].map((s) => text(s))).toEqual([
      'Cache 7.0 of 10.0 GB',
      '97 % hits',
      '4.5 GB protected',
      '3 callers limited · 1 address blocked',
    ]);
    // The meter stands under the field it measures (W-39 D13).
    const row = limitsOf(root, 'partners').querySelector('[data-testid="bastion-throughput-row"]')!;
    const meter = row.querySelector('[role="meter"]')!;
    expect(meter.getAttribute('aria-valuenow')).toBe('21');
    expect(text(row)).toContain('41 of 200 MB/s');
    // The bar is the data colour below 70 %, never green.
    expect(row.querySelector('.fill.warn, .fill.bad')).toBeNull();
    const callers = state.querySelector<HTMLAnchorElement>('[data-testid="bastion-state-callers"]')!;
    // What both count through Valkey, once: neither the sum of 2 and 2 nor the 2 of one; why each is blocked is the tab Blocks' (the card names no reason).
    expect(text(callers)).toBe('3 callers limited · 1 address blocked');
    expect(text(state)).not.toContain('Too many requests');
    expect(callers.getAttribute('href')).toBe('/admin/bastions/partners/limits/blocks');
    // A report older than five minutes is no state.
    expect(text(limitsOf(root, 'standby').querySelector('[data-testid="bastion-no-report"]')!)).toBe('No report in the last 5 minutes');
  });

  it("R-UI-240 without Valkey the meter is the busiest replica's: one of two at its share reads 100 %, not half", async () => {
    const alone = (replica: string, rate: number): Bastion['status'][number] =>
      report(replica, {
        throughput: { limited: rate > 0, shareBytesPerSecond: 100e6, bytesPerSecondByClass: { anonymous: rate, signedIn: 0, catalogue: 0 } },
        sharedState: sampleSharedState({ state: 'per_replica' }),
      });
    const { root } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion({ status: [alone('quader-bastion-7d9c-x2k4q', 100e6), alone('quader-bastion-7d9c-m8v2j', 0)] })]),
    });
    const row = limitsOf(root, 'partners').querySelector('[data-testid="bastion-throughput-row"]')!;
    expect(row.querySelector('[role="meter"]')!.getAttribute('aria-valuenow')).toBe('100');
    expect(text(row)).toContain('100 of 100 MB/s at the busiest replica');
  });

  it('R-UI-240 warns where a per-address request figure lies above the edge figure a replica reported, and not below it', async () => {
    const { root } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ contacts: [sampleBastionContact({ edgeLimit: 'rps=150; connections=1000' }), sampleBastionContact({ replica: 'r-2', edgeLimit: 'off' })] }),
          sampleBastion({ id: 'b-2', name: 'standby', contacts: [sampleBastionContact({ edgeLimit: 'rps=1000' })] }),
        ]),
    });
    const warning = limitsOf(root, 'partners').querySelector('[data-testid="bastion-edge-warning"]')!;
    expect(text(warning)).toContain("The ingress refuses more than 150 requests a second per address, below this Bastion's flood figures.");
    expect(warning.classList).toContain('warn');
    // The limits' warnings stand first in the section, before its rows (Q-UI-1624).
    expect(warning.compareDocumentPosition(limitsOf(root, 'partners').querySelector('quader-setting')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(limitsOf(root, 'standby').querySelector('[data-testid="bastion-edge-warning"]')).toBeNull();
  });

  it('R-UI-240 a preset applies after a dialog that names each kind rule, flood figure and mode it replaces and keeps the other rules', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) => {
        withProfiles(g);
        const custom = sampleBastion();
        (g(BastionsApi) as FakeBastionsApi).bastions = [
          { ...custom, limits: { ...custom.limits, mode: 'audit', flood: { ...custom.limits.flood, anonymous: { ...custom.limits.flood.anonymous, requestsPerSecond: 80 } } } },
        ];
      },
    });
    const api = get(BastionsApi) as FakeBastionsApi;
    buttonByText(limitsOf(root, 'partners'), 'Partner network').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-preset-dialog') as HTMLElement;
    expect(text(dialog.querySelector('h2')!)).toBe('Apply the preset Partner network?');
    expect([...dialog.querySelectorAll('[data-testid="preset-kinds"] li')].map((li) => text(li))).toEqual([
      'Every anonymous caller: Bastion: anonymous → Anonymous',
      'Every signed-in user: Bastion: signed-in → Standard',
      'Every technical token: Bastion: signed-in → Technical',
      'Every CI job: Bastion: signed-in → Technical',
      'Every administrator: Bastion: signed-in → Unlimited',
    ]);
    expect([...dialog.querySelectorAll('[data-testid="preset-flood"] li')].map((li) => text(li))).toEqual(['Anonymous callers: requests a second: 80 → 50']);
    expect(text(dialog.querySelector('[data-testid="preset-mode"]')!)).toBe('Mode: Audit → Enforce');
    expect(text(dialog)).toContain('The rules for single callers, groups and addresses stay.');
    expect(api.calls.filter((c) => c.startsWith('configure'))).toEqual([]);
    await answerOf(fixture, () => buttonByText(dialog, 'Apply preset').click());
    expect(api.patches).toEqual([{ limits: { preset: 'partnerNetwork' } }]);
    expect(api.ifMatch).toEqual(['"1"']);
    expect(presetButtons(limitsOf(root, 'partners')).find((b) => b.getAttribute('aria-pressed') === 'true')!.textContent).toContain('Partner network');
  });

  it("R-UI-240 the preset's dialog names the server's table, which it reads when it opens, and holds no copy of its own", async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) => {
        withProfiles(g);
        const api = g(BastionsApi) as FakeBastionsApi;
        api.presetTable = api.presetTable.map((p) => (p.name === 'partnerNetwork' ? { ...p, kinds: { ...p.kinds, administrator: 'standard' } } : p));
      },
    });
    const api = get(BastionsApi) as FakeBastionsApi;
    expect(api.calls).not.toContain('presets');
    buttonByText(limitsOf(root, 'partners'), 'Partner network').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-preset-dialog') as HTMLElement;
    expect(api.calls).toContain('presets');
    expect([...dialog.querySelectorAll('[data-testid="preset-kinds"] li')].map((li) => text(li))).toContain(
      'Every administrator: Bastion: signed-in → Standard',
    );
  });

  it("R-UI-240 the preset's dialog says nothing changes where the preset changes nothing, and Custom is shown, not offered", async () => {
    const { fixture, root } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) => {
        withProfiles(g);
        const b = sampleBastion();
        (g(BastionsApi) as FakeBastionsApi).bastions = [{ ...b, limits: { ...b.limits, preset: 'custom' } }];
      },
    });
    const limits = limitsOf(root, 'partners');
    const custom = limits.querySelector('[data-testid="bastion-preset-custom"]')!;
    expect(text(custom)).toBe('Custom');
    // Custom is shown and not offered (Q-UI-1663): a neutral badge after the group, no segment of it.
    expect(custom.localName).toBe('span');
    expect(custom.classList).toContain('badge');
    expect(custom.closest('.segmented')).toBeNull();
    expect(presetButtons(limits).map((b) => text(b))).toEqual(['Internet', 'Partner network', 'Internal']);
    expect(presetButtons(limits).every((b) => b.getAttribute('aria-pressed') === 'false')).toBe(true);
    // The place's rules are Internet's and the flood figures too: applying Internet changes nothing, and the dialog says so alone.
    buttonByText(limits, 'Internet').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-preset-dialog') as HTMLElement;
    expect(dialog.querySelector('[data-testid="preset-nothing"]')).not.toBeNull();
    expect(dialog.querySelector('[data-testid="preset-kinds"]')).toBeNull();
  });

  it('R-UI-240 R-LIM-044 the mode switches through the dialog for this Bastion; a session whose sign-in is not recent is asked again and nothing changes', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, { capabilities: ADMIN });
    const api = get(BastionsApi) as FakeBastionsApi;
    // The segment in force changes nothing; the other opens the dialog (Q-UI-1664).
    buttonByText(limitsOf(root, 'partners'), 'Enforce').click();
    await settle(fixture);
    expect(overlay()?.querySelector('quader-limit-mode-dialog') ?? null).toBeNull();
    buttonByText(limitsOf(root, 'partners'), 'Audit').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-limit-mode-dialog') as HTMLElement;
    expect(text(dialog)).toContain('partners');
    expect(text(dialog)).toContain('Its flood protection per address, the anonymous ceiling, the slots and the throughput still hold.');
    api.failure = new ApiError(401, { code: 'reauthentication_required' }, 'req-1');
    await answerOf(fixture, () => buttonByText(dialog.querySelector('.dialog-actions')!, 'Switch to Audit').click());
    expect(dialog.querySelector('quader-error-notice')).not.toBeNull();
    expect(api.bastions[0]!.limits.mode).toBe('enforce');
    await answerOf(fixture, () => buttonByText(dialog.querySelector('.dialog-actions')!, 'Switch to Audit').click());
    expect(api.patches).toEqual([{ limits: { mode: 'audit' } }]);
    expect(pressedMode(limitsOf(root, 'partners'))).toBe('Audit');
  });

  it('R-UI-042 R-UI-240 after a recent sign-in the mode\'s dialog opens again at its own Bastion, once, and nothing is sent by itself', async () => {
    browserStorage.clear('session');
    const dialogs = (): Element[] => [...(overlay()?.querySelectorAll('quader-limit-mode-dialog') ?? [])];
    const two = (g: <A>(token: abstract new (...args: never[]) => A) => A): void => {
      const api = g(BastionsApi) as FakeBastionsApi;
      api.bastions = [api.bastions[0]!, { ...api.bastions[0]!, name: 'press' }];
    };
    const first = await renderScreen(BastionList, { capabilities: ADMIN, setup: two });
    buttonByText(limitsOf(first.root, 'press'), 'Audit').click();
    await settle(first.fixture);
    (first.get(BastionsApi) as FakeBastionsApi).failure = new ApiError(401, { code: 'reauthentication_required' }, 'req-1');
    buttonByText(dialogs()[0]!.querySelector('.dialog-actions')!, 'Switch to Audit').click();
    await settle(first.fixture);

    const again = await renderScreen(BastionList, { capabilities: ADMIN, setup: two });
    expect(dialogs()).toHaveLength(1);
    expect(text(dialogs()[0]!.querySelector('.subject')!)).toBe('press');
    expect((again.get(BastionsApi) as FakeBastionsApi).patches).toEqual([]);
    await renderScreen(BastionList, { capabilities: ADMIN, setup: two });
    expect(dialogs()).toHaveLength(0);
  });

  it('R-UI-240 R-LIM-045 Switch to Enforce on a Bastion previews what its own place would have limited, with links filtered by it', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) => {
        const b = (g(BastionsApi) as FakeBastionsApi).bastions[0]!;
        (g(BastionsApi) as FakeBastionsApi).bastions[0] = { ...b, limits: { ...b.limits, mode: 'audit' } };
      },
    });
    buttonByText(limitsOf(root, 'partners'), 'Enforce').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-limit-mode-dialog') as HTMLElement;
    expect((get(LimitsApi) as FakeLimitsApi).calls).toContain('modePreview bastion:partners');
    expect(text(dialog)).toContain('12 callers would have been limited.');
    expect(text(dialog)).toContain('From now on, the download limits of this Bastion refuse and slow requests on every replica within seconds.');
    const link = [...dialog.querySelectorAll('a')].find((a) => text(a) === 'Requests per second')!;
    expect(link.getAttribute('href')).toContain('place=bastion:partners');
  });

  it('R-UI-240 the throughput is saved in MB/s, empty is unlimited, a word is refused before the request, a refusal keeps the server value', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, { capabilities: ADMIN });
    const api = get(BastionsApi) as FakeBastionsApi;
    const limits = limitsOf(root, 'partners');
    const save = (): void => (limits.querySelector('form.throughput-form button[type="submit"]') as HTMLButtonElement).click();
    type(fieldNamed(limits, 'throughput'), 'fast');
    await settle(fixture);
    await answerOf(fixture, save);
    expect(text(limits)).toContain('A whole number of MB/s from 1, or empty for unlimited.');
    const field = fieldNamed(limits, 'throughput');
    expect(field.getAttribute('aria-invalid')).toBe('true');
    expect(text(document.getElementById(field.getAttribute('aria-describedby')!)!)).toBe('A whole number of MB/s from 1, or empty for unlimited.');
    expect(api.patches).toEqual([]);
    type(fieldNamed(limits, 'throughput'), '');
    await settle(fixture);
    await answerOf(fixture, save);
    expect(api.patches).toEqual([{ limits: { throughput: { bytesPerSecond: null } } }]);
    expect(fieldNamed(limits, 'throughput').value).toBe('');
    api.failure = new ApiError(422, { code: 'validation_failed', detail: 'a figure of throughput is 0' }, 'req-9');
    type(fieldNamed(limits, 'throughput'), '75');
    await settle(fixture);
    await answerOf(fixture, save);
    expect(limits.querySelector('quader-error-notice')).not.toBeNull();
    expect(fieldNamed(limits, 'throughput').value).toBe('');
  });

  it('R-UI-240 the details save the flood figures, the slots, the ceiling and the throughput by class in one merge patch', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, { capabilities: ADMIN });
    const api = get(BastionsApi) as FakeBastionsApi;
    const d = details(root, 'partners');
    type(fieldNamed(d, 'flood.anonymous.requestsPerSecond'), '0');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(d.querySelector('quader-bastion-limit-details')!, 'Save changes').click());
    expect(text(d)).toContain('A whole number from 1.');
    expect(api.patches).toEqual([]);
    type(fieldNamed(d, 'flood.anonymous.requestsPerSecond'), '80');
    type(fieldNamed(d, 'anonymousCeiling.requestsPerHour'), '');
    type(fieldNamed(d, 'throughput.bytesPerHour.anonymous'), '50');
    type(fieldNamed(d, 'slots.anonymousShare'), '30');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(d.querySelector('quader-bastion-limit-details')!, 'Save changes').click());
    const sent = api.patches[0]!.limits!;
    expect(sent.flood!.anonymous).toEqual({ requestsPerSecond: 80, burst: 2500, missesPerMinute: 2500 });
    expect(sent.anonymousCeiling).toEqual({ requestsPerSecond: 100, burst: 2000, requestsPerHour: null });
    expect(sent.throughput).toEqual({ anonymousShare: 0.25, bytesPerHour: { anonymous: 50e9, signedIn: null, catalogue: null } });
    expect(sent.slots).toEqual({ maxConcurrent: 64, anonymousShare: 0.3, queueTimeoutMillis: 5000 });
    expect(sent.flood!.exemptNetworks).toEqual([]);
    expect(api.bastions[0]!.limits.preset).toBe('custom');
  });

  it('R-UI-240 R-BAS-093 endpoints:write alone sees the limits as text and changes the switches and the addresses', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, { capabilities: ['endpoints:read', 'endpoints:write'] });
    const api = get(BastionsApi) as FakeBastionsApi;
    const limits = limitsOf(root, 'partners');
    expect(presetButtons(limits)).toEqual([]);
    expect(text(limits.querySelector('[data-testid="bastion-preset-text"]')!)).toBe('Internet');
    expect(text(limits.querySelector('[data-testid="bastion-mode-text"]')!)).toBe('Enforce');
    expect(modeButtons(limits)).toEqual([]);
    expect(text(limits.querySelector('[data-testid="bastion-throughput-text"]')!)).toBe('200 MB/s');
    // The reader's row names no field: the name is no label for a control that is not there.
    expect(limits.querySelector('[data-testid="bastion-throughput-row"] label')).toBeNull();
    expect(limits.querySelector('quader-bastion-limit-details input')).toBeNull();
    expect(text(limits.querySelector('[data-testid="bastion-details-read"]')!)).toContain('Requests a second 50 · Burst 2,500 · Misses a minute 2,500');
    expect(limits.querySelector('a[href$="/limits"]')).toBeNull();
    expect(limits.querySelector('quader-bastion-egress[part="list"] input')).not.toBeNull();
    const web = switchesOf(root, 'partners');
    const gui = web.querySelector<HTMLElement>('[role="switch"][aria-label="Web interface of partners"]')!;
    expect(gui.getAttribute('aria-checked')).toBe('false');
    // What a public remote shows through it is the row's help now (W-41 D26): the switch has no line under it to be described by.
    expect(described(gui)).toBe('');
    await answerOf(fixture, () => gui.click());
    expect(api.patches).toEqual([{ switches: { gui: true } }]);
    expect(web.querySelector('[role="switch"][aria-label="Web interface of partners"]')!.getAttribute('aria-checked')).toBe('true');
  });

  it('R-UI-240 R-BAS-093 limits:write alone changes the limits and sees the switches and the addresses as text', async () => {
    const { root } = await renderScreen(BastionList, { capabilities: ['endpoints:read', 'limits:read', 'limits:write'] });
    const limits = limitsOf(root, 'partners');
    expect(presetButtons(limits)).toHaveLength(3);
    expect(modeButtons(limits)).toHaveLength(2);
    expect(fieldNamed(limits, 'throughput')).not.toBeNull();
    expect(limits.querySelector('quader-bastion-limit-details input')).not.toBeNull();
    const web = switchesOf(root, 'partners');
    expect(web.querySelector('[role="switch"]')).toBeNull();
    expect(text(web.querySelector('.setting-name')!)).toBe('Web interface');
    expect(text(web.querySelector('[data-testid="bastion-gui-state"]')!)).toBe('Off');
    expect(text(web.querySelector('[data-testid="bastion-docs-state"]')!)).toBe('Off');
    expect(signs(web).map(([name]) => name)).toEqual(['About Web interface', 'About Documentation']);
    expect(limits.querySelector('quader-bastion-egress[part="list"] input')).toBeNull();
    expect(limits.querySelector<HTMLAnchorElement>('a[href="/admin/bastions/partners/limits"]')!.textContent).toContain('Rules of this Bastion');
  });

  it('R-BAS-102 documentation on while the web interface is off is the two words alone; a catalogue a restart loses is no line of the card and opens nothing', async () => {
    const lost = sampleBastion({ id: 'b-2', name: 'standby', switches: { handover: false, gui: true, docs: false, hideRepositories: false }, contacts: [sampleBastionContact({ catalogueKept: false })] });
    const { root } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion({ switches: { handover: false, gui: false, docs: true, hideRepositories: false } }), lost]),
    });
    // The rows say Off and On; a line that says so again is gone (Q-UI-1624).
    expect(switchesOf(root, 'partners').querySelectorAll('p.warn')).toHaveLength(0);
    // R-UI-267 Q-UI-1661: whether a replica's copy of the catalogue survives a restart is a fact of its deployment, the manual's; the
    // card shows no line for it, and the two switches of the web interface stand together.
    const standby = switchesOf(root, 'standby');
    expect(standby.querySelectorAll('p.warn')).toHaveLength(0);
    expect(text(card(root, 'standby'))).not.toContain('restart');
    const rows = [...standby.children].filter((c) => c.localName === 'quader-setting').map((c) => c.getAttribute('data-testid'));
    expect(rows).toEqual(['bastion-gui-row', 'bastion-docs-row']);
    expect(standby.querySelector('[data-testid="bastion-gui-row"]')!.nextElementSibling!.getAttribute('data-testid')).toBe('bastion-docs-row');
    // It is no warning either, so the head of a folded card does not name it (Q-UI-1665).
    expect(headWarnings(lost, Date.now(), null, 'en')).toEqual([]);
  });

  it("R-BAS-104 the card says what the main installation last built for the web interface, and why it builds nothing with what to do", async () => {
    const gui = { handover: false, gui: true, docs: false, hideRepositories: false };
    const at = inDays(-0.002);
    const { root } = await renderScreen(BastionList, {
      capabilities: ADMIN,
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ switches: gui, catalogue: { outcome: 'stopped', reason: 'anonymous_requests_refused', checkedAt: at, builtAt: null, failing: null } }),
          sampleBastion({ id: 'b-2', name: 'standby', switches: gui, catalogue: { outcome: 'stopped', reason: 'bastion_base_url_unknown', checkedAt: at, builtAt: null, failing: null } }),
          sampleBastion({ id: 'b-3', name: 'edge', switches: gui, catalogue: { outcome: 'built', reason: null, checkedAt: at, builtAt: at, failing: null } }),
          sampleBastion({ id: 'b-4', name: 'fresh', switches: gui, catalogue: null }),
          sampleBastion({ id: 'b-5', name: 'off', catalogue: { outcome: 'built', reason: null, checkedAt: at, builtAt: at, failing: null } }),
          // The base URL unknown: before a contact the row waits; a contact without a base URL, and one with an unlisted one, warn.
          sampleBastion({ id: 'b-6', name: 'unseen', switches: gui, contacts: [], catalogue: { outcome: 'stopped', reason: 'bastion_base_url_unknown', checkedAt: at, builtAt: null, failing: null } }),
          sampleBastion({
            id: 'b-7',
            name: 'silent-url',
            switches: gui,
            contacts: [sampleBastionContact({ baseUrl: '' })],
            catalogue: { outcome: 'stopped', reason: 'bastion_base_url_unknown', checkedAt: at, builtAt: null, failing: null },
          }),
        ]),
    });
    const stopped = (name: string): Element | null => switchesOf(root, name).querySelector('[data-testid="bastion-catalogue-stopped"]');
    const line = (name: string): Element | null => switchesOf(root, name).querySelector('[data-testid="bastion-catalogue-line"]');
    const words = (el: Element): string => {
      const copy = el.cloneNode(true) as Element;
      copy.querySelectorAll('.material-icons').forEach((i) => i.remove());
      return text(copy);
    };
    // The reasons stand one line each under the row, the key named as its path in the Helm configuration, in place of the last build.
    expect(words(stopped('partners')!)).toBe(
      'The web interface shows nothing: the Helm configuration admits no request without a credential (endpoints.default.auth.anonymous).',
    );
    // Under the pair of rows of the web interface, so the two switches stand together (Q-UI-1662).
    expect(stopped('partners')!.previousElementSibling!.getAttribute('data-testid')).toBe('bastion-docs-row');
    // The newest contact's base URL is the one the installation does not list.
    expect(words(stopped('standby')!)).toBe(
      'Not built: https://packages.example.com is not in config.server.additional_base_urls of the Helm configuration.',
    );
    expect(words(stopped('silent-url')!)).toBe('Not built: the Bastion reported no base URL.');
    expect(stopped('unseen')).toBeNull();
    expect(text(line('unseen')!)).toBe('Built once the Bastion has made contact');
    expect(line('partners')).toBeNull();
    expect(limitsOf(root, 'partners').querySelector('[data-testid="bastion-catalogue-stopped"]')).toBeNull();
    // A built catalogue and one not built yet say so after the switch's word; no warning.
    expect(stopped('edge')).toBeNull();
    expect(text(line('edge')!)).toMatch(/^Built \S.*ago$/);
    expect(text(line('fresh')!)).toBe('Not built yet');
    // The web interface off: nothing of a catalogue, also while the builder still holds one until its run.
    expect(stopped('off')).toBeNull();
    expect(line('off')).toBeNull();
  });
});

describe('Several Bastions, each a card that folds (R-UI-240)', () => {
  const fold = (root: HTMLElement, name: string): HTMLButtonElement => card(root, name).querySelector<HTMLButtonElement>('.head h2 button.fold')!;
  const reload = async (fixture: { componentInstance: unknown }): Promise<void> =>
    (fixture.componentInstance as { load(): Promise<void> }).load();

  const mark = (root: HTMLElement, name: string): HTMLElement | null => card(root, name).querySelector<HTMLElement>('.head [data-testid="bastion-head-warning"]');

  it('R-UI-240 every card starts folded, one Bastion or several, warning or not, and a folded card is its head alone', async () => {
    browserStorage.clear('local');
    const one = await renderScreen(BastionList, { setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion()]) });
    expect(fold(one.root, 'partners').getAttribute('aria-expanded')).toBe('false');
    const { root } = await renderScreen(BastionList);
    // partners is healthy, standby's disable is not confirmed: both are folded (the owner, 2026-11-28: "default zugeklappt").
    expect(fold(root, 'partners').getAttribute('aria-expanded')).toBe('false');
    expect(fold(root, 'standby').getAttribute('aria-expanded')).toBe('false');
    const body = card(root, 'partners').querySelector(`#${fold(root, 'partners').getAttribute('aria-controls')}`)!;
    expect(body.classList).not.toContain('open');
    // The head stays whole while folded: the name, the host, the state and the acts; a healthy card's head says nothing more.
    expect(text(card(root, 'partners').querySelector('.head')!)).toMatch(/^chevron_rightpartnerspackages\.example\.comcheck_circleConnected.*Disable… partners.*Delete partners$/);
    expect(mark(root, 'partners')).toBeNull();
    // standby's one warning is its state, which the badge says: no second mark.
    expect(text(card(root, 'standby').querySelector('[data-testid="bastion-state"]')!)).toBe('warningDisable not confirmed');
    expect(mark(root, 'standby')).toBeNull();
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 the viewer\'s choice is kept per Bastion in the browser and wins; a live read and a change into a warning keep it', async () => {
    browserStorage.clear('local');
    const first = await renderScreen(BastionList);
    fold(first.root, 'partners').click();
    await settle(first.fixture);
    expect(fold(first.root, 'partners').getAttribute('aria-expanded')).toBe('true');
    expect(fold(first.root, 'standby').getAttribute('aria-expanded')).toBe('false');
    const kept = browserStorage.entries('local').filter(([k]) => k.startsWith('quader.admin.bastions.open.'));
    expect(kept).toHaveLength(1);
    expect(JSON.parse(kept[0]![1])).toEqual({ partners: true });
    // A live read changes nothing the viewer chose.
    await reload(first.fixture);
    await settle(first.fixture);
    expect(fold(first.root, 'partners').getAttribute('aria-expanded')).toBe('true');
    // The next visit opens partners as the viewer left it.
    const { fixture, root, get } = await renderScreen(BastionList);
    expect(fold(root, 'partners').getAttribute('aria-expanded')).toBe('true');
    // It stands open without a motion, and slides from the viewer's act on (Q-UI-8322).
    const still = () => ['.fold .chevron', ':scope > .collapse-region'].map((s) => fold(root, 'partners').closest('.card')!.querySelector(s)!.classList.contains('still'));
    expect(still()).toEqual([true, true]);
    fold(root, 'partners').click();
    await settle(fixture);
    expect(still()).toEqual([false, false]);
    expect(JSON.parse(browserStorage.entries('local').find(([k]) => k.startsWith('quader.admin.bastions.open.'))![1])).toEqual({ partners: false });
    // partners turns into a warning (a replica on another version): the card stays folded, and its head names the warning.
    const api = get(BastionsApi) as FakeBastionsApi;
    api.bastions[0] = { ...api.bastions[0]!, contacts: [sampleBastionContact(), sampleBastionContact({ replica: 'quader-bastion-7d9c-m8v2j', release: '0.14.2' })] };
    await reload(fixture);
    await settle(fixture);
    expect(fold(root, 'partners').getAttribute('aria-expanded')).toBe('false');
    expect(text(mark(root, 'partners')!)).toBe('warningDifferent versions');
    browserStorage.clear('local');
  });

  it('R-UI-240 a folded card names a warning inside that the badge does not say in its head: the first one, +n for more, each in the tooltip', async () => {
    browserStorage.clear('local');
    const soon = sampleBastionToken({ id: 't-soon', description: 'partners 2026', expiresAt: inDays(20) });
    const { fixture, root } = await renderScreen(BastionList, {
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          // The only warning is inside: a token about to expire. The badge says Connected.
          sampleBastion({ tokens: [soon] }),
          // Two inside: a contact from an address not listed, and a token about to expire.
          sampleBastion({ id: 'b-3', name: 'edge', tokens: [soon], egress: ['203.0.113.0/24'] }),
        ]),
    });
    expect(text(card(root, 'partners').querySelector('[data-testid="bastion-state"]')!)).toBe('check_circleConnected');
    const one = mark(root, 'partners')!;
    expect(text(one)).toBe('warningToken expires soon');
    // One warning: its words are the whole of it, so it has no tooltip and is not a stop of the keyboard.
    expect(one.getAttribute('tabindex')).toBeNull();
    expect(described(one)).toBe('');
    const two = mark(root, 'edge')!;
    expect(text(two)).toBe('warningAddress not listed+1');
    expect(two.getAttribute('tabindex')).toBe('0');
    expect(described(two)).toBe('Address not listed · Token expires soon');
    // Open, the card shows the lines themselves; the head's mark goes, and the section Tokens opens by itself as before.
    fold(root, 'partners').click();
    await settle(fixture);
    expect(mark(root, 'partners')).toBeNull();
    expect(card(root, 'partners').querySelector('[data-testid="bastion-tokens"] button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('true');
    expect(await seriousViolations(root)).toEqual([]);
    browserStorage.clear('local');
  });

  it('R-UI-240 the head names each warning of the card beyond its state, in the order of the card, and none of a healthy one', () => {
    const now = Date.now();
    const kinds = (b: Bastion, connections: readonly DownloadLinkConnection[] | null = null): string[] => headWarnings(b, now, connections, 'en').map((w) => w.kind);
    expect(kinds(sampleBastion())).toEqual([]);
    // The state is the badge's: Contact lost and Disable not confirmed are not repeated, and a replica that reports beside a contact an
    // hour old is heard, as the badge Connected says (R-BAS-133): no line beside it says otherwise.
    const silent = [sampleBastionContact({ contactAt: inDays(-1 / 24) })];
    expect(kinds(sampleBastion({ state: 'contactLost', contacts: silent }))).toEqual([]);
    expect(kinds(sampleBastion({ state: 'connected', contacts: silent, status: [sharedReport(silent[0]!.replica, 'shared', 1)] }))).toEqual([]);
    expect(kinds(sampleBastion({ state: 'disableUnconfirmed', disabled: { mode: 'soft', at: inDays(-1) }, contacts: [], tokens: [] }))).toEqual([]);
    expect(kinds(sampleBastion({ switches: { handover: false, gui: true, docs: false, hideRepositories: false }, catalogue: { outcome: 'stopped', reason: 'anonymous_requests_refused', checkedAt: inDays(0), builtAt: null, failing: null } }))).toEqual(['catalogue']);
    expect(kinds(sampleBastion({ switches: handoverSwitches(true) }), [linkConnection({ name: 'archive', handoverUsable: false, handoverReasons: [{ code: 'not_https', detail: null }] })])).toEqual(['handover']);
    // A connection whose last handover at a replica failed warns too; one read or not tried yet does not.
    const handover = (failure: boolean): Bastion =>
      sampleBastion({
        switches: handoverSwitches(true),
        status: [
          {
            ...sharedReport('quader-bastion-7d9c-x2k4q', 'shared'),
            handovers: [{ connection: 'default', lastRead: failure ? null : inDays(0), failure: failure ? { outcome: 'fallback', at: inDays(0), status: 403, reason: 'the store answered 403' } : null }],
          },
        ],
      });
    expect(kinds(handover(true), [linkConnection()])).toEqual(['handover']);
    expect(kinds(handover(false), [linkConnection()])).toEqual([]);
    expect(kinds(sampleBastion({ switches: handoverSwitches(true) }), [linkConnection()])).toEqual([]);
    expect(kinds(sampleBastion({ contacts: [sampleBastionContact({ edgeLimit: 'rps=10' })] }))).toEqual(['edge']);
    expect(kinds(sampleBastion({ egress: [] }))).toEqual(['egress-unlisted']);
    expect(kinds(sampleBastion({ egress: [], contacts: [sampleBastionContact({ clientAddress: null })] }))).toEqual(['egress-empty']);
    expect(kinds(sampleBastion({ contacts: [sampleBastionContact(), sampleBastionContact({ replica: 'quader-bastion-7d9c-m8v2j', release: '0.14.2' })] }))).toEqual(['versions']);
    expect(
      kinds(sampleBastion({ contacts: [sampleBastionContact(), sampleBastionContact({ replica: 'quader-bastion-us-1', baseUrl: 'https://pkgs-us.example.com', contactAt: inDays(-1 / 24) })] })),
    ).toEqual(['deployment']);
    // A silent replica beside a current one, also after 6 days, and one with an older configuration (R-UI-240).
    const names = (b: Bastion): string[] => headWarnings(b, now, null, 'en').map((w) => w.text);
    const quiet = (days: number): Bastion => sampleBastion({ contacts: [sampleBastionContact(), sampleBastionContact({ replica: 'b', contactAt: inDays(-days - 0.0001) })] });
    expect(kinds(quiet(6))).toEqual(['silent']);
    expect(names(quiet(6))).toEqual(['1 of 2\u00a0replicas not heard for 6 days']);
    expect(names(quiet(12 / 1440))).toEqual(['1 of 2\u00a0replicas not heard for 12 minutes']);
    const behind = (n: number): string[] =>
      names(sampleBastion({ status: sampleBastion().contacts.map((c, i) => sampleBastionReport(c.replica, { behind: i < n })) }));
    expect([behind(1), behind(2), behind(0)]).toEqual([['1 of 2\u00a0replicas has an older configuration'], ['2 of 2\u00a0replicas have an older configuration'], []]);
    expect(names(sampleBastion({ contacts: [sampleBastionContact()], status: [sampleBastionReport('quader-bastion-7d9c-x2k4q', { behind: true })] }))).toEqual([
      'The replica has an older configuration',
    ]);
    // The Bastion's Valkey (Q-UI-1667): unreachable or the main installation's warns; shared or per replica does not.
    const valkey = (state: Bastion['status'][number]['sharedState']['state']): Bastion =>
      sampleBastion({ status: [sharedReport('quader-bastion-7d9c-x2k4q', state), sharedReport('quader-bastion-7d9c-m8v2j', 'shared')] });
    expect(kinds(valkey('unavailable'))).toEqual(['valkey-unavailable']);
    expect(kinds(valkey('refused'))).toEqual(['valkey-refused']);
    expect(kinds(valkey('shared'))).toEqual([]);
    expect(kinds(valkey('per_replica'))).toEqual([]);
    expect(kinds(sampleBastion({ tokens: [sampleBastionToken({ expiresAt: inDays(-1) })] }))).toEqual(['token-expired']);
    expect(kinds(sampleBastion({ egress: ['203.0.113.0/24'], tokens: [sampleBastionToken({ expiresAt: inDays(3) })] }))).toEqual(['egress-unlisted', 'token-soon']);
  });

  it('R-UI-240 a Bastion just created opens: its next step, the token, is in it', async () => {
    browserStorage.clear('local');
    const { fixture, root } = await renderScreen(BastionList);
    buttonByText(root, 'New Bastion').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-bastion-create-dialog') as HTMLElement;
    typeInto(dialog, 'Name', 'newcomer');
    await answerOf(fixture, () => buttonByText(dialog, 'Create Bastion').click());
    expect(fold(root, 'newcomer').getAttribute('aria-expanded')).toBe('true');
    expect(fold(root, 'partners').getAttribute('aria-expanded')).toBe('false');
    browserStorage.clear('local');
  });

  it('R-BAS-131 Hide repositories is the first row of Details, under the web interface, and sends its merge patch', async () => {
    const { fixture, root, get } = await renderScreen(BastionList, { setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion()]) });
    const details = card(root, 'partners').querySelector<HTMLElement>('quader-bastion-limits quader-disclosure.details')!;
    const group = details.querySelector<HTMLElement>('.body > quader-bastion-switches:first-child')!;
    expect(text(group.querySelector('h4')!)).toBe('Web interface');
    const hide = group.querySelector<HTMLElement>('[role="switch"]')!;
    expect(hide.getAttribute('aria-label')).toBe('Hide repositories in the web interface of partners');
    expect(hide.getAttribute('aria-checked')).toBe('false');
    await answerOf(fixture, () => hide.click());
    const api = get(BastionsApi) as FakeBastionsApi;
    expect(api.patches).toEqual([{ switches: { hideRepositories: true } }]);
    expect(api.bastions[0]!.switches.hideRepositories).toBe(true);
    // A reader sees the word.
    const reader = await renderScreen(BastionList, {
      capabilities: ['endpoints:read'],
      setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion()]),
    });
    expect(text(card(reader.root, 'partners').querySelector('[data-testid="bastion-hide-state"]')!)).toBe('Off');
  });
});

describe("A Bastion's replicas and tokens, one line each (R-UI-240)", () => {
  const now = Date.parse('2026-11-27T10:00:00Z');
  const minutesAgo = (m: number): string => new Date(now - m * 60_000).toISOString();
  const daysOn = (d: number): string => new Date(now + d * 86_400_000).toISOString();
  const contact = (replica: string, m: number, over: Partial<Bastion['contacts'][number]> = {}) =>
    sampleBastionContact({ replica, contactAt: minutesAgo(m), presence: m > 5 ? 'silent' : 'running', ...over });
  const section = (root: HTMLElement, name: string, which: 'replicas' | 'tokens'): HTMLElement =>
    card(root, name).querySelector<HTMLElement>(`[data-testid="bastion-${which}"]`)!;
  const toggleOf = (el: HTMLElement): HTMLButtonElement => el.querySelector<HTMLButtonElement>('button[aria-expanded]')!;

  it('R-UI-240 W-41 the replicas: none, current with the newest version, silent while enabled and disabled, two versions, a pair of deployments', () => {
    const enabled = { disabled: null, egress: [], status: [] };
    expect(contactHealth({ ...enabled, contacts: [] }, now)).toEqual({ kind: 'none' });
    expect(contactHealth({ ...enabled, contacts: [contact('a', 1, { release: '0.42.0' }), contact('b', 2, { release: '0.42.0' })] }, now)).toEqual({
      kind: 'current',
      count: 2,
      last: minutesAgo(1),
      release: '0.42.0',
      releases: ['0.42.0'],
      deployments: 1,
      sharing: 1,
      silentDeployments: [],
      total: 2,
      silentReplicas: null,
      behind: 0,
    });
    // A replica of an earlier rollout beside current ones is no warning: only the current ones are compared; a deployment last heard
    // more than a day ago is no deployment of the warning either.
    const rollout = contactHealth({ ...enabled, contacts: [contact('new', 1, { release: '0.42.0' }), contact('old', 26 * 60, { release: '0.41.3', baseUrl: 'https://old.example.com' })] }, now);
    expect(rollout).toMatchObject({ kind: 'current', count: 1, releases: ['0.42.0'], deployments: 1, silentDeployments: [] });
    expect(contactHealth({ ...enabled, contacts: [contact('a', 20), contact('b', 30)] }, now)).toEqual({ kind: 'silent', since: minutesAgo(20), warn: true });
    expect(contactHealth({ ...enabled, disabled: { mode: 'soft', at: minutesAgo(1) }, contacts: [contact('a', 20)] }, now)).toEqual({ kind: 'silent', since: minutesAgo(20), warn: false });
    // A replica is heard at its last contact or its last status report, whichever is later, the rule of the badge (R-BAS-133): one that
    // reported a minute ago is current, and a deployment whose replica reports is not silent; a report older than its contact changes
    // nothing.
    const reporting = { ...enabled, status: [sharedReport('a', 'shared', 2, minutesAgo(1)), sharedReport('us', 'shared', 2, minutesAgo(2))] };
    expect(contactHealth({ ...reporting, contacts: [contact('a', 20, { presence: 'running' })] }, now)).toMatchObject({ kind: 'current', count: 1, last: minutesAgo(1) });
    expect(
      contactHealth({ ...reporting, contacts: [contact('a', 1), contact('us', 12, { presence: 'running', baseUrl: 'https://pkgs-us.example.com' })] }, now),
    ).toMatchObject({ count: 2, silentDeployments: [] });
    expect(contactHealth({ ...enabled, status: [sharedReport('a', 'shared', 2, minutesAgo(30))], contacts: [contact('a', 20)] }, now)).toEqual({
      kind: 'silent',
      since: minutesAgo(20),
      warn: true,
    });
    expect(contactHealth({ ...enabled, contacts: [contact('a', 1, { release: '0.42.0' }), contact('b', 2, { release: '0.41.3' })] }, now)).toMatchObject({
      releases: ['0.42.0', '0.41.3'],
    });
    // The newest version first, whichever replica was heard last: a live card names the same versions in the same order.
    expect(
      contactHealth({ ...enabled, contacts: [contact('b', 1, { release: '0.9.3' }), contact('a', 2, { release: '0.42.0' }), contact('c', 3, { release: '0.9.3' })] }, now),
    ).toMatchObject({ releases: ['0.42.0', '0.9.3'] });
    // A pair of deployments under one registration is legitimate (Q-UI-1643): two base URLs are no warning, a replica that reported no
    // base URL is no other deployment, and a deployment silent for 12 minutes beside a current one warns with its host.
    expect(
      contactHealth({ ...enabled, contacts: [contact('a', 1), contact('b', 2, { baseUrl: 'https://other.example.com' }), contact('c', 3, { baseUrl: '' })] }, now),
    ).toMatchObject({ deployments: 2, silentDeployments: [], releases: ['0.15.0'] });
    expect(contactHealth({ ...enabled, contacts: [contact('a', 1), contact('c', 3, { baseUrl: '' })] }, now)).toMatchObject({ deployments: 1 });
    expect(
      contactHealth({ ...enabled, contacts: [contact('a', 1), contact('us', 12, { baseUrl: 'https://pkgs-us.example.com:443/' })] }, now),
    ).toMatchObject({ deployments: 1, silentDeployments: [{ host: 'pkgs-us.example.com', since: minutesAgo(12) }] });
    // The deployments that divide the registration's figures are those heard within three minutes, as the main installation counts
    // them (Q-UI-1668): one heard four minutes ago is still an address of the line, no longer a divisor.
    expect(
      contactHealth({ ...enabled, contacts: [contact('a', 1), contact('us', 2, { baseUrl: 'https://pkgs-us.example.com' })] }, now),
    ).toMatchObject({ deployments: 2, sharing: 2 });
    expect(
      contactHealth({ ...enabled, contacts: [contact('a', 1), contact('us', 4, { baseUrl: 'https://pkgs-us.example.com' })] }, now),
    ).toMatchObject({ deployments: 2, sharing: 1 });
  });

  it('R-UI-240 a contact from outside the listed networks is in no number, state or warning of the replicas; it stands behind a line of its own', async () => {
    const recent = (m: number): string => inDays(-m / 1440);
    const outside = (replica: string, m: number) =>
      sampleBastionContact({ replica, presence: 'unlisted', contactAt: recent(m), clientAddress: '203.0.113.9', release: '0.14.0', baseUrl: 'https://elsewhere.example.com' });
    const reported = { ...sharedReport('outside-0', 'shared', 9), presence: 'unlisted' as const, blocks: [{ address: '192.0.2.1', until: inDays(1), reason: 'refusals' }] };
    const two = sampleBastion().contacts;
    const b = sampleBastion({ egress: ['198.51.100.16/28'], contacts: [...two, outside('outside-0', 1), outside('outside-1', 30)], status: [reported] });
    const at = Date.now();
    expect(contactHealth(b, at)).toMatchObject({ kind: 'current', count: 2, total: 2, releases: ['0.15.0'], deployments: 1, sharing: 1, silentDeployments: [], silentReplicas: null });
    expect(headHosts(b, at)).toEqual(['packages.example.com']);
    expect(deployments(b).map((d) => d.host)).toEqual(['packages.example.com']);
    expect(reportedBlocks(b, at)).toEqual([]);
    // Its address is warned of and offered while it is heard; the token it uses names it.
    expect(unlistedContacts(b)).toEqual(['203.0.113.9']);
    expect(unlistedContacts({ ...b, contacts: [outside('outside-1', 30)], status: [] })).toEqual([]);
    expect(tokenReplicas(b, two[0]!.tokenId!, at)).toMatchObject({ using: two.filter((c) => c.tokenId === two[0]!.tokenId), unlisted: [{ replica: 'outside-0' }] });
    // No other contact: the contact is lost, and the line says why.
    expect(contactHealth({ ...b, contacts: [outside('outside-0', 1)] }, at)).toEqual({ kind: 'outside', warn: true });

    const { root, fixture } = await renderScreen(BastionList, {
      setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = [b, sampleBastion({ name: 'moved', state: 'contactLost', egress: b.egress, contacts: [outside('outside-0', 1)] })]),
    });
    const replicas = section(root, 'partners', 'replicas');
    expect(text(replicas.querySelector('quader-count .figure')!)).toBe('2');
    expect([...replicas.querySelectorAll('[data-testid="bastion-replica"]')]).toHaveLength(2);
    const line = replicas.querySelector<HTMLElement>('[data-testid="bastion-unlisted"]')!;
    expect(text(line.querySelector('button[aria-expanded]')!)).toBe('chevron_right2 unlisted contacts');
    expect(text(line)).toContain('Not counted');
    line.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    expect([...line.querySelectorAll('tbody tr')].map((r) => text(r.querySelector('th')!))).toEqual(['outside-0203.0.113.9Version 0.14.0', 'outside-1203.0.113.9Version 0.14.0']);
    expect(await seriousViolations(root)).toEqual([]);
    expect(text(section(root, 'moved', 'replicas').querySelector('.note')!)).toBe('warningNo replica has made contact from a listed address.');
  });

  it('R-UI-240 the badge counts the replicas that run now, not the pods earlier rollouts replaced', async () => {
    const earlier = Array.from({ length: 254 }, (_, i) =>
      sampleBastionContact({ replica: `old-${i}`, presence: 'earlier', contactAt: inDays(-(i + 1) / 50), release: '0.14.0' }),
    );
    const { root } = await renderScreen(BastionList, {
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [sampleBastion({ contacts: [...sampleBastion().contacts, ...earlier] })]),
    });
    const badge = section(root, 'partners', 'replicas').querySelector('quader-count .figure')!;
    expect(text(badge)).toBe('2');
    expect(described(badge.closest('button')!)).toBe('2\u00a0replicas run now');
    // Nothing of the line comes from them either: their version is no different version of the Bastion.
    expect(text(section(root, 'partners', 'replicas').querySelector('.note')!)).toBe('Last contact 1 minute ago · version 0.15.0');
  });

  it('R-UI-240 no warning, offer or deployment of the card comes from an earlier replica', () => {
    const gone = sampleBastionContact({
      replica: 'old', presence: 'earlier', contactAt: inDays(-1 / 24), clientAddress: '192.0.2.9', edgeLimit: 'rps=10', release: '0.14.0',
      baseUrl: 'https://old.example.com',
    });
    const b = sampleBastion({ contacts: [...sampleBastion().contacts, gone], status: [{ ...sharedReport('old', 'refused'), presence: 'earlier' }] });
    expect(headWarnings(b, Date.now(), null, 'en')).toEqual([]);
    expect(unlistedContacts(b)).toEqual([]);
    expect(deployments(b).map((d) => d.host)).toEqual(['packages.example.com']);
    // Its host stays in the head for the day a deployment that was taken down is named (Q-UI-1641).
    expect(headHosts(b, Date.now())).toEqual(['old.example.com', 'packages.example.com']);
  });

  it('R-UI-240 where every replica said goodbye the card says when the last was heard, and warns once the contact counts as lost', () => {
    const left = (m: number) => [contact('a', m, { presence: 'earlier' })];
    const b = { disabled: null, egress: [], status: [] };
    expect(contactHealth({ ...b, contacts: left(1) }, now)).toEqual({ kind: 'silent', since: minutesAgo(1), warn: false });
    expect(contactHealth({ ...b, contacts: left(6) }, now)).toEqual({ kind: 'silent', since: minutesAgo(6), warn: true });
  });

  it('R-UI-240 the deployments: grouped by base URL, the hosts of the last 24 hours in the head, the fullest bucket with its host', () => {
    const contacts = [
      contact('eu-1', 1, { baseUrl: 'https://pkgs-eu.example.com' }),
      contact('us-1', 2, { baseUrl: 'https://pkgs-us.example.com:8443/bastion' }),
      contact('eu-2', 3, { baseUrl: 'https://pkgs-eu.example.com' }),
      contact('none', 4, { baseUrl: '' }),
      contact('gone', 25 * 60, { baseUrl: 'https://old.example.com' }),
    ];
    expect(deployments({ contacts }).map((d) => [d.host, d.contacts.map((c) => c.replica)])).toEqual([
      ['old.example.com', ['gone']],
      ['pkgs-eu.example.com', ['eu-1', 'eu-2']],
      ['pkgs-us.example.com:8443', ['us-1']],
      ['', ['none']],
    ]);
    // The head: each host heard within 24 hours, no scheme, no default port; none before the first contact.
    expect(headHosts({ contacts }, now)).toEqual(['pkgs-eu.example.com', 'pkgs-us.example.com:8443']);
    expect(headHosts({ contacts: [] }, now)).toEqual([]);
    expect(hostOf('https://pkgs.example.com:443/')).toBe('pkgs.example.com');
    // Two deployments have two buckets, each a state of its own: the fullest, with its host, never the two added up.
    const shared = (replica: string, bytes: number): Bastion['status'][number] =>
      sampleBastionReport(replica, { cache: { shared: true, bytes, capacityBytes: 10e9, hits: 1, misses: 0, evictions: 0, protectedBytes: 0 } });
    const state = bastionState({ ...sampleBastion(), contacts, status: [shared('eu-1', 5e9), shared('eu-2', 5e9), shared('us-1', 7e9)] }, Date.now())!;
    expect(state.cache).toMatchObject({ bytes: 7e9, capacityBytes: 10e9, oneReplica: false, host: 'pkgs-us.example.com:8443' });
  });

  it('R-UI-240 W-39 the tokens: none, none expires, the next expiry, soon, expired', () => {
    const token = (id: string, expiresAt: string | null) => sampleBastionToken({ id, description: id, expiresAt });
    expect(tokenHealth({ tokens: [] }, now)).toEqual({ kind: 'none' });
    expect(tokenHealth({ tokens: [token('declared', null)] }, now)).toEqual({ kind: 'ok', next: null });
    expect(tokenHealth({ tokens: [token('late', daysOn(300)), token('early', daysOn(100)), token('declared', null)] }, now)).toEqual({ kind: 'ok', next: daysOn(100) });
    expect(tokenHealth({ tokens: [token('far', daysOn(300)), token('soon', daysOn(21))] }, now)).toMatchObject({ kind: 'soon', token: { id: 'soon' } });
    expect(tokenHealth({ tokens: [token('soon', daysOn(21)), token('gone', daysOn(-1))] }, now)).toMatchObject({ kind: 'expired', token: { id: 'gone' } });
  });

  const OLD = '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e41';
  const NEW = '0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e42';
  const oldToken = sampleBastionToken({ id: OLD, expiresAt: daysOn(20), lastUsedAt: minutesAgo(1) });
  const newToken = sampleBastionToken({ id: NEW, description: 'partners 2027', expiresAt: daysOn(180), lastUsedAt: minutesAgo(1) });

  it('R-BAS-007 while two tokens are valid each says which replicas use it, from their last contact, and which had no contact since', () => {
    const said = (contacts: Bastion['contacts'], tokens = [oldToken, newToken]): string[] =>
      tokens.map((t) => tokenUseText({ contacts, tokens }, t, now, 'en-US'));
    const held = (replica: string, m: number, tokenId: string | null, over = {}) => contact(replica, m, { tokenId, ...over });
    // One valid token says nothing, also beside an expired one; an issued beside the declared one is two.
    expect(said([held('a', 1, OLD)], [oldToken])).toEqual(['']);
    expect(said([held('a', 1, OLD)], [oldToken, { ...newToken, expiresAt: minutesAgo(1) }])).toEqual(['', '']);
    expect(said([held('a', 1, NEW)], [oldToken, { ...newToken, declared: true, expiresAt: null }])).toEqual(['No replica uses it', 'Used by 1\u00a0replica']);
    expect(said([held('a', 1, OLD), held('b', 5, OLD), held('c', 1, NEW)])).toEqual(['Used by 2\u00a0replicas', 'Used by 1\u00a0replica']);
    expect(said([held('a', 1, OLD), held('b', 12, OLD), held('c', 1, NEW), held('d', 1, NEW), held('e', 180, NEW)])).toEqual([
      'Used by 1\u00a0replica, 1 without contact for 12 minutes',
      'Used by 2\u00a0replicas, 1 without contact for 3 hours',
    ]);
    expect(said([held('a', 12, OLD), held('b', 1, NEW)])[0]).toBe('Last used by 1\u00a0replica, without contact for 12 minutes');
    expect(said([held('a', 12, OLD), held('b', 180, OLD)])[0]).toBe('Last used by 2\u00a0replicas, without contact for 12 minutes');
    // A replica that said goodbye or was replaced counts for nothing; one whose token is not known is claimed for none.
    expect(said([held('a', 1, OLD, { presence: 'earlier' }), held('b', 1, NEW)])[0]).toBe('No replica uses it');
    expect(said([held('a', 1, null), held('b', 1, NEW)])).toEqual(['', 'Used by 1\u00a0replica']);
    // A contact from outside the listed networks is no replica, and is said beside them while it uses the token.
    const outside = (m: number) => held('c', m, OLD, { presence: 'unlisted' });
    expect(said([held('a', 1, OLD), outside(1), held('b', 1, NEW)])).toEqual(['Used by 1\u00a0replica · 1\u00a0unlisted contact', 'Used by 1\u00a0replica']);
    expect(said([outside(1), held('b', 1, NEW)])[0]).toBe('No replica uses it · 1\u00a0unlisted contact');
    expect(said([outside(12), held('b', 1, NEW)])[0]).toBe('No replica uses it');
    expect(tokenUseLines({ contacts: [outside(1), held('a', 2, OLD)] }, OLD, now, 'en-US')).toEqual(['Still used by a and c.']);
    // A token nobody used yet says so in its row already.
    expect(said([held('a', 1, OLD)], [oldToken, { ...newToken, lastUsedAt: null }])).toEqual(['Used by 1\u00a0replica', '']);
    // The newest contact first, whatever the order of the answer.
    expect(tokenReplicas({ contacts: [held('a', 30, OLD), held('b', 12, OLD)] }, OLD, now).silent.map((c) => c.replica)).toEqual(['b', 'a']);
  });

  it('R-BAS-007 the question before Invalidate names the replicas that use the token and those without a contact since, three of each', () => {
    const asked = (...contacts: Bastion['contacts']): string[] => tokenUseLines({ contacts }, OLD, now, 'en-US');
    const held = (replica: string, m: number) => contact(replica, m, { tokenId: OLD });
    expect(asked(contact('a', 1, { tokenId: NEW }))).toEqual([]);
    expect(asked(held('a', 1), held('b', 2))).toEqual(['Still used by a and b.']);
    expect(asked(held('a', 12))).toEqual([
      'Without contact for 12 minutes: a. If it starts again with this token, it cannot reach the main installation until its Secret holds a valid one.',
    ]);
    expect(asked(held('a', 1), held('b', 12), held('c', 13), held('d', 180), held('e', 180), held('f', 4320))).toEqual([
      'Still used by a.',
      'Without contact: b (12 minutes), c (13 minutes), d (3 hours), and 2\u00a0more. If one of them starts again with this token, it cannot reach the main installation until its Secret holds a valid one.',
    ]);
  });

  it('R-BAS-007 the row and the question of a token in use, which is invalidated all the same', async () => {
    const recent = (d: number): string => inDays(-d / 1440);
    const { fixture, root, get } = await renderScreen(BastionList, {
      setup: (get) => {
        (get(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({
            tokens: [
              sampleBastionToken({ id: OLD, description: 'partners 2026', lastUsedAt: recent(1) }),
              sampleBastionToken({ id: NEW, description: 'partners 2027', lastUsedAt: recent(1) }),
            ],
            contacts: [
              sampleBastionContact({ replica: 'quader-bastion-a', tokenId: OLD, contactAt: recent(1) }),
              sampleBastionContact({ replica: 'quader-bastion-b', tokenId: NEW, contactAt: recent(1) }),
              sampleBastionContact({ replica: 'quader-bastion-c', tokenId: OLD, contactAt: recent(20) }),
            ],
          }),
        ];
      },
    });
    const uses = [...section(root, 'partners', 'tokens').querySelectorAll('[data-testid="bastion-token-use"]')].map((e) => text(e));
    expect(uses).toEqual(['Used by 1 replica, 1 without contact for 20 minutes', 'Used by 1 replica']);
    buttonByText(card(root, 'partners'), 'Invalidate partners 2026').click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(dialog)).toContain('Still used by quader-bastion-a.');
    expect(text(dialog)).toContain('Without contact for 20 minutes: quader-bastion-c. If it starts again');
    await answerOf(fixture, () => buttonByText(dialog, 'Invalidate').click());
    expect((get(BastionsApi) as FakeBastionsApi).calls).toContain(`invalidateToken partners ${OLD}`);
  });

  it('R-UI-240 W-39 the sections are closed and one line while healthy; a warning opens its section by itself, and a live read does not close what the viewer opened', async () => {
    const { fixture, root, get } = await renderScreen(BastionList);
    const api = get(BastionsApi) as FakeBastionsApi;
    const replicas = section(root, 'partners', 'replicas');
    const tokens = section(root, 'partners', 'tokens');
    expect(toggleOf(replicas).getAttribute('aria-expanded')).toBe('false');
    expect(toggleOf(tokens).getAttribute('aria-expanded')).toBe('false');
    expect(text(toggleOf(tokens))).toBe('chevron_rightTokens 1The next expires in 6 months');
    expect(replicas.querySelector('.note.warning')).toBeNull();
    // The viewer opens Tokens; a read that changes nothing of its health keeps it open.
    toggleOf(tokens).click();
    await settle(fixture);
    // A replica on another version turns Replicas into a warning: on the next read it opens by itself.
    api.bastions[0] = { ...api.bastions[0]!, contacts: [sampleBastionContact(), sampleBastionContact({ replica: 'quader-bastion-7d9c-m8v2j', release: '0.14.2', contactAt: inDays(-2 / 1440) })] };
    await (fixture.componentInstance as unknown as { load(): Promise<void> }).load();
    await settle(fixture);
    const again = section(root, 'partners', 'replicas');
    expect(toggleOf(again).getAttribute('aria-expanded')).toBe('true');
    expect(text(again.querySelector('.note.warning')!)).toBe('warningThe replicas run different versions: 0.15.0, 0.14.2.');
    expect(toggleOf(section(root, 'partners', 'tokens')).getAttribute('aria-expanded')).toBe('true');
    // The viewer closes the warning's section; the next read with the same warning leaves it closed.
    toggleOf(again).click();
    await settle(fixture);
    await (fixture.componentInstance as unknown as { load(): Promise<void> }).load();
    await settle(fixture);
    expect(toggleOf(section(root, 'partners', 'replicas')).getAttribute('aria-expanded')).toBe('false');
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 W-41 a silent Bastion warns while it is enabled and says its last contact while disabled; a pair of deployments is grouped and does not warn', async () => {
    const old = (replica: string, minutes: number, over: Partial<Bastion['contacts'][number]> = {}) =>
      sampleBastionContact({ replica, contactAt: inDays(-minutes / 1440), ...over });
    const { root } = await renderScreen(BastionList, {
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ contacts: [old('a', 20), old('b', 40)] }),
          sampleBastion({ id: 'b-2', name: 'standby', disabled: { mode: 'soft', at: old('a', 20).contactAt }, contacts: [old('a', 20)] }),
          sampleBastion({ id: 'b-3', name: 'edge', contacts: [old('a', 1), old('b', 2, { baseUrl: 'https://other.example.com' })] }),
          sampleBastion({
            id: 'b-4',
            name: 'trio',
            contacts: [old('a', 1), old('b', 1, { baseUrl: 'https://b.example.com' }), old('c', 2, { baseUrl: 'https://c.example.com' })],
          }),
          sampleBastion({ id: 'b-5', name: 'leaving', contacts: [old('a', 1), old('b', 4, { baseUrl: 'https://other.example.com' })] }),
        ]),
    });
    const note = (name: string): Element => section(root, name, 'replicas').querySelector('.note')!;
    expect(text(note('partners'))).toBe('warningNo replica has made contact for 20 minutes.');
    expect(toggleOf(section(root, 'partners', 'replicas')).getAttribute('aria-expanded')).toBe('true');
    expect(note('standby').classList).not.toContain('warning');
    expect(text(note('standby'))).toBe('Last contact 20 minutes ago');
    expect(toggleOf(section(root, 'standby', 'replicas')).getAttribute('aria-expanded')).toBe('false');
    // Two deployments: their hosts in the head, one muted line that says each holds half (Q-UI-1668), a group row per deployment.
    expect(text(note('edge'))).toBe('2 addresses · each holds half of the ceiling, slots and throughput · last contact 1 minute ago · version 0.15.0');
    expect(text(note('trio'))).toBe('3 addresses · each holds 1/3 of the ceiling, slots and throughput · last contact 1 minute ago · version 0.15.0');
    // A deployment last heard four minutes ago no longer divides the figures.
    expect(text(note('leaving'))).toBe('2 addresses · last contact 1 minute ago · version 0.15.0');
    expect(text(card(root, 'edge').querySelector('[data-testid="bastion-hosts"]')!)).toBe('other.example.com, packages.example.com');
    expect([...section(root, 'edge', 'replicas').querySelectorAll('[data-testid="bastion-deployment"]')].map((g) => text(g))).toEqual([
      'other.example.com · 1 replica',
      'packages.example.com · 1 replica',
    ]);
  });

  // The browser's clock ten minutes ahead of the server's and ten minutes behind it (Q-UI-1701): the fixture's times are the server's, and
  // the fake stamps each read with the server's time as the API does. Judged by the browser's clock, the card said "No replica has made
  // contact for 11 minutes." beside Connected with the clock ahead, and kept a replica silent for 12 minutes as current with it behind.
  it.each([10, -10])('R-UI-240 the card judges its times by the server\'s time of the read, the browser\'s clock %i minutes apart', async (skew) => {
    const server = Date.now();
    vi.useFakeTimers({ toFake: ['Date'], shouldAdvanceTime: true, now: server + skew * 60_000 });
    onTestFinished(() => void vi.useRealTimers());
    const ago = (m: number): string => new Date(server - m * 60_000).toISOString();
    const { root } = await renderScreen(BastionList, {
      setup: (g) => {
        const api = g(BastionsApi) as FakeBastionsApi;
        api.serverClock = () => Date.now() - skew * 60_000;
        api.bastions = [
          sampleBastion({ contacts: [sampleBastionContact({ contactAt: ago(1), presence: 'running' })] }),
          sampleBastion({ id: 'b-2', name: 'standby', state: 'contactLost', contacts: [sampleBastionContact({ contactAt: ago(12), presence: 'silent' })] }),
        ];
      },
    });
    const replicas = (name: string): HTMLElement => section(root, name, 'replicas');
    expect(text(replicas('partners').querySelector('.note')!)).toBe('Last contact 1 minute ago · version 0.15.0');
    expect(replicas('partners').querySelector('.note.warning')).toBeNull();
    expect(text(replicas('partners').querySelector('tbody td quader-time-ago')!)).toBe('1 minute ago');
    expect(text(replicas('standby').querySelector('.note.warning')!)).toBe('warningNo replica has made contact for 12 minutes.');
  });

  it('R-UI-240 W-39 a token expiring within 30 days warns with its name and one time, the declared one by the screen\'s name', async () => {
    const { root } = await renderScreen(BastionList, {
      setup: (g) =>
        void ((g(BastionsApi) as FakeBastionsApi).bastions = [
          sampleBastion({ tokens: [sampleBastionToken({ description: 'partners 2026', expiresAt: inDays(20) })] }),
          sampleBastion({
            id: 'b-2',
            name: 'standby',
            declared: { since: inDays(-2), secretName: 'quader-bastion-token' },
            tokens: [sampleBastionToken({ description: 'Bastion standby (declared in the configuration)', declared: true, expiresAt: inDays(-1) })],
          }),
        ]),
    });
    expect(text(section(root, 'partners', 'tokens').querySelector('.note.warning')!)).toBe('warning“partners 2026” expires in 2 weeks.');
    expect(text(section(root, 'standby', 'tokens').querySelector('.note.warning')!)).toBe('warning“Token of the Helm configuration” has expired.');
  });
});

describe("Whose a Bastion's state is (R-BAS-137, R-UI-240)", () => {
  const [A, B] = ['quader-bastion-7d9c-x2k4q', 'quader-bastion-7d9c-m8v2j'] as const;
  type Report = Bastion['status'][number];
  type State = Report['sharedState']['state'];
  const GB = 1e9;
  /** A report with a cache of its own (`volume`) or the deployment's bucket. */
  const held = (replica: string, state: State, over: Partial<Report> = {}, bucket = false): Report =>
    sampleBastionReport(replica, {
      cache: { shared: bucket, bytes: 4 * GB, capacityBytes: 8 * GB, hits: 9, misses: 1, evictions: 0, protectedBytes: GB },
      sharedState: sampleSharedState({ state }),
      ...over,
    });
  const EU = 'https://pkgs-eu.example.com';
  const US = 'https://pkgs-us.example.com';
  const pair = [sampleBastionContact({ replica: 'eu-1', baseUrl: EU }), sampleBastionContact({ replica: 'eu-2', baseUrl: EU }), sampleBastionContact({ replica: 'us-1', baseUrl: US })];
  const stateOf = (status: Report[], over: Partial<Bastion> = {}): BastionState => bastionState(sampleBastion({ status, ...over }), Date.now())!;
  const lines = (status: Report[], over: Partial<Bastion> = {}): [string, boolean][] => stateLines(stateOf(status, over).deployments).map((l) => [plain(l.text), l.warn]);
  const plain = (t: string): string => t.replaceAll('\u00a0', ' ');
  const section = (root: HTMLElement, name: string): HTMLElement => card(root, name).querySelector<HTMLElement>('[data-testid="bastion-replicas"]')!;
  const now = (root: HTMLElement, name: string): HTMLElement => card(root, name).querySelector<HTMLElement>('[data-testid="bastion-now"]')!;
  const callers = (root: HTMLElement, name: string): string => text(now(root, name).querySelector('[data-testid="bastion-state-callers"]')!);
  const said = (root: HTMLElement, name: string): string[] => [...now(root, name).querySelectorAll('[data-testid="bastion-state-line"]')].map((l) => text(l));
  const opened = (el: Element): string | null => el.querySelector('button[aria-expanded]')!.getAttribute('aria-expanded');
  const show = (bastions: Bastion[], capabilities?: string[]) =>
    renderScreen(BastionList, { ...(capabilities ? { capabilities } : {}), setup: (g) => void ((g(BastionsApi) as FakeBastionsApi).bastions = bastions) });

  it.each<[string, Report[], Partial<Bastion>, [string, boolean][]]>([
    ['Valkey and a bucket', [held(A, 'shared', {}, true), held(B, 'shared', {}, true)], {}, [['Shared by 2 replicas: limits, blocks and cache.', false]]],
    ['Valkey and volumes', [held(A, 'shared'), held(B, 'shared')], {}, [['Limits and blocks are shared by 2 replicas; each has its own cache.', false]]],
    ['no Valkey, volumes', [held(A, 'per_replica'), held(B, 'per_replica')], {}, [['Each of 2 replicas has its own limits, blocks and cache. Shown: the highest of one replica.', false]]],
    ['no Valkey, a bucket', [held(A, 'per_replica', {}, true), held(B, 'per_replica', {}, true)], {}, [['Each of 2 replicas has its own limits and blocks; the cache is shared. Shown: the highest of one replica.', false]]],
    ['one replica', [held(A, 'per_replica')], {}, [['One replica holds this state.', false]]],
    ['a rollout to Valkey', [held(A, 'shared'), held(B, 'per_replica')], {}, [['1 of 2 replicas has no Valkey and counts alone.', false]]],
    ['one without its Valkey', [held(A, 'shared'), held(B, 'unavailable')], {}, [['1 of 2 replicas cannot reach Valkey and counts alone.', true]]],
    ['none reaches Valkey', [held(A, 'unavailable'), held(B, 'unavailable')], {}, [['No replica reaches Valkey: each counts alone.', true]]],
    ["the main installation's Valkey", [held(A, 'unavailable'), held(B, 'refused')], {}, [["The configured Valkey is the main installation's; this Bastion does not use it.", true]]],
    [
      'a pair of deployments',
      [held('eu-1', 'shared', {}, true), held('eu-2', 'shared', {}, true), held('us-1', 'per_replica')],
      { contacts: pair },
      [
        ['2 deployments, each with its own state.', false],
        ['pkgs-eu.example.com: Shared by 2 replicas: limits, blocks and cache.', false],
        ['pkgs-us.example.com: One replica holds this state.', false],
      ],
    ],
    // Neither an earlier replica nor a report older than five minutes is part of the state.
    ['what does not run', [held(A, 'per_replica'), held(B, 'refused', { presence: 'earlier' }), held('c', 'refused', { presence: 'silent', reportedAt: inDays(-1 / 24) })], {}, [['One replica holds this state.', false]]],
  ])('R-UI-240 the line under Now says whose the state is: %s', (_case, status, over, expected) => {
    expect(lines(status, over)).toEqual(expected);
  });

  it('R-UI-240 every open card says it once under Now, its meaning behind the sign, and warns only of a Valkey a replica cannot use', async () => {
    browserStorage.clear('local');
    const { root } = await show([
      sampleBastion({ status: [held(A, 'shared'), held(B, 'shared')] }),
      sampleBastion({ id: 'b-2', name: 'edge', status: [held(A, 'per_replica', { sharedState: sampleSharedState({ state: 'per_replica', replicas: 3 }) }), held(B, 'per_replica')] }),
      sampleBastion({ id: 'b-3', name: 'solo', contacts: [sampleBastionContact()], status: [held(A, 'per_replica', { sharedState: sampleSharedState({ state: 'per_replica', replicas: 1 }) })] }),
      sampleBastion({ id: 'b-4', name: 'mixed', status: [held(A, 'shared'), held(B, 'unavailable')] }),
      sampleBastion({ id: 'b-5', name: 'wrong', status: [held(A, 'refused'), held(B, 'refused')] }),
    ]);
    const mark = (name: string): string => text(card(root, name).querySelector('.head [data-testid="bastion-head-warning"]') ?? document.createElement('p'));
    expect(['partners', 'edge', 'solo'].map(mark)).toEqual(['', '', '']);
    expect(mark('mixed')).toBe('warning1 of 2 replicas cannot reach Valkey and counts alone');
    expect(mark('wrong')).toBe('warningValkey of the main installation');
    expect(said(root, 'solo')).toEqual(['One replica holds this state.']);
    expect(said(root, 'mixed')).toEqual(['warning1 of 2 replicas cannot reach Valkey and counts alone.']);
    const help = (name: string): string => described(now(root, name).querySelector('button.help-sign')!);
    expect(help('partners')).toBe("The replicas count every limit and block together, through the Bastion's own Valkey.");
    expect(help('edge')).toBe(
      "Without Valkey each replica counts alone: each figure divided by 3\u00a0replicas, and a block holds only on the replica that set it. A Valkey of the Bastion's own shares them.",
    );
    expect(help('solo')).toBe('Without Valkey the one replica counts alone, at the whole of each figure.');
    expect(help('mixed')).toBe("While the Bastion's Valkey cannot be reached, each replica counts alone at its share of each figure.");
    expect(help('wrong')).toContain('give it a Valkey of its own');
    // Said once: the line of Replicas names neither, and stays closed.
    for (const name of ['partners', 'edge', 'solo', 'mixed', 'wrong']) {
      expect(text(section(root, name).querySelector('.note')!)).toBe('Last contact 1 minute ago · version 0.15.0');
      expect(opened(section(root, name))).toBe('false');
    }
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 the figures of Now: the highest of one replica without Valkey, the shared count with it, the larger of a mix and of a pair', async () => {
    const counts = (limited: number, blocked: number) => ({ limited, blocked });
    const both = { state: 'shared', limited: 5, blocked: 4 } as const;
    const { root } = await show([
      sampleBastion({ status: [held(A, 'per_replica', counts(3, 0)), held(B, 'per_replica', counts(2, 1))] }),
      sampleBastion({ id: 'b-2', name: 'edge', status: [held(A, 'shared', { ...counts(3, 1), sharedState: sampleSharedState(both) }), held(B, 'unavailable', counts(9, 1))] }),
      sampleBastion({ id: 'b-3', name: 'zero', status: [held(A, 'per_replica'), held(B, 'per_replica')] }),
      sampleBastion({
        id: 'b-4',
        name: 'pair',
        contacts: pair,
        status: [held('eu-1', 'shared', { sharedState: sampleSharedState(both) }), held('eu-2', 'shared', { sharedState: sampleSharedState({ ...both, blocked: 3 }) }), held('us-1', 'per_replica', counts(6, 2))],
      }),
    ]);
    // No sum of 3 and 2 callers: one caller may be limited at both.
    expect(callers(root, 'partners')).toBe('3 callers limited at one replica · 1 address blocked at one replica');
    expect(callers(root, 'edge')).toBe('9 callers limited at one replica · 4 addresses blocked');
    expect(callers(root, 'zero')).toBe('0 callers limited · 0 addresses blocked');
    expect(callers(root, 'pair')).toBe('6 callers limited at pkgs-us.example.com · 4 addresses blocked at pkgs-eu.example.com');
  });

  it('R-UI-240 a shared state nobody counted says at least what one replica knows, or that it is not known, and never 0', async () => {
    const lost = sampleSharedState({ blocked: null, limited: null });
    const { root } = await show([
      sampleBastion({ status: [held(A, 'shared', { blocked: 3, limited: 1, sharedState: lost }), held(B, 'shared', { blocked: 2, sharedState: lost })] }),
      sampleBastion({ id: 'b-2', name: 'edge', status: [held(A, 'shared', { sharedState: lost }), held(B, 'shared', { sharedState: lost })] }),
      // One that counted speaks for both where the other knows of nothing itself.
      sampleBastion({ id: 'b-3', name: 'half', status: [held(A, 'shared', { sharedState: lost }), held(B, 'shared')] }),
      // A replica without a count that knows of blocks may hold one the others' number lacks.
      ...[1, 5].map((blocked) =>
        sampleBastion({
          id: `b-owes-${blocked}`,
          name: `owes-${blocked}`,
          status: [held(A, 'shared', { sharedState: sampleSharedState({ blocked: 3 }) }), held(B, 'shared', { blocked, sharedState: lost })],
        }),
      ),
    ]);
    expect(callers(root, 'partners')).toBe('at least 1 caller limited · at least 3 addresses blocked');
    expect(callers(root, 'edge')).toBe('callers limited: not known · addresses blocked: not known');
    expect(callers(root, 'half')).toBe('0 callers limited · 0 addresses blocked');
    expect(['owes-1', 'owes-5'].map((name) => callers(root, name))).toEqual([
      '0 callers limited · at least 3 addresses blocked',
      '0 callers limited · at least 5 addresses blocked',
    ]);
    expect(described(now(root, 'edge').querySelector('button.help-sign')!)).toContain('its user may not use the commands');
  });

  it('R-UI-240 the open list: silent first, then out of step, then by name; what a replica holds alone stands at it alone', async () => {
    browserStorage.clear('local');
    // One time for what every replica sent: whichever is heard last moves nothing here.
    const at = inDays(-1 / 1440);
    const c = (replica: string, over: Partial<Bastion['contacts'][number]> = {}) => sampleBastionContact({ replica, release: '0.426.1', contactAt: at, ...over });
    const own = (replica: string, state: State = 'per_replica', over: Partial<Report> = {}): Report =>
      held(replica, state, {
        reportedAt: at,
        limited: 3,
        blocked: 1,
        cache: { shared: false, bytes: 7.1 * GB, capacityBytes: 7.5 * GB, hits: 0, misses: 0, evictions: 0, protectedBytes: 0 },
        throughput: { limited: false, shareBytesPerSecond: 100e6, bytesPerSecondByClass: { anonymous: 10e6, signedIn: 8e6, catalogue: 0 } },
        ...over,
      });
    const { root } = await show([
      sampleBastion({
        contacts: [c('a'), c('b', { release: '0.425.0' }), c('c'), c('d', { contactAt: inDays(-12 / 1440) }), c('e')],
        status: [own('a'), own('b'), own('c', 'per_replica', { behind: true }), own('e')],
      }),
      sampleBastion({ id: 'b-2', name: 'edge', contacts: [c('a'), c('b')], status: [own('a', 'shared', {}), own('b', 'unavailable')] }),
      sampleBastion({ id: 'b-3', name: 'bucket', contacts: [c('a'), c('b')], status: [held('a', 'shared', {}, true), held('b', 'shared', {}, true)] }),
      sampleBastion({ id: 'b-4', name: 'solo', contacts: [c('a')], status: [own('a')] }),
    ]);
    const rows = (name: string): [string, string, string][] =>
      [...section(root, name).querySelectorAll('[data-testid="bastion-replica"]')].map((r) => {
        const spans = (id: string): string => [...r.querySelectorAll(`[data-testid="${id}"] > span`)].map((s) => text(s)).join(' | ');
        return [text(r.querySelector('th > span')!), spans('bastion-contact-facts'), spans('bastion-replica-figures')];
      });
    const alone = '3 callers limited | 1 address blocked | 18 of 100 MB/s | Cache 7.1 of 7.5 GB';
    expect(rows('partners')).toEqual([
      ['d', '198.51.100.20 | Version 0.426.1 | not heard for 12 minutes', ''],
      ['b', '198.51.100.20 | Version 0.425.0, the others 0.426.1', alone],
      ['c', '198.51.100.20 | Version 0.426.1 | older configuration', alone],
      ['a', '198.51.100.20 | Version 0.426.1', alone],
      ['e', '198.51.100.20 | Version 0.426.1', alone],
    ]);
    expect([...section(root, 'partners').querySelectorAll('.out-of-step')].map((e) => text(e))).toEqual([
      'not heard for 12 minutes',
      'Version 0.425.0, the others 0.426.1',
      'older configuration',
    ]);
    expect(rows('edge').map((r) => r[2])).toEqual(['Cache 7.1 of 7.5 GB', `counts alone | ${alone}`]);
    expect(rows('bucket').map((r) => r[2])).toEqual(['', '']);
    // One replica: its figures stand in Now.
    expect(rows('solo').map((r) => r[2])).toEqual(['']);
    // The rate has no word beside it (R-UI-300).
    expect(described(section(root, 'partners').querySelector('.figure[tabindex="0"]')!)).toBe('Read now from the main installation and the object store: 18 of 100\u00a0MB/s');
    expect(text(section(root, 'partners').querySelector('.note.warning')!)).toBe(
      'warningThe replicas run different versions: 0.426.1, 0.425.0. 1 of 5 replicas not heard for 12 minutes. 1 of 5 replicas has an older configuration.',
    );
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 of 34 replicas 20 stand in the open list, a silent one among them, and Show all 34 grows the page', async () => {
    const at = inDays(-1 / 1440);
    const many = Array.from({ length: 34 }, (_, i) => sampleBastionContact({ replica: `r-${i}`, contactAt: i === 33 ? inDays(-1) : at }));
    const { fixture, root } = await show([sampleBastion({ contacts: many })]);
    const names = (): string[] => [...section(root, 'partners').querySelectorAll('[data-testid="bastion-replica"] th > span:first-child')].map((n) => text(n));
    expect(names()).toHaveLength(20);
    expect(names().slice(0, 3)).toEqual(['r-33', 'r-0', 'r-1']);
    buttonByText(section(root, 'partners'), 'Show all 34').click();
    await settle(fixture);
    expect(names()).toHaveLength(34);
    expect(section(root, 'partners').querySelector('[data-testid="bastion-replicas-all"]')).toBeNull();
  });

  it('R-UI-240 the earlier replicas stand behind one closed line with their number and their time, no line without one, and no warning opens it', async () => {
    const at = inDays(-1 / 1440);
    const gone = Array.from({ length: 20 }, (_, i) => sampleBastionContact({ replica: `old-${i}`, presence: 'earlier', contactAt: inDays(-(i + 1) / 24), release: '0.425.0' }));
    const count = { count: 24, from: '2026-12-24T09:00:00Z', to: '2026-12-30T09:00:00Z' };
    const bastions = [
      // Two versions: Replicas warns and opens, the fold in it does not.
      sampleBastion({ contacts: [sampleBastionContact({ contactAt: at }), sampleBastionContact({ replica: 'b', release: '0.14.2', contactAt: at }), ...gone], earlierReplicas: count }),
      sampleBastion({ id: 'b-2', name: 'edge' }),
      sampleBastion({ id: 'b-3', name: 'empty', contacts: gone, earlierReplicas: { ...count, count: 1, from: count.to } }),
    ];
    const { root } = await show(bastions, ['endpoints:read', 'audit:read']);
    const fold = (name: string, r = root): HTMLElement | null => section(r, name).querySelector<HTMLElement>('[data-testid="bastion-earlier"]');
    expect(opened(section(root, 'partners'))).toBe('true');
    const line = fold('partners')!;
    expect(opened(line)).toBe('false');
    const day = (at: string): string => formatTime(at, { part: 'date' });
    expect(text(line.querySelector('button')!)).toBe('chevron_right24 earlier replicas');
    expect(text(line.querySelector('.hint')!)).toBe(`Last heard ${day(count.from)} to ${day(count.to)}`);
    expect(signs(line)[0]).toEqual([
      'About 24\u00a0earlier replicas',
      'Replicas that said goodbye or were replaced. Each is kept for 7\u00a0days after it was last heard, and while the Bastion is disabled for as long as it has not confirmed that.',
    ]);
    const rows = [...line.querySelectorAll('tbody tr')].map((r) => [...r.querySelectorAll('th, td')].map((c) => text(c)));
    expect(rows).toHaveLength(20);
    expect(rows[0]).toEqual(['old-0', '0.425.0', '1 hour ago']);
    const link = line.querySelector<HTMLAnchorElement>('a')!;
    expect(text(link)).toBe('All contacts in the audit log');
    expect(link.getAttribute('href')).toBe(`/admin/audit?action=bastion.contact&resourceType=bastion&resourceId=${bastions[0]!.id}`);
    expect(fold('edge')).toBeNull();
    // Nothing runs: the open list says so, and one replica on one day reads in the singular.
    expect(text(section(root, 'empty'))).toContain('No replica runs now.');
    expect(text(fold('empty')!.querySelector('button')!)).toBe('chevron_right1 earlier replica');
    expect(text(fold('empty')!.querySelector('.hint')!)).toBe(`Last heard ${day(count.to)}`);
    expect(await seriousViolations(root)).toEqual([]);
    // Without the audit permission there is no link that would lead to a refusal.
    const reader = await show(bastions, ['endpoints:read']);
    expect(fold('partners', reader.root)!.querySelector('a')).toBeNull();
  });

  it('R-UI-240 R-BAS-137 more replicas than the limits are divided by: a warning under Now and in the folded head, by its host with a pair', async () => {
    const over = { baseUrl: EU, running: 4, dividedBy: 3 };
    const status = [held(A, 'per_replica'), held(B, 'per_replica')];
    const { root } = await show([
      sampleBastion({ status, overNumber: over }),
      sampleBastion({ id: 'b-2', name: 'pair', status, contacts: pair, overNumber: over }),
      sampleBastion({ id: 'b-3', name: 'whole', status }),
    ]);
    const mark = (name: string): string => text(card(root, name).querySelector('.head [data-testid="bastion-head-warning"]') ?? document.createElement('p'));
    const line = '4 replicas run, the limits are divided by 3: together they admit more than set';
    expect(said(root, 'partners')).toEqual(['Each of 2 replicas has its own limits, blocks and cache. Shown: the highest of one replica.', `warning${line}.`]);
    expect(mark('partners')).toBe(`warning${line}`);
    expect(said(root, 'pair').at(-1)).toBe(`warningpkgs-eu.example.com: ${line}.`);
    expect(mark('pair')).toBe(`warningpkgs-eu.example.com: ${line}`);
    expect(said(root, 'whole')).toHaveLength(1);
    expect(mark('whole')).toBe('');
    // What to do stands behind the sign of Now, and only beside the line.
    const todo = 'set their number there instead of scaling by hand, or give the Bastion a Valkey of its own.';
    expect(signs(now(root, 'partners'))[0]![1]).toContain(todo);
    expect(signs(now(root, 'whole'))[0]![1]).not.toContain(todo);
    expect(await seriousViolations(root)).toEqual([]);
  });

  it('R-UI-240 R-BAS-133 fewer replicas than there should be: a fixed number as a share, a scaled one never as a total, each deployment by its host', async () => {
    const below = (fixed: boolean, running = 1, baseUrl: string | null = EU) => ({ baseUrl, running, minimum: 2, fixed });
    const { root } = await show([
      sampleBastion({ belowMinimum: [below(true)] }),
      sampleBastion({ id: 'b-2', name: 'scaled', belowMinimum: [below(false)] }),
      sampleBastion({ id: 'b-3', name: 'pair', contacts: pair, belowMinimum: [below(true), { ...below(false), baseUrl: US }] }),
      sampleBastion({ id: 'b-4', name: 'whole' }),
    ]);
    const note = (name: string): string => text(section(root, name).querySelector('.note')!);
    const mark = (name: string): string => text(card(root, name).querySelector('.head [data-testid="bastion-head-warning"]') ?? document.createElement('p'));
    expect(note('partners')).toBe('warning1 of 2 replicas runs.');
    expect(mark('partners')).toBe('warning1 of 2 replicas runs');
    expect(note('scaled')).toBe('warning1 replica runs, at least 2 should.');
    expect(note('scaled')).not.toMatch(/ of /);
    expect(note('pair')).toBe('warningpkgs-eu.example.com: 1 of 2 replicas runs. pkgs-us.example.com: 1 replica runs, at least 2 should.');
    expect(mark('pair')).toBe('warningpkgs-eu.example.com: 1 of 2 replicas runs+1');
    expect(mark('whole')).toBe('');
    // Where the number comes from stands behind the sign, and only beside the line.
    expect(signs(section(root, 'partners'))[0]).toEqual([
      'About Replicas',
      "How many replicas should run comes from the Bastion's Helm chart. Look at their own state in its cluster: the main installation sees only those that reach it.",
    ]);
    expect(signs(section(root, 'whole')).map(([name]) => name)).not.toContain('About Replicas');
  });
});

describe('Bastions in the navigation and the help (R-BAS-007, R-UI-050)', () => {
  it('R-BAS-007 the entry needs endpoints:read and the "?" opens the Bastion page of the manual', async () => {
    const { get } = await renderScreen(BastionList, { capabilities: ['endpoints:read'] });
    const routes = (): string[] =>
      get(Navigation)
        .areas()
        .flatMap((a) => areaItems(a))
        .map((i) => i.route);
    expect(routes()).toContain('/admin/bastions');
    expect(helpFor('/admin/bastions')).toBe('/docs/bastion/set-up-a-bastion');
    TestBed.inject(SessionStore);
    const none = await renderScreen(BastionList, { capabilities: ['repositories:read-config'] });
    expect(
      none
        .get(Navigation)
        .areas()
        .flatMap((a) => areaItems(a))
        .some((i) => i.route === '/admin/bastions'),
    ).toBe(false);
  });
});
