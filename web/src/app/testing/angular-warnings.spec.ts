import { FocusTrapFactory } from '@angular/cdk/a11y';
import { clearTranslations, loadTranslations } from '@angular/localize';
import { Component, Injectable, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { allowSanitizerWarnings, checkAngularWarnings } from './angular-warnings';

@Injectable()
abstract class Reads {}

/** Inherits the factory of Reads and declares none of its own, as the fakes of api/testing did before they declared theirs. */
class BareReads extends Reads {}

@Component({ template: `@for (k of keys(); track k) {<i>{{ k }}</i>}` })
class TwiceTracked {
  readonly keys = signal(['first']);
}

// Q-UI-2242: the guard of test-setup.ts. Each test makes Angular warn and checks at once, so its own end finds nothing left.
describe("The unit tests fail on Angular's, $localize's and jsdom's warnings of a fault (R-UI-047)", () => {
  afterEach(() => TestBed.resetTestingModule());

  it('R-UI-047 a class DI builds without its own @Injectable() fails the test', () => {
    TestBed.configureTestingModule({ providers: [{ provide: Reads, useClass: BareReads }] });
    TestBed.inject(Reads);
    expect(() => checkAngularWarnings('in this test')).toThrow(/needs its own[\s\S]*"BareReads"/);
  });

  it('R-UI-047 a @for whose track gives two items one key fails the test', () => {
    // Angular compares the keys when a list it shows changes, not at the list's first rendering.
    const fixture = TestBed.createComponent(TwiceTracked);
    fixture.detectChanges();
    fixture.componentInstance.keys.set(['same', 'same']);
    fixture.detectChanges();
    expect(() => checkAngularWarnings('in this test')).toThrow(/NG0955/);
  });

  it("R-UI-047 a cdkFocusInitial on an element that cannot take the focus fails the test; one on a shown element takes it", () => {
    const box = document.createElement('div');
    box.innerHTML = '<button type="button" hidden cdkFocusInitial>Hidden</button>';
    document.body.append(box);
    try {
      TestBed.inject(FocusTrapFactory).create(box).focusInitialElement();
      expect(() => checkAngularWarnings('in this test')).toThrow(/cannot take the focus/);
      box.innerHTML = '<button type="button" cdkFocusInitial>Shown</button>';
      TestBed.inject(FocusTrapFactory).create(box).focusInitialElement();
      expect(document.activeElement).toBe(box.querySelector('button'));
      expect(() => checkAngularWarnings('in this test')).not.toThrow();
    } finally {
      box.remove();
    }
  });

  it('R-UI-047 a text without German among the loaded translations, or with other placeholders than its source, fails the test', () => {
    loadTranslations({ 'guard.ph': 'Hallo {$other}' });
    try {
      expect($localize`:@@guard.missing:Missing`).toBe('Missing');
      expect(() => checkAngularWarnings('in this test')).toThrow(/no German[\s\S]*"guard\.missing"/);
      expect($localize`:@@guard.ph:Hello ${'you'}:name:`).toBe('Hello you');
      expect(() => checkAngularWarnings('in this test')).toThrow(/placeholders are not its source's[\s\S]*"guard\.ph"/);
    } finally {
      clearTranslations();
    }
  });

  it('R-UI-047 a link that would load another page in jsdom fails the test', async () => {
    const link = document.createElement('a');
    link.href = 'https://example.invalid/elsewhere';
    document.body.append(link);
    try {
      link.click();
      // jsdom follows a link in a task of its own, as a browser does.
      await new Promise((done) => setTimeout(done));
      expect(() => checkAngularWarnings('in this test')).toThrow(/jsdom met what it does not implement[\s\S]*navigation/);
    } finally {
      link.remove();
    }
  });

  it("R-UI-047 the sanitizer's warning fails a test that does not expect it, and not one that does", () => {
    console.warn('WARNING: sanitizing HTML stripped some content (a test of the guard)');
    expect(() => checkAngularWarnings('in this test')).toThrow(/sanitizer changed bound HTML/);
    allowSanitizerWarnings();
    console.warn('WARNING: sanitizing HTML stripped some content (a test of the guard)');
    expect(() => checkAngularWarnings('in this test')).not.toThrow();
  });
});
