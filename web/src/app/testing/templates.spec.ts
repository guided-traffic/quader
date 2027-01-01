import { Dialog } from '@angular/cdk/dialog';
import { clearTranslations, loadTranslations } from '@angular/localize';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

@Component({ selector: 'quader-test-words', template: `<p i18n="@@templates.spec.word">Word</p>` })
class Words {}

/** Opened as a screen opens its dialogs: no test imports it, and it imports the component with the text. */
@Component({ imports: [Words], template: `<quader-test-words />` })
class WordsDialog {}

/** What the dialog says, opened and closed again. */
function opened(): string | undefined {
  const ref = TestBed.inject(Dialog).open(WordsDialog);
  ref.componentRef!.changeDetectorRef.detectChanges();
  const said = document.querySelector('quader-test-words')?.textContent?.trim();
  ref.close();
  return said;
}

describe('A test sees the texts of its own language (R-UI-047)', () => {
  it('R-UI-047 a dialog another test opened in another language is built afresh, German after English and English after German', () => {
    expect(opened()).toBe('Word');
    loadTranslations({ 'templates.spec.word': 'Wort' });
    try {
      expect(opened()).toBe('Wort');
    } finally {
      clearTranslations();
    }
    expect(opened()).toBe('Word');
  });
});
