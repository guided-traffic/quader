import { TestBed } from '@angular/core/testing';
import { ApiError } from '../../api/problem';
import { seriousViolations } from '../../testing/axe';
import { QuaderDialog } from '../../shared/ui/dialog';
import { ShadowingAction, ShadowingConfirm, ShadowingSubject, shadowingOf } from './shadowing-dialog';

const dialogEl = () => document.querySelector<HTMLElement>('[data-testid="shadowing-dialog"]');
const turn = () => new Promise((resolve) => setTimeout(resolve));
const items = (testid: string) =>
  [...document.querySelectorAll(`[data-testid="${testid}"] li`)].map((li) => li.textContent?.trim());
const heads = () => [...document.querySelectorAll('[data-testid="shadowing-dialog"] h3')].map((h) => h.textContent?.trim());
const changed = () => document.querySelector('[data-testid="shadowing-changed"]')?.textContent?.trim();
const changedText = 'The names, or the repositories that answer for them, changed since you were asked. Check them again.';
const title = () => document.querySelector('[role="dialog"] h2')?.textContent?.trim();
const button = (label: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find((b) => b.textContent?.trim() === label)!;

async function until(ready: () => boolean): Promise<void> {
  for (let i = 0; i < 50 && !ready(); i++) await turn();
  expect(ready()).toBe(true);
}

const shadowed = Array.from({ length: 86 }, (_, i) => `@acme/widget-${String(i).padStart(2, '0')}`);
const refusal = (names: readonly string[], unchecked: readonly string[], confirmation: string) =>
  new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'The change would let local packages answer…', shadowed: names, unchecked, confirmation }, null);
const first = refusal(shadowed, ['flaky'], 'a'.repeat(64));

/** A write the server refuses until it carries the confirmation of its current set, recording what each send carried. */
function write(sends: (string | null)[], answers: readonly (ApiError | null)[]) {
  let i = 0;
  return async (confirmation: string | null): Promise<string> => {
    sends.push(confirmation);
    const answer = answers[i++] ?? null;
    if (answer) throw answer;
    return 'saved';
  };
}

