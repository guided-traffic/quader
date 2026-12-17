import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { settle } from '../../testing/screen';
import { IdList } from './id-list';

@Component({
  imports: [IdList],
  template: `<quader-id-list [ids]="ids()" />`,
})
class Host {
  readonly ids = signal<readonly string[]>(['ui', 'api', 'ci_exchange']);
}

describe('A list of identifiers in a cell (R-UI-171)', () => {
  it('R-UI-171 each identifier with the comma after it is one piece, the pieces apart by a space, so no line starts with a comma', async () => {
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    const items = () => [...root.querySelectorAll('.id-item')].map((i) => i.textContent);
    expect(items()).toEqual(['ui,', 'api,', 'ci_exchange']);
    expect(root.querySelector('quader-id-list')!.textContent).toBe('ui, api, ci_exchange');
    fixture.componentInstance.ids.set(['files']);
    await settle(fixture);
    expect(items()).toEqual(['files']);
  });
});
