import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { expectAccessible, settle } from '../../testing/screen';
import { LiteralText } from './literal-text';

@Component({
  imports: [LiteralText],
  template: `
    <code class="turned"><quader-literal-text [text]="turned" /></code>
    <code class="plain"><quader-literal-text text="1.4.0" /></code>
    <code class="many"><quader-literal-text [text]="many" /></code>
  `,
})
class Host {
  readonly turned = 'a\u202eb\u200f';
  readonly many = 'a' + '\u200f'.repeat(2_399);
}

describe('A free text shown as it is stored', () => {
  it('R-STOR-020 each bidirectional control is a mark with its short name and says what it is, each run beside it an isolate', async () => {
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    const root = fixture.nativeElement as HTMLElement;
    document.body.appendChild(root);
    await settle(fixture);

    const turned = root.querySelector('.turned')!;
    // The controls themselves are not in the page, so they reorder nothing.
    expect(turned.textContent).toBe('aRLObRLM');
    expect([...turned.querySelectorAll('bdi')].map((b) => b.textContent)).toEqual(['a', 'b']);
    const marks = [...turned.querySelectorAll<HTMLElement>('.direction-mark')];
    expect(marks.map((m) => m.getAttribute('aria-label'))).toEqual([
      'Right-to-left override, U+202E: an invisible character that changes the order in which text is shown',
      'Right-to-left mark, U+200F: an invisible character that changes the order in which text is shown',
    ]);
    marks[0]!.focus();
    marks[0]!.dispatchEvent(new Event('focus'));
    await settle(fixture);
    expect(document.querySelector('quader-tooltip')?.textContent).toContain('Right-to-left override, U+202E');
    marks[0]!.dispatchEvent(new Event('blur'));

    const plain = root.querySelector('.plain')!;
    expect(plain.textContent).toBe('1.4.0');
    expect(plain.querySelectorAll('bdi, .direction-mark')).toHaveLength(1);

    // Each mark is a stop of the keyboard: a text of nothing but controls draws a few and names the others in one run.
    const many = root.querySelector('.many')!;
    expect(many.querySelectorAll('.direction-mark')).toHaveLength(16);
    expect(many.querySelectorAll('bdi')).toHaveLength(2);
    expect(many.textContent).toBe('a' + 'RLM'.repeat(16) + '[RLM]'.repeat(2_383));
    await expectAccessible(root);
  });
});
