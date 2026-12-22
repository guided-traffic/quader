import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { PackageYank, PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { provideFakeApis } from '../../api/testing/fakes';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { DIALOG_DATA, DialogRef } from '../../shared/ui/dialog';
import { expectAccessible, settle, text } from '../../testing/screen';
import { YankDialog, YankDialogData } from './yank-dialog';

// The dialog of Yank version and Change reason (api-and-ui.md R-API-085, Q-UI-2016) over the fake packages API: what it sends, what it
// refuses before sending, and a refusal of the server. The component in jsdom, well under a second.

async function open(data: Partial<YankDialogData> = {}) {
  TestBed.resetTestingModule();
  const closed: (PackageYank | undefined)[] = [];
  await TestBed.configureTestingModule({
    imports: [YankDialog],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      ...provideFakeApis(),
      {
        provide: DIALOG_DATA,
        useValue: { format: 'npm', name: '@team-a/ui', version: '1.4.0', repositories: ['web/npm-local'], current: null, ...data } satisfies YankDialogData,
      },
      { provide: DialogRef, useValue: { close: (v?: PackageYank) => closed.push(v) } },
    ],
  }).compileComponents();
  const fixture = TestBed.createComponent(YankDialog);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const confirm = () => [...root.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].at(-1)!;
  const reason = async (value: string) => {
    const area = root.querySelector<HTMLTextAreaElement>('textarea')!;
    area.value = value;
    area.dispatchEvent(new Event('input', { bubbles: true }));
    area.dispatchEvent(new Event('blur'));
    await settle(fixture);
  };
  return { fixture, root, confirm, reason, closed, fake: TestBed.inject(PackagesApi) as FakePackagesApi };
}

describe('The dialog of a yank (R-API-085)', () => {
  it('R-API-085 yanks the version with its reason, trimmed, and closes with the yank it holds', async () => {
    const d = await open();
    expect(text(d.root.querySelector('h2')!)).toBe('Yank @team-a/ui 1.4.0');
    expect(text(d.root)).toContain('only when a project asks for exactly this version');
    expect(d.root.querySelector('select')).toBeNull();
    await d.reason('  Breaks imports on Python 3.13.  ');
    expect(text(d.confirm())).toBe('Yank');
    d.confirm().click();
    await settle(d.fixture);
    expect(d.fake.yankCalls).toEqual(['set web/npm-local @team-a/ui@1.4.0 Breaks imports on Python 3.13.']);
    expect(d.closed).toEqual([{ reason: 'Breaks imports on Python 3.13.' }]);
    await expectAccessible(d.root);
  });

  it("R-PUB-026 pub's yank is a retraction, whose reason stands on Quader's pages alone", async () => {
    const d = await open({ format: 'pub', name: 'acme_net' });
    expect(text(d.root.querySelector('h2')!)).toBe('Retract acme_net 1.4.0');
    expect(text(d.root)).toContain('a new resolution avoids it');
    expect(text(d.root)).toContain("shown on Quader's pages");
    expect(text(d.confirm())).toBe('Retract');
    d.confirm().click();
    await settle(d.fixture);
    expect(d.fake.yankCalls).toEqual(['set web/npm-local acme_net@1.4.0']);
  });

  it("R-HEX-014 Hex's yank is a retirement: the dialog says what Mix does and how the reason carries Hex's word", async () => {
    const d = await open({ format: 'hex', name: 'acme_billing' });
    expect(text(d.root.querySelector('h2')!)).toBe('Retire acme_billing 1.4.0');
    expect(text(d.root)).toContain('mix hex.audit fails on it');
    expect(text(d.root)).toContain('Start with invalid:, security:, deprecated: or renamed:');
    expect(text(d.confirm())).toBe('Retire');
    await d.reason('security: Leaks the token.');
    d.confirm().click();
    await settle(d.fixture);
    expect(d.fake.yankCalls).toEqual(['set web/npm-local acme_billing@1.4.0 security: Leaks the token.']);
    const change = await open({ format: 'hex', name: 'acme_billing', current: { reason: 'security' } });
    expect(text(change.root.querySelector('h2')!)).toBe('Change the reason of the retirement of acme_billing 1.4.0');
  });

  it('R-API-085 a reason is optional; a reason over 512 characters is refused before it is sent', async () => {
    const d = await open();
    expect(d.confirm().disabled).toBe(false);
    await d.reason('é'.repeat(512));
    expect(d.confirm().disabled).toBe(false);
    await d.reason('é'.repeat(513));
    expect(d.confirm().disabled).toBe(true);
    expect(text(d.root)).toContain('The reason is longer than 512 characters.');
    await d.reason('');
    d.confirm().click();
    await settle(d.fixture);
    expect(d.fake.yankCalls).toEqual(['set web/npm-local @team-a/ui@1.4.0']);
  });

  it('R-API-085 on a yanked version it changes the reason in the repository chosen', async () => {
    const d = await open({ current: { reason: 'old' }, repositories: ['web/npm-local', 'web/npm-release'] });
    expect(text(d.root.querySelector('h2')!)).toBe('Change the reason of the yank of @team-a/ui 1.4.0');
    expect(d.root.querySelector<HTMLTextAreaElement>('textarea')!.value).toBe('old');
    const select = d.root.querySelector<HTMLSelectElement>('select')!;
    select.value = 'web/npm-release';
    select.dispatchEvent(new Event('change'));
    await d.reason('new');
    expect(text(d.confirm())).toBe('Save the reason');
    d.confirm().click();
    await settle(d.fixture);
    expect(d.fake.yankCalls).toEqual(['set web/npm-release @team-a/ui@1.4.0 new']);
  });

  it('R-API-085 R-UI-044 a reason the server refuses is said at the field, until it changes; no notice repeats it', async () => {
    const d = await open();
    await d.reason('x');
    d.fake.yankFailure = new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/reason', code: 'out_of_range', max: 512, unit: 'characters', detail: 'The reason is longer than 512 characters.' }] }, 'req-1');
    d.confirm().click();
    await settle(d.fixture);
    expect(text(d.root.querySelector('quader-text-field .field-error')!)).toContain('512');
    expect(d.root.querySelector('quader-error-notice')).toBeNull();
    expect(d.closed).toEqual([]);
    await d.reason('shorter');
    expect(d.root.querySelector('quader-text-field .field-error')).toBeNull();
  });

  it('R-API-085 a refusal of the server is shown in the dialog, whole, and the dialog stays open', async () => {
    const d = await open();
    d.fake.yankFailure = new ApiError(422, { code: 'not_applicable', detail: 'The format npm has no yank its clients read.' }, 'req-1');
    d.confirm().click();
    await settle(d.fixture);
    expect(text(d.root)).toContain('The format npm has no yank its clients read.');
    expect(d.closed).toEqual([]);
  });
});
