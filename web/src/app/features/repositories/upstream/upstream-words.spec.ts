import german from '../../../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { describe, expect, it } from 'vitest';
import { nameRuleText, providerTermsConfirm, providerTermsLink, providerTermsNote, unknownLevelText } from './upstream-words';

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

describe("Ollama's terms (R-REPO-062)", () => {
  it('R-REPO-062 the note says when Quader reads ollama.com, what section 4 does not allow and that the check is the reader\'s; the link and the confirmation name the terms', () => {
    expect(words('ollama')).toEqual([
      "Quader reads a model's tags from a page of ollama.com when someone looks the model up. Section\u00a04 of Ollama's terms of service does not allow automated access without permission; whether your use needs one is yours to check.",
      "Ollama's terms of service",
      "We have checked Ollama's terms for our use",
    ]);
  });

  it('R-REPO-062 the three texts have their German words', () => {
    const xml = (s: string): string => s.replace(/&apos;/g, "'").replace(/&amp;/g, '&');
    const unit = /<unit id="(upstream\.provider-terms\.ollama[^"]*)">[\s\S]*?<target>([\s\S]*?)<\/target>/g;
    loadTranslations(Object.fromEntries([...german.matchAll(unit)].map((m) => [m[1]!, xml(m[2]!)])));
    try {
      expect(words('ollama')).toEqual([
        'Quader liest die Tags eines Modells von einer Seite von ollama.com, wenn jemand das Modell nachschlägt. Abschnitt\u00a04 der Nutzungsbedingungen von Ollama erlaubt automatisierten Zugriff nicht ohne Berechtigung; ob Ihre Nutzung eine braucht, prüfen Sie selbst.',
        'Nutzungsbedingungen von Ollama',
        'Wir haben die Nutzungsbedingungen von Ollama für unsere Nutzung geprüft',
      ]);
    } finally {
      clearTranslations();
    }
  });
});

// The tab Upstream names the upstream of a level it does not have by the preset's name or the host; where the API withholds the host
// of an upstream that is no preset from this reader, the sentence says "The upstream" (R-CUR-009, Q-CUR-325, Q-CUR-332).
describe('A level the upstream does not have (R-CUR-009)', () => {
  it('R-CUR-009 the sentence names the upstream the API names, and says "The upstream" where it names none', () => {
    expect(unknownLevelText('namespace', 'Docker Hub', 'guided-traffic')).toBe('Docker Hub has no namespace “guided-traffic”.');
    expect(unknownLevelText('namespace', 'registry.internal.example:8443', 'x')).toBe('registry.internal.example:8443 has no namespace “x”.');
    expect(unknownLevelText('namespace', null, 'guided-traffic')).toBe('The upstream has no namespace “guided-traffic”.');
    expect(nameRuleText('lowercaseDigits', null, '-')).toBe('The upstream allows only lowercase letters and digits in this name, no “-”.');
  });

  it('R-CUR-009 the German sentence says "Der Upstream" where the API names none', () => {
    const unit = /<unit id="(upstream\.unknown\.(?:namespace|the-upstream))">[\s\S]*?<target>([\s\S]*?)<\/target>/g;
    const ph = (t: string): string => t.replace(/<ph id="\d+" equiv="([^"]+)"[^>]*\/>/g, '{$$$1}');
    loadTranslations(Object.fromEntries([...german.matchAll(unit)].map((m) => [m[1]!, ph(m[2]!)])));
    try {
      expect(unknownLevelText('namespace', null, 'guided-traffic')).toBe('Der Upstream kennt keinen Namespace „guided-traffic“.');
    } finally {
      clearTranslations();
    }
  });
});
