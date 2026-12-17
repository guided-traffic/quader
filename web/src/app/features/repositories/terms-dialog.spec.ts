import { TestBed } from '@angular/core/testing';
import { ApiError } from '../../api/problem';
import { seriousViolations } from '../../testing/axe';
import { QuaderDialog } from '../../shared/ui/dialog';
import { ShadowingConfirm } from './shadowing-dialog';
import { TermsConfirm, termsOf } from './terms-dialog';

const turn = () => new Promise((resolve) => setTimeout(resolve));
const dialogEl = () => document.querySelector<HTMLElement>('[data-testid="terms-dialog"]');
/** The dialog, once its bindings are rendered: its link has its text. */
const shown = () => !!dialogEl()?.querySelector('a')?.textContent;
const buttons = () => [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].map((b) => b.textContent?.trim());

async function until(ready: () => boolean): Promise<void> {
  for (let i = 0; i < 50 && !ready(); i++) await turn();
  expect(ready()).toBe(true);
}

const terms = { url: 'https://www.anaconda.com/legal/terms/terms-of-service', note: 'anaconda' as const, version: '2025-07-15' };
const refusal = new ApiError(
  422,
  { code: 'upstream_terms_required', detail: 'Anaconda main is offered under its provider\'s terms.', terms, preset: { id: 'anaconda-main', displayName: 'Anaconda main' } },
  null,
);

/** A write the server refuses with each answer in turn, recording what each send carried. */
function write<T>(sends: T[], answers: readonly (ApiError | null)[]) {
  let i = 0;
  return async (sent: T): Promise<string> => {
    sends.push(sent);
    const answer = answers[i++] ?? null;
    if (answer) throw answer;
    return 'saved';
  };
}

describe("Confirming an upstream provider's terms (R-REPO-062)", () => {
  afterEach(() => TestBed.inject(QuaderDialog)['dialog'].closeAll());

  it('R-REPO-062 reads the terms and the preset of the refusal, and nothing of another error', () => {
    expect(termsOf(refusal)).toEqual({ terms, preset: { id: 'anaconda-main', displayName: 'Anaconda main' } });
    expect(termsOf(new ApiError(422, { code: 'validation_failed' }, null))).toBeNull();
  });

  it('R-REPO-062 a write that asks for no terms is sent once, without a dialog', async () => {
    const sends: (string | null)[] = [];
    expect(await TestBed.inject(TermsConfirm).run(write(sends, []))).toBe('saved');
    expect(sends).toEqual([null]);
    expect(dialogEl()).toBeNull();
  });

  it("R-REPO-062 the refusal opens the dialog with the condition, the link and one confirming button; it resends with the terms' version", async () => {
    const sends: (string | null)[] = [];
    const result = TestBed.inject(TermsConfirm).run(write(sends, [refusal]));
    await until(shown);
    expect(dialogEl()!.textContent).toContain('more than 200\u00a0employees');
    expect(dialogEl()!.querySelector('a')!.getAttribute('href')).toBe(terms.url);
    expect(buttons()).toEqual(['Cancel', "We hold Anaconda's authorization to mirror this channel through a proxy"]);
    expect(await seriousViolations(document.querySelector<HTMLElement>('[role="dialog"]')!)).toEqual([]);
    document.querySelector<HTMLButtonElement>('[data-testid="terms-confirm"]')!.click();
    expect(await result).toBe('saved');
    expect(sends).toEqual([null, '2025-07-15']);
  });

  it('R-REPO-062 Cancel sends nothing more and answers null; a second refusal of the confirmed version is thrown', async () => {
    const sends: (string | null)[] = [];
    const cancelled = TestBed.inject(TermsConfirm).run(write(sends, [refusal]));
    await until(shown);
    [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find((b) => b.textContent?.trim() === 'Cancel')!.click();
    expect(await cancelled).toBeNull();
    expect(sends).toEqual([null]);

    const again: (string | null)[] = [];
    const refused = TestBed.inject(TermsConfirm).run(write(again, [refusal, refusal]));
    await until(shown);
    document.querySelector<HTMLButtonElement>('[data-testid="terms-confirm"]')!.click();
    await expect(refused).rejects.toBe(refusal);
  });

  it('R-REPO-062 wrapped around the shadowing confirmation, a write that asks both carries both confirmations', async () => {
    const sends: [string | null, string | null][] = [];
    const shadow = new ApiError(409, { code: 'shadowing_unconfirmed', shadowed: ['numpy'], unchecked: [], confirmation: 'c'.repeat(64) }, null);
    const send = write<[string | null, string | null]>(sends, [refusal, shadow]);
    const result = TestBed.inject(TermsConfirm).run((accepted) => TestBed.inject(ShadowingConfirm).run((confirm) => send([confirm, accepted])));
    await until(shown);
    document.querySelector<HTMLButtonElement>('[data-testid="terms-confirm"]')!.click();
    await until(() => !!document.querySelector('[data-testid="shadowing-confirm"]'));
    document.querySelector<HTMLButtonElement>('[data-testid="shadowing-confirm"]')!.click();
    expect(await result).toBe('saved');
    expect(sends).toEqual([
      [null, null],
      [null, '2025-07-15'],
      ['c'.repeat(64), '2025-07-15'],
    ]);
  });
});
