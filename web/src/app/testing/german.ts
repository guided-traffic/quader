import { Xliff2TranslationParser } from '@angular/localize/tools';
import xliff from '../../locale/messages.de.xlf' with { loader: 'text' };

let parsed: Record<string, string> | undefined;

/**
 * Every German text of messages.de.xlf, as the German build has it: read by Angular's own reader of the file, as `make ui-states`
 * reads it (vitest.states.config.mts), so a test that loads it with `loadTranslations` shows a screen in German as a reader sees it.
 * A test loads the whole file, never a few units it picked or matched itself: a text the test did not pick is then not missing,
 * and a placeholder or a plural is the build's, so neither makes `$localize` warn (angular-warnings.ts fails a test that does).
 */
export function germanTranslations(): Record<string, string> {
  if (parsed) return parsed;
  const path = 'src/locale/messages.de.xlf';
  const parser = new Xliff2TranslationParser();
  const analysis = parser.analyze(path, xliff);
  if (!analysis.canParse) throw new Error(`${path}: ${analysis.diagnostics.formatDiagnostics('not an XLIFF 2.0 file')}`);
  const bundle = parser.parse(path, xliff, analysis.hint);
  if (bundle.diagnostics.hasErrors) throw new Error(bundle.diagnostics.formatDiagnostics(`${path} could not be read`));
  parsed = Object.fromEntries(Object.entries(bundle.translations).map(([id, t]) => [id, t.text]));
  return parsed;
}
