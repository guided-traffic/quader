import { Router } from '@angular/router';
import { AuditApi, AuditEvent } from '../../api/audit-api';
import { ApiError } from '../../api/problem';
import { ComponentFixture } from '@angular/core/testing';
import { RepositoriesApi } from '../../api/repositories-api';
import { SearchApi } from '../../api/search-api';
import { FakeAuditApi, FakeRepositoriesApi, GENERIC_FORMAT, OCI_FORMAT, sampleEvent } from '../../api/testing/fakes-catalog';
import { FakeSearchApi } from '../../api/testing/fakes-search';
import { applyFilters, button, chipTexts, expectAccessible, openFilters, renderScreen, settle, text, type, waitUntil } from '../../testing/screen';
import { AuditLog } from './audit-log';

async function open(
  inputs: Record<string, unknown> = {},
  setup?: (audit: FakeAuditApi) => void,
  repositories?: (repos: FakeRepositoriesApi) => void,
) {
  const rendered = await renderScreen(AuditLog, {
    inputs,
    setup: (get) => {
      vi.spyOn(get(Router), 'navigate').mockResolvedValue(true);
      setup?.(get(AuditApi) as FakeAuditApi);
      repositories?.(get(RepositoriesApi) as FakeRepositoriesApi);
    },
  });
  return {
    ...rendered,
    audit: rendered.get(AuditApi) as FakeAuditApi,
    router: rendered.get(Router),
  };
}

/** The name on a row's subject line, without the version or count muted beside it. */
function subjectName(target: Element): string {
  const line = target.querySelector('.target-line.subject')!;
  return [...line.children]
    .filter((c) => !c.classList.contains('minor'))
    .map((c) => (c.textContent ?? '').replace('(opens in a new tab)', ''))
    .join('')
    .trim();
}

