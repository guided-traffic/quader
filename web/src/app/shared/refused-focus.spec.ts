import { Component, computed, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/problem';
import { TextField } from './access/fields';
import { SettlesOnEdit } from './field-edit';
import { ErrorSummary, SummaryItem } from './field-errors';

/** The answer of a refused save, its problems in an order that is not the page's. */
function refusal(...pointers: readonly string[]): ApiError {
  return new ApiError(422, { code: 'validation_failed', errors: pointers.map((pointer) => ({ pointer, code: 'required', detail: 'x' })) }, 'req-1');
}

/** A form of shared fields, a field in the form's own markup and, where asked, a summary (R-UI-044). */
@Component({
  imports: [ErrorSummary, SettlesOnEdit, TextField],
  template: `
    @if (withSummary()) {
      <quader-error-summary [items]="items()" [error]="error()" />
    }
    <form (submit)="$event.preventDefault()" [quaderSettles]="error()" data-pointer="/whole">
      <quader-text-field label="Name" width="name" name="name" help="What it is for." [refusal]="error()" pointer="/whole/name" />
      <quader-text-field label="Message" width="full" name="message" type="textarea" [refusal]="error()" pointer="/message" [error]="check()" />
      <div data-pointer="/size"><input name="size" /></div>
      <button type="button" class="btn-confirm">Save</button>
    </form>
  `,
})
class Host {
  readonly error = signal<ApiError | null>(null);
  readonly withSummary = signal(false);
  readonly check = signal<string | null>(null);
  readonly items = computed<readonly SummaryItem[]>(() =>
    [...(this.error()?.fieldErrors.keys() ?? [])].map((pointer) => ({ label: pointer, message: 'x', targetId: pointer, pointer })),
  );
}

async function form(withSummary = false) {
  const fixture = TestBed.createComponent(Host);
  fixture.componentInstance.withSummary.set(withSummary);
  await fixture.whenStable();
  const root = fixture.nativeElement as HTMLElement;
  const scrolled: Element[] = [];
  Element.prototype.scrollIntoView = vi.fn(function (this: Element) {
    scrolled.push(this);
  });
  return {
    scrolled,
    control: (name: string) => root.querySelector<HTMLInputElement>(`:is(input, textarea)[name="${name}"]`)!,
    summary: () => root.querySelector('.summary'),
    save: () => root.querySelector<HTMLElement>('.btn-confirm')!.click(),
    answer: async (e: ApiError) => {
      fixture.componentInstance.error.set(e);
      await fixture.whenStable();
    },
    check: async (text: string) => {
      fixture.componentInstance.check.set(text);
      await fixture.whenStable();
    },
  };
}

describe('R-UI-044 after a refused save the first refused field is in view and has the focus', () => {
  it("the first in the page's order, whole, its message tied to the focused control", async () => {
    const f = await form();
    f.save();
    await f.answer(refusal('/size', '/message'));
    const message = f.control('message');
    expect(document.activeElement).toBe(message);
    expect(document.getElementById(message.getAttribute('aria-describedby')!)?.classList.contains('field-error')).toBe(true);
    expect(f.scrolled).toEqual([message.closest('quader-text-field')]);
  });

  it("a field in the form's own markup, and the inner field where the form names a pointer above it, past its help sign", async () => {
    const f = await form();
    f.save();
    await f.answer(refusal('/size'));
    expect(document.activeElement).toBe(f.control('size'));
    f.save();
    await f.answer(refusal('/whole/name', '/message'));
    expect(document.activeElement).toBe(f.control('name'));
  });

  it('the summary of a form that has one', async () => {
    const f = await form(true);
    f.save();
    await f.answer(refusal('/message'));
    expect(document.activeElement).toBe(f.summary());
  });

  it("the first invalid control when the form's own check stops the save", async () => {
    const f = await form();
    f.save();
    await f.check('Say why.');
    const message = f.control('message');
    expect(document.activeElement).toBe(message);
    expect(f.scrolled.at(-1)?.textContent).toContain('Say why.');
  });

  it('nothing moves for a refusal no save brought, nor once the person typed on, nor again for the same answer', async () => {
    const f = await form();
    await f.answer(refusal('/message'));
    expect(f.scrolled).toEqual([]);
    f.save();
    f.control('size').focus();
    f.control('size').dispatchEvent(new Event('input', { bubbles: true }));
    await f.answer(refusal('/message'));
    expect(document.activeElement).toBe(f.control('size'));
    f.save();
    await f.answer(refusal('/size'));
    f.control('name').focus();
    await f.check('A check that shows later.');
    expect(document.activeElement).toBe(f.control('name'));
  });
});
