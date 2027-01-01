import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { settle } from '../../testing/screen';
import { BreadcrumbStep } from './breadcrumb-step';

@Component({
  imports: [BreadcrumbStep],
  template: `<quader-breadcrumb-step label="a-name-longer-than-its-line" [commands]="['/packages']" [literal]="true" />
    <quader-breadcrumb-step label="web" [current]="true" />
    <quader-breadcrumb-step label="a-page-longer-than-its-line" [current]="true" />`,
})
class Trail {}

describe('A step of the breadcrumb (R-UI-003, R-UI-171)', () => {
  it('R-UI-171 a step that is cut is described by its whole label and can be focused; one that fits has neither', async () => {
    // jsdom lays nothing out: a label of more than 10 characters is wider than its line.
    const scroll = vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(function (this: HTMLElement) {
      return (this.textContent ?? '').length * 7;
    });
    const client = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (this: HTMLElement) {
      return Math.min(70, (this.textContent ?? '').length * 7);
    });
    try {
      await TestBed.configureTestingModule({ imports: [Trail], providers: [provideRouter([])] }).compileComponents();
      const fixture = TestBed.createComponent(Trail);
      await settle(fixture);
      const [link, short, page] = [...(fixture.nativeElement as HTMLElement).querySelectorAll<HTMLElement>('.breadcrumb-label')];
      const described = (el: HTMLElement) => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent ?? null;
      expect(link!.tagName).toBe('A');
      expect(link!.getAttribute('href')).toBe('/packages');
      expect(link!.textContent).toBe('a-name-longer-than-its-line');
      expect(link!.getAttribute('translate')).toBe('no');
      expect(described(link!)).toBe('a-name-longer-than-its-line');
      expect(described(short!)).toBeNull();
      expect(short!.getAttribute('tabindex')).toBeNull();
      expect(short!.getAttribute('aria-current')).toBe('page');
      expect(described(page!)).toBe('a-page-longer-than-its-line');
      expect(page!.getAttribute('tabindex')).toBe('0');
    } finally {
      scroll.mockRestore();
      client.mockRestore();
    }
  });
});
