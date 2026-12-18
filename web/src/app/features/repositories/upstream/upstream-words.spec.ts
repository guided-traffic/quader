import german from '../../../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { describe, expect, it } from 'vitest';
import { providerTermsConfirm, providerTermsLink, providerTermsNote } from './upstream-words';

// The words of Chocolatey's terms beside its preset and in the dialog that confirms them (R-REPO-062, formats/nuget.md R-NUGET-046,
// Q-NUGET-225), in English and in German. Unit tier, milliseconds: pure functions over one note.

const words = (note: string): string[] => [providerTermsNote(note) ?? '', providerTermsLink(note), providerTermsConfirm(note)];

describe("Chocolatey's terms (R-NUGET-046)", () => {
  it('R-NUGET-046 the note says the terms allow a caching repository and the limits count against the address; the link and the confirmation name them', () => {
    expect(words('chocolatey')).toEqual([
      "From 1\u00a0January 2027, Chocolatey's terms of use let an organization use the community repository only through a repository that caches its packages, as this one does. Its rate limits count against this installation's outgoing address.",
      "Chocolatey's terms of use",
      'Our machines use the community repository only through this repository',
    ]);
  });

  it('R-NUGET-046 the three texts have their German words', () => {
    const xml = (s: string): string => s.replace(/&apos;/g, "'").replace(/&amp;/g, '&');
    const unit = /<unit id="(upstream\.provider-terms\.chocolatey[^"]*)">[\s\S]*?<target>([\s\S]*?)<\/target>/g;
    loadTranslations(Object.fromEntries([...german.matchAll(unit)].map((m) => [m[1]!, xml(m[2]!)])));
    try {
      expect(words('chocolatey')).toEqual([
        'Die Nutzungsbedingungen von Chocolatey erlauben einer Organisation ab dem 1.\u00a0Januar 2027, das Community-Repository nur über ein Repository zu nutzen, das seine Pakete im Cache hält, wie dieses. Seine Ratenlimits gelten für die ausgehende Adresse dieser Installation.',
        'Nutzungsbedingungen von Chocolatey',
        'Unsere Rechner nutzen das Community-Repository nur über dieses Repository',
      ]);
    } finally {
      clearTranslations();
    }
  });
});
