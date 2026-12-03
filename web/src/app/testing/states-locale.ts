import { registerLocaleData } from '@angular/common';
import localeDe from '@angular/common/locales/de';
import { loadTranslations } from '@angular/localize';
import { inject } from 'vitest';

// The language of `make ui-states` (vitest.states.config.mts): in the German pass the texts of messages.de.xlf are loaded before a
// spec's first `$localize`, and the locale is German, so LOCALE_ID, its numbers and the templates are the German build's.
if (inject('locale') === 'de') {
  registerLocaleData(localeDe);
  $localize.locale = 'de';
  loadTranslations(inject('translations'));
}
