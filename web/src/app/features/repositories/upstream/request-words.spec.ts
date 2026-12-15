import german from '../../../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { EXAMINATION_REFUSALS, ExaminationRefusal, examinationRefusalText } from './request-words';

// Why a request was not examined is the screen's sentence, written from the code the API answers, in the reader's language (R-CUR-015,
// R-UI-214, Q-CUR-284). Unit tier, milliseconds: a pure function over five codes.

const ENGLISH: Record<ExaminationRefusal, string> = {
  guarded: 'this repository keeps the name away from its upstream, so the request did not send it there',
  budget: "the asker's download limits were used up",
  upstreamLimit: "the repository's upstream limit was used up",
  blocked: "the asker's requests were refused for a while after too many refusals",
  queueFull: "the repository's download queue was full",
};

const GERMAN: Record<ExaminationRefusal, string> = {
  guarded: 'dieses Repository hält den Namen von seinem Upstream fern, daher hat der Antrag ihn nicht dorthin gesendet',
  budget: 'die Download-Limits des Antragstellers waren aufgebraucht',
  upstreamLimit: 'das Upstream-Limit des Repositorys war aufgebraucht',
  blocked: 'die Anfragen des Antragstellers wurden nach zu vielen Abweisungen eine Weile abgewiesen',
  queueFull: 'die Download-Warteschlange des Repositorys war voll',
};

describe('Why a request was not examined', () => {
  for (const code of EXAMINATION_REFUSALS) {
    it(`R-CUR-015 the code ${code} has its own sentence, in English and in German`, () => {
      expect(examinationRefusalText(code)).toBe(ENGLISH[code]);
      const xml = (s: string): string => s.replace(/&apos;/g, "'").replace(/&amp;/g, '&');
      const unit = /<unit id="(requests\.refused\.[^"]+)">[\s\S]*?<target>([\s\S]*?)<\/target>/g;
      loadTranslations(Object.fromEntries([...german.matchAll(unit)].map((m) => [m[1]!, xml(m[2]!)])));
      try {
        expect(examinationRefusalText(code)).toBe(GERMAN[code]);
      } finally {
        clearTranslations();
      }
    });
  }

  it('R-CUR-015 the codes are those of the API', () => {
    expect(new Set(Object.values(ENGLISH)).size).toBe(EXAMINATION_REFUSALS.length);
  });
});