describe('Audit log', () => {
  it('R-UI-037 shows time, actor, action as a translated label, target, outcome with icon and text, and source address', async () => {
    const { root } = await open();
    const t = text(root);
    expect(t).toContain('Permission policy changed');
    expect(t).toContain('authz.policy.updated');
    expect(t).toContain('File downloaded');
    expect(t).toContain('generic-local');
    expect(t).toContain('releases/1.0/app.zip');
    expect(t).toContain('Denied');
    expect(t).toContain('10.12.4.7');
    expect(root.querySelector('table th[scope="col"]')).toBeTruthy();
    await expectAccessible(root);
  });

  it('R-UI-037 R-UI-145 the outcome is a badge, its icon and its word with a capital in one element', async () => {
    const { root } = await open();
    const outcomes = [...root.querySelectorAll('tbody tr')].map((r) => r.querySelector('td :is(.ok, .bad, .warn)'));
    expect(outcomes.map((o) => o?.className)).toEqual(['ok', 'warn']);
    expect(outcomes.map((o) => o!.textContent!.replace(o!.firstElementChild!.textContent!, '').trim())).toEqual(['Success', 'Denied']);
    for (const o of outcomes) expect(o!.firstElementChild!.classList).toContain('material-icons');
  });

  it('R-UI-037 R-UI-145 an action\'s key breaks after its dots and underscores only, never inside a word', async () => {
    const { root } = await open({}, (audit) => (audit.eventList = [sampleEvent({ action: 'user.groups.claim_missing' })]));
    const key = root.querySelector('tbody td.action .action-key')!;
    expect(key.textContent).toBe('user.groups.claim_missing');
    expect(key.querySelectorAll('wbr')).toHaveLength(4);
    expect([...key.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE).map((n) => n.textContent)).toEqual([
      'user.',
      'groups.',
      'claim_',
      'missing',
    ]);
  });

  it('R-UI-037 an opened event sets the actor\'s kind apart under its name, and an action without a name shows its key once, breaking after a dot or an underscore', async () => {
    const event = sampleEvent({ action: 'storage.object_lock.retention_extended' });
    // The event of the address is the one opened (the row's button navigates there).
    const { root } = await open({ event: event.id }, (audit) => (audit.eventList = [event]));
    const facts = [...root.querySelectorAll('section.detail dl.facts dt')];
    const value = (name: string) => facts.find((dt) => dt.textContent?.trim() === name)!.nextElementSibling as HTMLElement;
    const action = value('Action');
    // The key alone, where the action has no name of its own; in its parts, each with its dot or underscore.
    expect(action.textContent?.trim()).toBe('storage.object_lock.retention_extended');
    expect([...action.querySelectorAll('code.fact-key wbr')]).toHaveLength(5);
    const actor = value('Actor');
    const kind = actor.querySelector('.fact-secondary')!;
    expect(kind.textContent).toBe(`${event.actor.type}${event.actor.authMethod ? ', ' + event.actor.authMethod : ''}`);
    expect(actor.firstElementChild).not.toBe(kind);
  });

  it('R-UI-037 R-AUTH-006 a failed sign-in says what the identity provider answered, and what helps where its client is refused', async () => {
    const shown = async (details: Record<string, unknown>) => {
      const event = sampleEvent({ id: 'login', action: 'auth.login.failed', category: 'auth', outcome: 'failure', reason: 'token_exchange_failed', details });
      const { root } = await open({ event: event.id }, (audit) => (audit.eventList = [event]));
      const words = (e: Element) => (e.textContent ?? '').replace(/\s+/g, ' ').trim();
      const facts = [...root.querySelectorAll('section.detail dl.facts dt')].map((dt) => [words(dt), words(dt.nextElementSibling!)]);
      return facts.filter(([name]) => name!.startsWith('Provider') || name === 'Cause');
    };
    expect(await shown({ provider: 'corp', idp_endpoint: 'token', idp_status: 401, idp_error_code: 'invalid_client' })).toEqual([
      ["Provider's endpoint", 'Token endpoint'],
      ["Provider's answer", '401 Unauthorized'],
      ["Provider's error code", "invalid_client The client ID or the client secret in Quader does not match the provider's."],
    ]);
    // The callback carries the error of the authorization endpoint: its code is shown, and Quader's client says nothing about it.
    expect(await shown({ idp_endpoint: 'authorization', idp_error_code: 'invalid_client' })).toEqual([
      ["Provider's endpoint", 'Authorization endpoint'],
      ["Provider's error code", 'invalid_client'],
    ]);
    expect(await shown({ idp_endpoint: 'userinfo', idp_failure: 'certificate_unknown_authority' })).toEqual([
      ["Provider's endpoint", 'Userinfo endpoint'],
      ["Provider's answer", 'No answer'],
      ['Cause', "The server's certificate is issued by a CA Quader does not trust."],
    ]);
    expect(await shown({ idp_endpoint: 'token', idp_failure: 'client_secret_unreadable' })).toEqual([
      ["Provider's endpoint", 'Token endpoint'],
      ['Cause', 'Quader could not read its own client secret, so it sent no request.'],
    ]);
    expect(await shown({ provider: 'corp' })).toEqual([]);
  });

  it('R-UI-283 an Ollama key is named by its description, its fingerprint behind the resource\'s button', async () => {
    const fp = 'SHA256:' + 'uHy3pGkqXo0nRzcH1d2u8mQe5wP9vT4sL7aB6fN0jK8';
    const event = sampleEvent({
      id: 'olk',
      action: 'token.created',
      category: 'token',
      resource: { type: 'token', id: '0199f1c4-7e2b-7a10-9c3d-1b2e3f4a5b70', name: 'GPU server in the lab' },
      details: { type: 'olk', description: 'GPU server in the lab', fingerprint: fp },
    });
    const { root, fixture } = await open({ event: event.id }, (audit) => (audit.eventList = [event]));
    expect(subjectName(root.querySelector('tbody tr')!)).toBe('GPU server in the lab');
    const facts = [...root.querySelectorAll('section.detail dl.facts dt')];
    const resource = facts.find((dt) => dt.textContent?.trim() === 'Resource')!.nextElementSibling as HTMLElement;
    const details = resource.querySelector<HTMLButtonElement>('quader-hash-details button')!;
    expect(details.getAttribute('aria-label')).toBe('Fingerprints of GPU server in the lab');
    details.click();
    await settle(fixture);
    expect(text(document.body)).toContain(fp);
  });

  it('R-UI-037 a resource the event names by name is its name linking to its page in a new tab, its kind under it; one without a name is its identifier', async () => {
    const named = sampleEvent({
      id: 'named',
      occurredAt: '2026-10-28T12:00:00.000Z',
      action: 'user.disabled',
      resource: { type: 'user', id: '0199f1c4-7e2b-7a10-9c3d-1b2e3f4a5b6c', name: 'ada' },
    });
    const other = sampleEvent({ id: 'other', resource: { type: 'blob', id: '0199f1c4-0000-7000-8000-000000000001', name: null } });
    const { root } = await open({}, (audit) => (audit.eventList = [named, other]));
    const [first, second] = [...root.querySelectorAll<HTMLElement>('tbody tr th.target')];
    const link = first!.querySelector<HTMLAnchorElement>('.target-line a')!;
    expect(link.getAttribute('href')).toBe('/admin/users/ada');
    expect(link.getAttribute('target')).toBe('_blank');
    expect(link.getAttribute('rel')).toBe('noopener');
    expect(link.getAttribute('aria-label')).toBe('ada (opens in a new tab)');
    expect(first!.querySelector('.target-kind')!.textContent!.trim()).toBe('user');
    // A blob has no page: its identifier as text.
    expect(second!.querySelector('.target-line a')).toBeNull();
    expect(text(second!)).toContain('0199f1c4-0000-7000-8000-000000000001');
  });

  it('R-AUTH-014 the local administrator as an actor is named in the screen\'s language', async () => {
    const event = sampleEvent({
      action: 'auth.breakglass.login',
      outcome: 'warning',
      actor: { type: 'breakglass', id: '0199f1c4-7e2b-7a10-9c3d-1b2e3f4a5b6d', name: 'admin', tokenId: null, authMethod: null },
    });
    const { root } = await open({}, (audit) => (audit.eventList = [event]));
    const actor = root.querySelector<HTMLElement>('tbody tr td.actor')!;
    expect(text(actor)).toContain('Local administrator');
    expect(text(root)).toContain('Local administrator sign-in');
  });

  it('R-UI-037 an unknown action is shown as the name the server sent', async () => {
    const { root } = await open(
      {},
      (audit) => (audit.eventList = [sampleEvent({ action: 'future.thing.happened' })]),
    );
    expect(text(root)).toContain('future.thing.happened');
  });

  it('R-UI-037 the outcome warning shows the warning icon and word, never the failure icon; the filter offers it', async () => {
    const { root, fixture } = await open({}, (audit) => {
      audit.eventList = [sampleEvent({ action: 'user.groups.claim_missing', category: 'identity', outcome: 'warning', reason: 'absent' })];
    });
    const cell = [...root.querySelectorAll('tbody td')].find((td) => text(td).includes('warning'))!;
    expect(cell.querySelector('.material-icons')?.textContent).toBe('warning');
    expect(cell.querySelector('.bad')).toBeNull();
    expect(text(cell)).toContain('Warning');
    expect(text(root)).toContain('Group claim missing at sign-in');
    const drawer = await openFilters(fixture, root);
    const options = [...drawer.querySelectorAll<HTMLOptionElement>('#a-outcome option')].map((o) => o.value);
    expect(options).toContain('warning');
  });

  it('R-UI-037 R-VULN-024 every vulnerability action has a plain name, also the import of advisory data', async () => {
    const actions = [
      ['vulnerability.source.imported', 'Advisory data imported'],
      ['vulnerability.source.failed', 'Advisory sync failed'],
      ['vulnerability.finding.status_changed', 'Finding status changed'],
      ['vulnerability.finding.reopened', 'Finding reopened'],
      ['vulnerability.download_blocked', 'Download blocked by a finding'],
      ['vulnerability.claimed_name_match', 'Advisory matches a claimed package name'],
      ['vulnerability.advisory.kind_changed', 'Advisory kind changed'],
    ] as const;
    const { root } = await open({}, (audit) => (audit.eventList = actions.map(([action], i) => sampleEvent({ id: `vuln-${i}`, action }))));
    const t = text(root);
    for (const [, label] of actions) expect(t).toContain(label);
  });

  it('R-UI-037 the filters from the URL reach the API with the time range resolved against the clock', async () => {
    const { audit } = await open({
      range: '7d',
      category: 'authz',
      outcome: 'success',
      actor: 'alice',
      repository: 'generic-local',
      action: 'authz.*',
    });
    const filter = audit.filterCalls.at(-1)!;
    expect(filter).toMatchObject({
      category: 'authz',
      outcome: 'success',
      actor: 'alice',
      repository: 'generic-local',
      action: 'authz.*',
    });
    const span = Date.parse(filter.to!) - Date.parse(filter.from!);
    expect(span).toBe(7 * 24 * 3_600_000);
  });

  it('R-UI-037 R-UI-152 Apply puts the drawer\'s filters into the URL and keeps the other parameters; a range typed is the custom range', async () => {
    const { root, fixture, router } = await open({ range: '30d' });
    const drawer = await openFilters(fixture, root);
    // The actor is the search's, not the drawer's.
    expect(drawer.querySelector('quader-principal-field')).toBeNull();
    type(drawer.querySelector<HTMLSelectElement>('#a-category')!, 'authz');
    await settle(fixture);
    await applyFilters(fixture);
    const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
    expect(extras.queryParams).toMatchObject({ category: 'authz', range: '30d', from: null, event: null });
    expect(extras.queryParamsHandling).toBe('merge');
    const again = await openFilters(fixture, root);
    type(again.querySelector<HTMLInputElement>('#a-from')!, '2026-10-01T00:00');
    await settle(fixture);
    await applyFilters(fixture);
    const [, custom] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
    expect(custom.queryParams).toMatchObject({ range: 'custom', from: '2026-10-01T00:00' });
  });

  it('R-UI-037 a custom range offers date and time fields', async () => {
    const { root, fixture } = await open({
      range: 'custom',
      from: '2026-10-01T00:00',
      to: '2026-10-02T00:00',
    });
    expect(chipTexts(root)).toEqual(['Time range: 2026-10-01T00:00 – 2026-10-02T00:00']);
    const drawer = await openFilters(fixture, root);
    expect(drawer.querySelector('#a-from')).toBeTruthy();
    expect(drawer.querySelector('#a-to')).toBeTruthy();
    await settle(fixture);
    await expectAccessible(drawer);
    await expectAccessible(root);
  });

  it('R-UI-037 "Load more" continues the keyset walk', async () => {
    const { root, fixture } = await open({}, (audit) => {
      audit.eventList = Array.from({ length: 150 }, (_, i) =>
        sampleEvent({
          id: `id-${i}`,
          occurredAt: `2026-10-28T11:${String(i % 60).padStart(2, '0')}:00Z`,
        }),
      );
    });
    expect(root.querySelectorAll('tbody tr').length).toBe(100);
    button(root, 'Load more').click();
    await settle(fixture);
    expect(root.querySelectorAll('tbody tr').length).toBe(150);
  });

  it('R-UI-037 an event opens in a panel with the full event, the before and after of the details, and links to actor and target', async () => {
    const { root } = await open({ event: '01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b10' });
    const panel = root.querySelector('section.detail')!;
    expect(panel.textContent).toContain('artifact.downloaded');
    expect(panel.querySelector('a[href="/admin/users/alice"]')).toBeTruthy();
    expect(panel.querySelector('a[href="/projects/web/repositories/generic-local"]')).toBeTruthy();
    expect(
      panel.querySelector('a[href="/projects/web/repositories/generic-local/files/releases/1.0/app.zip"]'),
    ).toBeTruthy();
    await expectAccessible(root);
  });

  it('R-UI-215 closing an opened event gives the focus back to the row it was opened from', async () => {
    const { root, fixture, router } = await open({ event: '01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b10' });
    const opener = root.querySelector<HTMLAnchorElement>('tbody td a.details-link[aria-current="true"]')!;
    expect(opener).toBeTruthy();
    button(root.querySelector('section.detail')!, 'Close').click();
    await settle(fixture);
    expect(router.navigate).toHaveBeenLastCalledWith([], { queryParams: { event: null }, queryParamsHandling: 'merge' });
    expect(document.activeElement).toBe(opener);
  });

  it('R-UI-037 the detail of a policy change shows the details object with before and after', async () => {
    const { root } = await open({ event: '01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b11' });
    const pre = root.querySelector('section.detail pre')!.textContent!;
    expect(pre).toContain('"before"');
    expect(pre).toContain('"after"');
  });

  it('R-UI-037 a time is relative with the moment as its title, which follows the locale and switches to UTC with the toggle', async () => {
    const local = await open();
    const utc = await open({ utc: '1' });
    const localTime = local.root.querySelector('tbody time')!;
    const utcTime = utc.root.querySelector('tbody time')!;
    // The fixture's moment is fixed, so the relative words move with the calendar: any relative form, never the moment itself.
    expect(utcTime.textContent).toMatch(/ago|now|yesterday|last /);
    expect(utcTime.textContent).not.toContain('11:58:02');
    expect(utcTime.getAttribute('title')).toContain('11:58:02');
    expect(localTime.getAttribute('title')).toBeTruthy();
    expect((utc.root.querySelector('#a-utc') as HTMLInputElement).checked).toBe(true);
  });

  it('R-UI-037 R-UI-145 an actor without a name is its identifier on one line, cut in its column with the whole as its title, and a kind breaks after its underscore', async () => {
    // The job ui-layout met such an event (vulnerability.source.imported by an account of a system job): its UUID whole made the log
    // fall to blocks at 1,440 px.
    const id = '01a208c6-2bda-776d-a125-d83c6b9ca7ac';
    const nameless = sampleEvent({
      id: 'nameless',
      action: 'vulnerability.source.imported',
      actor: { type: 'service_account', id, name: null, tokenId: null, authMethod: null },
      resource: { type: 'vulnerability_source', id: 'osv:npm', name: null },
    });
    const named = sampleEvent({ id: 'named', actor: { type: 'user', id: '0199f1c4-7e2b-7a10-9c3d-1b2e3f4a5b6c', name: 'ada', tokenId: null, authMethod: 'session' } });
    const { root } = await open({}, (audit) => (audit.eventList = [nameless, named]));
    const [first, second] = [...root.querySelectorAll<HTMLElement>('tbody tr td.actor')];
    const cut = first!.querySelector('.actor-id')!;
    expect(cut.textContent!.trim()).toBe(id);
    expect(cut.getAttribute('title')).toBe(id);
    // A name stands as it is, not cut.
    expect(second!.querySelector('.actor-id')).toBeNull();
    expect(text(second!)).toContain('ada');
    // The target's kind breaks after its underscore, as an action's key does, so that it gives the column no least width of a word.
    const kind = root.querySelector<HTMLElement>('tbody tr th.target')!;
    expect(kind.querySelector('span wbr')).toBeTruthy();
    expect(text(kind)).toContain('vulnerability_source');
  });

  it('R-UI-037 the target stands first and the time after it; the address stands under the actor; each row\'s Details under its outcome', async () => {
    const { root } = await open();
    const heads = [...root.querySelectorAll('table thead th')].map((th) => text(th as HTMLElement));
    expect(heads.map((h) => h.replace(/info$|Help.*$/, '').trim())).toEqual(['Target', 'Time', 'Actor', 'Action', 'Outcome']);
    const actorWithAddress = [...root.querySelectorAll('tbody td.actor')].find((td) => text(td as HTMLElement).includes('10.12.4.7'));
    expect(actorWithAddress?.querySelector('.secondary')?.textContent).toContain('10.12.4.7');
    // No second mention of the project with its mark: the project is the first part of the repository's line.
    expect(root.querySelector('tbody quader-project-link')).toBeNull();
    const repo = [...root.querySelectorAll<HTMLAnchorElement>('tbody th.target a')].map((a) => a.getAttribute('href'));
    expect(repo).toEqual(['/admin/permissions/release-readers', '/projects/web', '/projects/web/repositories/generic-local', '/projects/web/repositories/generic-local/files/releases/1.0/app.zip']);
    // The action is text; the row's Details open its event in the same tab and keep the address's other parameters.
    expect(root.querySelector('tbody td.action a, tbody td.action button')).toBeNull();
    const details = root.querySelector<HTMLAnchorElement>('tbody td.outcome a.details-link')!;
    expect(details.textContent?.trim()).toBe('Details');
    expect(details.getAttribute('target')).toBeNull();
    expect(details.getAttribute('href')).toContain('event=01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b11');
  });

  it('R-UI-037 the resource, its kind and its identifier, is a filter of the drawer, a chip, and reaches the API', async () => {
    const { root, fixture, router } = await open();
    const drawer = await openFilters(fixture, root);
    type(drawer.querySelector<HTMLInputElement>('#a-resource-type')!, 'bastion');
    type(drawer.querySelector<HTMLInputElement>('#a-resource-id')!, '0193b4a0-0000-7000-8000-00000000b001');
    await settle(fixture);
    await applyFilters(fixture);
    const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
    expect(extras.queryParams).toMatchObject({ resourceType: 'bastion', resourceId: '0193b4a0-0000-7000-8000-00000000b001', event: null });
    const filtered = await open({ resourceType: 'bastion', resourceId: '0193b4a0-0000-7000-8000-00000000b001' });
    expect(filtered.audit.filterCalls.at(-1)).toMatchObject({ resourceType: 'bastion', resourceId: '0193b4a0-0000-7000-8000-00000000b001' });
    expect(chipTexts(filtered.root)).toEqual(['Resource kind: bastion', 'Resource ID: 0193b4a0-0000-7000-8000-00000000b001']);
  });

  it('R-UI-037 the export links carry the current filter and both formats', async () => {
    const { root } = await open({ range: '7d', category: 'authz' });
    const links = [...root.querySelectorAll<HTMLAnchorElement>('a[download]')];
    expect(links.map((a) => a.textContent?.trim())).toEqual(['Export CSV', 'Export JSON Lines']);
    expect(links[0]?.getAttribute('href')).toContain('format=csv');
    expect(links[1]?.getAttribute('href')).toContain('format=jsonl');
    expect(links[0]?.getAttribute('href')).toContain('from=');
  });

  it('R-UI-037 an empty range, a failing query and the loading state are announced and pass the accessibility check', async () => {
    const empty = await open({}, (audit) => (audit.eventList = []));
    expect(text(empty.root)).toContain('There is no event in this time range.');
    await expectAccessible(empty.root);
    const none = await open({ actor: 'nobody' }, (audit) => (audit.eventList = []));
    expect(text(none.root)).toContain('No event matches.');

    const failing = await open({}, (audit) => {
      audit.rows = () => () =>
        Promise.reject(new ApiError(400, { code: 'invalid_audit_range', detail: 'x' }, null));
    });
    expect(text(failing.root)).toContain('at most 400 days');
    await expectAccessible(failing.root);
  });

  it('R-UI-037 an event that does not exist shows the error in the panel', async () => {
    const { root } = await open({ event: 'unknown' });
    expect(root.querySelector('section.detail')?.textContent).toContain('does not exist');
    await expectAccessible(root);
  });

  it('R-UI-213 the log is read again every 30 s with its range moved to now, in place: a new event appears and the rows shown stay', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, audit } = await open();
      const rows = root.querySelectorAll('tbody tr');
      const calls = audit.filterCalls.length;
      const before = audit.filterCalls.at(-1)!;
      audit.eventList = [sampleEvent({ id: 'evt-new', action: 'auth.login', category: 'auth' }), ...audit.eventList];
      vi.advanceTimersByTime(30_000);
      await settle(fixture);
      expect(audit.filterCalls.length).toBe(calls + 1);
      const after = audit.filterCalls.at(-1)!;
      expect(after.to! >= before.to!).toBe(true);
      expect({ ...after, from: '', to: '' }).toEqual({ ...before, from: '', to: '' });
      expect(root.querySelectorAll('tbody tr')).toHaveLength(rows.length + 1);
      expect(root.querySelectorAll('tbody tr')[1]).toBe(rows[0]);
    } finally {
      vi.useRealTimers();
    }
  });

  describe('R-OPS-055 a download is one row', () => {
    const alice = { type: 'user', id: 'u-1', name: 'alice', tokenId: 't-1', authMethod: 'bearer' } as const;
    /** An item's event as the server writes it from R-OPS-054 on: its unit, its package, its version where its path names one. */
    function item(i: number, at: number, over: { unit?: string; version?: string; actor?: typeof alice | null; ip?: string } = {}) {
      const unit = over.unit ?? 'acme/app';
      const path = i === 0 ? `${unit}/_tags/1.4.0` : `${unit}/_blobs/sha256:${String(i).padStart(64, '0')}`;
      return sampleEvent({
        id: `0193b4a0-0000-7000-8000-${String(at).padStart(6, '0')}${String(i).padStart(6, '0')}`,
        occurredAt: new Date(Date.UTC(2026, 10, 26, 10, 0, 0) + at).toISOString(),
        action: 'artifact.downloaded',
        category: 'content',
        actor: over.actor === null ? { type: 'anonymous', id: null, name: null, tokenId: null, authMethod: null } : (over.actor ?? alice),
        source: { ip: over.ip ?? '10.0.0.5', userAgent: 'docker/27.3.1' },
        resource: { type: 'repository', id: null, name: null },
        repository: 'platform/images',
        path,
        details: {
          path,
          sha256: i.toString(16).padStart(4, '0').repeat(16),
          size: 1000 + i,
          package: unit,
          unit,
          ...(over.version ? { version: over.version } : {}),
        },
      });
    }
    /** A pull of 13 items by alice, an anonymous pull of the same image beside it, and an event before the events named their unit. */
    function world(audit: FakeAuditApi): void {
      const pull = Array.from({ length: 13 }, (_, i) => item(i, i * 1000, i === 0 ? { version: '1.4.0' } : {}));
      const anon = [item(50, 2500, { actor: null, ip: '10.0.0.9' }), item(51, 3500, { actor: null, ip: '10.0.0.9' })];
      const old = sampleEvent({ id: 'evt-old', occurredAt: '2026-11-26T09:59:00.000Z', action: 'artifact.downloaded', category: 'content', repository: 'platform/images', path: 'acme/old/_blobs/sha256:1', details: { path: 'acme/old/_blobs/sha256:1', sha256: '1'.padStart(64, '0') } });
      audit.eventList = [...pull, ...anon, old];
    }

    it('R-OPS-055 R-UI-037 a pull is one row naming its image, its tag, its items and their bytes; another caller and an older event are rows of their own', async () => {
      const { root } = await open({}, world);
      const rows = [...root.querySelectorAll<HTMLTableRowElement>('table.data > tbody > tr:not(.expansion)')];
      expect(rows).toHaveLength(3);
      const pull = rows.find((r) => r.textContent?.includes('1.4.0'))!;
      const target = pull.querySelector('th.target')!;
      expect(subjectName(target)).toBe('acme/app');
      expect(target.querySelector('.target-line.subject .minor')?.textContent).toBe('1.4.0');
      expect(target.textContent).toContain('13\u00a0items');
      // The row names the act in one word, and no key: its items name their actions (R-OPS-056).
      expect(pull.querySelector('td.action')?.textContent?.trim()).toBe('Downloaded');
      expect(pull.querySelector('td.action .action-key')).toBeNull();
      expect(target.textContent).toContain('12.8\u00a0KiB');
      expect(pull.querySelector('td.nowrap .secondary')?.textContent?.trim()).toBe('for 12\u00a0s');
      // The anonymous pull names no tag: it was pulled "by digest", the digest a detail of its items (R-UI-283).
      const anon = rows.find((r) => r.textContent?.includes('2\u00a0items'))!;
      expect(anon.querySelector('.target-line.subject .minor')?.textContent).toBe('by digest');
      expect(anon.querySelector('th.target')?.textContent).not.toMatch(/[0-9a-f]{12}/);
      // The event before the unit is the event's row as before, without a chevron.
      expect(rows.at(-1)!.querySelector('[aria-expanded]')).toBeNull();
      await expectAccessible(root);
    });

    it('R-OPS-055 R-UI-215 an opened download lists its first ten items, each opening its event, and links to all of them; it stays open when the log is read again', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        const { root, fixture, audit, router } = await open({}, world);
        const toggle = root.querySelector<HTMLButtonElement>('th.target button[aria-label="Show the items: Downloaded acme/app 1.4.0"]')!;
        expect(toggle.getAttribute('aria-label')).toBe('Show the items: Downloaded acme/app 1.4.0');
        toggle.click();
        await settle(fixture);
        expect(toggle.getAttribute('aria-expanded')).toBe('true');
        const items = () => [...root.querySelectorAll('.download-items tbody tr')];
        expect(items()).toHaveLength(10);
        expect(items()[0]!.querySelector('th a')?.textContent).toBe('acme/app/_tags/1.4.0');
        expect(items()[0]!.querySelector('th quader-hash-details button')).not.toBeNull();
        const all = root.querySelector<HTMLAnchorElement>('.download-items a.all-items')!;
        expect(all.textContent?.trim()).toBe('All 13\u00a0items');
        (items()[1]!.querySelector('button.link') as HTMLButtonElement).click();
        const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
        expect(extras.queryParams).toEqual({ event: audit.eventList[1]!.id });
        // A fourteenth item arrives: the row grows in place and stays open (R-UI-213).
        audit.eventList = [...audit.eventList, item(13, 13_000)];
        vi.advanceTimersByTime(30_000);
        await settle(fixture);
        expect(root.querySelectorAll('th.target button[aria-expanded="true"]')).toHaveLength(1);
        expect(toggle.getAttribute('aria-expanded')).toBe('true');
        expect(toggle.closest('th.target')?.textContent).toContain('14\u00a0items');
        expect(items()).toHaveLength(10);
      } finally {
        vi.useRealTimers();
      }
    });

    it('R-OPS-055 the log of one download lists every item as an event, oldest first, names the download as a filter and exports that row', async () => {
      const { root } = await open({ group: '0193b4a0-0000-7000-8000-000000000000' }, world);
      const rows = [...root.querySelectorAll('table.data > tbody > tr:not(.expansion)')];
      expect(rows).toHaveLength(13);
      expect(rows[0]!.querySelector('th.target')?.textContent).toContain('acme/app/_tags/1.4.0');
      expect(chipTexts(root)).toEqual(['Events of: acme/app 1.4.0']);
      const links = [...root.querySelectorAll<HTMLAnchorElement>('a[download]')].map((a) => a.getAttribute('href'));
      expect(links).toEqual([
        '/api/v1/audit/events/export?row=0193b4a0-0000-7000-8000-000000000000&format=csv',
        '/api/v1/audit/events/export?row=0193b4a0-0000-7000-8000-000000000000&format=jsonl',
      ]);
      expect(root.querySelector('caption')?.textContent).toContain('The events of one row');
      await expectAccessible(root);
    });
  });

  describe('R-OPS-056 a push, a publish and a delete are one row', () => {
    const priya = { type: 'user', id: 'u-2', name: 'priya', tokenId: 't-2', authMethod: 'bearer' } as const;
    let n = 0;
    function change(at: number, action: string, details: Record<string, unknown>, over: Partial<AuditEvent> = {}): AuditEvent {
      n++;
      return sampleEvent({
        id: `0193b4a1-0000-7000-8000-${String(at).padStart(6, '0')}${String(n).padStart(6, '0')}`,
        occurredAt: new Date(Date.UTC(2026, 10, 26, 11, 0, 0) + at).toISOString(),
        action,
        category: action.startsWith('authz.') ? 'authz' : 'content',
        actor: priya,
        source: { ip: '10.0.0.7', userAgent: 'docker/27.3.1' },
        resource: { type: 'repository', id: null, name: null },
        repository: 'platform/images',
        path: typeof details['path'] === 'string' ? details['path'] : null,
        details,
        ...over,
      });
    }
    const sha = (i: number) => i.toString(16).padStart(4, '0').repeat(16);
    /** A push of an image of two layers with its tag, its allowed writes, and a delete of an npm package of three versions. */
    function world(audit: FakeAuditApi): void {
      n = 0;
      const file = (at: number, path: string, size: number, version?: string) =>
        change(at, 'artifact.deployed', { path, sha256: sha(at + 1), size, overwritten: false, package: 'acme/app', unit: 'acme/app', ...(version ? { version } : {}) });
      const write = (at: number) => change(at, 'authz.write.allowed', { package: 'acme/app', unit: 'acme/app', reason: 'allow_grant' });
      const push = [
        file(0, 'acme/app/_blobs/sha256:' + sha(1), 2048),
        write(1),
        file(2, 'acme/app/_blobs/sha256:' + sha(2), 4096),
        write(3),
        file(4, 'acme/app/_tags/1.4.0', 1024, '1.4.0'),
        write(5),
        change(6, 'package.published', { package: 'acme/app', version: '1.4.0', format: 'oci', unit: 'acme/app', files: [{ path: 'acme/app', sha256: sha(9), size: 1024 }] },
          { resource: { type: 'package', id: null, name: null } }),
      ];
      const del = ['1.0.0', '1.1.0', '2.0.0'].flatMap((v, i) => [
        change(60_000 + i * 10, 'artifact.deleted', { path: `left-pad/-/left-pad-${v}.tgz`, sha256: sha(20 + i), size: 100, package: 'left-pad', version: v, unit: 'left-pad' }, { repository: 'web/npm-local' }),
        change(60_001 + i * 10, 'npm.unpublish', { package: 'left-pad', version: v, integrity: 'sha512-x', unit: 'left-pad' }, { repository: 'web/npm-local' }),
      ]);
      audit.eventList = [...push, ...del];
    }

    it('R-OPS-056 R-UI-037 a push is one row naming the image, its tag, its items and the bytes of its files; its writes are a row beside it; a delete of three versions names three', async () => {
      const { root } = await open({}, world);
      const rows = [...root.querySelectorAll<HTMLTableRowElement>('table.data > tbody > tr:not(.expansion)')];
      expect(rows.map((r) => r.querySelector('td.action')?.textContent?.trim())).toEqual(['Deleted', 'Writes allowed', 'Pushed']);
      const push = rows[2]!.querySelector('th.target')!;
      expect(subjectName(push)).toBe('acme/app');
      expect(push.querySelector('.target-line.subject .minor')?.textContent).toBe('1.4.0');
      expect(push.textContent).toContain('4\u00a0items');
      expect(push.textContent).toContain('7.0\u00a0KiB');
      const del = rows[0]!.querySelector('th.target')!;
      expect(subjectName(del)).toBe('left-pad');
      expect(del.querySelector('.target-line.subject .minor')?.textContent).toBe('3\u00a0versions');
      // A count's words never break inside themselves; a version (a digest) breaks anywhere (_list-screens.scss).
      expect(del.querySelector('.target-line.subject .minor')?.classList.contains('count')).toBe(true);
      expect(push.querySelector('.target-line.subject .minor')?.classList.contains('count')).toBe(false);
      expect(del.textContent).toContain('6\u00a0items');
      await expectAccessible(root);
    });

    it('R-OPS-056 the allowed reads of a pull are one row, and a retention run that removed three packages is one row naming the first and the others', async () => {
      const system = { type: 'system', id: null, name: 'removal', tokenId: null, authMethod: null } as const;
      const { root } = await open({}, (audit) => {
        n = 0;
        const read = (at: number, path: string) => change(at, 'authz.read.allowed', { package: 'acme/app', path, unit: 'acme/app', reason: 'allow_grant' });
        const run = ['left-pad', 'right-pad', 'is-odd'].map((p, i) =>
          change(60_000 + i * 10, 'artifact.deleted', { path: `${p}/-/${p}-1.0.0.tgz`, sha256: sha(30 + i), size: 100, package: p, unit: p, job: 'job-1' }, {
            repository: 'web/npm-local',
            actor: system,
          }),
        );
        audit.eventList = [read(0, 'acme/app/_manifests/1.4.0'), read(1, 'acme/app/_blobs/sha256:' + sha(1)), ...run];
      });
      const rows = [...root.querySelectorAll<HTMLTableRowElement>('table.data > tbody > tr:not(.expansion)')];
      expect(rows.map((r) => r.querySelector('td.action')?.textContent?.trim())).toEqual(['Deleted', 'Reads allowed']);
      const run = rows[0]!.querySelector('th.target')!;
      expect(subjectName(run)).toBe('left-pad');
      expect(run.querySelector('.target-line.subject .minor')?.textContent).toBe('and 2\u00a0more');
      expect(run.querySelector('.target-line.subject .minor')?.classList.contains('count')).toBe(true);
      expect(run.textContent).toContain('3\u00a0items');
      expect(rows[1]!.querySelector('th.target')!.textContent).toContain('2\u00a0items');
      await expectAccessible(root);
    });

    it('R-OPS-056 R-UI-215 an opened push lists its files with their paths and the version it published by its action, without a link', async () => {
      const { root, fixture } = await open({}, world);
      const toggle = root.querySelector<HTMLButtonElement>('th.target button[aria-label="Show the items: Pushed acme/app 1.4.0"]')!;
      toggle.click();
      await settle(fixture);
      const items = [...root.querySelectorAll('.download-items tbody tr')];
      expect(items).toHaveLength(4);
      // A layer is named by the image it is part of, its digest behind the button (R-UI-283).
      expect(items[0]!.querySelector('th a')?.textContent).toBe('Part of image acme/app');
      expect(items[0]!.querySelector('th quader-hash-details button')?.getAttribute('aria-label')).toBe('Checksums of Part of image acme/app');
      const published = items[3]!.querySelector('th')!;
      expect(published.querySelector('a')).toBeNull();
      expect(published.querySelector('.item-act')?.textContent?.trim()).toBe('Package version published 1.4.0');
      expect(published.querySelector('quader-hash-details button')).not.toBeNull();
      for (const item of items) expect(item.textContent).not.toMatch(/[0-9a-f]{12}/);
      expect(root.querySelector('.download-items a.all-items')).toBeNull();
      await expectAccessible(root);
    });
  });

  describe('R-UI-037 the search, the strip and the target\'s links (the owner\'s word of 2026-12-04)', () => {
    const combobox = (root: ParentNode) => root.querySelector<HTMLInputElement>('quader-audit-search input[role="combobox"]')!;
    const options = () => [...document.querySelectorAll<HTMLElement>('quader-audit-search [role="option"]')];
    /** An option's name and the line under it. */
    const words = () => options().map((o) => `${text(o.querySelector('.primary')!)} | ${text(o.querySelector('.secondary')!)}`);
    async function search(fixture: ComponentFixture<unknown>, root: ParentNode, value: string): Promise<void> {
      type(combobox(root), value);
      await waitUntil(fixture, () => !document.querySelector('quader-audit-search [aria-busy="true"]') && options().length > 0, `the matches of "${value}"`);
    }

    it('R-UI-037 a person is found by typing: people with their avatar and username, service accounts, tokens, and the actor by the name typed', async () => {
      const { root, fixture, router, get } = await open();
      await search(fixture, root, 'sa');
      expect(words()[0]).toBe('Sam Reader | @sam');
      expect(options()[0]!.querySelector('quader-avatar')).toBeTruthy();
      expect(words()).toContain('laptop release script | qdr_pat_7Hq2 · sam');
      expect(words()).toContain('pipeline | qdr_sat_k9Pz · ci-bot / publish · revoked');
      expect(words().at(-1)).toBe('sa | Actor with exactly this name');
      // A person whose username is the text typed is offered with the face, and the bare name not twice.
      await search(fixture, root, 'sam');
      expect(words()[0]).toBe('Sam Reader | @sam');
      expect(words()).not.toContain('sam | Actor with exactly this name');
      await search(fixture, root, 'sa');
      const search_ = get(SearchApi) as FakeSearchApi;
      expect(search_.requests.at(-1)!.kinds).toEqual(['user', 'service_account', 'token']);
      options()[0]!.click();
      await settle(fixture);
      const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
      expect(extras.queryParams).toEqual({ actor: 'sam', event: null, group: null });
      await expectAccessible(root);
    });

    it('R-UI-037 a pasted text longer than a search takes is cut and says so; over 100 characters it asks for no matches and offers the actor by this name', async () => {
      const { root, fixture, get } = await open();
      const asked = (get(SearchApi) as FakeSearchApi).requests.length;
      await search(fixture, root, 'n'.repeat(300));
      expect(combobox(root).value).toHaveLength(256);
      expect(text(document.querySelector('quader-audit-search quader-search-text-hint')!)).toContain('cut to 256');
      expect(words()).toEqual([`${'n'.repeat(256)} | Actor with exactly this name`]);
      expect((get(SearchApi) as FakeSearchApi).requests).toHaveLength(asked);
      await expectAccessible(root);
    });

    it('R-UI-037 R-API-062 Enter on a name nobody has filters by the actor of that name, not by a person whose name is only like it', async () => {
      const { root, fixture, router, get } = await open();
      (get(SearchApi) as FakeSearchApi).users = [
        { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a30', username: 'martin', displayName: 'Martin Weber', origin: 'jit', disabled: false, avatarUrl: null },
      ];
      await search(fixture, root, 'matin');
      expect(words()).toEqual(['Martin Weber | @martin', 'matin | Actor with exactly this name']);
      combobox(root).dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      await settle(fixture);
      const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
      expect(extras.queryParams).toMatchObject({ actor: 'matin' });
    });

    it('R-UI-037 an address and a network are recognised as typed, IPv4 and IPv6, without asking the server; an ID offers a token and an actor', async () => {
      const { root, fixture, router, get } = await open();
      const asked = (get(SearchApi) as FakeSearchApi).requests.length;
      for (const [typed, word] of [
        ['10.40.0.0/24', '10.40.0.0/24 | Every address of this network'],
        ['10.40.0.12', '10.40.0.12 | IP address'],
        ['2001:db8::/48', '2001:db8::/48 | Every address of this network'],
        ['2001:db8::7', '2001:db8::7 | IP address'],
      ] as const) {
        type(combobox(root), typed);
        await settle(fixture);
        expect(words()).toEqual([word]);
      }
      expect((get(SearchApi) as FakeSearchApi).requests.length).toBe(asked);
      combobox(root).dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      await settle(fixture);
      const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
      expect(extras.queryParams).toEqual({ address: '2001:db8::7', event: null, group: null });
      type(combobox(root), '0192F0C4-7A7E-7B51-9B1E-2F0D6C9E1B01');
      await settle(fixture);
      expect(words()).toEqual([
        '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1b01 | Token with this ID',
        '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1b01 | Actor with this ID',
      ]);
      // A text that is no whole address is searched as a name.
      await search(fixture, root, '10.40.0');
      expect(words()).toEqual(['10.40.0 | Actor with exactly this name']);
    });

    it('R-UI-037 the address\'s person, token and network are chips in the field, a token named by its description; they reach the list and the strip; a chip\'s removal clears its filter', async () => {
      const token = '00000000-0000-7000-8000-0000000000a1';
      const { root, fixture, router, audit } = await open({ actor: 'sam', token, address: '10.40.0.0/24', category: 'auth' });
      await waitUntil(fixture, () => text(root.querySelector('quader-audit-search .chips')!).includes('laptop npm'), 'the token read by its ID');
      const chips = [...root.querySelectorAll<HTMLElement>('quader-audit-search .chip .chip-text')].map((c) => text(c));
      expect(chips).toEqual(['Actor: sam', 'Token: laptop npm', 'Address: 10.40.0.0/24']);
      // The drawer's filters stay chips beside Filters; the search's are not repeated there.
      expect(chipTexts(root)).toEqual(['Category: Authentication']);
      expect(audit.filterCalls.at(-1)).toMatchObject({ actor: 'sam', token, address: '10.40.0.0/24', category: 'auth' });
      expect(audit.timelineCalls.at(-1)).toMatchObject({ actor: 'sam', token, address: '10.40.0.0/24', category: 'auth' });
      root.querySelector<HTMLButtonElement>('quader-audit-search .chip[data-kind="address"] .chip-remove')!.click();
      await settle(fixture);
      const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
      expect(extras.queryParams).toEqual({ address: null, event: null });
      await expectAccessible(root);
    });

    it('R-UI-037 the strip counts the list\'s question per cell: its shade by the count, an empty cell apart from one event, a legend, and a summary', async () => {
      const hour = 3_600_000;
      const at = (hoursAgo: number) => new Date(Date.now() - hoursAgo * hour).toISOString();
      const { root } = await open({}, (audit) => {
        audit.eventList = [
          sampleEvent({ id: 'e1', occurredAt: at(2.5) }),
          ...[1, 2, 3, 4].map((i) => sampleEvent({ id: `e-burst-${i}`, occurredAt: at(5.5) })),
        ];
      });
      const strip = root.querySelector('quader-audit-strip')!;
      const cells = [...strip.querySelectorAll<HTMLElement>('.cell')];
      expect(cells).toHaveLength(24);
      expect(cells.map((c) => c.dataset['level'])).toEqual([...Array(18).fill('0'), '4', '0', '0', '1', '0', '0']);
      // A cell is no click target.
      expect(strip.querySelector('button')).toBeNull();
      expect(text(strip.querySelector('.strip-title')!)).toBe('Events per hour');
      expect([...strip.querySelectorAll('.legend li')].map((li) => text(li))).toEqual(['0', '1', '2', '3', '4']);
      expect(strip.querySelector('[role="img"]')!.getAttribute('aria-label')).toMatch(/^Events per hour: 5\u00a0events in this time range, the most .* 4\u00a0events\.$/);
      await expectAccessible(root);
    });

    it('R-UI-037 R-UI-216 counts that failed are read again with the list; counts the server refused as asked say that the filter it does not take reads them again', async () => {
      const read = { call: { method: 'GET', path: '/api/v1/audit/timeline?outcome=maybe' } };
      const failed = await open({}, (audit) => {
        audit.timeline = () => Promise.reject(new ApiError(503, { code: 'unavailable' }, 'rid-1', null, read));
      });
      expect(text(failed.root.querySelector('.strip-failed')!)).toBe('The counts could not be read. They are read again with the list.');
      const refused = await open({ outcome: 'maybe' }, (audit) => {
        const refusal = new ApiError(422, { code: 'validation_failed', detail: 'The parameter "outcome" must be one of success, failure, denied, warning.', errors: [{ pointer: 'outcome', code: 'not_one_of', allowed: ['success', 'failure', 'denied', 'warning'], detail: 'must be one of success, failure, denied, warning' }] }, 'rid-2', null, read);
        audit.timeline = () => Promise.reject(refusal);
        audit.rows = () => () => Promise.reject(refusal);
      });
      expect(text(refused.root.querySelector('.strip-failed')!)).toBe(
        'The counts could not be read. They are read with the list once the filter the server does not take is removed or corrected.',
      );
      // The list's notice offers no Retry for the refusal, so the line names the act that reads both again.
      expect(refused.root.querySelector('quader-error-notice button')?.textContent).not.toContain('Retry');
      await expectAccessible(refused.root);
    });

    it('R-UI-037 the horizon: 24 hours in the control by default, another in the address, read by the list and the strip alike', async () => {
      const { root, fixture, router } = await open();
      const pressed = () => [...root.querySelectorAll<HTMLButtonElement>('.horizon button[aria-pressed="true"]')].map((b) => text(b));
      expect(pressed()).toEqual(['24 h']);
      // A button's name is its visible word (WCAG 2.5.3, axe's label-content-name-mismatch); the whole phrase describes it.
      const day = root.querySelector<HTMLButtonElement>('.horizon button')!;
      expect(day.getAttribute('aria-label')).toBeNull();
      expect(document.getElementById(day.getAttribute('aria-describedby') ?? '')?.textContent).toBe('Events of the last 24\u00a0hours');
      button(root, '30\u00a0d').click();
      await settle(fixture);
      const [, extras] = (router.navigate as ReturnType<typeof vi.fn>).mock.calls.at(-1)!;
      expect(extras.queryParams).toEqual({ range: '30d', from: null, to: null, event: null });
      const ninety = await open({ range: '90d' });
      const list = ninety.audit.filterCalls.at(-1)!;
      const counts = ninety.audit.timelineCalls.at(-1)!;
      expect(Date.parse(list.to!) - Date.parse(list.from!)).toBe(90 * 24 * 3_600_000);
      expect(counts).toEqual(list);
      expect([...ninety.root.querySelectorAll('.horizon button[aria-pressed="true"]')].map((b) => text(b as HTMLElement))).toEqual(['90 d']);
    });

    it('R-UI-037 a row\'s target links its project, its repository, its package\'s namespace, the package and its version, each in a new tab', async () => {
      const { root } = await open({}, (audit) => {
        audit.eventList = [0, 1].map((i) =>
          sampleEvent({
            id: `0193b4a0-0000-7000-8000-00000000000${i}`,
            occurredAt: new Date(Date.UTC(2026, 10, 26, 10, 0, i)).toISOString(),
            action: 'artifact.downloaded',
            category: 'content',
            actor: { type: 'ci', id: 'c-1', name: 'ci:gitlab-internal/platform-release', tokenId: 't-9', authMethod: 'bearer' },
            source: { ip: '10.40.0.12', userAgent: 'docker/27.3.1' },
            resource: { type: 'repository', id: null, name: null },
            repository: 'web-frontend/images',
            path: `platform/release-tools/_blobs/sha256:${String(i).padStart(64, '0')}`,
            details: { path: 'x', sha256: '0'.repeat(64), size: 43_008, package: 'platform/release-tools', unit: 'platform/release-tools', version: '2026.11.26' },
          }),
        );
      }, (repos) => {
        repos.formatsResult = [GENERIC_FORMAT, OCI_FORMAT];
        repos.repositories = [...repos.repositories, { key: 'images', project: 'web-frontend', class: 'local', format: 'oci', description: '' }];
      });
      const target = root.querySelector('tbody th.target')!;
      const links = [...target.querySelectorAll<HTMLAnchorElement>('a')];
      expect(links.map((a) => [text(a), a.getAttribute('href')])).toEqual([
        ['web-frontend', '/projects/web-frontend'],
        ['images', '/projects/web-frontend/repositories/images'],
        ['platform', '/projects/web-frontend/packages/-/namespaces/oci/platform'],
        ['release-tools', '/projects/web-frontend/packages/oci/platform/release-tools'],
        ['2026.11.26', '/projects/web-frontend/packages/oci/platform/release-tools@2026.11.26'],
      ]);
      for (const a of links) {
        expect(a.getAttribute('target')).toBe('_blank');
        expect(a.getAttribute('rel')).toBe('noopener');
      }
      // The project is named once: no second mention with its mark under the target.
      expect(target.querySelector('quader-project-link, quader-project-mark')).toBeNull();
      await expectAccessible(root);
    });
  });
});
