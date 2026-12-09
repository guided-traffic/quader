import { TestBed } from '@angular/core/testing';
import { joinValueTexts, plainText, valueText, ValueList, ValueTextView } from './value-list';

// A sentence built in code marks its values (Q-UI-1213, R-UI-171): unit tier, microseconds, pure functions and one small component.

describe('A sentence built in code with marked values', () => {
  it('R-UI-171 a value is a part of its own, wherever the translation puts it, and the mark after it stays with it', () => {
    const t = valueText((r, ref) => `${r} does not hold ${ref}.`, 'ops/scanner-db', 'aquasec/trivy-db:2');
    expect(t.parts).toEqual([
      { value: 'ops/scanner-db', stop: '' },
      { text: ' does not hold ' },
      { value: 'aquasec/trivy-db:2', stop: '.' },
    ]);
    expect(plainText(t)).toBe('ops/scanner-db does not hold aquasec/trivy-db:2.');
    expect(valueText(() => 'No value.').parts).toEqual([{ text: 'No value.' }]);
  });

  it('R-UI-171 a phrase with values of its own stands in its slot, and phrases join with their separator', () => {
    const reasons = joinValueTexts([valueText((h) => `under ${h}`, 'quader.example.com'), valueText(() => 'not https')], '; ');
    const line = valueText((why) => `Files of default: ${why}.`, reasons);
    expect(plainText(line)).toBe('Files of default: under quader.example.com; not https.');
    expect(line.parts).toContainEqual({ value: 'quader.example.com', stop: ';' });
  });

  it('R-UI-171 the component sets a value as code, and a value with its mark in with-stop', () => {
    const fixture = TestBed.createComponent(ValueTextView);
    fixture.componentRef.setInput('text', valueText((h) => `They update from ${h}.`, 'https://quader.example.com/api/clamav'));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).toBe('They update from https://quader.example.com/api/clamav.');
    const code = el.querySelector('span.with-stop > code[translate="no"]');
    expect(code?.textContent).toBe('https://quader.example.com/api/clamav');
  });

  it('R-UI-171 a list of values keeps its full stop with its last value, one value or several', () => {
    const fixture = TestBed.createComponent(ValueList);
    fixture.componentRef.setInput('values', ['registry.gitlab.com', 'gitlab.com']);
    fixture.componentRef.setInput('stop', '.');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).toBe('registry.gitlab.com and gitlab.com.');
    expect(el.querySelectorAll('code[translate="no"]')).toHaveLength(2);
    expect(el.querySelector('span.with-stop')?.textContent).toBe('gitlab.com.');
    fixture.componentRef.setInput('values', ['harbor.registry-of-the-build-farm-in-frankfurt.example.com']);
    fixture.detectChanges();
    expect(el.querySelector('span.with-stop')?.textContent).toBe('harbor.registry-of-the-build-farm-in-frankfurt.example.com.');
    fixture.componentRef.setInput('stop', '');
    fixture.detectChanges();
    expect(el.querySelector('span.with-stop')).toBeNull();
    expect(el.textContent).toBe('harbor.registry-of-the-build-farm-in-frankfurt.example.com');
  });
});