describe('Confirming a configuration change that shadows packages (R-REPO-048)', () => {
  afterEach(() => TestBed.inject(QuaderDialog)['dialog'].closeAll());

  it('R-REPO-048 a change that shadows nothing is saved at once, without a dialog', async () => {
    const sends: (string | null)[] = [];
    expect(await TestBed.inject(ShadowingConfirm).run(write(sends, []))).toBe('saved');
    expect(sends).toEqual([null]);
    expect(dialogEl()).toBeNull();
  });

  it('R-REPO-048 the refusal lists every name with its count, in boxes that scroll, and Save sends the confirmation of those names', async () => {
    const sends: (string | null)[] = [];
    const result = TestBed.inject(ShadowingConfirm).run(write(sends, [first]));
    await until(() => items('shadowing-shadowed').length > 0);
    expect(items('shadowing-shadowed')).toEqual(shadowed);
    expect(items('shadowing-unchecked')).toEqual(['flaky']);
    expect(title()).toBe('Let local packages answer first for these names?');
    expect(dialogEl()?.textContent).toContain(
      'After saving, a local package answers first for these names in the virtual repository, before a package of the same name from another repository.',
    );
    expect(dialogEl()?.textContent).toContain('Quader could not find out whether another repository serves these.');
    expect(heads()).toEqual(['86\u00a0names another repository has or claims', '1\u00a0name not checked']);
    expect(button('Save')).toBeDefined();
    expect(document.body.textContent).not.toContain('more name');
    const box = document.querySelector<HTMLElement>('[data-testid="shadowing-shadowed"]')!;
    expect(box.getAttribute('role')).toBe('region');
    expect(box.tabIndex).toBe(0);
    expect(await seriousViolations(document.querySelector<HTMLElement>('[role="dialog"]')!)).toEqual([]);
    document.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!.click();
    expect(await result).toBe('saved');
    expect(sends).toEqual([null, 'a'.repeat(64)]);
  });

  it('R-REPO-048 names that changed before the resend are asked again, said as such, and confirmed with their own confirmation', async () => {
    const sends: (string | null)[] = [];
    const second = refusal([...shadowed, '@acme/zz-new'], [], 'b'.repeat(64));
    const result = TestBed.inject(ShadowingConfirm).run(write(sends, [first, second]));
    await until(() => items('shadowing-shadowed').length > 0);
    expect(document.querySelector('[data-testid="shadowing-changed"]')).toBeNull();
    document.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!.click();
    await until(() => !!document.querySelector('[data-testid="shadowing-changed"]'));
    expect(changed()).toBe(changedText);
    await until(() => items('shadowing-shadowed').length === 87);
    expect(heads()).toEqual(['87\u00a0names another repository has or claims']);
    document.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!.click();
    expect(await result).toBe('saved');
    expect(sends).toEqual([null, 'a'.repeat(64), 'b'.repeat(64)]);
  });

  it('R-REPO-048 a delete that leaves the names its claims kept to other members says so and confirms with Delete repository', async () => {
    const sends: (string | null)[] = [];
    const result = TestBed.inject(ShadowingConfirm).run(write(sends, [refusal(['acme-x'], [], 'c'.repeat(64))]), 'delete');
    await until(() => items('shadowing-shadowed').length > 0);
    expect(title()).toBe('Let other members answer for these names?');
    expect(dialogEl()?.textContent).toContain("which this repository's claims kept to it until now");
    expect(heads()).toEqual(['1\u00a0name another repository has or claims']);
    expect(button('Delete repository')).toBeDefined();
    document.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!.click();
    expect(await result).toBe('saved');
    expect(sends).toEqual([null, 'c'.repeat(64)]);
  });

  it('R-REPO-048 R-REPO-013 the delete of a virtual repository says that the claims of its members kept the names', async () => {
    const result = TestBed.inject(ShadowingConfirm).run(write([], [refusal(['acme-x'], [], 'c'.repeat(64))]), 'delete', { virtual: true });
    await until(() => items('shadowing-shadowed').length > 0);
    expect(title()).toBe('Let other members answer for these names?');
    expect(dialogEl()?.textContent).toContain(
      'After the delete, the other members of the virtual repositories that list this one answer for these names, which the claims of its members kept until now.',
    );
    expect(dialogEl()?.textContent).not.toContain("this repository's claims");
    button('Delete repository').click();
    expect(await result).toBe('saved');
  });

  it('R-REPO-048 saved claims that let other members answer say so and confirm with Save', async () => {
    const sends: (string | null)[] = [];
    const result = TestBed.inject(ShadowingConfirm).run(write(sends, [refusal(['acme-x', 'acme-y'], ['flaky'], 'c'.repeat(64))]), 'claims');
    await until(() => items('shadowing-shadowed').length > 0);
    expect(title()).toBe('Let other members answer for these names?');
    expect(dialogEl()?.textContent).toContain(
      "After saving, the other members of the virtual repositories answer for these names, which this repository's claims kept to it until now.",
    );
    expect(dialogEl()?.textContent).not.toContain('a local package answers');
    expect(heads()).toEqual(['2\u00a0names another repository has or claims', '1\u00a0name not checked']);
    button('Save').click();
    expect(await result).toBe('saved');
    expect(sends).toEqual([null, 'c'.repeat(64)]);
  });

  it('R-REPO-048 a refusal with names the person is not shown lists those they are, says who can make the change and offers no confirmation', async () => {
    const withheld = (shadowed: string[], unchecked: string[]) =>
      new ApiError(403, { code: 'shadowing_withheld', detail: 'The change would let other members answer…', shadowed, unchecked }, null);
    const sends: (string | null)[] = [];
    // The names changed between the answer that was confirmed and the resend: the second answer withholds one.
    const result = TestBed.inject(ShadowingConfirm).run(write(sends, [first, withheld(['acme-x'], ['flaky'])]), 'claims');
    await until(() => items('shadowing-shadowed').length > 0);
    button('Save').click();
    await until(() => !!document.querySelector('[data-testid="shadowing-withheld"]'));
    expect(title()).toBe('You cannot make this change');
    expect(dialogEl()?.textContent).toContain('An Owner of their project or an administrator can make it. Nothing was stored.');
    expect(dialogEl()?.textContent).toContain('only those you are shown are listed');
    expect([items('shadowing-shadowed'), items('shadowing-unchecked'), changed()]).toEqual([['acme-x'], ['flaky'], undefined]);
    expect(document.querySelector('[data-testid="shadowing-confirm"]')).toBeNull();
    expect(await seriousViolations(document.querySelector<HTMLElement>('[role="dialog"]')!)).toEqual([]);
    button('Close').click();
    expect(await result).toBeNull();
    expect(sends).toEqual([null, 'a'.repeat(64)]);
    await until(() => !dialogEl());

    // None of the names is shown: no list and no word of one.
    const none = TestBed.inject(ShadowingConfirm).run(write(sends, [withheld([], [])]), 'delete');
    await until(() => !!document.querySelector('[data-testid="shadowing-withheld"]'));
    expect([title(), heads().length]).toEqual(['You cannot make this change', 0]);
    expect(dialogEl()?.textContent).not.toContain('listed');
    button('Close').click();
    expect(await none).toBeNull();
  });

  it('R-REPO-048 names a remote repository did not answer in time say that a later try may check them, other unchecked names do not', async () => {
    const late = () => document.querySelector('[data-testid="shadowing-late"]')?.textContent?.trim();
    const answer = (uncheckedLate: number, confirmation: string) =>
      new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'The change would let…', shadowed: [], unchecked: ['billing-api', 'mail-relay'], uncheckedLate, confirmation }, null);
    const sends: (string | null)[] = [];
    const result = TestBed.inject(ShadowingConfirm).run(write(sends, [answer(1, 'd'.repeat(64)), answer(0, 'e'.repeat(64))]));
    await until(() => items('shadowing-unchecked').length === 2);
    expect(late()).toBe('A remote repository did not answer in time. Cancel and try again in a moment: these names may be checked then.');
    expect(heads()).toEqual(['2\u00a0names not checked']);
    document.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!.click();
    await until(() => !!document.querySelector('[data-testid="shadowing-changed"]'));
    expect(changed()).toBe(changedText); // the names are the same: what answers for them may have changed
    expect(late()).toBeUndefined();
    document.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!.click();
    expect(await result).toBe('saved');
    expect(sends).toEqual([null, 'd'.repeat(64), 'e'.repeat(64)]);
  });

  it('R-REPO-048 names a remote repository refused, and names without a usable answer in time, have a sentence of their own', async () => {
    const hint = (kind: string) => document.querySelector(`[data-testid="shadowing-${kind}"]`)?.textContent?.trim();
    const failed = 'A remote repository refused the request, or its answer could not be used. Trying again does not help: test the connection of the remote repositories first.';
    const unsettled = 'A remote repository gave no usable answer in time.';
    const shown = async (counts: object) => {
      const answer = new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'The change gives…', shadowed: [], unchecked: ['billing-api', 'invoice-renderer', 'mail-relay'], ...counts, confirmation: '1'.repeat(64) }, null);
      const result = TestBed.inject(ShadowingConfirm).run(write([], [answer]));
      await until(() => items('shadowing-unchecked').length === 3);
      const texts = [!!hint('late'), hint('failed'), hint('unsettled')];
      button('Cancel').click();
      expect(await result).toBeNull();
      await until(() => !dialogEl());
      return texts;
    };
    expect(await shown({ uncheckedFailed: 3 })).toEqual([false, failed, undefined]);
    expect(await shown({ uncheckedUnsettled: 3 })).toEqual([false, undefined, unsettled]);
    expect(await shown({ uncheckedLate: 1, uncheckedFailed: 1, uncheckedUnsettled: 1 })).toEqual([true, failed, unsettled]);
    expect(await shown({})).toEqual([false, undefined, undefined]);
  });

  it('R-REPO-048 names of an upstream that was not asked because its settings are not stored say how to have them asked about first', async () => {
    const unsaved = () => document.querySelector('[data-testid="shadowing-unsaved"]')?.textContent?.trim();
    const answer = (count: object, confirmation: string) =>
      new ApiError(409, { code: 'shadowing_unconfirmed', detail: 'The change gives…', shadowed: [], unchecked: ['billing-api', 'mail-relay'], ...count, confirmation }, null);
    const shown = async (count: object, action?: ShadowingAction, about?: ShadowingSubject) => {
      const result = TestBed.inject(ShadowingConfirm).run(write([], [answer(count, 'f'.repeat(64))]), action, about);
      await until(() => items('shadowing-unchecked').length === 2);
      const text = unsaved();
      button('Cancel').click();
      expect(await result).toBeNull();
      await until(() => !dialogEl());
      return text;
    };
    expect(await shown({ uncheckedUnsaved: 2 })).toBe(
      "This save changes the repository's upstream settings, and an upstream is asked only with settings that are stored. To have these names asked about first: cancel, disable the repository, save, then enable it.",
    );
    expect(await shown({ uncheckedUnsaved: 2 }, 'save', { registry: 'npm public registry' })).toBe(
      "This save changes the registry's address, and an upstream is asked only at an address that is stored. To have these names asked about first: cancel, switch the registry off, save the address, then switch it on.",
    );
    expect(await shown({ uncheckedUnsaved: 0 })).toBeUndefined();
    expect(await shown({})).toBeUndefined();
    expect(await shown({ uncheckedUnsaved: 2 }, 'switch-on')).toBeUndefined();
    expect(await shown({ uncheckedUnsaved: 2 }, 'delete')).toBeUndefined();
    expect(await shown({ uncheckedUnsaved: 2 }, 'claims')).toBeUndefined();
  });

  it('R-REPO-048 Cancel sends nothing more and leaves the change unsaved; any other refusal is not this dialog', async () => {
    const sends: (string | null)[] = [];
    const result = TestBed.inject(ShadowingConfirm).run(write(sends, [first]));
    await until(() => items('shadowing-shadowed').length > 0);
    button('Cancel').click();
    expect(await result).toBeNull();
    expect(sends).toEqual([null]);

    const other = new ApiError(409, { code: 'conflict', detail: 'no' }, null);
    expect(shadowingOf(other)).toBeNull();
    await expect(TestBed.inject(ShadowingConfirm).run(write([], [other]))).rejects.toBe(other);
  });
});
